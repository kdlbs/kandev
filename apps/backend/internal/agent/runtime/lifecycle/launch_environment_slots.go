package lifecycle

import (
	"context"
	"strings"

	runtimeenv "github.com/kandev/kandev/internal/agent/runtime/environment"
	"github.com/kandev/kandev/internal/auth/authn"
)

// SetExecutionPrincipalVerifier wires metadata-only verification of the
// original execution principal's current automation creator and grant
// authority. It is retained for callers that do not carry the launch run; new
// launch verification uses SetExecutionPrincipalRunVerifier.
func (m *Manager) SetExecutionPrincipalVerifier(verify func(context.Context, string, string) error) {
	m.legacyExecutionPrincipalVerifier = verify
}

// SetExecutionPrincipalRunVerifier wires metadata-only verification of the
// exact automation run that launched the execution, its task, creator and
// current grant authority. It must not resolve values or record use.
func (m *Manager) SetExecutionPrincipalRunVerifier(verify func(context.Context, string, string, string) error) {
	m.executionPrincipalVerifier = verify
}

type pendingSlotTrust struct {
	available       bool
	workspaceID     string
	taskID          string
	actorUserID     string
	automationRunID string
}

// loadPendingSlotTrust derives the consuming workspace and task from trusted
// session and task rows. The original launch account and automation run are
// bound later from the immutable launch record, never from mutable session
// attribution or task metadata. Inconsistent session/task state makes the
// comparison unknown.
func (m *Manager) loadPendingSlotTrust(
	ctx context.Context,
	sessionID string,
	req *TaskEnvironmentConflictRequest,
) (pendingSlotTrust, bool, error) {
	if m.executorProfileReader == nil {
		return pendingSlotTrust{}, true, nil
	}
	session, err := m.executorProfileReader.GetTaskSession(ctx, sessionID)
	if err != nil {
		return pendingSlotTrust{}, false, err
	}
	if session == nil {
		return pendingSlotTrust{}, true, nil
	}
	if session.TaskID == "" || (req.TaskID != "" && req.TaskID != session.TaskID) {
		return pendingSlotTrust{}, false, nil
	}
	task, err := m.executorProfileReader.GetTask(ctx, session.TaskID)
	if err != nil {
		return pendingSlotTrust{}, false, err
	}
	if task == nil || strings.TrimSpace(task.WorkspaceID) == "" {
		return pendingSlotTrust{}, false, nil
	}
	req.TaskID = session.TaskID
	req.WorkspaceID = task.WorkspaceID
	if session.ExecutorID != "" {
		req.ExecutorID = session.ExecutorID
	}
	if session.ExecutorProfileID != "" {
		req.ExecutorProfileID = session.ExecutorProfileID
	}
	if session.AgentProfileID != "" {
		req.AgentProfileID = session.AgentProfileID
		req.ExecutionProfileID = session.ExecutionProfileID
	}
	return pendingSlotTrust{
		available:   true,
		workspaceID: task.WorkspaceID,
		taskID:      task.ID,
	}, true, nil
}

// bindLaunchAuthority attaches the launch record's immutable original
// principal to the consuming workspace and task.
func bindLaunchAuthority(trust pendingSlotTrust, record *runtimeenv.LaunchRecord) pendingSlotTrust {
	if record == nil {
		trust.actorUserID = ""
		trust.automationRunID = ""
		return trust
	}
	trust.actorUserID = strings.TrimSpace(record.LaunchUserID)
	trust.automationRunID = strings.TrimSpace(record.AutomationRunID)
	return trust
}

type slotMetadataRevisionReader interface {
	WorkspaceSecretRevisionForAuthorities(ctx context.Context, secretID, workspaceID, launchUserID string) (string, error)
}

// resolvePendingSlotEvidence verifies current slot bindings and both the
// viewer's and original launch principal's eligibility before reading
// nonce-derived revision metadata, then revalidates binding and authority.
// Any unprovable or inconsistent state returns ok=false (unknown).
func (m *Manager) pendingSlotEvidenceReady(trust pendingSlotTrust) bool {
	return trust.available && trust.actorUserID != "" && trust.workspaceID != "" &&
		m.workspaceProfileSlotResolver != nil && m.secretRuntimeResolver != nil
}

func (m *Manager) executionPrincipalStillAuthorized(ctx context.Context, trust pendingSlotTrust) bool {
	if trust.automationRunID == "" {
		return true
	}
	if trust.taskID == "" || trust.actorUserID == "" {
		return false
	}
	if m.executionPrincipalVerifier != nil {
		return m.executionPrincipalVerifier(ctx, trust.taskID, trust.automationRunID, trust.actorUserID) == nil
	}
	if m.legacyExecutionPrincipalVerifier != nil {
		return m.legacyExecutionPrincipalVerifier(ctx, trust.taskID, trust.actorUserID) == nil
	}
	return false
}

func (m *Manager) resolvePendingSlotEntry(
	ctx context.Context,
	metadata slotMetadataRevisionReader,
	trust pendingSlotTrust,
	definition runtimeenv.Definition,
) (runtimeenv.SlotResolution, bool) {
	if !m.executionPrincipalStillAuthorized(ctx, trust) {
		return runtimeenv.SlotResolution{}, false
	}
	target, err := m.workspaceProfileSlotResolver(ctx, trust.workspaceID, definition.WorkspaceSecretSlotID)
	if err != nil || strings.TrimSpace(target) == "" {
		return runtimeenv.SlotResolution{}, false
	}
	revision, err := metadata.WorkspaceSecretRevisionForAuthorities(
		ctx, target, trust.workspaceID, trust.actorUserID,
	)
	if err != nil || strings.TrimSpace(revision) == "" {
		return runtimeenv.SlotResolution{}, false
	}
	revalidatedTarget, err := m.workspaceProfileSlotResolver(ctx, trust.workspaceID, definition.WorkspaceSecretSlotID)
	if err != nil || revalidatedTarget != target || !m.executionPrincipalStillAuthorized(ctx, trust) {
		return runtimeenv.SlotResolution{}, false
	}
	return runtimeenv.SlotResolution{
		WorkspaceID: trust.workspaceID, TargetID: target, Revision: revision,
	}, true
}

func (m *Manager) resolvePendingSlotEvidence(
	ctx context.Context,
	record *runtimeenv.LaunchRecord,
	definitions []runtimeenv.Definition,
	trust pendingSlotTrust,
) (runtimeenv.SlotResolutions, bool) {
	effective := runtimeenv.EffectiveSlotDefinitions(definitions, record.ProviderPolicy)
	slots := make(runtimeenv.SlotResolutions, len(effective))
	if len(effective) == 0 {
		return slots, true
	}
	if !m.pendingSlotEvidenceReady(trust) {
		return nil, false
	}
	viewer, ok := authn.IdentityFromContext(ctx)
	if !ok || viewer.Synthetic || viewer.UserID == "" {
		return nil, false
	}
	metadata, ok := m.secretRuntimeResolver.(slotMetadataRevisionReader)
	if !ok {
		return nil, false
	}
	for _, definition := range effective {
		evidence, ok := m.resolvePendingSlotEntry(ctx, metadata, trust, definition)
		if !ok {
			return nil, false
		}
		key := runtimeenv.SlotResolutionKey{Key: definition.Key, SlotID: definition.WorkspaceSecretSlotID}
		if existing, exists := slots[key]; exists && existing != evidence {
			return nil, false
		}
		slots[key] = evidence
	}
	return slots, true
}
