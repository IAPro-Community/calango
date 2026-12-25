package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"calango/internal/config"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// fakeDaemon emulates the daemon routes the headless CLI and MCP control use.
type fakeDaemon struct {
	mu            sync.Mutex
	runStatuses   []string // statuses returned in order by GET /v1/runs/{id}
	lastKey       string
	lastBody      string
	messages      int
	stopped       bool
	conversations int
}

func (f *fakeDaemon) handler(t *testing.T, token string) http.Handler {
	t.Helper()
	mux := http.NewServeMux()
	auth := func(w http.ResponseWriter, r *http.Request) bool {
		if r.Header.Get("Authorization") != "Bearer "+token {
			http.Error(w, `{"error":{"code":"unauthorized","message":"no"}}`, http.StatusUnauthorized)
			return false
		}
		return true
	}
	mux.HandleFunc("GET /v1/agents", func(w http.ResponseWriter, r *http.Request) {
		if !auth(w, r) {
			return
		}
		_, _ = w.Write([]byte(`[{"id":"a1","name":"Ana"}]`))
	})
	mux.HandleFunc("POST /v1/conversations", func(w http.ResponseWriter, r *http.Request) {
		if !auth(w, r) {
			return
		}
		f.mu.Lock()
		f.conversations++
		id := f.conversations
		f.mu.Unlock()
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(fmt.Sprintf(`{"id":"c%d"}`, id)))
	})
	mux.HandleFunc("POST /v1/conversations/{id}/messages", func(w http.ResponseWriter, r *http.Request) {
		if !auth(w, r) {
			return
		}
		f.mu.Lock()
		f.lastKey = r.Header.Get("Idempotency-Key")
		var sent struct {
			Body string `json:"body"`
		}
		_ = json.NewDecoder(r.Body).Decode(&sent)
		f.lastBody = sent.Body
		f.messages++
		n := f.messages
		f.mu.Unlock()
		if f.lastKey == "" {
			http.Error(w, `{"error":{"code":"invalid_input","message":"key"}}`, http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(fmt.Sprintf(`{"message":{"id":"m%d"},"run":{"id":"r1","status":"queued"}}`, n)))
	})
	mux.HandleFunc("GET /v1/runs/{id}", func(w http.ResponseWriter, r *http.Request) {
		if !auth(w, r) {
			return
		}
		f.mu.Lock()
		status := "done"
		if len(f.runStatuses) > 0 {
			status = f.runStatuses[0]
			if len(f.runStatuses) > 1 {
				f.runStatuses = f.runStatuses[1:]
			}
		}
		f.mu.Unlock()
		_, _ = w.Write([]byte(fmt.Sprintf(`{"id":%q,"status":%q}`, r.PathValue("id"), status)))
	})
	mux.HandleFunc("POST /v1/runs/{id}/stop", func(w http.ResponseWriter, r *http.Request) {
		if !auth(w, r) {
			return
		}
		f.mu.Lock()
		f.stopped = true
		f.mu.Unlock()
		_, _ = w.Write([]byte(`{"id":"r1","status":"stopping"}`))
	})
	return mux
}

func newTestClient(t *testing.T, f *fakeDaemon) *apiClient {
	t.Helper()
	srv := httptest.NewServer(f.handler(t, "tok"))
	t.Cleanup(srv.Close)
	return &apiClient{base: srv.URL, token: "tok", http: srv.Client()}
}

func TestAPIClientUsesBearerAndSurfacesErrorCodes(t *testing.T) {
	f := &fakeDaemon{}
	c := newTestClient(t, f)
	raw, _, err := c.do(context.Background(), http.MethodGet, "/v1/agents", nil, nil)
	if err != nil || !strings.Contains(string(raw), `"Ana"`) {
		t.Fatalf("agents: %v %s", err, raw)
	}
	bad := &apiClient{base: c.base, token: "wrong", http: c.http}
	_, _, err = bad.do(context.Background(), http.MethodGet, "/v1/agents", nil, nil)
	if err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("expected 401 error, got %v", err)
	}
}

