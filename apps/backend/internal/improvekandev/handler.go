package improvekandev

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/common/githubhost"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/github"
	"github.com/kandev/kandev/internal/system/logbundle"
	"github.com/kandev/kandev/internal/system/storage/tempartifacts"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	taskservice "github.com/kandev/kandev/internal/task/service"
)

// remoteResolver resolves a local repo's origin remote into provider/owner/name.
// Injectable so tests can avoid touching real git directories.
type remoteResolver func(localPath string) (provider, owner, name string)

// Constants identifying the canonical kandev repository and the workflow
// template loaded from apps/backend/config/workflows/improve-kandev.yml.
const (
	repoCloneURL  = "https://github.com/kdlbs/kandev"
	repoOwner     = "kdlbs"
	repoName      = "kandev"
	repoProvider  = "github"
	defaultBranch = "main"

	improveTemplateID   = "improve-kandev"
	improveWorkflowName = "Improve Kandev"
	improveWorkflowDesc = "Hidden workflow for filing improvements via the in-app entry point."

	issueTemplateID   = "report-kandev-issue"
	issueWorkflowName = "Report Kandev Issue"
	issueWorkflowDesc = "Hidden workflow for publishing a kdlbs/kandev issue without changing code."

	// improveWorkspaceName aliases the canonical identity in task/models so
	// every guard and the bootstrap agree on the exact name.
	improveWorkspaceName = taskmodels.WorkspaceNameImproveKandev
	improveWorkspaceDesc = "Dedicated workspace for Improve Kandev contribution tasks, isolated from regular work."

	// errorKey is the JSON key every error response body uses.
	errorKey = "error"
)

// Cloner is the minimal subset of repoclone.Cloner the bootstrap endpoint uses.
// Defined as an interface so tests can substitute a fake without network access.
type Cloner interface {
	EnsureWorkspaceCloned(
		ctx context.Context,
		workspaceID, provider, cloneURL, owner, name string,
	) (string, error)
}

// GitHubWorkspaceCopier copies a workspace's GitHub connection onto another
// workspace. Implemented by the github service; nil disables the copy.
type GitHubWorkspaceCopier interface {
	CopyWorkspaceConnectionToWorkspace(ctx context.Context, srcWorkspaceID, dstWorkspaceID string) error
}

// ManagedGitHubForkProber is the workspace-scoped provider capability used
// when task credentials are managed. It must resolve the same automation
// identity that will receive the task's credential leases.
type ManagedGitHubForkProber interface {
	DescribeTaskGitCredentialPolicy(ctx context.Context, workspaceID string) (github.TaskGitCredentialPolicy, error)
	ProbeContributionForkCapabilityForWorkspace(
		ctx context.Context,
		workspaceID, owner, repo string,
	) (github.ContributionForkResolution, error)
}

// DefaultWorkspaceResolver resolves the workspace whose GitHub configuration
// the dedicated workspace inherits on creation (active workspace in user
// settings → first-created workspace → literal "default").
type DefaultWorkspaceResolver func(ctx context.Context) (string, error)

// Handler exposes the improve-kandev HTTP endpoints.
type Handler struct {
	workflowMu sync.Mutex
	taskSvc    *taskservice.Service
	cloner     Cloner
	log        *logger.Logger
	logBundles diagnosticBundleService
	// ghCopier copies the default workspace's GitHub connection onto the
	// dedicated workspace when bootstrap creates it. Nil disables the copy.
	ghCopier GitHubWorkspaceCopier
	// defaultWorkspaceResolver picks the source workspace for the copy. Nil
	// disables the copy.
	defaultWorkspaceResolver DefaultWorkspaceResolver
	// gh resolves the authenticated user's login and write access. Defaults
	// to a gh-CLI shell-out; tests can substitute a fake.
	gh GitHubInfo
	// resolveRemote resolves a local repo path's origin remote. Defaults to
	// service.ResolveGitRemoteProvider; tests can substitute a fake.
	resolveRemote remoteResolver
	managedGitHub ManagedGitHubForkProber
	tempArtifacts *tempartifacts.Registry
	bootstrapJobs *bootstrapJobManager
}

type diagnosticBundleService interface {
	OpenArchive(owner, id string) (*os.File, logbundle.JobView, error)
}

// NewHandler constructs a Handler. version is embedded into bundle metadata.
func NewHandler(
	taskSvc *taskservice.Service,
	cloner Cloner,
	ghCopier GitHubWorkspaceCopier,
	defaultWorkspaceResolver DefaultWorkspaceResolver,
	version string,
	log *logger.Logger,
) *Handler {
	_ = version
	return &Handler{
		taskSvc:                  taskSvc,
		cloner:                   cloner,
		log:                      log,
		ghCopier:                 ghCopier,
		defaultWorkspaceResolver: defaultWorkspaceResolver,
		gh:                       newDefaultGitHubInfo(),
		resolveRemote:            taskservice.ResolveGitRemoteProvider,
		bootstrapJobs:            newBootstrapJobManager(),
	}
}

