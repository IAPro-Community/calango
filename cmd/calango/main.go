// Command calango runs the Calango daemon: the HTTP API.
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/IAPro-Community/IAPro-SDK/lease"

	"calango/internal/ade"
	"calango/internal/agents"
	"calango/internal/api"
	"calango/internal/approvals"
	"calango/internal/auth"
	"calango/internal/config"
	"calango/internal/conversations"
	"calango/internal/core"
	"calango/internal/devices"
	"calango/internal/events"
	"calango/internal/gateway"
	"calango/internal/license"
	"calango/internal/maestro"
	"calango/internal/mcpgw"
	"calango/internal/memory"
	"calango/internal/privacy"
	"calango/internal/providers"
	"calango/internal/pty"
	"calango/internal/routines"
	"calango/internal/skills"
	"calango/internal/store"
	"calango/internal/tasks"
	"calango/internal/templates"
	"calango/internal/tools"
	"calango/internal/usage"
	"calango/internal/vault"
	"calango/internal/webui"
)

const (
	localOwnerID         = "owner"
	localDeviceID        = "local-desktop"
	approvalTTL          = 24 * time.Hour
	routineTick          = 30 * time.Second
	maestroCheckInterval = 24 * time.Hour
	licenseCheckInterval = time.Hour
)

// desktopOrigin is the origin of the Electron desktop shell (apps/desktop, scheme app).
const desktopOrigin = "app://calango"

