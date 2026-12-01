package conversations_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"calango/internal/agents"
	"calango/internal/anthropic"
	"calango/internal/conversations"
	"calango/internal/core"
	"calango/internal/events"
	"calango/internal/gateway"
	"calango/internal/memory"
	"calango/internal/store"
)

// benchClock advances one millisecond per reading, like the test clock, so ids
// made later sort later.
type benchClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *benchClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(time.Millisecond)
	return c.t
}

// benchPublisher records the instant each event arrives, which is the moment a
// connected client would see it.
type benchPublisher struct {
	mu     sync.Mutex
	events []recordedEvent
	wake   chan struct{}
}

type recordedEvent struct {
	at time.Time
	ev events.Event
}

func newBenchPublisher() *benchPublisher {
	return &benchPublisher{wake: make(chan struct{}, 64)}
}

func (p *benchPublisher) Publish(ev events.Event) {
	p.mu.Lock()
	p.events = append(p.events, recordedEvent{at: time.Now(), ev: ev})
	p.mu.Unlock()
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

// waitFrom blocks until an event at or after index from matches, returning the
// instant it was recorded and the index after it.
func (p *benchPublisher) waitFrom(from int, match func(events.Event) bool) (time.Time, int) {
	deadline := time.Now().Add(30 * time.Second)
	for {
		p.mu.Lock()
		for i := from; i < len(p.events); i++ {
			if match(p.events[i].ev) {
				at := p.events[i].at
				p.mu.Unlock()
				return at, i + 1
			}
		}
		p.mu.Unlock()
		if time.Now().After(deadline) {
			return time.Time{}, from
		}
		select {
		case <-p.wake:
		case <-time.After(time.Millisecond):
		}
	}
}

// benchEnv is the smallest environment that runs a real turn: in-memory SQLite,
// the gateway with a fake provider, and the conversation service.
type benchEnv struct {
	st     *store.Store
	svc    *conversations.Service
	pub    *benchPublisher
	conv   core.Conversation
	agent  string
	seq    int
	seen   int
	clk    *benchClock
	ownerI string
}

func newBenchEnv(b testing.TB, provider gateway.Provider, parallel int) *benchEnv {
	b.Helper()
	ctx := context.Background()

	st, err := store.OpenMemory(ctx)
	if err != nil {
		b.Fatalf("open store: %v", err)
	}
	b.Cleanup(func() { _ = st.Close() })

	clk := &benchClock{t: time.Date(2025, 3, 1, 12, 0, 0, 0, time.UTC)}
	gw, err := gateway.New(gateway.Config{
		Ledger: st,
		Resolve: func(context.Context, string) (gateway.Provider, error) {
			return provider, nil
		},
		Now: clk.now, NewID: core.NewID,
	})
	if err != nil {
		b.Fatalf("gateway: %v", err)
	}
	ag, err := agents.NewService(st, clk.now, core.NewID)
	if err != nil {
		b.Fatalf("agents service: %v", err)
	}
	mem, err := memory.NewService(st, clk.now, core.NewID)
	if err != nil {
		b.Fatalf("memory service: %v", err)
	}

	accountID, err := core.NewID(clk.now())
	if err != nil {
		b.Fatalf("account id: %v", err)
	}
	now := clk.now()
	account := core.ProviderAccount{
		ID: accountID, OwnerID: owner, Kind: "fake", Label: "default",
		CreatedAt: now, UpdatedAt: now,
	}
	if err := st.InsertProviderAccount(ctx, account); err != nil {
		b.Fatalf("insert provider account: %v", err)
	}

	view, err := ag.Create(ctx, owner, core.Agent{
		Name: "bench",
		Providers: []core.ProviderRef{{
			AccountID: accountID, Kind: "fake", Label: "default", Model: "fake-model",
		}},
		TokenLimitMonth: 1_000_000_000,
	})
	if err != nil {
		b.Fatalf("create agent: %v", err)
	}

	pub := newBenchPublisher()
	svc, err := conversations.NewService(conversations.Config{
		Repo: st, Gateway: gw, Memory: mem, Events: pub,
		ParallelLimit: parallel, Now: clk.now, NewID: core.NewID,
	})
	if err != nil {
		b.Fatalf("conversations service: %v", err)
	}
	b.Cleanup(svc.Wait)
	conv, err := svc.CreateDM(ctx, owner, view.ID, "")
	if err != nil {
		b.Fatalf("create dm: %v", err)
	}
	return &benchEnv{st: st, svc: svc, pub: pub, conv: conv, agent: view.ID, clk: clk, ownerI: owner}
}

// send posts one message with a fresh idempotency key.
func (e *benchEnv) send(b testing.TB, body string) {
	b.Helper()
	e.seq++
	if _, _, err := e.svc.SendMessage(context.Background(), e.ownerI, e.conv.ID, body, fmt.Sprintf("bench-%d", e.seq)); err != nil {
		b.Fatalf("send message: %v", err)
	}
}

// await blocks until one more event matching match arrives.
func (e *benchEnv) await(b testing.TB, match func(events.Event) bool) time.Time {
	b.Helper()
	at, next := e.pub.waitFrom(e.seen, match)
	if at.IsZero() {
		b.Fatal("expected event never arrived")
	}
	e.seen = next
	return at
}

// benchProvider answers each turn with a fixed number of chunks and measured
// usage, so the benchmark exercises Calango's path and not a network.
type benchProvider struct {
	chunks []string
}

func (p *benchProvider) Name() string { return "fake" }

func (p *benchProvider) Complete(_ context.Context, _ gateway.Request, stream func(gateway.Chunk)) (gateway.Usage, error) {
	for _, text := range p.chunks {
		if stream != nil {
			stream(gateway.Chunk{Text: text})
		}
	}
	return gateway.Usage{TokensIn: 10, TokensOut: 5}, nil
}

func isTextStep(ev events.Event) bool {
	step, ok := ev.Data.(core.Step)
	return ok && ev.Type == events.TypeRunStep && step.Kind == core.StepText
}

func isRunFinished(ev events.Event) bool {
	return ev.Type == events.TypeRunFinished
}

// benchSecrets answers any vault read with a fixed key, so the Anthropic
// adapter never touches a real vault.
type benchSecrets struct{}

func (benchSecrets) Reveal(context.Context, string) (string, error) { return "bench-key", nil }

// sseServer answers /v1/messages with a Messages stream of the given chunks and
// usage, flushing each event so the client sees them as they are produced.
func sseServer(t testing.TB, chunks []string, tokensIn, tokensOut int64) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/messages" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("content-type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		send := func(payload string) {
			fmt.Fprintf(w, "data: %s\n\n", payload)
			if flusher != nil {
				flusher.Flush()
			}
		}
		send(fmt.Sprintf(`{"type":"message_start","message":{"usage":{"input_tokens":%d}}}`, tokensIn))
		for _, text := range chunks {
			raw, err := json.Marshal(map[string]any{
				"type":  "content_block_delta",
				"delta": map[string]string{"type": "text_delta", "text": text},
			})
			if err != nil {
				t.Errorf("encode delta: %v", err)
				return
			}
			send(string(raw))
		}
		send(fmt.Sprintf(`{"type":"message_delta","usage":{"output_tokens":%d}}`, tokensOut))
		send(`{"type":"message_stop"}`)
	}))
	t.Cleanup(srv.Close)
	return srv
}

