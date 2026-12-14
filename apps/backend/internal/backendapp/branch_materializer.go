package backendapp

import (
	"context"
	"fmt"
	"path/filepath"
	"time"

	"go.uber.org/zap"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/lifecycle"
	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	taskservice "github.com/kdlbs/kandev/apps/backend/internal/task/service"
	"github.com/kdlbs/kandev/apps/backend/internal/worktree"
)

// branchMaterializerRepo is the slim repo surface the mid-session worktree
// materializer needs. Defined as an interface so the wiring stays decoupled
// from the concrete sqlite repo.
type branchMaterializerRepo interface {
	GetTask(ctx context.Context, id string) (*models.Task, error)
	GetTaskRepository(ctx context.Context, id string) (*models.TaskRepository, error)
	ListTaskRepositories(ctx context.Context, taskID string) ([]*models.TaskRepository, error)
	GetRepository(ctx context.Context, id string) (*models.Repository, error)
	ListTaskSessions(ctx context.Context, taskID string) ([]*models.TaskSession, error)
	ListTaskEnvironmentRepos(ctx context.Context, envID string) ([]*models.TaskEnvironmentRepo, error)
	GetTaskEnvironment(ctx context.Context, id string) (*models.TaskEnvironment, error)
	GetTaskEnvironmentByTaskID(ctx context.Context, taskID string) (*models.TaskEnvironment, error)
	UpdateTaskEnvironment(ctx context.Context, env *models.TaskEnvironment) error
}

// agentctlRescanner is the lifecycle-tier surface the materializer uses to
// reach a running agentctl by session_id. The lifecycle manager owns the
// authenticated agentctl client; executors_running may carry endpoint metadata
// for diagnostics/recovery, but callers should not bypass lifecycle ownership.
// Defined as an interface so the materializer stays decoupled from the
// lifecycle package.
type agentctlRescanner interface {
	RescanWorkspaceForSession(ctx context.Context, sessionID, workDir string, sourceRoots ...[]string) error
	NotifyWorktreeMaterialized(ctx context.Context, wt lifecycle.MaterializedWorktree)
}

// branchMaterializer creates a worktree on disk for a newly added
// task_repositories row so MCP-driven "add branch" surfaces the worktree in
// the UI without waiting for a session relaunch. Implements
// taskservice.BranchMaterializer.
//
// It is best-effort: when there's no active session (no tasksession row yet,
// or the task has never launched), it no-ops and lets the standard
// multi-repo prepare path materialize on the next launch.
type branchMaterializer struct {
	hostCloner  orchestrator.RepositoryHostCloner
	repo        branchMaterializerRepo
	worktreeMgr *worktree.Manager
	rescanner   agentctlRescanner
	logger      *logger.Logger
}

type branchMaterialization struct {
	environment      *models.TaskEnvironment
	session          *models.TaskSession
	worktree         *worktree.Worktree
	taskRepositoryID string
	repositoryID     string
	slug             string
	taskID           string
}

func newBranchMaterializer(repo branchMaterializerRepo, mgr *worktree.Manager, lc *lifecycle.Manager, log *logger.Logger) *branchMaterializer {
	var rescanner agentctlRescanner
	if lc != nil {
		rescanner = lc
	}
	return &branchMaterializer{
		repo:        repo,
		worktreeMgr: mgr,
		rescanner:   rescanner,
		logger:      log.WithFields(zap.String("component", "branch_materializer")),
	}
}

// MaterializeBranch creates the worktree dir + persists the
// task_environment_repos row for the just-inserted task_repositories row.
// Designed to be idempotent: the worktree manager's reuse path catches a
// rerun for the same (session, repo, branch_slug) triple and returns the
// existing worktree.
func (b *branchMaterializer) MaterializeBranch(
	ctx context.Context,
	taskID, taskRepositoryID string,
	target taskservice.BranchMaterializationTarget,
) (*taskservice.BranchMaterializationResult, error) {
	materialization, err := b.materializeUnfinalized(ctx, taskID, taskRepositoryID, &target)
	if err != nil || materialization == nil {
		return nil, err
	}
	taskRoot := b.finalize(materialization, ctx)
	return &taskservice.BranchMaterializationResult{WorktreePath: materialization.worktree.Path, TaskWorkspacePath: taskRoot}, nil
}

