// Package api exposes the node over HTTP. /healthz and POST /v1/pair are open. Every
// other /v1 route needs a bearer token, and the scope of the token's device decides
// which routes it may call.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"calango/internal/agents"
	"calango/internal/approvals"
	"calango/internal/auth"
	"calango/internal/conversations"
	"calango/internal/core"
	"calango/internal/devices"
	"calango/internal/events"
	"calango/internal/maestro"
	"calango/internal/memory"
	"calango/internal/providers"
	"calango/internal/pty"
	"calango/internal/routines"
	"calango/internal/skills"
	"calango/internal/tasks"
	"calango/internal/templates"
	"calango/internal/tools"
	"calango/internal/usage"
)

// maxBodyBytes bounds every request body. Agent instructions are the largest field.
const maxBodyBytes = 1 << 20

// Config wires the HTTP handler to the services it calls.
type Config struct {
	Agents    *agents.Service
	Memories  *memory.Service
	Approvals *approvals.Service
	Devices   *devices.Service
	// Accounts manages provider accounts for /v1/provider-accounts.
	Accounts *providers.Service
	Usage    *usage.Service
	// Conversations manages conversation, message and run routes.
	Conversations *conversations.Service
	// Events fans domain changes out to /v1/events subscribers.
	Events *events.Hub
	// Routines manages /v1/routines.
	Routines *routines.Service
	// Tools manages connector routes and agent grants.
	Tools *tools.Service
	// Tasks manages persistent work and references real conversation runs.
	Tasks *tasks.Service
	// Maestro manages the isolated official CLI. Nil disables its API routes.
	Maestro *maestro.Manager
	// Terminal runs integrated terminal sessions for /v1/pty. Nil disables its routes.
	Terminal *pty.Manager
	// Skills discovers and imports Claude Code and Codex skills. Nil disables its routes.
	Skills *skills.Library
	// SkillsBook manages proposed and approved skills (#124). Nil disables /v1/skills.
	SkillsBook *skills.ProposalService
	// Templates exports, previews and imports portable agent templates (#218). Nil disables its routes.
	Templates *templates.Service
	// ADE manages authorized projects (#82) and task worktrees (#83). Nil disables /v1/ade.
	ADE adeService
	// Vault stores secrets and never returns a secret value.
	Vault VaultStore
	// Audit reads the audit chain and exports.
	Audit AuditLedger
	// Privacy builds the owner data export. Nil disables GET /v1/privacy/export.
	Privacy PrivacyExporter
	// Discovery builds the first-use report. Nil disables GET /v1/discovery.
	Discovery DiscoveryReader
	// License reports the evaluated node license for GET /v1/license.
	License LicenseReader
	// Token is the live local bearer token; it acts with full scope.
	Token *auth.LocalToken
	// OwnerID scopes all reads and writes to one owner.
	OwnerID string
	// DeviceID identifies decisions made with the local token.
	DeviceID string
	// TrustedProxies lists peers whose forwarded-for header counts toward pairing limits.
	TrustedProxies []netip.Prefix
	// CORSOrigins lists browser origins allowed to call the API.
	CORSOrigins []string
	// RemoteConnect mounts the optional IAPro-SDK Remote Connect stream and
	// owner approval endpoints. Nil fails closed with HTTP 503.
	RemoteConnect      http.Handler
	RemoteConnectOwner http.Handler
	RemoteAccess       *RemoteAccess
	// Timezone is the node's location, reported to the web client so a routine schedule is
	// explicit. Nil means time.Local.
	Timezone *time.Location
}

type handler struct {
	agents             *agents.Service
	memories           *memory.Service
	accounts           *providers.Service
	approvals          *approvals.Service
	devices            *devices.Service
	usage              *usage.Service
	audit              AuditLedger
	privacy            PrivacyExporter
	discovery          DiscoveryReader
	license            LicenseReader
	vault              VaultStore
	conversations      *conversations.Service
	events             *events.Hub
	routines           *routines.Service
	tools              *tools.Service
	tasks              *tasks.Service
	maestro            *maestro.Manager
	terminal           *pty.Manager
	skills             *skills.Library
	skillsBook         *skills.ProposalService
	templates          *templates.Service
	ade                adeService
	remoteConnect      http.Handler
	remoteConnectOwner http.Handler
	remoteAccess       *RemoteAccess
	localToken         *auth.LocalToken
	ownerID            string
	deviceID           string
	pairLimit          *attemptLimiter
	trusted            []netip.Prefix
	loc                *time.Location
	webSessions        *webSessionStore
	webLoginLimit      *failureLimiter
}

