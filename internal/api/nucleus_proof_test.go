package api

// Integrated proof of the nucleus (issue #31, gate G0) over the real HTTP API:
// conversation with a fake provider, idempotent routine, approval with a durable
// receipt and sealed result across a restart, denial without effect, audit chain
// and recorded consumption. No provider, network or paid service is used.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"calango/internal/agents"
	"calango/internal/approvals"
	"calango/internal/audit"
	"calango/internal/auth"
	"calango/internal/conversations"
	"calango/internal/core"
	"calango/internal/devices"
	"calango/internal/events"
	"calango/internal/gateway"
	"calango/internal/license"
	"calango/internal/mcpgw"
	"calango/internal/memory"
	"calango/internal/providers"
	"calango/internal/routines"
	"calango/internal/store"
	"calango/internal/tasks"
	"calango/internal/tools"
	"calango/internal/usage"
	"calango/internal/vault"
)

const proofModel = "claude-test"

// proofClock is a movable clock shared by the services of one proof environment.
type proofClock struct {
	mu sync.Mutex
	at time.Time
}

func (c *proofClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.at
}

func (c *proofClock) Set(at time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.at = at
}

// proofProvider is the fake model: it streams two chunks and reports tokens.
type proofProvider struct {
	calls atomic.Int64
	// failNext makes the next N calls fail before any output; failed counts them.
	failNext atomic.Int64
	failed   atomic.Int64
	gate     atomic.Pointer[proofProviderGate]
}

// proofProviderGate holds a real gateway turn open for approval/cancellation
// assertions. Cleanup releases it even when an assertion fails.
type proofProviderGate struct {
	started chan struct{}
	release chan struct{}
}

// failNextCalls arms the fake to fail the next n calls with a transient error.
func (p *proofProvider) failNextCalls(n int64) { p.failNext.Store(n) }

func (p *proofProvider) Name() string { return core.ProviderKeyOf("anthropic", "default") }

func (p *proofProvider) Complete(ctx context.Context, _ gateway.Request, stream func(gateway.Chunk)) (gateway.Usage, error) {
	if err := ctx.Err(); err != nil {
		return gateway.Usage{}, err
	}
	for {
		left := p.failNext.Load()
		if left <= 0 {
			break
		}
		if p.failNext.CompareAndSwap(left, left-1) {
			p.failed.Add(1)
			return gateway.Usage{}, errors.New("provedor de teste indisponível")
		}
	}
	p.calls.Add(1)
	if gate := p.gate.Load(); gate != nil {
		select {
		case gate.started <- struct{}{}:
		case <-ctx.Done():
			return gateway.Usage{}, ctx.Err()
		}
		select {
		case <-gate.release:
		case <-ctx.Done():
			return gateway.Usage{}, ctx.Err()
		}
	}
	if stream != nil {
		stream(gateway.Chunk{Text: "Olá"})
		stream(gateway.Chunk{Text: ", tudo bem?"})
	}
	return gateway.Usage{TokensIn: 12, TokensOut: 7}, nil
}

// proofRemote is the external connector behind the MCP gateway. It counts the writes
// that really reached it, which is the evidence of a single effect.
func proofRemote(t *testing.T) (*httptest.Server, *atomic.Int64) {
	t.Helper()
	var calls atomic.Int64
	srv := mcp.NewServer(&mcp.Implementation{Name: "notes", Version: "1"}, nil)
	schema := map[string]any{"type": "object"}
	srv.AddTool(&mcp.Tool{Name: "create_note", Description: "writes a note", InputSchema: schema},
		func(_ context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			calls.Add(1)
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "created " + string(req.Params.Arguments)}}}, nil
		})
	ts := httptest.NewServer(mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return srv }, nil))
	t.Cleanup(ts.Close)
	return ts, &calls
}

// proofEnv is one running daemon: store, services, MCP gateway and the real HTTP
// server that mounts both the API and /mcp, as cmd/calango does.
type proofEnv struct {
	dir       string
	clock     *proofClock
	store     *store.Store
	approvals *approvals.Service
	conv      *conversations.Service
	routines  *routines.Service
	mcp       *mcpgw.Gateway
	tools     *tools.Service
	hub       *events.Hub
	provider  *proofProvider
	server    *httptest.Server
	client    *http.Client
	agentID   string
	accountID string
}

