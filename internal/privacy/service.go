// Package privacy builds the owner's data export (issue #46). The export is a versioned JSON
// document with the owner's own records and metadata. It never includes bearer tokens, token
// digests, vault envelopes, encrypted results or connector credentials: only names and
// identifiers that the owner already sees in the interface. Free text (messages, memories,
// instructions, prompts, names and labels) is exported verbatim, so it carries any secret the owner pasted
// there; the manifest says so. The document is built whole in memory. Deletion stays out of scope until
// the product owner approves retention for the audit chain and backups (DEV/PRIVACY_ACCEPTANCE.md).
package privacy

import (
	"context"
	"errors"
	"time"

	"calango/internal/core"
	"calango/internal/vault"
)

// SchemaVersion is the export format version. Consumers must reject an unknown version.
const SchemaVersion = 1

// Repository is the read surface the export needs. *store.Store implements it.
type Repository interface {
	ListAgents(ctx context.Context, ownerID string) ([]core.Agent, error)
	ListMemories(ctx context.Context, ownerID string) ([]core.Memory, error)
	ListConversations(ctx context.Context, ownerID string) ([]core.Conversation, error)
	ListMessages(ctx context.Context, conversationID string) ([]core.Message, error)
	ListProviderAccounts(ctx context.Context, ownerID string) ([]core.ProviderAccount, error)
	ListRoutines(ctx context.Context, ownerID string) ([]core.Routine, error)
	ListTasks(ctx context.Context, ownerID string) ([]core.Task, error)
	ListDevices(ctx context.Context, ownerID string) ([]core.Device, error)
	ListItems(ctx context.Context, owner string) ([]vault.Item, error)
}

// Agent is one agent as exported. Instructions are the owner's own text.
type Agent struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Role         string    `json:"role,omitempty"`
	Instructions string    `json:"instructions,omitempty"`
	Providers    int       `json:"provider_count"`
	TokenLimit   int64     `json:"token_limit_month"`
	CreatedAt    time.Time `json:"created_at"`
}

// Message is one message with its text, verbatim. Vault values are not part of a prompt, but
// a secret the person typed or a tool returned is exported as it was stored.
type Message struct {
	ID         string    `json:"id"`
	AuthorKind string    `json:"author_kind"`
	Body       string    `json:"body"`
	CreatedAt  time.Time `json:"created_at"`
}

// Conversation is a conversation with its messages.
type Conversation struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	CreatedAt time.Time `json:"created_at"`
	Messages  []Message `json:"messages"`
}

// Memory is one memory the owner keeps.
type Memory struct {
	ID        string    `json:"id"`
	Scope     string    `json:"scope"`
	AgentID   string    `json:"agent_id,omitempty"`
	Kind      string    `json:"kind"`
	Text      string    `json:"text"`
	CreatedAt time.Time `json:"created_at"`
}

// ProviderAccount is an account entry: the kind and label, never a credential.
type ProviderAccount struct {
	ID        string    `json:"id"`
	Kind      string    `json:"kind"`
	Label     string    `json:"label"`
	CreatedAt time.Time `json:"created_at"`
}

// Routine is a scheduled routine. The prompt is the owner's own text.
type Routine struct {
	ID       string    `json:"id"`
	AgentID  string    `json:"agent_id"`
	Name     string    `json:"name"`
	Prompt   string    `json:"prompt"`
	Schedule string    `json:"schedule"`
	Paused   bool      `json:"paused"`
	NextRun  time.Time `json:"next_run_at"`
}

// Task is one task.
type Task struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	State     string    `json:"state"`
	AgentID   string    `json:"agent_id,omitempty"`
	Origin    string    `json:"origin"`
	CreatedAt time.Time `json:"created_at"`
}

// Device is a paired device: identifier, name and platform. Never the token digest.
type Device struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Platform   string    `json:"platform"`
	Scope      string    `json:"scope"`
	CreatedAt  time.Time `json:"created_at"`
	LastSeenAt time.Time `json:"last_seen_at,omitempty"`
	RevokedAt  time.Time `json:"revoked_at,omitempty"`
}

