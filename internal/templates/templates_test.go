package templates_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"calango/internal/agents"
	"calango/internal/core"
	"calango/internal/skills"
	"calango/internal/store"
	"calango/internal/templates"
)

type fixture struct {
	t       *testing.T
	st      *store.Store
	now     time.Time
	svc     *templates.Service
	skillS  *skills.ProposalService
	account map[string]string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	st, err := store.OpenMemory(context.Background())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	now := time.Date(2025, 3, 1, 12, 0, 0, 0, time.UTC)
	f := &fixture{t: t, st: st, now: now, account: map[string]string{}}
	f.svc, err = templates.NewService(templates.Config{
		Repo: st, Now: func() time.Time { return now }, NewID: core.NewID,
	})
	if err != nil {
		t.Fatalf("templates service: %v", err)
	}
	f.skillS, err = skills.NewProposalService(skills.ProposalConfig{Repo: st, Now: func() time.Time { return now }, NewID: core.NewID})
	if err != nil {
		t.Fatalf("skills service: %v", err)
	}
	f.account["owner-a"] = f.seedAccount("owner-a", "codex")
	f.account["owner-b"] = f.seedAccount("owner-b", "codex")
	return f
}

func (f *fixture) seedAccount(owner, kind string) string {
	f.t.Helper()
	id := fmt.Sprintf("acct-%s-%s", owner, kind)
	for len(id) < 26 {
		id += "0"
	}
	a := core.ProviderAccount{ID: id, OwnerID: owner, Kind: kind, Label: "default", CreatedAt: f.now, UpdatedAt: f.now}
	if err := f.st.InsertProviderAccount(context.Background(), a); err != nil {
		f.t.Fatalf("seed account %s/%s: %v", owner, kind, err)
	}
	return id
}

// confirm imports what a preview taken right now shows.
func (f *fixture) confirm(owner string, m templates.Manifest) (templates.Result, error) {
	plan, err := f.svc.Preview(context.Background(), owner, m)
	if err != nil {
		return templates.Result{}, err
	}
	return f.svc.Import(context.Background(), owner, m, plan.Digest)
}

func validManifest() templates.Manifest {
	return templates.Manifest{
		SchemaVersion: 1,
		ID:            "planejar-meu-dia",
		Title:         "Planejar meu dia",
		Skills: []templates.SkillTemplate{{
			Name: "Revisar PR", Description: "Fluxo de revisão",
			BodyMD: "Rode os testes antes de revisar o diff.",
		}},
		Agents: []templates.AgentTemplate{{
			Name:            "Planejador",
			Role:            "assistente diário",
			Instructions:    "Organize o dia da pessoa com prioridades e próximos passos.",
			Models:          []templates.ModelTemplate{{ProviderKind: "codex", Model: "gpt-5"}},
			ReasoningEffort: "medium",
			RunOn:           "pc",
			TokenLimitMonth: 100000,
			ApprovalLevel:   "sensitive",
			Skills:          []string{"Revisar PR"},
			Routines: []templates.RoutineTemplate{{
				Name: "Plano da manhã", Prompt: "Liste as prioridades do dia.",
				TriggerKind: "cron", Schedule: "0 9 * * *", RunOn: "pc",
			}},
		}},
	}
}

