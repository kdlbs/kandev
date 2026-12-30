package executor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/gitconfigenv"
	"github.com/kandev/kandev/internal/gitcredentials"
	"github.com/kandev/kandev/internal/githubauth"
	"github.com/kandev/kandev/internal/task/models"
)

const (
	// envGitHubToken is the environment variable name for GitHub authentication tokens.
	envGitHubToken = "GITHUB_TOKEN"
	// envGHToken is the gh CLI compatible environment variable name.
	envGHToken          = "GH_TOKEN"
	envGitLabToken      = "GITLAB_TOKEN"
	envGitLabHost       = "GITLAB_HOST"
	envKandevGitLabHost = "KANDEV_GITLAB_HOST"

	gitCredentialHelper            = githubauth.ManagedGitCredentialHelper
	gitHubCredentialHelper         = gitCredentialHelper
	legacyShimGitCredentialHelper  = githubauth.LegacyShimGitCredentialHelper
	legacyGitHubCredentialHelper   = githubauth.LegacyGitCredentialHelper
	defaultGitHubHost              = "github.com"
	gitHubProviderID               = "github"
	gitLabProviderID               = "gitlab"
	httpsScheme                    = "https"
	httpScheme                     = "http"
	gitLabCredentialHelper         = `!f() { echo "username=oauth2"; echo "password=$GITLAB_TOKEN"; }; f`
	taskGitCredentialsModeManaged  = "managed"
	taskGitCredentialsModeExecutor = "executor"
)

var ErrGitHubCredentialBrokerURL = errors.New("invalid Git credential broker URL")

type githubCredentialScope struct {
	ScratchCLI        bool   `json:"scratch_cli,omitempty"`
	AccountScope      bool   `json:"account_scope,omitempty"`
	Lease             string `json:"lease"`
	ReissueCapability string `json:"reissue_capability,omitempty"`
	TaskID            string `json:"task_id"`
	SessionID         string `json:"session_id"`
	RepositoryID      string `json:"repository_id"`
	Owner             string `json:"owner"`
	Repo              string `json:"repo"`
	Host              string `json:"host"`
	Protocol          string `json:"protocol,omitempty"`
	Path              string `json:"path"`
	ProviderID        string `json:"provider_id,omitempty"`
	ParentProviderID  string `json:"parent_provider_id,omitempty"`
}

// GitCredentialLeaseIssuer creates opaque helper leases. *gitcredentials.Broker
// satisfies it directly; credentials never enter an executor payload.
type GitCredentialLeaseIssuer interface {
	Issue(context.Context, gitcredentials.Scope) (gitcredentials.Lease, error)
}

// GitCredentialLeaseReissuer is optionally implemented by brokers that can
// give a launched helper a restart-safe, scope-bound replacement capability.
type GitCredentialLeaseReissuer interface {
	IssueWithReissueCapability(context.Context, gitcredentials.Scope) (gitcredentials.Lease, gitcredentials.ReissueCapability, error)
}

// GitHubCredentialLease preserves the historical executor-facing lease name
// while the broker uses the provider-neutral gitcredentials.Lease contract.
type GitHubCredentialLease = gitcredentials.Lease

// GitHubCredentialLeaseIssuer is retained as a source-compatible name for
// callers which configure the same generic HTTPS helper broker.
type GitHubCredentialLeaseIssuer = GitCredentialLeaseIssuer

// TaskGitCredentialPolicy is the non-secret routing contract resolved for a workspace.
type TaskGitCredentialPolicy struct {
	WorkspaceHost   string
	Generation      int64
	Mode            string
	WorkspaceMethod string
	WorkspaceActor  string
}

// TaskGitCredentialPolicyResolver resolves the workspace policy without exposing credentials.
type TaskGitCredentialPolicyResolver interface {
	ResolveTaskGitCredentialPolicy(context.Context, string) (TaskGitCredentialPolicy, error)
}

// SetGitHubCredentialBroker configures renewable workspace automation credentials.
// brokerURL is the full credential-resolution endpoint URL.
func (e *Executor) SetGitHubCredentialBroker(issuer GitCredentialLeaseIssuer, brokerURL string) {
	e.gitCredentialIssuer = issuer
	e.gitCredentialBrokerURL = strings.TrimSpace(brokerURL)
}

// SetAgentctlBinaryPath configures the launcher-owned helper executable used
// by host-side Local and Worktree preparation before agentctl startup.
func (e *Executor) SetAgentctlBinaryPath(path string) {
	e.agentctlBinaryPath = strings.TrimSpace(path)
}

// SetTaskGitCredentialPolicyResolver configures workspace-specific task Git routing.
func (e *Executor) SetTaskGitCredentialPolicyResolver(resolver TaskGitCredentialPolicyResolver) {
	e.githubCredentialPolicyResolver = resolver
}

// SetPluginInsecureHTTPPolicy configures the live per-provider opt-in used when
// resolving plugin repository identities and emitting HTTP Git helpers.
func (e *Executor) SetPluginInsecureHTTPPolicy(policy func(string) bool) {
	e.pluginInsecureHTTPPolicy = policy
}

func (e *Executor) allowsInsecureHTTPForProvider(providerID string) bool {
	if e.pluginInsecureHTTPPolicy == nil {
		return false
	}
	return e.pluginInsecureHTTPPolicy(providerID)
}

