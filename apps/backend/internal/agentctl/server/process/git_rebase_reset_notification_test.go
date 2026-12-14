package process

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/server/config"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
)

// A successful rebase rewrites HEAD. The workspace stream must publish the
// reset immediately so commits and cumulative-diff readers refresh without
// waiting for a later poll tick.
func TestRebaseNotifiesHistoryRewrite(t *testing.T) {
	dir := initUnstageOperatorRepo(t)
	writeFile(t, dir, "base.txt", "base\n")
	runGit(t, dir, "add", "base.txt")
	runGit(t, dir, "commit", "-m", "base")

	runGit(t, dir, "checkout", "-b", "feature")
	writeFile(t, dir, "feature.txt", "feature\n")
	runGit(t, dir, "add", "feature.txt")
	runGit(t, dir, "commit", "-m", "feature")

	runGit(t, dir, "checkout", "main")
	writeFile(t, dir, "main.txt", "main\n")
	runGit(t, dir, "add", "main.txt")
	runGit(t, dir, "commit", "-m", "main after merge")
	runGit(t, dir, "checkout", "feature")

	previousHead := strings.TrimSpace(runGit(t, dir, "rev-parse", "HEAD"))
	tracker := NewWorkspaceTracker(dir, newTestLogger(t))
	subscriber := tracker.SubscribeWorkspaceStream()
	t.Cleanup(func() {
		tracker.UnsubscribeWorkspaceStream(subscriber)
		tracker.Stop()
	})
	operator := NewGitOperator(dir, newTestLogger(t), tracker)

	result, err := operator.Rebase(context.Background(), "main")
	require.NoError(t, err)
	require.NotNil(t, result)
	require.True(t, result.Success, "rebase output: %s %s", result.Error, result.Output)

	currentHead := strings.TrimSpace(runGit(t, dir, "rev-parse", "HEAD"))
	require.NotEqual(t, previousHead, currentHead)

	deadline := time.After(5 * time.Second)
	for {
		select {
		case event := <-subscriber:
			if event.GitReset == nil {
				continue
			}
			require.Equal(t, previousHead, event.GitReset.PreviousHead)
			require.Equal(t, currentHead, event.GitReset.CurrentHead)
			return
		case <-deadline:
			t.Fatal("missing git reset notification after rebase")
		}
	}
}

func TestRebaseDoesNotNotifyWhenHeadDoesNotChange(t *testing.T) {
	dir := initUnstageOperatorRepo(t)
	writeFile(t, dir, "base.txt", "base\n")
	runGit(t, dir, "add", "base.txt")
	runGit(t, dir, "commit", "-m", "base")
	runGit(t, dir, "checkout", "-b", "feature")
	previousHead := strings.TrimSpace(runGit(t, dir, "rev-parse", "HEAD"))

	tracker := NewWorkspaceTracker(dir, newTestLogger(t))
	subscriber := tracker.SubscribeWorkspaceStream()
	t.Cleanup(func() {
		tracker.UnsubscribeWorkspaceStream(subscriber)
		tracker.Stop()
	})
	operator := NewGitOperator(dir, newTestLogger(t), tracker)

	result, err := operator.Rebase(context.Background(), "main")
	require.NoError(t, err)
	require.NotNil(t, result)
	require.True(t, result.Success, "rebase output: %s %s", result.Error, result.Output)
	require.Equal(t, previousHead, strings.TrimSpace(runGit(t, dir, "rev-parse", "HEAD")))

	// This tracker has no polling loop. Rebase returns after synchronous reset
	// publication and the deferred status refresh, so no reset is the final state.
	for {
		select {
		case event := <-subscriber:
			require.Nil(t, event.GitReset, "no-op rebase must not publish a reset")
		default:
			return
		}
	}
}

