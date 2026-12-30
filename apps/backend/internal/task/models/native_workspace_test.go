package models

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestResolveNativeWorkspace(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "task")
	first := filepath.Join(root, "first")
	second := filepath.Join(root, "second")
	for _, tc := range []struct {
		name, recorded, layout string
		change                 func(*TaskEnvironment, *TaskSession)
	}{
		{name: "root", recorded: root, layout: NativeWorkspaceLayoutTaskRoot},
		{name: "first by position", recorded: first, layout: NativeWorkspaceLayoutRepository},
		{name: "later worktree", recorded: second},
		{name: "foreign root with same name", recorded: filepath.Join(base, "other", "task")},
		{name: "missing generation"},
		{name: "container", recorded: root, change: func(env *TaskEnvironment, _ *TaskSession) { env.ExecutorType = "local_docker" }},
		{name: "different environment", recorded: root, change: func(_ *TaskEnvironment, s *TaskSession) { s.TaskEnvironmentID = "elsewhere" }},
		{name: "adopted first checkout", recorded: first, change: func(env *TaskEnvironment, _ *TaskSession) { env.Repos[1].WorktreeOrigin = WorktreeOriginAdopted }},
		{name: "active checkout outside root", recorded: root, change: func(env *TaskEnvironment, _ *TaskSession) {
			env.Repos[0].WorktreePath = filepath.Join(base, "task-next", "outside")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := &TaskEnvironment{ID: "env", TaskDirName: "task", ExecutorType: string(ExecutorTypeWorktree), Repos: []*TaskEnvironmentRepo{
				{Position: 1, WorktreePath: second}, {Position: 0, WorktreePath: first},
			}}
			session := &TaskSession{TaskEnvironmentID: env.ID, AgentWorkspacePath: tc.recorded}
			if tc.change != nil {
				tc.change(env, session)
			}
			path, layout, ok := ResolveNativeWorkspace(session, env)
			require.Equal(t, tc.layout != "", ok)
			require.Equal(t, tc.layout, layout)
			if ok {
				require.Equal(t, tc.recorded, path)
			} else {
				require.Empty(t, path)
			}
		})
	}
}