// materializeUnfinalized creates the worktree but deliberately does not
// promote, rescan, or notify. Workspace-source batches call this phase for
// every repository and publish only after their folders and live sessions have
// all adopted the new root.
func (b *branchMaterializer) materializeUnfinalized(
	ctx context.Context,
	taskID, taskRepositoryID string,
	expected *taskservice.BranchMaterializationTarget,
) (*branchMaterialization, error) {
	if b == nil || b.worktreeMgr == nil {
		return nil, nil
	}
	req, env, session, slug, ok, err := b.prepareMaterializeRequest(ctx, taskID, taskRepositoryID, expected)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, nil
	}
	if expected != nil && expected.TaskEnvironmentID != "" &&
		(expected.TaskEnvironmentID != env.ID || expected.SessionID != session.ID) {
		return nil, fmt.Errorf("%w: branch materialization target changed", models.ErrWorkspaceReuseUnsafe)
	}
	if err := b.verifyMaterializationTarget(ctx, taskID, session.ID, env.ID); err != nil {
		return nil, err
	}
	wt, err := b.worktreeMgr.Create(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("create worktree: %w", err)
	}
	b.logger.Info("materialized branch worktree",
		zap.String("task_id", taskID),
		zap.String("task_repository_id", taskRepositoryID),
		zap.String("worktree_id", wt.ID),
		zap.String("path", wt.Path),
		zap.String(branchFieldKey, wt.Branch))
	return &branchMaterialization{environment: env, session: session, worktree: wt, taskRepositoryID: taskRepositoryID, repositoryID: req.RepositoryID, slug: slug, taskID: taskID}, nil
}

func (b *branchMaterializer) finalize(materialization *branchMaterialization, ctx context.Context) string {
	return b.finalizeMaterialize(ctx, materialization.environment, materialization.session, materialization.worktree, materialization.repositoryID, materialization.slug, materialization.taskID)
}

// prepareMaterializeRequest builds the worktree.CreateRequest plus the
// (env, session, slug) context the finalize step needs. Returns ok=false
// for the legitimate "skip materialize" cases (no active
// session, env not provisioned); ok=true means CreateRequest is ready.
func (b *branchMaterializer) prepareMaterializeRequest(
	ctx context.Context, taskID, taskRepositoryID string, expected *taskservice.BranchMaterializationTarget,
) (worktree.CreateRequest, *models.TaskEnvironment, *models.TaskSession, string, bool, error) {
	task, tr, repo, err := b.loadContext(ctx, taskID, taskRepositoryID)
	if err != nil {
		return worktree.CreateRequest{}, nil, nil, "", false, err
	}
	session, err := b.pickActiveSession(ctx, taskID)
	if err != nil {
		return worktree.CreateRequest{}, nil, nil, "", false, err
	}
	if session == nil {
		b.logger.Info("skipping materialize: no active session for task",
			zap.String("task_id", taskID))
		return worktree.CreateRequest{}, nil, nil, "", false, nil
	}
	env, err := b.resolveMaterializationEnvironment(ctx, taskID, session)
	if err != nil {
		return worktree.CreateRequest{}, nil, nil, "", false, err
	}
	if env == nil {
		return worktree.CreateRequest{}, nil, nil, "", false, nil
	}
	if err := b.verifyBranchCloneTarget(ctx, taskID, session, env, expected); err != nil {
		return worktree.CreateRequest{}, nil, nil, "", false, err
	}
	if err := b.ensureHostRepositoryPath(ctx, taskID, session.ID, repo); err != nil {
		return worktree.CreateRequest{}, nil, nil, "", false, err
	}
	if err := b.verifyBranchCloneTarget(ctx, taskID, session, env, expected); err != nil {
		return worktree.CreateRequest{}, nil, nil, "", false, err
	}
	slug := deriveBranchSlugForRow(tr)
	req := worktree.CreateRequest{
		TaskID:                   taskID,
		SessionID:                session.ID,
		TaskEnvironmentID:        env.ID,
		TaskTitle:                task.Title,
		RepositoryID:             repo.ID,
		RepositoryPath:           repo.LocalPath,
		BaseBranch:               tr.BaseBranch,
		BaseBranchFallbackPolicy: models.ResolveAttachmentBaseBranchFallbackPolicy(tr.Metadata, tr.BaseBranch),
		IntegrationRef:           taskRepositoryIntegrationRef(tr),
		FallbackBaseBranch:       repo.DefaultBranch,
		CheckoutBranch:           tr.CheckoutBranch,
		WorktreeBranchPrefix:     repo.WorktreeBranchPrefix,
		WorktreeBranchTemplate:   taskRepositoryBranchTemplate(repo, tr),
		WorktreeBranchTicket:     worktree.TicketForBranchName(task.Identifier, task.Metadata),
		PullBeforeWorktree:       repo.PullBeforeWorktree,
		TaskDirName:              env.TaskDirName,
		WorkspaceRelativePath:    tr.WorkspaceRelativePath,
		Position:                 tr.Position,
		RepoName:                 repo.Name,
		BranchSlug:               slug,
	}
	return req, env, session, slug, true, nil
}