func (e *Executor) applyGitCredentialSnapshot(
	ctx context.Context,
	req *LaunchAgentRequest,
	session *models.TaskSession,
) error {
	if req == nil || session == nil {
		return nil
	}
	policy := TaskGitCredentialPolicy{Mode: taskGitCredentialsModeManaged}
	if e.githubCredentialPolicyResolver != nil {
		resolved, err := e.githubCredentialPolicyResolver.ResolveTaskGitCredentialPolicy(ctx, req.WorkspaceID)
		if err != nil {
			if req.Env[githubauth.CredentialBrokerURLEnv] == "" {
				return fmt.Errorf("resolve task Git credential policy: %w", err)
			}
			// A plugin-only repository does not require a GitHub workspace
			// policy. Its opaque lease has already been scoped and issued.
			// Keep the non-secret snapshot rather than making that launch
			// depend on an unrelated GitHub configuration.
		} else {
			policy = resolved
		}
	}

	snapshot := models.GitCredentialSnapshot{
		Version:      1,
		Policy:       policy.Mode,
		ExecutorType: req.ExecutorType,
		CapturedAt:   time.Now().UTC(),
	}
	switch {
	case req.Env[envGitHubToken] != "" || req.Env[envGHToken] != "":
		snapshot.Source = "executor_profile"
		snapshot.Transport = "profile_token"
	case policy.Mode == taskGitCredentialsModeExecutor:
		snapshot.Source = "executor"
		snapshot.Transport = "executor_selected"
	default:
		if req.Env[githubauth.CredentialBrokerURLEnv] == "" {
			return nil
		}
		snapshot.Source = "workspace"
		snapshot.WorkspaceMethod = policy.WorkspaceMethod
		snapshot.Actor = policy.WorkspaceActor
		if snapshot.Actor == "" {
			snapshot.Actor = "runtime_selected"
		}
		snapshot.Transport = "managed_https"
	}
	if session.Metadata == nil {
		session.Metadata = make(map[string]interface{})
	}
	session.Metadata[models.SessionMetaKeyGitCredentialSnapshot] = snapshot
	return nil
}

func (e *Executor) configureGitHubCredentialBroker(
	ctx context.Context,
	req *LaunchAgentRequest,
	info *repoInfo,
) error {
	return e.configureGitCredentialBrokerForRepositories(ctx, req, []*repoInfo{info})
}

func (e *Executor) configureGitHubCredentialBrokerForRepositories(
	ctx context.Context,
	req *LaunchAgentRequest,
	infos []*repoInfo,
) error {
	return e.configureGitCredentialBrokerForRepositories(ctx, req, infos)
}

func (e *Executor) configureGitCredentialBrokerForRepositories(
	ctx context.Context,
	req *LaunchAgentRequest,
	infos []*repoInfo,
) error {
	return e.configureGitCredentialBrokerForRepositoriesWithProfileEnv(ctx, req, infos, nil)
}

func (e *Executor) configureGitCredentialBrokerForRepositoriesWithProfileEnv(
	ctx context.Context,
	req *LaunchAgentRequest,
	infos []*repoInfo,
	profileEnvVars []models.ProfileEnvVar,
) error {
	return e.configureGitCredentialBrokerForRepositoriesWithProfileEnvAndBridge(
		ctx, req, infos, profileEnvVars, true,
	)
}

func (e *Executor) configureGitCredentialBrokerForRepositoriesWithProfileEnvAndBridge(
	ctx context.Context,
	req *LaunchAgentRequest,
	infos []*repoInfo,
	profileEnvVars []models.ProfileEnvVar,
	hostBridgeProfileResolved bool,
) error {
	if req == nil {
		return errors.New("launch request is required")
	}
	if req.Env == nil {
		req.Env = make(map[string]string)
	}
	if err := e.applySpriteHostLogin(ctx, req, infos, profileEnvVars, hostBridgeProfileResolved); err != nil {
		return err
	}
	if err := removeHostGitHubCredentialHelpers(req); err != nil {
		return err
	}
	if len(infos) == 0 {
		return e.configureScratchCLI(ctx, req, profileEnvVars)
	}
	// Plugin-owned repositories do not need the workspace GitHub policy. Keep
	// their opaque lease path independent so a missing GitHub policy cannot
	// block an otherwise valid plugin launch.
	if !includesGitHubRepository(infos) {
		return e.configurePluginGitCredentials(ctx, req, infos, profileEnvVars)
	}
	policy, err := e.resolveTaskGitCredentialPolicy(ctx, req.WorkspaceID)
	if err != nil {
		return err
	}
	if policy.Mode == taskGitCredentialsModeExecutor {
		return e.configureExecutorGitCredentials(ctx, req, infos, profileEnvVars, hostBridgeProfileResolved)
	}
	return e.configureManagedGitCredentials(ctx, req, infos, profileEnvVars, policy)
}

func (e *Executor) configureScratchCLI(ctx context.Context, req *LaunchAgentRequest, profile []models.ProfileEnvVar) error {
	if e.githubCredentialPolicyResolver == nil {
		return nil
	}
	if err := removeManagedGitCredentials(req); err != nil {
		return err
	}
	policy, err := e.resolveTaskGitCredentialPolicy(ctx, req.WorkspaceID)
	if err != nil {
		return err
	}
	if policy.Mode == taskGitCredentialsModeExecutor {
		return nil
	}
	host, err := workspaceCredentialHost(policy)
	if err != nil {
		req.Env[githubauth.CredentialScratchDeniedEnv] = "1"
		return nil
	}
	if hasExplicitGitHubToken(req.Env, host) || hasExplicitGitHubTokenInProfile(profile, host) {
		return nil
	}
	cli := githubCredentialScope{ScratchCLI: true, TaskID: req.TaskID, SessionID: req.SessionID, Host: host, Protocol: httpsScheme}
	scope, eligible, err := e.scratchCLICredentialScope(ctx, req, policy, host)
	if err != nil {
		return err
	}
	if eligible {
		cli.Lease, cli.ReissueCapability, err = e.issueScratchCLILease(ctx, req.SessionID, scope)
		if err != nil {
			return err
		}
	}
	if cli.Lease == "" {
		req.Env[githubauth.CredentialScratchDeniedEnv] = "1"
		return nil
	}
	return e.configureGitCredentialEnvironment(req, []githubCredentialScope{cli}, nil)
}

func (e *Executor) scratchCLICredentialScope(
	ctx context.Context,
	req *LaunchAgentRequest,
	policy TaskGitCredentialPolicy,
	host string,
) (gitcredentials.Scope, bool, error) {
	if (policy.WorkspaceMethod != "gh_cli" && policy.WorkspaceMethod != "pat") ||
		e.gitCredentialIssuer == nil ||
		validateGitHubCredentialBrokerURL(e.gitCredentialBrokerURL, req.ExecutorType) != nil {
		return gitcredentials.Scope{}, false, nil
	}
	session, err := e.repo.GetTaskSession(ctx, req.SessionID)
	if err != nil {
		return gitcredentials.Scope{}, false, fmt.Errorf("load scratch credential session: %w", err)
	}
	if session == nil || session.TaskID != req.TaskID {
		return gitcredentials.Scope{}, false, gitcredentials.ErrScopeDenied
	}
	if err := e.persistScratchCLIExecutorAssignment(ctx, session, req.scratchCLIExecutorID); err != nil {
		return gitcredentials.Scope{}, false, err
	}
	return gitcredentials.Scope{
		ScratchCLI: true, ProviderID: gitHubProviderID, WorkspaceID: req.WorkspaceID, TaskID: req.TaskID, SessionID: req.SessionID,
		Host: host, Scheme: httpsScheme, ExecutorID: session.ExecutorID, ActorID: session.ExecutorActorUserID, Generation: policy.Generation,
	}, true, nil
}