func (h *Handler) SetLogBundles(service diagnosticBundleService) {
	h.logBundles = service
}

func (h *Handler) SetTemporaryArtifactRegistry(registry *tempartifacts.Registry) {
	h.tempArtifacts = registry
}

func (h *Handler) SetManagedGitHubForkProber(prober ManagedGitHubForkProber) {
	h.managedGitHub = prober
}

// RegisterRoutes registers the bootstrap and diagnostic-bundle lease endpoints.
func RegisterRoutes(router *gin.Engine, h *Handler) {
	if h == nil {
		return
	}
	api := router.Group("/api/v1/system/improve-kandev")
	api.POST("/bootstrap", h.httpBootstrap)
	api.GET("/bootstrap/:id", h.httpBootstrapStatus)
	api.POST("/bundle/lease", h.httpLeaseBundle)
}

// BootstrapRequest is the JSON body for POST /bootstrap.
type BootstrapRequest struct {
	// WorkspaceID is the fallback workspace (the user's active workspace) used
	// when the dedicated Improve Kandev workspace does not exist and the user
	// declines to create it (CreateWorkspace=false). It is ignored when the
	// dedicated workspace exists or is being created.
	WorkspaceID string `json:"workspace_id,omitempty"`
	// CreateWorkspace opts into creating the dedicated Improve Kandev
	// workspace when it does not exist (surfaced to the user as a checkbox in
	// the dialog). When false and the workspace is missing, bootstrap falls
	// back to WorkspaceID (legacy behavior).
	CreateWorkspace bool `json:"create_workspace,omitempty"`
	// Async returns a job ID before repository probes or cloning begin.
	Async bool `json:"async,omitempty"`
}

// ForkStatus reports the result of the bootstrap fork-capability probe. The
// frontend uses it to surface a clear error before the user invests time in
// drafting a contribution that the GitHub side will block.
type ForkStatus string

const (
	// ForkStatusWritable: user has push access on the upstream repo, no fork
	// is needed.
	ForkStatusWritable ForkStatus = "writable"
	// ForkStatusReady: the workspace identity has a verified fork in the
	// canonical repository's fork network, so the PR step can push to it
	// without forking again.
	ForkStatusReady ForkStatus = "ready"
	// ForkStatusCreatable: the managed human automation identity can create
	// its exact fork during task creation.
	ForkStatusCreatable ForkStatus = "creatable"
	// ForkStatusBlockedEMU: the authenticated user looks like an Enterprise
	// Managed User. EMU accounts cannot fork repositories outside their
	// owning enterprise, so the contribution flow will fail at the PR step.
	ForkStatusBlockedEMU ForkStatus = "blocked_emu"
	// ForkStatusBlockedManaged means the selected workspace automation
	// connection cannot prove or prepare a safe destination.
	ForkStatusBlockedManaged ForkStatus = "blocked_managed"
	// ForkStatusUnknown: bootstrap could not determine fork eligibility
	// (e.g., gh CLI lookup failed). Frontend should proceed and rely on the
	// PR step to surface any errors.
	ForkStatusUnknown ForkStatus = "unknown"
)

// BootstrapResponse describes the artifacts the dialog needs to submit a task.
type BootstrapResponse struct {
	// WorkspaceID is the dedicated Improve Kandev workspace the task must be
	// created in.
	WorkspaceID     string     `json:"workspace_id"`
	RepositoryID    string     `json:"repository_id"`
	WorkflowID      string     `json:"workflow_id"`
	IssueWorkflowID string     `json:"issue_workflow_id"`
	Branch          string     `json:"branch"`
	BundleDir       string     `json:"bundle_dir"`
	BundleFile      string     `json:"bundle_file"`
	GitHubLogin     string     `json:"github_login"`
	HasWriteAccess  bool       `json:"has_write_access"`
	ForkStatus      ForkStatus `json:"fork_status"`
	ForkReasonCode  string     `json:"fork_reason_code,omitempty"`
}

func (h *Handler) httpBootstrap(c *gin.Context) {
	identity, ok := authn.FromGin(c)
	if !ok || identity.UserID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{errorKey: "authentication required"})
		return
	}
	var req BootstrapRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{errorKey: "invalid payload"})
		return
	}
	if req.Async {
		c.Header("Cache-Control", "no-store")
		jobID, err := h.bootstrapJobs.start(identity, func(ctx context.Context) (*BootstrapResponse, string) {
			return h.prepareBootstrap(ctx, identity, req)
		})
		if err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{errorKey: err.Error()})
			return
		}
		c.JSON(http.StatusAccepted, gin.H{"job_id": jobID})
		return
	}

	response, publicError := h.prepareBootstrap(c.Request.Context(), identity, req)
	if publicError != "" {
		c.JSON(http.StatusInternalServerError, gin.H{errorKey: publicError})
		return
	}
	c.JSON(http.StatusOK, response)
}

