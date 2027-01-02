package executor

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/worktree"
	"go.uber.org/zap"
)

const (
	taskEnvironmentRepoStatusActive  = "active"
	taskEnvironmentRepoStatusFailed  = "failed"
	taskEnvironmentRepoStatusDeleted = models.TaskEnvironmentRepoStatusDeleted
)

// validateReuseEnvironmentInventory proves that every repository/branch slot
// selected for this launch has one active canonical environment row before any
// lifecycle preparer can touch the workspace. It intentionally consults the
// durable environment inventory rather than a sibling session projection.
func (e *Executor) validateReuseEnvironmentInventory(ctx context.Context, req *LaunchAgentRequest, env *models.TaskEnvironment) error {
	return e.validateReuseEnvironmentInventoryWithIdentity(ctx, req, env, true)
}

func (e *Executor) validateReuseEnvironmentInventoryWithIdentity(
	ctx context.Context, req *LaunchAgentRequest, env *models.TaskEnvironment, preserveCanonicalIdentity bool,
) error {
	if env != nil && env.IsRetired() {
		return fmt.Errorf("%w: task environment is retained as inactive history", models.ErrWorkspaceReuseUnsafe)
	}
	if !req.WorkspaceReuseRequired || env == nil || env.ID == "" || e.repo == nil {
		return nil
	}
	specs := req.Repositories
	if len(specs) == 0 {
		spec, ok := topLevelLaunchRepoSpec(req)
		if !ok {
			return nil
		}
		specs = []RepoSpec{spec}
	}
	rows, err := e.repo.ListTaskEnvironmentRepos(ctx, env.ID)
	if err != nil {
		return fmt.Errorf("%w: load canonical workspace inventory", models.ErrWorkspaceReuseUnsafe)
	}
	// Hydrate the launch-local environment once with the authoritative rows.
	// Reuse setup below consumes this same inventory, avoiding a second query
	// and keeping cancellation attached to the caller's context.
	env.Repos = rows
	adoptCheckoutBranchCanonicalSlots(req, rows)
	if preserveCanonicalIdentity {
		pinCanonicalWorktreeIdentities(req, env)
		e.pinCanonicalCloneURLBaseIdentity(req, env)
	}
	if len(req.Repositories) > 0 {
		specs = req.Repositories
	} else if spec, ok := topLevelLaunchRepoSpec(req); ok {
		specs = []RepoSpec{spec}
	}
	for index := range specs {
		spec := &specs[index]
		if canonicalInventoryMatches(*spec, rows, req.UseWorktree) == 0 {
			repaired, err := e.repairSSHCloneBranchIdentity(ctx, req, env, spec, rows)
			if err != nil {
				return err
			}
			if repaired {
				rows = env.Repos
			}
		}
		if got := canonicalInventoryMatches(*spec, rows, req.UseWorktree); got != 1 {
			return fmt.Errorf("%w: canonical workspace repository inventory has no matching entry for repository %q branch %q",
				models.ErrWorkspaceReuseUnsafe, spec.RepositoryID, launchRepoBranchIdentitySlug(*spec))
		}
	}
	return nil
}

// adoptCheckoutBranchCanonicalSlots binds a worktree launch whose requested
// checkout branch is already held by a preserved canonical worktree to that
// row's branch slot. Git admits a branch in only one worktree, so the row is
// the only checkout the request can name. A slot is adopted only when the
// spec has no exact canonical match, exactly one active row of the same
// repository holds the branch, the adopted identity matches that row alone,
// and no other spec of the launch already matches it. Returns whether any
// identity changed.
func adoptCheckoutBranchCanonicalSlots(req *LaunchAgentRequest, rows []*models.TaskEnvironmentRepo) bool {
	if !req.UseWorktree {
		return false
	}
	if len(req.Repositories) == 0 {
		spec, ok := topLevelLaunchRepoSpec(req)
		if !ok {
			return false
		}
		slug, ok := checkoutBranchCanonicalSlot(spec, nil, rows)
		if ok {
			req.BranchIdentitySlug = slug
		}
		return ok
	}
	changed := false
	for index := range req.Repositories {
		slug, ok := checkoutBranchCanonicalSlot(req.Repositories[index], siblingRepoSpecs(req.Repositories, index), rows)
		if ok {
			req.Repositories[index].BranchIdentitySlug = slug
			changed = true
		}
	}
	return changed
}