func (b *branchMaterializer) resolveMaterializationEnvironment(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
) (*models.TaskEnvironment, error) {
	env, err := b.loadMaterializationEnvironment(ctx, taskID, session)
	if err != nil || env == nil {
		return env, err
	}
	if session == nil || (session.TaskEnvironmentID != "" && session.TaskEnvironmentID != env.ID) {
		return nil, fmt.Errorf("%w: selected session is not bound to task environment %s", models.ErrWorkspaceReuseUnsafe, env.ID)
	}
	if err := b.validateMaterializationEnvironmentOwner(ctx, taskID, env); err != nil {
		return nil, err
	}
	if env.ExecutorType != string(models.ExecutorTypeWorktree) {
		return nil, fmt.Errorf("%w: branch materialization requires the worktree executor, got %q", models.ErrWorkspaceReuseUnsafe, env.ExecutorType)
	}
	if env.Status != models.TaskEnvironmentStatusReady || env.TaskDirName == "" {
		return nil, fmt.Errorf("%w: task environment %s is not provisioned", models.ErrWorkspaceReuseUnsafe, env.ID)
	}
	return env, nil
}

func (b *branchMaterializer) loadMaterializationEnvironment(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
) (*models.TaskEnvironment, error) {
	if session == nil || session.TaskEnvironmentID == "" {
		env, err := b.repo.GetTaskEnvironmentByTaskID(ctx, taskID)
		if err != nil {
			return nil, fmt.Errorf("lookup task environment: %w", err)
		}
		return env, nil
	}
	env, err := b.repo.GetTaskEnvironment(ctx, session.TaskEnvironmentID)
	if err != nil {
		return nil, fmt.Errorf("%w: session task environment %s could not be resolved: %w", models.ErrWorkspaceReuseUnsafe, session.TaskEnvironmentID, err)
	}
	if env == nil {
		return nil, fmt.Errorf("%w: session task environment %s no longer exists", models.ErrWorkspaceReuseUnsafe, session.TaskEnvironmentID)
	}
	return env, nil
}

func (b *branchMaterializer) validateMaterializationEnvironmentOwner(
	ctx context.Context,
	taskID string,
	env *models.TaskEnvironment,
) error {
	if env == nil || env.TaskID == "" {
		return fmt.Errorf("%w: task environment owner could not be verified", models.ErrWorkspaceReuseUnsafe)
	}
	if env.TaskID == taskID {
		return nil
	}
	owner, err := b.repo.GetTask(ctx, env.TaskID)
	if err != nil {
		return fmt.Errorf("%w: inherited task environment owner %s could not be verified: %w", models.ErrWorkspaceReuseUnsafe, env.TaskID, err)
	}
	if owner == nil {
		return fmt.Errorf("%w: inherited task environment owner %s could not be verified", models.ErrWorkspaceReuseUnsafe, env.TaskID)
	}
	if owner.ArchivedAt != nil {
		return fmt.Errorf("%w: %s", models.ErrWorkspaceReuseUnsafe,
			models.DescribeInheritedEnvironmentUnavailable(env.TaskID, owner))
	}
	return nil
}

func (b *branchMaterializer) verifyMaterializationTarget(
	ctx context.Context,
	taskID, sessionID, environmentID string,
) error {
	current, err := b.pickActiveSession(ctx, taskID)
	if err != nil {
		return err
	}
	if current == nil || current.ID != sessionID || (current.TaskEnvironmentID != "" && current.TaskEnvironmentID != environmentID) {
		return fmt.Errorf("%w: branch materialization session binding changed", models.ErrWorkspaceReuseUnsafe)
	}
	return nil
}

