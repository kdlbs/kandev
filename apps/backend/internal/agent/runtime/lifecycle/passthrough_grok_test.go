package lifecycle

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/executor"
	"github.com/kandev/kandev/internal/agent/mcpconfig"
	"github.com/kandev/kandev/internal/agentctl/server/process"
	agentruntime "github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/worktree"
)

func grokConfigFile(root, content string) mcpconfig.PassthroughConfigFile {
	return mcpconfig.PassthroughConfigFile{
		Path: filepath.Join(root, ".grok", "config.toml"), Content: []byte(content), Exclusive: true,
	}
}

func grokWorkspace(t *testing.T) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	return root
}

// @covers AC-AGENTS-GROK-003.2
func TestGrokPassthroughExclusiveConfigLifecycle(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("exclusive passthrough configuration is not offered on Windows")
	}
	mgr, root := newTestManager(t), grokWorkspace(t)
	execution := &AgentExecution{ID: "exec-1", SessionID: "session-1", WorkspacePath: root}
	file := grokConfigFile(root, "first = 1\n")

	_, err := mgr.writePassthroughMCPFiles(context.Background(), execution, []mcpconfig.PassthroughConfigFile{file})
	require.NoError(t, err)
	info, err := os.Stat(file.Path)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o600), info.Mode().Perm())

	// A relaunch of the same execution replaces only its own generation.
	_, err = mgr.writePassthroughMCPFiles(context.Background(), execution,
		[]mcpconfig.PassthroughConfigFile{grokConfigFile(root, "second = 2\n")})
	require.NoError(t, err)
	content, err := os.ReadFile(file.Path)
	require.NoError(t, err)
	require.Equal(t, "second = 2\n", string(content))

	mgr.cleanupPassthroughMCPConfig(execution)
	require.NoDirExists(t, filepath.Join(root, ".grok"), "kandev created the directory, so it removes it")
}

// @covers AC-AGENTS-GROK-003.2
func TestGrokPassthroughRefusesExistingTargets(t *testing.T) {
	outside := t.TempDir()
	for name, prepare := range map[string]func(t *testing.T, root string){
		"user config": func(t *testing.T, root string) {
			require.NoError(t, os.MkdirAll(filepath.Join(root, ".grok"), 0o700))
			require.NoError(t, os.WriteFile(filepath.Join(root, ".grok", "config.toml"), []byte("user = 1\n"), 0o600))
		},
		"identical user config": func(t *testing.T, root string) {
			require.NoError(t, os.MkdirAll(filepath.Join(root, ".grok"), 0o700))
			require.NoError(t, os.WriteFile(filepath.Join(root, ".grok", "config.toml"), []byte("kandev = 1\n"), 0o600))
		},
		"linked directory": func(t *testing.T, root string) {
			require.NoError(t, os.Symlink(outside, filepath.Join(root, ".grok")))
		},
		"linked file": func(t *testing.T, root string) {
			require.NoError(t, os.MkdirAll(filepath.Join(root, ".grok"), 0o700))
			require.NoError(t, os.Symlink(filepath.Join(outside, "target"), filepath.Join(root, ".grok", "config.toml")))
		},
	} {
		t.Run(name, func(t *testing.T) {
			mgr, root := newTestManager(t), grokWorkspace(t)
			prepare(t, root)
			before, _ := os.ReadFile(filepath.Join(root, ".grok", "config.toml"))
			execution := &AgentExecution{ID: "exec-1", WorkspacePath: root}

			_, err := mgr.writePassthroughMCPFiles(context.Background(), execution,
				[]mcpconfig.PassthroughConfigFile{grokConfigFile(root, "kandev = 1\n")})

			require.ErrorContains(t, err, "use chat")
			mgr.cleanupPassthroughMCPConfig(execution)
			after, _ := os.ReadFile(filepath.Join(root, ".grok", "config.toml"))
			require.Equal(t, before, after)
			require.NoFileExists(t, filepath.Join(outside, "config.toml"))
			require.NoFileExists(t, filepath.Join(outside, "target"))
		})
	}
}

