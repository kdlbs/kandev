package backendapp

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/common/constants"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/common/subproc"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/task/models"
	taskservice "github.com/kandev/kandev/internal/task/service"
	"github.com/kandev/kandev/internal/worktree"
)

// taskServiceAdapter adapts the task service to the worktree.TaskService interface.
type taskServiceAdapter struct {
	svc *taskservice.Service
}

// CreateMessage binds a trusted worktree script message to a turn without
// opening a conversational turn. The non-creating lookup keeps this path from
// reacquiring the task mutation gate that workspace attachment already holds.
func (a *taskServiceAdapter) CreateMessage(ctx context.Context, req *worktree.CreateMessageRequest) (*models.Message, error) {
	turnID := req.TurnID
	completedTurn := false
	if turnID == "" {
		active, err := a.svc.GetActiveTurn(ctx, req.TaskSessionID)
		if err != nil {
			return nil, err
		}
		completedTurn = active == nil
		if active != nil {
			turnID = active.ID
		}
	}
	// Convert worktree.CreateMessageRequest to taskservice.CreateMessageRequest
	return a.svc.CreateMessage(ctx, &taskservice.CreateMessageRequest{
		TaskSessionID: req.TaskSessionID,
		TaskID:        req.TaskID,
		TurnID:        turnID,
		CompletedTurn: completedTurn,
		Content:       req.Content,
		AuthorType:    req.AuthorType,
		AuthorID:      req.AuthorID,
		RequestsInput: req.RequestsInput,
		Type:          req.Type,
		Metadata:      req.Metadata,
	})
}

func (a *taskServiceAdapter) UpdateMessage(ctx context.Context, message *models.Message) error {
	return a.svc.UpdateMessage(ctx, message)
}

// bootMsgAdapter adapts the task service to the lifecycle.BootMessageService interface.
type bootMsgAdapter struct {
	svc *taskservice.Service
}

func (a *bootMsgAdapter) CreateMessage(ctx context.Context, req *lifecycle.BootMessageRequest) (*models.Message, error) {
	isResuming, _ := req.Metadata["is_resuming"].(bool)
	completedTurn := isResuming
	turnID := ""
	if !isResuming {
		active, err := a.svc.GetActiveTurn(ctx, req.TaskSessionID)
		if err != nil {
			return nil, err
		}
		completedTurn = active == nil
		if active != nil {
			turnID = active.ID
		}
	}
	return a.svc.CreateMessage(ctx, &taskservice.CreateMessageRequest{
		TaskSessionID: req.TaskSessionID,
		TaskID:        req.TaskID,
		CompletedTurn: completedTurn,
		TurnID:        turnID,
		Content:       req.Content,
		AuthorType:    req.AuthorType,
		Type:          req.Type,
		Metadata:      req.Metadata,
	})
}

func (a *bootMsgAdapter) UpdateMessage(ctx context.Context, message *models.Message) error {
	return a.svc.UpdateMessage(ctx, message)
}

func provideWorktreeManager(dbPool *db.Pool, cfg *config.Config, log *logger.Logger, lifecycleMgr *lifecycle.Manager, taskSvc *taskservice.Service) (*worktree.Manager, func() error, error) {
	manager, cleanup, err := worktree.Provide(dbPool.Writer(), dbPool.Reader(), cfg, log)
	if err != nil {
		return nil, nil, err
	}
	if lifecycleMgr != nil {
		lifecycleMgr.SetWorktreeManager(manager)
		lifecycleMgr.SetBootMessageService(&bootMsgAdapter{svc: taskSvc})
	}
	manager.SetRecoveryProgressReporter(taskSvc)
	taskSvc.SetWorktreeCleanup(manager)
	if lifecycleMgr != nil {
		taskSvc.SetEnvironmentDestroyer(&environmentDestroyerAdapter{
			lifecycle: lifecycleMgr,
			worktrees: manager,
			containers: &containerOpsDispatch{
				local:     &lifecycleContainerOps{lifecycle: lifecycleMgr},
				remote:    runtime.NewRemoteDockerContainers(log),
				executors: taskSvc,
			},
		})
	}

	// Wire script message handler with adapters
	taskSvcAdapter := &taskServiceAdapter{svc: taskSvc}

	scriptHandler := worktree.NewDefaultScriptMessageHandler(
		log,
		taskSvcAdapter,
		constants.SetupScriptTimeout,
	)
	repoAdapter := worktree.NewRepositoryAdapter(taskSvc)

	manager.SetScriptMessageHandler(scriptHandler)
	manager.SetRepositoryProvider(repoAdapter)

	return manager, cleanup, nil
}