func taskRepositoryIntegrationRef(taskRepo *models.TaskRepository) string {
	if taskRepo == nil {
		return ""
	}
	if taskRepo.BranchPolicyPullRequestTarget != "" {
		return taskRepo.BranchPolicyPullRequestTarget
	}
	return taskRepo.BaseBranch
}

func taskRepositoryBranchTemplate(repo *models.Repository, taskRepo *models.TaskRepository) string {
	if taskRepo != nil && taskRepo.BranchPolicyBranchTemplate != "" {
		return taskRepo.BranchPolicyBranchTemplate
	}
	if repo == nil {
		return ""
	}
	return repo.WorktreeBranchTemplate
}

// finalizeMaterialize handles the post-Create plumbing: promote the task
// environment's workspace_path to the task root when the new worktree is a
// sibling, ping the running agentctl to add per-repo trackers, and emit a
// frontend WS event so the session's worktree tabs render immediately.
func (b *branchMaterializer) finalizeMaterialize(
	ctx context.Context,
	env *models.TaskEnvironment,
	session *models.TaskSession,
	wt *worktree.Worktree,
	repositoryID, slug, taskID string,
) string {
	taskRoot := b.promoteWorkspacePathIfNeeded(ctx, env, wt.Path)
	b.notifyAgentctlRescan(ctx, session, taskRoot, wt.Path)
	b.notifyMaterialized(&branchMaterialization{environment: env, session: session, worktree: wt, repositoryID: repositoryID, slug: slug, taskID: taskID}, taskRoot, ctx)
	return taskRoot
}

func (b *branchMaterializer) notifyMaterialized(materialization *branchMaterialization, taskRoot string, ctx context.Context) {
	if b.rescanner == nil || materialization == nil || materialization.session == nil || materialization.worktree == nil {
		return
	}
	b.rescanner.NotifyWorktreeMaterialized(ctx, lifecycle.MaterializedWorktree{
		TaskID:            materialization.taskID,
		SessionID:         materialization.session.ID,
		WorktreeID:        materialization.worktree.ID,
		WorktreePath:      materialization.worktree.Path,
		WorktreeBranch:    materialization.worktree.Branch,
		RepositoryID:      materialization.repositoryID,
		BranchSlug:        materialization.slug,
		TaskWorkspacePath: taskRoot,
	})
}

// promoteWorkspacePathIfNeeded switches task_environments.workspace_path
// to the task root that contains the newly-created worktree, so subsequent
// session relaunches pick up multi-repo mode via prepareMultiRepo. The
// agent process's CWD does not change — that's set at launch time.
// Returns the resolved task-root path so the caller can pass it to the
// agentctl rescan.
//
// Anchors the task root in env.TaskDirName rather than env.WorkspacePath:
// a few historical envs landed with workspace_path pointing at the source
// repo's local_path (the orchestrator's computeWorkspacePath fallback)
// instead of the primary worktree. Comparing against env.WorkspacePath
// alone would refuse to promote those envs because the source repo isn't
// a sibling of the new worktree — but the task root we want IS still
// `filepath.Dir(newWorktreePath)` and its basename matches env.TaskDirName,
// which is a reliable cross-check that the worktree landed under the right
// task root and not somewhere unrelated.
func (b *branchMaterializer) promoteWorkspacePathIfNeeded(ctx context.Context, env *models.TaskEnvironment, newWorktreePath string) string {
	taskRoot := filepath.Dir(newWorktreePath)
	if env.WorkspacePath == taskRoot {
		return taskRoot
	}
	if env.TaskDirName == "" || filepath.Base(taskRoot) != env.TaskDirName {
		b.logger.Warn("skip workspace_path promotion: new worktree parent does not match env.task_dir_name",
			zap.String("env_workspace_path", env.WorkspacePath),
			zap.String("env_task_dir_name", env.TaskDirName),
			zap.String("new_worktree_path", newWorktreePath),
			zap.String("derived_task_root", taskRoot))
		return env.WorkspacePath
	}
	prev := env.WorkspacePath
	env.WorkspacePath = taskRoot
	env.UpdatedAt = time.Now().UTC()
	if err := b.repo.UpdateTaskEnvironment(ctx, env); err != nil {
		b.logger.Warn("failed to promote workspace_path to task root",
			zap.String("task_environment_id", env.ID),
			zap.String("from", prev),
			zap.String("to", taskRoot),
			zap.Error(err))
		return prev
	}
	b.logger.Info("promoted workspace_path to task root",
		zap.String("task_environment_id", env.ID),
		zap.String("from", prev),
		zap.String("to", taskRoot))
	return taskRoot
}