func main() {
	if code, done := answerWithoutDaemon(os.Args[1:], os.Stdout, os.Stderr); done {
		os.Exit(code)
	}
	provisionRemote := len(os.Args) == 2 && os.Args[1] == "remote-provision"
	printingToken := len(os.Args) > 1 && os.Args[1] == "print-token"
	inspectingUsage := len(os.Args) > 1 && os.Args[1] == "usage-pending"
	headless := len(os.Args) > 1 && headlessCommands[os.Args[1]]
	loadConfig := config.Load
	if printingToken || inspectingUsage || headless || provisionRemote {
		loadConfig = config.LoadForPrintToken
	}
	cfg, err := loadConfig()
	if err != nil {
		log.Fatalf("invalid configuration: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if inspectingUsage {
		if len(os.Args) != 2 {
			log.Fatal("usage-pending takes no arguments")
		}
		if err := printPendingUsage(ctx, cfg, os.Stdout); err != nil {
			log.Fatalf("usage-pending: %v", err)
		}
		return
	}
	if printingToken {
		if err := printToken(ctx, cfg); err != nil {
			log.Fatalf("print-token: %v", err)
		}
		return
	}
	if headless {
		code := runHeadless(ctx, cfg, os.Args[1:], os.Stdout, os.Stderr)
		os.Exit(code)
	}
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		if err := healthcheck(ctx, cfg.Addr, &http.Client{}); err != nil {
			log.Fatalf("healthcheck: %v", err)
		}
		return
	}
	prices, err := gateway.LoadPriceTable(cfg.PriceTableFile)
	if err != nil {
		log.Fatalf("invalid price table: %v", err)
	}

	database, err := store.Open(ctx, filepath.Join(cfg.DataDir, "calango.db"))
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	defer func() {
		if err := database.Close(); err != nil {
			log.Printf("close store: %v", err)
		}
	}()

	keys, err := vault.LoadMasterKeys(vaultKeySources(cfg), vault.OSKeyring{})
	if err != nil {
		log.Fatalf("vault master key: %v", err)
	}
	secrets, err := vault.NewService(database, keys, localOwnerID, database, time.Now, core.NewID)
	if err != nil {
		log.Fatalf("vault service: %v", err)
	}
	if provisionRemote {
		if err := provisionRemoteIdentity(ctx, secrets, os.Stdout); err != nil {
			log.Fatal("remote identity provisioning failed")
		}
		return
	}
	rewrapped, err := secrets.Rotate(ctx)
	if err != nil {
		log.Fatalf("vault key rotation stopped after %d secrets: %v", rewrapped, err)
	}
	if rewrapped > 0 {
		log.Printf("vault: re-wrapped %d secrets under master key version %d", rewrapped, keys.Current())
	}
	token, imported, err := loadLocalToken(ctx, cfg, secrets)
	if err != nil {
		log.Fatalf("local api token: %v", err)
	}
	if imported {
		log.Printf("moved the api token from %s into the vault", filepath.Join(cfg.DataDir, auth.TokenFileName))
	}
	localToken, err := auth.NewLocalToken(token, secrets)
	if err != nil {
		log.Fatalf("local api token: %v", err)
	}
	agentSvc, err := agents.NewService(database, time.Now, core.NewID)
	if err != nil {
		log.Fatalf("agents service: %v", err)
	}
	memorySvc, err := memory.NewService(database, time.Now, core.NewID)
	if err != nil {
		log.Fatalf("memory service: %v", err)
	}
	privacySvc, err := privacy.NewService(database, time.Now)
	if err != nil {
		log.Fatalf("privacy service: %v", err)
	}
	discoverySvc, err := privacy.NewDiscoveryService(database)
	if err != nil {
		log.Fatalf("discovery service: %v", err)
	}
	go memorySvc.RunPurge(ctx, func(removed int64, err error) {
		if err != nil {
			log.Printf("memory purge: %v", err)
			return
		}
		if removed > 0 {
			log.Printf("memory purge: removed %d expired memories", removed)
		}
	})
	approvalSvc, err := approvals.NewService(database, approvalTTL, time.Now, core.NewID)
	if err != nil {
		log.Fatalf("approvals service: %v", err)
	}
	toolsSvc, err := tools.NewService(database, time.Now, core.NewID)
	if err != nil {
		log.Fatalf("tools service: %v", err)
	}
	defer toolsSvc.Close()
	mcpURL, err := mcpgw.LoopbackURL(cfg.Addr)
	if err != nil {
		log.Fatalf("mcp endpoint: %v", err)
	}
	mcpResults, err := mcpgw.NewResults(database, keys, mcpgw.DefaultResultTTL, time.Now)
	if err != nil {
		log.Fatalf("mcp results: %v", err)
	}
	mcpGW, err := mcpgw.New(mcpgw.Config{Tools: toolsSvc, Approvals: approvalSvc, Runs: database, Memory: memorySvc, Results: mcpResults, URL: mcpURL})
	if err != nil {
		log.Fatalf("mcp gateway: %v", err)
	}
	rotated, unreadable, err := mcpResults.Rotate(ctx, localOwnerID)
	if err != nil {
		// A repository failure is fatal: nothing can be verified. An unreadable
		// envelope is not, and comes back in unreadable instead.
		log.Fatalf("approval result key rotation stopped after %d results: %v", rotated, err)
	}
	if rotated > 0 {
		log.Printf("mcp: re-wrapped %d approval results under master key version %d", rotated, keys.Current())
	}
	for _, approvalID := range unreadable {
		log.Printf("mcp: approval result %s cannot be opened and was not rotated; an operator must review it", approvalID)
		at := time.Now().UTC()
		id, idErr := core.NewID(at)
		if idErr != nil {
			log.Printf("mcp: audit id for skipped approval result %s: %v", approvalID, idErr)
			continue
		}
		ev := core.AuditEvent{
			ID: id, At: at, ActorKind: "system",
			Action: "approval_result.rotation_skipped", Subject: approvalID,
			Facts: map[string]any{"reason": "envelope_unreadable"},
		}
		if err := database.AppendAudit(ctx, ev); err != nil {
			log.Printf("mcp: audit skipped approval result %s: %v", approvalID, err)
		}
	}
	go mcpResults.RunPurge(ctx, func(removed int64, err error) {
		if err != nil {
			log.Printf("approval result purge: %v", err)
			return
		}
		if removed > 0 {
			log.Printf("approval result purge: removed %d expired results", removed)
		}
	})
	approvalSvc.SetExecutor(core.ActionConnectorWrite, mcpGW.Execute)
	devicesSvc, err := devices.NewService(database, time.Now, core.NewID)
	if err != nil {
		log.Fatalf("devices service: %v", err)
	}
	usageSvc, err := usage.NewService(database)
	if err != nil {
		log.Fatalf("usage service: %v", err)
	}
	workDir := filepath.Join(cfg.DataDir, "workspace")
	if err := os.MkdirAll(workDir, 0o700); err != nil {
		log.Fatalf("conversations workspace: %v", err)
	}
	hub := events.NewHub()
	var leaseStore lease.Store = database.AccountLeases()
	if dir := os.Getenv("IAPRO_SHARED_LEASE_DIR"); dir != "" {
		if !filepath.IsAbs(dir) {
			log.Fatal("IAPRO_SHARED_LEASE_DIR must be absolute")
		}
		leaseStore, err = lease.NewFileStore(dir)
		if err != nil {
			log.Fatal("unavailable or insecure shared lease directory")
		}
	}
	providerSvc, err := providers.NewService(providers.Config{
		Repo:             database,
		Secrets:          secrets,
		CodexBin:         "codex",
		CodexWorkDir:     workDir,
		ClaudeBin:        "claude",
		ClaudeWorkDir:    workDir,
		AccountsDir:      filepath.Join(cfg.DataDir, "accounts"),
		CapacityInterval: cfg.CapacityInterval,
		CapacityOwner:    localOwnerID,
		RoutingAllowed:   cfg.CapacityRoutingAllowed,
		LeaseStore:       leaseStore,
		Prices:           prices,
		OnCapacity: func(owner string, view providers.CapacityView) {
			hub.Publish(events.Event{Type: events.TypeCapacityChanged, OwnerID: owner, Data: view})
		},
		AnthropicBaseURL: cfg.AnthropicBaseURL,
		Now:              time.Now,
		NewID:            core.NewID,
	})
	if err != nil {
		log.Fatalf("provider accounts: %v", err)
	}
	resolve := func(ctx context.Context, name string) (gateway.Provider, error) {
		return providerSvc.Resolve(ctx, localOwnerID, name)
	}
	gw, err := gateway.New(gateway.Config{
		Ledger:  database,
		Resolve: resolve,
		Prices:  prices,
		Now:     time.Now,
		NewID:   core.NewID,
	})
	if err != nil {
		log.Fatalf("gateway: %v", err)
	}
	capacityCtx, stopCapacity := context.WithCancel(ctx)
	capacityDone := make(chan struct{})
	go func() {
		defer close(capacityDone)
		providerSvc.RunCapacity(capacityCtx)
	}()
	defer func() {
		stopCapacity()
		<-capacityDone
	}()
	maestroManager, err := maestro.New(maestro.Config{
		DataDir: cfg.DataDir,
		ActiveRuns: func(ctx context.Context) (bool, error) {
			agentViews, err := agentSvc.List(ctx, localOwnerID)
			if err != nil {
				return false, err
			}
			for _, agent := range agentViews {
				count, err := database.CountActiveAgentRuns(ctx, agent.ID)
				if err != nil {
					return false, err
				}
				if count > 0 {
					return true, nil
				}
			}
			return false, nil
		},
		Audit: func(ctx context.Context, from, to string, automatic bool, result string) error {
			id, err := core.NewID(time.Now())
			if err != nil {
				return err
			}
			return database.AppendAudit(ctx, core.AuditEvent{
				ID: id, At: time.Now(), ActorKind: "system",
				Action: "maestro.version_switch", Subject: "maestro",
				Facts: map[string]any{"from": from, "to": to, "auto": automatic, "result": result},
			})
		},
	})
	if err != nil {
		log.Fatalf("maestro manager: %v", err)
	}
	convSvc, err := conversations.NewService(conversations.Config{
		Repo:           database,
		Gateway:        gw,
		CapacityRouter: providerSvc,
		Memory:         memorySvc,
		Now:            time.Now,
		NewID:          core.NewID,
		Events:         hub,
		MaestroHome:    maestroManager.CodexHome,
		Tools:          mcpGW,
	})
	if err != nil {
		log.Fatalf("conversations service: %v", err)
	}
	tasksSvc, err := tasks.NewService(database, time.Now, core.NewID)
	if err != nil {
		log.Fatalf("tasks service: %v", err)
	}
	if n, err := approvalSvc.Reconcile(ctx); err != nil {
		log.Fatalf("approvals reconcile: %v", err)
	} else if n > 0 {
		log.Printf("approvals: closed %d approved actions without receipt", n)
	}
	go runApprovalSweep(ctx, approvalSvc, approvalSweepInterval, func(n int, err error) {
		if err != nil {
			log.Printf("approvals sweep: %v", err)
			return
		}
		if n > 0 {
			log.Printf("approvals: expired %d pending approvals", n)
		}
	})
	if err := convSvc.Start(ctx); err != nil {
		log.Fatalf("conversations start: %v", err)
	}
	routinesSvc, err := routines.NewService(database, cfg.NodeRole, time.Local, routines.NewChatExecutor(convSvc), func(ev routines.Event) {
		hub.Publish(events.Event{Type: ev.Kind, OwnerID: ev.OwnerID, Data: ev})
	}, time.Now, core.NewID)
	if err != nil {
		log.Fatalf("routines service: %v", err)
	}
	if n, err := routinesSvc.Start(ctx); err != nil {
		log.Fatalf("routines start: %v", err)
	} else if n > 0 {
		log.Printf("routines: requeued %d interrupted occurrences", n)
	}
	go routinesSvc.Run(ctx, routineTick, func(err error) { log.Printf("routines: %v", err) })
	maestroCtx, stopMaestro := context.WithCancel(ctx)
	maestroDone := make(chan struct{})
	go func() {
		defer close(maestroDone)
		runMaestroScheduler(maestroCtx, maestroManager, hub)
	}()
	defer func() {
		stopMaestro()
		<-maestroDone
	}()
	licenseMgr := newLicenseManager(cfg)
	go runLicenseWatch(ctx, licenseMgr)

	adeSvc, err := ade.NewService(ade.Config{
		Repo: database, Now: time.Now, NewID: core.NewID,
		Root:         cfg.ProjectsRoot,
		WorktreesDir: filepath.Join(cfg.DataDir, "worktrees"),
		Audit: func(ctx context.Context, ownerID, action, target string, facts map[string]any) {
			id, err := core.NewID(time.Now())
			if err != nil {
				return
			}
			if facts == nil {
				facts = map[string]any{}
			}
			if err := database.AppendAudit(ctx, core.AuditEvent{
				ID: id, At: time.Now(), ActorKind: "owner", ActorID: ownerID,
				Action: action, Subject: target, Facts: facts,
			}); err != nil {
				log.Printf("ade audit: %v", err)
			}
		},
	})
	if err != nil {
		log.Fatalf("ade service: %v", err)
	}
	terminal, err := newTerminal(workDir, database, adeSvc)
	if err != nil {
		log.Fatalf("terminal: %v", err)
	}
	// Kills every terminal process tree before the store closes (defers run in reverse).
	defer func() { _ = terminal.Close() }()
	skillLib := newSkillLibrary(cfg, database)
	skillBook, err := skills.NewProposalService(skills.ProposalConfig{
		Repo: database, Now: time.Now, NewID: core.NewID,
		Audit: func(ctx context.Context, action, subject string, facts map[string]any) error {
			id, err := core.NewID(time.Now())
			if err != nil {
				return err
			}
			return database.AppendAudit(ctx, core.AuditEvent{
				ID: id, At: time.Now(), ActorKind: "owner", ActorID: localOwnerID,
				Action: action, Subject: subject, Facts: facts,
			})
		},
	})
	if err != nil {
		log.Fatalf("skills book: %v", err)
	}
	if n, err := skillBook.ExpireProposals(ctx); err != nil {
		log.Printf("skills: expire proposals: %v", err)
	} else if n > 0 {
		log.Printf("skills: expired %d stale proposals", n)
	}

	// Web sessions do not survive a restart, so their paired devices are revoked now.
	if n, err := devicesSvc.RevokePlatform(ctx, localOwnerID, localOwnerID, "web"); err != nil {
		log.Printf("web devices: %v", err)
	} else if n > 0 {
		log.Printf("web devices: revoked %d left from the previous run", n)
	}
	templateSvc, err := templates.NewService(templates.Config{
		Repo: database, Now: time.Now, NewID: core.NewID, Loc: time.Local,
		Audit: func(ctx context.Context, action, subject string, facts map[string]any) error {
			id, err := core.NewID(time.Now())
			if err != nil {
				return err
			}
			return database.AppendAudit(ctx, core.AuditEvent{
				ID: id, At: time.Now(), ActorKind: "owner", ActorID: localOwnerID,
				Action: action, Subject: subject, Facts: facts,
			})
		},
	})
	if err != nil {
		log.Fatalf("templates service: %v", err)
	}
	apiConfig := api.Config{
		Agents:         agentSvc,
		Accounts:       providerSvc,
		Memories:       memorySvc,
		Approvals:      approvalSvc,
		Devices:        devicesSvc,
		Usage:          usageSvc,
		Vault:          secrets,
		Audit:          database,
		Privacy:        privacySvc,
		Discovery:      discoverySvc,
		Conversations:  convSvc,
		Events:         hub,
		Routines:       routinesSvc,
		Tasks:          tasksSvc,
		Maestro:        maestroManager,
		Skills:         skillLib,
		SkillsBook:     skillBook,
		Templates:      templateSvc,
		ADE:            adeSvc,
		Tools:          toolsSvc,
		Terminal:       terminal,
		License:        licenseMgr,
		Token:          localToken,
		OwnerID:        localOwnerID,
		DeviceID:       localDeviceID,
		TrustedProxies: cfg.TrustedProxies,
		CORSOrigins:    []string{desktopOrigin},
	}
	webOn, err := webEnabled(cfg.Addr)
	if err != nil {
		log.Fatalf("web ui: %v", err)
	}
	if cfg.RemoteConnectEnabled {
		if !webOn {
			log.Fatal("remote connection requires the web client")
		}
		closeRemote, err := startRemote(ctx, cfg, database, secrets, &apiConfig)
		if err != nil {
			log.Fatal("remote connection unavailable: check identity, enrollment and tunnel configuration")
		}
		defer closeRemote()
	}
	handler, err := api.NewHandler(apiConfig)
	if err != nil {
		log.Fatalf("api handler: %v", err)
	}
	root := http.NewServeMux()
	root.Handle(mcpgw.Path, mcpGW.Handler())
	// O cliente Web é servido pelo próprio daemon, na mesma origem da API (#204). A rota
	// é própria e o binário continua sendo um arquivo só: os assets vão embutidos. Só
	// entra em serviço no loopback (ou com CALANGO_WEB=1), porque o Web espera um proxy
	// com TLS na frente (DEV/WEB_PILOTO.md).
	if webOn {
		root.Handle("/web", http.RedirectHandler("/web/", http.StatusMovedPermanently))
		root.Handle("/web/", http.StripPrefix("/web", webui.Handler()))
		log.Printf("web client enabled at /web/ (same origin as the API)")
	}
	root.Handle("/", handler)

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           root,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		// Hijacked WebSockets outlive Shutdown, so end the terminals first.
		_ = terminal.Close()
		_ = srv.Shutdown(shutdownCtx)
	}()

	log.Printf("calango listening on %s (api token in the vault)", cfg.Addr)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}

