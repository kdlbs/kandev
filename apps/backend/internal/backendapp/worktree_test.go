package backendapp

import (
	"context"
	"os"
	"os/exec"
	"testing"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/task/models"
)

func TestBootMessageAdapterResumedMessageDoesNotLeaveActiveTurn(t *testing.T) {
	harness := newBootStateTestHarness(t)
	ctx := context.Background()

	if err := harness.taskRepo.CreateWorkspace(ctx, &models.Workspace{
		ID:   "workspace-1",
		Name: "Workspace",
	}); err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	if err := harness.taskRepo.CreateTask(ctx, &models.Task{
		ID:          "task-1",
		WorkspaceID: "workspace-1",
		Title:       "Task",
		Priority:    "medium",
	}); err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	if err := harness.taskRepo.CreateTaskSession(ctx, &models.TaskSession{
		ID:     "session-1",
		TaskID: "task-1",
		State:  models.TaskSessionStateWaitingForInput,
	}); err != nil {
		t.Fatalf("CreateTaskSession: %v", err)
	}

	message, err := (&bootMsgAdapter{svc: harness.taskSvc}).CreateMessage(
		ctx,
		&lifecycle.BootMessageRequest{
			TaskSessionID: "session-1",
			TaskID:        "task-1",
			AuthorType:    "agent",
			Type:          "script_execution",
			Metadata: map[string]interface{}{
				"script_type": "agent_boot",
				"is_resuming": true,
			},
		},
	)
	if err != nil {
		t.Fatalf("CreateMessage: %v", err)
	}
	if message == nil {
		t.Fatal("CreateMessage returned nil")
	}

	activeTurn, err := harness.taskSvc.GetActiveTurn(ctx, "session-1")
	if err != nil {
		t.Fatalf("GetActiveTurn: %v", err)
	}
	if activeTurn != nil {
		t.Fatalf("active turn = %q, want none", activeTurn.ID)
	}

	turn, err := harness.taskSvc.GetTurn(ctx, message.TurnID)
	if err != nil {
		t.Fatalf("GetTurn: %v", err)
	}
	if turn.CompletedAt == nil {
		t.Fatalf("resume message turn %q is not completed", turn.ID)
	}
}

func TestBootMessageAdapterFreshStartupTurn(t *testing.T) {
	for _, withPrompt := range []bool{false, true} {
		name := "blank"
		if withPrompt {
			name = "with_prompt"
		}
		t.Run(name, func(t *testing.T) {
			harness := newBootStateTestHarness(t)
			ctx := context.Background()
			if err := harness.taskRepo.CreateWorkspace(ctx, &models.Workspace{
				ID:   "workspace-1",
				Name: "Workspace",
			}); err != nil {
				t.Fatalf("CreateWorkspace: %v", err)
			}
			if err := harness.taskRepo.CreateTask(ctx, &models.Task{
				ID:          "task-1",
				WorkspaceID: "workspace-1",
				Title:       "Task",
				Priority:    "medium",
			}); err != nil {
				t.Fatalf("CreateTask: %v", err)
			}
			if err := harness.taskRepo.CreateTaskSession(ctx, &models.TaskSession{
				ID:     "session-1",
				TaskID: "task-1",
				State:  models.TaskSessionStateWaitingForInput,
			}); err != nil {
				t.Fatalf("CreateTaskSession: %v", err)
			}

			var expectedTurn *models.Turn
			if withPrompt {
				var err error
				expectedTurn, err = harness.taskSvc.StartTurn(ctx, "session-1")
				if err != nil {
					t.Fatal(err)
				}
			}
			message, err := (&bootMsgAdapter{svc: harness.taskSvc}).CreateMessage(ctx, &lifecycle.BootMessageRequest{
				TaskSessionID: "session-1", TaskID: "task-1", AuthorType: "agent", Type: "script_execution",
				Metadata: map[string]interface{}{"script_type": "agent_boot", "is_resuming": false},
			})
			if err != nil {
				t.Fatal(err)
			}
			active, err := harness.taskSvc.GetActiveTurn(ctx, "session-1")
			if err != nil {
				t.Fatal(err)
			}
			turn, err := harness.taskSvc.GetTurn(ctx, message.TurnID)
			if err != nil {
				t.Fatal(err)
			}
			if withPrompt {
				if active == nil || active.ID != expectedTurn.ID || turn.ID != expectedTurn.ID {
					t.Fatalf("prompt turn replaced: active=%+v, boot=%+v, expected=%+v", active, turn, expectedTurn)
				}
				return
			}
			if active != nil {
				t.Fatalf("blank startup created active turn %q", active.ID)
			}
			if turn.CompletedAt == nil || turn.Metadata[models.TurnMetaKeyLifecycleOnly] != true {
				t.Fatalf("blank boot diagnostic must use completed lifecycle turn: %+v", turn)
			}
		})
	}
}

