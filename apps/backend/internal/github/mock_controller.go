package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
)

const defaultPRState = "open"

// MockController handles HTTP endpoints for controlling the MockClient in E2E tests.
type MockController struct {
	mock     *MockClient
	auth     *MockAuthState
	store    *Store
	eventBus bus.EventBus
	logger   *logger.Logger
	service  *Service
}

// NewMockController creates a new MockController.
func NewMockController(mock *MockClient, store *Store, eventBus bus.EventBus, svc *Service, log *logger.Logger) *MockController {
	auth := NewMockAuthState(mock)
	if svc != nil {
		auth = svc.enableMockAuth(mock)
	}
	return &MockController{mock: mock, auth: auth, store: store, eventBus: eventBus, service: svc, logger: log}
}

// RegisterRoutes registers all mock control HTTP routes.
func (c *MockController) RegisterRoutes(router *gin.Engine) {
	api := router.Group("/api/v1/github/mock")
	api.PUT("/user", c.setUser)
	api.POST("/prs", c.addPRs)
	api.POST("/issues", c.addIssues)
	api.POST("/orgs", c.addOrgs)
	api.POST("/repos", c.addRepos)
	api.PUT("/repository-details", c.setRepositoryDetails)
	api.POST("/repository-details", c.addRepositoryDetails)
	api.POST("/reviews", c.addReviews)
	api.POST("/comments", c.addComments)
	api.POST("/checks", c.addCheckRuns)
	api.POST("/files", c.addPRFiles)
	api.POST("/commits", c.addPRCommits)
	api.PUT("/pr-commits-failures", c.setPRCommitsFailures)
	api.PUT("/merge-outcomes", c.setMergeOutcome)
	api.PUT("/merge-queue", c.transitionMergeQueue)
	api.GET("/merge-attempts", c.listMergeAttempts)
	api.POST("/commit-details", c.addPRCommitDetail)
	api.POST("/branches", c.addBranches)
	api.POST("/repo-files", c.addRepoFiles)
	api.POST("/task-prs", c.associateTaskPR)
	api.POST("/task-prs/batch-refresh", c.refreshTaskPRBatch)
	api.POST("/pr-feedback", c.seedPRFeedback)
	api.POST("/workflow-runs", c.addWorkflowRuns)
	api.POST("/workflow-jobs", c.addWorkflowRunJobs)
	api.PUT("/auth-health", c.setAuthHealth)
	api.PUT("/workspace-connections/:workspaceId", c.setWorkspaceConnection)
	api.DELETE("/workspace-connections/:workspaceId", c.deleteWorkspaceConnection)
	api.PUT("/workspace-connections/:workspaceId/status", c.setWorkspaceConnectionStatus)
	api.PUT("/personal-connections/:workspaceId", c.setPersonalConnection)
	api.DELETE("/personal-connections/:workspaceId", c.deletePersonalConnection)
	api.PUT("/cli-accounts", c.setCLIAccounts)
	api.PUT("/app-registrations/:registrationId", c.setAppRegistration)
	api.PUT("/repos-unavailable", c.setReposUnavailable)
	api.DELETE("/reset", c.reset)
}

type mockWorkspaceConnectionRequest struct {
	GitHubHost               string                       `json:"github_host"`
	Source                   ConnectionSource             `json:"source"`
	Status                   ConnectionStatus             `json:"status"`
	Login                    string                       `json:"login"`
	InstallationID           *int64                       `json:"installation_id"`
	InstallationAccountLogin string                       `json:"installation_account_login"`
	InstallationAccountType  string                       `json:"installation_account_type"`
	AppRegistrationID        string                       `json:"app_registration_id"`
	Capabilities             map[GitHubAppCapability]bool `json:"capabilities"`
}

func (c *MockController) setWorkspaceConnection(ctx *gin.Context) {
	if c.store == nil || c.service == nil || c.auth == nil {
		ctx.JSON(http.StatusConflict, gin.H{errKey: "mock GitHub auth is unavailable"})
		return
	}
	workspaceID := strings.TrimSpace(ctx.Param("workspaceId"))
	var req mockWorkspaceConnectionRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		respondInvalidPayload(ctx)
		return
	}
	if req.Status == "" {
		req.Status = ConnectionStatusActive
	}
	if err := validateMockWorkspaceConnectionRequest(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{errKey: err.Error()})
		return
	}
	generation, err := c.store.GetWorkspaceConnectionCredentialGeneration(ctx.Request.Context(), workspaceID)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{errKey: err.Error()})
		return
	}
	connection := &WorkspaceConnection{
		WorkspaceID: workspaceID, Source: req.Source, GitHubHost: req.GitHubHost,
		Login: req.Login, InstallationID: req.InstallationID,
		InstallationAccountLogin: req.InstallationAccountLogin,
		InstallationAccountType:  req.InstallationAccountType,
		AppRegistrationID:        req.AppRegistrationID,
		Status:                   req.Status, CredentialGeneration: generation + 1,
	}
	if err := c.store.UpsertWorkspaceConnection(ctx.Request.Context(), connection); err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{errKey: err.Error()})
		return
	}
	if req.Capabilities == nil {
		c.auth.DeleteWorkspace(workspaceID)
	} else {
		c.auth.SetWorkspaceCapabilities(workspaceID, req.Capabilities)
	}
	c.service.invalidateWorkspaceCredential(workspaceID)
	ctx.JSON(http.StatusOK, gin.H{"connection": connection, "capabilities": c.auth.workspaceCapabilities(workspaceID)})
}

func validateMockWorkspaceConnectionRequest(req *mockWorkspaceConnectionRequest) error {
	if req != nil {
		host, err := connectionHost(req.GitHubHost)
		if err != nil {
			return err
		}
		req.GitHubHost = host.String()
	}
	if req == nil || !validMockConnectionSource(req.Source) || !validMockConnectionStatus(req.Status) {
		return errors.New(errMsgInvalidPayload)
	}
	switch req.Source {
	case ConnectionSourceGitHubAppInstallation:
		if req.InstallationID == nil || *req.InstallationID <= 0 {
			return errors.New("installation_id is required for GitHub App connections")
		}
		if strings.TrimSpace(req.InstallationAccountLogin) == "" {
			return errors.New("installation_account_login is required for GitHub App connections")
		}
		if strings.TrimSpace(req.AppRegistrationID) == "" {
			return errors.New("app_registration_id is required for GitHub App connections")
		}
		if req.InstallationAccountType == "" {
			req.InstallationAccountType = string(DeploymentAppOwnerOrganization)
		}
	case ConnectionSourcePAT, ConnectionSourceGHCLI:
		if strings.TrimSpace(req.Login) == "" {
			return errors.New("login is required for PAT and CLI connections")
		}
	}
	return nil
}