// environmentDestroyerAdapter implements taskservice.EnvironmentDestroyer by
// delegating to the lifecycle Manager (for containers/sandboxes) and the worktree
// Manager (for worktrees). Branch is preserved on worktree removal so unpushed
// work is never silently dropped.
type environmentDestroyerAdapter struct {
	lifecycle  *lifecycle.Manager
	worktrees  *worktree.Manager
	containers *containerOpsDispatch
}

func (a *environmentDestroyerAdapter) DestroyKubernetesEnvironment(ctx context.Context, env *models.TaskEnvironment) error {
	return a.lifecycle.DestroyKubernetesEnvironment(ctx, env)
}

func (a *environmentDestroyerAdapter) ResetKubernetesSandbox(ctx context.Context, env *models.TaskEnvironment) error {
	return a.lifecycle.ResetKubernetesSandbox(ctx, env)
}

func (a *environmentDestroyerAdapter) DestroyPluginExecutorEnvironment(ctx context.Context, env *models.TaskEnvironment) error {
	return a.lifecycle.DestroyPluginExecutorEnvironment(ctx, env)
}

func (a *environmentDestroyerAdapter) GetPluginExecutorEnvironmentStatus(ctx context.Context, record *models.ExecutorRunning) (*models.PluginExecutorEnvironmentStatus, error) {
	return a.lifecycle.GetPluginExecutorEnvironmentStatus(ctx, record)
}

func (a *environmentDestroyerAdapter) DestroyContainer(ctx context.Context, env *models.TaskEnvironment) error {
	return a.containers.DestroyContainer(ctx, env)
}

func (a *environmentDestroyerAdapter) DestroySandbox(ctx context.Context, sandboxID, executionID string) error {
	return a.lifecycle.DestroySandbox(ctx, sandboxID, executionID)
}

func (a *environmentDestroyerAdapter) DestroyWorktree(ctx context.Context, worktreeID string) error {
	receipt, err := a.worktrees.RemoveByIDWithReceipt(ctx, worktreeID)
	if err != nil {
		return err
	}
	if receipt.RetainedReasons[worktree.RetainedActiveReference] > 0 {
		return fmt.Errorf("worktree %s is still referenced by another task", worktreeID)
	}
	return nil
}

func (a *environmentDestroyerAdapter) GetContainerLiveStatus(
	ctx context.Context,
	env *models.TaskEnvironment,
) (*taskservice.ContainerLiveStatus, error) {
	return a.containers.GetContainerLiveStatus(ctx, env)
}

// lifecycleContainerOps adapts the lifecycle Manager to the dispatch's local
// container surface, translating the runtime status type here so the dispatch
// itself does not depend on the runtime tier.
type lifecycleContainerOps struct {
	lifecycle *lifecycle.Manager
}

func (o *lifecycleContainerOps) DestroyContainer(ctx context.Context, containerID string) error {
	return o.lifecycle.DestroyContainer(ctx, containerID)
}

func (o *lifecycleContainerOps) GetContainerLiveStatus(
	ctx context.Context,
	containerID string,
) (*taskservice.ContainerLiveStatus, error) {
	live, err := o.lifecycle.GetContainerLiveStatus(ctx, containerID)
	if err != nil || live == nil {
		return nil, err
	}
	out := &taskservice.ContainerLiveStatus{
		ContainerID: live.ContainerID,
		State:       live.State,
		Status:      live.Status,
		ExitCode:    live.ExitCode,
		Health:      live.Health,
		Missing:     live.Missing,
	}
	if live.StartedAt != nil {
		out.StartedAt = live.StartedAt.Format(time.RFC3339)
	}
	if live.FinishedAt != nil {
		out.FinishedAt = live.FinishedAt.Format(time.RFC3339)
	}
	return out, nil
}

// pushBranchTimeout caps how long we'll wait for `git push` before treating
// the call as hung. Reset is invoked from the request thread; without a bound
// a stalled remote (auth prompt, packet loss, slow proxy) would block the
// entire HTTP handler indefinitely.
const pushBranchTimeout = 30 * time.Second