func TestImportCreatesPausedRoutineAndInactiveSkillAndIsIdempotent(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	plan, err := f.svc.Preview(ctx, "owner-b", validManifest())
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if len(plan.Agents) != 1 || plan.Agents[0].Action != "create" || plan.Routines[0].Action != "create" || plan.Skills[0].Action != "create" {
		t.Fatalf("plan = %+v", plan)
	}
	// Preview wrote nothing.
	if list, _ := f.st.ListAgents(ctx, "owner-b"); len(list) != 0 {
		t.Fatalf("preview wrote agents: %v", list)
	}

	res, err := f.confirm("owner-b", validManifest())
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if res.CreatedAgents != 1 || res.CreatedRoutines != 1 || res.CreatedSkills != 1 {
		t.Fatalf("result = %+v", res)
	}
	// Routines arrive paused; skills arrive inactive.
	routines, err := f.st.ListRoutines(ctx, "owner-b")
	if err != nil || len(routines) != 1 {
		t.Fatalf("routines: %v len=%d", err, len(routines))
	}
	if !routines[0].Paused {
		t.Fatalf("imported routine must be paused: %+v", routines[0])
	}
	skList, err := f.st.ListSkills(ctx, "owner-b", "", "")
	if err != nil || len(skList) != 1 || skList[0].Status != core.SkillInactive {
		t.Fatalf("skills: %v %+v", err, skList)
	}
	agList, err := f.st.ListAgents(ctx, "owner-b")
	if err != nil || len(agList) != 1 {
		t.Fatalf("agents: %v len=%d", err, len(agList))
	}
	if agList[0].TokenLimitMonth != 100000 || len(agList[0].Providers) != 1 || agList[0].Providers[0].Model != "gpt-5" {
		t.Fatalf("agent = %+v", agList[0])
	}

	// Importing the identical manifest again is idempotent: nothing new is written.
	again, err := f.confirm("owner-b", validManifest())
	if err != nil {
		t.Fatalf("second import: %v", err)
	}
	if again.CreatedAgents != 0 || again.CreatedRoutines != 0 || again.CreatedSkills != 0 || again.SkippedAgents != 1 {
		t.Fatalf("second import = %+v", again)
	}
	if agList, _ := f.st.ListAgents(ctx, "owner-b"); len(agList) != 1 {
		t.Fatalf("duplicate agent created: %d", len(agList))
	}
}

func TestExportRoundTripOmitsPrivateFields(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	acct := f.account["owner-a"]
	agSvc, err := agents.NewService(f.st, func() time.Time { return f.now }, core.NewID)
	if err != nil {
		t.Fatalf("agents service: %v", err)
	}
	view, err := agSvc.Create(ctx, "owner-a", core.Agent{
		Name: "Meu Agente", Role: "papel", Instructions: "Instruções privadas do agente.",
		TokenLimitMonth: 5000, Providers: []core.ProviderRef{{AccountID: acct, Model: "gpt-5"}},
	})
	if err != nil {
		t.Fatalf("create agent: %v", err)
	}
	// a skill and a routine owned by owner-a
	if _, _, err := f.skillS.Propose(ctx, "owner-a", skills.ProposeInput{
		Name: "Skill local", BodyMD: "Instruções da skill local válidas para o teste.", Source: core.SkillSourceUser,
	}); err != nil {
		t.Fatalf("propose skill: %v", err)
	}
	if err := f.st.InsertRoutine(ctx, core.Routine{
		ID: mustID(t, f.now), OwnerID: "owner-a", AgentID: view.ID, Name: "Rotina X", Prompt: "Faça algo.",
		TriggerKind: core.TriggerCron, Schedule: "0 9 * * *", RunOn: core.RunOnPC, NotifyOn: core.NotifyFailure, NextRunAt: f.now,
		CreatedAt: f.now, UpdatedAt: f.now,
	}); err != nil {
		t.Fatalf("insert routine: %v", err)
	}

	m, err := f.svc.Export(ctx, "owner-a", view.ID)
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	if err := m.Validate(); err != nil {
		t.Fatalf("exported manifest invalid: %v", err)
	}
	raw, _ := json.Marshal(m)
	text := string(raw)
	for _, secret := range []string{acct, view.ID, "owner-a", mustID(t, f.now)} {
		if strings.Contains(text, secret) {
			t.Fatalf("export leaked %q: %s", secret, text)
		}
	}
	if strings.Contains(text, "default") {
		t.Fatalf("export leaked account label: %s", text)
	}
	if len(m.Agents) != 1 || m.Agents[0].Name != "Meu Agente" || len(m.Agents[0].Models) != 1 || m.Agents[0].Models[0].ProviderKind != "codex" {
		t.Fatalf("manifest = %+v", m)
	}
	if len(m.Agents[0].Routines) != 1 || m.Agents[0].Routines[0].QuietStart != nil {
		t.Fatalf("routines = %+v", m.Agents[0].Routines)
	}
	// Round-trip into another owner creates the same configuration.
	res, err := f.confirm("owner-b", m)
	if err != nil {
		t.Fatalf("import round-trip: %v", err)
	}
	if res.CreatedAgents != 1 {
		t.Fatalf("round-trip result = %+v", res)
	}
}

func mustID(t *testing.T, at time.Time) string {
	t.Helper()
	id, err := core.NewID(at)
	if err != nil {
		t.Fatalf("id: %v", err)
	}
	return id
}