func newProofEnv(t *testing.T, dir string, clock *proofClock, seed bool) *proofEnv {
	t.Helper()
	ctx := context.Background()
	database, err := store.Open(ctx, filepath.Join(dir, "calango.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })

	keys, err := vault.NewMasterKeys(map[int][]byte{1: bytes.Repeat([]byte{0x33}, 32)})
	if err != nil {
		t.Fatalf("master keys: %v", err)
	}
	secrets, err := vault.NewService(database, keys, testOwner, database, clock.Now, core.NewID)
	if err != nil {
		t.Fatalf("vault: %v", err)
	}
	agentSvc, err := agents.NewService(database, clock.Now, core.NewID)
	if err != nil {
		t.Fatalf("agents: %v", err)
	}
	memorySvc, err := memory.NewService(database, clock.Now, core.NewID)
	if err != nil {
		t.Fatalf("memory: %v", err)
	}
	approvalSvc, err := approvals.NewService(database, approvals.DefaultTTL, clock.Now, core.NewID)
	if err != nil {
		t.Fatalf("approvals: %v", err)
	}
	devicesSvc, err := devices.NewService(database, clock.Now, core.NewID)
	if err != nil {
		t.Fatalf("devices: %v", err)
	}
	usageSvc, err := usage.NewService(database)
	if err != nil {
		t.Fatalf("usage: %v", err)
	}
	providerSvc, err := providers.NewService(providers.Config{
		Repo: database, Secrets: secrets, CodexBin: "codex", CodexWorkDir: t.TempDir(),
		AccountsDir: t.TempDir(), Now: clock.Now, NewID: core.NewID,
	})
	if err != nil {
		t.Fatalf("providers: %v", err)
	}
	toolsSvc, err := tools.NewService(database, clock.Now, core.NewID)
	if err != nil {
		t.Fatalf("tools: %v", err)
	}
	t.Cleanup(toolsSvc.Close)

	env := &proofEnv{dir: dir, clock: clock, store: database, approvals: approvalSvc, hub: events.NewHub(), tools: toolsSvc}
	env.provider = &proofProvider{}
	env.accountID = "acct" + strings.Repeat("0", 22)
	if seed {
		if err := database.InsertProviderAccount(ctx, core.ProviderAccount{
			ID: env.accountID, OwnerID: testOwner, Kind: "anthropic", Label: "default",
			CreatedAt: clock.Now(), UpdatedAt: clock.Now(),
		}); err != nil {
			t.Fatalf("seed account: %v", err)
		}
		view, err := agentSvc.Create(ctx, testOwner, core.Agent{
			Name: "Calango", TokenLimitMonth: 1_000_000,
			Providers: []core.ProviderRef{{AccountID: env.accountID, Kind: "anthropic", Label: "default", Model: proofModel}},
		})
		if err != nil {
			t.Fatalf("create agent: %v", err)
		}
		env.agentID = view.ID
	} else {
		list, err := database.ListAgents(ctx, testOwner)
		if err != nil || len(list) != 1 {
			t.Fatalf("agents after restart = %d, %v", len(list), err)
		}
		env.agentID = list[0].ID
	}

	// The real gateway records budget, usage and cost around the fake provider.
	prices := gateway.PriceTable{
		Version: "proof-1",
		Models: map[string]gateway.Price{
			core.ProviderKeyOf("anthropic", "default") + "/" + proofModel: {InputPerMillion: 3_000_000, OutputPerMillion: 15_000_000},
		},
	}
	gw, err := gateway.New(gateway.Config{
		Ledger: database,
		Resolve: func(context.Context, string) (gateway.Provider, error) {
			return env.provider, nil
		},
		Prices: prices, Now: clock.Now, NewID: core.NewID,
	})
	if err != nil {
		t.Fatalf("gateway: %v", err)
	}

	// One real listener serves the API and the MCP endpoint, so the gateway URL is
	// known before its handler is built, exactly as the daemon does.
	ts := httptest.NewUnstartedServer(nil)
	address := "http://" + ts.Listener.Addr().String()
	results, err := mcpgw.NewResults(database, keys, time.Hour, clock.Now)
	if err != nil {
		t.Fatalf("mcp results: %v", err)
	}
	mcpGW, err := mcpgw.New(mcpgw.Config{
		Tools: toolsSvc, Approvals: approvalSvc, Runs: database, Memory: memorySvc,
		Results: results, URL: address + mcpgw.Path, WaitWindow: 150 * time.Millisecond,
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	if err != nil {
		t.Fatalf("mcp gateway: %v", err)
	}
	approvalSvc.SetExecutor(core.ActionConnectorWrite, mcpGW.Execute)
	env.mcp = mcpGW

	convSvc, err := conversations.NewService(conversations.Config{
		Repo: database, Gateway: gw, Memory: memorySvc, Tools: mcpGW,
		Events: env.hub, Now: clock.Now, NewID: core.NewID,
	})
	if err != nil {
		t.Fatalf("conversations: %v", err)
	}
	env.conv = convSvc
	if n, err := approvalSvc.Reconcile(ctx); err != nil {
		t.Fatalf("approvals reconcile: %v", err)
	} else if n != 0 {
		t.Fatalf("reconcile closed %d approvals at startup", n)
	}
	if err := convSvc.Start(ctx); err != nil {
		t.Fatalf("conversations start: %v", err)
	}

	routineSvc, err := routines.NewService(database, core.RunOnPC, time.UTC,
		routines.NewChatExecutor(convSvc), nil, clock.Now, core.NewID)
	if err != nil {
		t.Fatalf("routines: %v", err)
	}
	env.routines = routineSvc
	if _, err := routineSvc.Start(ctx); err != nil {
		t.Fatalf("routines start: %v", err)
	}

	localToken, err := auth.NewLocalToken(testToken, secrets)
	if err != nil {
		t.Fatalf("local token: %v", err)
	}
	licenseMgr, err := license.NewManager(filepath.Join(dir, "calango.license"), nil, clock.Now)
	if err != nil {
		t.Fatalf("license: %v", err)
	}
	taskSvc, err := tasks.NewService(database, clock.Now, core.NewID)
	if err != nil {
		t.Fatalf("tasks: %v", err)
	}
	handler, err := NewHandler(Config{
		Agents: agentSvc, Accounts: providerSvc, Memories: memorySvc, Approvals: approvalSvc,
		Devices: devicesSvc, Usage: usageSvc, Vault: secrets, Audit: database,
		Conversations: convSvc, Events: env.hub, Routines: routineSvc, Tools: toolsSvc,
		Tasks:   taskSvc,
		License: licenseMgr, Token: localToken, OwnerID: testOwner, DeviceID: testDeviceID,
	})
	if err != nil {
		t.Fatalf("api handler: %v", err)
	}
	root := http.NewServeMux()
	root.Handle(mcpgw.Path, mcpGW.Handler())
	root.Handle("/", handler)
	ts.Config.Handler = root
	ts.Start()
	env.server = ts
	env.client = ts.Client()
	env.client.Timeout = 10 * time.Second
	t.Cleanup(func() {
		toolsSvc.Close()
		convSvc.Wait()
		ts.CloseClientConnections()
		ts.Close()
	})
	return env
}

// stop simulates a daemon restart: sessions end, the server stops and the store closes.
func (e *proofEnv) stop(t *testing.T) {
	t.Helper()
	e.conv.Wait()
	e.tools.Close()
	e.server.CloseClientConnections()
	e.server.Close()
	e.client.CloseIdleConnections()
	if err := e.store.Close(); err != nil {
		t.Fatalf("close store: %v", err)
	}
}

// do performs one API request with the local token.
func (e *proofEnv) do(t *testing.T, method, path, body string, headers ...[2]string) *httptest.ResponseRecorder {
	t.Helper()
	req, err := http.NewRequest(method, e.server.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+testToken)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for _, h := range headers {
		req.Header.Set(h[0], h[1])
	}
	resp, err := e.client.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read %s %s: %v", method, path, err)
	}
	rec := httptest.NewRecorder()
	rec.Code = resp.StatusCode
	rec.Body.Write(raw)
	return rec
}

func proofDecode[T any](t *testing.T, rec *httptest.ResponseRecorder, want int) T {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("status = %d, want %d; body %s", rec.Code, want, rec.Body.String())
	}
	var out T
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode %s: %v", rec.Body.String(), err)
	}
	return out
}

// proofToolResult is the JSON-RPC result of a stateless tools/call.
type proofToolResult struct {
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
	IsError bool `json:"isError"`
}

// proofCallTool sends one stateless tools/call over the same HTTP endpoint a model CLI
// uses. It avoids a long-lived session, so a daemon restart has nothing to hang on.
func proofCallTool(t *testing.T, env *proofEnv, token, name string, args map[string]any) (string, bool) {
	t.Helper()
	body, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "tools/call",
		"params": map[string]any{"name": name, "arguments": args},
	})
	if err != nil {
		t.Fatalf("encode call: %v", err)
	}
	req, err := http.NewRequest(http.MethodPost, env.server.URL+mcpgw.Path, bytes.NewReader(body))
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	resp, err := env.client.Do(req)
	if err != nil {
		t.Fatalf("mcp call %s: %v", name, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read mcp call: %v", err)
	}
	var out struct {
		Result *proofToolResult `json:"result"`
		Error  *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("decode mcp call %s: %v (%s)", name, err, raw)
	}
	if out.Error != nil {
		t.Fatalf("mcp call %s: %s", name, out.Error.Message)
	}
	if out.Result == nil || len(out.Result.Content) == 0 {
		t.Fatalf("mcp call %s: empty result (%s)", name, raw)
	}
	return out.Result.Content[0].Text, out.Result.IsError
}

