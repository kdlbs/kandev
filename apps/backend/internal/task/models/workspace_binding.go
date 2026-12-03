package models

import (
	"errors"
	"fmt"
)

type permanentWorkspaceReuseRefusal struct {
	err error
}

func (e permanentWorkspaceReuseRefusal) Error() string { return e.err.Error() }

func (e permanentWorkspaceReuseRefusal) Unwrap() error { return e.err }

func (e permanentWorkspaceReuseRefusal) Is(target error) bool {
	return target == ErrWorkspaceReusePermanent
}

func markPermanentWorkspaceReuse(err error) error {
	return permanentWorkspaceReuseRefusal{err: err}
}

// Workspace binding errors are returned before a new session is persisted.
// They deliberately describe state rather than filesystem details: callers can
// offer a bounded retry without exposing a checkout path or branch name.
var (
	ErrWorkspacePreparing        = errors.New("workspace is preparing")
	ErrWorkspaceReuseUnsafe      = errors.New("workspace reuse is unsafe")
	ErrWorkspaceReusePermanent   = errors.New("permanent workspace reuse refusal")
	ErrWorkspaceReuseUnsupported = markPermanentWorkspaceReuse(errors.New("workspace reuse is unsupported"))
	// ErrInheritedWorkspacePending marks an unsafe-reuse refusal that can still
	// succeed: the parent is live and has not materialized any environment yet.
	// It is always returned wrapped together with ErrWorkspaceReuseUnsafe.
	ErrInheritedWorkspacePending = errors.New("inherited workspace is not materialized yet")
	ErrWorkspaceExecutorMismatch = markPermanentWorkspaceReuse(fmt.Errorf(
		"%w: selected executor does not match the canonical task workspace", ErrWorkspaceReuseUnsafe))
	// ErrTaskEnvironmentResetRequired is the reuse refusal for a failed task
	// environment that still holds workspace resources. A start cannot
	// re-materialize it; resetting the task environment clears it.
	ErrTaskEnvironmentResetRequired = markPermanentWorkspaceReuse(fmt.Errorf(
		"%w: the task environment failed with workspace resources; reset the task environment to start again",
		ErrWorkspaceReuseUnsafe))
)

// PermanentWorkspaceReuseError marks a confirmed ownership or lifecycle
// refusal. Inconclusive repository reads must return their original error
// instead so the caller can retry.
func PermanentWorkspaceReuseError(reason string) error {
	return markPermanentWorkspaceReuse(fmt.Errorf("%w: %s", ErrWorkspaceReuseUnsafe, reason))
}

const (
	WorkspaceReuseUnsupportedRetry   = "create a task with workspace_mode=\"new_workspace\""
	WorkspaceReuseUnsupportedMessage = "the selected executor cannot reuse another task's workspace; " + WorkspaceReuseUnsupportedRetry
)

// WorkspacePreparingError is ErrWorkspacePreparing for a binding that lost the
// workspace election. EnvironmentID names the environment being materialized.
// In a shared workspace group it belongs to another member task, so a caller
// that wants to wait must use this ID rather than look up its own task.
type WorkspacePreparingError struct {
	EnvironmentID string
	Reason        string
}

func (e *WorkspacePreparingError) Error() string {
	return fmt.Sprintf("%s: %s", ErrWorkspacePreparing, e.Reason)
}

func (e *WorkspacePreparingError) Unwrap() error { return ErrWorkspacePreparing }

// DescribeInheritedEnvironmentUnavailable builds the reason clause for an
// inherit_parent task whose inherited task_environments row cannot be used
// (missing, or belonging to an archived parent). It is shared by
// internal/orchestrator and internal/orchestrator/executor — both packages
// already hold the parent *Task from their own GetTask lookups, and neither
// may import the other, so this lives in the neutral models package both
// import. parent may be nil when the parent task itself could not be loaded.
func DescribeInheritedEnvironmentUnavailable(parentID string, parent *Task) string {
	if parent != nil && parent.ArchivedAt != nil {
		return fmt.Sprintf("inherited task environment is unavailable: parent task %s was archived and its workspace was removed", parentID)
	}
	return fmt.Sprintf("inherited task environment is unavailable: parent task %s workspace could not be resolved", parentID)
}

// DescribeInheritedEnvironmentPending builds the reason clause for an
// inherit_parent task whose live parent has no environment yet.
func DescribeInheritedEnvironmentPending(parentID string) string {
	return fmt.Sprintf("inherited task environment is unavailable: parent task %s has not materialized a workspace yet", parentID)
}