func (e *Executor) issueScratchCLILease(
	ctx context.Context,
	sessionID string,
	scope gitcredentials.Scope,
) (string, string, error) {
	lease, capability, err := e.issueGitCredentialLease(ctx, scope)
	if err == nil {
		return lease.Token, capability.Token, nil
	}
	if ctx.Err() != nil {
		return "", "", ctx.Err()
	}
	e.logger.Warn("workspace GitHub CLI unavailable for scratch session", zap.String("session_id", sessionID))
	return "", "", nil
}

func (e *Executor) persistScratchCLIExecutorAssignment(
	ctx context.Context,
	session *models.TaskSession,
	executorID string,
) error {
	if executorID == "" || session.ExecutorID == executorID {
		return nil
	}
	if isStopTerminalSessionState(session.State) {
		return gitcredentials.ErrScopeDenied
	}
	expectedState := session.State
	session.ExecutorID = executorID
	if err := e.persistSessionFullRowIfCurrentState(ctx, session, expectedState); err != nil {
		return fmt.Errorf("persist selected executor for scratch GitHub credential: %w", err)
	}
	return nil
}

func (e *Executor) resolveTaskGitCredentialPolicy(ctx context.Context, workspaceID string) (TaskGitCredentialPolicy, error) {
	policy := TaskGitCredentialPolicy{Mode: taskGitCredentialsModeManaged}
	if e.githubCredentialPolicyResolver == nil {
		return policy, nil
	}
	resolved, err := e.githubCredentialPolicyResolver.ResolveTaskGitCredentialPolicy(ctx, workspaceID)
	if err != nil {
		return policy, fmt.Errorf("resolve task Git credential policy: %w", err)
	}
	return resolved, nil
}

func (e *Executor) configureExecutorGitCredentials(
	ctx context.Context,
	req *LaunchAgentRequest,
	infos []*repoInfo,
	profileEnvVars []models.ProfileEnvVar,
	hostBridgeProfileResolved bool,
) error {
	if err := removeManagedGitHubCredentials(req); err != nil {
		return err
	}
	clearManagedContributionDestinations(req, infos)
	if err := e.configurePluginGitCredentials(ctx, req, infos, profileEnvVars); err != nil {
		return err
	}
	if !hostBridgeProfileResolved {
		return nil
	}
	return e.configureHostGitHubCredentialBridgeWithProfileEnv(ctx, req, infos, profileEnvVars)
}

func (e *Executor) configurePluginGitCredentials(
	ctx context.Context,
	req *LaunchAgentRequest,
	infos []*repoInfo,
	profileEnvVars []models.ProfileEnvVar,
) error {
	if e.gitCredentialIssuer == nil {
		if hasManagedContributionDestination(infos) {
			return errors.New("managed contribution destination cannot be activated without the GitHub credential broker")
		}
		return nil
	}
	scopes, helpers, err := e.issueGitCredentialScopesWithProfileEnv(ctx, req, infos, false, profileEnvVars)
	if err != nil {
		return err
	}
	if len(scopes) == 0 {
		return nil
	}
	return e.configureGitCredentialEnvironment(req, scopes, helpers)
}

func (e *Executor) configureManagedGitCredentials(
	ctx context.Context,
	req *LaunchAgentRequest,
	infos []*repoInfo,
	profileEnvVars []models.ProfileEnvVar,
	policy TaskGitCredentialPolicy,
) error {
	if err := removeManagedGitHubCredentials(req); err != nil {
		return err
	}
	clearManagedContributionDestinationsForExplicitTokens(req, infos, profileEnvVars)
	if e.gitCredentialIssuer == nil {
		if hasManagedContributionDestination(infos) {
			return errors.New("managed contribution destination cannot be activated without the GitHub credential broker")
		}
		if e.githubCredentialPolicyResolver == nil {
			// Without either service, workspace credential management is inactive.
			return nil
		}
		for _, info := range infos {
			if info != nil && managedGitCredentialProviderForProfile(info.Repository, true, req.Env, profileEnvVars) == gitHubProviderID {
				return errors.New("managed GitHub credentials require the Git credential broker")
			}
		}
		return nil
	}
	scopes, helpers, err := e.issueGitCredentialScopesWithProfileEnv(ctx, req, infos, true, profileEnvVars)
	if err != nil {
		return err
	}
	if len(scopes) == 0 {
		return nil
	}
	account, err := e.issueAccountCredentialScope(ctx, req, infos, profileEnvVars, policy)
	if err != nil {
		return err
	}
	if account != nil {
		scopes = append(scopes, *account)
		helpers[credentialScopeOrigin(*account)] = struct{}{}
	}
	return e.configureGitCredentialEnvironment(req, scopes, helpers)
}

// PreflightManagedGitCredentials validates every task repository binding that
// would use a managed Git credential lease, without cloning or issuing one.
// It is a read-only check meant to run before a new session row is persisted
// (PrepareSession) or before a workflow profile switch tears down the
// current session (see switchSessionForStep), so an irreparable repository
// identity - a foreign/ambiguous provider host, a malformed clone URL -
// rejects the operation before anything is mutated, rather than surfacing as
// a doomed session created later at launch time.
func (e *Executor) PreflightManagedGitCredentials(
	ctx context.Context,
	workspaceID, taskID, executorID, executorProfileID string,
) error {
	metadata := make(map[string]interface{})
	if executorProfileID != "" {
		metadata["executor_profile_id"] = executorProfileID
	}
	execConfig := e.resolveExecutorConfig(ctx, executorID, workspaceID, metadata)
	return e.preflightManagedGitCredentials(ctx, workspaceID, taskID, execConfig)
}

