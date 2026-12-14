package llmproxy

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/llmproxy"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

// MetadataKey is the task-session metadata key holding the non-secret broker
// binding record.
const MetadataKey = "llm_proxy_binding"

// CredentialRef points at an authorized credential source. Only references
// are persisted, never credential material.
type CredentialRef = llmproxy.CredentialRef

// Record is the durable, non-secret binding state for one session.
type Record struct {
	Owner          llmproxy.Owner         `json:"owner"`
	InstanceID     string                 `json:"instance_id,omitempty"`
	ActorUserID    string                 `json:"actor_user_id,omitempty"`
	ActorRole      string                 `json:"actor_role,omitempty"`
	ActorSynthetic bool                   `json:"actor_synthetic,omitempty"`
	Mode           llmproxy.Mode          `json:"mode"`
	Adapter        llmproxy.AdapterID     `json:"adapter,omitempty"`
	Generation     uint64                 `json:"credential_generation"`
	Revision       uint64                 `json:"revision"`
	RevokedThrough uint64                 `json:"revoked_through,omitempty"`
	Installed      bool                   `json:"installed"`
	Routes         []llmproxy.RouteStatus `json:"routes,omitempty"`
	CredentialRefs []CredentialRef        `json:"credential_refs,omitempty"`
	UpdatedAt      time.Time              `json:"updated_at"`
}

// RecordFromSession returns the committed broker record for a session. It is
// exported so lifecycle recovery can restore the accepted launch mechanism.
func RecordFromSession(session *models.TaskSession) Record {
	return readRecord(session)
}

// Intent reconstructs the non-secret launch intent represented by an installed
// record. Revoked, incomplete, or older records return ok=false.
func (r Record) Intent() (llmproxy.Intent, bool) {
	if !r.Installed || r.RevokedThrough >= r.Generation {
		return llmproxy.Intent{}, false
	}
	return r.AcceptedIntent()
}

// AcceptedIntent reconstructs the accepted route and credential references even
// after the helper binding was stopped or revoked. A resume installs a fresh
// generation without reviving the old one.
func (r Record) AcceptedIntent() (llmproxy.Intent, bool) {
	if r.Generation == 0 || len(r.Routes) == 0 || len(r.CredentialRefs) == 0 {
		return llmproxy.Intent{}, false
	}
	intent := llmproxy.Intent{
		Mode:        r.Mode,
		Adapter:     r.Adapter,
		Owner:       r.Owner,
		Routes:      make([]llmproxy.Route, 0, len(r.Routes)),
		Credentials: append([]llmproxy.CredentialRef(nil), r.CredentialRefs...),
	}
	for _, route := range r.Routes {
		intent.Routes = append(intent.Routes, llmproxy.Route{
			ID:       route.ID,
			Provider: route.Provider,
			AuthKind: route.AuthKind,
		})
	}
	if err := intent.Validate(); err != nil {
		return llmproxy.Intent{}, false
	}
	return intent, true
}

func readRecord(session *models.TaskSession) Record {
	if session == nil || session.Metadata == nil {
		return Record{}
	}
	raw, ok := session.Metadata[MetadataKey]
	if !ok || raw == nil {
		return Record{}
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return Record{}
	}
	var record Record
	if err := json.Unmarshal(encoded, &record); err != nil {
		return Record{}
	}
	return record
}

func recordEqual(left, right Record) bool {
	leftBytes, leftErr := json.Marshal(left)
	rightBytes, rightErr := json.Marshal(right)
	return leftErr == nil && rightErr == nil && string(leftBytes) == string(rightBytes)
}

// casRecord writes next only when the exact expected record is still current.
// Callers must pass the revision they used for their decision; a stale caller
// receives ErrConflict and never overwrites a revocation or successor.
func (b *Broker) casRecord(ctx context.Context, sessionID string, expected, next Record) error {
	if b.store == nil {
		return fmt.Errorf("%w: session store is unavailable", ErrUnavailable)
	}
	next.Revision = expected.Revision + 1
	var wrote bool
	var err error
	if expected.Revision == 0 {
		wrote, err = b.store.SetSessionMetadataKeyIfAbsent(ctx, sessionID, MetadataKey, next)
	} else {
		wrote, err = b.store.SetSessionMetadataKeyIfJSONValue(ctx, sessionID, MetadataKey, expected, next)
	}
	if err != nil {
		return fmt.Errorf("%w: write binding record: %v", ErrUnavailable, err)
	}
	if !wrote {
		return fmt.Errorf("%w: binding record changed concurrently", ErrConflict)
	}
	return nil
}

func recordMatchesGeneration(record Record, owner llmproxy.Owner, generation uint64) bool {
	return record.Installed &&
		record.Owner == owner &&
		record.Generation == generation
}

func sameCredentialRefs(left, right []CredentialRef) bool {
	if len(left) != len(right) {
		return false
	}
	leftBytes, leftErr := json.Marshal(left)
	rightBytes, rightErr := json.Marshal(right)
	return leftErr == nil && rightErr == nil && string(leftBytes) == string(rightBytes)
}

func (b *Broker) loadAuthorizedRecord(
	ctx context.Context,
	evidence PeerEvidence,
	allowTerminal bool,
) (*models.TaskSession, *models.Task, Record, error) {
	session, task, err := b.Authorize(ctx, evidence, allowTerminal)
	if err != nil {
		return nil, nil, Record{}, err
	}
	return session, task, readRecord(session), nil
}

func bindingStatus(record Record, installedAt time.Time) llmproxy.BindingStatus {
	if !record.Installed {
		return llmproxy.BindingStatus{
			Installed:  false,
			Owner:      record.Owner,
			Generation: record.RevokedThrough,
		}
	}
	status := llmproxy.BindingStatus{
		Installed:   true,
		Mode:        record.Mode,
		Owner:       record.Owner,
		Generation:  record.Generation,
		Routes:      append([]llmproxy.RouteStatus(nil), record.Routes...),
		InstalledAt: &record.UpdatedAt,
	}
	if !installedAt.IsZero() && installedAt.Before(record.UpdatedAt) {
		status.InstalledAt = &record.UpdatedAt
	}
	return status
}