func TestValidateRefusesTraversalLinksScriptsSecretsAndSize(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*templates.Manifest)
		want   error
	}{
		{"path traversal in name", func(m *templates.Manifest) { m.Agents[0].Name = "../evil" }, core.ErrInvalidInput},
		{"path traversal in instructions", func(m *templates.Manifest) { m.Agents[0].Instructions = "Leia ../segredo" }, templates.ErrBlocked},
		{"external link", func(m *templates.Manifest) { m.Agents[0].Instructions = "Veja https://example.com" }, templates.ErrBlocked},
		{"script tag", func(m *templates.Manifest) { m.Agents[0].Instructions = "Use <script>alert(1)</script>" }, templates.ErrBlocked},
		{"template injection", func(m *templates.Manifest) { m.Agents[0].Instructions = "Valor ${HOME}" }, templates.ErrBlocked},
		{"shebang", func(m *templates.Manifest) { m.Skills[0].BodyMD = "#!/bin/sh\nrm -rf /" }, templates.ErrBlocked},
		{"secret in instructions", func(m *templates.Manifest) { m.Agents[0].Instructions = "Use sk-abcdefghijklmnopqrstuvwxyz123456" }, core.ErrInvalidInput},
		{"bad schema version", func(m *templates.Manifest) { m.SchemaVersion = 99 }, core.ErrInvalidInput},
		{"empty agents", func(m *templates.Manifest) { m.Agents = nil }, core.ErrInvalidInput},
		{"unknown skill ref", func(m *templates.Manifest) { m.Agents[0].Skills = []string{"Inexistente"} }, core.ErrInvalidInput},
		{"invalid token limit", func(m *templates.Manifest) { m.Agents[0].TokenLimitMonth = 0 }, core.ErrInvalidInput},
	}
	for _, tc := range cases {
		m := validManifest()
		tc.mutate(&m)
		err := m.Validate()
		if err == nil || !errors.Is(err, tc.want) {
			t.Fatalf("%s: err=%v, want %v", tc.name, err, tc.want)
		}
	}
}

func TestDecodeManifestRefusesUnknownFieldsMalformedAndOversized(t *testing.T) {
	good, _ := json.Marshal(validManifest())
	if _, err := templates.DecodeManifest(good); err != nil {
		t.Fatalf("decode valid: %v", err)
	}
	if _, err := templates.DecodeManifest([]byte(`{"schema_version":1,"agents":[],"extra":true}`)); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("unknown field: err=%v", err)
	}
	if _, err := templates.DecodeManifest([]byte(`{"schema_version":1,`)); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("malformed: err=%v", err)
	}
	if _, err := templates.DecodeManifest([]byte(`{"schema_version":1,"agents":[]} trailing`)); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("trailing: err=%v", err)
	}
	huge := make([]byte, templates.MaxManifestBytes+1)
	for i := range huge {
		huge[i] = ' '
	}
	if _, err := templates.DecodeManifest(huge); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("oversized: err=%v", err)
	}
}

func TestConflictRollsBackTheWholeImport(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	agSvc, err := agents.NewService(f.st, func() time.Time { return f.now }, core.NewID)
	if err != nil {
		t.Fatalf("agents service: %v", err)
	}
	acctID := f.account["owner-a"]
	// Existing agent with the same name as the manifest, different instructions.
	if _, err := agSvc.Create(ctx, "owner-a", core.Agent{
		Name: "Planejador", Instructions: "Outras instruções completamente diferentes.",
		TokenLimitMonth: 1000, Providers: []core.ProviderRef{{AccountID: acctID, Model: "gpt-5"}},
	}); err != nil {
		t.Fatalf("create existing agent: %v", err)
	}
	if _, err := f.confirm("owner-a", validManifest()); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("import conflict: err=%v", err)
	}
	// Nothing from the manifest may have been written: no skill, no extra routine.
	if list, _ := f.st.ListSkills(ctx, "owner-a", "", ""); len(list) != 0 {
		t.Fatalf("conflict leaked skills: %+v", list)
	}
	if list, _ := f.st.ListRoutines(ctx, "owner-a"); len(list) != 0 {
		t.Fatalf("conflict leaked routines: %+v", list)
	}
	if list, _ := f.st.ListAgents(ctx, "owner-a"); len(list) != 1 {
		t.Fatalf("conflict wrote agents: %d", len(list))
	}
}

