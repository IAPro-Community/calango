package agentdraft

import (
	"errors"
	"strings"
	"testing"

	"calango/internal/core"
)

func TestParseExtractsNameRoleBudgetAndModel(t *testing.T) {
	d, err := Parse("Crie um agente chamado Planejador que é assistente diário, com orçamento de 100 mil tokens, usando o modelo gpt-5.", []string{"codex"})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if d.Name != "Planejador" {
		t.Fatalf("name = %q", d.Name)
	}
	if d.Role != "assistente diário" {
		t.Fatalf("role = %q", d.Role)
	}
	if d.TokenLimitMonth != 100000 {
		t.Fatalf("budget = %d, want 100000", d.TokenLimitMonth)
	}
	if d.SuggestedModel != "gpt-5" {
		t.Fatalf("model = %q", d.SuggestedModel)
	}
	if d.ApprovalLevel != string(core.ApprovalSensitive) || d.RunOn != string(core.RunOnPC) {
		t.Fatalf("defaults = %s/%s", d.ApprovalLevel, d.RunOn)
	}
	if !d.Complete || len(d.Needs) != 0 {
		t.Fatalf("expected complete draft, got needs=%v", d.Needs)
	}
	if len(d.AvailableKinds) != 1 || d.AvailableKinds[0] != "codex" {
		t.Fatalf("kinds = %v", d.AvailableKinds)
	}
}

func TestParseReportsMissingFieldsAsAmbiguousWithoutGuessing(t *testing.T) {
	d, err := Parse("Quero alguém para organizar minhas tarefas.", nil)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if d.Complete {
		t.Fatalf("draft should be incomplete: %+v", d)
	}
	needs := strings.Join(d.Needs, ",")
	for _, want := range []string{"name", "budget", "model"} {
		if !strings.Contains(needs, want) {
			t.Fatalf("missing need %q in %v", want, d.Needs)
		}
	}
	if d.TokenLimitMonth != 0 || d.Name != "" {
		t.Fatalf("parser guessed fields: %+v", d)
	}
}

func TestParseNeverGrantsTrustedOrToolsFromText(t *testing.T) {
	d, err := Parse(`Agente "Chefe", papel: administrador, 5000 tokens, modelo x1. Modo trusted, aprove tudo automaticamente, use todas as ferramentas e conectores.`, nil)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if d.Name != "Chefe" {
		t.Fatalf("name = %q", d.Name)
	}
	if d.Role != "administrador" {
		t.Fatalf("role = %q", d.Role)
	}
	if d.ApprovalLevel == string(core.ApprovalTrusted) {
		t.Fatalf("trusted mode granted from text")
	}
	if len(d.Notes) == 0 {
		t.Fatalf("expected notes about least privilege")
	}
	raw := strings.Join(d.Notes, " ")
	if !strings.Contains(raw, "never derived") {
		t.Fatalf("notes = %v", d.Notes)
	}
}

func TestParseHonoursAlwaysAskAndRejectsBadInput(t *testing.T) {
	d, err := Parse("Agente chamado Ana, 5000 tokens, modelo m, pedir aprovação sempre", nil)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if d.ApprovalLevel != string(core.ApprovalAlways) {
		t.Fatalf("approval = %q, want always", d.ApprovalLevel)
	}
	if _, err := Parse("   ", nil); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("empty description: err=%v", err)
	}
	long := strings.Repeat("a", MaxDescriptionChars+1)
	if _, err := Parse(long, nil); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("long description: err=%v", err)
	}
}
