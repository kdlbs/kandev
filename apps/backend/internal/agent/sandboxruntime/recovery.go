package sandboxruntime

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	policy "github.com/kandev/kandev/internal/agent/sandbox"
	"github.com/kandev/kandev/internal/common/processidentity"
	contract "github.com/kandev/kandev/internal/common/sandbox"
)

// ReconcileAttempt never adopts a process whose private listeners belonged to
// another backend. It releases an attempt only after proving its owned descendants ended.
func (m *Manager) ReconcileAttempt(ctx context.Context, orgID, attemptID string) (*policy.Attempt, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || m.attempts[attemptID] != nil {
		return nil, policy.ErrConflict
	}
	attempt, err := m.policies.ReadAttempt(ctx, orgID, attemptID)
	if err != nil {
		return nil, err
	}
	if attempt.State == policy.AttemptStopped || attempt.State == policy.AttemptFailed {
		return attempt, m.finishRecoveredArtifacts(ctx, attempt, false)
	}
	if attempt.State != policy.AttemptRecoveryRequired {
		attempt, err = m.policies.TransitionAttempt(ctx, orgID, attempt.ID, attempt.Version, policy.AttemptRecoveryRequired, nil)
		if err != nil {
			return nil, err
		}
	}
	if err = retireRecoveredContainment(ctx, attempt); err != nil {
		return attempt, err
	}
	if err = m.releaseRecoveredState(attempt); err != nil {
		return attempt, err
	}
	if _, err = m.validateRecoveredRoot(attempt.Snapshot.Launch); err != nil {
		return attempt, err
	}
	attempt, err = m.policies.TransitionAttempt(ctx, orgID, attempt.ID, attempt.Version, policy.AttemptStopped, nil)
	if err != nil {
		return nil, err
	}
	return attempt, m.finishRecoveredArtifacts(ctx, attempt, true)
}

func recoveredSessionTerminated(owner *policy.AttemptOwner) bool {
	if owner == nil {
		return false
	}
	identity := processidentity.Identity{PID: owner.SupervisorPID, GroupID: owner.SupervisorPID, SessionID: owner.SupervisorPID, BirthToken: owner.SupervisorBirth}
	state, err := processidentity.Inspect(identity)
	return err == nil && state == processidentity.StateExited
}

func (m *Manager) releaseRecoveredState(attempt *policy.Attempt) error {
	snapshot := attempt.Snapshot.AgentState
	if snapshot == nil {
		return nil
	}
	state, err := contract.OpenAgentState(m.base, snapshot.Scope)
	if err != nil {
		return err
	}
	defer func() { _ = state.Close() }()
	if state.Snapshot().Home != snapshot.Home {
		return policy.ErrConflict
	}
	if snapshot.Scope.SessionID == "" {
		return state.Remove()
	}
	return nil
}

func (m *Manager) removeRecoveredFiles(launch *contract.Launch) error {
	before, err := m.validateRecoveredRoot(launch)
	if err != nil || before == nil {
		return err
	}
	after, err := os.Lstat(launch.Root)
	if err != nil || !os.SameFile(before, after) {
		return policy.ErrConflict
	}
	return os.RemoveAll(launch.Root)
}

func (m *Manager) validateRecoveredRoot(launch *contract.Launch) (os.FileInfo, error) {
	if launch == nil || filepath.Dir(launch.Root) != m.base || !strings.HasPrefix(filepath.Base(launch.Root), "attempt-") {
		return nil, policy.ErrConflict
	}
	base, err := filepath.EvalSymlinks(m.base)
	if err != nil || base != m.base {
		return nil, policy.ErrConflict
	}
	before, err := os.Lstat(launch.Root)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil || launch.Validate() != nil {
		return nil, policy.ErrConflict
	}
	after, err := os.Lstat(launch.Root)
	if err != nil || !os.SameFile(before, after) {
		return nil, policy.ErrConflict
	}
	return before, nil
}

func retireRecoveredContainment(ctx context.Context, attempt *policy.Attempt) error {
	launch := attempt.Snapshot.Launch
	if attempt.Owner != nil {
		if !recoveredSessionTerminated(attempt.Owner) {
			return policy.ErrConflict
		}
		return releaseRecoveredContainment(ctx, launch)
	}
	if launch == nil || launch.Containment == nil {
		return policy.ErrConflict
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// Removing the captured empty leaf also revokes open start leases.
	if err := launch.Containment.Remove(); err != nil {
		return policy.ErrConflict
	}
	return nil
}

func releaseRecoveredContainment(ctx context.Context, launch *contract.Launch) error {
	if launch == nil || launch.Containment == nil {
		return policy.ErrConflict
	}
	if err := launch.Containment.Kill(ctx); err != nil {
		return err
	}
	return launch.Containment.Remove()
}
