package mcpgw

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"calango/internal/approvals"
	"calango/internal/store"
	"calango/internal/vault"
)

const (
	// DefaultResultTTL is how long a sealed result stays readable after its action.
	DefaultResultTTL = time.Hour
	// MaxResultBytes bounds one retained payload. A larger result still completes;
	// it is recorded as completed with its result unavailable.
	MaxResultBytes = 256 * 1024
	// ResultPurgeInterval is how often RunPurge deletes expired results.
	ResultPurgeInterval = time.Minute

	resultScopePrefix = "approval-result"
)

// rawResultSize sums the bytes of the content without serializing the whole result, so
// an oversized upstream response is rejected before a second full copy is allocated. It
// is only a cheap pre-check: the limit that decides is MaxResultBytes measured on the
// serialized payload, which is what gets sealed and what size_bytes records. The two
// differ a little, because JSON adds escaping and structure around the content.
func rawResultSize(res *mcp.CallToolResult) (int64, bool) {
	var total int64
	add := func(n int) bool {
		total += int64(n)
		return total <= MaxResultBytes
	}
	for _, c := range res.Content {
		switch v := c.(type) {
		case *mcp.TextContent:
			if !add(len(v.Text)) {
				return 0, false
			}
		case *mcp.ImageContent:
			if !add(len(v.Data)) {
				return 0, false
			}
		case *mcp.AudioContent:
			if !add(len(v.Data)) {
				return 0, false
			}
		case *mcp.EmbeddedResource:
			if v.Resource != nil && !add(len(v.Resource.Text)+len(v.Resource.Blob)) {
				return 0, false
			}
		default:
			return 0, false
		}
	}
	if res.StructuredContent != nil {
		raw, err := json.Marshal(res.StructuredContent)
		if err != nil || !add(len(raw)) {
			return 0, false
		}
	}
	return total, true
}

// ErrResultTooLarge is returned by Seal for a payload over MaxResultBytes.
var ErrResultTooLarge = errors.New("mcp gateway: result exceeds the retention limit")

// ErrResultUnavailable hides why a payload cannot be read: unknown, expired,
// corrupt and moved envelopes look the same on purpose.
var ErrResultUnavailable = errors.New("mcp gateway: approval result unavailable")

// ErrResultConsumed says the payload was already delivered to another reader.
// The consumption is single, as approved for #57: the receipt stays readable,
// but the payload does not come back twice.
var ErrResultConsumed = errors.New("mcp gateway: approval result was already consumed")

// ResultStore persists sealed results. *store.Store implements it.
type ResultStore interface {
	GetApprovalResult(ctx context.Context, ownerID, approvalID string) (store.ApprovalResult, error)
	ListApprovalResults(ctx context.Context, ownerID string) ([]store.ApprovalResult, error)
	ReplaceApprovalResultCiphertext(ctx context.Context, approvalID, ciphertext string, fromVersion, toVersion int) error
	ConsumeApprovalResult(ctx context.Context, approvalID, ciphertext string, keyVersion int) (bool, error)
	DeleteExpiredApprovalResults(ctx context.Context, now time.Time) (int64, error)
}

// Results seals, reads and rotates the payloads of approved writes with the vault
// master keys. It never logs or returns a plaintext payload except to the caller
// that asks for it.
type Results struct {
	repo ResultStore
	keys vault.MasterKeys
	ttl  time.Duration
	max  int
	now  func() time.Time
}

// NewResults builds the result store. ttl <= 0 uses DefaultResultTTL.
func NewResults(repo ResultStore, keys vault.MasterKeys, ttl time.Duration, now func() time.Time) (*Results, error) {
	if repo == nil {
		return nil, errors.New("mcp results need a repository")
	}
	if keys.Current() == 0 {
		return nil, errors.New("mcp results need at least one master key")
	}
	if ttl <= 0 {
		ttl = DefaultResultTTL
	}
	if now == nil {
		now = time.Now
	}
	return &Results{repo: repo, keys: keys, ttl: ttl, max: MaxResultBytes, now: now}, nil
}

// resultScope binds an envelope to one owner, agent, run and approval. The scope is
// both the wrapping-key derivation input and the payload AAD, so a ciphertext moved
// to another row or opened by another master key version fails.
func resultScope(ownerID, agentID, runID, approvalID string) string {
	return resultScopePrefix + "|owner:" + ownerID + "|agent:" + agentID + "|run:" + runID + "|approval:" + approvalID
}

// Seal encrypts a payload for one approval. An empty payload returns nil, nil: there
// is nothing to retain. A payload over the limit returns ErrResultTooLarge.
func (r *Results) Seal(ownerID, agentID, runID, approvalID string, payload []byte) (*approvals.Result, error) {
	if len(payload) == 0 {
		return nil, nil
	}
	if len(payload) > r.max {
		return nil, ErrResultTooLarge
	}
	version := r.keys.Current()
	ciphertext, err := vault.Seal(payload, resultScope(ownerID, agentID, runID, approvalID), r.keys, version)
	if err != nil {
		return nil, fmt.Errorf("seal approval result: %w", err)
	}
	return &approvals.Result{
		Ciphertext: ciphertext,
		KeyVersion: version,
		SizeBytes:  int64(len(payload)),
		ExpiresAt:  r.now().UTC().Add(r.ttl),
	}, nil
}