func (h *Handler) httpBootstrapStatus(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	identity, ok := authn.FromGin(c)
	if !ok || identity.UserID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{errorKey: "authentication required"})
		return
	}
	snapshot, ok := h.bootstrapJobs.get(c.Param("id"), ownerForIdentity(identity))
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{errorKey: "not found"})
		return
	}
	if snapshot.pending {
		c.JSON(http.StatusAccepted, gin.H{"job_id": c.Param("id")})
		return
	}
	if snapshot.publicError != "" {
		c.JSON(http.StatusInternalServerError, gin.H{errorKey: snapshot.publicError})
		return
	}
	if snapshot.response == nil {
		c.JSON(http.StatusInternalServerError, gin.H{errorKey: "bootstrap preparation failed"})
		return
	}
	if err := h.taskSvc.AuthorizeWorkspaceAccess(c.Request.Context(), snapshot.response.WorkspaceID); err != nil {
		c.JSON(http.StatusNotFound, gin.H{errorKey: "not found"})
		return
	}
	c.JSON(http.StatusOK, snapshot.response)
}

// prepareBootstrap contains the original synchronous setup so both HTTP
// contracts return the same artifacts and safe failure messages.
func (h *Handler) prepareBootstrap(
	ctx context.Context,
	identity authn.Identity,
	req BootstrapRequest,
) (*BootstrapResponse, string) {
	workspace, err := h.ensureImproveWorkspace(ctx, req.CreateWorkspace, req.WorkspaceID)
	if err != nil {
		h.log.Error("improve-kandev: dedicated workspace resolution failed", zap.Error(err))
		return nil, "failed to resolve the Improve Kandev workspace"
	}
	workspaceID := workspace.ID

	access := h.resolveGitHubAccessForWorkspace(ctx, workspaceID)
	repo, err := h.resolveOrCloneRepo(ctx, workspaceID, access)
	if err != nil {
		h.log.Error("improve-kandev: repository upsert failed", zap.Error(err))
		return nil, "failed to register kandev repository"
	}

	workflow, issueWorkflow, err := h.ensureWorkflows(ctx, workspaceID)
	if err != nil {
		h.log.Error("improve-kandev: workflow provisioning failed", zap.Error(err))
		return nil, "failed to ensure improve-kandev workflows"
	}

	dir, err := h.createBundleDir(ctx, identity.UserID)
	if err != nil {
		h.log.Error("improve-kandev: bundle dir creation failed", zap.Error(err))
		return nil, "failed to create bundle dir"
	}
	return &BootstrapResponse{
		WorkspaceID:     workspaceID,
		RepositoryID:    repo.ID,
		WorkflowID:      workflow.ID,
		IssueWorkflowID: issueWorkflow.ID,
		Branch:          defaultBranch,
		BundleDir:       dir,
		BundleFile:      filepath.Join(dir, diagnosticFileName),
		GitHubLogin:     access.login,
		HasWriteAccess:  access.hasWrite,
		ForkStatus:      access.forkStatus,
		ForkReasonCode:  access.forkReasonCode,
	}, ""
}

func (h *Handler) Stop() error {
	if h.bootstrapJobs != nil {
		h.bootstrapJobs.stop()
	}
	return nil
}

func (h *Handler) ensureWorkflows(
	ctx context.Context,
	workspaceID string,
) (*taskmodels.Workflow, *taskmodels.Workflow, error) {
	h.workflowMu.Lock()
	defer h.workflowMu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	workflows, err := h.taskSvc.ListWorkflows(ctx, workspaceID, true)
	if err != nil {
		return nil, nil, err
	}
	workflow, err := h.ensureWorkflow(ctx, workspaceID, workflows, improveTemplateID, improveWorkflowName, improveWorkflowDesc)
	if err != nil {
		return nil, nil, err
	}
	issueWorkflow, err := h.ensureWorkflow(ctx, workspaceID, workflows, issueTemplateID, issueWorkflowName, issueWorkflowDesc)
	if err != nil {
		return nil, nil, err
	}
	return workflow, issueWorkflow, nil
}

func (h *Handler) createBundleDir(ctx context.Context, owner string) (string, error) {
	if h.tempArtifacts == nil {
		return createBundleDir(owner)
	}
	return createBundleDirWithRegistry(ctx, owner, h.tempArtifacts)
}