func TestWaitRunMapsStatusesToExitCodesAndNeverApproves(t *testing.T) {
	cases := []struct {
		statuses []string
		wantCode int
	}{
		{[]string{"running", "done"}, exitOK},
		{[]string{"running", "failed"}, exitRunFailed},
		{[]string{"running", "stopped"}, exitRunFailed},
		{[]string{"waiting_approval"}, exitNeedsUser},
	}
	for _, tc := range cases {
		f := &fakeDaemon{runStatuses: append([]string(nil), tc.statuses...)}
		c := newTestClient(t, f)
		_, code := c.waitRun(context.Background(), "r1", 2*time.Second)
		if code != tc.wantCode {
			t.Fatalf("statuses %v: code=%d, want %d", tc.statuses, code, tc.wantCode)
		}
		if f.stopped {
			t.Fatalf("waitRun called stop")
		}
	}
	// A run that never reaches a terminal state hits the timeout.
	f := &fakeDaemon{runStatuses: []string{"queued"}}
	c := newTestClient(t, f)
	if _, code := c.waitRun(context.Background(), "r1", 200*time.Millisecond); code != exitTimeout {
		t.Fatalf("timeout code = %d, want %d", code, exitTimeout)
	}
}

func TestASKSendsIdempotentMessageAndWaits(t *testing.T) {
	f := &fakeDaemon{runStatuses: []string{"done"}}
	srv := httptest.NewServer(f.handler(t, "tok"))
	defer srv.Close()
	// Drive headlessAsk with an env token and CALANGO_ADDR so no vault is opened.
	t.Setenv("CALANGO_TOKEN", "tok")
	client := &apiClient{base: srv.URL, token: "tok", http: srv.Client()}
	var out, errBuf strings.Builder
	code := headlessAsk(context.Background(), client, []string{"--wait", "--idempotency-key", "k-1", "--conversation", "c9", "a1", "olá", "mundo"}, &out, &errBuf)
	if code != exitOK {
		t.Fatalf("ask code=%d stderr=%s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), `"run":{"id":"r1"`) {
		t.Fatalf("unexpected output: %s", out.String())
	}
	if f.lastKey != "k-1" || f.messages != 1 {
		t.Fatalf("key=%q messages=%d", f.lastKey, f.messages)
	}
	// Without --wait it returns the daemon response and exit 0.
	out.Reset()
	code = headlessAsk(context.Background(), client, []string{"a1", "oi"}, &out, &errBuf)
	if code != exitOK || f.messages != 2 || !strings.HasPrefix(f.lastKey, "cli-") {
		t.Fatalf("ask without wait: code=%d messages=%d key=%q", code, f.messages, f.lastKey)
	}
}

func callTool(t *testing.T, sess *mcp.ClientSession, name string, args map[string]any) (string, bool) {
	t.Helper()
	res, err := sess.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("call %s: %v", name, err)
	}
	var text strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			text.WriteString(tc.Text)
		}
	}
	return text.String(), res.IsError
}

func connectControl(t *testing.T, f *fakeDaemon, allowSend, allowControl bool) *mcp.ClientSession {
	t.Helper()
	return connectControlClient(t, newTestClient(t, f), allowSend, allowControl)
}

