package privacy

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"calango/internal/core"
	"calango/internal/vault"
)

type fakeRepo struct {
	agents   []core.Agent
	memories []core.Memory
	convers  []core.Conversation
	messages map[string][]core.Message
	accounts []core.ProviderAccount
	routines []core.Routine
	tasks    []core.Task
	devices  []core.Device
	items    []vault.Item
}

func (f fakeRepo) ListAgents(context.Context, string) ([]core.Agent, error) { return f.agents, nil }
func (f fakeRepo) ListMemories(context.Context, string) ([]core.Memory, error) {
	return f.memories, nil
}
func (f fakeRepo) ListConversations(context.Context, string) ([]core.Conversation, error) {
	return f.convers, nil
}
func (f fakeRepo) ListMessages(_ context.Context, id string) ([]core.Message, error) {
	return f.messages[id], nil
}
func (f fakeRepo) ListProviderAccounts(context.Context, string) ([]core.ProviderAccount, error) {
	return f.accounts, nil
}
func (f fakeRepo) ListRoutines(context.Context, string) ([]core.Routine, error) {
	return f.routines, nil
}
func (f fakeRepo) ListTasks(context.Context, string) ([]core.Task, error)     { return f.tasks, nil }
func (f fakeRepo) ListDevices(context.Context, string) ([]core.Device, error) { return f.devices, nil }
func (f fakeRepo) ListItems(context.Context, string) ([]vault.Item, error)    { return f.items, nil }

func TestExportManifestCountsAndOmitsSecrets(t *testing.T) {
	at := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	repo := fakeRepo{
		agents:   []core.Agent{{ID: "ag1", Name: "Ana", Role: "assistente", Instructions: "seja breve", TokenLimitMonth: 1000, CreatedAt: at}},
		memories: []core.Memory{{ID: "m1", Scope: core.ScopeAccount, Kind: "fact", Text: "prefere café", CreatedAt: at}},
		convers:  []core.Conversation{{ID: "c1", Title: "dia", CreatedAt: at}},
		messages: map[string][]core.Message{"c1": {{ID: "msg1", AuthorKind: core.AuthorPerson, Body: "planeje meu dia", CreatedAt: at}}},
		accounts: []core.ProviderAccount{{ID: "a1", Kind: "anthropic", Label: "default", CreatedAt: at}},
		routines: []core.Routine{{ID: "r1", AgentID: "ag1", Name: "diária", Prompt: "resuma", Schedule: "0 9 * * *", CreatedAt: at}},
		tasks:    []core.Task{{ID: "t1", Title: "revisar", State: "open", Origin: "manual", CreatedAt: at}},
		devices:  []core.Device{{ID: "d1", Name: "pop", Platform: "linux", Scope: core.ScopeFull, TokenDigest: "digest-secret", CreatedAt: at}},
		items:    []vault.Item{{Name: "api-key", CreatedAt: at, UpdatedAt: at}},
	}
	svc, err := NewService(repo, func() time.Time { return at })
	if err != nil {
		t.Fatal(err)
	}
	export, err := svc.Export(context.Background(), "owner-1")
	if err != nil {
		t.Fatal(err)
	}
	if export.Manifest.SchemaVersion != SchemaVersion || export.Manifest.OwnerID != "owner-1" || !export.Manifest.GeneratedAt.Equal(at) {
		t.Fatalf("manifest = %+v", export.Manifest)
	}
	c := export.Manifest.Counts
	if c.Agents != 1 || c.Memories != 1 || c.Conversations != 1 || c.Messages != 1 || c.ProviderAccounts != 1 || c.Routines != 1 || c.Tasks != 1 || c.Devices != 1 || c.VaultItems != 1 {
		t.Fatalf("counts = %+v", c)
	}
	raw, err := json.Marshal(export)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "digest-secret") {
		t.Fatal("export leaked the device token digest")
	}
	// O item do cofre sai só com nome e timestamps.
	if strings.Contains(string(raw), "Ciphertext") || strings.Contains(string(raw), "KeyVersion") {
		t.Fatal("export leaked vault envelope fields")
	}
	if len(export.Conversations[0].Messages) != 1 || export.Conversations[0].Messages[0].Body != "planeje meu dia" {
		t.Fatalf("messages = %+v", export.Conversations[0].Messages)
	}
}

func TestExportRequiresOwner(t *testing.T) {
	svc, _ := NewService(fakeRepo{}, time.Now)
	if _, err := svc.Export(context.Background(), ""); err == nil {
		t.Fatal("export without owner should fail")
	}
}