// PushEnvironmentBranch pushes the branch of every worktree in the environment
// that has commits its remote lacks. It stops at the first failure, so the
// caller never tears down a worktree whose push did not succeed.
func (a *environmentDestroyerAdapter) PushEnvironmentBranch(ctx context.Context, env *models.TaskEnvironment) error {
	found := false
	for _, repo := range env.Repos {
		if repo == nil || repo.WorktreePath == "" {
			continue
		}
		found = true
		if !worktreeHasUnpushedCommits(ctx, repo.WorktreePath, repo.WorktreeBranch) {
			continue
		}
		if err := pushWorktreeBranch(ctx, repo.WorktreePath, repo.WorktreeBranch); err != nil {
			return err
		}
	}
	if !found {
		// Container/sandbox workspaces would require an active agentctl client,
		// which is not wired; the user has to push manually.
		return fmt.Errorf("push-before-reset is not supported for this environment type; please push manually first")
	}
	return nil
}

// worktreeHasUnpushedCommits reports whether the branch has commits its upstream
// lacks or, without an upstream, commits on no remote. When git cannot tell, it
// returns true so the push itself decides.
func worktreeHasUnpushedCommits(ctx context.Context, worktreePath, branch string) bool {
	ref := branch
	if ref == "" {
		ref = "HEAD"
	}
	for _, exclude := range [][]string{{"^" + branch + "@{upstream}"}, {"--not", "--remotes"}} {
		args := append([]string{"rev-list", "--count", ref}, exclude...)
		out, runErr, execCtxErr := subproc.RunGitOutputAfterAcquire(ctx, subproc.GitInteractive, pushBranchTimeout, func(execCtx context.Context) *exec.Cmd {
			cmd := subproc.NewGitCommand(execCtx, args...)
			cmd.Dir = worktreePath
			return cmd
		})
		if runErr == nil && execCtxErr == nil {
			return strings.TrimSpace(string(out)) != "0"
		}
	}
	return true
}

func pushWorktreeBranch(ctx context.Context, worktreePath, branch string) error {
	var args []string
	if branch == "" {
		args = []string{"push"}
	} else {
		// Prefer the branch's configured upstream remote so this works for
		// repos whose primary remote isn't called "origin" (e.g. fork
		// workflows with "upstream"/"github"). Fall back to "origin" only
		// when no upstream is set, matching the historical behaviour.
		remote := detectBranchRemote(ctx, worktreePath, branch)
		args = []string{"push", remote, branch}
	}
	out, runErr, execCtxErr := subproc.RunGitCombinedAfterAcquire(ctx, subproc.GitInteractive, pushBranchTimeout, func(execCtx context.Context) *exec.Cmd {
		cmd := subproc.NewGitCommand(execCtx, args...)
		cmd.Dir = worktreePath
		// Disable interactive credential prompts — without this, a missing
		// credential helper can hang waiting on stdin even with the timeout
		// above (signal delivery is gated behind the prompt read).
		cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
		return cmd
	})
	if runErr != nil || execCtxErr != nil {
		if errors.Is(execCtxErr, context.DeadlineExceeded) {
			return fmt.Errorf("git push timed out after %s in %s (branch %q); push manually and retry", pushBranchTimeout, worktreePath, branch)
		}
		if runErr == nil {
			runErr = execCtxErr
		}
		return fmt.Errorf("git push failed: %s: %w", strings.TrimSpace(string(out)), runErr)
	}
	return nil
}

// defaultGitRemote is the conventional default remote name. Used as the
// fallback when a branch has no configured upstream and at the comment level
// when describing historical hard-coded behaviour.
const defaultGitRemote = "origin"

// detectBranchRemote reads the configured upstream remote for `branch` from
// the worktree's git config. Falls back to defaultGitRemote when no upstream
// is set (matching the historical hard-coded behaviour).
func detectBranchRemote(ctx context.Context, dir, branch string) string {
	out, runErr, execCtxErr := subproc.RunGitOutputAfterAcquire(
		ctx,
		subproc.GitInteractive,
		pushBranchTimeout,
		func(execCtx context.Context) *exec.Cmd {
			cmd := subproc.NewGitCommand(execCtx, "config", "--get", "branch."+branch+".remote")
			cmd.Dir = dir
			return cmd
		},
	)
	if runErr != nil || execCtxErr != nil {
		return defaultGitRemote
	}
	remote := strings.TrimSpace(string(out))
	if remote == "" {
		return defaultGitRemote
	}
	return remote
}
