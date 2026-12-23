package worktree

import (
	"context"
	"fmt"
	"time"

	"github.com/kandev/kandev/internal/repoclone"
	"github.com/kandev/kandev/internal/task/models"
)

// SyncProgressStatus represents the status of a base-branch sync progress event.
type SyncProgressStatus string

const (
	SyncProgressRunning   SyncProgressStatus = "running"
	SyncProgressCompleted SyncProgressStatus = "completed"
	SyncProgressFailed    SyncProgressStatus = "failed"
)

// SyncProgressEvent reports pre-worktree base-branch synchronization progress.
type SyncProgressEvent struct {
	StepName      string
	Status        SyncProgressStatus
	Output        string
	Error         string
	Warning       string
	WarningDetail string
}

// SyncProgressCallback is called when base-branch sync status changes.
type SyncProgressCallback func(event SyncProgressEvent)

// Worktree represents a Git worktree associated with a task.
type Worktree struct {
	// ID is the unique identifier for this worktree record.
	ID string `json:"id"`

	// SessionID is the task session associated with this worktree.
	SessionID string `json:"session_id,omitempty"`

	// TaskID is the ID of the task this worktree is associated with.
	// Multiple worktrees can exist for the same task (one per agent session).
	TaskID string `json:"task_id"`

	// TaskDirName is the stable task-root identity used by filesystem
	// ownership checks. It remains unchanged when a task environment changes
	// owners, so it is intentionally not part of the public JSON contract.
	TaskDirName string `json:"-"`

	// TaskEnvironmentID is the task environment that owns this worktree.
	// Physical worktree records live on task_environment_repos; sessions
	// reference the environment through task_sessions.task_environment_id.
	TaskEnvironmentID string `json:"task_environment_id,omitempty"`

	// RepositoryID is the ID of the repository this worktree belongs to.
	RepositoryID string `json:"repository_id"`

	// WorkspaceRelativePath and Position are internal canonical inventory placement.
	// Creation supplies them only for a new slot; existing slots retain their placement.
	WorkspaceRelativePath string `json:"-"`
	Position              int    `json:"-"`

	// BranchSlug, when set, disambiguates two worktrees that share a
	// (SessionID, RepositoryID) pair on different branches. Stored on
	// task_environment_repos so reuse lookups can scope by branch and not
	// collapse multi-branch tasks down to a single worktree.
	BranchSlug string `json:"branch_slug,omitempty"`

	// RepositoryPath is the local filesystem path to the main repository.
	// Stored for recreation if the worktree directory is lost.
	RepositoryPath string `json:"repository_path"`

	// SourceClonePath and SourceCommonDir identify the managed clone that owns
	// this linked worktree. They are internal recovery metadata.
	SourceClonePath string `json:"-"`
	SourceCommonDir string `json:"-"`

	// Path is the absolute filesystem path to the worktree directory.
	Path string `json:"path"`

	// Branch is the Git branch name checked out in this worktree.
	Branch string `json:"branch"`

	// CleanupHeadOID is the immutable checkout identity captured by the durable
	// task-cleanup snapshot. It is intentionally internal: ordinary worktree
	// callers do not need to provide it, while durable cleanup uses it to fail
	// closed if the recorded path or branch advanced before teardown.
	CleanupHeadOID string `json:"-"`

	// CleanupHeadOIDUnavailable indicates that the current durable cleanup
	// snapshot intentionally omitted this worktree's commit identity. It is
	// internal provenance, so it is rebuilt when a snapshot is loaded.
	CleanupHeadOIDUnavailable bool `json:"-"`

	// BranchCompactedAt records that exact-SHA local-ref deletion completed.
	// A nil value keeps an interrupted archived candidate eligible for retry.
	BranchCompactedAt *time.Time `json:"-"`
	// BaseBranch is the branch this worktree was created from.
	BaseBranch string `json:"base_branch"`

	// BranchOwner identifies whether Kandev created the local branch ref. Only
	// refs with BranchOwnerManaged are candidates for terminal compaction.
	BranchOwner string `json:"-"`

	// IntegrationRef is the exact intended base/integration branch captured at
	// materialization time. Cleanup never guesses this value from branch names.
	IntegrationRef string `json:"-"`

	// RecoveryHeadSHA is the exact commit used to recreate a safely compacted
	// managed branch after archive/unarchive.
	RecoveryHeadSHA string `json:"-"`

	// Status indicates the current state of the worktree.
	// Valid values: active, merged, deleted
	Status string `json:"status"`

	// CreatedAt is when this worktree was created.
	CreatedAt time.Time `json:"created_at"`

	// UpdatedAt is when this worktree was last modified.
	UpdatedAt time.Time `json:"updated_at"`

	// MergedAt is when this worktree's branch was merged (if applicable).
	MergedAt *time.Time `json:"merged_at,omitempty"`

	// DeletedAt is when this worktree was deleted (if applicable).
	DeletedAt *time.Time `json:"deleted_at,omitempty"`

	// FetchWarning is a non-fatal warning from fetching the checkout branch.
	// Set when fetch from origin failed but a local branch was used as fallback.
	FetchWarning string `json:"fetch_warning,omitempty"`

	// FetchWarningDetail contains the raw git command output for debugging.
	// Shown as collapsible content alongside the user-friendly FetchWarning.
	FetchWarningDetail string `json:"fetch_warning_detail,omitempty"`

	// BaseBranchFallbackWarning is set when the requested base was unavailable
	// or could not be refreshed and the worktree used a verified local fallback.
	// Empty when the requested base was used after a successful refresh.
	BaseBranchFallbackWarning string `json:"base_branch_fallback_warning,omitempty"`

	// BaseBranchFallbackDetail mirrors FetchWarningDetail: a longer message
	// describing why the original branch was not used. Surfaced as collapsible
	// detail alongside BaseBranchFallbackWarning.
	BaseBranchFallbackDetail string `json:"base_branch_fallback_detail,omitempty"`

	// SetupScriptWarning is set when the repository's setup script failed.
	// Setup script failures are non-fatal: the worktree is kept and the agent
	// launches normally, but the failure is surfaced as a warning so the user
	// can fix it. Empty when the script succeeded or no script was configured.
	SetupScriptWarning string `json:"setup_script_warning,omitempty"`

	// SetupScriptWarningDetail mirrors FetchWarningDetail: a longer message
	// describing the setup-script failure. Surfaced as collapsible detail
	// alongside SetupScriptWarning.
	SetupScriptWarningDetail string `json:"setup_script_warning_detail,omitempty"`

	// CopiedFiles lists the relative paths of files copied from the source
	// repo into this worktree per the repository's CopyFiles spec. Populated
	// only on the in-memory record returned by Create — not persisted, since
	// it describes a one-shot launch action rather than worktree state. The
	// env preparer reads it to surface a "Copy ignored files" prepare step.
	CopiedFiles []string `json:"-"`

	// CopyFilesWarnings lists non-fatal warnings emitted while copying files
	// (e.g. missing patterns, traversal-rejected paths). Like CopiedFiles,
	// this is in-memory only and read by the env preparer.
	CopyFilesWarnings []string `json:"-"`
}

