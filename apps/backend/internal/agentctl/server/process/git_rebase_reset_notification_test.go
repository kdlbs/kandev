package process

import (
	"context"
	"strings"
	"testing"
	"time"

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