// TestNucleusProofConversationStreamsAndRecordsUsage proves criterion 1 and the
// consumption part of criterion 5 through the real API.
func TestNucleusProofConversationStreamsAndRecordsUsage(t *testing.T) {
	dir := t.TempDir()
	clock := &proofClock{at: time.Date(2026, 5, 10, 12, 0, 0, 0, time.UTC)}
	env := newProofEnv(t, dir, clock, true)

	conv := proofDecode[conversationResponse](t,
		env.do(t, http.MethodPost, "/v1/conversations",
			fmt.Sprintf(`{"agent_id":%q,"title":"prova do núcleo"}`, env.agentID)), http.StatusCreated)

	sub := env.hub.Subscribe(testOwner)
	defer sub.Close()

	sent := proofDecode[sendMessageResponse](t,
		env.do(t, http.MethodPost, "/v1/conversations/"+conv.ID+"/messages",
			`{"body":"Olá, como você está?"}`, [2]string{"Idempotency-Key", "proof-message-1"}), http.StatusCreated)
	if sent.Run.ID == "" {
		t.Fatal("send returned no run")
	}

	detail := waitProofRun(t, env, sent.Run.ID)
	if detail.Status != string(core.RunDone) {
		t.Fatalf("run status = %s, want done", detail.Status)
	}
	var reply strings.Builder
	chunks := 0
	for _, st := range detail.Steps {
		if st.Kind != string(core.StepText) {
			continue
		}
		var payload struct {
			Text string `json:"text"`
		}
		if err := json.Unmarshal([]byte(st.Payload), &payload); err != nil {
			t.Fatalf("decode step: %v", err)
		}
		reply.WriteString(payload.Text)
		chunks++
	}
	if reply.String() != "Olá, tudo bem?" || chunks != 2 {
		t.Fatalf("reply = %q in %d chunks; want two streamed chunks", reply.String(), chunks)
	}

	// The same chunks were published for connected clients, in order.
	var streamed []string
	deadline := time.After(2 * time.Second)
	for len(streamed) < 2 {
		select {
		case ev, ok := <-sub.C:
			if !ok {
				t.Fatal("event subscription closed early")
			}
			if ev.Type != events.TypeRunStep {
				continue
			}
			step, ok := ev.Data.(core.Step)
			if !ok || step.Kind != core.StepText {
				continue
			}
			var payload struct {
				Text string `json:"text"`
			}
			if err := json.Unmarshal([]byte(step.Payload), &payload); err != nil {
				t.Fatalf("decode event step: %v", err)
			}
			streamed = append(streamed, payload.Text)
		case <-deadline:
			t.Fatalf("streamed chunks = %v, want two", streamed)
		}
	}
	if strings.Join(streamed, "") != "Olá, tudo bem?" {
		t.Fatalf("streamed chunks = %v", streamed)
	}

	rows := proofDecode[[]usageRow](t, env.do(t, http.MethodGet, "/v1/usage", ""), http.StatusOK)
	if len(rows) != 1 {
		t.Fatalf("usage rows = %+v, want one", rows)
	}
	if rows[0].TokensIn != 12 || rows[0].TokensOut != 7 || rows[0].CostKnownMicros != 141 || rows[0].CostMicros != 141 || rows[0].CostEstimatedMicros != 0 || rows[0].UnknownCostRows != 0 {
		t.Fatalf("usage row = %+v, want 12/7 tokens with 141 USD micros calculated from the synthetic tariff", rows[0])
	}
	if env.provider.calls.Load() != 1 {
		t.Fatalf("provider calls = %d, want 1", env.provider.calls.Load())
	}
}