func siblingRepoSpecs(specs []RepoSpec, index int) []RepoSpec {
	siblings := make([]RepoSpec, 0, len(specs)-1)
	siblings = append(siblings, specs[:index]...)
	return append(siblings, specs[index+1:]...)
}

func checkoutBranchCanonicalSlot(spec RepoSpec, siblings []RepoSpec, rows []*models.TaskEnvironmentRepo) (string, bool) {
	if spec.CheckoutBranch == "" || len(matchingCanonicalEnvironmentRepoRows(spec, rows, true)) != 0 {
		return "", false
	}
	var holder *models.TaskEnvironmentRepo
	for _, row := range rows {
		if !checkoutBranchHolderMatches(row, spec) {
			continue
		}
		if holder != nil {
			return "", false
		}
		holder = row
	}
	if holder == nil || worktree.SanitizeBranchSlug(holder.BranchSlug) == "" {
		return "", false
	}
	adopted := spec
	adopted.BranchIdentitySlug = holder.BranchSlug
	if matched := matchingCanonicalEnvironmentRepoRows(adopted, rows, true); len(matched) != 1 || matched[0] != holder {
		return "", false
	}
	for _, sibling := range siblings {
		for _, row := range matchingCanonicalEnvironmentRepoRows(sibling, rows, true) {
			if row == holder {
				return "", false
			}
		}
	}
	return holder.BranchSlug, true
}

func checkoutBranchHolderMatches(row *models.TaskEnvironmentRepo, spec RepoSpec) bool {
	return canonicalEnvironmentRepoRowEligible(row, true) && row.RepositoryID == spec.RepositoryID &&
		row.WorktreeBranch == spec.CheckoutBranch && row.WorkspaceRelativePath == spec.WorkspaceRelativePath
}

// claimSharedTaskEnvironmentTaskDirName records the first stable task-root
// identity supplied by an inherited worktree launch. The claim must happen
// before lifecycle materialization so the physical root and durable projection
// cannot diverge. A losing concurrent claimant may continue only when it asked
// for the same canonical identity.
func (e *Executor) claimSharedTaskEnvironmentTaskDirName(
	ctx context.Context,
	env *models.TaskEnvironment,
	req *LaunchAgentRequest,
) error {
	if env == nil || req == nil || env.TaskID == "" || env.TaskID == req.TaskID || env.TaskDirName != "" || !req.UseWorktree || req.TaskDirName == "" {
		return nil
	}
	stamper, ok := e.repo.(taskEnvironmentTaskDirNameStamper)
	if !ok {
		return nil
	}
	claimed, err := stamper.SetTaskEnvironmentTaskDirNameIfEmpty(ctx, env.ID, req.TaskDirName)
	if err != nil {
		return fmt.Errorf("claim shared task directory name: %w", err)
	}
	if claimed {
		env.TaskDirName = req.TaskDirName
		return nil
	}
	current, err := e.repo.GetTaskEnvironment(ctx, env.ID)
	if err != nil {
		return fmt.Errorf("read shared task directory name after claim: %w", err)
	}
	if current == nil || current.TaskDirName == "" || current.TaskDirName != req.TaskDirName {
		return fmt.Errorf("%w: shared task environment was claimed for task directory %q, requested %q", models.ErrWorkspaceReuseUnsafe, currentTaskDirName(current), req.TaskDirName)
	}
	env.TaskDirName = current.TaskDirName
	return nil
}

func currentTaskDirName(env *models.TaskEnvironment) string {
	if env == nil {
		return ""
	}
	return env.TaskDirName
}

func canonicalInventoryMatches(spec RepoSpec, rows []*models.TaskEnvironmentRepo, useWorktree bool) int {
	return len(matchingCanonicalEnvironmentRepoRows(spec, rows, useWorktree))
}

