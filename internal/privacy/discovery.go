// Discovery answers "what does this node have?" for the first-use experience (issue #46).
// It reports availability and counts only — never prompts, results, secret values, raw
// environment or file paths.
package privacy

import (
	"context"
	"errors"

	"calango/internal/core"
	"calango/internal/vault"
)

// DiscoveryRepository is the read surface for the first-use report. *store.Store implements it.
type DiscoveryRepository interface {
	ListAgents(ctx context.Context, ownerID string) ([]core.Agent, error)
	ListProviderAccounts(ctx context.Context, ownerID string) ([]core.ProviderAccount, error)
	ListConnectors(ctx context.Context, ownerID string) ([]core.Connector, error)
	ListItems(ctx context.Context, owner string) ([]vault.Item, error)
}

// Discovery is the first-use report: presence and counts, never content.
type Discovery struct {
	Node       NodeDiscovery      `json:"node"`
	Providers  ProviderDiscovery  `json:"providers"`
	Vault      VaultDiscovery     `json:"vault"`
	Connectors ConnectorDiscovery `json:"connectors"`
	Agents     AgentDiscovery     `json:"agents"`
}

// NodeDiscovery reports the node is up (the request itself proves it).
type NodeDiscovery struct {
	Up bool `json:"up"`
}

// ProviderDiscovery reports configured accounts and which kinds they cover.
type ProviderDiscovery struct {
	AccountCount int      `json:"account_count"`
	Kinds        []string `json:"kinds"`
}

// VaultDiscovery reports the number of stored secret items (names are not included).
type VaultDiscovery struct {
	ItemCount int `json:"item_count"`
}

// ConnectorDiscovery reports registered connectors and their transports.
type ConnectorDiscovery struct {
	Count      int      `json:"count"`
	Transports []string `json:"transports"`
}

// AgentDiscovery reports how many agents exist.
type AgentDiscovery struct {
	Count int `json:"count"`
}

// DiscoveryService builds the first-use report.
type DiscoveryService struct {
	repo DiscoveryRepository
}

// NewDiscoveryService validates its dependency.
func NewDiscoveryService(repo DiscoveryRepository) (*DiscoveryService, error) {
	if repo == nil {
		return nil, errors.New("discovery service needs a repository")
	}
	return &DiscoveryService{repo: repo}, nil
}

// Discover reads counts and availability for the owner. It never returns names of secrets,
// prompts, message text or raw paths.
func (s *DiscoveryService) Discover(ctx context.Context, ownerID string) (Discovery, error) {
	if ownerID == "" {
		return Discovery{}, errors.New("discovery: owner is required")
	}
	agents, err := s.repo.ListAgents(ctx, ownerID)
	if err != nil {
		return Discovery{}, err
	}
	accounts, err := s.repo.ListProviderAccounts(ctx, ownerID)
	if err != nil {
		return Discovery{}, err
	}
	connectors, err := s.repo.ListConnectors(ctx, ownerID)
	if err != nil {
		return Discovery{}, err
	}
	items, err := s.repo.ListItems(ctx, ownerID)
	if err != nil {
		return Discovery{}, err
	}

	kinds := make([]string, 0)
	seenKind := map[string]bool{}
	transports := make([]string, 0)
	seenTransport := map[string]bool{}
	for _, a := range accounts {
		if !seenKind[a.Kind] {
			seenKind[a.Kind] = true
			kinds = append(kinds, a.Kind)
		}
	}
	for _, c := range connectors {
		t := string(c.Transport)
		if !seenTransport[t] {
			seenTransport[t] = true
			transports = append(transports, t)
		}
	}

	return Discovery{
		Node: NodeDiscovery{Up: true},
		Providers: ProviderDiscovery{
			AccountCount: len(accounts),
			Kinds:        kinds,
		},
		Vault: VaultDiscovery{ItemCount: len(items)},
		Connectors: ConnectorDiscovery{
			Count:      len(connectors),
			Transports: transports,
		},
		Agents: AgentDiscovery{Count: len(agents)},
	}, nil
}