// ensureImproveWorkspace returns the dedicated Improve Kandev workspace.
//
//   - Exists (matched by exact name): returned as-is; create_workspace and
//     workspace_id are ignored.
//   - Missing + createWorkspace: created (kanban-bootstrapped), and the GitHub
//     connection from the user's default workspace is copied onto it
//     (best-effort). A creation failure re-reads the list to converge on a
//     workspace a concurrent bootstrap may have created.
//   - Missing + !createWorkspace: legacy fallback — returns the requested
//     fallbackWorkspaceID (the user's active workspace) so improve tasks land
//     there without a dedicated workspace.
func (h *Handler) ensureImproveWorkspace(ctx context.Context, createWorkspace bool, fallbackWorkspaceID string) (*taskmodels.Workspace, error) {
	findByName := func(workspaces []*taskmodels.Workspace) *taskmodels.Workspace {
		for _, workspace := range workspaces {
			if workspace != nil && workspace.Name == improveWorkspaceName {
				return workspace
			}
		}
		return nil
	}

	workspaces, err := h.taskSvc.ListWorkspaces(ctx)
	if err != nil {
		return nil, err
	}
	if workspace := findByName(workspaces); workspace != nil {
		return workspace, nil
	}

	if !createWorkspace {
		if fallbackWorkspaceID == "" {
			return nil, errors.New("workspace_id is required when the Improve Kandev workspace does not exist")
		}
		workspace, err := h.taskSvc.GetWorkspace(ctx, fallbackWorkspaceID)
		if err != nil {
			return nil, err
		}
		return workspace, nil
	}

	created, err := h.taskSvc.CreateWorkspace(ctx, &taskservice.CreateWorkspaceRequest{
		Name:        improveWorkspaceName,
		Description: improveWorkspaceDesc,
		// No Kanban bootstrap: the dedicated workspace only ever contains the
		// hidden Improve Kandev / Report Kandev Issue workflows, so its
		// workflow configuration must not show a default "Kanban" workflow.
	})
	if err == nil {
		// A concurrent bootstrap may have created another row with the same
		// name in the same instant (workspace names are not unique). Re-read
		// and converge on the deterministic first match so every caller agrees
		// on one workspace id; the duplicate row is left to the next bootstrap
		// to ignore.
		if latest, listErr := h.taskSvc.ListWorkspaces(ctx); listErr == nil {
			if winner := findByName(latest); winner != nil {
				h.copyGitHubConnectionFromDefaultWorkspace(ctx, winner.ID)
				return winner, nil
			}
		}
		h.copyGitHubConnectionFromDefaultWorkspace(ctx, created.ID)
		return created, nil
	}

	latest, listErr := h.taskSvc.ListWorkspaces(ctx)
	if listErr == nil {
		if workspace := findByName(latest); workspace != nil {
			return workspace, nil
		}
	}
	return nil, err
}

// copyGitHubConnectionFromDefaultWorkspace copies the user's default
// workspace GitHub connection onto the newly created dedicated workspace.
// Best-effort: failures are logged, never fail bootstrap.
func (h *Handler) copyGitHubConnectionFromDefaultWorkspace(ctx context.Context, workspaceID string) {
	if h.ghCopier == nil || h.defaultWorkspaceResolver == nil {
		return
	}
	srcWorkspaceID, err := h.defaultWorkspaceResolver(ctx)
	if err != nil || srcWorkspaceID == "" {
		if err != nil {
			h.log.Warn("improve-kandev: default workspace resolution failed; skipping GitHub connection copy", zap.Error(err))
		}
		return
	}
	if err := h.ghCopier.CopyWorkspaceConnectionToWorkspace(ctx, srcWorkspaceID, workspaceID); err != nil {
		h.log.Warn("improve-kandev: GitHub connection copy failed; improve workspace starts without one", zap.Error(err))
	}
}