// @covers AC-AGENTS-GROK-003.2
func TestGrokPassthroughCleanupPreservesReplacements(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("exclusive passthrough configuration is not offered on Windows")
	}
	for name, replace := range map[string]func(t *testing.T, path string){
		"edited": func(t *testing.T, path string) {
			require.NoError(t, os.WriteFile(path, []byte("user = 1\n"), 0o600))
		},
		"replaced with equal content": func(t *testing.T, path string) {
			require.NoError(t, os.WriteFile(path+".next", []byte("kandev = 1\n"), 0o600))
			require.NoError(t, os.Rename(path+".next", path))
		},
	} {
		t.Run(name, func(t *testing.T) {
			mgr, root := newTestManager(t), grokWorkspace(t)
			execution := &AgentExecution{ID: "exec-1", WorkspacePath: root}
			file := grokConfigFile(root, "kandev = 1\n")
			_, err := mgr.writePassthroughMCPFiles(context.Background(), execution, []mcpconfig.PassthroughConfigFile{file})
			require.NoError(t, err)

			replace(t, file.Path)
			_, err = mgr.writePassthroughMCPFiles(context.Background(), execution, []mcpconfig.PassthroughConfigFile{file})
			require.ErrorContains(t, err, "use chat")
			mgr.cleanupPassthroughMCPConfig(execution)

			require.FileExists(t, file.Path)
		})
	}
}

// @covers AC-AGENTS-GROK-003.2
func TestGrokPassthroughRequiresIsolatedWorktree(t *testing.T) {
	for name, tc := range map[string]struct {
		change  func(*testing.T, *Manager, *AgentExecution, *worktree.Worktree)
		wantErr bool
	}{
		"verified": {change: func(*testing.T, *Manager, *AgentExecution, *worktree.Worktree) {}},
		"remote runtime": {wantErr: true, change: func(_ *testing.T, _ *Manager, e *AgentExecution, _ *worktree.Worktree) {
			e.RuntimeName = agentruntime.RuntimeSSH
		}},
		"no worktree record": {wantErr: true, change: func(_ *testing.T, _ *Manager, e *AgentExecution, _ *worktree.Worktree) {
			e.deleteMetadataValues(MetadataKeyWorktreeID)
		}},
		"shared with another task": {wantErr: true, change: func(_ *testing.T, _ *Manager, _ *AgentExecution, w *worktree.Worktree) {
			w.TaskID = "parent-task"
		}},
		"workspace is not the worktree": {wantErr: true, change: func(t *testing.T, _ *Manager, e *AgentExecution, _ *worktree.Worktree) {
			e.WorkspacePath = filepath.Dir(e.WorkspacePath)
		}},
		"another agent in the worktree": {wantErr: true, change: func(t *testing.T, m *Manager, e *AgentExecution, _ *worktree.Worktree) {
			require.NoError(t, m.executionStore.Add(&AgentExecution{
				ID: "exec-2", SessionID: "session-2", TaskID: e.TaskID, WorkspacePath: e.WorkspacePath, AgentCommand: "grok",
			}))
		}},
		"sibling workspace viewer": {change: func(t *testing.T, m *Manager, e *AgentExecution, _ *worktree.Worktree) {
			require.NoError(t, m.executionStore.Add(&AgentExecution{
				ID: "exec-2", SessionID: "session-2", TaskID: e.TaskID, WorkspacePath: e.WorkspacePath,
			}))
		}},
	} {
		t.Run(name, func(t *testing.T) {
			mgr, root := newTestManager(t), grokWorkspace(t)
			store := newInMemoryWorktreeStore()
			worktrees, err := worktree.NewManager(worktree.Config{TasksBasePath: t.TempDir()}, store, newTestLogger())
			require.NoError(t, err)
			mgr.SetWorktreeManager(worktrees)
			record := &worktree.Worktree{ID: "worktree-1", TaskID: "task-1", Path: root, Status: worktree.StatusActive}
			require.NoError(t, store.CreateWorktree(context.Background(), record))
			execution := &AgentExecution{
				ID: "exec-1", SessionID: "session-1", TaskID: "task-1", WorkspacePath: root,
				RuntimeName: agentruntime.RuntimeStandalone,
			}
			execution.setMetadataValue(MetadataKeyWorktreeID, record.ID)
			tc.change(t, mgr, execution, record)

			got, err := mgr.isolatedWorktreeRoot(context.Background(), execution)

			// Windows never offers an exclusive worktree.
			if tc.wantErr || runtime.GOOS == "windows" {
				require.ErrorContains(t, err, "use chat")
				require.Empty(t, got)
				return
			}
			require.NoError(t, err)
			require.Equal(t, root, got)
		})
	}
}