func validMockConnectionSource(source ConnectionSource) bool {
	switch source {
	case ConnectionSourcePAT, ConnectionSourceGHCLI, ConnectionSourceGitHubAppInstallation,
		ConnectionSourceLegacyShared:
		return true
	default:
		return false
	}
}

func validMockConnectionStatus(status ConnectionStatus) bool {
	switch status {
	case "", ConnectionStatusActive, ConnectionStatusInvalid, ConnectionStatusSuspended, ConnectionStatusRevoked:
		return true
	default:
		return false
	}
}

func (c *MockController) deleteWorkspaceConnection(ctx *gin.Context) {
	workspaceID := strings.TrimSpace(ctx.Param("workspaceId"))
	if c.service == nil {
		ctx.JSON(http.StatusConflict, gin.H{errKey: "mock GitHub auth is unavailable"})
		return
	}
	if err := c.service.DeleteWorkspaceConnection(ctx.Request.Context(), workspaceID); err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{errKey: err.Error()})
		return
	}
	c.auth.DeleteWorkspace(workspaceID)
	ctx.JSON(http.StatusOK, gin.H{"deleted": true})
}

func (c *MockController) setWorkspaceConnectionStatus(ctx *gin.Context) {
	var req struct {
		Status ConnectionStatus `json:"status"`
	}
	if err := ctx.ShouldBindJSON(&req); err != nil || req.Status == "" || !validMockConnectionStatus(req.Status) {
		respondInvalidPayload(ctx)
		return
	}
	workspaceID := strings.TrimSpace(ctx.Param("workspaceId"))
	connection, err := c.store.GetWorkspaceConnection(ctx.Request.Context(), workspaceID)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{errKey: err.Error()})
		return
	}
	if connection == nil {
		ctx.JSON(http.StatusNotFound, gin.H{errKey: "workspace connection not found"})
		return
	}
	connection.Status = req.Status
	connection.CredentialGeneration++
	if err := c.store.UpsertWorkspaceConnection(ctx.Request.Context(), connection); err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{errKey: err.Error()})
		return
	}
	c.service.invalidateWorkspaceCredential(workspaceID)
	ctx.JSON(http.StatusOK, connection)
}

func (c *MockController) setPersonalConnection(ctx *gin.Context) {
	var req struct {
		Login           string           `json:"login"`
		Status          ConnectionStatus `json:"status"`
		GitHubUserID    int64            `json:"github_user_id"`
		AccessExpiresAt time.Time        `json:"access_expires_at"`
	}
	if err := ctx.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Login) == "" ||
		req.GitHubUserID <= 0 ||
		(req.Status != ConnectionStatusActive && req.Status != ConnectionStatusInvalid && req.Status != ConnectionStatusRevoked) {
		respondInvalidPayload(ctx)
		return
	}
	workspaceID := strings.TrimSpace(ctx.Param("workspaceId"))
	workspace, err := c.store.GetWorkspaceConnection(ctx.Request.Context(), workspaceID)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{errKey: err.Error()})
		return
	}
	if workspace == nil || workspace.Source != ConnectionSourceGitHubAppInstallation ||
		strings.TrimSpace(workspace.AppRegistrationID) == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{errKey: "workspace GitHub App connection is required"})
		return
	}
	existing, err := c.store.GetUserConnection(ctx.Request.Context(), workspaceID, DefaultUserID)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{errKey: err.Error()})
		return
	}
	generation := int64(1)
	if existing != nil {
		generation = existing.CredentialGeneration + 1
	}
	connection := &UserConnection{
		WorkspaceID: workspaceID, UserID: DefaultUserID, AppRegistrationID: workspace.AppRegistrationID,
		Login:        req.Login,
		GitHubUserID: req.GitHubUserID, Status: req.Status, AccessExpiresAt: req.AccessExpiresAt,
		CredentialGeneration: generation,
	}
	if err := c.store.UpsertUserConnection(ctx.Request.Context(), connection); err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{errKey: err.Error()})
		return
	}
	c.service.invalidateWorkspaceCredential(workspaceID)
	ctx.JSON(http.StatusOK, connection)
}

func (c *MockController) deletePersonalConnection(ctx *gin.Context) {
	workspaceID := strings.TrimSpace(ctx.Param("workspaceId"))
	if err := c.store.DeleteUserConnection(ctx.Request.Context(), workspaceID, DefaultUserID); err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{errKey: err.Error()})
		return
	}
	c.service.invalidateWorkspaceCredential(workspaceID)
	ctx.JSON(http.StatusOK, gin.H{"deleted": true})
}

func (c *MockController) setCLIAccounts(ctx *gin.Context) {
	var req struct {
		Accounts []GHAccount `json:"accounts"`
	}
	if err := ctx.ShouldBindJSON(&req); err != nil {
		respondInvalidPayload(ctx)
		return
	}
	for _, account := range req.Accounts {
		if strings.TrimSpace(account.Host) == "" || strings.TrimSpace(account.Login) == "" {
			respondInvalidPayload(ctx)
			return
		}
	}
	c.auth.SetCLIAccounts(req.Accounts)
	ctx.JSON(http.StatusOK, gin.H{"accounts": req.Accounts})
}