// notifyAgentctlRescan tells the running agentctl instance attached to
// this session to re-discover repo subdirs and add per-repo trackers for
// new sibling worktrees. Routes through the lifecycle manager because the
// lifecycle manager is the single owner of authenticated per-execution
// agentctl clients.
//
// No-op when no rescanner is wired (test stubs, agentless test envs) or
// when the session has no active execution (agent stopped). The next
// session launch picks up the new layout via prepareMultiRepo regardless.
func (b *branchMaterializer) notifyAgentctlRescan(ctx context.Context, session *models.TaskSession, taskRoot, newWorktreePath string) {
	if b.rescanner == nil {
		return
	}
	roots := []string{newWorktreePath}
	excluded := []string(nil)
	if session != nil && session.TaskEnvironmentID != "" {
		if rows, err := b.repo.ListTaskEnvironmentRepos(ctx, session.TaskEnvironmentID); err == nil {
			excluded = detachedTaskEnvironmentRepoPaths(rows)
			for _, row := range rows {
				if row != nil && row.Status == models.TaskEnvironmentRepoStatusActive && row.WorktreePath != "" {
					roots = append(roots, row.WorktreePath)
				}
			}
		}
	}
	rescanCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	var err error
	if excluder, ok := b.rescanner.(interface {
		RescanWorkspaceForSessionWithExclusions(context.Context, string, string, []string, []string) error
	}); ok {
		err = excluder.RescanWorkspaceForSessionWithExclusions(rescanCtx, session.ID, taskRoot, roots, excluded)
	} else {
		err = b.rescanner.RescanWorkspaceForSession(rescanCtx, session.ID, taskRoot, roots)
	}
	if err != nil {
		b.logger.Warn("agentctl rescan failed; new worktree will appear after next session restart",
			zap.String("session_id", session.ID),
			zap.String("task_root", taskRoot),
			zap.Error(err))
	}
}

// loadContext fetches the task + task_repository row + repository entity in
// one place so MaterializeBranch can fail-fast on missing data without
// scattering nil checks across the body.
func (b *branchMaterializer) loadContext(ctx context.Context, taskID, taskRepositoryID string) (*models.Task, *models.TaskRepository, *models.Repository, error) {
	task, err := b.repo.GetTask(ctx, taskID)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("get task: %w", err)
	}
	if task == nil {
		return nil, nil, nil, fmt.Errorf("task not found: %s", taskID)
	}
	tr, err := b.repo.GetTaskRepository(ctx, taskRepositoryID)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("get task repository: %w", err)
	}
	if tr == nil {
		return nil, nil, nil, fmt.Errorf("task repository not found: %s", taskRepositoryID)
	}
	repo, err := b.repo.GetRepository(ctx, tr.RepositoryID)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("get repository: %w", err)
	}
	if repo == nil {
		return nil, nil, nil, fmt.Errorf("repository not found: %s", tr.RepositoryID)
	}
	return task, tr, repo, nil
}

// pickActiveSession returns the most recently active session for the task,
// or nil if none qualifies. Worktree persistence requires a session_id, so
// when there's no candidate we no-op rather than orphaning a worktree
// without an owning session.
func (b *branchMaterializer) pickActiveSession(ctx context.Context, taskID string) (*models.TaskSession, error) {
	sessions, err := b.repo.ListTaskSessions(ctx, taskID)
	if err != nil {
		return nil, fmt.Errorf("list sessions: %w", err)
	}
	return taskservice.SelectBranchMaterializationSession(sessions), nil
}

// deriveBranchSlugForRow chooses the slug input that uniquely identifies the
// row's worktree on disk. CheckoutBranch wins when set (local-executor and
// PR-style flows put the branch there); BaseBranch is the fallback for the
// worktree-executor flow where the branch lives in BaseBranch and
// CheckoutBranch is empty.
func deriveBranchSlugForRow(tr *models.TaskRepository) string {
	slug := worktree.SanitizeBranchSlug(tr.CheckoutBranch)
	if slug == "" {
		slug = worktree.SanitizeBranchSlug(tr.BaseBranch)
	}
	return slug
}

// ensureBranchMaterializerSatisfiesInterface is a compile-time guard so the
// interface contract drift surfaces at build, not at runtime.
var _ taskservice.BranchMaterializer = (*branchMaterializer)(nil)