// matchingCanonicalEnvironmentRepoRows returns every canonical environment
// row that satisfies spec's repository/branch identity, shared by
// canonicalInventoryMatches (admission count) and callers that need the
// matched row itself, such as the row-scoped post-repair attestation lookup
// for an already-valid inventory (see attestedWorkspaceInventoryRowsReceipt).
func matchingCanonicalEnvironmentRepoRows(spec RepoSpec, rows []*models.TaskEnvironmentRepo, useWorktree bool) []*models.TaskEnvironmentRepo {
	var matched []*models.TaskEnvironmentRepo
	expectedBranchSlug := launchRepoBranchIdentitySlug(spec)
	// A non-worktree launch with no expected branch slug is not "legacy data
	// with unknown branch" — it is a local/local_pc resume, where
	// applyResumeRepoConfig deliberately never stamps req.BaseBranch because
	// LocalPreparer keeps whatever branch is already checked out on disk.
	// Branch identity is not tracked for this launch at all, so it cannot be
	// compared against a branch-scoped canonical row; match on repository
	// identity alone, same as the untracked-inventory case below.
	branchIdentityUntracked := !useWorktree && expectedBranchSlug == ""
	allowLegacyEmptyBranch := !branchIdentityUntracked && expectedBranchSlug != "" && !repositoryHasBranchScopedRepoRow(rows, spec.RepositoryID)
	for _, row := range rows {
		branchMatches := worktree.SanitizeBranchSlug(row.BranchSlug) == expectedBranchSlug
		if branchIdentityUntracked || (allowLegacyEmptyBranch && row.BranchSlug == "") {
			branchMatches = true
		}
		if row.RepositoryID != spec.RepositoryID || !branchMatches {
			continue
		}
		if row.WorkspaceRelativePath != spec.WorkspaceRelativePath || !canonicalEnvironmentRepoRowEligible(row, useWorktree) {
			continue
		}
		matched = append(matched, row)
	}
	return matched
}

func canonicalEnvironmentRepoRowEligible(row *models.TaskEnvironmentRepo, useWorktree bool) bool {
	return row != nil && row.DeletedAt == nil && row.Status != taskEnvironmentRepoStatusFailed &&
		row.Status != taskEnvironmentRepoStatusDeleted && row.Status != models.TaskEnvironmentRepoStatusDetached &&
		(!useWorktree || row.WorktreeID != "")
}

// pinDirtyCloneRelocationToSelectedWorktrees keeps an explicitly relocated
// resume attached to the exact worktrees selected by its session. Repository
// branch settings can change independently of that durable selection; the
// relocation action preserves the existing branch and files.
func pinDirtyCloneRelocationToSelectedWorktrees(
	ctx context.Context,
	req *LaunchAgentRequest,
	session *models.TaskSession,
	env *models.TaskEnvironment,
) {
	if !worktree.DirtyCloneRelocationAllowed(ctx) || req == nil || session == nil || env == nil ||
		!req.UseWorktree || !req.WorkspaceReuseRequired {
		return
	}
	if len(req.Repositories) == 0 {
		row := selectedDirtyCloneRelocationWorktree(session, env, req.RepositoryID)
		if row == nil {
			return
		}
		req.WorktreeID = row.WorktreeID
		req.BranchIdentitySlug = row.BranchSlug
		return
	}
	for index := range req.Repositories {
		row := selectedDirtyCloneRelocationWorktree(session, env, req.Repositories[index].RepositoryID)
		if row == nil {
			continue
		}
		req.Repositories[index].WorktreeID = row.WorktreeID
		req.Repositories[index].BranchIdentitySlug = row.BranchSlug
	}
}

func selectedDirtyCloneRelocationWorktree(
	session *models.TaskSession,
	env *models.TaskEnvironment,
	repositoryID string,
) *models.TaskEnvironmentRepo {
	selectedID, ok := selectedDirtyCloneRelocationWorktreeID(session, repositoryID)
	if !ok {
		return nil
	}
	return activeDirtyCloneRelocationWorktree(env, repositoryID, selectedID)
}

func selectedDirtyCloneRelocationWorktreeID(session *models.TaskSession, repositoryID string) (string, bool) {
	if session == nil || repositoryID == "" {
		return "", false
	}
	selectedID := ""
	for _, row := range session.Worktrees {
		if row == nil || row.RepositoryID != repositoryID || row.WorktreeID == "" {
			continue
		}
		if selectedID != "" && selectedID != row.WorktreeID {
			return "", false
		}
		selectedID = row.WorktreeID
	}
	return selectedID, selectedID != ""
}

func activeDirtyCloneRelocationWorktree(
	env *models.TaskEnvironment,
	repositoryID string,
	selectedID string,
) *models.TaskEnvironmentRepo {
	if env == nil {
		return nil
	}
	var selected *models.TaskEnvironmentRepo
	for _, row := range env.Repos {
		if row == nil || row.RepositoryID != repositoryID || row.WorktreeID != selectedID ||
			row.DeletedAt != nil || row.Status == taskEnvironmentRepoStatusFailed ||
			row.Status == taskEnvironmentRepoStatusDeleted {
			continue
		}
		if selected != nil {
			return nil
		}
		selected = row
	}
	return selected
}