func (c *MockController) setAppRegistration(ctx *gin.Context) {
	var req struct {
		GitHubHost  string `json:"github_host"`
		DisplayName string `json:"display_name"`
		AppID       int64  `json:"app_id"`
	}
	registrationID := strings.TrimSpace(ctx.Param("registrationId"))
	if err := ctx.ShouldBindJSON(&req); err != nil || registrationID == "" ||
		strings.TrimSpace(req.DisplayName) == "" || req.AppID <= 0 {
		respondInvalidPayload(ctx)
		return
	}
	if c.store == nil || c.service == nil || c.service.connectionSecrets == nil {
		ctx.JSON(http.StatusConflict, gin.H{errKey: "mock GitHub App storage is unavailable"})
		return
	}
	host, err := connectionHost(req.GitHubHost)
	if err != nil {
		respondInvalidPayload(ctx)
		return
	}
	now := time.Now().UTC()
	registration := &AppRegistration{
		ID: registrationID, Source: AppRegistrationSourceImported, DisplayName: req.DisplayName,
		GitHubHost: host.String(), AppID: req.AppID, ClientID: "mock-client-" + registrationID,
		Slug: "mock-" + registrationID, OwnerLogin: "mock-owner",
		OwnerType: AppRegistrationOwnerOrganization, Visibility: AppRegistrationVisibilityPrivate,
		PublicBaseURL: "https://kandev.example", CredentialGeneration: 1,
		Status: AppRegistrationStatusActive, WebhookStatus: DeploymentAppWebhookUnverified,
		CreatedAt: now, UpdatedAt: now,
	}
	repository := NewAppRegistrationRepository(c.store, c.service.connectionSecrets)
	if err := repository.SaveRegistration(ctx.Request.Context(), registration, DeploymentAppCredentials{
		PrivateKey: "mock-private-key", ClientSecret: "mock-client-secret",
		WebhookSecret: "mock-webhook-secret",
	}); err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{errKey: err.Error()})
		return
	}
	c.service.mu.Lock()
	c.service.appRegistrationRuntimes[registrationID] = c.service.mockAppRuntime(registration)
	c.service.mu.Unlock()
	ctx.JSON(http.StatusOK, registration)
}

// setReposUnavailable toggles the mock client's "list accessible repos
// unavailable" branch so e2e tests can drive the Remote-tab chip popover
// into its "Connect GitHub" banner state. Also clears the service's
// accessible-repos / user-orgs TTL caches so a previously-cached success
// doesn't shadow the toggle for up to 60s.
func (c *MockController) setReposUnavailable(ctx *gin.Context) {
	var req struct {
		Unavailable bool `json:"unavailable"`
	}
	if err := ctx.ShouldBindJSON(&req); err != nil {
		respondInvalidPayload(ctx)
		return
	}
	c.mock.SetReposUnavailable(req.Unavailable)
	if c.service != nil {
		c.service.ClearAccessibleReposCaches()
	}
	ctx.JSON(http.StatusOK, gin.H{"unavailable": req.Unavailable})
}

// errKey is the JSON key used for error responses in this controller. Pulled
// into a constant so goconst (min-occurrences=3 on new code) stops flagging
// every new gin.H{"error":...} the file grows. Mirrors `commitStatusError`
// in scope-of-meaning but is distinct because that constant means a GitHub
// commit-status state, not a generic JSON error key.
const errKey = "error"

// respondInvalidPayload is a tiny helper so callers in this file (and any
// future mock handlers added here) don't each spell out the gin.H{<errKey>:
// "invalid payload"} pair. Reuses the package-level errMsgInvalidPayload
// constant from handlers.go to keep wording (and goconst) in sync.
func respondInvalidPayload(ctx *gin.Context) {
	ctx.JSON(http.StatusBadRequest, gin.H{errKey: errMsgInvalidPayload})
}

func (c *MockController) setUser(ctx *gin.Context) {
	var req struct {
		Username string `json:"username"`
	}
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid payload"})
		return
	}
	c.mock.SetUser(req.Username)
	ctx.JSON(http.StatusOK, gin.H{"username": req.Username})
}

func (c *MockController) addPRs(ctx *gin.Context) {
	var req struct {
		PRs []struct {
			PR
			Draft *bool `json:"draft"`
		} `json:"prs"`
	}
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid payload"})
		return
	}
	for i := range req.PRs {
		fixture := &req.PRs[i]
		if fixture.Draft != nil {
			fixture.PR.Draft = *fixture.Draft
			fixture.IsDraftObserved = true
		}
		normalizeMockPRHeadRepository(&fixture.PR)
		c.mock.AddPR(&fixture.PR)
	}
	ctx.JSON(http.StatusOK, gin.H{"added": len(req.PRs)})
}

// Mock PR fixtures omit a head repository only for same-repository PRs; fork
// fixtures must provide their source identity explicitly.
func normalizeMockPRHeadRepository(pr *PR) {
	if pr != nil && strings.TrimSpace(pr.HeadRepoOwner) == "" && strings.TrimSpace(pr.HeadRepoName) == "" {
		pr.HeadRepoOwner = pr.RepoOwner
		pr.HeadRepoName = pr.RepoName
	}
}

func (c *MockController) addIssues(ctx *gin.Context) {
	var req struct {
		Issues []Issue `json:"issues"`
	}
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid payload"})
		return
	}
	for i := range req.Issues {
		c.mock.AddIssue(&req.Issues[i])
	}
	ctx.JSON(http.StatusOK, gin.H{"added": len(req.Issues)})
}

func (c *MockController) addOrgs(ctx *gin.Context) {
	var req struct {
		Orgs []GitHubOrg `json:"orgs"`
	}
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid payload"})
		return
	}
	c.mock.AddOrgs(req.Orgs)
	ctx.JSON(http.StatusOK, gin.H{"added": len(req.Orgs)})
}

func (c *MockController) addRepos(ctx *gin.Context) {
	var req struct {
		Org   string       `json:"org"`
		Repos []GitHubRepo `json:"repos"`
	}
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid payload"})
		return
	}
	c.mock.AddRepos(req.Org, req.Repos)
	ctx.JSON(http.StatusOK, gin.H{"added": len(req.Repos)})
}