// newSkillLibrary opens the imported skills library under <data-dir>/skills. Discovery
// reads only cfg.SkillRoots. A library that cannot open is logged and its routes stay
// off, so a damaged index never blocks the daemon.
func newSkillLibrary(cfg config.Config, database *store.Store) *skills.Library {
	roots := make([]skills.Root, 0, len(cfg.SkillRoots))
	for _, r := range cfg.SkillRoots {
		roots = append(roots, skills.Root{Origin: skills.Origin(r.Origin), Path: r.Path})
	}
	lib, err := skills.New(skills.Config{
		Dir:   filepath.Join(cfg.DataDir, "skills"),
		Roots: roots,
		Now:   time.Now,
		Audit: func(ctx context.Context, action, subject string, facts map[string]any) error {
			id, err := core.NewID(time.Now())
			if err != nil {
				return err
			}
			if err := database.AppendAudit(ctx, core.AuditEvent{
				ID: id, At: time.Now(), ActorKind: "owner", ActorID: localOwnerID,
				Action: action, Subject: subject, Facts: facts,
			}); err != nil {
				log.Printf("skills: audit %s: %v", action, err)
				return err
			}
			return nil
		},
	})
	if err != nil {
		log.Printf("skills library disabled: %v", err)
		return nil
	}
	return lib
}