func (f *fixture) agent(owner, name string) string {
	f.t.Helper()
	svc, err := agents.NewService(f.st, func() time.Time { return f.now }, core.NewID)
	if err != nil {
		f.t.Fatal(err)
	}
	v, err := svc.Create(context.Background(), owner, core.Agent{
		Name: name, Instructions: "Instruções de " + name + ".", TokenLimitMonth: 5000,
		Providers: []core.ProviderRef{{AccountID: f.account[owner], Model: "gpt-5"}},
	})
	if err != nil {
		f.t.Fatalf("create agent %s: %v", name, err)
	}
	return v.ID
}

func (f *fixture) skill(owner, agentID, name, body string) {
	f.t.Helper()
	in := skills.ProposeInput{Name: name, BodyMD: body, Source: core.SkillSourceUser}
	if agentID != "" {
		in.Scope, in.AgentID = core.SkillScopeAgent, agentID
	}
	if _, created, err := f.skillS.Propose(context.Background(), owner, in); err != nil || !created {
		f.t.Fatalf("propose %s: created=%v err=%v", name, created, err)
	}
}

// Dois agentes com skills de mesmo nome e conteúdo distinto, mais uma skill da conta:
// a ida e volta mantém cada corpo com o seu dono, e repetir a importação não duplica.
func TestRoundTripKeepsHomonymousSkillsWithTheirAgents(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	const bodyA, bodyB, bodyAll = "Revise os testes de unidade.", "Revise a documentação do projeto.", "Resuma o dia em três linhas."
	f.skill("owner-a", f.agent("owner-a", "Ana"), "Revisar", bodyA)
	f.skill("owner-a", f.agent("owner-a", "Bia"), "Revisar", bodyB)
	f.skill("owner-a", "", "Resumir", bodyAll)

	m, err := f.svc.Export(ctx, "owner-a", "")
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	if err := m.Validate(); err != nil {
		t.Fatalf("exported manifest invalid: %v", err)
	}
	for round := range 2 {
		if _, err := f.confirm("owner-b", m); err != nil {
			t.Fatalf("import %d: %v", round, err)
		}
		names := map[string]string{"": ""}
		ags, err := f.st.ListAgents(ctx, "owner-b")
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range ags {
			names[a.ID] = a.Name
		}
		list, err := f.st.ListSkills(ctx, "owner-b", "", "")
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]string{}
		for _, sk := range list {
			got[names[sk.AgentID]+"/"+sk.Name] = sk.BodyMD
			if sk.Status != core.SkillInactive {
				t.Fatalf("imported skill is %s", sk.Status)
			}
		}
		want := map[string]string{"Ana/Revisar": bodyA, "Bia/Revisar": bodyB, "/Resumir": bodyAll}
		if len(list) != len(want) {
			t.Fatalf("round %d: %d skills, want %d: %v", round, len(list), len(want), got)
		}
		for k, body := range want {
			if got[k] != body {
				t.Fatalf("round %d: %s = %q, want %q", round, k, got[k], body)
			}
		}
	}
}

// Um template é conteúdo de terceiros: não concede modo de confiança a um agente.
func TestImportNeverGrantsTrustedApproval(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	m := validManifest()
	m.Agents[0].ApprovalLevel = string(core.ApprovalTrusted)
	plan, err := f.svc.Preview(ctx, "owner-b", m)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(plan.Agents[0].Detail, "trusted") {
		t.Fatalf("preview does not declare the downgrade: %+v", plan.Agents[0])
	}
	for round := range 2 {
		if _, err := f.confirm("owner-b", m); err != nil {
			t.Fatalf("import %d: %v", round, err)
		}
	}
	list, err := f.st.ListAgents(ctx, "owner-b")
	if err != nil || len(list) != 1 || list[0].ApprovalLevel != core.ApprovalSensitive {
		t.Fatalf("agents = %+v err=%v", list, err)
	}
}