func (e *Executor) preflightManagedGitCredentials(
	ctx context.Context,
	workspaceID, taskID string,
	execConfig executorConfig,
) error {
	if e.gitCredentialIssuer == nil {
		// No broker configured: the managed-credential feature is inactive, so
		// nothing here will ever attempt to resolve a repository's identity.
		return nil
	}
	taskRepos, err := e.repo.ListTaskRepositories(ctx, taskID)
	if err != nil {
		return fmt.Errorf("list task repositories: %w", err)
	}
	type preflightRepository struct {
		repository *models.Repository
	}
	repositories := make([]preflightRepository, 0, len(taskRepos))
	hasGitHub := false
	for _, taskRepo := range taskRepos {
		if taskRepo == nil || taskRepo.RepositoryID == "" {
			continue
		}
		repository, err := e.repo.GetRepository(ctx, taskRepo.RepositoryID)
		if err != nil {
			return fmt.Errorf("load repository %q: %w", taskRepo.RepositoryID, err)
		}
		if repository == nil {
			continue
		}
		repositories = append(repositories, preflightRepository{repository: repository})
		if repositoryCanUseGitHubCredentials(repository) {
			hasGitHub = true
		}
	}
	policy := TaskGitCredentialPolicy{Mode: taskGitCredentialsModeManaged}
	if hasGitHub && e.githubCredentialPolicyResolver != nil {
		resolved, err := e.githubCredentialPolicyResolver.ResolveTaskGitCredentialPolicy(ctx, workspaceID)
		if err != nil {
			return fmt.Errorf("resolve task Git credential policy: %w", err)
		} else {
			policy = resolved
		}
	}
	// A remote executor profile with gh_cli_env supplies an explicit credential
	// for this launch. Managed identity preflight cannot require a broker
	// identity when that executor credential path will be selected.
	if executorProfileHasGitHubToken(execConfig) {
		return nil
	}
	for _, entry := range repositories {
		repository := entry.repository
		providerID := managedGitCredentialProvider(repository, true, nil)
		if providerID == "" {
			continue
		}
		if providerID == gitHubProviderID &&
			(policy.Mode == taskGitCredentialsModeExecutor || executorProfileHasGitHubToken(execConfig)) {
			continue
		}
		if _, _, _, _, _, err := gitCredentialCloneIdentity(repository, repository.ID, e.allowsInsecureHTTPForProvider(providerID)); err != nil {
			return err
		}
	}
	return nil
}

func repositoryCanUseGitHubCredentials(repository *models.Repository) bool {
	if repository == nil {
		return false
	}
	provider := strings.ToLower(strings.TrimSpace(repository.Provider))
	return provider == gitHubProviderID || (provider == "" && repository.SourceType != sourceTypeLocal)
}

func executorProfileHasGitHubToken(execConfig executorConfig) bool {
	if execConfig.ExecutorType == "sprites" && execConfig.ProfileResolved && execConfig.ProfileConfig["sprites_github_login"] != "" {
		return true
	}
	if !executorNeedsResolvedCredentials(execConfig.ExecutorType) {
		return false
	}
	authSecretsJSON, _ := execConfig.Metadata[profileKeyRemoteAuthSecrets].(string)
	if authSecretsJSON == "" {
		return false
	}
	var authSecrets map[string]string
	if err := json.Unmarshal([]byte(authSecretsJSON), &authSecrets); err != nil {
		return false
	}
	return strings.TrimSpace(authSecrets["gh_cli_env"]) != ""
}

func (e *Executor) issueGitCredentialScopesWithProfileEnv(
	ctx context.Context,
	req *LaunchAgentRequest,
	infos []*repoInfo,
	githubManaged bool,
	profileEnvVars []models.ProfileEnvVar,
) ([]githubCredentialScope, map[string]struct{}, error) {
	// Validate every managed repository before issuing the first lease. This avoids
	// leaving a partial lease set when a later task binding is invalid.
	for _, info := range infos {
		if err := validateGitCredentialScopeInfo(info, req, githubManaged, profileEnvVars, e.allowsInsecureHTTPForProvider); err != nil {
			return nil, nil, err
		}
	}

	scopes := make([]githubCredentialScope, 0, len(infos)*2)
	helpers := make(map[string]struct{}, len(infos))
	for _, info := range infos {
		infoScopes, err := e.issueGitCredentialScopesForInfo(ctx, req, info, githubManaged, profileEnvVars)
		if err != nil {
			return nil, nil, err
		}
		for _, scope := range infoScopes {
			scopes = append(scopes, scope)
			helpers[credentialScopeOrigin(scope)] = struct{}{}
		}
	}
	return scopes, helpers, nil
}

func validateGitCredentialScopeInfo(
	info *repoInfo,
	req *LaunchAgentRequest,
	githubManaged bool,
	profileEnvVars []models.ProfileEnvVar,
	allowsInsecureHTTP func(string) bool,
) error {
	if info == nil || info.Repository == nil ||
		managedGitCredentialProviderForProfile(info.Repository, githubManaged, req.Env, profileEnvVars) == "" {
		return nil
	}
	providerID := managedGitCredentialProviderForProfile(info.Repository, githubManaged, req.Env, profileEnvVars)
	allow := allowsInsecureHTTP != nil && allowsInsecureHTTP(providerID)
	_, _, _, _, _, err := gitCredentialCloneIdentity(info.Repository, info.RepositoryID, allow)
	return err
}

func (e *Executor) issueGitCredentialScopesForInfo(
	ctx context.Context,
	req *LaunchAgentRequest,
	info *repoInfo,
	githubManaged bool,
	profileEnvVars []models.ProfileEnvVar,
) ([]githubCredentialScope, error) {
	providerID := ""
	if info != nil && info.Repository != nil {
		providerID = managedGitCredentialProviderForProfile(info.Repository, githubManaged, req.Env, profileEnvVars)
	}
	scopes := make([]githubCredentialScope, 0, 3)
	scope, err := e.issueGitCredentialScopeWithProfileEnv(ctx, req, info, githubManaged, profileEnvVars)
	if err != nil {
		return nil, err
	}
	if scope != nil {
		scopes = append(scopes, *scope)
	}
	if !githubManaged || providerID != gitHubProviderID {
		return scopes, nil
	}
	contributionScope, err := e.issueGitHubContributionCredentialScope(ctx, req, info)
	if err != nil {
		return nil, err
	}
	if contributionScope != nil {
		scopes = append(scopes, *contributionScope)
	}
	destinationScope, err := e.issueGitHubContributionDestinationCredentialScope(ctx, req, info)
	if err != nil {
		return nil, err
	}
	if destinationScope != nil {
		scopes = append(scopes, *destinationScope)
	}
	return scopes, nil
}