func connectControlClient(t *testing.T, api *apiClient, allowSend, allowControl bool) *mcp.ClientSession {
	t.Helper()
	srv := newControlServer(api, allowSend, allowControl)
	t1, t2 := mcp.NewInMemoryTransports()
	ctx := context.Background()
	ss, err := srv.Connect(ctx, t1, nil)
	if err != nil {
		t.Fatalf("server connect: %v", err)
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	cs, err := client.Connect(ctx, t2, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	t.Cleanup(func() {
		_ = cs.Close()
		_ = ss.Close()
	})
	return cs
}

func TestControlMCPReadOnlyByDefaultAndWaitReportsNeedsUser(t *testing.T) {
	f := &fakeDaemon{runStatuses: []string{"waiting_approval"}}
	sess := connectControl(t, f, false, false)
	list, err := sess.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("list tools: %v", err)
	}
	names := map[string]bool{}
	for _, tool := range list.Tools {
		names[tool.Name] = true
	}
	for _, want := range []string{"list_agents", "list_conversations", "get_run", "wait_run"} {
		if !names[want] {
			t.Fatalf("missing tool %q in %v", want, names)
		}
	}
	// Read-only tools work.
	text, isErr := callTool(t, sess, "list_agents", map[string]any{})
	if isErr || !strings.Contains(text, "Ana") {
		t.Fatalf("list_agents: isError=%v text=%s", isErr, text)
	}
	// Dispatch is opt-in: disabled by default.
	text, isErr = callTool(t, sess, "send_message", map[string]any{"conversation_id": "c1", "text": "oi", "idempotency_key": "k"})
	if !isErr || !strings.Contains(text, "CALANGO_MCP_ALLOW_SEND") {
		t.Fatalf("send_message should be disabled: isError=%v text=%s", isErr, text)
	}
	if f.messages != 0 {
		t.Fatalf("disabled send_message reached the daemon")
	}
	// wait_run on an approval returns needs_user and never approves.
	text, isErr = callTool(t, sess, "wait_run", map[string]any{"run_id": "r1", "timeout_seconds": 1})
	if isErr || !strings.Contains(text, `"needs_user":true`) {
		t.Fatalf("wait_run: isError=%v text=%s", isErr, text)
	}
	// stop_run is disabled by default too.
	text, isErr = callTool(t, sess, "stop_run", map[string]any{"run_id": "r1"})
	if !isErr || !strings.Contains(text, "CALANGO_MCP_ALLOW_CONTROL") || f.stopped {
		t.Fatalf("stop_run should be disabled: isError=%v text=%s stopped=%v", isErr, text, f.stopped)
	}
}

func TestControlMCPOptInSendAndStop(t *testing.T) {
	f := &fakeDaemon{runStatuses: []string{"done"}}
	sess := connectControl(t, f, true, true)
	text, isErr := callTool(t, sess, "send_message", map[string]any{"conversation_id": "c1", "text": "oi", "idempotency_key": "k-mcp"})
	if isErr || !strings.Contains(text, `"run":{"id":"r1"`) {
		t.Fatalf("send_message: isError=%v text=%s", isErr, text)
	}
	if f.lastKey != "k-mcp" {
		t.Fatalf("idempotency key = %q", f.lastKey)
	}
	// Missing idempotency key is refused before reaching the daemon.
	text, isErr = callTool(t, sess, "send_message", map[string]any{"conversation_id": "c1", "text": "oi"})
	if !isErr || !strings.Contains(text, "idempotency_key") || f.messages != 1 {
		t.Fatalf("missing key: isError=%v text=%s messages=%d", isErr, text, f.messages)
	}
	text, isErr = callTool(t, sess, "stop_run", map[string]any{"run_id": "r1"})
	if isErr || !f.stopped {
		t.Fatalf("stop_run: isError=%v text=%s stopped=%v", isErr, text, f.stopped)
	}
}

// The daemon fixture models its idempotency ledger, not provider execution.
func TestControlMCPSendRequiresStableConversationAndReplaysAfterLostResponse(t *testing.T) {
	var mu sync.Mutex
	requests := 0
	effects := map[string]string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		requests++
		if r.Method != http.MethodPost || r.URL.Path != "/v1/conversations/c1/messages" || r.Header.Get("Idempotency-Key") != "k1" {
			http.Error(w, "unexpected route or key", http.StatusBadRequest)
			return
		}
		var msg struct{ Body string }
		if err := json.NewDecoder(r.Body).Decode(&msg); err != nil || msg.Body != "oi" {
			http.Error(w, "unexpected message", http.StatusBadRequest)
			return
		}
		key := r.URL.Path + ":" + r.Header.Get("Idempotency-Key")
		if _, ok := effects[key]; !ok {
			effects[key] = `{"message":{"id":"m1"},"run":{"id":"r1"}}`
			panic(http.ErrAbortHandler) // Commit the effect but drop the HTTP response.
		}
		_, _ = w.Write([]byte(effects[key]))
	}))
	t.Cleanup(server.Close)
	fresh := func() *mcp.ClientSession {
		return connectControlClient(t, &apiClient{base: server.URL, token: "fixture", http: server.Client()}, true, false)
	}
	first := fresh()
	for _, conv := range []string{"", "   "} {
		args := map[string]any{"text": "oi", "agent_id": "a1", "idempotency_key": "k1"}
		if conv != "" {
			args["conversation_id"] = conv
		}
		if got, failed := callTool(t, first, "send_message", args); !failed || !strings.Contains(got, "conversation_id") {
			t.Fatalf("missing conversation: %v %s", failed, got)
		}
	}
	mu.Lock()
	n := requests
	mu.Unlock()
	if n != 0 {
		t.Fatalf("invalid input made %d daemon calls", n)
	}
	args := map[string]any{"text": "oi", "conversation_id": "c1", "idempotency_key": "k1"}
	if got, failed := callTool(t, first, "send_message", args); !failed {
		t.Fatalf("lost response returned success: %s", got)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	if got, failed := callTool(t, fresh(), "send_message", args); failed || got != `{"message":{"id":"m1"},"run":{"id":"r1"}}` {
		t.Fatalf("replay: %v %s", failed, got)
	}
	mu.Lock()
	defer mu.Unlock()
	if requests != 2 || len(effects) != 1 {
		t.Fatalf("requests=%d effects=%d", requests, len(effects))
	}
}