func TestPreviewDeclaresTheAccountChosenAmongSeveral(t *testing.T) {
	f := newFixture(t)
	second := core.ProviderAccount{ID: mustID(t, f.now), OwnerID: "owner-b", Kind: "codex", Label: "trabalho", CreatedAt: f.now, UpdatedAt: f.now}
	if err := f.st.InsertProviderAccount(context.Background(), second); err != nil {
		t.Fatal(err)
	}
	plan, err := f.svc.Preview(context.Background(), "owner-b", validManifest())
	if err != nil {
		t.Fatal(err)
	}
	if d := plan.Agents[0].Detail; !strings.Contains(d, "1 of 2 codex accounts") {
		t.Fatalf("preview hides the account choice: %q", d)
	}
}

// A conta escolhida faz parte do que a pessoa confirmou: se ela mudar entre a prévia e a
// importação, nada é gravado.
func TestImportIsBoundToThePreviewedAccounts(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	older := core.ProviderAccount{ID: mustID(t, f.now), OwnerID: "owner-b", Kind: "codex", Label: "antiga", CreatedAt: f.now.Add(-time.Hour), UpdatedAt: f.now}
	plan, err := f.svc.Preview(ctx, "owner-b", validManifest())
	if err != nil {
		t.Fatal(err)
	}
	if err := f.st.DeleteProviderAccount(ctx, "owner-b", f.account["owner-b"]); err != nil {
		t.Fatal(err)
	}
	if err := f.st.InsertProviderAccount(ctx, older); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Import(ctx, "owner-b", validManifest(), plan.Digest); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("import with another account: err=%v, want conflict", err)
	}
	if _, err := f.svc.Import(ctx, "owner-b", validManifest(), ""); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("import without a preview: err=%v, want invalid input", err)
	}
	changed := validManifest()
	changed.Agents[0].Instructions = "Outro texto que ninguém revisou."
	if plan, err = f.svc.Preview(ctx, "owner-b", validManifest()); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Import(ctx, "owner-b", changed, plan.Digest); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("import of another manifest: err=%v, want conflict", err)
	}
	if list, err := f.st.ListAgents(ctx, "owner-b"); err != nil || len(list) != 0 {
		t.Fatalf("refused import wrote agents: %+v err=%v", list, err)
	}
}

func TestAgentOnAnotherAccountIsNotIdentical(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	if _, err := f.confirm("owner-b", validManifest()); err != nil {
		t.Fatal(err)
	}
	list, err := f.st.ListAgents(ctx, "owner-b")
	if err != nil || len(list) != 1 {
		t.Fatalf("agents = %+v err=%v", list, err)
	}
	other := core.ProviderAccount{ID: mustID(t, f.now), OwnerID: "owner-b", Kind: "codex", Label: "trabalho", CreatedAt: f.now.Add(time.Hour), UpdatedAt: f.now}
	if err := f.st.InsertProviderAccount(ctx, other); err != nil {
		t.Fatal(err)
	}
	moved := list[0]
	moved.Providers[0].AccountID = other.ID
	agSvc, err := agents.NewService(f.st, func() time.Time { return f.now }, core.NewID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := agSvc.Replace(ctx, "owner-b", moved.ID, moved); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Preview(ctx, "owner-b", validManifest()); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("agent on another account: err=%v, want conflict", err)
	}
}

// Descrição não entra no hash de conteúdo: a diferença é avisada, não some em silêncio.
func TestSkillDescriptionIsNotLostSilently(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.skill("owner-b", "", "Revisar PR", "Rode os testes antes de revisar o diff.")
	plan, err := f.svc.Preview(ctx, "owner-b", validManifest())
	if err != nil {
		t.Fatal(err)
	}
	if it := plan.Skills[0]; it.Action != "skip" || !strings.Contains(it.Detail, "description is kept") {
		t.Fatalf("preview hides the description difference: %+v", it)
	}
}

// interposedStore commits an independent edit after resolution but before the
// import opens its SQLite transaction. No scheduling or sleeps are needed.
type interposedStore struct {
	*store.Store
	before func([]core.Routine, []core.Skill)
}

func (s interposedStore) InsertTemplate(ctx context.Context, owner string, a []core.TemplateAgent, r []core.Routine, sk []core.Skill) (core.InsertedTemplate, error) {
	s.before(r, sk)
	return s.Store.InsertTemplate(ctx, owner, a, r, sk)
}