// TestDetectBranchRemote_ReturnsConfiguredUpstream covers the happy path: a
// branch with an explicit `branch.<name>.remote` config returns that remote
// (covers fork-workflow repos whose primary remote is named "upstream",
// "github", etc., where hard-coding "origin" would push to the wrong place).
func TestDetectBranchRemote_ReturnsConfiguredUpstream(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	dir := t.TempDir()
	mustGit(t, dir, "init", "--quiet")
	mustGit(t, dir, "commit", "--allow-empty", "-m", "init")
	mustGit(t, dir, "checkout", "-b", "feature")
	// Mimic what `git push --set-upstream <remote> <branch>` would write.
	mustGit(t, dir, "config", "branch.feature.remote", "upstream")

	if got := detectBranchRemote(context.Background(), dir, "feature"); got != "upstream" {
		t.Errorf("got %q, want upstream", got)
	}
}

func TestDetectBranchRemote_NoUpstreamFallsBackToOrigin(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	dir := t.TempDir()
	mustGit(t, dir, "init", "--quiet")
	mustGit(t, dir, "commit", "--allow-empty", "-m", "init")
	mustGit(t, dir, "checkout", "-b", "feature")
	// No branch.feature.remote config — git config returns non-zero.

	if got := detectBranchRemote(context.Background(), dir, "feature"); got != defaultGitRemote {
		t.Errorf("got %q, want %s", got, defaultGitRemote)
	}
}

func TestDetectBranchRemote_NonGitDirFallsBackToOrigin(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	// `git config` in a non-git dir errors out, so detectBranchRemote
	// should fall back to the default remote rather than propagate the error.
	if got := detectBranchRemote(context.Background(), t.TempDir(), "feature"); got != defaultGitRemote {
		t.Errorf("got %q, want %s", got, defaultGitRemote)
	}
}

// newPushWorktree returns a clone on branch "feature" with the given number of
// commits its remote lacks, and the path of that remote.
func newPushWorktree(t *testing.T, commits int) (string, string) {
	t.Helper()
	remote, dir := t.TempDir(), t.TempDir()
	mustGit(t, remote, "init", "--quiet", "--bare")
	mustGit(t, dir, "init", "--quiet")
	mustGit(t, dir, "commit", "--allow-empty", "-m", "init")
	mustGit(t, dir, "remote", "add", "origin", remote)
	mustGit(t, dir, "push", "--quiet", "origin", "HEAD:refs/heads/main")
	mustGit(t, dir, "checkout", "--quiet", "-b", "feature")
	for range commits {
		mustGit(t, dir, "commit", "--allow-empty", "-m", "work")
	}
	return dir, remote
}

func remoteHasBranch(t *testing.T, remote, branch string) bool {
	t.Helper()
	return exec.Command("git", "-C", remote, "rev-parse", "--verify", "--quiet", "refs/heads/"+branch).Run() == nil
}

func pushEnvironment(dirs ...string) *models.TaskEnvironment {
	env := &models.TaskEnvironment{ID: "env-1"}
	for _, dir := range dirs {
		env.Repos = append(env.Repos, &models.TaskEnvironmentRepo{WorktreePath: dir, WorktreeBranch: "feature"})
	}
	return env
}

func TestPushEnvironmentBranchPushesEveryWorktreeWithCommits(t *testing.T) {
	unchanged, unchangedRemote := newPushWorktree(t, 0)
	first, firstRemote := newPushWorktree(t, 1)
	second, secondRemote := newPushWorktree(t, 2)

	err := (&environmentDestroyerAdapter{}).PushEnvironmentBranch(context.Background(), pushEnvironment(unchanged, first, second))
	if err != nil {
		t.Fatalf("PushEnvironmentBranch: %v", err)
	}
	if !remoteHasBranch(t, firstRemote, "feature") || !remoteHasBranch(t, secondRemote, "feature") {
		t.Fatal("a worktree with commits was not pushed")
	}
	if remoteHasBranch(t, unchangedRemote, "feature") {
		t.Fatal("a worktree without commits created a remote branch")
	}
}

func TestPushEnvironmentBranchFailsWhenAnyWorktreeCannotBePushed(t *testing.T) {
	pushed, _ := newPushWorktree(t, 1)
	broken, brokenRemote := newPushWorktree(t, 1)
	if err := os.RemoveAll(brokenRemote); err != nil {
		t.Fatal(err)
	}

	if err := (&environmentDestroyerAdapter{}).PushEnvironmentBranch(context.Background(), pushEnvironment(pushed, broken)); err == nil {
		t.Fatal("push succeeded; want the sibling's failure reported")
	}
	if err := (&environmentDestroyerAdapter{}).PushEnvironmentBranch(context.Background(), pushEnvironment()); err == nil {
		t.Fatal("push succeeded without a worktree")
	}
}

// mustGit runs `git -C dir <args...>` and fails the test on non-zero exit.
func mustGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	full := append([]string{"-C", dir}, args...)
	cmd := exec.Command("git", full...)
	// Start from the parent environment so git keeps HOME/PATH/etc., then:
	//   - disable system config (/etc/gitconfig) to prevent host policy from
	//     interfering with the test
	//   - set an identity inline so `git commit` works on CI runners that
	//     have no user.email/user.name configured. Both AUTHOR and COMMITTER
	//     are needed — git fails fast if either is missing.
	cmd.Env = append(os.Environ(),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=test",
		"GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=test",
		"GIT_COMMITTER_EMAIL=test@example.com",
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}
