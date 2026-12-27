package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"time"

	agentruntime "github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/task/models"
)

// Remote recovery presentation stages and sanitized reasons. They are a closed
// set suitable for clients; raw provider text never crosses this boundary.
const (
	RemoteRecoveryStageChecking  = "checking"
	RemoteRecoveryStageWaking    = "waking"
	RemoteRecoveryStageAttaching = "attaching"
	RemoteRecoveryStageVerifying = "verifying"
	RemoteRecoveryStageReplaying = "replaying"

	RemoteRecoveryReasonProviderAsleep        = "provider_asleep"
	RemoteRecoveryReasonProviderMissing       = "provider_missing"
	RemoteRecoveryReasonControllerUnavailable = "controller_unavailable"
	RemoteRecoveryReasonProviderTimeout       = "provider_timeout"
	RemoteRecoveryReasonProviderAuth          = "provider_auth"
	RemoteRecoveryReasonOwnerMismatch         = "owner_mismatch"
	RemoteRecoveryReasonMissingSubmission     = "missing_submission"
	RemoteRecoveryReasonReplayGap             = "replay_gap"
	RemoteRecoveryReasonProviderUnavailable   = "provider_unavailable"
	RemoteRecoveryReasonRecoveryBlocked       = "recovery_blocked"
)

// RemoteRecoveryProgress is one ordered, client-safe view of the current
// recovery step. LastProgressAt only advances on a genuine stage or reason
// transition, never on repeated polling.
type RemoteRecoveryProgress struct {
	SessionID      string
	ExecutionID    string
	Stage          string
	Reason         string
	LastProgressAt time.Time
	RecheckAllowed bool
}

// RemoteRecoveryForegroundResult reports whether an authorized foreground
// activation or recheck evaluated a pending retained owner.
type RemoteRecoveryForegroundResult struct {
	Checked  bool
	Attached bool
	Reason   string
}

// RemoteRecoverySnapshot pins the durable ownership identity and current
// eligibility of a remote execution during one reconnect attempt.
type RemoteRecoverySnapshot struct {
	TaskID                         string
	SessionID                      string
	SessionState                   models.TaskSessionState
	AgentExecutionID               string
	Runtime                        string
	IsPassthrough                  bool
	RouteState                     string
	RouteGeneration                int64
	TaskWorkspaceID                string
	TaskArchived                   bool
	TaskOrigin                     string
	WorkspaceOwnerID               string
	WorkspaceOrgID                 string
	TaskEnvironmentID              string
	EnvironmentOwnerTaskID         string
	EnvironmentOwnershipGen        int64
	EnvironmentExecutorType        string
	EnvironmentExecutorID          string
	EnvironmentStatus              string
	EnvironmentOwnerArchived       bool
	EnvironmentOwnerCleanupRunning bool
	TaskResourceCleanupRunning     bool
	RecoverySourcePresent          bool
	RecoverableDeliveryPending     bool
	RecoveryPhase                  string
	RecoveryExecutionID            string
	RecoverySubmissionID           string
	RecoveryStreamID               string
	RecoveryIncarnationID          string
	RecoveryHarnessGeneration      int64
	RecoveryRevision               int64
}

// RemoteRecoverySnapshotProvider reads task and workspace ownership without
// materializing, repairing, or otherwise changing the execution environment.
type RemoteRecoverySnapshotProvider interface {
	GetRemoteRecoverySnapshot(ctx context.Context, sessionID string) (*RemoteRecoverySnapshot, error)
}

// RemoteRecoveryAbsenceSnapshotProvider re-reads durable ownership after the
// executor row has disappeared. It must not infer that the old execution is
// still current from the supplied record; the repository holds owner locks
// while this snapshot is validated.
type RemoteRecoveryAbsenceSnapshotProvider interface {
	GetRemoteRecoveryAbsenceSnapshot(ctx context.Context, record *models.ExecutorRunning) (*RemoteRecoverySnapshot, error)
}

func validateRemoteRecoverySnapshot(snapshot *RemoteRecoverySnapshot, record *models.ExecutorRunning) error {
	if err := validateRemoteRecoverySnapshotIdentity(snapshot, record); err != nil {
		return err
	}
	if err := validateRemoteRecoverySnapshotOwner(snapshot); err != nil {
		return err
	}
	if err := validateRemoteRecoverySnapshotEligibility(snapshot); err != nil {
		return err
	}
	if err := validateRemoteRecoverySnapshotSession(snapshot); err != nil {
		return err
	}
	return nil
}

func validateRemoteRecoverySnapshotIdentity(snapshot *RemoteRecoverySnapshot, record *models.ExecutorRunning) error {
	if snapshot == nil || record == nil || record.SessionID == "" || record.TaskID == "" || record.AgentExecutionID == "" {
		return errors.New("remote recovery identity is incomplete")
	}
	if snapshot.SessionID != record.SessionID || snapshot.TaskID != record.TaskID ||
		snapshot.AgentExecutionID != record.AgentExecutionID || snapshot.Runtime != string(record.Runtime) {
		return errors.New("persisted remote execution identity changed")
	}
	return nil
}