// CreateRequest contains the parameters for creating a new worktree.
type CreateRequest struct {
	CheckoutOptions *models.RepositoryCheckoutOptions `json:"checkout_options,omitempty"`
	// TaskID is the unique task identifier (required).
	TaskID string

	// SessionID is the task session identifier (required for persistence).
	SessionID string

	// TaskEnvironmentID, when known, is the environment that owns the
	// worktree. The store falls back to resolving it from SessionID. During
	// initial launch materialization the environment does not exist yet and
	// persistence is deferred to the executor's environment transaction.
	TaskEnvironmentID string

	// ReuseRequired makes this an attach-only request. The supplied WorktreeID
	// must identify an active, valid worktree owned by this task/environment.
	// It is deliberately distinct from ordinary resume/recovery: no lookup
	// miss, invalid directory, or mismatched canonical record may create or
	// recreate a worktree in this mode.
	ReuseRequired bool

	// AllowBranchReplacement explicitly permits recovery to create a new branch
	// when the persisted worktree branch no longer exists. It is only set by the
	// user-selected resume-new-branch action; ordinary resume keeps the original
	// branch and returns ErrBranchUnrecoverable.
	AllowBranchReplacement bool

	// TaskTitle is the human-readable task title (optional).
	// If provided, it will be used to generate semantic worktree/branch names.
	// The title is sanitized and truncated to 20 characters.
	TaskTitle string

	// RepositoryID is the repository identifier (required).
	RepositoryID string

	// RepositoryPath is the local path to the main repository (required).
	RepositoryPath string

	// BaseBranch is the branch to base the worktree on (required).
	// Typically "main" or "master".
	BaseBranch string

	// RecoveryClaim carries the durable environment authority through the
	// recovery publication CAS. It is internal state and is never serialized
	// into a user-facing request.
	RecoveryClaim *models.TaskEnvironmentRecoveryClaim

	// RecoveryOperationID lets all repository slots in one admission share the
	// same restart-safe recovery record identity.
	RecoveryOperationID string

	// IntegrationRef is the verified branch against which terminal cleanup may
	// prove a managed branch fully integrated. Empty fails closed.
	IntegrationRef string

	// FallbackBaseBranch is an optional branch to retry with when BaseBranch
	// does not exist in the repository. Typically populated with the
	// repository's default_branch by the caller. It is only a candidate:
	// BaseBranchFallbackPolicy decides whether it may be used. When empty, a
	// missing BaseBranch returns ErrInvalidBaseBranch as before.
	FallbackBaseBranch string

	// BaseBranchFallbackPolicy controls whether an unresolved BaseBranch may
	// be replaced with FallbackBaseBranch or a discovered repository default.
	// Its zero value is strict: the selected base resolves exactly or
	// preparation fails. Only server-authored inherited or automatic-default
	// selections may opt into repository-default recovery.
	BaseBranchFallbackPolicy models.BaseBranchFallbackPolicy

	// CheckoutBranch is a branch to fetch from origin and check out directly in the
	// worktree. If the branch is already checked out in another worktree, a unique
	// fallback branch is created using the original name with a random suffix.
	CheckoutBranch string

	// PRNumber, when > 0, identifies the GitHub PR whose head ref should be
	// fetched into the local CheckoutBranch via the refs/pull/<N>/head refspec.
	// Required for fork PRs, whose branches only exist on the contributor's
	// fork — git fetch origin <branch> fails because origin (the base repo)
	// has no such ref. GitHub mirrors every PR head under refs/pull/<N>/head
	// on the base repo, so the refspec form works for same-repo and fork PRs
	// uniformly without needing to add the fork as a remote.
	PRNumber int

	// QualifiedPRBase is the validated provider target for a PR-linked
	// checkout. Its exact repository and branch take precedence over all
	// branch-only fallback behavior.
	QualifiedPRBase *models.PRBase

	// RemoteContribution identifies an existing provider contribution whose
	// source branch must be fetched from its own remote and verified by SHA.
	RemoteContribution      *models.RemoteContribution
	ContributionDestination *models.ContributionDestination

	// WorktreeBranchPrefix is the prefix to use for the worktree branch name.
	// If empty, the default prefix is used.
	WorktreeBranchPrefix string

	// WorktreeBranchTemplate is the template to use for the worktree branch name.
	// If empty, the default template is used.
	WorktreeBranchTemplate string

	// WorktreeBranchTicket is the external ticket value used by branch templates.
	WorktreeBranchTicket string

	// PullBeforeWorktree indicates whether to pull from remote before creating the worktree.
	PullBeforeWorktree bool

	// RemoteSyncHandled means the caller already refreshed origin through an
	// authenticated provider seam. Worktree creation must use local/remote-
	// tracking refs only and must not perform another network operation.
	RemoteSyncHandled bool

	// RefreshRepository is an optional provider-authenticated refresh deferred
	// until this request needs to materialize or recreate a worktree. A valid
	// reusable worktree must bypass it. On success, Create marks the refresh as
	// handled before selecting local refs.
	RefreshRepository func(context.Context) error

	// RefreshRepositoryWithState is the typed variant used by managed clones.
	// Only RemoteRefStateEmpty permits local empty-remote bootstrap; unknown
	// state remains fail-closed and follows the ordinary refresh rules.
	RefreshRepositoryWithState func(context.Context) (repoclone.RemoteRefState, error)

	// RemoteRefState is the result of the authenticated remote advertisement
	// used for this materialization.
	RemoteRefState repoclone.RemoteRefState

	// These fields are manager-internal state used when a provider refresh
	// fails after a local base was verified. They keep the original refresh
	// policy for checkout-branch materialization while preventing a second
	// unauthenticated base refresh.
	baseRefreshFallback        bool
	baseRefreshFallbackWarning string
	baseRefreshFallbackDetail  string

	// WorktreeID is the ID of an existing worktree to reuse (optional).
	// If provided and valid, the existing worktree is returned instead of creating a new one.
	WorktreeID string

	// TaskDirName is the semantic directory name for the task (e.g. "fix-bug_ab12").
	// When set together with RepoName, the worktree is placed at
	// ~/.kandev/tasks/{TaskDirName}/{RepoName}/ instead of ~/.kandev/worktrees/.
	TaskDirName string

	// WorkspaceID is persisted in the task-root ownership marker used by
	// install-wide workspace maintenance.
	WorkspaceID string

	// RepoName is the repository name used as subdirectory inside the task directory.
	// Only used when TaskDirName is also set.
	RepoName string

	// BranchSlug, when non-empty, suffixes the per-repo sibling directory so
	// the same repo can host multiple branches inside one task. Path becomes
	// ~/.kandev/tasks/{TaskDirName}/{RepoName}-{BranchSlug}/ — a sibling of
	// the primary {RepoName}/ entry, NOT nested under it (nesting would
	// break agentctl's sibling-based multi-repo detection). Callers must
	// derive a deterministic, filesystem-safe slug (see SanitizeBranchSlug).
	BranchSlug string

	// BranchIdentitySlug, when non-empty, is the stable branch key used for
	// reuse lookup, cache keys, and persisted task_environment_repos rows. It
	// may differ from BranchSlug when the primary branch keeps the flat path.
	BranchIdentitySlug string

	// WorkspaceRelativePath is an internal, server-validated path relative to
	// the owned task root. It is used for explicit nested attachments and must
	// never be populated from an arbitrary client path.
	WorkspaceRelativePath string

	// Position is the recorded ordering of a newly attached repository slot.
	Position int

	// ScriptEnv carries resolved executor-profile environment variables
	// (secrets already revealed) that must be exported into the repository
	// setup script's process environment — e.g. an npm auth token needed by
	// `npm install`. Merged with the install-managed script environment;
	// managed values such as GOCACHE take precedence on key collisions.
	// Transient per Create; never persisted on the Worktree record, so
	// secrets stay out of the DB.
	ScriptEnv map[string]string

	// CheckoutEnv contains only managed Git credentials and their scoped configuration.
	CheckoutEnv map[string]string

	// OnSyncProgress receives progress updates for pre-worktree branch sync.
	OnSyncProgress SyncProgressCallback

	// OnWorktreeCreationStarted fires after refresh and reuse checks, immediately
	// before materializing a new worktree.
	OnWorktreeCreationStarted func()

	// OnWorktreeCreated, when set, is invoked once the worktree directory has
	// been created and persisted (git worktree add succeeded) but BEFORE the
	// per-repo setup script runs. The env preparer uses it to complete the
	// "Create worktree" UI step so the setup script renders as a distinct,
	// subsequent step instead of overlapping it. The passed worktree already
	// carries any base-branch fallback warning. Called synchronously on the
	// Create goroutine; not invoked when an existing worktree is reused.
	OnWorktreeCreated func(*Worktree)
}