// TestNucleusProofRoutineRunsOnce proves criterion 2: a daily routine created by the
// API runs exactly once when two ticks race for the same scheduled time.
func TestNucleusProofRoutineRunsOnce(t *testing.T) {
	dir := t.TempDir()
	start := time.Date(2026, 5, 10, 12, 0, 0, 0, time.UTC)
	clock := &proofClock{at: start}
	env := newProofEnv(t, dir, clock, true)

	created := proofDecode[routineResponse](t,
		env.do(t, http.MethodPost, "/v1/routines",
			fmt.Sprintf(`{"agent_id":%q,"name":"Resumo diário","prompt":"Resuma meu dia","trigger_kind":"cron","schedule":"0 7 * * *","run_on":"pc"}`, env.agentID)),
		http.StatusCreated)
	if !created.NextRunAt.After(start) {
		t.Fatalf("next_run_at = %s, want after %s", created.NextRunAt, start)
	}

	clock.Set(created.NextRunAt)
	before := env.provider.calls.Load()

	var (
		wg       sync.WaitGroup
		mu       sync.Mutex
		executed int
		errs     []error
	)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			n, err := env.routines.Tick(context.Background())
			mu.Lock()
			executed += n
			if err != nil {
				errs = append(errs, err)
			}
			mu.Unlock()
		}()
	}
	wg.Wait()
	if len(errs) != 0 {
		t.Fatalf("tick errors: %v", errs)
	}
	if executed != 1 {
		t.Fatalf("executions = %d, want exactly one across two concurrent ticks", executed)
	}
	if got := env.provider.calls.Load() - before; got != 1 {
		t.Fatalf("provider calls = %d, want 1", got)
	}

	occurrences := proofDecode[[]occurrenceResponse](t,
		env.do(t, http.MethodGet, "/v1/routines/"+created.ID+"/runs", ""), http.StatusOK)
	if len(occurrences) != 1 || occurrences[0].Status != core.OccurrenceDone || occurrences[0].RunID == "" {
		t.Fatalf("occurrences = %+v, want one done occurrence with a run", occurrences)
	}

	// A later tick for the same time must not schedule or run it again.
	if n, err := env.routines.Tick(context.Background()); err != nil || n != 0 {
		t.Fatalf("repeated tick = (%d, %v), want none", n, err)
	}
	if got := env.provider.calls.Load() - before; got != 1 {
		t.Fatalf("provider calls after repeated tick = %d, want 1", got)
	}
}