// BenchmarkFirstTokenAdapter measures the same first token, but through the
// real Anthropic adapter over HTTP and SSE against a local fake server.
func BenchmarkFirstTokenAdapter(b *testing.B) {
	srv := sseServer(b, []string{"olá, ", "mundo"}, 12, 7)
	provider, err := anthropic.NewAccount(benchSecrets{}, "bench-key", srv.URL)
	if err != nil {
		b.Fatalf("anthropic provider: %v", err)
	}
	e := newBenchEnv(b, provider, 0)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		start := time.Now()
		e.send(b, "oi")
		at := e.await(b, isTextStep)
		b.ReportMetric(float64(at.Sub(start).Microseconds()), "first-token-us")
		e.await(b, isRunFinished)
	}
}

// BenchmarkFirstToken measures the time between sending a message and the first
// text step reaching a connected client.
func BenchmarkFirstToken(b *testing.B) {
	e := newBenchEnv(b, &benchProvider{chunks: []string{"olá, ", "mundo"}}, 0)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		start := time.Now()
		e.send(b, "oi")
		at := e.await(b, isTextStep)
		b.ReportMetric(float64(at.Sub(start).Microseconds()), "first-token-us")
		e.await(b, isRunFinished)
	}
}

// BenchmarkLongConversation measures one turn after 200 stored messages, so the
// cost of loading history is included instead of hidden by a fresh conversation.
func BenchmarkLongConversation(b *testing.B) {
	e := newBenchEnv(b, &benchProvider{chunks: []string{"ok"}}, 0)
	for i := 0; i < 100; i++ {
		e.send(b, "contexto")
		e.await(b, isRunFinished)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		start := time.Now()
		e.send(b, "pergunta")
		e.await(b, isRunFinished)
		b.ReportMetric(float64(time.Since(start).Milliseconds()), "turn-ms")
	}
}

