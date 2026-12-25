// Descoberta de primeiro uso (issue #46): disponibilidade e contagens, nunca segredos,
// prompts, resultados ou caminho bruto.
package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"calango/internal/privacy"
)

func TestDiscoveryReportsAvailabilityWithoutSecrets(t *testing.T) {
	h, _ := newTestEnv(t)
	put := call(t, h, http.MethodPut, "/v1/vault/api-key", testToken, `{"value":"valor-secreto"}`)
	expectStatus(t, put, http.StatusOK)
	agent := call(t, h, http.MethodPost, "/v1/agents", testToken, `{"name":"Ana","token_limit_month":1000,"providers":[{"account_id":"`+testAccountID+`","model":"claude-test"}]}`)
	expectStatus(t, agent, http.StatusCreated)

	rec := call(t, h, http.MethodGet, "/v1/discovery", testToken, "")
	expectStatus(t, rec, http.StatusOK)
	var got privacy.Discovery
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode discovery: %v", err)
	}
	if !got.Node.Up || got.Agents.Count != 1 || got.Vault.ItemCount != 1 || got.Providers.AccountCount < 1 || len(got.Providers.Kinds) == 0 {
		t.Fatalf("discovery = %+v", got)
	}
	body := rec.Body.String()
	if strings.Contains(body, "valor-secreto") || strings.Contains(body, "Ana") || strings.Contains(body, "api-key") {
		t.Fatalf("discovery leaked content: %s", body)
	}
}