// resolveOrCloneRepo returns the workspace's kandev repository, preferring an
// existing entry — even one the user added themselves with no provider info —
// over cloning a managed copy into ~/.kandev/repos. Order:
//  1. Match by provider info (workspace + github + kdlbs + kandev).
//  2. Match by scanning workspace repos whose origin remote resolves to
//     kdlbs/kandev; backfill provider info on the match.
//  3. Fall back to cloning into the managed location and registering it.
func (h *Handler) resolveOrCloneRepo(ctx context.Context, workspaceID string, access githubAccess) (*taskmodels.Repository, error) {
	if existing, err := h.taskSvc.GetRepositoryByProviderInfo(ctx, workspaceID, repoProvider, "https://github.com", repoOwner, repoName); err != nil {
		return nil, err
	} else if existing != nil {
		if err := h.ensureKandevProviderRepoID(ctx, existing, access); err != nil {
			return nil, err
		}
		if !repositoryCheckoutExists(existing.LocalPath) {
			if h.cloner == nil {
				return nil, errors.New("kandev repository checkout is missing and no cloner is available")
			}
			localPath, err := h.cloner.EnsureWorkspaceCloned(
				ctx, workspaceID, repoProvider, repoCloneURL, repoOwner, repoName,
			)
			if err != nil {
				return nil, err
			}
			if _, err := h.taskSvc.UpdateRepository(ctx, existing.ID, &taskservice.UpdateRepositoryRequest{LocalPath: &localPath}); err != nil {
				return nil, err
			}
			existing.LocalPath = localPath
		}
		return existing, nil
	}

	repos, err := h.taskSvc.ListRepositories(ctx, workspaceID)
	if err != nil {
		// Listing failed — log and fall through to clone path; we'd rather
		// risk a duplicate than fail the bootstrap entirely.
		h.log.Warn("improve-kandev: list repositories failed; falling back to clone", zap.Error(err))
	} else if match := findKandevRepoByLocalRemote(repos, h.resolveRemote); match != nil {
		if err := h.backfillKandevProviderInfo(ctx, match, access); err != nil {
			return nil, err
		}
		return match, nil
	}

	localPath, err := h.cloner.EnsureWorkspaceCloned(
		ctx, workspaceID, repoProvider, repoCloneURL, repoOwner, repoName,
	)
	if err != nil {
		return nil, err
	}
	repo, _, err := h.taskSvc.FindOrCreateRepository(ctx, &taskservice.FindOrCreateRepositoryRequest{
		WorkspaceID:    workspaceID,
		Provider:       repoProvider,
		ProviderHost:   "https://github.com",
		ProviderRepoID: access.providerRepoID,
		ProviderOwner:  repoOwner,
		ProviderName:   repoName,
		DefaultBranch:  defaultBranch,
		LocalPath:      localPath,
	})
	return repo, err
}

func repositoryCheckoutExists(localPath string) bool {
	if localPath == "" {
		return false
	}
	info, err := os.Stat(filepath.Join(localPath, ".git"))
	return err == nil && (info.IsDir() || info.Mode().IsRegular())
}

// findKandevRepoByLocalRemote returns the first repo with a local path whose
// origin remote resolves to kdlbs/kandev. Skips rows that already declare
// non-matching provider info to avoid hijacking unrelated entries.
func findKandevRepoByLocalRemote(repos []*taskmodels.Repository, resolve remoteResolver) *taskmodels.Repository {
	if resolve == nil {
		return nil
	}
	for _, r := range repos {
		if r == nil || r.LocalPath == "" {
			continue
		}
		if r.Provider != "" && (r.Provider != repoProvider || r.ProviderOwner != repoOwner || r.ProviderName != repoName) {
			continue
		}
		p, o, n := resolve(r.LocalPath)
		if p == repoProvider && o == repoOwner && n == repoName {
			return r
		}
	}
	return nil
}

// backfillKandevProviderInfo fills missing provider/owner/name on an existing
// repo so subsequent lookups by provider info hit the fast path. Failures are
// logged but non-fatal — we still return the matched repo to the caller.
func (h *Handler) backfillKandevProviderInfo(ctx context.Context, repo *taskmodels.Repository, access githubAccess) error {
	if err := h.ensureKandevProviderRepoID(ctx, repo, access); err != nil {
		return err
	}
	if repo.Provider == repoProvider && repo.ProviderHost == "https://github.com" &&
		repo.ProviderOwner == repoOwner && repo.ProviderName == repoName {
		return nil
	}
	provider, providerHost, owner, name := repoProvider, "https://github.com", repoOwner, repoName
	branch := repo.DefaultBranch
	if branch == "" {
		branch = defaultBranch
	}
	if _, err := h.taskSvc.UpdateRepository(ctx, repo.ID, &taskservice.UpdateRepositoryRequest{
		Provider:      &provider,
		ProviderHost:  &providerHost,
		ProviderOwner: &owner,
		ProviderName:  &name,
		DefaultBranch: &branch,
	}); err != nil {
		h.log.Warn("improve-kandev: backfill provider info failed",
			zap.String("repository_id", repo.ID), zap.Error(err))
		return nil
	}
	repo.Provider = provider
	repo.ProviderHost = providerHost
	repo.ProviderOwner = owner
	repo.ProviderName = name
	repo.DefaultBranch = branch
	return nil
}

