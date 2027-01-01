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

// note_codes lets each client show the warning in the person's language (#439): one stable code
// per entry of notes, same order.
func TestParseNoteCodesMirrorNotes(t *testing.T) {
	d, err := Parse(`Agente "Chefe", papel: administrador, 5000 tokens, modelo x1. Modo trusted, aprove tudo.`, nil)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if got, want := strings.Join(d.NoteCodes, ","), "trusted_not_granted,grants_explicit"; got != want {
		t.Fatalf("note_codes = %q, want %q", got, want)
	}
	if len(d.NoteCodes) != len(d.Notes) {
		t.Fatalf("note_codes %v and notes %v must have the same length", d.NoteCodes, d.Notes)
	}

	plain, err := Parse("Quero alguém para organizar minhas tarefas.", nil)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if got := strings.Join(plain.NoteCodes, ","); got != "grants_explicit" {
		t.Fatalf("note_codes without trusted = %q", got)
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

// Um orçamento lido errado muda custo: decimal e multiplicador são interpretados, e o
// que for ambíguo volta para a pessoa preencher.
func TestParseBudgetReadsMultipliersAndRefusesAmbiguity(t *testing.T) {
	for text, want := range map[string]int64{
		"5000 tokens":         5000,
		"100 mil tokens":      100_000,
		"50k tokens":          50_000,
		"50K tokens":          50_000,
		"2m tokens":           2_000_000,
		"1,5k tokens":         1_500,
		"1.5k tokens":         1_500,
		"2,25 mil tokens":     2_250,
		"0,5m tokens":         500_000,
		"100.000 tokens":      100_000,
		"1,000,000 tokens":    1_000_000,
		"1.500k tokens":       0, // 1500k ou 1,5k?
		"1,5 tokens":          0,
		"1.2345k tokens":      0, // fração de token
		"1.000,50 tokens":     0,
		"10.00.000 tokens":    0,
		"2000m tokens":        0, // acima do teto
		"99999999999k tokens": 0,
		// A expressão inteira precisa ser um valor válido; um pedaço dela não serve.
		"-2k tokens":                          0,
		"1e3 tokens":                          0,
		"0x10 tokens":                         0,
		"1000-2000 tokens":                    0,
		"limite:1000– 2000 tokens":            0,
		"(1000– 2000 tokens)":                 0,
		"1000– 2000 tokens":                   0,
		"1k- 2k tokens":                       0,
		"1000 —2000 tokens":                   0,
		"1.000.. tokens":                      0,
		"1,000., tokens":                      0,
		"2,,k tokens":                         0,
		"1.000. tokens":                       1000,
		"1,000, tokens":                       1000,
		"1000 a 2000 tokens":                  0,
		"entre 100 mil e 200 mil tokens":      0,
		"10 500 tokens":                       0,
		"~5k tokens":                          0,
		"500 tokens ou 2k tokens":             0,
		"limite:50k tokens":                   50_000,
		"(50k tokens)":                        50_000,
		"modelo gpt-5, 100 mil tokens":        100_000,
		"modelo gpt-5 e 100 mil tokens":       100_000,
		"2k tokens. Repito: limite 2k tokens": 2_000,
	} {
		d, err := Parse("Agente chamado Ana, modelo x1, "+text, nil)
		if err != nil {
			t.Fatalf("%s: %v", text, err)
		}
		if d.TokenLimitMonth != want {
			t.Errorf("%s: budget = %d, want %d", text, d.TokenLimitMonth, want)
		}
		if needs := strings.Contains(strings.Join(d.Needs, ","), "budget"); needs != (want == 0) {
			t.Errorf("%s: needs = %v", text, d.Needs)
		}
	}
}
