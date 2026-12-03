package models

const (
	RepositorySourceTypeLocal        = "local"
	TaskEnvironmentRepoStatusDeleted = "deleted"
)

// IsLocalWorkspaceExecutorType reports whether an executor owns a local workspace.
func IsLocalWorkspaceExecutorType(executorType string) bool {
	return executorType == string(ExecutorTypeLocal) || executorType == string(ExecutorTypeLocalPC)
}

// HasOnlyDeletedLocalWorkspaceInventory reports whether the environment has no
// physical repository inventory, with any retained rows limited to the named
// historical local source.
func HasOnlyDeletedLocalWorkspaceInventory(env *TaskEnvironment, repositoryID string) bool {
	if env == nil || env.ID == "" || repositoryID == "" {
		return false
	}
	for _, inventory := range env.Repos {
		if inventory == nil || inventory.TaskEnvironmentID != env.ID || inventory.RepositoryID != repositoryID ||
			inventory.Status != TaskEnvironmentRepoStatusDeleted || inventory.WorktreeID != "" ||
			inventory.WorktreePath != "" || inventory.WorktreeSourceClonePath != "" ||
			inventory.WorktreeSourceCommonDir != "" {
			return false
		}
	}
	return true
}

// IsDeletedHistoricalLocalWorkspaceSource matches the persisted proof used to
// reuse a parent's local workspace after its only repository source was removed.
func IsDeletedHistoricalLocalWorkspaceSource(session *TaskSession, env *TaskEnvironment, source *Repository) bool {
	if session == nil || env == nil || source == nil || session.RepositoryID == "" || source.ID == "" ||
		session.RepositoryID != source.ID || session.TaskEnvironmentID != env.ID ||
		source.SourceType != RepositorySourceTypeLocal || len(env.Repos) != 1 {
		return false
	}
	return HasOnlyDeletedLocalWorkspaceInventory(env, source.ID)
}