func (h *Handler) ensureKandevProviderRepoID(
	ctx context.Context,
	repo *taskmodels.Repository,
	access githubAccess,
) error {
	providerRepoID := strings.TrimSpace(access.providerRepoID)
	legacyForkRepoID := strings.TrimSpace(access.legacyForkRepoID)
	if repo == nil || providerRepoID == "" {
		return nil
	}
	if currentID := strings.TrimSpace(repo.ProviderRepoID); currentID != "" &&
		currentID != providerRepoID && currentID != legacyForkRepoID {
		return errors.New("kdlbs/kandev provider identity changed; refusing to reuse the repository row")
	}
	if strings.TrimSpace(repo.ProviderRepoID) == providerRepoID {
		return nil
	}
	updated, err := h.taskSvc.UpdateRepository(ctx, repo.ID, &taskservice.UpdateRepositoryRequest{
		ProviderRepoID:    &providerRepoID,
		ExpectedUpdatedAt: &repo.UpdatedAt,
	})
	if errors.Is(err, repoerrors.ErrTaskVersionConflict) {
		return h.retryKandevProviderRepoIDUpdate(ctx, repo, providerRepoID, legacyForkRepoID)
	}
	if err != nil {
		return fmt.Errorf("backfill kdlbs/kandev provider ID: %w", err)
	}
	*repo = *updated
	return nil
}

func (h *Handler) retryKandevProviderRepoIDUpdate(
	ctx context.Context,
	repo *taskmodels.Repository,
	providerRepoID, legacyForkRepoID string,
) error {
	latest, err := h.taskSvc.GetRepository(ctx, repo.ID)
	if err != nil {
		return fmt.Errorf("re-read kdlbs/kandev repository after identity update conflict: %w", err)
	}
	if latest == nil {
		return errors.New("kdlbs/kandev repository disappeared during identity update")
	}
	if strings.TrimSpace(latest.ProviderRepoID) == providerRepoID {
		*repo = *latest
		return nil
	}
	if !matchesKandevRepositoryIdentity(latest, repo) {
		return errors.New("kdlbs/kandev repository identity changed during provider ID update")
	}
	if currentID := strings.TrimSpace(latest.ProviderRepoID); currentID != "" &&
		currentID != providerRepoID && currentID != legacyForkRepoID {
		return errors.New("kdlbs/kandev provider identity changed; refusing to reuse the repository row")
	}
	updated, err := h.taskSvc.UpdateRepository(ctx, repo.ID, &taskservice.UpdateRepositoryRequest{
		ProviderRepoID:    &providerRepoID,
		ExpectedUpdatedAt: &latest.UpdatedAt,
	})
	if err != nil {
		return fmt.Errorf("backfill kdlbs/kandev provider ID after concurrent edit: %w", err)
	}
	*repo = *updated
	return nil
}

func matchesKandevRepositoryIdentity(repo, expected *taskmodels.Repository) bool {
	if !hasCompatibleKandevRepositoryMetadata(repo) || !matchesKandevRepositorySnapshot(repo, expected) {
		return false
	}
	if repo.ProviderHost == "" {
		return true
	}
	host, err := githubhost.Parse(repo.ProviderHost)
	return err == nil && host.IsPublic()
}

func hasCompatibleKandevRepositoryMetadata(repo *taskmodels.Repository) bool {
	return repo != nil &&
		(repo.Provider == "" || repo.Provider == repoProvider) &&
		(repo.ProviderOwner == "" || strings.EqualFold(repo.ProviderOwner, repoOwner)) &&
		(repo.ProviderName == "" || strings.EqualFold(repo.ProviderName, repoName))
}

func matchesKandevRepositorySnapshot(repo, expected *taskmodels.Repository) bool {
	return repo != nil && expected != nil &&
		repo.WorkspaceID == expected.WorkspaceID && repo.Provider == expected.Provider &&
		strings.EqualFold(repo.ProviderHost, expected.ProviderHost) &&
		strings.EqualFold(repo.ProviderOwner, expected.ProviderOwner) &&
		strings.EqualFold(repo.ProviderName, expected.ProviderName)
}

// githubAccess is the resolved bootstrap GitHub state.
type githubAccess struct {
	login            string
	hasWrite         bool
	forkStatus       ForkStatus
	forkReasonCode   string
	providerRepoID   string
	legacyForkRepoID string
}