// reuseExistingEnvironment carries forward worktree, container, sandbox, and
// runtime metadata from an existing TaskEnvironment into the launch request
// so that executor backends can reuse the prior execution.
//
// Reuse is gated on the env's executor_type matching the launch request: if
// the user switched the task's executor profile to a different type, we must
// NOT pass stale PreviousExecutionID / container_id / sprite_name to the
// wrong backend (it would either fail loudly or, worse, overwrite the
// persisted env with mixed resource IDs on the next save).
//
// Two layers of metadata feed in:
//   - env-level (stable IDs: worktree id, container id, sandbox id, branch)
//   - the latest matching ExecutorRunning row (live runtime metadata: agent
//     execution id, secret references, anything in persistentMetadataKeys)
//
// applyExecutorRunningMetadata overwrites container_id with running.ContainerID
// (running wins for live runtime values) but only adds keys that don't already
// exist for the rest (env wins for sprite_name and other stable IDs).
func (e *Executor) reuseExistingEnvironment(ctx context.Context, req *LaunchAgentRequest, env *models.TaskEnvironment) {
	if env == nil {
		return
	}
	syncLaunchRequestEnvironmentPaths(req, env)
	if env.ExecutorType != "" && env.ExecutorType != req.ExecutorType {
		e.logger.Info("skipping task environment reuse: executor type changed",
			zap.String("task_id", req.TaskID),
			zap.String("env_executor_type", env.ExecutorType),
			zap.String("req_executor_type", req.ExecutorType))
		return
	}
	// A repo-backed environment with no canonical rows is being freshly
	// materialized. Do not forward any environment or sibling runtime handle:
	// those handles could reconnect to the incomplete workspace, and
	// PreviousExecutionID would route the new session through the resume path.
	if !req.WorkspaceReuseRequired && e.taskIsRepoBacked(ctx, req.TaskID) && len(env.Repos) == 0 {
		return
	}

	if env.TaskDirName != "" && req.UseWorktree {
		req.TaskDirName = env.TaskDirName
	}
	if env.WorkspaceLayout != "" {
		req.WorkspaceLayout = env.WorkspaceLayout
	}
	// SSH uses the remote task directory as an environment-scoped attachment
	// handle. It is distinct from the per-session agentctl directory and must
	// therefore be forwarded for a sibling session without adopting its
	// runtime. Only forward it when reuse is actually required: a launch that
	// fell through to full materialization (see workspaceReuseAllowed) must
	// not see the old, possibly incomplete or stale, workspace path.
	if req.ExecutorType == string(models.ExecutorTypeSSH) && env.WorkspacePath != "" && req.WorkspaceReuseRequired {
		ensureLaunchMetadata(req)[lifecycle.MetadataKeySSHRemoteTaskDir] = env.WorkspacePath
	}

	if req.UseWorktree {
		e.reuseExistingRepositoryWorktrees(ctx, req, env)
	}

	if env.ContainerID != "" || env.SandboxID != "" {
		metadata := ensureLaunchMetadata(req)
		if env.ContainerID != "" {
			metadata[lifecycle.MetadataKeyContainerID] = env.ContainerID
		}
		// The bootstrap nonce is an environment control-plane capability, not a
		// session runtime credential. It lets a new session authenticate to the
		// canonical container's agentctl and create its own instance; never copy
		// a sibling's auth token, execution ID, port, or session directory.
		if env.ContainerBootstrapNonceSecretID != "" {
			metadata[lifecycle.MetadataKeyBootstrapNonceSecret] = env.ContainerBootstrapNonceSecretID
		}
		if env.ContainerControlAuthTokenSecretID != "" {
			metadata[lifecycle.MetadataKeyContainerControlAuthSecret] = env.ContainerControlAuthTokenSecretID
		}
		if env.SandboxID != "" {
			metadata["sprite_name"] = env.SandboxID
		}
	}

	// Forward the persisted feature branch so the in-sandbox prepare script
	// can re-create or reuse it. Applies to every clone-based remote executor
	// (the preparer is responsible for stamping the environment repository
	// row's worktree_branch in the first place); the host-side worktree path
	// uses req.WorktreeID instead.
	if branch := environmentWorktreeBranch(env); branch != "" && isContainerizedExecutor(req.ExecutorType) {
		ensureLaunchMetadata(req)[lifecycle.MetadataKeyWorktreeBranch] = branch
	}

	if env.ID == "" {
		return
	}
	if !req.WorkspaceReuseRequired {
		if running := e.latestExecutorRunningForEnvironment(ctx, req.TaskID, env); running != nil {
			applyExecutorRunningMetadata(req, running)
		}
	}
}

