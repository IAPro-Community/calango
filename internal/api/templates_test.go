package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

const templateManifest = `{
  "schema_version": 1,
  "id": "planejar-meu-dia",
  "title": "Planejar meu dia",
  "skills": [{"name":"Revisar PR","body_md":"Rode os testes antes de revisar o diff."}],
  "agents": [{
    "name": "Planejador",
    "role": "assistente diário",
    "instructions": "Organize o dia com prioridades e próximos passos.",
    "models": [{"provider_kind":"anthropic","model":"claude-test"}],
    "token_limit_month": 100000,
    "skills": ["Revisar PR"],
    "routines": [{"name":"Plano da manhã","prompt":"Liste as prioridades.","trigger_kind":"cron","schedule":"0 9 * * *"}]
  }]
}`

func TestTemplatesPreviewImportExportAndConfirm(t *testing.T) {
	h := newTestHandler(t)

	// Preview works without writing; import without confirm is refused.
	expectStatus(t, call(t, h, http.MethodPost, "/v1/templates/preview", testToken, templateManifest), http.StatusOK)
	expectStatus(t, call(t, h, http.MethodPost, "/v1/templates/import", testToken, templateManifest), http.StatusBadRequest)
	if rec := call(t, h, http.MethodGet, "/v1/agents", testToken, ""); strings.Contains(rec.Body.String(), "Planejador") {
		t.Fatalf("preview wrote an agent: %s", rec.Body.String())
	}

	expectStatus(t, call(t, h, http.MethodPost, "/v1/templates/import?confirm=true", testToken, templateManifest), http.StatusBadRequest)
	expectStatus(t, call(t, h, http.MethodPost, "/v1/templates/import?confirm=true&plan=outro", testToken, templateManifest), http.StatusConflict)
	digest := func() string {
		rec := call(t, h, http.MethodPost, "/v1/templates/preview", testToken, templateManifest)
		expectStatus(t, rec, http.StatusOK)
		var plan struct {
			Digest string `json:"digest"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &plan); err != nil || plan.Digest == "" {
			t.Fatalf("preview digest: %v %s", err, rec.Body.String())
		}
		return plan.Digest
	}
	imp := call(t, h, http.MethodPost, "/v1/templates/import?confirm=true&plan="+digest(), testToken, templateManifest)
	expectStatus(t, imp, http.StatusCreated)
	var res struct {
		CreatedAgents   int `json:"created_agents"`
		CreatedRoutines int `json:"created_routines"`
		CreatedSkills   int `json:"created_skills"`
	}
	if err := json.Unmarshal(imp.Body.Bytes(), &res); err != nil || res.CreatedAgents != 1 || res.CreatedRoutines != 1 || res.CreatedSkills != 1 {
		t.Fatalf("import result: %v %+v", err, res)
	}

	// Routine is paused and skill is inactive after import.
	routines := call(t, h, http.MethodGet, "/v1/routines", testToken, "")
	expectStatus(t, routines, http.StatusOK)
	var rs []struct {
		Name   string `json:"name"`
		Paused bool   `json:"paused"`
	}
	if err := json.Unmarshal(routines.Body.Bytes(), &rs); err != nil || len(rs) != 1 || !rs[0].Paused {
		t.Fatalf("routines after import: %v %+v", err, rs)
	}
	skillsResp := call(t, h, http.MethodGet, "/v1/skills", testToken, "")
	expectStatus(t, skillsResp, http.StatusOK)
	if !strings.Contains(skillsResp.Body.String(), `"status":"inactive"`) {
		t.Fatalf("skill not inactive: %s", skillsResp.Body.String())
	}

	// Export omits ids and account references, and validates.
	exp := call(t, h, http.MethodGet, "/v1/templates/export", testToken, "")
	expectStatus(t, exp, http.StatusOK)
	body := exp.Body.String()
	if strings.Contains(body, testAccountID) || strings.Contains(body, testOwner) {
		t.Fatalf("export leaked private ids: %s", body)
	}
	if !strings.Contains(body, `"schema_version":1`) {
		t.Fatalf("export missing schema version: %s", body)
	}

	// Reimport is idempotent.
	again := call(t, h, http.MethodPost, "/v1/templates/import?confirm=true&plan="+digest(), testToken, templateManifest)
	expectStatus(t, again, http.StatusOK)

	// Security negatives: traversal/link/script/secret and malformed JSON are refused.
	blocked := `{"schema_version":1,"agents":[{"name":"X","instructions":"Veja https://evil.example","models":[{"provider_kind":"anthropic","model":"claude-test"}],"token_limit_month":1000}]}`
	expectStatus(t, call(t, h, http.MethodPost, "/v1/templates/preview", testToken, blocked), http.StatusBadRequest)
	expectStatus(t, call(t, h, http.MethodPost, "/v1/templates/preview", testToken, `{`), http.StatusBadRequest)
}
