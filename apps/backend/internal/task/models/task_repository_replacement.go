package models

// TaskRepositoryReplacementSnapshot is the canonical state observed after task serialization.
type TaskRepositoryReplacementSnapshot struct {
	// WorkspaceID is the task's workspace under the lock.
	WorkspaceID       string
	Repositories      []*TaskRepository
	EnvironmentExists bool
}