func validateRemoteRecoverySnapshotOwner(snapshot *RemoteRecoverySnapshot) error {
	if snapshot.TaskWorkspaceID == "" || snapshot.TaskEnvironmentID == "" ||
		snapshot.EnvironmentOwnerTaskID == "" || snapshot.EnvironmentOwnershipGen <= 0 ||
		snapshot.EnvironmentExecutorType == "" || snapshot.EnvironmentExecutorID == "" {
		return errors.New("remote recovery owner snapshot is incomplete")
	}
	if !snapshot.RecoverySourcePresent {
		return nil
	}
	if !validRemoteRecoveryPhase(snapshot.RecoveryPhase) ||
		snapshot.RecoveryExecutionID != snapshot.AgentExecutionID || snapshot.RecoverySubmissionID == "" ||
		snapshot.RecoveryStreamID == "" || snapshot.RecoveryIncarnationID == "" ||
		snapshot.RecoveryHarnessGeneration <= 0 || snapshot.RecoveryRevision <= 0 {
		return errors.New("remote recovery delivery snapshot is incomplete")
	}
	return nil
}

func validRemoteRecoveryPhase(phase string) bool {
	switch phase {
	case models.AgentDeliveryRecoveryReconnecting, models.AgentDeliveryRecoveryUncertain,
		models.AgentDeliveryRecoveryRecovered, models.AgentDeliveryRecoverySettled,
		models.AgentDeliveryRecoveryContinued, models.AgentDeliveryRecoveryRestored:
		return true
	default:
		return false
	}
}

func validateRemoteRecoverySnapshotEligibility(snapshot *RemoteRecoverySnapshot) error {
	if snapshot.TaskArchived || snapshot.EnvironmentOwnerArchived || snapshot.TaskResourceCleanupRunning ||
		snapshot.EnvironmentOwnerCleanupRunning {
		return errors.New("remote recovery owner is archived or being cleaned up")
	}
	if snapshot.EnvironmentStatus != "ready" {
		return fmt.Errorf("remote recovery environment is %q", snapshot.EnvironmentStatus)
	}
	switch snapshot.RouteState {
	case "", "active", "action_required":
		return nil
	default:
		return fmt.Errorf("remote recovery route is %q", snapshot.RouteState)
	}
}

func validateRemoteRecoverySnapshotSession(snapshot *RemoteRecoverySnapshot) error {
	switch snapshot.SessionState {
	case models.TaskSessionStateCompleted, models.TaskSessionStateCancelled:
		return fmt.Errorf("remote recovery session is terminal: %s", snapshot.SessionState)
	case models.TaskSessionStateFailed:
		if !snapshot.RecoverySourcePresent && !remoteRecoveryNeedsStoppedAgentProof(snapshot) {
			return fmt.Errorf("failed remote recovery session has no pending delivery proof")
		}
	}
	return nil
}

func remoteRecoveryNeedsStoppedAgentProof(snapshot *RemoteRecoverySnapshot) bool {
	if snapshot == nil || snapshot.SessionState != models.TaskSessionStateFailed || snapshot.RecoverySourcePresent {
		return false
	}
	return snapshot.Runtime == string(agentruntime.RuntimeRemoteDocker) ||
		snapshot.Runtime == string(agentruntime.RuntimePluginRemote)
}

func validateFailedRemoteRecoveryAgentProof(snapshot *RemoteRecoverySnapshot, instance *ExecutorInstance) error {
	if !remoteRecoveryNeedsStoppedAgentProof(snapshot) {
		return nil
	}
	if instance == nil || instance.agentSessionAssociation == nil ||
		instance.agentSessionAssociation.AgentStatus != agentProcessStatusStopped {
		return errors.New("failed remote recovery without delivery proof requires an authenticated stopped agent")
	}
	return nil
}

func sameRemoteRecoveryOwner(initial, current *RemoteRecoverySnapshot, record *models.ExecutorRunning) bool {
	if initial == nil || current == nil || record == nil {
		return false
	}
	return sameRemoteRecoveryIdentity(initial, current) &&
		sameRemoteRecoveryWorkspace(initial, current) &&
		sameRemoteRecoveryEnvironment(initial, current) &&
		sameRemoteRecoveryRoute(initial, current) &&
		sameRemoteRecoveryDelivery(initial, current)
}

// sameRemoteRecoveryPinnedOwnership compares the exact owner and delivery
// revision while allowing the session state to advance during attachment.
func sameRemoteRecoveryPinnedOwnership(initial, current *RemoteRecoverySnapshot, record *models.ExecutorRunning) bool {
	if initial == nil || current == nil || record == nil {
		return false
	}
	return initial.TaskID == current.TaskID && initial.SessionID == current.SessionID &&
		initial.AgentExecutionID == current.AgentExecutionID && initial.Runtime == current.Runtime &&
		sameRemoteRecoveryWorkspace(initial, current) &&
		sameRemoteRecoveryEnvironment(initial, current) &&
		sameRemoteRecoveryRoute(initial, current) &&
		sameRemoteRecoveryDelivery(initial, current)
}