// prepareExecutorTransition removes launch-local workspace authority inherited
// from a session that belonged to a different executor type. The existing
// environment remains available to persistTaskEnvironment as the durable row
// to rebind after (and only after) the new executor launches successfully.
//
// In particular, a non-empty session.WorkspacePath is not a safe fallback: it
// may name a deleted worktree or an ordinary directory left behind by an older
// executor. Clearing it makes local execution fall back to RepositoryPath and
// makes worktree execution materialize through its normal preparer.
func prepareExecutorTransition(req *LaunchAgentRequest, env *models.TaskEnvironment) bool {
	if req == nil || env == nil || req.ExecutorType == "" {
		return false
	}
	environmentType, known := env.EffectiveExecutorType()
	if !known || string(environmentType) == req.ExecutorType {
		return false
	}
	req.WorkspacePath = ""
	req.WorkspaceReuseRequired = false
	return true
}

func extractContainerBootstrapNonceSecretID(metadata map[string]interface{}) string {
	if metadata == nil {
		return ""
	}
	secretID, _ := metadata[lifecycle.MetadataKeyBootstrapNonceSecret].(string)
	return secretID
}

func extractContainerControlAuthTokenSecretID(metadata map[string]interface{}) string {
	if metadata == nil {
		return ""
	}
	secretID, _ := metadata[lifecycle.MetadataKeyContainerControlAuthSecret].(string)
	return secretID
}

func extractSpritesTokenSecretID(metadata map[string]interface{}) string {
	if metadata == nil {
		return ""
	}
	secretID, _ := metadata[lifecycle.MetadataKeySpritesTokenSecret].(string)
	return strings.TrimSpace(secretID)
}

type repositoryWorktreeKey struct {
	repositoryID string
	branchSlug   string
}

func (e *Executor) reuseExistingRepositoryWorktrees(ctx context.Context, req *LaunchAgentRequest, env *models.TaskEnvironment) {
	if !req.UseWorktree {
		return
	}
	pinCanonicalWorktreeIdentities(req, env)
	repoSpecs := req.Repositories
	usingTopLevelRepo := false
	if len(repoSpecs) == 0 {
		spec, ok := topLevelLaunchRepoSpec(req)
		if !ok {
			return
		}
		repoSpecs = []RepoSpec{spec}
		usingTopLevelRepo = true
	}

	if len(repoSpecs) == 0 {
		return
	}

	envWorktreeIDs := environmentRepoWorktreeIDs(env)
	var sessionWorktreeIDs map[repositoryWorktreeKey]string
	if !req.WorkspaceReuseRequired {
		sessionWorktreeIDs = e.latestSessionWorktreeIDsForEnvironment(ctx, req.TaskID, env.ID)
	}
	if len(envWorktreeIDs) == 0 && len(sessionWorktreeIDs) == 0 {
		return
	}
	hasScopedWorktrees := hasBranchScopedEnvironmentWorktrees(env)
	allowLegacyEmptyBranchFallback := !hasScopedWorktrees
	for i := range repoSpecs {
		spec := &repoSpecs[i]
		if id := reusableWorktreeIDForSpec(*spec, envWorktreeIDs, sessionWorktreeIDs, allowLegacyEmptyBranchFallback); id != "" {
			spec.WorktreeID = id
		}
	}
	if repoSpecs[0].WorktreeID == "" {
		routeUnmatchedTopLevelRepoToScopedPath(req, repoSpecs[0], usingTopLevelRepo, hasScopedWorktrees)
		return
	}
	req.WorktreeID = repoSpecs[0].WorktreeID
	if usingTopLevelRepo {
		routeMatchedTopLevelRepoToScopedIdentity(req, repoSpecs[0], hasScopedWorktrees)
	} else {
		req.Repositories = repoSpecs
	}
}

