package models

import "path/filepath"

const (
	NativeWorkspaceLayoutTaskRoot   = "task_root"
	NativeWorkspaceLayoutRepository = "repository"
	nativeWorkspaceRepoFailed       = "failed"
)

// ResolveNativeWorkspace selects a recorded directory that still belongs to
// the session's managed Worktree environment.
func ResolveNativeWorkspace(session *TaskSession, env *TaskEnvironment) (path, layout string, ok bool) {
	if !nativeWorkspaceEligible(session, env) {
		return "", "", false
	}
	first := firstNativeWorkspaceRepo(env.Repos)
	if first == nil || first.WorktreeOrigin == WorktreeOriginAdopted || !filepath.IsAbs(first.WorktreePath) {
		return "", "", false
	}
	recorded := filepath.Clean(session.AgentWorkspacePath)
	checkout := filepath.Clean(first.WorktreePath)
	if recorded == checkout && filepath.Base(filepath.Dir(checkout)) == env.TaskDirName {
		return recorded, NativeWorkspaceLayoutRepository, true
	}
	if filepath.Base(recorded) != env.TaskDirName || !nativeWorkspaceContainsAll(recorded, env.Repos) {
		return "", "", false
	}
	return recorded, NativeWorkspaceLayoutTaskRoot, true
}

// nativeWorkspaceEligible reports whether the environment is the session's own
// live Worktree environment and the session has a recorded directory.
func nativeWorkspaceEligible(session *TaskSession, env *TaskEnvironment) bool {
	if session == nil || env == nil || env.IsRetired() {
		return false
	}
	return session.TaskEnvironmentID != "" && session.TaskEnvironmentID == env.ID &&
		env.ExecutorType == string(ExecutorTypeWorktree) && env.TaskDirName != "" &&
		filepath.IsAbs(session.AgentWorkspacePath)
}

func firstNativeWorkspaceRepo(rows []*TaskEnvironmentRepo) *TaskEnvironmentRepo {
	var first *TaskEnvironmentRepo
	for _, row := range rows {
		if nativeWorkspaceRepoActive(row) && (first == nil || row.Position < first.Position) {
			first = row
		}
	}
	return first
}

func nativeWorkspaceContainsAll(root string, rows []*TaskEnvironmentRepo) bool {
	for _, row := range rows {
		if nativeWorkspaceRepoActive(row) && !NativeWorkspaceContains(root, row.WorktreePath) {
			return false
		}
	}
	return true
}

func nativeWorkspaceRepoActive(row *TaskEnvironmentRepo) bool {
	if row == nil || row.DeletedAt != nil {
		return false
	}
	switch row.Status {
	case nativeWorkspaceRepoFailed, TaskEnvironmentRepoStatusDeleted, TaskEnvironmentRepoStatusDetached:
		return false
	default:
		return true
	}
}

// NativeWorkspaceContains reports strict lexical containment of absolute paths.
func NativeWorkspaceContains(root, path string) bool {
	if !filepath.IsAbs(root) || !filepath.IsAbs(path) {
		return false
	}
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != "." && filepath.IsLocal(rel)
}