// VaultItem is a secret's metadata: name and timestamps only, never the ciphertext.
type VaultItem struct {
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// ConsistencyPerCollection says each collection was read on its own: a record written while
// the export runs may be in one collection and missing from another.
const ConsistencyPerCollection = "per_collection"

// Manifest describes what the export contains and how it was built.
type Manifest struct {
	SchemaVersion int       `json:"schema_version"`
	OwnerID       string    `json:"owner_id"`
	GeneratedAt   time.Time `json:"generated_at"`
	// UnreviewedFreeText is true when the document has free text exported verbatim. It was
	// not scanned for secrets, so the owner must review it before sharing the file.
	UnreviewedFreeText bool   `json:"unreviewed_free_text"`
	Consistency        string `json:"consistency"`
	Counts             Counts `json:"counts"`
}

// Counts is the number of records of each kind, so a consumer can check completeness.
type Counts struct {
	Agents           int `json:"agents"`
	Memories         int `json:"memories"`
	Conversations    int `json:"conversations"`
	Messages         int `json:"messages"`
	ProviderAccounts int `json:"provider_accounts"`
	Routines         int `json:"routines"`
	Tasks            int `json:"tasks"`
	Devices          int `json:"devices"`
	VaultItems       int `json:"vault_items"`
}

// Export is the whole document.
type Export struct {
	Manifest         Manifest          `json:"manifest"`
	Agents           []Agent           `json:"agents"`
	Memories         []Memory          `json:"memories"`
	Conversations    []Conversation    `json:"conversations"`
	ProviderAccounts []ProviderAccount `json:"provider_accounts"`
	Routines         []Routine         `json:"routines"`
	Tasks            []Task            `json:"tasks"`
	Devices          []Device          `json:"devices"`
	VaultItems       []VaultItem       `json:"vault_items"`
}

// Service builds exports for one owner.
type Service struct {
	repo Repository
	now  func() time.Time
}

// NewService validates its dependencies.
func NewService(repo Repository, now func() time.Time) (*Service, error) {
	if repo == nil || now == nil {
		return nil, errors.New("privacy service needs a repository and a clock")
	}
	return &Service{repo: repo, now: now}, nil
}

// Export reads every owner-scoped record and returns the versioned document.
func (s *Service) Export(ctx context.Context, ownerID string) (Export, error) {
	if ownerID == "" {
		return Export{}, errors.New("privacy: owner is required")
	}
	out := Export{
		Agents:           []Agent{},
		Memories:         []Memory{},
		Conversations:    []Conversation{},
		ProviderAccounts: []ProviderAccount{},
		Routines:         []Routine{},
		Tasks:            []Task{},
		Devices:          []Device{},
		VaultItems:       []VaultItem{},
	}

	agents, err := s.repo.ListAgents(ctx, ownerID)
	if err != nil {
		return Export{}, err
	}
	for _, a := range agents {
		out.Agents = append(out.Agents, Agent{
			ID: a.ID, Name: a.Name, Role: a.Role, Instructions: a.Instructions,
			Providers: len(a.Providers), TokenLimit: a.TokenLimitMonth, CreatedAt: a.CreatedAt,
		})
	}

	memories, err := s.repo.ListMemories(ctx, ownerID)
	if err != nil {
		return Export{}, err
	}
	for _, m := range memories {
		out.Memories = append(out.Memories, Memory{
			ID: m.ID, Scope: string(m.Scope), AgentID: m.AgentID, Kind: string(m.Kind),
			Text: m.Text, CreatedAt: m.CreatedAt,
		})
	}

	conversations, err := s.repo.ListConversations(ctx, ownerID)
	if err != nil {
		return Export{}, err
	}
	for _, c := range conversations {
		messages, err := s.repo.ListMessages(ctx, c.ID)
		if err != nil {
			return Export{}, err
		}
		items := make([]Message, 0, len(messages))
		for _, m := range messages {
			items = append(items, Message{ID: m.ID, AuthorKind: string(m.AuthorKind), Body: m.Body, CreatedAt: m.CreatedAt})
		}
		out.Manifest.Counts.Messages += len(items)
		out.Conversations = append(out.Conversations, Conversation{ID: c.ID, Title: c.Title, CreatedAt: c.CreatedAt, Messages: items})
	}

	accounts, err := s.repo.ListProviderAccounts(ctx, ownerID)
	if err != nil {
		return Export{}, err
	}
	for _, a := range accounts {
		out.ProviderAccounts = append(out.ProviderAccounts, ProviderAccount{ID: a.ID, Kind: a.Kind, Label: a.Label, CreatedAt: a.CreatedAt})
	}

	routines, err := s.repo.ListRoutines(ctx, ownerID)
	if err != nil {
		return Export{}, err
	}
	for _, r := range routines {
		out.Routines = append(out.Routines, Routine{
			ID: r.ID, AgentID: r.AgentID, Name: r.Name, Prompt: r.Prompt,
			Schedule: r.Schedule, Paused: r.Paused, NextRun: r.NextRunAt,
		})
	}

	tasks, err := s.repo.ListTasks(ctx, ownerID)
	if err != nil {
		return Export{}, err
	}
	for _, t := range tasks {
		out.Tasks = append(out.Tasks, Task{
			ID: t.ID, Title: t.Title, State: string(t.State), AgentID: t.AgentID,
			Origin: string(t.Origin), CreatedAt: t.CreatedAt,
		})
	}

	devices, err := s.repo.ListDevices(ctx, ownerID)
	if err != nil {
		return Export{}, err
	}
	for _, d := range devices {
		out.Devices = append(out.Devices, Device{
			ID: d.ID, Name: d.Name, Platform: d.Platform, Scope: string(d.Scope),
			CreatedAt: d.CreatedAt, LastSeenAt: d.LastSeenAt, RevokedAt: d.RevokedAt,
		})
	}

	items, err := s.repo.ListItems(ctx, ownerID)
	if err != nil {
		return Export{}, err
	}
	for _, it := range items {
		out.VaultItems = append(out.VaultItems, VaultItem{Name: it.Name, CreatedAt: it.CreatedAt, UpdatedAt: it.UpdatedAt})
	}

	out.Manifest = Manifest{
		SchemaVersion: SchemaVersion,
		OwnerID:       ownerID,
		GeneratedAt:   s.now().UTC(),
		// Every collection has text the owner typed, names and labels included. Messages only
		// exist inside a conversation.
		UnreviewedFreeText: len(out.Agents)+len(out.Memories)+len(out.Conversations)+len(out.ProviderAccounts)+
			len(out.Routines)+len(out.Tasks)+len(out.Devices)+len(out.VaultItems) > 0,
		Consistency: ConsistencyPerCollection,
		Counts: Counts{
			Agents:           len(out.Agents),
			Memories:         len(out.Memories),
			Conversations:    len(out.Conversations),
			Messages:         out.Manifest.Counts.Messages,
			ProviderAccounts: len(out.ProviderAccounts),
			Routines:         len(out.Routines),
			Tasks:            len(out.Tasks),
			Devices:          len(out.Devices),
			VaultItems:       len(out.VaultItems),
		},
	}
	return out, nil
}