// Terminal replay can settle the pinned SSH submission before attachment
// is published. Only that single revision change can advance the owner proof.
func sshReplaySettledPinnedOwner(entry *remoteRecoveryRetry, current *RemoteRecoverySnapshot) bool {
	initial := entry.snapshot
	if entry.record.Runtime != agentruntime.RuntimeSSH || initial == nil ||
		!initial.RecoverySourcePresent || !initial.RecoverableDeliveryPending ||
		(initial.RecoveryPhase != models.AgentDeliveryRecoveryUncertain && initial.RecoveryPhase != models.AgentDeliveryRecoveryReconnecting) {
		return false
	}
	expected := *initial
	expected.RecoveryPhase = models.AgentDeliveryRecoverySettled
	expected.RecoverableDeliveryPending = false
	expected.RecoveryRevision++
	return sameRemoteRecoveryPinnedOwnership(&expected, current, entry.record)
}

func sameRemoteRecoveryIdentity(initial, current *RemoteRecoverySnapshot) bool {
	return initial.TaskID == current.TaskID && initial.SessionID == current.SessionID &&
		initial.AgentExecutionID == current.AgentExecutionID && initial.Runtime == current.Runtime &&
		initial.SessionState == current.SessionState
}

func sameRemoteRecoveryWorkspace(initial, current *RemoteRecoverySnapshot) bool {
	return initial.TaskWorkspaceID == current.TaskWorkspaceID && initial.TaskOrigin == current.TaskOrigin &&
		initial.WorkspaceOwnerID == current.WorkspaceOwnerID && initial.WorkspaceOrgID == current.WorkspaceOrgID
}

func sameRemoteRecoveryEnvironment(initial, current *RemoteRecoverySnapshot) bool {
	return initial.TaskEnvironmentID == current.TaskEnvironmentID &&
		initial.EnvironmentOwnerTaskID == current.EnvironmentOwnerTaskID &&
		initial.EnvironmentOwnershipGen == current.EnvironmentOwnershipGen &&
		initial.EnvironmentExecutorType == current.EnvironmentExecutorType &&
		initial.EnvironmentExecutorID == current.EnvironmentExecutorID
}

func sameRemoteRecoveryRoute(initial, current *RemoteRecoverySnapshot) bool {
	return initial.RouteState == current.RouteState && initial.RouteGeneration == current.RouteGeneration &&
		initial.IsPassthrough == current.IsPassthrough
}

func sameRemoteRecoveryDelivery(initial, current *RemoteRecoverySnapshot) bool {
	return initial.RecoverySourcePresent == current.RecoverySourcePresent &&
		initial.RecoverableDeliveryPending == current.RecoverableDeliveryPending &&
		initial.RecoveryPhase == current.RecoveryPhase &&
		initial.RecoveryExecutionID == current.RecoveryExecutionID &&
		initial.RecoverySubmissionID == current.RecoverySubmissionID &&
		initial.RecoveryStreamID == current.RecoveryStreamID &&
		initial.RecoveryIncarnationID == current.RecoveryIncarnationID &&
		initial.RecoveryHarnessGeneration == current.RecoveryHarnessGeneration &&
		initial.RecoveryRevision == current.RecoveryRevision
}

func remoteRecoverySnapshotMatchesRecord(snapshot *RemoteRecoverySnapshot, record *models.ExecutorRunning) bool {
	return snapshot != nil && record != nil && snapshot.SessionID == record.SessionID &&
		snapshot.TaskID == record.TaskID && snapshot.AgentExecutionID == record.AgentExecutionID &&
		snapshot.Runtime == string(record.Runtime)
}

func remoteRecoverySnapshotFences(snapshot *RemoteRecoverySnapshot) bool {
	if snapshot == nil || snapshot.TaskArchived || snapshot.EnvironmentOwnerArchived ||
		snapshot.TaskResourceCleanupRunning || snapshot.EnvironmentOwnerCleanupRunning {
		return true
	}
	switch snapshot.SessionState {
	case models.TaskSessionStateCompleted, models.TaskSessionStateCancelled:
		return true
	}
	return false
}

func (m *Manager) pinRemoteRecoverySnapshot(entry *remoteRecoveryRetry, snapshot *RemoteRecoverySnapshot) bool {
	if entry == nil || entry.record == nil || snapshot == nil {
		return false
	}
	m.remoteRecoveryMu.Lock()
	defer m.remoteRecoveryMu.Unlock()
	if m.remoteRecoveryPending[entry.record.SessionID] != entry || entry.snapshot != nil {
		return false
	}
	copySnapshot := *snapshot
	entry.snapshot = &copySnapshot
	return true
}
