package api

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"calango/internal/core"
	"calango/internal/gateway"
)

func TestUsageIsReadScopedAndEmptyIsAnArray(t *testing.T) {
	h := newTestHandler(t)
	read := pairDevice(t, h, issuePairingCode(t, h, "read"))
	approveOnly := pairDevice(t, h, issuePairingCode(t, h, "approve_only"))

	rec := call(t, h, http.MethodGet, "/v1/usage", testToken, "")
	expectStatus(t, rec, http.StatusOK)
	if got := strings.TrimSpace(rec.Body.String()); got != "[]" {
		t.Fatalf("empty usage body = %q, want []", got)
	}
	expectStatus(t, call(t, h, http.MethodGet, "/v1/usage", read.Token, ""), http.StatusOK)
	expectStatus(t, call(t, h, http.MethodGet, "/v1/usage", approveOnly.Token, ""), http.StatusForbidden)
}

func TestUsageRejectsBadParameters(t *testing.T) {
	h := newTestHandler(t)
	cases := map[string]string{
		"group_by=provider": "/v1/usage?group_by=provider",
		"from not RFC 3339": "/v1/usage?from=yesterday",
		"to not after from": "/v1/usage?from=2026-05-02T00:00:00Z&to=2026-05-01T00:00:00Z",
	}
	for name, path := range cases {
		t.Run(name, func(t *testing.T) {
			rec := call(t, h, http.MethodGet, path, testToken, "")
			expectStatus(t, rec, http.StatusBadRequest)
			if code := errorCode(t, rec); code != codeInvalidInput {
				t.Fatalf("error code = %q, want %q", code, codeInvalidInput)
			}
		})
	}
}

func TestUsagePreservesFractionalFilterBounds(t *testing.T) {
	h, db := newTestEnv(t)
	agentID := createTestAgent(t, h)
	at := time.Date(2026, 12, 31, 23, 59, 59, 999_000_000, time.UTC)
	for i, tokens := range []int64{2, 5} {
		instant := at.Add(time.Duration(i) * time.Millisecond)
		id, err := core.NewID(instant)
		if err != nil {
			t.Fatal(err)
		}
		if err := db.RecordUsage(t.Context(), gateway.Record{
			ID: id, At: instant,
			Caller: gateway.Caller{AgentID: agentID}, Provider: "fake", Model: "fixture",
			TokensIn: tokens, CostStatus: gateway.CostUnknown,
		}); err != nil {
			t.Fatal(err)
		}
	}

	for _, tc := range []struct {
		name, from, to string
		want           int64
	}{
		{"lower fraction excludes floored row", "2026-12-31T23:59:59.999000001Z", "", 5},
		{"upper fraction includes floored row", "", "2026-12-31T20:59:59.999000001-03:00", 2},
		{"exact edges stay half-open", "2026-12-31T23:59:59.999Z", "2027-01-01T00:00:00Z", 2},
		{"neither row lies inside same millisecond", "2026-12-31T23:59:59.999000001Z", "2026-12-31T23:59:59.999999999Z", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q := url.Values{"from": {tc.from}, "to": {tc.to}}
			rec := call(t, h, http.MethodGet, "/v1/usage?"+q.Encode(), testToken, "")
			expectStatus(t, rec, http.StatusOK)
			var rows []usageRow
			if err := json.Unmarshal(rec.Body.Bytes(), &rows); err != nil {
				t.Fatal(err)
			}
			if tc.want == 0 {
				if len(rows) != 0 {
					t.Fatalf("expected no matching rows, got %+v", rows)
				}
			} else if len(rows) != 1 || rows[0].Key != agentID || rows[0].TokensIn != tc.want {
				t.Fatalf("got %+v; want %d tokens for the test agent", rows, tc.want)
			}
		})
	}
}
