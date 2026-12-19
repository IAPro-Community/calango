package anthropic

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"calango/internal/conformance"
	"calango/internal/gateway"
)

func TestUsageConformance(t *testing.T) {
	req := gateway.Request{Prompt: "abcd", MaxOutputTokens: 100}
	for _, tc := range []struct {
		name, body string
		in, out    int64
		estimated  bool
		failed     bool
	}{
		{"measured zero", "data: {\"type\":\"message_start\",\"message\":{\"usage\":{\"input_tokens\":0}}}\ndata: {\"type\":\"message_delta\",\"usage\":{\"output_tokens\":0}}\ndata: {\"type\":\"message_stop\"}\n", 0, 0, false, false},
		{"missing terminal usage", "data: {\"type\":\"message_start\",\"message\":{\"usage\":{\"input_tokens\":5,\"output_tokens\":1}}}\ndata: {\"type\":\"message_stop\"}\n", 5, 100, true, false},
		{"interrupted", "data: {\"type\":\"message_start\",\"message\":{\"usage\":{\"input_tokens\":5,\"output_tokens\":1}}}\n", 5, 100, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := readStream(strings.NewReader(tc.body), req, nil)
			if (err != nil) != tc.failed || got.TokensIn != tc.in || got.TokensOut != tc.out || got.Estimated != tc.estimated {
				t.Fatalf("usage=%+v err=%v", got, err)
			}
		})
	}
}

// fixture returns a sanitized SSE fixture of the Messages protocol.
func fixture(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "messages", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// TestProtocolFixtures exercises the sanitized fixtures of the Messages
// protocol: complete, truncated, duplicated and out of order events.
func TestProtocolFixtures(t *testing.T) {
	cases := []struct {
		fixture   string
		chunks    int
		text      string
		tokensIn  int64
		tokensOut int64
		estimated bool
		wantErr   string
	}{
		{
			fixture: "stream-complete.sse", chunks: 2, text: "Olá, mundo",
			tokensIn: 12, tokensOut: 7,
		},
		{
			fixture: "stream-missing-stop.sse", chunks: 1, text: "sem fim",
			tokensIn: 12, tokensOut: 100, estimated: true,
			wantErr: "message_stop",
		},
		{
			// Duplicated terminal and usage events must not double count.
			fixture: "stream-duplicate-events.sse", chunks: 1, text: "Olá",
			tokensIn: 12, tokensOut: 7,
		},
		{
			// Out of order usage: the cumulative counter never goes down.
			fixture: "stream-out-of-order.sse", chunks: 1, text: "fora de ordem",
			tokensIn: 9, tokensOut: 4,
		},
	}
	for _, tc := range cases {
		t.Run(tc.fixture, func(t *testing.T) {
			body := fixture(t, tc.fixture)
			srv := newServer(t, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("content-type", "text/event-stream")
				fmt.Fprint(w, body)
			})
			p, err := New(fakeSecrets{value: testKey}, srv.URL)
			if err != nil {
				t.Fatal(err)
			}
			var text strings.Builder
			chunks := 0
			usage, err := p.Complete(context.Background(), gateway.Request{
				Provider: Name, Model: "claude-test", Prompt: "diga oi", MaxOutputTokens: 100,
			}, func(c gateway.Chunk) {
				chunks++
				text.WriteString(c.Text)
			})
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("err = %v, want %q", err, tc.wantErr)
				}
			} else if err != nil {
				t.Fatalf("Complete: %v", err)
			}
			if chunks != tc.chunks || text.String() != tc.text {
				t.Errorf("streamed %d chunks %q, want %d chunks %q", chunks, text.String(), tc.chunks, tc.text)
			}
			if usage.TokensIn != tc.tokensIn || usage.TokensOut != tc.tokensOut || usage.Estimated != tc.estimated {
				t.Errorf("usage = %+v, want in=%d out=%d estimated=%v", usage, tc.tokensIn, tc.tokensOut, tc.estimated)
			}
		})
	}
}

// TestDuplicateDeltaIsForwardedVerbatim records a known limitation of the
// Messages protocol: a data event carries no identity, so a repeated delta
// cannot be told apart from a legitimate repetition. The adapter forwards it
// unchanged instead of guessing and dropping real content.
func TestDuplicateDeltaIsForwardedVerbatim(t *testing.T) {
	body := fixture(t, "stream-duplicate-delta.sse")
	srv := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("content-type", "text/event-stream")
		fmt.Fprint(w, body)
	})
	p, _ := New(fakeSecrets{value: testKey}, srv.URL)
	var text strings.Builder
	chunks := 0
	usage, err := p.Complete(context.Background(), gateway.Request{
		Provider: Name, Model: "claude-test", Prompt: "diga oi", MaxOutputTokens: 100,
	}, func(c gateway.Chunk) {
		chunks++
		text.WriteString(c.Text)
	})
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if chunks != 2 || text.String() != "OláOlá" {
		t.Fatalf("streamed %d chunks %q, want the duplicated delta verbatim", chunks, text.String())
	}
	if usage.TokensIn != 12 || usage.TokensOut != 7 || usage.Estimated {
		t.Fatalf("usage = %+v, want measured 12/7", usage)
	}
}