func (e *Executor) configureGitCredentialEnvironment(
	req *LaunchAgentRequest,
	scopes []githubCredentialScope,
	helpers map[string]struct{},
) error {
	encodedScopes, err := json.Marshal(scopes)
	if err != nil {
		return fmt.Errorf("encode GitHub credential scopes: %w", err)
	}
	primary := scopes[0]
	req.Env[githubauth.CredentialBrokerURLEnv] = e.gitCredentialBrokerURL
	req.Env[githubauth.CredentialLeaseEnv] = primary.Lease
	req.Env[githubauth.CredentialReissueCapabilityEnv] = primary.ReissueCapability
	req.Env[githubauth.CredentialTaskIDEnv] = primary.TaskID
	req.Env[githubauth.CredentialSessionIDEnv] = primary.SessionID
	req.Env[githubauth.CredentialRepositoryEnv] = primary.RepositoryID
	req.Env[githubauth.CredentialOwnerEnv] = primary.Owner
	req.Env[githubauth.CredentialRepoEnv] = primary.Repo
	req.Env[githubauth.CredentialHostEnv] = primary.Host
	req.Env[githubauth.CredentialScopesEnv] = string(encodedScopes)
	if primary.ScratchCLI {
		return nil
	}
	if strings.EqualFold(primary.Protocol, httpScheme) {
		req.Env[githubauth.CredentialProtocolEnv] = httpScheme
	} else {
		delete(req.Env, githubauth.CredentialProtocolEnv)
	}
	req.Env["GIT_TERMINAL_PROMPT"] = "0"
	switch models.ExecutorType(req.ExecutorType) {
	case "", models.ExecutorTypeLocal, models.ExecutorTypeWorktree:
		if e.agentctlBinaryPath != "" {
			req.Env[githubauth.CredentialHelperPathEnv] = e.agentctlBinaryPath
		}
	}
	for origin := range helpers {
		appendGitConfig(req.Env, "credential."+origin+".helper", "")
		appendGitConfig(req.Env, "credential."+origin+".helper", gitCredentialHelper)
	}
	appendGitConfig(req.Env, "credential.useHttpPath", "true")
	return nil
}

// credentialScopeOrigin is the Git credential URL subsection for one opaque
// lease: the exact transport scheme plus host (and non-default port).
func credentialScopeOrigin(scope githubCredentialScope) string {
	scheme := strings.ToLower(strings.TrimSpace(scope.Protocol))
	if scheme == "" {
		scheme = httpsScheme
	}
	return scheme + "://" + strings.ToLower(scope.Host)
}

func includesGitHubRepository(infos []*repoInfo) bool {
	for _, info := range infos {
		if info != nil && info.Repository != nil && managedGitCredentialProvider(info.Repository, true, nil) == gitHubProviderID {
			return true
		}
	}
	return false
}

func hasManagedContributionDestination(infos []*repoInfo) bool {
	for _, info := range infos {
		if info != nil && info.ContributionDestination != nil {
			return true
		}
	}
	return false
}

func clearManagedContributionDestinations(req *LaunchAgentRequest, infos []*repoInfo) {
	for _, info := range infos {
		if info != nil {
			info.ContributionDestination = nil
		}
	}
	if req == nil {
		return
	}
	req.ContributionDestination = nil
	for index := range req.Repositories {
		req.Repositories[index].ContributionDestination = nil
	}
}

func removeManagedGitHubCredentials(req *LaunchAgentRequest) error {
	return removeManagedGitCredentials(req)
}

func removeManagedGitCredentials(req *LaunchAgentRequest) error {
	if req == nil || req.Env == nil {
		return nil
	}
	for _, key := range []string{
		githubauth.CredentialScratchDeniedEnv,
		githubauth.CredentialBrokerURLEnv,
		githubauth.CredentialHelperPathEnv,
		githubauth.CredentialLeaseEnv,
		githubauth.CredentialReissueCapabilityEnv,
		githubauth.CredentialTaskIDEnv,
		githubauth.CredentialSessionIDEnv,
		githubauth.CredentialRepositoryEnv,
		githubauth.CredentialOwnerEnv,
		githubauth.CredentialRepoEnv,
		githubauth.CredentialHostEnv,
		githubauth.CredentialProtocolEnv,
		githubauth.CredentialScopesEnv,
	} {
		delete(req.Env, key)
	}
	entries, err := gitconfigenv.Filter(req.Env, func(index int, entries []gitconfigenv.Entry) bool {
		entry := entries[index]
		if isCredentialHelperKey(entry.Key) && isManagedGitHubCredentialHelper(entry.Value) {
			return false
		}
		return !isCredentialHelperKey(entry.Key) || entry.Value != "" ||
			index+1 >= len(entries) || entries[index+1].Key != entry.Key ||
			!isManagedGitHubCredentialHelper(entries[index+1].Value)
	})
	if err != nil {
		return fmt.Errorf("remove managed GitHub credential helper: %w", err)
	}
	req.Env = entries
	return nil
}

func isCredentialHelperKey(key string) bool {
	normalized := strings.ToLower(key)
	return (strings.HasPrefix(normalized, "credential.https://") ||
		strings.HasPrefix(normalized, "credential.http://")) && strings.HasSuffix(normalized, ".helper")
}

func isManagedGitHubCredentialHelper(value string) bool {
	return value == gitCredentialHelper || value == legacyShimGitCredentialHelper ||
		value == legacyGitHubCredentialHelper
}