// resolveGitHubAccess resolves the authenticated user's login, push access,
// and a fork-capability hint. Failures are logged at debug level and return
// safe defaults so bootstrap never fails on gh issues; the frontend treats
// ForkStatusUnknown as "proceed and rely on the PR step".
func (h *Handler) resolveGitHubAccess(ctx context.Context) githubAccess {
	out := githubAccess{forkStatus: ForkStatusUnknown}
	if h.gh == nil {
		return out
	}
	providerRepoID, err := h.gh.GetRepositoryID(ctx, repoOwner, repoName)
	if err != nil {
		h.log.Debug("improve-kandev: canonical repository ID lookup failed", zap.Error(err))
	} else {
		out.providerRepoID = providerRepoID
	}
	login, err := h.gh.GetAuthenticatedLogin(ctx)
	if err != nil {
		h.log.Debug("improve-kandev: gh login lookup failed", zap.Error(err))
		return out
	}
	out.login = login
	hasWrite, err := h.gh.HasRepoWriteAccess(ctx, repoOwner, repoName)
	if err != nil {
		h.log.Debug("improve-kandev: gh write-access check failed", zap.Error(err))
		return out
	}
	out.hasWrite = hasWrite
	if hasWrite {
		out.forkStatus = ForkStatusWritable
		return out
	}
	hasFork, err := h.gh.UserHasFork(ctx, login, repoName)
	if err != nil {
		h.log.Debug("improve-kandev: gh fork lookup failed", zap.Error(err))
		return out
	}
	if hasFork {
		out.forkStatus = ForkStatusReady
		return out
	}
	if isEMULogin(login) {
		out.forkStatus = ForkStatusBlockedEMU
		out.forkReasonCode = string(ForkReasonAccountCannotFork)
	}
	return out
}

func (h *Handler) resolveGitHubAccessForWorkspace(ctx context.Context, workspaceID string) githubAccess {
	if h.managedGitHub == nil {
		return h.resolveGitHubAccess(ctx)
	}
	policy, err := h.managedGitHub.DescribeTaskGitCredentialPolicy(ctx, workspaceID)
	if err != nil {
		return githubAccess{
			forkStatus:     ForkStatusBlockedManaged,
			forkReasonCode: string(managedForkErrorReasonCode(err)),
		}
	}
	if policy.Mode != github.TaskGitCredentialsModeManaged {
		return h.resolveGitHubAccess(ctx)
	}
	result, err := h.managedGitHub.ProbeContributionForkCapabilityForWorkspace(
		ctx, workspaceID, repoOwner, repoName,
	)
	out := githubAccess{
		login:          result.ActorLogin,
		forkStatus:     ForkStatusBlockedManaged,
		providerRepoID: providerRepositoryID(result.Repository),
	}
	if result.Status == github.ContributionForkStatusReady {
		if !isCanonicalImproveKandevDestination(result.Destination) {
			out.providerRepoID = ""
			out.forkReasonCode = string(ForkReasonForkConflict)
			return out
		}
		out.providerRepoID = result.Destination.SourceRepository.ProviderID
	}
	if err != nil {
		out.forkReasonCode = string(managedForkErrorReasonCode(err))
		return out
	}
	if result.Status == github.ContributionForkStatusReady {
		out.legacyForkRepoID = result.Destination.TargetRepository.ProviderID
	}
	switch result.Status {
	case github.ContributionForkStatusDirectWrite:
		out.hasWrite = true
		out.forkStatus = ForkStatusWritable
	case github.ContributionForkStatusReady:
		out.forkStatus = ForkStatusReady
	case github.ContributionForkStatusCreatable:
		out.forkStatus = ForkStatusCreatable
	default:
		out.forkReasonCode = string(managedForkErrorReasonCode(errors.New("managed GitHub fork capability is blocked")))
	}
	return out
}

func isCanonicalImproveKandevDestination(destination *taskmodels.ContributionDestination) bool {
	if destination == nil || destination.Validate() != nil ||
		!strings.EqualFold(destination.SourceRepository.Path, repoOwner+"/"+repoName) {
		return false
	}
	sourceHost, err := githubhost.Parse(destination.SourceRepository.Host)
	if err != nil || !sourceHost.IsPublic() {
		return false
	}
	targetHost, err := githubhost.Parse(destination.TargetRepository.Host)
	return err == nil && targetHost.IsPublic() && sourceHost == targetHost
}

type ForkReasonCode string

const (
	ForkReasonAccountCannotFork  ForkReasonCode = "account_cannot_fork"
	ForkReasonAppUnsupported     ForkReasonCode = "app_unsupported"
	ForkReasonForkConflict       ForkReasonCode = "fork_conflict"
	ForkReasonForkNotWritable    ForkReasonCode = "fork_not_writable"
	ForkReasonForkNotReady       ForkReasonCode = "fork_not_ready"
	ForkReasonManagedUnavailable ForkReasonCode = "managed_unavailable"
)

func managedForkErrorReasonCode(err error) ForkReasonCode {
	switch {
	case errors.Is(err, github.ErrContributionForkAppUnsupported):
		return ForkReasonAppUnsupported
	case errors.Is(err, github.ErrContributionForkConflict):
		return ForkReasonForkConflict
	case errors.Is(err, github.ErrContributionForkNotWritable):
		return ForkReasonForkNotWritable
	case errors.Is(err, github.ErrContributionForkNotReady):
		return ForkReasonForkNotReady
	default:
		return ForkReasonManagedUnavailable
	}
}