// TestIncompletePayloadFails checks that a truncated event is an error and not
// a silently shorter answer.
func TestIncompletePayloadFails(t *testing.T) {
	srv := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("content-type", "text/event-stream")
		truncated := "event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"usage\":{\"input_tokens\":3\n\n"
		fmt.Fprint(w, truncated)
	})
	p, _ := New(fakeSecrets{value: testKey}, srv.URL)
	chunks := 0
	_, err := p.Complete(context.Background(), gateway.Request{
		Provider: Name, Model: "claude-test", Prompt: "diga oi", MaxOutputTokens: 10,
	}, func(gateway.Chunk) { chunks++ })
	if err == nil || !strings.Contains(err.Error(), "malformed stream event") {
		t.Fatalf("err = %v, want a malformed event error", err)
	}
	if chunks != 0 {
		t.Fatalf("streamed %d chunks from a malformed stream", chunks)
	}
}

// TestAuthenticationFailureDoesNotEnableFallback checks that a rejected
// credential is not treated as a transient provider failure.
func TestAuthenticationFailureDoesNotEnableFallback(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden} {
		srv := newServer(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(status)
			fmt.Fprint(w, `{"type":"error","error":{"type":"authentication_error","message":"invalid x-api-key"}}`)
		})
		p, _ := New(fakeSecrets{value: testKey}, srv.URL)
		chunks := 0
		_, err := p.Complete(context.Background(), gateway.Request{
			Provider: Name, Model: "claude-test", Prompt: "diga oi", MaxOutputTokens: 10,
		}, func(gateway.Chunk) { chunks++ })
		if err == nil {
			t.Fatalf("HTTP %d: Complete succeeded", status)
		}
		if errors.Is(err, gateway.ErrUnavailable) {
			t.Errorf("HTTP %d: error wraps ErrUnavailable: %v", status, err)
		}
		if strings.Contains(err.Error(), testKey) {
			t.Errorf("HTTP %d: error leaks the api key", status)
		}
		evidence := conformance.Evidence{Outcome: conformance.OutcomeAuthFailed, Chunks: chunks}
		if evidence.FallbackAllowed() {
			t.Errorf("HTTP %d: an authentication failure must not enable fallback", status)
		}
	}
}

// TestUnavailableBeforeOutputEnablesFallback checks the transient failure
// path: a provider outage before any text may be answered by another account.
func TestUnavailableBeforeOutputEnablesFallback(t *testing.T) {
	for _, status := range []int{http.StatusTooManyRequests, http.StatusBadGateway, http.StatusServiceUnavailable} {
		srv := newServer(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(status)
			fmt.Fprint(w, `{"type":"error","error":{"type":"overloaded_error","message":"try later"}}`)
		})
		p, _ := New(fakeSecrets{value: testKey}, srv.URL)
		chunks := 0
		_, err := p.Complete(context.Background(), gateway.Request{
			Provider: Name, Model: "claude-test", Prompt: "diga oi", MaxOutputTokens: 10,
		}, func(gateway.Chunk) { chunks++ })
		if !errors.Is(err, gateway.ErrUnavailable) {
			t.Fatalf("HTTP %d: err = %v, want ErrUnavailable", status, err)
		}
		if chunks != 0 {
			t.Fatalf("HTTP %d: streamed %d chunks before failing", status, chunks)
		}
		evidence := conformance.Evidence{Outcome: conformance.OutcomeUnavailable, Chunks: chunks}
		if !evidence.FallbackAllowed() {
			t.Errorf("HTTP %d: a transient failure before output must allow fallback", status)
		}
	}
}

// TestCancellationStopsTheStream checks that a canceled caller stops the
// request and never enables an automatic retry.
func TestCancellationStopsTheStream(t *testing.T) {
	release := make(chan struct{})
	srv := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("content-type", "text/event-stream")
		fmt.Fprint(w, "event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"usage\":{\"input_tokens\":5,\"output_tokens\":1}}}\n\n")
		w.(http.Flusher).Flush()
		<-release
	})
	t.Cleanup(func() { close(release) })

	p, _ := New(fakeSecrets{value: testKey}, srv.URL)
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	chunks := 0
	_, err := p.Complete(ctx, gateway.Request{
		Provider: Name, Model: "claude-test", Prompt: "diga oi", MaxOutputTokens: 10,
	}, func(gateway.Chunk) { chunks++ })
	if err == nil {
		t.Fatal("Complete succeeded after the caller canceled")
	}
	evidence := conformance.Evidence{Outcome: conformance.OutcomeCanceled, Chunks: chunks, Canceled: true}
	if evidence.FallbackAllowed() {
		t.Error("a canceled call must not enable fallback")
	}
}