func (e *Executor) issueGitCredentialScopeWithProfileEnv(
	ctx context.Context,
	req *LaunchAgentRequest,
	info *repoInfo,
	githubManaged bool,
	profileEnvVars []models.ProfileEnvVar,
) (*githubCredentialScope, error) {
	if info == nil || info.Repository == nil {
		return nil, nil
	}
	repository := info.Repository
	providerID := managedGitCredentialProviderForProfile(repository, githubManaged, req.Env, profileEnvVars)
	if providerID == "" {
		return nil, nil
	}
	scheme, host, path, owner, repo, err := gitCredentialCloneIdentity(repository, info.RepositoryID, e.allowsInsecureHTTPForProvider(providerID))
	if err != nil {
		return nil, err
	}
	if providerID == gitHubProviderID && !strings.EqualFold(scheme, httpsScheme) {
		// GitHub is HTTPS-only regardless of any plugin policy.
		return nil, fmt.Errorf("GitHub repository descriptor must use HTTPS")
	}
	if err := validateGitHubCredentialBrokerURL(e.gitCredentialBrokerURL, req.ExecutorType); err != nil {
		return nil, err
	}
	scope := gitcredentials.Scope{
		ProviderID: providerID, WorkspaceID: req.WorkspaceID, TaskID: req.TaskID, SessionID: req.SessionID,
		RepositoryID: info.RepositoryID, Scheme: scheme, Host: host, Path: path,
		IdentityProviderID: func() string {
			if providerID == gitHubProviderID {
				return strings.TrimSpace(repository.ProviderRepoID)
			}
			return ""
		}(),
	}
	lease, capability, err := e.issueGitCredentialLease(ctx, scope)
	if err != nil {
		return nil, fmt.Errorf("issue Git credential lease: %w", err)
	}
	if strings.TrimSpace(lease.Token) == "" {
		return nil, fmt.Errorf("issue Git credential lease: empty lease")
	}
	return &githubCredentialScope{
		Lease: lease.Token, ReissueCapability: capability.Token, TaskID: req.TaskID, SessionID: req.SessionID,
		RepositoryID: info.RepositoryID, Owner: owner, Repo: repo, Host: host, Protocol: scheme, Path: path,
		ProviderID: func() string {
			if providerID == gitHubProviderID {
				return strings.TrimSpace(repository.ProviderRepoID)
			}
			return ""
		}(),
	}, nil
}

func (e *Executor) issueGitHubContributionCredentialScope(
	ctx context.Context,
	req *LaunchAgentRequest,
	info *repoInfo,
) (*githubCredentialScope, error) {
	if info == nil || info.Repository == nil || info.RemoteContribution == nil {
		return nil, nil
	}
	binding := info.RemoteContribution
	if err := binding.Validate(); err != nil {
		return nil, fmt.Errorf("validate remote contribution credential scope: %w", err)
	}
	if binding.Provider != models.RemoteContributionProviderGitHub {
		return nil, nil
	}
	if !strings.EqualFold(binding.SourceRepository.Host, defaultGitHubHost) {
		return nil, fmt.Errorf("remote contribution source is not a GitHub repository")
	}
	parts := strings.Split(binding.SourceRepository.Path, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return nil, fmt.Errorf("remote contribution GitHub source identity is invalid")
	}
	targetOwner := strings.TrimSpace(info.Repository.ProviderOwner)
	targetRepo := strings.TrimSpace(info.Repository.ProviderName)
	if strings.EqualFold(parts[0], targetOwner) && strings.EqualFold(parts[1], targetRepo) {
		return nil, nil
	}
	if !binding.CollaborationAllowed {
		return nil, fmt.Errorf("remote contribution does not permit collaboration")
	}
	return e.issueGitHubCredentialScopeForIdentity(
		ctx, req, info.RepositoryID, parts[0], parts[1], defaultGitHubHost, binding.SourceRepository.ProviderID, "", nil,
	)
}

func (e *Executor) issueGitHubContributionDestinationCredentialScope(
	ctx context.Context,
	req *LaunchAgentRequest,
	info *repoInfo,
) (*githubCredentialScope, error) {
	destination := info.ContributionDestination
	if destination == nil {
		return nil, nil
	}
	if err := destination.Validate(); err != nil {
		return nil, fmt.Errorf("validate contribution destination credential scope: %w", err)
	}
	if destination.Provider != models.ContributionDestinationProviderGitHub || info.Repository == nil {
		return nil, nil
	}
	if !strings.EqualFold(destination.SourceRepository.Host, defaultGitHubHost) ||
		!strings.EqualFold(destination.TargetRepository.Host, defaultGitHubHost) {
		return nil, fmt.Errorf("contribution destination is not a GitHub repository")
	}
	canonicalPath := strings.TrimSpace(info.Repository.ProviderOwner) + "/" + strings.TrimSpace(info.Repository.ProviderName)
	if !strings.EqualFold(destination.SourceRepository.Path, canonicalPath) {
		return nil, fmt.Errorf("contribution destination source does not match the canonical repository")
	}
	if strings.TrimSpace(info.Repository.ProviderRepoID) == "" ||
		!strings.EqualFold(destination.SourceRepository.ProviderID, info.Repository.ProviderRepoID) {
		return nil, fmt.Errorf("contribution destination source provider identity does not match the canonical repository")
	}
	if destination.CredentialBinding == nil {
		return nil, fmt.Errorf("contribution destination credential binding is missing")
	}
	parts := strings.Split(destination.TargetRepository.Path, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return nil, fmt.Errorf("contribution destination GitHub target identity is invalid")
	}
	if strings.EqualFold(destination.TargetRepository.Path, canonicalPath) {
		return nil, nil
	}
	return e.issueGitHubCredentialScopeForIdentity(
		ctx, req, info.RepositoryID, parts[0], parts[1], defaultGitHubHost,
		destination.TargetRepository.ProviderID, destination.SourceRepository.ProviderID, destination.CredentialBinding,
	)
}