func (c *MockController) addRepositoryDetails(ctx *gin.Context) {
	var req struct {
		Repositories []struct {
			FullName      string `json:"full_name"`
			Owner         string `json:"owner"`
			Name          string `json:"name"`
			CloneURL      string `json:"clone_url"`
			HTMLURL       string `json:"html_url"`
			DefaultBranch string `json:"default_branch"`
		} `json:"repositories"`
	}
	if err := ctx.ShouldBindJSON(&req); err != nil || len(req.Repositories) == 0 {
		respondInvalidPayload(ctx)
		return
	}
	for _, repository := range req.Repositories {
		if strings.TrimSpace(repository.Owner) == "" || strings.TrimSpace(repository.Name) == "" ||
			!strings.EqualFold(strings.TrimSpace(repository.FullName), repository.Owner+"/"+repository.Name) ||
			strings.TrimSpace(repository.CloneURL) == "" || strings.TrimSpace(repository.HTMLURL) == "" ||
			strings.TrimSpace(repository.DefaultBranch) == "" {
			respondInvalidPayload(ctx)
			return
		}
	}
	for _, repository := range req.Repositories {
		c.mock.SetRepositoryDetails(GitHubRepository{
			FullName: repository.FullName, Owner: repository.Owner, Name: repository.Name,
			CloneURL: repository.CloneURL, HTMLURL: repository.HTMLURL,
			DefaultBranch: repository.DefaultBranch,
		})
	}
	ctx.JSON(http.StatusOK, gin.H{"added": len(req.Repositories)})
}

func (c *MockController) addReviews(ctx *gin.Context) {
	var req struct {
		Owner   string     `json:"owner"`
		Repo    string     `json:"repo"`
		Number  int        `json:"number"`
		Reviews []PRReview `json:"reviews"`
	}
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid payload"})
		return
	}
	c.mock.AddReviews(req.Owner, req.Repo, req.Number, req.Reviews)
	ctx.JSON(http.StatusOK, gin.H{"added": len(req.Reviews)})
}

func (c *MockController) addComments(ctx *gin.Context) {
	var req struct {
		Owner    string      `json:"owner"`
		Repo     string      `json:"repo"`
		Number   int         `json:"number"`
		Comments []PRComment `json:"comments"`
	}
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid payload"})
		return
	}
	c.mock.AddComments(req.Owner, req.Repo, req.Number, req.Comments)
	ctx.JSON(http.StatusOK, gin.H{"added": len(req.Comments)})
}

func (c *MockController) addCheckRuns(ctx *gin.Context) {
	var req struct {
		Owner  string     `json:"owner"`
		Repo   string     `json:"repo"`
		Ref    string     `json:"ref"`
		Checks []CheckRun `json:"checks"`
	}
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid payload"})
		return
	}
	c.mock.AddCheckRuns(req.Owner, req.Repo, req.Ref, req.Checks)
	ctx.JSON(http.StatusOK, gin.H{"added": len(req.Checks)})
}

func (c *MockController) addPRFiles(ctx *gin.Context) {
	var req struct {
		Owner  string   `json:"owner"`
		Repo   string   `json:"repo"`
		Number int      `json:"number"`
		Files  []PRFile `json:"files"`
	}
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid payload"})
		return
	}
	c.mock.AddPRFiles(req.Owner, req.Repo, req.Number, req.Files)
	ctx.JSON(http.StatusOK, gin.H{"added": len(req.Files)})
}

func (c *MockController) addPRCommits(ctx *gin.Context) {
	var req struct {
		Owner   string         `json:"owner"`
		Repo    string         `json:"repo"`
		Number  int            `json:"number"`
		Commits []PRCommitInfo `json:"commits"`
	}
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid payload"})
		return
	}
	c.mock.AddPRCommits(req.Owner, req.Repo, req.Number, req.Commits)
	ctx.JSON(http.StatusOK, gin.H{"added": len(req.Commits)})
}

func (c *MockController) setPRCommitsFailures(ctx *gin.Context) {
	var req struct {
		Owner    string `json:"owner"`
		Repo     string `json:"repo"`
		Number   int    `json:"number"`
		Failures int    `json:"failures"`
	}
	if err := ctx.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Owner) == "" ||
		strings.TrimSpace(req.Repo) == "" || req.Number <= 0 || req.Failures < 0 {
		respondInvalidPayload(ctx)
		return
	}
	c.mock.SetPRCommitsFailures(req.Owner, req.Repo, req.Number, req.Failures)
	ctx.JSON(http.StatusOK, gin.H{"failures": req.Failures})
}

func (c *MockController) setMergeOutcome(ctx *gin.Context) {
	var req struct {
		Owner   string `json:"owner"`
		Repo    string `json:"repo"`
		Number  int    `json:"number"`
		Outcome string `json:"outcome"`
	}
	if err := ctx.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Owner) == "" ||
		strings.TrimSpace(req.Repo) == "" || req.Number <= 0 || !validMockMergeOutcome(req.Outcome) {
		respondInvalidPayload(ctx)
		return
	}
	switch req.Outcome {
	case "failed":
		c.mock.SetMergeFailure(req.Owner, req.Repo, req.Number, "mock merge provider unavailable")
	case computedReviewStatePending:
		c.mock.SetMergeFailure(req.Owner, req.Repo, req.Number, "mock merge request remained pending")
	case "head_mismatch":
		c.mock.SetMergeFailure(req.Owner, req.Repo, req.Number, "mock merge head mismatch")
	default:
		c.mock.SetMergeOutcome(req.Owner, req.Repo, req.Number, MergeOutcome(req.Outcome))
	}
	ctx.JSON(http.StatusOK, gin.H{"outcome": req.Outcome})
}

func validMockMergeOutcome(outcome string) bool {
	switch outcome {
	case string(MergeOutcomeMerged), string(MergeOutcomeQueued), "failed", computedReviewStatePending, "head_mismatch":
		return true
	default:
		return false
	}
}

type mockMergeQueueTransitionRequest struct {
	TaskID                         string      `json:"task_id"`
	Owner                          string      `json:"owner"`
	Repo                           string      `json:"repo"`
	PRNumber                       int         `json:"pr_number"`
	HeadSHA                        string      `json:"head_sha,omitempty"`
	MergeQueueState                string      `json:"merge_queue_state"`
	MergeQueuePosition             *int        `json:"merge_queue_position,omitempty"`
	MergeQueueEntryID              string      `json:"merge_queue_entry_id"`
	MergeQueueEntryHeadSHA         string      `json:"merge_queue_entry_head_sha"`
	MergeQueueEstimatedTimeToMerge *int        `json:"merge_queue_estimated_time_to_merge_seconds,omitempty"`
	MergeQueueLastRemovalID        string      `json:"merge_queue_last_removal_id"`
	MergeQueueLastRemovedAt        *time.Time  `json:"merge_queue_last_removed_at,omitempty"`
	MergeQueueLastRemovalReason    string      `json:"merge_queue_last_removal_reason"`
	MergeQueueLastRemovalBeforeSHA string      `json:"merge_queue_last_removal_before_sha"`
	Checks                         *[]CheckRun `json:"checks,omitempty"`
}