// TestNucleusProofApprovalDurabilityAndDenial proves criteria 3, 4, 5 (audit) and 6:
// one approved write, its durable receipt and sealed result after a restart, no
// automatic retry, and a denied write with no effect.
func TestNucleusProofApprovalDurabilityAndDenial(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	clock := &proofClock{at: time.Date(2026, 5, 10, 12, 0, 0, 0, time.UTC)}
	// The connector is created before the daemon so its cleanup runs after the
	// tools service closes its MCP session.
	remote, remoteCalls := proofRemote(t)
	env := newProofEnv(t, dir, clock, true)

	conn := proofDecode[connectorResponse](t,
		env.do(t, http.MethodPost, "/v1/connectors",
			fmt.Sprintf(`{"name":"notes","transport":"http","url":%q}`, remote.URL)), http.StatusCreated)
	if rec := env.do(t, http.MethodPut, "/v1/agents/"+env.agentID+"/tools/"+conn.ID, `{"access":"write"}`); rec.Code != http.StatusNoContent {
		t.Fatalf("grant: %d %s", rec.Code, rec.Body.String())
	}

	// One ordinary conversation first: it records usage and cost, which must also
	// survive the restart below.
	conv := proofDecode[conversationResponse](t,
		env.do(t, http.MethodPost, "/v1/conversations",
			fmt.Sprintf(`{"agent_id":%q,"title":"prova do núcleo"}`, env.agentID)), http.StatusCreated)
	sent := proofDecode[sendMessageResponse](t,
		env.do(t, http.MethodPost, "/v1/conversations/"+conv.ID+"/messages",
			`{"body":"Bom dia"}`, [2]string{"Idempotency-Key", "proof-approval-message"}), http.StatusCreated)
	if detail := waitProofRun(t, env, sent.Run.ID); detail.Status != string(core.RunDone) {
		t.Fatalf("conversation run = %+v, want done", detail)
	}

	runID := proofRun(t, env, "proof-run-1")

	// First write: pending, then approved through the API.
	token := proofOpenTurn(t, env, runID)
	text, isErr := proofCallTool(t, env, token, "notes__create_note", map[string]any{"title": "audit-private-note-approved-123"})
	if isErr || !strings.Contains(text, "still pending") {
		t.Fatalf("pending write = %q, %v", text, isErr)
	}
	if remoteCalls.Load() != 0 {
		t.Fatal("the connector ran before the decision")
	}

	approved := proofApprove(t, env, "approve")
	if digest, err := approved.Action.Normalize(); err != nil {
		t.Fatalf("normalize action: %v", err)
	} else if d, err := digest.Digest(); err != nil || d != approved.Digest {
		t.Fatalf("approval digest = %q, %v; want the action digest %q", approved.Digest, err, d)
	}
	receipt := waitProofReceipt(t, env, approved.ID)
	if receipt.Outcome != core.OutcomeCompleted {
		t.Fatalf("receipt = %+v, want completed", receipt)
	}
	if remoteCalls.Load() != 1 {
		t.Fatalf("connector calls = %d, want 1", remoteCalls.Load())
	}

	// The raw row is a sealed envelope, never the remote content.
	row, err := env.store.GetApprovalResult(ctx, testOwner, approved.ID)
	if err != nil || strings.Contains(row.Ciphertext, "audit-private-note-approved-123") || row.KeyVersion != 1 || row.SizeBytes == 0 {
		t.Fatalf("stored result = %+v, %v", row, err)
	}

	// Restart: stop this daemon and reopen the same data dir with the same keys.
	env.stop(t)
	restarted := newProofEnv(t, dir, clock, false)

	listed := proofDecode[[]approvalResponse](t,
		restarted.do(t, http.MethodGet, "/v1/approvals?status=approved", ""), http.StatusOK)
	if len(listed) != 1 || listed[0].ID != approved.ID || listed[0].Outcome != string(core.OutcomeCompleted) {
		t.Fatalf("receipts after restart = %+v", listed)
	}

	// The same run reconnects with a new turn token and reads the stored payload.
	resumed := proofOpenTurn(t, restarted, runID)
	text, isErr = proofCallTool(t, restarted, resumed, "approval_result", map[string]any{"approval_id": approved.ID})
	if isErr || text != `created {"title":"audit-private-note-approved-123"}` {
		t.Fatalf("result after restart = %q, %v", text, isErr)
	}

	// Single effect: reconciliation and a second execution attempt change nothing.
	if n, err := restarted.approvals.Reconcile(ctx); err != nil || n != 0 {
		t.Fatalf("reconcile = (%d, %v), want none", n, err)
	}
	if _, err := restarted.approvals.Execute(ctx, testOwner, approved.ID, approved.Action,
		func(context.Context, core.Action) error {
			t.Fatal("approved action ran twice")
			return nil
		}); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("second execution error = %v, want conflict", err)
	}
	text, isErr = proofCallTool(t, restarted, resumed, "approval_result", map[string]any{"approval_id": approved.ID})
	if isErr || !strings.Contains(text, "not available") {
		t.Fatalf("repeated lookup = %q, %v", text, isErr)
	}
	if remoteCalls.Load() != 1 {
		t.Fatalf("connector calls after restart = %d, want 1", remoteCalls.Load())
	}

	// Denial: a second write is refused and the connector is never called.
	text, isErr = proofCallTool(t, restarted, resumed, "notes__create_note", map[string]any{"title": "audit-private-note-denied-456"})
	if isErr || !strings.Contains(text, "still pending") {
		t.Fatalf("second pending write = %q, %v", text, isErr)
	}
	denied := proofApprove(t, restarted, "deny")
	deniedReceipt := waitProofReceipt(t, restarted, denied.ID)
	if deniedReceipt.Status != core.ApprovalDenied || deniedReceipt.Outcome != core.OutcomeNotRun {
		t.Fatalf("denied receipt = %+v, want denied/not_run", deniedReceipt)
	}
	text, isErr = proofCallTool(t, restarted, resumed, "approval_result", map[string]any{"approval_id": denied.ID})
	if isErr || !strings.Contains(text, "denied") {
		t.Fatalf("denied lookup = %q, %v", text, isErr)
	}
	if remoteCalls.Load() != 1 {
		t.Fatalf("connector calls after denial = %d, want 1", remoteCalls.Load())
	}

	// Audit chain verifies over both daemons and the consumed tokens stay recorded.
	verification := proofDecode[auditVerification](t,
		restarted.do(t, http.MethodGet, "/v1/audit/verify", ""), http.StatusOK)
	if !verification.OK || verification.EntriesChecked == 0 {
		t.Fatalf("audit verification = %+v", verification)
	}
	verifyProofAuditExport(t, restarted, conn.ID, remote.URL, approved, denied)
	rows := proofDecode[[]usageRow](t,
		restarted.do(t, http.MethodGet, "/v1/usage", ""), http.StatusOK)
	if len(rows) != 1 || rows[0].TokensIn != 12 || rows[0].TokensOut != 7 || rows[0].CostKnownMicros != 141 || rows[0].CostMicros != 141 || rows[0].CostEstimatedMicros != 0 {
		t.Fatalf("usage after restart = %+v", rows)
	}
}