func TestRebaseResetNotificationSurvivesRequestCancellation(t *testing.T) {
	dir := initUnstageOperatorRepo(t)
	writeFile(t, dir, "base.txt", "base\n")
	runGit(t, dir, "add", "base.txt")
	runGit(t, dir, "commit", "-m", "base")
	runGit(t, dir, "checkout", "-b", "feature")
	writeFile(t, dir, "feature.txt", "feature\n")
	runGit(t, dir, "add", "feature.txt")
	runGit(t, dir, "commit", "-m", "feature")
	runGit(t, dir, "checkout", "main")
	writeFile(t, dir, "main.txt", "main\n")
	runGit(t, dir, "add", "main.txt")
	runGit(t, dir, "commit", "-m", "main after merge")
	runGit(t, dir, "checkout", "feature")
	previousHead := strings.TrimSpace(runGit(t, dir, "rev-parse", "HEAD"))
	runGit(t, dir, "rebase", "main")
	currentHead := strings.TrimSpace(runGit(t, dir, "rev-parse", "HEAD"))
	require.NotEqual(t, previousHead, currentHead)

	tracker := NewWorkspaceTracker(dir, newTestLogger(t))
	subscriber := tracker.SubscribeWorkspaceStream()
	t.Cleanup(func() {
		tracker.UnsubscribeWorkspaceStream(subscriber)
		tracker.Stop()
	})
	operator := NewGitOperator(dir, newTestLogger(t), tracker)
	requestCtx, cancel := context.WithCancel(context.Background())
	cancel()

	operator.notifyRebaseReset(requestCtx, previousHead)
	deadline := time.After(5 * time.Second)
	for {
		select {
		case event := <-subscriber:
			if event.GitReset == nil {
				continue
			}
			require.Equal(t, previousHead, event.GitReset.PreviousHead)
			require.Equal(t, currentHead, event.GitReset.CurrentHead)
			return
		case <-deadline:
			t.Fatal("missing git reset notification after request cancellation")
		}
	}
}

func TestGitResetNotificationWaitsForWorkspaceTrackerHandoff(t *testing.T) {
	dir, cleanup := setupTestRepo(t)
	defer cleanup()
	manager := newRestartManager(t, &config.InstanceConfig{WorkDir: dir})
	oldTracker := manager.GetWorkspaceTracker()
	subscriber := manager.SubscribeWorkspaceStream()
	t.Cleanup(func() { manager.UnsubscribeWorkspaceStream(subscriber) })
	operator := manager.GitOperator()
	newTracker := NewWorkspaceTracker(dir, newTestLogger(t))

	graphPublished := make(chan struct{})
	continueHandoff := make(chan struct{})
	handoffDone := make(chan struct{})
	var releaseOnce sync.Once
	releaseHandoff := func() { releaseOnce.Do(func() { close(continueHandoff) }) }
	manager.workspaceGraphAfterPublish = func() {
		close(graphPublished)
		<-continueHandoff
	}
	go func() {
		manager.installWorkspaceTrackerGraph(newTracker, nil, dir, nil, []*WorkspaceTracker{newTracker}, oldTracker, nil)
		close(handoffDone)
	}()
	t.Cleanup(func() {
		releaseHandoff()
		<-handoffDone
	})
	<-graphPublished

	reset := &streams.GitResetNotification{
		Timestamp:    time.Now().UTC(),
		PreviousHead: "previous",
		CurrentHead:  "current",
	}
	notificationDone := make(chan struct{})
	go func() {
		operator.notifyGitReset(reset)
		close(notificationDone)
	}()
	select {
	case <-notificationDone:
		t.Fatal("reset notification completed before the new tracker had the subscriber")
	case <-time.After(time.Second):
	}

	releaseHandoff()
	<-handoffDone
	<-notificationDone
	deadline := time.After(5 * time.Second)
	for {
		select {
		case event := <-subscriber:
			if event.GitReset == nil {
				continue
			}
			require.Equal(t, "previous", event.GitReset.PreviousHead)
			require.Equal(t, "current", event.GitReset.CurrentHead)
			return
		case <-deadline:
			t.Fatal("reset notification was lost during workspace tracker handoff")
		}
	}
}