// transitionMergeQueue updates the mock provider and immediately runs the
// ordinary TaskPR sync path. This keeps E2E transitions causal: the response
// is not returned until the durable row and its update event exist.
func (c *MockController) transitionMergeQueue(ctx *gin.Context) {
	var req mockMergeQueueTransitionRequest
	if err := ctx.ShouldBindJSON(&req); err != nil || req.TaskID == "" ||
		strings.TrimSpace(req.Owner) == "" || strings.TrimSpace(req.Repo) == "" || req.PRNumber <= 0 {
		respondInvalidPayload(ctx)
		return
	}
	if req.MergeQueueLastRemovalID != "" && req.MergeQueueLastRemovedAt == nil {
		now := time.Now().UTC()
		req.MergeQueueLastRemovedAt = &now
	}
	if err := c.mock.SetPRMergeQueue(req.Owner, req.Repo, req.PRNumber, mockPRMergeQueueState{
		HeadSHA:                     req.HeadSHA,
		State:                       req.MergeQueueState,
		Position:                    req.MergeQueuePosition,
		EntryID:                     req.MergeQueueEntryID,
		EntryHeadSHA:                req.MergeQueueEntryHeadSHA,
		EstimatedTimeToMergeSeconds: req.MergeQueueEstimatedTimeToMerge,
		LastRemovalID:               req.MergeQueueLastRemovalID,
		LastRemovedAt:               req.MergeQueueLastRemovedAt,
		LastRemovalReason:           req.MergeQueueLastRemovalReason,
		LastRemovalBeforeSHA:        req.MergeQueueLastRemovalBeforeSHA,
		QueueObserved:               true,
		RecoveryObserved:            true,
	}); err != nil {
		ctx.JSON(http.StatusNotFound, gin.H{errKey: err.Error()})
		return
	}
	pr, err := c.mock.GetPR(ctx.Request.Context(), req.Owner, req.Repo, req.PRNumber)
	if err != nil {
		ctx.JSON(http.StatusNotFound, gin.H{errKey: err.Error()})
		return
	}
	if req.Checks != nil {
		c.mock.ReplaceCheckRuns(req.Owner, req.Repo, pr.HeadSHA, *req.Checks)
	}
	if c.service != nil {
		status, statusErr := c.mock.GetPRStatus(ctx.Request.Context(), req.Owner, req.Repo, req.PRNumber)
		if statusErr != nil {
			ctx.JSON(http.StatusInternalServerError, gin.H{errKey: statusErr.Error()})
			return
		}
		if syncErr := c.service.SyncTaskPR(ctx.Request.Context(), req.TaskID, status); syncErr != nil {
			ctx.JSON(http.StatusInternalServerError, gin.H{errKey: syncErr.Error()})
			return
		}
	}
	ctx.JSON(http.StatusOK, gin.H{
		"head_sha":                    pr.HeadSHA,
		"merge_queue_state":           req.MergeQueueState,
		"merge_queue_last_removal_id": req.MergeQueueLastRemovalID,
	})
}

func (c *MockController) listMergeAttempts(ctx *gin.Context) {
	ctx.JSON(http.StatusOK, gin.H{"attempts": c.mock.MergedPRs()})
}

func (c *MockController) addPRCommitDetail(ctx *gin.Context) {
	var req struct {
		Owner  string         `json:"owner"`
		Repo   string         `json:"repo"`
		SHA    string         `json:"sha"`
		Detail PRCommitDetail `json:"detail"`
	}
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid payload"})
		return
	}
	if req.Owner == "" || req.Repo == "" || req.SHA == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "owner, repo, and sha are required"})
		return
	}
	c.mock.AddPRCommitDetail(req.Owner, req.Repo, req.SHA, req.Detail)
	ctx.JSON(http.StatusOK, gin.H{"added": 1})
}

func (c *MockController) addBranches(ctx *gin.Context) {
	var req struct {
		Owner    string       `json:"owner"`
		Repo     string       `json:"repo"`
		Branches []RepoBranch `json:"branches"`
	}
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid payload"})
		return
	}
	if req.Owner == "" || req.Repo == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "owner and repo are required"})
		return
	}
	c.mock.AddBranches(req.Owner, req.Repo, req.Branches)
	ctx.JSON(http.StatusOK, gin.H{"added": len(req.Branches)})
}

// addRepoFiles seeds file content for MockClient.ListRepoDirectory /
// GetRepoFileContent. ref "" seeds a wildcard entry that matches any
// requested ref (see MockClient.SeedRepoFile).
func (c *MockController) addRepoFiles(ctx *gin.Context) {
	var req struct {
		Owner string `json:"owner"`
		Repo  string `json:"repo"`
		Ref   string `json:"ref"`
		Files []struct {
			Path    string `json:"path"`
			Content string `json:"content"`
		} `json:"files"`
	}
	if err := ctx.ShouldBindJSON(&req); err != nil {
		respondInvalidPayload(ctx)
		return
	}
	if req.Owner == "" || req.Repo == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{errKey: "owner and repo are required"})
		return
	}
	for _, f := range req.Files {
		c.mock.SeedRepoFile(req.Owner, req.Repo, req.Ref, f.Path, []byte(f.Content))
	}
	ctx.JSON(http.StatusOK, gin.H{"added": len(req.Files)})
}