// proofRun admits one run for an MCP turn, as a conversation would.
func proofRun(t *testing.T, env *proofEnv, key string) string {
	t.Helper()
	ctx := context.Background()
	convID, err := core.NewID(env.clock.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := env.store.InsertConversation(ctx, core.Conversation{ID: convID, Kind: "dm", CreatedAt: env.clock.Now()}, env.agentID); err != nil {
		t.Fatalf("insert conversation: %v", err)
	}
	runID, err := core.NewID(env.clock.Now())
	if err != nil {
		t.Fatal(err)
	}
	started := env.clock.Now()
	if err := env.store.AdmitRun(ctx, nil, core.Run{
		ID: runID, AgentID: env.agentID, ConversationID: convID, IdempotencyKey: key,
		Trigger: "message", Status: core.RunStatus("running"), StartedAt: &started,
	}); err != nil {
		t.Fatalf("admit run: %v", err)
	}
	return runID
}

func proofOpenTurn(t *testing.T, env *proofEnv, runID string) string {
	t.Helper()
	ep, release, err := env.mcp.Open(context.Background(), testOwner, env.agentID, runID)
	if err != nil || ep == nil {
		t.Fatalf("open turn: ep=%v err=%v", ep, err)
	}
	t.Cleanup(release)
	return ep.Token
}

// proofApprove decides the one pending approval through the API and returns it.
func proofApprove(t *testing.T, env *proofEnv, decision string) core.Approval {
	t.Helper()
	list := proofDecode[[]approvalResponse](t,
		env.do(t, http.MethodGet, "/v1/approvals?status=pending", ""), http.StatusOK)
	if len(list) != 1 {
		t.Fatalf("pending approvals = %+v, want one", list)
	}
	rec := env.do(t, http.MethodPost, "/v1/approvals/"+list[0].ID+"/decide",
		fmt.Sprintf(`{"decision":%q}`, decision))
	decided := proofDecode[approvalResponse](t, rec, http.StatusOK)
	if decided.ID != list[0].ID {
		t.Fatalf("decided %s, want %s", decided.ID, list[0].ID)
	}
	ap, err := env.approvals.Get(context.Background(), testOwner, decided.ID)
	if err != nil {
		t.Fatalf("read approval: %v", err)
	}
	return ap
}

func waitProofReceipt(t *testing.T, env *proofEnv, id string) core.Approval {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		a, err := env.approvals.Get(context.Background(), testOwner, id)
		if err != nil {
			t.Fatalf("get approval: %v", err)
		}
		if a.Outcome != "" {
			return a
		}
		if time.Now().After(deadline) {
			t.Fatalf("approval %s has no receipt; status %s", id, a.Status)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func waitProofRun(t *testing.T, env *proofEnv, id string) runDetailResponse {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		detail := proofDecode[runDetailResponse](t,
			env.do(t, http.MethodGet, "/v1/runs/"+id, ""), http.StatusOK)
		switch core.RunStatus(detail.Status) {
		case core.RunDone, core.RunFailed, core.RunStopped:
			return detail
		}
		if time.Now().After(deadline) {
			t.Fatalf("run %s status = %s, want a final state", id, detail.Status)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// verifyProofAuditExport checks the exported chain itself, not just the verify endpoint.
// The test connector runs on loopback with synthetic content; no external service is used.
func verifyProofAuditExport(t *testing.T, env *proofEnv, connectorID, connectorURL string, approved, denied core.Approval) {
	t.Helper()
	for _, format := range []string{"jsonl", "csv"} {
		rec := env.do(t, http.MethodGet, "/v1/audit/export?format="+format, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("audit export %s status = %d", format, rec.Code)
		}
		for _, forbidden := range []string{"audit-private-note-approved-123", "audit-private-note-denied-456", connectorURL, testToken} {
			if strings.Contains(rec.Body.String(), forbidden) {
				t.Fatalf("audit %s export contains private fixture content", format)
			}
		}
		if format == "csv" {
			for _, action := range []string{"connector.created", "connector.grant_set", "approval.requested", "approval.decided", "approval.executed"} {
				if !strings.Contains(rec.Body.String(), action) {
					t.Fatalf("CSV missing action %s", action)
				}
			}
			continue
		}
		lines := strings.Split(strings.TrimSpace(rec.Body.String()), "\n")
		var cp auditExportCheckpoint
		if err := json.Unmarshal([]byte(lines[0]), &cp); err != nil || cp.Type != "checkpoint" {
			t.Fatalf("invalid exported checkpoint: %v", err)
		}
		records := make([]audit.Record, 0, len(lines)-1)
		actions := make(map[string][]string)
		for _, line := range lines[1:] {
			var entry auditExportEntry
			if err := json.Unmarshal([]byte(line), &entry); err != nil || entry.Type != "entry" {
				t.Fatalf("invalid exported entry: %v", err)
			}
			records = append(records, audit.Record{
				Seq: entry.Seq, ID: entry.ID, PrevHash: entry.PrevHash, EntryHash: entry.EntryHash,
				Fields: audit.Fields{
					At: entry.At, ActorKind: entry.ActorKind, ActorID: entry.ActorID,
					Action: entry.Action, Subject: entry.Subject, FactsJSON: string(entry.Facts),
				},
			})
			actions[entry.Subject] = append(actions[entry.Subject], entry.Action)
			if entry.Subject == approved.ID || entry.Subject == denied.ID {
				var facts map[string]any
				if err := json.Unmarshal(entry.Facts, &facts); err != nil {
					t.Fatal(err)
				}
				for key := range facts {
					switch key {
					case "kind", "digest", "run_id", "decision", "remember", "outcome", "result":
					default:
						t.Fatalf("unexpected approval audit fact %q", key)
					}
				}
				want := approved.Digest
				if entry.Subject == denied.ID {
					want = denied.Digest
				}
				if facts["digest"] != want {
					t.Fatalf("approval audit digest missing or changed")
				}
			}
		}
		checkpoint := &audit.Checkpoint{MaxSeq: cp.MaxSeq, EntryCount: cp.EntryCount, HeadHash: cp.HeadEntryHash}
		if got := audit.Verify(records, checkpoint); got.FirstBreak != nil || got.EntriesChecked != len(records) {
			t.Fatalf("exported chain failed verification: %+v", got)
		}
		for _, expected := range []struct {
			subject string
			actions string
		}{
			{connectorID, "connector.created,connector.grant_set"},
			{approved.ID, "approval.requested,approval.decided,approval.executed"},
			{denied.ID, "approval.requested,approval.decided"},
		} {
			if got := strings.Join(actions[expected.subject], ","); got != expected.actions {
				t.Fatalf("audit actions for %s = %q, want %q", expected.subject, got, expected.actions)
			}
		}
	}
}

// TestNucleusProofPendingUsageFencesRestart verifies the journal at the
// public API boundary, not just the repository. A pending attempt is
// deliberately not proof of consumption or permission to retry.
func TestNucleusProofPendingUsageFencesRestart(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	clock := &proofClock{at: time.Date(2026, 12, 1, 23, 59, 0, 0, time.UTC)}
	env := newProofEnv(t, dir, clock, true)
	conv := proofDecode[conversationResponse](t,
		env.do(t, http.MethodPost, "/v1/conversations",
			fmt.Sprintf(`{"agent_id":%q,"title":"journal proof"}`, env.agentID)), http.StatusCreated)
	id, err := core.NewID(clock.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := env.store.BeginUsageAttempt(ctx, gateway.UsageAttempt{
		ID: id, At: clock.Now(), Caller: gateway.Caller{AgentID: env.agentID},
		Provider: core.ProviderKeyOf("anthropic", "default"), Model: proofModel, EstimatedTokens: 4096,
	}); err != nil {
		t.Fatal(err)
	}
	env.stop(t)
	// Even a new accounting month is not a reason to discard an unresolved
	// attempt. The previous executor might still have effects.
	clock.Set(time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC))
	restarted := newProofEnv(t, dir, clock, false)
	for _, key := range []string{"journal-blocked-1", "journal-blocked-2"} {
		sent := proofDecode[sendMessageResponse](t,
			restarted.do(t, http.MethodPost, "/v1/conversations/"+conv.ID+"/messages",
				`{"body":"synthetic blocked message"}`, [2]string{"Idempotency-Key", key}), http.StatusCreated)
		detail := waitProofRun(t, restarted, sent.Run.ID)
		if detail.Status != string(core.RunFailed) || detail.ErrorCode != core.ErrCodeStoreError {
			t.Fatalf("run status/code = %s/%s, want failed/store_error", detail.Status, detail.ErrorCode)
		}
		count := 0
		for _, step := range detail.Steps {
			if step.Kind != string(core.StepProviderAttempt) {
				continue
			}
			count++
			var payload map[string]string
			if err := json.Unmarshal([]byte(step.Payload), &payload); err != nil {
				t.Fatal(err)
			}
			if payload["error_code"] != core.ErrCodeStoreError || payload["outcome"] != "failed" {
				t.Fatal("attempt did not report accounting failure")
			}
		}
		if count != 1 {
			t.Fatalf("attempt steps = %d, want one", count)
		}
	}
	if restarted.provider.calls.Load() != 0 {
		t.Fatal("pending attempt allowed provider dispatch")
	}
	rows := proofDecode[[]usageRow](t, restarted.do(t, http.MethodGet, "/v1/usage", ""), http.StatusOK)
	if len(rows) != 0 {
		t.Fatal("blocked calls manufactured usage or cost")
	}
	pending, err := store.InspectPendingUsage(ctx, filepath.Join(dir, "calango.db"), testOwner)
	if err != nil || len(pending) != 1 || pending[0].ID != id || pending[0].EstimatedTokens != 4096 {
		t.Fatalf("pending evidence did not survive restart: %v", err)
	}
}