// BenchmarkParallelTurns measures three turns admitted at the same time in one
// conversation, divided by the number of turns.
func BenchmarkParallelTurns(b *testing.B) {
	e := newBenchEnv(b, &benchProvider{chunks: []string{"ok"}}, 3)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		start := time.Now()
		for turn := 0; turn < 3; turn++ {
			e.send(b, "trabalho")
		}
		for turn := 0; turn < 3; turn++ {
			e.await(b, isRunFinished)
		}
		b.ReportMetric(float64(time.Since(start).Milliseconds())/3, "turn-ms")
	}
}

// Budgets for the regression gate: a turn against an in-process provider is a
// few milliseconds locally, so these bounds only catch a real stall and stay
// generous enough for a loaded CI machine.
const (
	firstTokenBudget = 2 * time.Second
	turnBudget       = 2 * time.Second
)

// TestTurnLatencyBudget guards the two latencies measured by the benchmarks.
func TestTurnLatencyBudget(t *testing.T) {
	e := newBenchEnv(t, &benchProvider{chunks: []string{"olá, ", "mundo"}}, 0)

	start := time.Now()
	e.send(t, "oi")
	first := e.await(t, isTextStep).Sub(start)
	e.await(t, isRunFinished)
	if first > firstTokenBudget {
		t.Fatalf("first token took %s, budget %s", first, firstTokenBudget)
	}

	for i := 0; i < 50; i++ {
		e.send(t, "contexto")
		e.await(t, isRunFinished)
	}
	start = time.Now()
	e.send(t, "pergunta")
	e.await(t, isRunFinished)
	if turn := time.Since(start); turn > turnBudget {
		t.Fatalf("turn in a long conversation took %s, budget %s", turn, turnBudget)
	}
}

// TestAdapterTokensRecorded asserts the tokens the real adapter reads from the
// stream are the ones billed: 12 in and 7 out, not an estimate.
func TestAdapterTokensRecorded(t *testing.T) {
	srv := sseServer(t, []string{"ok"}, 12, 7)
	provider, err := anthropic.NewAccount(benchSecrets{}, "bench-key", srv.URL)
	if err != nil {
		t.Fatalf("anthropic provider: %v", err)
	}
	e := newBenchEnv(t, provider, 0)
	e.send(t, "oi")
	e.await(t, isRunFinished)

	clk := e.clk
	total, err := e.st.MonthlyTokens(context.Background(), e.agent, clk.now().Add(-time.Hour), clk.now().Add(time.Hour))
	if err != nil {
		t.Fatalf("monthly tokens: %v", err)
	}
	if total != 19 {
		t.Fatalf("recorded tokens = %d, want 19 (12 in + 7 out)", total)
	}
}

// TestRecordedTokens asserts the tokens the provider reports reach the ledger,
// so the measured path the benchmarks exercise is the one that bills.
func TestRecordedTokens(t *testing.T) {
	e := newBenchEnv(t, &benchProvider{chunks: []string{"ok"}}, 0)
	e.send(t, "oi")
	e.await(t, isRunFinished)

	clk := e.clk
	total, err := e.st.MonthlyTokens(context.Background(), e.agent, clk.now().Add(-time.Hour), clk.now().Add(time.Hour))
	if err != nil {
		t.Fatalf("monthly tokens: %v", err)
	}
	if total != 15 {
		t.Fatalf("recorded tokens = %d, want 15", total)
	}
}