// associateTaskPRRequest is the JSON body for the mock-controller's
// associateTaskPR endpoint. Pointer fields are optional — leave them nil
// to skip the corresponding TaskPR column update.
type associateTaskPRRequest struct {
	TaskID                                string     `json:"task_id"`
	WorkspaceID                           string     `json:"workspace_id,omitempty"`
	RepositoryID                          string     `json:"repository_id,omitempty"`
	Owner                                 string     `json:"owner"`
	Repo                                  string     `json:"repo"`
	PRNumber                              int        `json:"pr_number"`
	PRURL                                 string     `json:"pr_url"`
	PRTitle                               string     `json:"pr_title"`
	HeadBranch                            string     `json:"head_branch"`
	BaseBranch                            string     `json:"base_branch"`
	AuthorLogin                           string     `json:"author_login"`
	State                                 string     `json:"state"`
	MergedAt                              *time.Time `json:"merged_at,omitempty"`
	ClosedAt                              *time.Time `json:"closed_at,omitempty"`
	HeadSHA                               string     `json:"head_sha,omitempty"`
	HeadRepoOwner                         string     `json:"head_repo_owner,omitempty"`
	HeadRepoName                          string     `json:"head_repo_name,omitempty"`
	ReviewState                           string     `json:"review_state"`
	ChecksState                           string     `json:"checks_state"`
	MergeableState                        string     `json:"mergeable_state"`
	HasMergeConflicts                     *bool      `json:"has_merge_conflicts,omitempty"`
	MergeQueueState                       string     `json:"merge_queue_state"`
	MergeQueuePosition                    *int       `json:"merge_queue_position,omitempty"`
	MergeQueueEstimatedTimeToMergeSeconds *int       `json:"merge_queue_estimated_time_to_merge_seconds,omitempty"`
	MergeQueueLastRemovalID               string     `json:"merge_queue_last_removal_id,omitempty"`
	MergeQueueLastRemovedAt               *time.Time `json:"merge_queue_last_removed_at,omitempty"`
	MergeQueueLastRemovalReason           string     `json:"merge_queue_last_removal_reason,omitempty"`
	MergeQueueLastRemovalBeforeSHA        string     `json:"merge_queue_last_removal_before_sha,omitempty"`
	Additions                             int        `json:"additions"`
	Deletions                             int        `json:"deletions"`
	ReviewCount                           *int       `json:"review_count,omitempty"`
	PendingReviewCount                    *int       `json:"pending_review_count,omitempty"`
	RequiredReviews                       *int       `json:"required_reviews,omitempty"`
	ChecksTotal                           *int       `json:"checks_total,omitempty"`
	ChecksPassing                         *int       `json:"checks_passing,omitempty"`
	UnresolvedReviewThreads               *int       `json:"unresolved_review_threads,omitempty"`
}

// associateTaskPR directly creates (or replaces) a github_task_prs record for
// E2E testing. Repeating the call with the same (task_id, owner, repo,
// pr_number) updates the row so tests can drive the live-refresh
// scenario by re-POSTing with new aggregate counts.
func (c *MockController) associateTaskPR(ctx *gin.Context) {
	var req associateTaskPRRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid payload"})
		return
	}
	if req.State == "" {
		req.State = defaultPRState
	}
	now := time.Now().UTC()
	tp := buildTaskPRFromRequest(&req, now)
	// This endpoint never simulates a populating GitHub fetch, so it passes
	// a zero-value *PRStatus: ReplaceTaskPR resolves the five outcome
	// columns as "not observed" rather than trusting tp's own fields.
	replaced, err := c.store.ReplaceTaskPR(ctx.Request.Context(), tp, &PRStatus{})
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	tp = replaced
	c.ensureMockPRForRequest(ctx.Request.Context(), &req, now)
	// Publish the event so the frontend Zustand store picks up the new PR
	// without requiring a page reload — mirrors real AssociatePRWithTask.
	if c.eventBus != nil {
		event := bus.NewEvent(events.GitHubTaskPRUpdated, "github", tp)
		if err := c.eventBus.Publish(ctx.Request.Context(), events.GitHubTaskPRUpdated, event); err != nil {
			c.logger.Debug("mock: failed to publish task PR updated event", zap.Error(err))
		}
	}
	ctx.JSON(http.StatusCreated, tp)
}

// refreshTaskPRBatch applies one raw batched rollup observation through the
// graph conversion and task-PR writer. E2E uses it to replay a later batch on
// the same head without a live GraphQL provider.
func (c *MockController) refreshTaskPRBatch(ctx *gin.Context) {
	var req struct {
		TaskID              string                   `json:"task_id"`
		Owner               string                   `json:"owner"`
		Repo                string                   `json:"repo"`
		PRNumber            int                      `json:"pr_number"`
		PRURL               string                   `json:"pr_url"`
		PRTitle             string                   `json:"pr_title"`
		HeadBranch          string                   `json:"head_branch"`
		BaseBranch          string                   `json:"base_branch"`
		HeadSHA             string                   `json:"head_sha"`
		RollupState         string                   `json:"rollup_state"`
		CheckRunCounts      []batchedCheckStateCount `json:"check_run_counts"`
		StatusContextCounts []batchedCheckStateCount `json:"status_context_counts"`
	}
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid payload"})
		return
	}
	if c.service == nil || req.TaskID == "" || req.Owner == "" || req.Repo == "" ||
		req.PRNumber <= 0 || req.HeadSHA == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "task_id, owner, repo, pr_number, head_sha are required"})
		return
	}
	checkRuns, statusContexts := 0, 0
	for _, count := range req.CheckRunCounts {
		checkRuns += count.Count
	}
	for _, count := range req.StatusContextCounts {
		statusContexts += count.Count
	}
	raw := &batchedPRResult{
		State: "OPEN", Title: req.PRTitle, URL: req.PRURL,
		HeadRefName: req.HeadBranch, BaseRefName: req.BaseBranch, HeadRefOid: req.HeadSHA,
	}
	raw.Author.Login = "test-user"
	raw.Commits.Nodes = []batchedPRCommitNode{{
		Commit: batchedPRCommit{
			OID: req.HeadSHA,
			StatusCheckRollup: &batchedStatusCheckRollup{
				State: req.RollupState,
				Contexts: &batchedStatusCheckContexts{
					TotalCount:                 checkRuns + statusContexts,
					CheckRunCount:              checkRuns,
					StatusContextCount:         statusContexts,
					CheckRunCountsByState:      req.CheckRunCounts,
					StatusContextCountsByState: req.StatusContextCounts,
				},
			},
		},
	}}
	status := convertBatchedPRResult(raw, req.Owner, req.Repo, req.PRNumber)
	if err := c.service.SyncTaskPR(ctx.Request.Context(), req.TaskID, status); err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	displayState := ""
	if status.CheckDisplay != nil {
		displayState = status.CheckDisplay.State
	}
	ctx.JSON(http.StatusOK, gin.H{"checks_state": status.ChecksState, "display_state": displayState})
}