// NewHandler validates cfg and returns the node's HTTP handler.
func NewHandler(cfg Config) (http.Handler, error) {
	switch {
	case cfg.Agents == nil, cfg.Memories == nil, cfg.Approvals == nil, cfg.Devices == nil, cfg.Usage == nil, cfg.Vault == nil, cfg.Audit == nil, cfg.Conversations == nil, cfg.Events == nil, cfg.Accounts == nil, cfg.Routines == nil, cfg.Tools == nil, cfg.Tasks == nil, cfg.License == nil:
		return nil, errors.New("api: agents, memories, approvals, devices, usage, vault, audit, conversations, events, provider accounts, routines, tasks, tools and license services are required")
	case cfg.Token == nil:
		return nil, errors.New("api: bearer token is required")
	case cfg.OwnerID == "", cfg.DeviceID == "":
		return nil, errors.New("api: owner and device ids are required")
	}

	h := &handler{
		agents: cfg.Agents, memories: cfg.Memories, accounts: cfg.Accounts,
		approvals: cfg.Approvals, devices: cfg.Devices, usage: cfg.Usage,
		vault: cfg.Vault, audit: cfg.Audit, privacy: cfg.Privacy, discovery: cfg.Discovery, license: cfg.License, conversations: cfg.Conversations,
		events: cfg.Events, routines: cfg.Routines, tools: cfg.Tools, tasks: cfg.Tasks,
		maestro: cfg.Maestro, terminal: cfg.Terminal, skills: cfg.Skills, skillsBook: cfg.SkillsBook, templates: cfg.Templates, ade: cfg.ADE, remoteConnect: cfg.RemoteConnect, remoteConnectOwner: cfg.RemoteConnectOwner, localToken: cfg.Token, ownerID: cfg.OwnerID,
		deviceID: cfg.DeviceID, pairLimit: newAttemptLimiter(pairAttemptsPerWindow, pairWindow, time.Now),
		trusted: cfg.TrustedProxies, loc: cfg.Timezone, webSessions: newWebSessionStore(time.Now),
		webLoginLimit: newFailureLimiter(webLoginFailureLimit, webLoginFailureWindow, time.Now),
	}
	h.webSessions.onEnd = h.revokeWebDevice
	h.remoteAccess = cfg.RemoteAccess
	if cfg.RemoteAccess != nil {
		cfg.RemoteAccess.mu.Lock()
		cfg.RemoteAccess.sessions = h.webSessions
		cfg.RemoteAccess.mu.Unlock()
	}
	v1 := http.NewServeMux()
	h.registerAgents(v1)
	h.registerMemories(v1)
	h.registerApprovals(v1)
	h.registerDevices(v1)
	h.registerUsage(v1)
	h.registerVault(v1)
	h.registerAuth(v1)
	h.registerAudit(v1)
	h.registerPrivacy(v1)
	h.registerConversations(v1)
	h.registerTasks(v1)
	h.registerEvents(v1)
	h.registerWebSessions(v1)
	h.registerProviderAccounts(v1)
	h.registerProviderModels(v1)
	h.registerRoutines(v1)
	h.registerTools(v1)
	h.registerLicense(v1)
	if h.maestro != nil {
		h.registerMaestro(v1)
	}
	if h.terminal != nil {
		h.registerPTY(v1)
	}
	if h.skillsBook != nil {
		h.registerSkillBook(v1)
	}
	if h.templates != nil {
		h.registerTemplates(v1)
	}
	if h.ade != nil {
		h.registerADE(v1)
	}
	if h.skills != nil {
		h.registerSkills(v1)
	}

	v1.HandleFunc("/v1/remote-connect/owner/", h.need(core.PermWrite, h.handleRemoteConnectOwner))
	root := http.NewServeMux()
	root.HandleFunc("GET /healthz", healthz)
	root.HandleFunc("GET "+remoteConnectStreamPath, h.handleRemoteConnectStream)
	root.HandleFunc("POST /v1/pair", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		h.pair(w, r)
	})
	// The web login exchanges a pairing code for a cookie session, so it is public like
	// /v1/pair; logout is public too, so clearing an expired cookie always works.
	root.HandleFunc("POST /v1/web/session", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		h.createWebSession(w, r)
	})
	root.HandleFunc("DELETE /v1/web/session", h.deleteWebSession)
	root.Handle("/", h.authenticate(v1))
	return allowCORS(cfg.CORSOrigins, root), nil
}

func healthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// principal is the caller of one request: the device behind the token and its scope.
type principal struct {
	deviceID string
	scope    core.DeviceScope
	token    string
	isLocal  bool
}

type principalKey struct{}

func withPrincipal(ctx context.Context, p principal) context.Context {
	return context.WithValue(ctx, principalKey{}, p)
}

func principalOf(ctx context.Context) principal {
	p, _ := ctx.Value(principalKey{}).(principal)
	return p
}

// authenticate resolves the bearer token to a principal. The local token is compared in
// constant time and acts with full scope. Any other token must belong to an active
// device of the configured owner.
func (h *handler) authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		token := bearerToken(r)
		var sess *webSession
		// A cookie session is the second way in. It is checked for origin, CSRF and the
		// route allowlist before its device token is used, so the browser never sees it.
		if token == "" {
			if s, ok := h.webSessionFromRequest(r); ok {
				if !h.authorizeWebSession(w, r, s) {
					return
				}
				if s.remoteID != "" {
					if !h.remoteOrigin(r) || !h.remoteAccess.valid(r.Context(), s.remoteID, s.scope) {
						h.webSessions.removeByKey(s.digest)
						unauthorized(w)
						return
					}
					ctx := withWebSession(r.Context(), s)
					next.ServeHTTP(w, r.WithContext(withPrincipal(ctx, principal{deviceID: s.deviceID, scope: s.scope})))
					return
				}
				sess, token = s, s.token
			}
		}
		if token == "" {
			unauthorized(w)
			return
		}
		if sess != nil {
			r = r.WithContext(withWebSession(r.Context(), sess))
		}
		if h.localToken.Matches(token) {
			next.ServeHTTP(w, r.WithContext(withPrincipal(r.Context(), principal{h.deviceID, core.ScopeFull, token, true})))
			return
		}
		d, err := h.devices.AuthenticateForOwner(r.Context(), h.ownerID, token)
		if err != nil {
			if sess != nil {
				// The device behind the session was revoked: end the session with it.
				h.webSessions.removeByKey(sess.digest)
			}
			if errors.Is(err, core.ErrUnauthorized) {
				unauthorized(w)
				return
			}
			writeServiceError(w, err)
			return
		}
		next.ServeHTTP(w, r.WithContext(withPrincipal(r.Context(), principal{d.ID, d.Scope, token, false})))
	})
}

// need admits a request only when the caller's scope grants perm.
func (h *handler) need(perm core.Permission, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !principalOf(r.Context()).scope.Allows(perm) {
			writeError(w, http.StatusForbidden, codeForbidden, "this device's scope does not allow the action")
			return
		}
		next(w, r)
	}
}

func bearerToken(r *http.Request) string {
	got, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok {
		return ""
	}
	return strings.TrimSpace(got)
}

func unauthorized(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", `Bearer realm="calango"`)
	writeError(w, http.StatusUnauthorized, codeUnauthorized, "missing or invalid bearer token")
}

// decodeJSON reads one JSON object, rejecting unknown fields and trailing data.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	return decodeBody(w, r, dst, false)
}

// decodeOptionalJSON is decodeJSON for routes whose body may be empty.
func decodeOptionalJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	return decodeBody(w, r, dst, true)
}

func decodeBody(w http.ResponseWriter, r *http.Request, dst any, allowEmpty bool) error {
	body := http.MaxBytesReader(w, r.Body, maxBodyBytes)
	dec := json.NewDecoder(body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		if allowEmpty && errors.Is(err, io.EOF) {
			return nil
		}
		return fmt.Errorf("%w: request body: %v", core.ErrInvalidInput, err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return fmt.Errorf("%w: request body must hold a single JSON object", core.ErrInvalidInput)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("api: write response: %v", err)
	}
}