// A invocação da ajuda é a que a pessoa copia: as opções valem depois da mensagem.
func TestAskAcceptsTheDocumentedOrder(t *testing.T) {
	for name, tc := range map[string]struct {
		args          []string
		body          string
		key           string
		conversations int
		code          int
	}{
		"options last":    {[]string{"a1", "olá", "mundo", "--conversation", "c9", "--idempotency-key", "k-2", "--wait", "--timeout", "2s"}, "olá mundo", "k-2", 0, exitRunFailed},
		"options between": {[]string{"a1", "--idempotency-key=k-3", "--conversation=c9", "olá"}, "olá", "k-3", 0, exitOK},
		"after --":        {[]string{"--idempotency-key", "k-4", "--conversation", "c9", "a1", "--", "use", "--wait", "aqui"}, "use --wait aqui", "k-4", 0, exitOK},
	} {
		t.Run(name, func(t *testing.T) {
			f := &fakeDaemon{runStatuses: []string{"failed"}}
			var out, errBuf strings.Builder
			if code := headlessAsk(context.Background(), newTestClient(t, f), tc.args, &out, &errBuf); code != tc.code {
				t.Fatalf("code=%d want %d stderr=%s", code, tc.code, errBuf.String())
			}
			if f.lastBody != tc.body || f.lastKey != tc.key || f.conversations != tc.conversations {
				t.Fatalf("body=%q key=%q conversations=%d", f.lastBody, f.lastKey, f.conversations)
			}
		})
	}
}

func TestCommandsRefuseUnknownOptionsWithoutSending(t *testing.T) {
	f := &fakeDaemon{}
	c := newTestClient(t, f)
	var out, errBuf strings.Builder
	if code := headlessAsk(context.Background(), c, []string{"a1", "oi", "--aguardar"}, &out, &errBuf); code != exitError || f.messages != 0 {
		t.Fatalf("ask: code=%d messages=%d", code, f.messages)
	}
	if code := headlessRun(context.Background(), c, []string{"wait", "r1", "--tempo", "5s"}, &out, &errBuf); code != exitError {
		t.Fatalf("run wait: code=%d", code)
	}
	if code := headlessRun(context.Background(), c, []string{"wait", "r1", "--timeout=5s"}, &out, &errBuf); code != exitOK {
		t.Fatalf("run wait --timeout=5s: code=%d stderr=%s", code, errBuf.String())
	}
}