func reusableWorktreeIDForSpec(
	spec RepoSpec,
	envWorktreeIDs map[repositoryWorktreeKey]string,
	sessionWorktreeIDs map[repositoryWorktreeKey]string,
	allowLegacyEmptyBranchFallback bool,
) string {
	branchIdentity := launchRepoBranchIdentitySlug(spec)
	key := repositoryWorktreeKey{
		repositoryID: spec.RepositoryID,
		branchSlug:   branchIdentity,
	}
	if id := envWorktreeIDs[key]; id != "" {
		return id
	}
	if id := sessionWorktreeIDs[key]; id != "" {
		return id
	}
	if spec.BranchSlug != "" || !allowLegacyEmptyBranchFallback {
		return ""
	}
	legacyKey := repositoryWorktreeKey{
		repositoryID: spec.RepositoryID,
		branchSlug:   "",
	}
	if id := envWorktreeIDs[legacyKey]; id != "" {
		return id
	}
	if branchIdentity == "" {
		if id := sessionWorktreeIDs[legacyKey]; id != "" {
			return id
		}
	}
	return ""
}

func routeUnmatchedTopLevelRepoToScopedPath(
	req *LaunchAgentRequest,
	spec RepoSpec,
	usingTopLevelRepo bool,
	hasScopedWorktrees bool,
) {
	if !usingTopLevelRepo || !hasScopedWorktrees {
		return
	}
	pathSlug := launchRepoBranchIdentitySlug(spec)
	if pathSlug == "" {
		return
	}
	spec.BranchIdentitySlug = pathSlug
	spec.BranchSlug = pathSlug
	req.BranchIdentitySlug = pathSlug
	req.BranchSlug = pathSlug
	req.Repositories = []RepoSpec{spec}
}

func routeMatchedTopLevelRepoToScopedIdentity(req *LaunchAgentRequest, spec RepoSpec, hasScopedWorktrees bool) {
	if !hasScopedWorktrees {
		return
	}
	identitySlug := launchRepoBranchIdentitySlug(spec)
	if identitySlug == "" {
		return
	}
	spec.BranchIdentitySlug = identitySlug
	req.BranchIdentitySlug = identitySlug
	req.Repositories = []RepoSpec{spec}
}

func topLevelLaunchRepoSpec(req *LaunchAgentRequest) (RepoSpec, bool) {
	if req.RepositoryID == "" {
		return RepoSpec{}, false
	}
	branchIdentity := req.BranchIdentitySlug
	if branchIdentity == "" {
		branchIdentity = topLevelBranchIdentitySlug(req)
	}
	return RepoSpec{
		TaskRepositoryID:           req.TaskRepositoryID,
		CheckoutOptions:            req.CheckoutOptions,
		RepositoryID:               req.RepositoryID,
		RepositoryPath:             req.RepositoryPath,
		RepositoryURL:              req.RepositoryURL,
		RepoName:                   req.RepoName,
		BaseBranch:                 req.BaseBranch,
		BaseBranchFallbackPolicy:   req.BaseBranchFallbackPolicy,
		IntegrationRef:             req.IntegrationRef,
		DefaultBranch:              req.DefaultBranch,
		CheckoutBranch:             req.CheckoutBranch,
		PRNumber:                   req.PRNumber,
		WorktreeID:                 req.WorktreeID,
		WorktreeBranchPrefix:       req.WorktreeBranchPrefix,
		WorktreeBranchTemplate:     req.WorktreeBranchTemplate,
		WorktreeBranchTicket:       req.WorktreeBranchTicket,
		PullBeforeWorktree:         req.PullBeforeWorktree,
		RemoteSyncHandled:          req.RemoteSyncHandled,
		RefreshRepository:          req.RefreshRepository,
		RefreshRepositoryWithState: req.RefreshRepositoryWithState,
		RemoteRefState:             req.RemoteRefState,
		CopyFiles:                  req.CopyFiles,
		BranchIdentitySlug:         branchIdentity,
		WorkspaceRelativePath:      req.WorkspaceRelativePath,
	}, true
}

// topLevelBranchIdentitySlug derives the branch slot key for a top-level
// launch. A required-reuse Local or Local PC launch with no checkout or base
// branch keeps whatever branch is already on disk, so the repository default
// branch cannot name its slot. Every other launch falls back to the default.
func topLevelBranchIdentitySlug(req *LaunchAgentRequest) string {
	branch := req.CheckoutBranch
	if branch == "" {
		branch = req.BaseBranch
	}
	if branch == "" && topLevelLocalReuseKeepsCheckoutBranch(req) {
		return ""
	}
	if branch == "" {
		branch = req.DefaultBranch
	}
	return worktree.SanitizeBranchSlug(branch)
}