// @covers AC-AGENTS-GROK-003.2
func TestGrokTerminalCommandAndChatFlags(t *testing.T) {
	grok := agents.NewGrokACP()
	passthrough := grok.PassthroughConfig()
	require.True(t, passthrough.Supported)

	args := grok.BuildPassthroughCommand(agents.PassthroughOptions{
		Model: "grok-4.7", Prompt: "- fix the bug",
		PermissionValues: map[string]bool{agents.PermissionKeyAutoApprove: true},
	}).Args()
	require.Equal(t, []string{"grok", "--model", "grok-4.7", "--", "- fix the bug"}, args)

	flags := []string{"--always-approve", "--debug"}
	require.Equal(t, []string{"grok", "--always-approve", "--debug", "--continue"},
		grok.BuildPassthroughCommand(agents.PassthroughOptions{Resume: true, CLIFlagTokens: flags}).Args())
	require.Equal(t, []string{"grok", "--no-auto-update", "agent", "stdio", "--debug"},
		NewCommandBuilder().BuildCommandArgs(grok, agents.CommandOptions{AutoApprove: true, CLIFlagTokens: flags}),
		"the terminal-only approval flag never reaches chat")
	require.NotContains(t, grok.InferenceConfig().Command.Args(), "--always-approve")

	setting := grok.PermissionSettings()[agents.PermissionKeyGrokAlwaysApprove]
	require.True(t, setting.PassthroughOnly)
	require.False(t, setting.Default)
	require.NotEmpty(t, setting.ACPEquivalent)
}

// @covers AC-AGENTS-GROK-003.2
func TestGrokPassthroughFailedStartReleasesConfig(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("exclusive passthrough configuration is not offered on Windows")
	}
	// A CLI that passes verification and then disappears fails the PTY spawn.
	bin := t.TempDir()
	script := "#!/bin/sh\n/bin/rm \"$0\"\nprintf '%s\\n' '{\"currentVersion\":\"2.0.25\",\"channel\":\"unified\"}'\n"
	require.NoError(t, os.WriteFile(filepath.Join(bin, "grok"), []byte(script), 0o700))
	t.Setenv("PATH", bin)

	mgr, execution, _ := newPassthroughMCPTestManager(t, "grok-acp")
	root := grokWorkspace(t)
	execution.WorkspacePath = root
	store := newInMemoryWorktreeStore()
	worktrees, err := worktree.NewManager(worktree.Config{TasksBasePath: t.TempDir()}, store, newTestLogger())
	require.NoError(t, err)
	mgr.SetWorktreeManager(worktrees)
	require.NoError(t, store.CreateWorktree(context.Background(), &worktree.Worktree{
		ID: "worktree-1", TaskID: execution.TaskID, Path: root, Status: worktree.StatusActive,
	}))
	execution.setMetadataValue(MetadataKeyWorktreeID, "worktree-1")
	log := newTestRegistryLogger()
	executors := NewExecutorRegistry(log)
	executors.Register(&runnerBackend{
		MockExecutor: MockExecutor{name: executor.NameStandalone},
		runner:       process.NewInteractiveRunner(nil, log, 1024),
	})
	mgr.executorRegistry = executors
	require.NoError(t, mgr.executionStore.Add(execution))

	err = mgr.startPassthroughSession(context.Background(), execution, nil)

	require.ErrorContains(t, err, "failed to start passthrough session")
	require.NoDirExists(t, filepath.Join(root, ".grok"), "a failed launch leaves no session config")
}
