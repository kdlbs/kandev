package process

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

func TestRuntimeSeverityWorkspaceInactivityAndBrokenRepository(t *testing.T) {
	isolateTestGitEnv(t)
	core, observed := observer.New(zapcore.DebugLevel)
	log, err := logger.NewFromZap(zap.New(core))
	require.NoError(t, err)

	bare := t.TempDir()
	tracker := NewWorkspaceTrackerForRepo(bare, "", log)
	tracker.wg.Add(1)
	tracker.pollGitChanges(context.Background())
	tracker.wg.Wait()
	tracker.wg.Add(1)
	tracker.monitorLoop(context.Background())
	tracker.wg.Wait()
	manager := &Manager{logger: log}
	manager.discoverSubmoduleTrackers(context.Background(), tracker, nil, bare, 0)

	for _, message := range []string{
		"no valid git repository found, git polling not started",
		"no valid git repository found, file monitor not polling",
		"submodule discovery skipped for non-repository tracker",
	} {
		entries := observed.FilterMessage(message).All()
		require.Len(t, entries, 1, message)
		require.Equal(t, zapcore.DebugLevel, entries[0].Level, message)
	}

	child := filepath.Join(bare, "broken-child")
	require.NoError(t, os.Mkdir(child, 0700))
	writeFile(t, child, ".git", "gitdir: ../missing-git-dir\n")
	_, ok := manager.initializedSubmodulePath(bare, bare, "broken-child")
	require.False(t, ok)
	brokenLogs := observed.FilterMessage("submodule discovery could not resolve child Git index").All()
	require.Len(t, brokenLogs, 1)
	require.Equal(t, zapcore.WarnLevel, brokenLogs[0].Level)

	deadlineRepo := t.TempDir()
	runGit(t, deadlineRepo, "init", "--initial-branch=main")
	runGit(t, deadlineRepo, "config", "user.email", "test@example.com")
	runGit(t, deadlineRepo, "config", "user.name", "Runtime Severity")
	writeFile(t, deadlineRepo, "README.md", "tracked\n")
	runGit(t, deadlineRepo, "add", ".")
	runGit(t, deadlineRepo, "commit", "-m", "initial")
	deadlineTracker := NewWorkspaceTrackerForRepo(deadlineRepo, "deadline-repo", log)
	deadlineCtx, cancelDeadline := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancelDeadline()
	manager.discoverSubmoduleTrackers(deadlineCtx, deadlineTracker, nil, deadlineRepo, 0)
	deadlineEntries := observed.FilterMessage("could not discover submodules").All()
	require.Len(t, deadlineEntries, 1)
	require.Equal(t, zapcore.WarnLevel, deadlineEntries[0].Level)
	require.Equal(t, "deadline_exceeded", deadlineEntries[0].ContextMap()["error_class"])

	repo := t.TempDir()
	runGit(t, repo, "init", "--initial-branch=main")
	runGit(t, repo, "config", "user.email", "test@example.com")
	runGit(t, repo, "config", "user.name", "Runtime Severity")
	writeFile(t, repo, "README.md", "tracked\n")
	runGit(t, repo, "add", ".")
	runGit(t, repo, "commit", "-m", "initial")
	broken := NewWorkspaceTrackerForRepo(repo, "repo", log)
	require.NotEmpty(t, broken.gitIndexPath)
	require.NoError(t, os.RemoveAll(filepath.Join(repo, ".git")))

	failures := maxConsecutiveGitFailures - 1
	stop := broken.handleGitPollFailure(context.Background(), &failures, errors.New("status snapshot failed"))
	require.True(t, stop)
	entries := observed.FilterMessage("git not functional, stopping git polling").All()
	require.Len(t, entries, 1)
	require.Equal(t, zapcore.ErrorLevel, entries[0].Level)

	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	var monitorFailures int
	broken.monitorTick(cancelled, &workspaceState{}, &monitorFailures)
	cancelEntries := observed.FilterMessage("workspace monitor canceled; preserving tracker liveness").All()
	require.Len(t, cancelEntries, 1)
	require.Equal(t, zapcore.DebugLevel, cancelEntries[0].Level)
	require.Zero(t, monitorFailures)

	var canceledSnapshotFailures int
	stop = broken.handleGitPollFailure(context.Background(), &canceledSnapshotFailures, context.Canceled)
	require.False(t, stop)
	require.Zero(t, canceledSnapshotFailures)
	pollCancelEntries := observed.FilterMessage("git poll canceled; preserving tracker liveness").All()
	require.Len(t, pollCancelEntries, 1)
	require.Equal(t, zapcore.DebugLevel, pollCancelEntries[0].Level)
}

func TestRuntimeSeverityBrokenRepositorySubmoduleDiscoveryWarns(t *testing.T) {
	isolateTestGitEnv(t)
	core, observed := observer.New(zapcore.DebugLevel)
	log, err := logger.NewFromZap(zap.New(core))
	require.NoError(t, err)
	brokenMetadata := t.TempDir()
	missingGitDir := filepath.Join(brokenMetadata, "missing-git-dir")
	require.NoError(t, os.WriteFile(filepath.Join(brokenMetadata, ".git"), []byte("gitdir: "+missingGitDir+"\n"), 0o600))
	tracker := NewWorkspaceTrackerForRepo(brokenMetadata, "broken-metadata", log)
	require.Empty(t, tracker.gitIndexPath)
	manager := &Manager{logger: log}
	manager.discoverSubmoduleTrackers(context.Background(), tracker, nil, brokenMetadata, 0)
	entries := observed.FilterMessage("could not discover submodules").All()
	require.Len(t, entries, 1)
	require.Equal(t, zapcore.WarnLevel, entries[0].Level)
}

func TestRuntimeSeverityFileInventoryWithoutRepository(t *testing.T) {
	isolateTestGitEnv(t)
	inventory := func(t *testing.T, prepare func(dir string), afterStart func(dir string)) []observer.LoggedEntry {
		t.Helper()
		core, observed := observer.New(zapcore.DebugLevel)
		log, err := logger.NewFromZap(zap.New(core))
		require.NoError(t, err)
		dir := t.TempDir()
		prepare(dir)
		tracker := NewWorkspaceTrackerForRepo(dir, "", log)
		afterStart(dir)
		tracker.RefreshWorkspace(context.Background(), "startup_grace")
		return observed.FilterMessage("filesystem operation failed").FilterField(zap.String("operation", "stat")).All()
	}
	keep := func(string) {}

	require.Empty(t, inventory(t, keep, keep), "a directory without Git is not a failure")

	require.NotEmpty(t, inventory(t, func(dir string) {
		writeFile(t, dir, ".git", "gitdir: ../missing-git-dir\n")
	}, keep), "broken metadata must stay visible")

	require.NotEmpty(t, inventory(t, func(dir string) {
		runGit(t, dir, "init", "--initial-branch=main")
		runGit(t, dir, "config", "user.email", "test@example.com")
		runGit(t, dir, "config", "user.name", "Runtime Severity")
		writeFile(t, dir, "README.md", "tracked\n")
		runGit(t, dir, "add", ".")
	}, func(dir string) {
		require.NoError(t, os.RemoveAll(filepath.Join(dir, ".git")))
	}), "a repository that lost its metadata must stay visible")
}