// Validate validates the create request.
func (r *CreateRequest) Validate() error {
	if r.TaskID == "" {
		return ErrWorktreeNotFound
	}
	if r.RepositoryPath == "" {
		return ErrRepoNotGit
	}
	if err := r.validateRemoteContribution(); err != nil {
		return err
	}
	if err := r.normalizeQualifiedPRBase(); err != nil {
		return err
	}
	if err := models.ValidatePRBaseContributionIdentity(r.QualifiedPRBase, r.RemoteContribution); err != nil {
		return fmt.Errorf("qualified PR base and contribution identity mismatch: %w", err)
	}
	if r.ContributionDestination != nil {
		if err := r.ContributionDestination.Validate(); err != nil {
			return fmt.Errorf("invalid contribution destination: %w", err)
		}
	}
	if r.BaseBranch == "" {
		// Default filling is only authorized for an inherited or automatic
		// selection. A strict request must name its base; adopting the
		// configured fallback would satisfy the unresolved selection with
		// another branch.
		if !r.BaseBranchFallbackPolicy.PermitsRepositoryDefaultSubstitution() || r.FallbackBaseBranch == "" {
			return ErrInvalidBaseBranch
		}
		r.BaseBranch = r.FallbackBaseBranch
	}
	return nil
}

func (r *CreateRequest) normalizeQualifiedPRBase() error {
	if r.QualifiedPRBase == nil {
		return nil
	}
	if err := r.QualifiedPRBase.Validate(); err != nil {
		return fmt.Errorf("invalid qualified PR base: %w", err)
	}
	target := r.QualifiedPRBase.Target
	if r.BaseBranch == "" {
		r.BaseBranch = target.TargetBranch
	}
	if r.BaseBranch != target.TargetBranch {
		return ErrInvalidBaseBranch
	}
	if r.PRNumber == 0 {
		r.PRNumber = target.Number
	}
	if r.PRNumber != target.Number {
		return fmt.Errorf("PR number does not match qualified base")
	}
	if r.CheckoutBranch == "" {
		r.CheckoutBranch = target.HeadBranch
	}
	if r.CheckoutBranch != target.HeadBranch {
		return fmt.Errorf("checkout branch does not match qualified PR head")
	}
	return nil
}