func (e *Executor) issueGitHubCredentialScopeForIdentity(
	ctx context.Context,
	req *LaunchAgentRequest,
	repositoryID, owner, repo, host string,
	providerID, parentProviderID string,
	destinationBinding *models.ContributionDestinationCredentialBinding,
) (*githubCredentialScope, error) {
	if err := validateGitHubCredentialBrokerURL(e.gitCredentialBrokerURL, req.ExecutorType); err != nil {
		return nil, err
	}
	path := "/" + owner + "/" + repo + ".git"
	scope := gitcredentials.Scope{
		ProviderID: gitHubProviderID, WorkspaceID: req.WorkspaceID, TaskID: req.TaskID, SessionID: req.SessionID,
		RepositoryID: repositoryID, Host: host, Path: path,
		IdentityProviderID: providerID, ParentProviderID: parentProviderID,
	}
	if destinationBinding != nil {
		encodedBinding, err := json.Marshal(destinationBinding)
		if err != nil {
			return nil, fmt.Errorf("encode contribution destination credential binding: %w", err)
		}
		scope.CredentialBinding = string(encodedBinding)
	}
	lease, capability, err := e.issueGitCredentialLease(ctx, scope)
	if err != nil {
		return nil, fmt.Errorf("issue Git credential lease: %w", err)
	}
	if strings.TrimSpace(lease.Token) == "" {
		return nil, fmt.Errorf("issue Git credential lease: empty lease")
	}
	return &githubCredentialScope{
		Lease: lease.Token, ReissueCapability: capability.Token, TaskID: req.TaskID, SessionID: req.SessionID,
		RepositoryID: repositoryID, Owner: owner, Repo: repo, Host: host, Protocol: httpsScheme, Path: path,
		ProviderID: providerID, ParentProviderID: parentProviderID,
	}, nil
}

func (e *Executor) issueGitCredentialLease(
	ctx context.Context,
	scope gitcredentials.Scope,
) (gitcredentials.Lease, gitcredentials.ReissueCapability, error) {
	if issuer, ok := e.gitCredentialIssuer.(GitCredentialLeaseReissuer); ok {
		lease, capability, err := issuer.IssueWithReissueCapability(ctx, scope)
		if err == nil {
			return lease, capability, nil
		}
		if !errors.Is(err, gitcredentials.ErrReissueUnavailable) {
			return gitcredentials.Lease{}, gitcredentials.ReissueCapability{}, err
		}
	}
	lease, err := e.gitCredentialIssuer.Issue(ctx, scope)
	return lease, gitcredentials.ReissueCapability{}, err
}

func managedGitCredentialProvider(repository *models.Repository, githubManaged bool, env map[string]string) string {
	return managedGitCredentialProviderForProfile(repository, githubManaged, env, nil)
}

func managedGitCredentialProviderForProfile(
	repository *models.Repository,
	githubManaged bool,
	env map[string]string,
	profileEnvVars []models.ProfileEnvVar,
) string {
	if repository == nil {
		return ""
	}
	if repository.SourceType == sourceTypeLocal && strings.TrimSpace(repository.Provider) == "" {
		return ""
	}
	providerID := strings.ToLower(strings.TrimSpace(repository.Provider))
	if providerID == "" {
		providerID = gitHubProviderID
	}
	// Native GitLab credentials keep their existing executor path. The generic
	// broker is reserved for managed GitHub credentials and manifest-owned
	// plugin providers.
	if providerID == gitLabProviderID {
		return ""
	}
	if providerID == gitHubProviderID && (!githubManaged || hasExplicitGitHubTokenForRepository(env, profileEnvVars, repository)) {
		return ""
	}
	return providerID
}

func clearManagedContributionDestinationsForExplicitTokens(
	req *LaunchAgentRequest,
	infos []*repoInfo,
	profileEnvVars []models.ProfileEnvVar,
) {
	explicitRepositories := make(map[string]struct{}, len(infos))
	var env map[string]string
	if req != nil {
		env = req.Env
	}
	for _, info := range infos {
		if info == nil || info.Repository == nil ||
			managedGitCredentialProvider(info.Repository, true, nil) != gitHubProviderID ||
			!hasExplicitGitHubTokenForRepository(env, profileEnvVars, info.Repository) {
			continue
		}
		info.ContributionDestination = nil
		explicitRepositories[info.RepositoryID] = struct{}{}
	}
	if req == nil {
		return
	}
	if _, found := explicitRepositories[req.RepositoryID]; found {
		req.ContributionDestination = nil
	}
	for index := range req.Repositories {
		if _, found := explicitRepositories[req.Repositories[index].RepositoryID]; found {
			req.Repositories[index].ContributionDestination = nil
		}
	}
}

func hasExplicitGitHubTokenForRepository(
	env map[string]string,
	profileEnvVars []models.ProfileEnvVar,
	repository *models.Repository,
) bool {
	if repository == nil {
		return false
	}
	_, host, _, _, _, err := gitCredentialCloneIdentity(repository, repository.ID, false)
	if err != nil {
		return false
	}
	return hasExplicitGitHubToken(env, host) || hasExplicitGitHubTokenInProfile(profileEnvVars, host)
}

func gitCredentialCloneIdentity(
	repository *models.Repository, repositoryID string, allowInsecureHTTP bool,
) (scheme, host, path, owner, repo string, err error) {
	if repository == nil {
		return "", "", "", "", "", fmt.Errorf("repository %q is required", repositoryID)
	}
	identity, err := gitcredentials.ResolveRepositoryIdentity(gitcredentials.RepositoryIdentityInput{
		RepositoryID: repositoryID, Provider: repository.Provider, ProviderHost: repository.ProviderHost,
		ProviderOwner: repository.ProviderOwner, ProviderName: repository.ProviderName, RemoteURL: repository.RemoteURL,
		AllowInsecureHTTP: allowInsecureHTTP,
	})
	if err != nil {
		return "", "", "", "", "", err
	}
	return identity.Scheme, identity.Host, identity.Path, identity.Owner, identity.Repository, nil
}