func newLicenseManager(cfg config.Config) *license.Manager {
	key, source, err := license.ResolvePublicKey(cfg.LicensePublicKey)
	if err != nil {
		log.Printf("license: public key unusable, running Free: %v", err)
		key, source = nil, license.KeySourceNone
	}
	if source == license.KeySourceEmbedded && cfg.LicensePublicKey != "" {
		log.Printf("license: CALANGO_LICENSE_PUBLIC_KEY ignored; this build embeds the license key")
	}
	mgr, err := license.NewManager(cfg.LicenseFile, key, time.Now)
	if err != nil {
		// Only a programming error reaches here: path and clock are always set.
		log.Fatalf("license manager: %v", err)
	}
	return mgr
}

// runLicenseWatch logs the license state at startup and whenever it changes, so an
// expiry or downgrade is visible in the node log. It never stops the node.
func runLicenseWatch(ctx context.Context, mgr *license.Manager) {
	var last license.State
	check := func() {
		st := mgr.Status()
		if st.State == last {
			return
		}
		last = st.State
		switch st.State {
		case license.StateActive:
			log.Printf("license: %s plan active until %s", st.Plan, st.Claims.Expires().Format(time.RFC3339))
		case license.StateGrace:
			log.Printf("license: expired at %s; %s plan kept until %s, renew to avoid the Free plan",
				st.Claims.Expires().Format(time.RFC3339), st.Plan, st.Claims.GraceEnds().Format(time.RFC3339))
		case license.StateExpired:
			log.Printf("license: tolerance ended at %s; running Free, no data was removed", st.Claims.GraceEnds().Format(time.RFC3339))
		case license.StateInvalid:
			log.Printf("license: %s refused (%s); running Free, no data was removed", mgr.Path(), st.Reason)
		case license.StateNone:
			log.Printf("license: none installed; running Free")
		}
	}
	check()
	ticker := time.NewTicker(licenseCheckInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			check()
		}
	}
}