// O token vai em HTTP sem TLS, então só pode sair para a própria máquina.
func TestBearerTokenOnlyLeavesForLoopback(t *testing.T) {
	for addr, want := range map[string]string{
		"127.0.0.1:7441": "http://127.0.0.1:7441",
		"127.0.0.2:7441": "http://127.0.0.2:7441",
		"localhost:7441": "http://localhost:7441",
		"[::1]:7441":     "http://[::1]:7441",
		"0.0.0.0:7441":   "http://127.0.0.1:7441",
		"[::]:7441":      "http://[::1]:7441",
		":7441":          "http://127.0.0.1:7441",
	} {
		if got, err := apiBaseURL(addr); err != nil || got != want {
			t.Errorf("%s: %q err=%v, want %q", addr, got, err, want)
		}
	}
	t.Setenv("CALANGO_TOKEN", "segredo-de-teste")
	for _, addr := range []string{"192.0.2.10:7441", "node.example:7441", "localhost.example:7441", "[2001:db8::1]:7441", "127.0.0.1.example:7441"} {
		_, err := newAPIClient(context.Background(), config.Config{Addr: addr})
		if err == nil {
			t.Errorf("%s: accepted a non-loopback address", addr)
		} else if strings.Contains(err.Error(), "segredo-de-teste") {
			t.Errorf("%s: error carries the token", addr)
		}
	}
}

func TestClientDoesNotFollowRedirects(t *testing.T) {
	followed := false
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { followed = true }))
	defer other.Close()
	srv := httptest.NewServer(http.RedirectHandler(other.URL, http.StatusTemporaryRedirect))
	defer srv.Close()
	t.Setenv("CALANGO_TOKEN", "tok")
	c, err := newAPIClient(context.Background(), config.Config{Addr: strings.TrimPrefix(srv.URL, "http://")})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := c.do(context.Background(), http.MethodGet, "/v1/agents", nil, nil); err == nil || followed {
		t.Fatalf("redirect: err=%v followed=%v", err, followed)
	}
}

// O prazo vale para a resposta em curso, não só entre consultas: uma resposta que chega
// depois dele não pode virar sucesso.
func TestWaitRunTimesOutDuringASlowResponse(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
		_, _ = w.Write([]byte(`{"id":"r1","status":"done"}`))
	}))
	defer srv.Close()
	defer close(release)
	late := time.AfterFunc(2*time.Second, func() { release <- struct{}{} })
	defer late.Stop()

	c := &apiClient{base: srv.URL, token: "tok", http: srv.Client()}
	start := time.Now()
	_, code := c.waitRun(context.Background(), "r1", 100*time.Millisecond)
	if code != exitTimeout || time.Since(start) > time.Second {
		t.Fatalf("code=%d after %v, want %d right after the timeout", code, time.Since(start), exitTimeout)
	}
}

// Sem conversa, cada tentativa criaria outra DM antes de o daemon recusar a chave repetida.
func TestAskWithAKeyRequiresTheConversation(t *testing.T) {
	f := &fakeDaemon{}
	c := newTestClient(t, f)
	var out, errOut strings.Builder
	if code := headlessAsk(context.Background(), c, []string{"a1", "oi", "--idempotency-key", "k1"}, &out, &errOut); code != exitError {
		t.Fatalf("code = %d, want %d", code, exitError)
	}
	if !strings.Contains(errOut.String(), "--conversation") || f.conversations != 0 || f.messages != 0 {
		t.Fatalf("stderr=%q conversations=%d messages=%d", errOut.String(), f.conversations, f.messages)
	}
	for range 2 {
		if code := headlessAsk(context.Background(), c, []string{"a1", "oi", "--idempotency-key", "k1", "--conversation", "c9"}, &out, &errOut); code != exitOK {
			t.Fatalf("ask in the conversation: code=%d stderr=%s", code, errOut.String())
		}
	}
	if f.conversations != 0 || f.lastKey != "k1" {
		t.Fatalf("conversations=%d key=%q", f.conversations, f.lastKey)
	}
}