// buildTaskPRFromRequest copies the required fields from the JSON body into
// a TaskPR and applies the optional pointer fields when present.
func buildTaskPRFromRequest(req *associateTaskPRRequest, now time.Time) *TaskPR {
	tp := &TaskPR{
		TaskID:                                req.TaskID,
		WorkspaceID:                           req.WorkspaceID,
		RepositoryID:                          req.RepositoryID,
		Owner:                                 req.Owner,
		Repo:                                  req.Repo,
		PRNumber:                              req.PRNumber,
		PRURL:                                 req.PRURL,
		PRTitle:                               req.PRTitle,
		HeadBranch:                            req.HeadBranch,
		BaseBranch:                            req.BaseBranch,
		AuthorLogin:                           req.AuthorLogin,
		State:                                 req.State,
		HeadSHA:                               req.HeadSHA,
		ReviewState:                           req.ReviewState,
		ChecksState:                           req.ChecksState,
		MergeableState:                        req.MergeableState,
		HasMergeConflicts:                     req.HasMergeConflicts,
		MergeQueueState:                       req.MergeQueueState,
		MergeQueuePosition:                    req.MergeQueuePosition,
		MergeQueueEstimatedTimeToMergeSeconds: req.MergeQueueEstimatedTimeToMergeSeconds,
		MergeQueueLastRemovalID:               req.MergeQueueLastRemovalID,
		MergeQueueLastRemovedAt:               req.MergeQueueLastRemovedAt,
		MergeQueueLastRemovalReason:           req.MergeQueueLastRemovalReason,
		MergeQueueLastRemovalBeforeSHA:        req.MergeQueueLastRemovalBeforeSHA,
		Additions:                             req.Additions,
		Deletions:                             req.Deletions,
		MergedAt:                              req.MergedAt,
		ClosedAt:                              req.ClosedAt,
		CreatedAt:                             now,
	}
	if req.ReviewCount != nil {
		tp.ReviewCount = *req.ReviewCount
	}
	if req.PendingReviewCount != nil {
		tp.PendingReviewCount = *req.PendingReviewCount
	}
	if req.RequiredReviews != nil {
		v := *req.RequiredReviews
		tp.RequiredReviews = &v
	}
	if req.ChecksTotal != nil {
		tp.ChecksTotal = *req.ChecksTotal
	}
	if req.ChecksPassing != nil {
		tp.ChecksPassing = *req.ChecksPassing
	}
	if req.UnresolvedReviewThreads != nil {
		tp.UnresolvedReviewThreads = *req.UnresolvedReviewThreads
	}
	return tp
}

// ensureMockPRForRequest seeds a synthetic PR in the mock client so the lazy
// PRFeedback path can resolve check runs by HeadSHA. Skipped when the PR was
// already seeded explicitly via addPRs (tests that pin a head_sha for
// matching check_runs must not have it overwritten).
func (c *MockController) ensureMockPRForRequest(ctx context.Context, req *associateTaskPRRequest, now time.Time) {
	if existing, _ := c.mock.GetPR(ctx, req.Owner, req.Repo, req.PRNumber); existing != nil {
		return
	}
	headSHA := req.HeadSHA
	if headSHA == "" {
		headSHA = mockHeadSHA(req.Owner, req.Repo, req.PRNumber)
	}
	pr := &PR{
		Number:                                req.PRNumber,
		Title:                                 req.PRTitle,
		URL:                                   req.PRURL,
		HTMLURL:                               req.PRURL,
		State:                                 req.State,
		HeadBranch:                            req.HeadBranch,
		HeadSHA:                               headSHA,
		HeadRepoOwner:                         req.HeadRepoOwner,
		HeadRepoName:                          req.HeadRepoName,
		BaseBranch:                            req.BaseBranch,
		AuthorLogin:                           req.AuthorLogin,
		MergeableState:                        req.MergeableState,
		HasMergeConflicts:                     req.HasMergeConflicts,
		HasMergeConflictsObserved:             req.HasMergeConflicts != nil,
		RepoOwner:                             req.Owner,
		RepoName:                              req.Repo,
		Additions:                             req.Additions,
		Deletions:                             req.Deletions,
		MergeQueueState:                       req.MergeQueueState,
		MergeQueuePosition:                    req.MergeQueuePosition,
		MergeQueueEstimatedTimeToMergeSeconds: req.MergeQueueEstimatedTimeToMergeSeconds,
		MergeQueueLastRemovalID:               req.MergeQueueLastRemovalID,
		MergeQueueLastRemovedAt:               req.MergeQueueLastRemovedAt,
		MergeQueueLastRemovalReason:           req.MergeQueueLastRemovalReason,
		MergeQueueLastRemovalBeforeSHA:        req.MergeQueueLastRemovalBeforeSHA,
		CreatedAt:                             now,
		UpdatedAt:                             now,
	}
	normalizeMockPRHeadRepository(pr)
	c.mock.AddPR(pr)
}

