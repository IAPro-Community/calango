package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func pairingClient(t *testing.T, requests *[]string, status int, body string) *apiClient {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var sent struct {
			Scope string `json:"scope"`
		}
		_ = json.NewDecoder(r.Body).Decode(&sent)
		*requests = append(*requests, r.Method+" "+r.URL.Path+" "+r.Header.Get("Authorization")+" "+sent.Scope)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return &apiClient{base: srv.URL, token: "tok-de-teste", http: srv.Client()}
}

func TestPairingCodePrintsOnlyTheCode(t *testing.T) {
	var requests []string
	c := pairingClient(t, &requests, http.StatusCreated, `{"code":"ABCD2345","scope":"read","expires_at":"2999-01-01T00:00:00Z"}`)
	var out, errBuf strings.Builder
	if code := headlessPairingCode(context.Background(), c, []string{"--scope", "read"}, &out, &errBuf); code != exitOK {
		t.Fatalf("code=%d stderr=%s", code, errBuf.String())
	}
	if out.String() != "ABCD2345\n" {
		t.Fatalf("stdout = %q", out.String())
	}
	if strings.Contains(errBuf.String(), "ABCD2345") || strings.Contains(errBuf.String(), "tok-de-teste") || !strings.Contains(errBuf.String(), "escopo read") {
		t.Fatalf("stderr = %q", errBuf.String())
	}
	if len(requests) != 1 || requests[0] != "POST /v1/pairing-codes Bearer tok-de-teste read" {
		t.Fatalf("requests = %q", requests)
	}
}

// O acesso total nunca sai por omissão: sem escopo válido, nada é pedido ao daemon.
func TestPairingCodeRequiresAnExplicitScope(t *testing.T) {
	for _, args := range [][]string{nil, {"--scope", ""}, {"--scope", "admin"}, {"full"}, {"--scope", "read", "extra"}, {"--escopo", "read"}} {
		var requests []string
		c := pairingClient(t, &requests, http.StatusCreated, `{}`)
		var out, errBuf strings.Builder
		if code := headlessPairingCode(context.Background(), c, args, &out, &errBuf); code != exitError || len(requests) != 0 || out.Len() != 0 {
			t.Errorf("%q: code=%d requests=%q stdout=%q", args, code, requests, out.String())
		}
	}
}

func TestPairingCodeRefusesUnexpectedAnswers(t *testing.T) {
	for name, tc := range map[string]struct {
		status int
		body   string
	}{
		"denied":      {http.StatusForbidden, `{"error":{"code":"forbidden","message":"no"}}`},
		"not json":    {http.StatusCreated, `<html>`},
		"bad code":    {http.StatusCreated, `{"code":"x","scope":"read","expires_at":"2999-01-01T00:00:00Z"}`},
		"no expiry":   {http.StatusCreated, `{"code":"ABCD2345","scope":"read"}`},
		"bad expiry":  {http.StatusCreated, `{"code":"ABCD2345","scope":"read","expires_at":"logo"}`},
		"expired":     {http.StatusCreated, `{"code":"ABCD2345","scope":"read","expires_at":"2020-01-01T00:00:00Z"}`},
		"wider scope": {http.StatusCreated, `{"code":"ABCD2345","scope":"full","expires_at":"2999-01-01T00:00:00Z"}`},
	} {
		var requests []string
		c := pairingClient(t, &requests, tc.status, tc.body)
		var out, errBuf strings.Builder
		if code := headlessPairingCode(context.Background(), c, []string{"--scope=read"}, &out, &errBuf); code != exitError || out.Len() != 0 || strings.Contains(errBuf.String(), "ABCD2345") {
			t.Errorf("%s: code=%d stdout=%q stderr=%q", name, code, out.String(), errBuf.String())
		}
	}
}