// topLevelLocalReuseKeepsCheckoutBranch reports whether a required-reuse Local
// or Local PC launch keeps the checkout already on disk. Its branch identity
// is untracked until an explicit checkout or base branch names one.
func topLevelLocalReuseKeepsCheckoutBranch(req *LaunchAgentRequest) bool {
	return req.WorkspaceReuseRequired && !req.UseWorktree &&
		models.IsLocalWorkspaceExecutorType(req.ExecutorType) &&
		req.CheckoutBranch == "" && req.BaseBranch == ""
}

func launchRepoBranchIdentitySlug(spec RepoSpec) string {
	if spec.BranchIdentitySlug != "" {
		return worktree.SanitizeBranchSlug(spec.BranchIdentitySlug)
	}
	return worktree.SanitizeBranchSlug(spec.BranchSlug)
}

// environmentWorktreeBranch returns the first non-empty worktree branch
// recorded on the environment's repository rows.
func environmentWorktreeBranch(env *models.TaskEnvironment) string {
	for _, repo := range env.Repos {
		if repo != nil && repo.WorktreeBranch != "" {
			return repo.WorktreeBranch
		}
	}
	return ""
}

func environmentRepoWorktreeIDs(env *models.TaskEnvironment) map[repositoryWorktreeKey]string {
	result := make(map[repositoryWorktreeKey]string)
	repos := env.Repos
	for _, repo := range repos {
		if repo.RepositoryID == "" || repo.WorktreeID == "" {
			continue
		}
		result[repositoryWorktreeKey{
			repositoryID: repo.RepositoryID,
			branchSlug:   worktree.SanitizeBranchSlug(repo.BranchSlug),
		}] = repo.WorktreeID
	}
	return result
}

func hasBranchScopedEnvironmentWorktrees(env *models.TaskEnvironment) bool {
	if env == nil {
		return false
	}
	return hasBranchScopedEnvironmentRepoRows(env.Repos)
}

func hasBranchScopedEnvironmentRepoRows(repos []*models.TaskEnvironmentRepo) bool {
	for _, repo := range repos {
		if repo.RepositoryID != "" && repo.WorktreeID != "" && worktree.SanitizeBranchSlug(repo.BranchSlug) != "" {
			return true
		}
	}
	return false
}

// repositoryHasBranchScopedRepoRow reports whether repos contains a row for
// repositoryID with a non-empty sanitized branch slug. WorktreeID is not
// required because local executor rows can be branch-scoped without a worktree.
func repositoryHasBranchScopedRepoRow(repos []*models.TaskEnvironmentRepo, repositoryID string) bool {
	for _, repo := range repos {
		if repo.RepositoryID == repositoryID && worktree.SanitizeBranchSlug(repo.BranchSlug) != "" {
			return true
		}
	}
	return false
}

func (e *Executor) latestSessionWorktreeIDsForEnvironment(ctx context.Context, taskID, envID string) map[repositoryWorktreeKey]string {
	if e.repo == nil {
		return nil
	}
	sessions, err := e.repo.ListTaskSessions(ctx, taskID)
	if err != nil {
		e.logger.Warn("failed to list sessions for per-repo worktree reuse",
			zap.String("task_id", taskID),
			zap.String("task_environment_id", envID),
			zap.Error(err))
		return nil
	}
	sort.SliceStable(sessions, func(i, j int) bool {
		if !sessions[i].StartedAt.Equal(sessions[j].StartedAt) {
			return sessions[i].StartedAt.After(sessions[j].StartedAt)
		}
		if !sessions[i].UpdatedAt.Equal(sessions[j].UpdatedAt) {
			return sessions[i].UpdatedAt.After(sessions[j].UpdatedAt)
		}
		return sessions[i].ID > sessions[j].ID
	})
	for _, session := range sessions {
		if envID != "" && session.TaskEnvironmentID != "" && session.TaskEnvironmentID != envID {
			continue
		}
		worktrees, err := e.repo.ListTaskSessionWorktrees(ctx, session.ID)
		if err != nil {
			e.logger.Warn("failed to list session worktrees for reuse",
				zap.String("task_id", taskID),
				zap.String("session_id", session.ID),
				zap.Error(err))
			continue
		}
		result := sessionWorktreeIDsByKey(worktrees)
		if len(result) > 0 {
			return result
		}
	}
	return nil
}