// seedPRFeedback registers checks (and optionally reviews / comments) for a
// specific PR. The PR must already exist in the mock client (associateTaskPR
// synthesizes one). The check ref is the PR's HeadSHA so getPRFeedback
// resolves them via ListCheckRuns.
func (c *MockController) seedPRFeedback(ctx *gin.Context) {
	var req struct {
		Owner              string               `json:"owner"`
		Repo               string               `json:"repo"`
		PRNumber           int                  `json:"pr_number"`
		Checks             []CheckRun           `json:"checks"`
		Reviews            []PRReview           `json:"reviews"`
		RequestedReviewers *[]RequestedReviewer `json:"requested_reviewers"`
		Comments           []PRComment          `json:"comments"`
		WorkflowRuns       []WorkflowRun        `json:"workflow_runs"`
		WorkflowJobs       []struct {
			RunID      int64         `json:"run_id"`
			RunAttempt int           `json:"run_attempt"`
			Jobs       []WorkflowJob `json:"jobs"`
		} `json:"workflow_jobs"`
	}
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid payload"})
		return
	}
	if req.Owner == "" || req.Repo == "" || req.PRNumber == 0 {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "owner, repo, pr_number are required"})
		return
	}
	headSHA := mockHeadSHA(req.Owner, req.Repo, req.PRNumber)
	// Feedback checks are looked up by the provider PR's head SHA. Create a
	// minimal PR when no provider row exists yet.
	if existingHeadSHA, found := c.mock.ensurePRHeadSHA(req.Owner, req.Repo, req.PRNumber, headSHA); found {
		headSHA = existingHeadSHA
	} else {
		c.mock.AddPR(&PR{
			Number:    req.PRNumber,
			RepoOwner: req.Owner,
			RepoName:  req.Repo,
			HeadSHA:   headSHA,
			CreatedAt: time.Now().UTC(),
			UpdatedAt: time.Now().UTC(),
		})
	}
	// Replace seeded feedback so follow-up calls give deterministic state.
	// Requested reviewers change only when the fixture includes that field.
	c.mock.ReplaceCheckRuns(req.Owner, req.Repo, headSHA, req.Checks)
	c.mock.ReplaceReviews(req.Owner, req.Repo, req.PRNumber, req.Reviews)
	if req.RequestedReviewers != nil {
		c.mock.ReplaceRequestedReviewers(req.Owner, req.Repo, req.PRNumber, *req.RequestedReviewers)
	}
	c.mock.ReplaceComments(req.Owner, req.Repo, req.PRNumber, req.Comments)
	for i := range req.WorkflowRuns {
		if req.WorkflowRuns[i].HeadSHA == "" {
			req.WorkflowRuns[i].HeadSHA = headSHA
		}
	}
	c.mock.ReplaceWorkflowRuns(req.Owner, req.Repo, headSHA, req.WorkflowRuns)
	for _, workflowJobs := range req.WorkflowJobs {
		attempt := workflowJobs.RunAttempt
		if attempt <= 0 {
			attempt = 1
		}
		c.mock.ReplaceWorkflowRunJobs(req.Owner, req.Repo, workflowJobs.RunID, attempt, workflowJobs.Jobs)
	}
	// A feedback seed represents a provider-side mutation. Drop the service
	// snapshots so the next browser refresh observes the new mock data without
	// waiting for the production cache TTL.
	if c.service != nil {
		c.service.ClearPRCaches()
	}
	response := gin.H{
		"checks":   len(req.Checks),
		"reviews":  len(req.Reviews),
		"comments": len(req.Comments),
	}
	if req.RequestedReviewers != nil {
		response["requested_reviewers"] = len(*req.RequestedReviewers)
	}
	ctx.JSON(http.StatusOK, response)
}

func (c *MockController) addWorkflowRuns(ctx *gin.Context) {
	var req struct {
		Owner   string        `json:"owner"`
		Repo    string        `json:"repo"`
		HeadSHA string        `json:"head_sha"`
		Runs    []WorkflowRun `json:"runs"`
	}
	if err := ctx.ShouldBindJSON(&req); err != nil || req.Owner == "" || req.Repo == "" || req.HeadSHA == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "owner, repo, head_sha are required"})
		return
	}
	for i := range req.Runs {
		if req.Runs[i].HeadSHA == "" {
			req.Runs[i].HeadSHA = req.HeadSHA
		}
	}
	c.mock.ReplaceWorkflowRuns(req.Owner, req.Repo, req.HeadSHA, req.Runs)
	if c.service != nil {
		c.service.ClearPRCaches()
	}
	ctx.JSON(http.StatusOK, gin.H{"runs": len(req.Runs)})
}

func (c *MockController) addWorkflowRunJobs(ctx *gin.Context) {
	var req struct {
		Owner      string        `json:"owner"`
		Repo       string        `json:"repo"`
		RunID      int64         `json:"run_id"`
		RunAttempt int           `json:"run_attempt"`
		Jobs       []WorkflowJob `json:"jobs"`
	}
	if err := ctx.ShouldBindJSON(&req); err != nil || req.Owner == "" || req.Repo == "" || req.RunID == 0 {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "owner, repo, run_id are required"})
		return
	}
	attempt := req.RunAttempt
	if attempt <= 0 {
		attempt = 1
	}
	c.mock.ReplaceWorkflowRunJobs(req.Owner, req.Repo, req.RunID, attempt, req.Jobs)
	if c.service != nil {
		c.service.ClearPRCaches()
	}
	ctx.JSON(http.StatusOK, gin.H{"jobs": len(req.Jobs)})
}

// setAuthHealth toggles the mock client's authenticated state so e2e tests
// can drive the "Reconnect GitHub" branch in the popover.
func (c *MockController) setAuthHealth(ctx *gin.Context) {
	var req struct {
		Authenticated bool   `json:"authenticated"`
		Error         string `json:"error"`
	}
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid payload"})
		return
	}
	c.mock.SetAuthHealth(req.Authenticated, req.Error)
	ctx.JSON(http.StatusOK, gin.H{"authenticated": req.Authenticated})
}

// mockHeadSHA produces a deterministic synthetic head SHA for a (owner, repo,
// pr_number) tuple so test seed calls can compute the same key.
func mockHeadSHA(owner, repo string, prNumber int) string {
	return fmt.Sprintf("mocksha-%s-%s-%d", owner, repo, prNumber)
}

func (c *MockController) reset(ctx *gin.Context) {
	c.mock.Reset()
	if c.service != nil {
		c.service.ClearAccessibleReposCaches()
		c.service.ResetMockAuth("")
	}
	if c.store != nil {
		if err := c.store.DeleteAllMockAuthData(ctx.Request.Context()); err != nil {
			ctx.JSON(http.StatusInternalServerError, gin.H{errKey: err.Error()})
			return
		}
	}
	if c.service != nil {
		if err := c.service.ResetAppRegistrationsForE2E(ctx.Request.Context(), ""); err != nil {
			ctx.JSON(http.StatusInternalServerError, gin.H{errKey: err.Error()})
			return
		}
	}
	ctx.JSON(http.StatusOK, gin.H{"reset": true})
}