func providerRepositoryID(repository *github.GitHubRepository) string {
	if repository == nil || repository.ID <= 0 {
		return ""
	}
	return strconv.FormatInt(repository.ID, 10)
}

// ensureWorkflow finds or creates a hidden Improve Kandev workflow in the
// given workspace. Idempotent: matches by WorkflowTemplateID.
func (h *Handler) ensureWorkflow(
	ctx context.Context,
	workspaceID string,
	existing []*taskmodels.Workflow,
	templateID string,
	name string,
	description string,
) (*taskmodels.Workflow, error) {
	workflow, err := h.findAndHealWorkflow(ctx, existing, templateID)
	if err != nil {
		return nil, err
	}
	if workflow != nil {
		return workflow, nil
	}
	tmplID := templateID
	created, err := h.taskSvc.CreateWorkflow(ctx, &taskservice.CreateWorkflowRequest{
		WorkspaceID:        workspaceID,
		Name:               name,
		Description:        description,
		WorkflowTemplateID: &tmplID,
		Hidden:             true,
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}

func (h *Handler) findAndHealWorkflow(
	ctx context.Context,
	workflows []*taskmodels.Workflow,
	templateID string,
) (*taskmodels.Workflow, error) {
	for _, workflow := range workflows {
		if workflow.WorkflowTemplateID == nil || *workflow.WorkflowTemplateID != templateID {
			continue
		}
		if err := h.taskSvc.EnsureWorkflowTemplateSteps(ctx, workflow.ID, templateID); err != nil {
			return nil, err
		}
		// Heal records created before the workflow honored Hidden on insert.
		// Best-effort: a DB failure here must not block the caller from getting
		// their workflow ID, since the workflow itself is already usable.
		if !workflow.Hidden {
			if err := h.taskSvc.SetWorkflowHidden(ctx, workflow.ID, true); err != nil {
				h.log.Warn("improve-kandev: failed to heal hidden flag on stale record",
					zap.String("workflow_id", workflow.ID), zap.Error(err))
			} else {
				workflow.Hidden = true
			}
		}
		return workflow, nil
	}
	return nil, nil
}

const maxLeasedBundleBytes = int64(256 * 1024 * 1024)

type leaseBundleRequest struct {
	BundleDir string `json:"bundle_dir"`
	BundleID  string `json:"bundle_id"`
}

func (h *Handler) httpLeaseBundle(c *gin.Context) {
	identity, ok := authn.FromGin(c)
	if !ok || identity.UserID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{errorKey: "authentication required"})
		return
	}
	var req leaseBundleRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.BundleID == "" {
		c.JSON(http.StatusBadRequest, gin.H{errorKey: "invalid payload"})
		return
	}
	dir, err := validateBundleDir(req.BundleDir, identity.UserID)
	if err != nil {
		c.JSON(http.StatusForbidden, gin.H{errorKey: err.Error()})
		return
	}
	if h.logBundles == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{errorKey: "diagnostic bundles unavailable"})
		return
	}
	archive, view, err := h.logBundles.OpenArchive(identity.UserID, req.BundleID)
	if err != nil {
		c.JSON(http.StatusConflict, gin.H{errorKey: "diagnostic bundle is not ready"})
		return
	}
	defer func() { _ = archive.Close() }()

	path := filepath.Join(dir, diagnosticFileName)
	if err := leaseArchive(archive, path); err != nil {
		h.log.Error("improve-kandev: diagnostic bundle lease failed", zap.Error(err))
		status := http.StatusInternalServerError
		if errors.Is(err, errBundleTooLarge) {
			status = http.StatusRequestEntityTooLarge
		}
		c.JSON(status, gin.H{errorKey: "failed to lease diagnostic bundle"})
		return
	}
	time.AfterFunc(bundleLeaseAge, func() { _ = os.Remove(path) })
	c.JSON(http.StatusOK, gin.H{
		"path": path, "status": view.Status, "sources": view.Sources,
	})
}

var errBundleTooLarge = errors.New("diagnostic bundle exceeds lease limit")

func leaseArchive(source io.Reader, path string) error {
	temp, err := os.CreateTemp(filepath.Dir(path), ".diagnostic-bundle-*.tmp")
	if err != nil {
		return err
	}
	tempPath := temp.Name()
	defer func() {
		_ = temp.Close()
		_ = os.Remove(tempPath)
	}()
	if err := temp.Chmod(0o600); err != nil {
		return err
	}
	written, err := io.Copy(temp, io.LimitReader(source, maxLeasedBundleBytes+1))
	if err != nil {
		return err
	}
	if written > maxLeasedBundleBytes {
		return errBundleTooLarge
	}
	if err := temp.Sync(); err != nil {
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(tempPath, path)
}