func validateGitHubCredentialBrokerURL(raw, executorType string) error {
	parsed, err := url.ParseRequestURI(strings.TrimSpace(raw))
	if err != nil || parsed.Host == "" || parsed.User != nil || parsed.Fragment != "" {
		return fmt.Errorf("%w: absolute endpoint is required", ErrGitHubCredentialBrokerURL)
	}
	if parsed.Scheme == httpsScheme {
		return nil
	}
	if parsed.Scheme != httpScheme || executorNeedsResolvedCredentials(executorType) || !isLoopbackHost(parsed.Hostname()) {
		return fmt.Errorf("%w: HTTPS is required for non-local executors", ErrGitHubCredentialBrokerURL)
	}
	return nil
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func appendGitConfig(env map[string]string, key, value string) {
	count, _ := strconv.Atoi(env["GIT_CONFIG_COUNT"])
	env[fmt.Sprintf("GIT_CONFIG_KEY_%d", count)] = key
	env[fmt.Sprintf("GIT_CONFIG_VALUE_%d", count)] = value
	env["GIT_CONFIG_COUNT"] = strconv.Itoa(count + 1)
}

// injectGitLabWorkspaceCredentials overrides inherited GitLab credentials
// with the current workspace's configured connection.
func (e *Executor) injectGitLabWorkspaceCredentials(ctx context.Context, req *LaunchAgentRequest) {
	if req.Env == nil {
		req.Env = make(map[string]string)
	}
	req.Env[envGitLabToken] = ""
	req.Env[envGitLabHost] = ""
	req.Env[envKandevGitLabHost] = ""
	removeGitLabCredentialHelpers(req.Env)
	if e.gitlabCredentials == nil || req.WorkspaceID == "" {
		return
	}
	host, token, err := e.gitlabCredentials.ResolveGitLabExecutionCredentials(ctx, req.WorkspaceID)
	if err != nil || strings.TrimSpace(host) == "" {
		e.logger.Debug("GitLab execution credentials unavailable for workspace")
		return
	}
	req.Env[envGitLabToken] = strings.TrimSpace(token)
	req.Env[envGitLabHost] = strings.TrimSpace(host)
	req.Env[envKandevGitLabHost] = strings.TrimSpace(host)
	appendGitLabCredentialHelper(req.Env, host)
}

func removeGitLabCredentialHelpers(env map[string]string) {
	count, _ := strconv.Atoi(env["GIT_CONFIG_COUNT"])
	type entry struct{ key, value string }
	entries := make([]entry, 0, count)
	for i := 0; i < count; i++ {
		keyName := fmt.Sprintf("GIT_CONFIG_KEY_%d", i)
		valueName := fmt.Sprintf("GIT_CONFIG_VALUE_%d", i)
		key, keyOK := env[keyName]
		value, valueOK := env[valueName]
		delete(env, keyName)
		delete(env, valueName)
		if keyOK && valueOK && (!strings.HasPrefix(strings.ToLower(key), "credential.http") || value != gitLabCredentialHelper) {
			entries = append(entries, entry{key: key, value: value})
		}
	}
	for i, item := range entries {
		env[fmt.Sprintf("GIT_CONFIG_KEY_%d", i)] = item.key
		env[fmt.Sprintf("GIT_CONFIG_VALUE_%d", i)] = item.value
	}
	if len(entries) == 0 {
		delete(env, "GIT_CONFIG_COUNT")
		return
	}
	env["GIT_CONFIG_COUNT"] = strconv.Itoa(len(entries))
}

func appendGitLabCredentialHelper(env map[string]string, host string) {
	origin, err := url.Parse(strings.TrimSpace(host))
	if err != nil || (origin.Scheme != httpScheme && origin.Scheme != httpsScheme) || origin.Host == "" ||
		origin.User != nil || (origin.Path != "" && origin.Path != "/") {
		return
	}
	origin.Path = ""
	origin.RawPath = ""
	origin.RawQuery = ""
	origin.Fragment = ""

	count, _ := strconv.Atoi(env["GIT_CONFIG_COUNT"])
	for i := 0; i < count; i++ {
		key := env[fmt.Sprintf("GIT_CONFIG_KEY_%d", i)]
		if strings.EqualFold(key, "credential."+origin.String()+".helper") {
			env[fmt.Sprintf("GIT_CONFIG_VALUE_%d", i)] = gitLabCredentialHelper
			return
		}
	}
	env[fmt.Sprintf("GIT_CONFIG_KEY_%d", count)] = "credential." + origin.String() + ".helper"
	env[fmt.Sprintf("GIT_CONFIG_VALUE_%d", count)] = gitLabCredentialHelper
	env["GIT_CONFIG_COUNT"] = strconv.Itoa(count + 1)
}

func cloneStringMap(values map[string]string) map[string]string {
	if values == nil {
		return nil
	}
	cloned := make(map[string]string, len(values))
	for key, value := range values {
		cloned[key] = value
	}
	return cloned
}

// resolveRemoteCredentials resolves only the legacy gh_cli_env Git selection.
// Provider method secrets are resolved by lifecycle from the authorized
// profile with scope-aware reads and managed-credential origin.
func (e *Executor) resolveRemoteCredentials(ctx context.Context, req *LaunchAgentRequest, metadata map[string]interface{}) error {
	if req.Env == nil {
		req.Env = make(map[string]string)
	}
	return e.resolveGitHubCLIEnv(ctx, req, metadata)
}

func (e *Executor) resolveGitHubCLIEnv(ctx context.Context, req *LaunchAgentRequest, metadata map[string]interface{}) error {
	raw := ""
	if req.ExecutorProfileResolved {
		raw = req.ExecutorProfileConfig[profileKeyRemoteAuthSecrets]
	} else {
		raw, _ = metadata[profileKeyRemoteAuthSecrets].(string)
	}
	if raw == "" {
		return nil
	}
	var authSecrets map[string]string
	if err := json.Unmarshal([]byte(raw), &authSecrets); err != nil {
		e.logger.Debug("failed to parse remote_auth_secrets", zap.Error(err))
		return nil
	}
	secretID := strings.TrimSpace(authSecrets["gh_cli_env"])
	if secretID == "" || req.Env[envGitHubToken] != "" {
		return nil
	}
	if e.secretStore == nil {
		return nil
	}
	value, err := e.revealRemoteAuthSecret(ctx, secretID, req.WorkspaceID)
	if err != nil {
		return fmt.Errorf("resolve selected GitHub CLI secret: %w", err)
	}
	req.Env[envGitHubToken] = value
	req.Env[envGHToken] = value
	return nil
}

// methodIDToEnvVar maps remote auth method IDs to environment variable names.
func methodIDToEnvVar(methodID string) string {
	switch methodID {
	case "gh_cli_env":
		return envGitHubToken
	default:
		// For agent-specific methods like "agent:claude_code:env:ANTHROPIC_API_KEY"
		if strings.HasPrefix(methodID, "agent:") && strings.Contains(methodID, ":env:") {
			parts := strings.Split(methodID, ":env:")
			if len(parts) == 2 {
				return parts[1]
			}
		}
		return ""
	}
}