func sessionWorktreeIDsByKey(worktrees []*models.TaskEnvironmentRepo) map[repositoryWorktreeKey]string {
	result := make(map[repositoryWorktreeKey]string, len(worktrees))
	for _, wt := range worktrees {
		if wt.RepositoryID == "" || wt.WorktreeID == "" {
			continue
		}
		key := repositoryWorktreeKey{
			repositoryID: wt.RepositoryID,
			branchSlug:   worktree.SanitizeBranchSlug(wt.BranchSlug),
		}
		result[key] = wt.WorktreeID
	}
	return result
}

func (e *Executor) latestExecutorRunningForEnvironment(ctx context.Context, taskID string, env *models.TaskEnvironment) *models.ExecutorRunning {
	sessions, err := e.repo.ListTaskSessions(ctx, taskID)
	if err != nil {
		e.logger.Warn("failed to list sessions for task environment metadata reuse",
			zap.String("task_id", taskID),
			zap.String("task_environment_id", env.ID),
			zap.Error(err))
		return nil
	}
	sort.SliceStable(sessions, func(i, j int) bool {
		if !sessions[i].StartedAt.Equal(sessions[j].StartedAt) {
			return sessions[i].StartedAt.After(sessions[j].StartedAt)
		}
		if !sessions[i].UpdatedAt.Equal(sessions[j].UpdatedAt) {
			return sessions[i].UpdatedAt.After(sessions[j].UpdatedAt)
		}
		return sessions[i].ID > sessions[j].ID
	})

	var fallback *models.ExecutorRunning
	for _, s := range sessions {
		running, runErr := e.repo.GetExecutorRunningBySessionID(ctx, s.ID)
		if runErr != nil || running == nil {
			continue
		}
		if s.TaskEnvironmentID == env.ID {
			return running
		}
		if fallback == nil && executorRunningMatchesEnvironment(running, env) {
			fallback = running
		}
	}
	return fallback
}

func executorRunningMatchesEnvironment(running *models.ExecutorRunning, env *models.TaskEnvironment) bool {
	if running == nil || env == nil {
		return false
	}
	if env.ContainerID != "" && running.ContainerID == env.ContainerID {
		return true
	}
	if env.SandboxID != "" && running.Metadata != nil && running.Metadata["sprite_name"] == env.SandboxID {
		return true
	}
	return false
}

func applyExecutorRunningMetadata(req *LaunchAgentRequest, running *models.ExecutorRunning) {
	runtimeEnvironmentID, _ := running.Metadata[lifecycle.MetadataKeyTaskEnvironmentID].(string)
	if req.TaskEnvironmentID != "" && runtimeEnvironmentID != "" && runtimeEnvironmentID != req.TaskEnvironmentID {
		return
	}
	// A workspace can be shared across task sessions, but native execution
	// identity is valid only for the exact non-empty session that created it.
	requestIsKubernetes := models.ExecutorType(req.ExecutorType) == models.ExecutorTypeKubernetes
	runningIsKubernetes := running.Runtime == agentruntime.RuntimeKubernetes
	mayReuseExecution := req.SessionID != "" && running.SessionID == req.SessionID
	if requestIsKubernetes || runningIsKubernetes {
		mayReuseExecution = mayReuseExecution && requestIsKubernetes && runningIsKubernetes
	}
	if running.AgentExecutionID != "" && req.PreviousExecutionID == "" && mayReuseExecution {
		req.PreviousExecutionID = running.AgentExecutionID
	}
	var metadata map[string]interface{}
	if running.ContainerID != "" {
		metadata = ensureLaunchMetadata(req)
		metadata[lifecycle.MetadataKeyContainerID] = running.ContainerID
	}
	for k, v := range running.Metadata {
		if metadata == nil {
			metadata = ensureLaunchMetadata(req)
		}
		if _, exists := metadata[k]; exists {
			continue
		}
		if !lifecycle.ShouldPersistMetadataKey(k) {
			continue
		}
		// Skip session-scoped runtime resources (PIDs, ports, session dirs).
		// Carrying these across sibling sessions on the same task makes a
		// fresh launch look like a same-session resume — see SSH executor's
		// ResumeRemoteInstance — and the new session ends up sharing the
		// previous session's agentctl process.
		if lifecycle.IsSessionScopedMetadataKey(k) {
			continue
		}
		metadata[k] = v
	}
}

func ensureLaunchMetadata(req *LaunchAgentRequest) map[string]interface{} {
	if req.Metadata == nil {
		req.Metadata = make(map[string]interface{})
	}
	return req.Metadata
}
