// Cobertura de auditoria da issue #61: toda ação administrativa relevante deixa um evento com
// identificadores, nunca com segredo. O teste usa o store real, então a cadeia consultada é a
// mesma que o operador exporta.
package api

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestAdminActionsAppendAuditEvents(t *testing.T) {
	h, database := newTestEnv(t)

	create := call(t, h, http.MethodPost, "/v1/agents", testToken, fmt.Sprintf(`{"name":"Ana","token_limit_month":1000,%s}`, testChain))
	expectStatus(t, create, http.StatusCreated)

	mem := call(t, h, http.MethodPost, "/v1/memories", testToken, `{"scope":"account","kind":"fact","text":"prefere café"}`)
	expectStatus(t, mem, http.StatusCreated)

	rot := call(t, h, http.MethodPost, "/v1/auth/rotate-token", testToken, "")
	expectStatus(t, rot, http.StatusOK)

	got, err := database.ExportAudit(t.Context())
	if err != nil {
		t.Fatalf("export audit: %v", err)
	}
	actions := map[string]bool{}
	for _, record := range got.Records {
		actions[record.Fields.Action] = true
	}
	for _, want := range []string{"agent.created", "memory.created", "auth.token_rotated"} {
		if !actions[want] {
			t.Fatalf("audit chain is missing %q; got %v", want, actions)
		}
	}
}

func TestAdminAuditDoesNotLeakSecrets(t *testing.T) {
	h, database := newTestEnv(t)
	call(t, h, http.MethodPut, "/v1/vault/api-key", testToken, `{"value":"s3cr3t-value"}`)
	got, err := database.ExportAudit(t.Context())
	if err != nil {
		t.Fatalf("export audit: %v", err)
	}
	for _, record := range got.Records {
		if strings.Contains(record.Fields.FactsJSON, "s3cr3t-value") {
			t.Fatalf("audit entry %q leaked the secret value", record.Fields.Action)
		}
	}
}
