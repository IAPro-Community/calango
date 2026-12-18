package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestConnectorsAndGrantsThroughHTTP(t *testing.T) {
	h := newTestHandler(t)
	agentID := createTestAgent(t, h)

	expectStatus(t, call(t, h, http.MethodGet, "/v1/connectors", "", ""), http.StatusUnauthorized)

	// The URL points at a closed port, so the connector cannot answer.
	rec := call(t, h, http.MethodPost, "/v1/connectors", testToken,
		`{"name":"notes","transport":"http","url":"http://127.0.0.1:9/mcp"}`)
	expectStatus(t, rec, http.StatusCreated)
	var created struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil || created.ID == "" {
		t.Fatalf("created connector body %q: %v", rec.Body.String(), err)
	}
	expectStatus(t, call(t, h, http.MethodPost, "/v1/connectors", testToken,
		`{"name":"bad","transport":"ftp","url":"http://127.0.0.1:9/mcp"}`), http.StatusBadRequest)

	list := call(t, h, http.MethodGet, "/v1/connectors", testToken, "")
	expectStatus(t, list, http.StatusOK)
	if !strings.Contains(list.Body.String(), `"name":"notes"`) {
		t.Fatalf("connectors = %s, want notes", list.Body.String())
	}

	grantPath := "/v1/agents/" + agentID + "/tools/" + created.ID
	expectStatus(t, call(t, h, http.MethodPut, grantPath, testToken, `{"access":"read"}`), http.StatusNoContent)
	expectStatus(t, call(t, h, http.MethodPut, grantPath, testToken, `{"access":"write"}`), http.StatusNoContent)
	expectStatus(t, call(t, h, http.MethodPut, grantPath, testToken, `{"access":"admin"}`), http.StatusBadRequest)

	grants := call(t, h, http.MethodGet, "/v1/agents/"+agentID+"/tools", testToken, "")
	expectStatus(t, grants, http.StatusOK)
	if !strings.Contains(grants.Body.String(), `"access":"write"`) {
		t.Fatalf("grants = %s, want write access", grants.Body.String())
	}

	expectStatus(t, call(t, h, http.MethodPut, grantPath, testToken, `{"access":"none"}`), http.StatusNoContent)
	grants = call(t, h, http.MethodGet, "/v1/agents/"+agentID+"/tools", testToken, "")
	if got := strings.TrimSpace(grants.Body.String()); got != "[]" {
		t.Fatalf("grants after none = %s, want []", got)
	}

	unreachable := call(t, h, http.MethodGet, "/v1/connectors/"+created.ID+"/tools", testToken, "")
	expectStatus(t, unreachable, http.StatusBadGateway)
	if got := errorCode(t, unreachable); got != codeConnectorUnavailable {
		t.Fatalf("error code = %q, want %s", got, codeConnectorUnavailable)
	}
	message := unreachable.Body.String()
	for _, hint := range []string{"executable and arguments", "MCP Streamable HTTP endpoint address and authentication requirements"} {
		if !strings.Contains(message, hint) {
			t.Errorf("missing connector setup hint %q", hint)
		}
	}
	if strings.Contains(message, "127.0.0.1") {
		t.Error("unavailable response exposed the configured endpoint")
	}

	expectStatus(t, call(t, h, http.MethodDelete, "/v1/connectors/"+created.ID, testToken, ""), http.StatusNoContent)
	expectStatus(t, call(t, h, http.MethodDelete, "/v1/connectors/"+created.ID, testToken, ""), http.StatusNotFound)
}

func TestReadScopeCannotManageConnectors(t *testing.T) {
	h := newTestHandler(t)
	reader := pairDevice(t, h, issuePairingCode(t, h, "read"))

	expectStatus(t, call(t, h, http.MethodGet, "/v1/connectors", reader.Token, ""), http.StatusOK)
	rec := call(t, h, http.MethodPost, "/v1/connectors", reader.Token,
		`{"name":"notes","transport":"http","url":"http://127.0.0.1:9/mcp"}`)
	expectStatus(t, rec, http.StatusForbidden)
	if got := errorCode(t, rec); got != "forbidden" {
		t.Fatalf("error code = %q, want forbidden", got)
	}
}

func TestConnectorDiagnosticsExposeOnlyMetadataToLocalOwner(t *testing.T) {
	h := newTestHandler(t)
	remote, toolCalls := proofRemote(t)
	t.Cleanup(remote.CloseClientConnections)
	register := func(body string) string {
		t.Helper()
		rec := call(t, h, http.MethodPost, "/v1/connectors", testToken, body)
		expectStatus(t, rec, http.StatusCreated)
		var out connectorResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || out.ID == "" {
			t.Fatal("failed to decode registered connector", err)
		}
		return out.ID
	}
	register(`{"name":"local-test","transport":"stdio","command":"/never-start-this-fixture","args":["private-argument"]}`)
	remoteID := register(fmt.Sprintf(`{"name":"remote-test","transport":"http","url":%q}`, remote.URL))
	summary := "/v1/connectors/summary"
	probe := "/v1/connectors/" + remoteID + "/catalog-probe"
	expectStatus(t, call(t, h, http.MethodGet, summary, "", ""), http.StatusUnauthorized)
	paired := pairDevice(t, h, issuePairingCode(t, h, "full"))
	expectStatus(t, call(t, h, http.MethodGet, summary, paired.Token, ""), http.StatusForbidden)
	expectStatus(t, call(t, h, http.MethodPost, probe, paired.Token, ""), http.StatusForbidden)
	cookie, web := loginWeb(t, h, issuePairingCode(t, h, "full"))
	for _, check := range []struct{ method, path string }{{http.MethodGet, summary}, {http.MethodPost, probe}} {
		expectStatus(t, webCall(t, h, check.method, check.path, "", cookie, web.CSRFToken), http.StatusForbidden)
	}
	rec := call(t, h, http.MethodGet, summary, testToken, "")
	expectStatus(t, rec, http.StatusOK)
	var rows []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &rows); err != nil || len(rows) != 2 {
		t.Fatalf("summary: %q (%v)", rec.Body.String(), err)
	}
	for _, row := range rows {
		if len(row) != 3 || row["id"] == nil || row["name"] == nil || row["transport"] == nil {
			t.Fatalf("unexpected summary fields: %v", row)
		}
	}
	rec = call(t, h, http.MethodPost, probe, testToken, "")
	expectStatus(t, rec, http.StatusOK)
	if got := strings.TrimSpace(rec.Body.String()); got != `{"tool_count":1}` {
		t.Fatalf("catalog probe returned unexpected data: %q", got)
	}
	if got := toolCalls.Load(); got != 0 {
		t.Fatalf("probing executed a tool: %d calls", got)
	}
}