// Open decrypts one stored row with its own key version, reusing the scope recorded
// by the row. It returns ErrResultUnavailable for every failure.
func (r *Results) Open(row store.ApprovalResult) ([]byte, error) {
	plaintext, err := vault.Open(row.Ciphertext,
		resultScope(row.OwnerID, row.AgentID, row.RunID, row.ApprovalID), r.keys, row.KeyVersion)
	if err != nil {
		return nil, ErrResultUnavailable
	}
	return plaintext, nil
}

// load returns the row of an approval of the owner together with its opened payload. An
// expired row is unavailable even before it is purged. Every delivery path goes through
// here, so the expiry rule is applied once.
func (r *Results) load(ctx context.Context, ownerID, approvalID string) (store.ApprovalResult, []byte, error) {
	row, err := r.repo.GetApprovalResult(ctx, ownerID, approvalID)
	if err != nil {
		return store.ApprovalResult{}, nil, ErrResultUnavailable
	}
	if !r.now().UTC().Before(row.ExpiresAt) {
		return store.ApprovalResult{}, nil, ErrResultUnavailable
	}
	plaintext, err := r.Open(row)
	if err != nil {
		return store.ApprovalResult{}, nil, ErrResultUnavailable
	}
	return row, plaintext, nil
}

// read returns the payload of an approval of the owner without consuming it. It is the
// primitive behind Consume and is used by tests and by callers that must not deliver the
// payload: delivering always goes through Consume, because the policy approved for #57 is
// single consumption.
func (r *Results) read(ctx context.Context, ownerID, approvalID string) ([]byte, error) {
	_, plaintext, err := r.load(ctx, ownerID, approvalID)
	if err != nil {
		return nil, err
	}
	return plaintext, nil
}

// Consume opens the stored payload and removes it in the same step, so the payload is
// delivered at most once (#57, policy approved by the PO: single consumption, one hour
// retention and the Vault envelope). The envelope is opened before the delete: an
// unreadable envelope stays available until it expires and is never silently dropped.
// When another reader consumed the row first, this call returns ErrResultConsumed and
// no payload.
func (r *Results) Consume(ctx context.Context, ownerID, approvalID string) ([]byte, error) {
	row, plaintext, err := r.load(ctx, ownerID, approvalID)
	if err != nil {
		return nil, err
	}
	consumed, err := r.repo.ConsumeApprovalResult(ctx, row.ApprovalID, row.Ciphertext, row.KeyVersion)
	if err != nil {
		clear(plaintext)
		return nil, ErrResultUnavailable
	}
	if !consumed {
		clear(plaintext)
		return nil, ErrResultConsumed
	}
	return plaintext, nil
}

// Purge deletes results whose retention ended. The receipt remains readable.
func (r *Results) Purge(ctx context.Context) (int64, error) {
	return r.repo.DeleteExpiredApprovalResults(ctx, r.now().UTC())
}

// RunPurge removes expired results at startup and once per ResultPurgeInterval. It
// stops when ctx is canceled.
func (r *Results) RunPurge(ctx context.Context, onResult func(int64, error)) {
	purge := func() {
		if ctx.Err() != nil {
			return
		}
		n, err := r.Purge(ctx)
		if onResult != nil {
			onResult(n, err)
		}
	}
	purge()
	ticker := time.NewTicker(ResultPurgeInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			purge()
		}
	}
}

// Rotate re-wraps every stored result of the owner under the current master key
// version. Every envelope is opened before any is changed, because a restored key can
// have the right version and still be the wrong key. A row that cannot be opened is
// skipped and reported by approval ID, so one unreadable row never stops the daemon or
// blocks the healthy rows; nothing is deleted and no write is retried. It returns how
// many were re-wrapped and which rows need an operator.
func (r *Results) Rotate(ctx context.Context, ownerID string) (int, []string, error) {
	rows, err := r.repo.ListApprovalResults(ctx, ownerID)
	if err != nil {
		return 0, nil, err
	}
	healthy := make([]store.ApprovalResult, 0, len(rows))
	var skipped []string
	for _, row := range rows {
		plain, err := r.Open(row)
		if err != nil {
			skipped = append(skipped, row.ApprovalID)
			continue
		}
		clear(plain)
		healthy = append(healthy, row)
	}
	current := r.keys.Current()
	rotated := 0
	for _, row := range healthy {
		if row.KeyVersion == current {
			continue
		}
		next, err := vault.Rewrap(row.Ciphertext,
			resultScope(row.OwnerID, row.AgentID, row.RunID, row.ApprovalID), r.keys, row.KeyVersion, current)
		if err != nil {
			return rotated, skipped, fmt.Errorf("rotate approval result %s: %w", row.ApprovalID, err)
		}
		if err := r.repo.ReplaceApprovalResultCiphertext(ctx, row.ApprovalID, next, row.KeyVersion, current); err != nil {
			return rotated, skipped, err
		}
		rotated++
	}
	return rotated, skipped, nil
}
