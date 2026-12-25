package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"calango/internal/core"
	"calango/internal/privacy"
)

func TestPrivacyExportRequiresReadAndHasNoStore(t *testing.T) {
	h, _ := newTestEnv(t)

	// O token local tem escopo full; um read-scope pareado continua podendo ler a exportação.
	rec := call(t, h, http.MethodGet, "/v1/privacy/export", testToken, "")
	expectStatus(t, rec, http.StatusOK)
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	if got := rec.Header().Get("Content-Disposition"); !strings.Contains(got, "attachment") {
		t.Fatalf("Content-Disposition = %q, want attachment", got)
	}
	var doc privacy.Export
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatalf("decode export: %v", err)
	}
	if doc.Manifest.SchemaVersion != privacy.SchemaVersion || doc.Manifest.OwnerID != testOwner {
		t.Fatalf("manifest = %+v", doc.Manifest)
	}
}

func TestPrivacyExportOmitsVaultValues(t *testing.T) {
	h, _ := newTestEnv(t)
	put := call(t, h, http.MethodPut, "/v1/vault/api-key", testToken, `{"value":"valor-secreto"}`)
	expectStatus(t, put, http.StatusOK)

	rec := call(t, h, http.MethodGet, "/v1/privacy/export", testToken, "")
	expectStatus(t, rec, http.StatusOK)
	body := rec.Body.String()
	if strings.Contains(body, "valor-secreto") {
		t.Fatal("privacy export leaked a vault secret value")
	}
	if !strings.Contains(body, `"api-key"`) {
		t.Fatal("privacy export should keep the vault item name as metadata")
	}
}

func TestPrivacyExportCarriesTheOwnersRecords(t *testing.T) {
	h, _ := newTestEnv(t)
	agent := call(t, h, http.MethodPost, "/v1/agents", testToken, `{"name":"Ana","token_limit_month":1000,"providers":[{"account_id":"`+testAccountID+`","model":"claude-test"}]}`)
	expectStatus(t, agent, http.StatusCreated)
	mem := call(t, h, http.MethodPost, "/v1/memories", testToken, `{"scope":"account","kind":"fact","text":"gosta de chá"}`)
	expectStatus(t, mem, http.StatusCreated)
	skill := call(t, h, http.MethodPost, "/v1/skills", testToken, `{"scope":"account","name":"resumo","body_md":"Resuma em três linhas."}`)
	expectStatus(t, skill, http.StatusCreated)

	rec := call(t, h, http.MethodGet, "/v1/privacy/export", testToken, "")
	expectStatus(t, rec, http.StatusOK)
	var doc privacy.Export
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatalf("decode export: %v", err)
	}
	if doc.Manifest.Counts.Agents != 1 || doc.Manifest.Counts.Memories != 1 {
		t.Fatalf("counts = %+v", doc.Manifest.Counts)
	}
	if len(doc.Skills) != 1 || doc.Skills[0].BodyMD != "Resuma em três linhas." {
		t.Fatalf("skills missing: %+v", doc.Skills)
	}
	if doc.Agents[0].Name != "Ana" || doc.Memories[0].Text != "gosta de chá" {
		t.Fatalf("records missing: %+v / %+v", doc.Agents, doc.Memories)
	}
}

func TestPrivacyExportMetadataOnlyWarnsAndIsOwnerScoped(t *testing.T) {
	h, db := newTestEnv(t)
	now := time.Now().UTC()
	if err := db.InsertProviderAccount(context.Background(), core.ProviderAccount{ID: "00000000000000000000000123", OwnerID: "other-owner", Kind: "anthropic", Label: "foreign-marker", CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	rec := call(t, h, http.MethodGet, "/v1/privacy/export", testToken, "")
	expectStatus(t, rec, http.StatusOK)
	var doc privacy.Export
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.ProviderAccounts) != 1 || doc.ProviderAccounts[0].ID != testAccountID || doc.ProviderAccounts[0].Label != "default" || strings.Contains(rec.Body.String(), "foreign-marker") {
		t.Fatal("export must contain only the local provider account")
	}
	if !doc.Manifest.UnreviewedFreeText {
		t.Fatal("expected warning for metadata-only export")
	}
}