func runMaestroScheduler(ctx context.Context, manager *maestro.Manager, hub *events.Hub) {
	check := func() {
		status, err := manager.Status(ctx)
		if err != nil {
			log.Printf("maestro status unavailable")
			return
		}
		if status.AutoUpdate {
			installed, err := manager.RunAutoUpdate(ctx)
			if err != nil {
				log.Printf("maestro automatic update failed: %v", err)
				hub.Publish(events.Event{Type: events.TypeMaestroUpdateFailed, OwnerID: localOwnerID, Data: map[string]string{"result": "failed"}})
				return
			}
			if installed != nil {
				status, err := manager.Status(ctx)
				if err != nil {
					log.Printf("maestro status after update unavailable")
					return
				}
				hub.Publish(events.Event{Type: events.TypeMaestroUpdated, OwnerID: localOwnerID, Data: status})
			}
			return
		}
		release, err := manager.CheckUpdate(ctx)
		if err != nil {
			log.Printf("maestro registry check failed")
			return
		}
		if release != nil {
			hub.Publish(events.Event{Type: events.TypeMaestroUpdateAvailable, OwnerID: localOwnerID, Data: *release})
		}
	}
	check()
	ticker := time.NewTicker(maestroCheckInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			check()
		}
	}
}

// newTerminal builds the integrated terminal (F4-T03). Shells start only inside the
// daemon workspace, with a filtered environment, and every open and close is audited
// without any terminal content.
func newTerminal(workDir string, database *store.Store, adeSvc *ade.Service) (*pty.Manager, error) {
	dirs, err := pty.NewRootDir(workDir)
	if err != nil {
		return nil, err
	}
	resolver := pty.DirResolver(dirs)
	if adeSvc != nil {
		resolver = ade.CombinedDirs{Workspace: dirs, Service: adeSvc}
	}
	return pty.NewManager(pty.Config{
		Dirs: resolver,
		OnEvent: func(ev pty.Event) {
			id, err := core.NewID(time.Now())
			if err != nil {
				log.Printf("terminal audit: %v", err)
				return
			}
			facts := map[string]any{"session": ev.Info.ID[:8], "shell": filepath.Base(ev.Info.Shell)}
			if rel, err := filepath.Rel(dirs.Root(), ev.Info.Dir); err == nil {
				facts["cwd"] = filepath.ToSlash(rel)
			} else if adeSvc != nil {
				facts["cwd"] = "(project)"
			}
			if ev.Action == pty.ActionClosed {
				facts["reason"] = ev.Reason
				facts["exit_code"] = ev.ExitCode
			}
			if err := database.AppendAudit(context.Background(), core.AuditEvent{
				ID: id, At: time.Now(), ActorKind: "device", ActorID: ev.Info.DeviceID,
				Action: ev.Action, Subject: "terminal", Facts: facts,
			}); err != nil {
				log.Printf("terminal audit: %v", err)
			}
		},
	})
}