func (r *CreateRequest) validateRemoteContribution() error {
	if r.RemoteContribution == nil {
		return nil
	}
	if err := r.RemoteContribution.Validate(); err != nil {
		return fmt.Errorf("invalid remote contribution: %w", err)
	}
	if r.BaseBranch == "" {
		r.BaseBranch = r.RemoteContribution.BaseBranch
	} else if r.BaseBranch != r.RemoteContribution.BaseBranch {
		return ErrInvalidBaseBranch
	}
	if r.CheckoutBranch == "" {
		r.CheckoutBranch = r.RemoteContribution.HeadBranch
	} else if r.CheckoutBranch != r.RemoteContribution.HeadBranch {
		return fmt.Errorf("checkout branch does not match remote contribution")
	}
	return nil
}

// MergeRequest contains the parameters for merging a worktree's branch.
type MergeRequest struct {
	// TaskID identifies the worktree to merge.
	TaskID string

	// Method is the merge method: "merge", "squash", or "rebase".
	Method string

	// CleanupAfter indicates whether to delete the worktree after merging.
	CleanupAfter bool
}

// StatusActive is the status for an active, usable worktree.
const StatusActive = "active"

// StatusMerged is the status for a worktree whose branch has been merged.
const StatusMerged = "merged"

// StatusDeleted is the status for a deleted worktree.
const StatusDeleted = "deleted"