func TestImportChangedAfterResolution(t *testing.T) {
	for _, kind := range []string{"routine", "agent skill", "account skill", "other owner skill"} {
		t.Run(kind, func(t *testing.T) {
			f := newFixture(t)
			ctx := context.Background()
			m := validManifest()
			seed := validManifest()
			seed.Agents[0].Routines, seed.Agents[0].Skills, seed.Skills = nil, nil, nil
			if _, err := f.confirm("owner-a", seed); err != nil {
				t.Fatal(err)
			}
			additional := seed.Agents[0]
			additional.Name = "Novo agente"
			m.Agents = append(m.Agents, additional)
			// Reference the same skill twice: it is only planned once.
			m.Agents[0].Skills = append(m.Agents[0].Skills, m.Agents[0].Skills[0])
			earlier := m.Agents[0].Routines[0]
			earlier.Name = "Rotina anterior"
			m.Agents[0].Routines = append([]templates.RoutineTemplate{earlier}, m.Agents[0].Routines...)
			const external = "registro-independente00000"
			repo := interposedStore{f.st, func(r []core.Routine, sk []core.Skill) {
				if len(r) != 2 || len(sk) != 1 {
					t.Fatalf("unexpected plan: routines=%d skills=%d", len(r), len(sk))
				}
				if kind == "routine" {
					v := r[1]
					v.ID, v.Prompt, v.Name = external, "Conteúdo independente", strings.ToUpper(v.Name)
					if err := f.st.InsertRoutine(ctx, v); err != nil {
						t.Fatal(err)
					}
				} else {
					v := sk[0]
					v.ID, v.Description = external, "Descrição independente"
					if kind != "agent skill" {
						v.Scope, v.AgentID = core.SkillScopeAccount, ""
					}
					if kind == "other owner skill" {
						v.OwnerID = "owner-b"
					}
					if err := f.st.InsertSkill(ctx, v); err != nil {
						t.Fatal(err)
					}
				}
			}}
			svc, err := templates.NewService(templates.Config{Repo: repo, Now: func() time.Time { return f.now }, NewID: core.NewID})
			if err != nil {
				t.Fatal(err)
			}
			plan, err := svc.Preview(ctx, "owner-a", m)
			if err != nil {
				t.Fatal(err)
			}
			res, err := svc.Import(ctx, "owner-a", m, plan.Digest)
			if kind == "other owner skill" {
				if err != nil || res.CreatedAgents != 1 || res.CreatedRoutines != 2 || res.CreatedSkills != 1 {
					t.Fatalf("wrong owner affected import: %+v %v", res, err)
				}
				items, e := f.st.ListSkills(ctx, "owner-b", "", "")
				if e != nil || len(items) != 1 || items[0].ID != external {
					t.Fatalf("external skill: %+v %v", items, e)
				}
				return
			}
			if !errors.Is(err, core.ErrConflict) {
				t.Fatalf("expected conflict, got %+v %v", res, err)
			}
			agents, e := f.st.ListAgents(ctx, "owner-a")
			if e != nil || len(agents) != 1 || agents[0].Name != seed.Agents[0].Name {
				t.Fatalf("partial agents: %+v %v", agents, e)
			}
			routines, e := f.st.ListRoutines(ctx, "owner-a")
			if e != nil {
				t.Fatal(e)
			}
			items, e := f.st.ListSkills(ctx, "owner-a", "", "")
			if e != nil {
				t.Fatal(e)
			}
			if kind == "routine" {
				if len(items) != 0 || len(routines) != 1 || routines[0].ID != external || routines[0].Prompt != "Conteúdo independente" {
					t.Fatalf("partial/lost edits: %+v %+v", routines, items)
				}
			} else if len(routines) != 0 || len(items) != 1 || items[0].ID != external || items[0].Description != "Descrição independente" {
				t.Fatalf("partial/lost edits: %+v %+v", routines, items)
			}
		})
	}
}

func TestPreviewRejectsDuplicateRoutineInManifest(t *testing.T) {
	f := newFixture(t)
	m := validManifest()
	r := m.Agents[0].Routines[0]
	r.Name = "Σ"
	m.Agents[0].Routines = []templates.RoutineTemplate{r, r}
	m.Agents[0].Routines[1].Name = "ς"
	_, err := f.svc.Preview(context.Background(), "owner-a", m)
	if !errors.Is(err, core.ErrInvalidInput) || !strings.Contains(err.Error(), "duplicate routine") {
		t.Fatalf("expected duplicate in manifest, got %v", err)
	}
}
