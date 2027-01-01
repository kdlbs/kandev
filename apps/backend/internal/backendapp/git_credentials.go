package backendapp

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/common/githubhost"
	"github.com/kandev/kandev/internal/gitcredentials"
	"github.com/kandev/kandev/internal/githubauth"
	"github.com/kandev/kandev/internal/plugins"
	"github.com/kandev/kandev/internal/repoclone"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	"github.com/kdlbs/kandev/pluginsdk"
)

const (
	gitCredentialGitHubProviderID = "github"
	gitCredentialGitHubHost       = "github.com"
	gitCredentialHTTPScheme       = "https"
)

type gitHubCredentialSource interface {
	GitCredentialResolver() gitcredentials.Resolver
	VerifyContributionDestinationForWorkspace(
		context.Context, string, string, string, string, string, string, string,
	) error
}

type gitCredentialTaskRepository interface {
	GetTask(context.Context, string) (*taskmodels.Task, error)
	GetTaskSession(context.Context, string) (*taskmodels.TaskSession, error)
	GetRepository(context.Context, string) (*taskmodels.Repository, error)
	ListTaskRepositories(context.Context, string) ([]*taskmodels.TaskRepository, error)
}

func newGitCredentialBroker(
	githubSvc gitHubCredentialSource,
	pluginSvc *plugins.Service,
	repo gitCredentialTaskRepository,
	reissueSigner *gitcredentials.ReissueCapabilitySigner,
) *gitcredentials.Broker {
	resolvers := make([]gitcredentials.Resolver, 0, 2)
	if githubSvc != nil {
		resolvers = append(resolvers, githubSvc.GitCredentialResolver())
	}
	if pluginSvc != nil {
		resolvers = append(resolvers, pluginGitCredentialResolver{service: pluginCredentialServiceAdapter{service: pluginSvc}})
	}
	broker := gitcredentials.NewBroker(
		gitcredentials.NewCompositeResolver(resolvers...),
		&githubBrokerScopeAuthorizer{
			repo:                     repo,
			provider:                 githubSvc,
			pluginInsecureHTTPPolicy: pluginInsecureHTTPPolicy(pluginSvc),
		},
	)
	broker.SetReissueCapabilitySigner(reissueSigner)
	return broker
}

func pluginInsecureHTTPPolicy(pluginSvc *plugins.Service) func(string) bool {
	if pluginSvc == nil {
		return nil
	}
	return pluginSvc.AllowsInsecureHTTPForProvider
}

// pluginGitCredentialResolver resolves only live, active manifest-declared
// repository providers. It never caches a returned secret, so each helper
// redemption observes plugin-side OAuth rotation.
type pluginGitCredentialResolver struct {
	service pluginCredentialService
}

type pluginCredentialRemote interface {
	ResolveGitCredential(context.Context, *pluginsdk.ResolveGitCredentialRequest) (*pluginsdk.ResolveGitCredentialResponse, error)
}

type pluginCredentialBindingRemote interface {
	GetGitCredentialBinding(context.Context, *pluginsdk.GitCredentialBindingRequest) (*pluginsdk.GitCredentialBindingResponse, error)
}

type pluginCredentialService interface {
	Provider(string) (id, version string, remote pluginCredentialRemote, found bool)
	AllowsInsecureHTTPForProvider(string) bool
}

type githubCloneCredentialService interface {
	ResolveGitCredentialForHost(
		context.Context, string, string, string, string, string,
	) (username, password string, err error)
}

type repositoryCloneCredentialProvider struct {
	github  githubCloneCredentialService
	plugins pluginCredentialService
}

func newRepositoryCloneCredentialProvider(
	github githubCloneCredentialService, pluginService *plugins.Service,
) repoclone.GitCredentialProvider {
	var pluginAdapter pluginCredentialService
	if pluginService != nil {
		pluginAdapter = pluginCredentialServiceAdapter{service: pluginService}
	}
	return repositoryCloneCredentialProvider{github: github, plugins: pluginAdapter}
}

func (p repositoryCloneCredentialProvider) ResolveGitCredential(
	ctx context.Context, request repoclone.GitCredentialRequest,
) (string, string, error) {
	providerID := strings.ToLower(strings.TrimSpace(request.Provider))
	if providerID == "" {
		providerID = gitCredentialGitHubProviderID
	}
	if providerID == gitCredentialGitHubProviderID {
		if p.github == nil {
			return "", "", repoclone.ErrWorkspaceCredentialUnavailable
		}
		return p.resolveGitHubCloneCredential(ctx, request, providerID)
	}
	if p.plugins == nil {
		return "", "", repoclone.ErrWorkspaceCredentialUnavailable
	}
	allowInsecureHTTP := p.plugins.AllowsInsecureHTTPForProvider(providerID)
	if err := repoclone.ValidateCloneOrigin(request.CloneURL, request.ProviderHost, allowInsecureHTTP); err != nil {
		return "", "", fmt.Errorf("plugin clone credential origin: %w", err)
	}
	parsed, err := url.Parse(strings.TrimSpace(request.CloneURL))
	if err != nil || parsed.Host == "" || parsed.Path == "" {
		return "", "", fmt.Errorf("plugin clone credential URL is invalid")
	}
	origin, err := repoclone.ProviderOrigin(request.CloneURL, allowInsecureHTTP)
	if err != nil {
		return "", "", fmt.Errorf("plugin clone credential origin: %w", err)
	}
	originURL, err := url.Parse(origin)
	if err != nil || originURL.Host == "" {
		return "", "", fmt.Errorf("plugin clone credential origin is invalid")
	}
	credential, err := (pluginGitCredentialResolver{service: p.plugins}).Resolve(ctx, gitcredentials.Scope{
		ProviderID: providerID, WorkspaceID: request.WorkspaceID,
		TaskID: request.TaskID, SessionID: request.SessionID, RepositoryID: request.RepositoryID,
		Scheme: strings.ToLower(originURL.Scheme), Host: originURL.Host, Path: parsed.Path,
	})
	if err != nil {
		return "", "", err
	}
	return credential.Username, credential.Password, nil
}

type pluginCredentialServiceAdapter struct{ service *plugins.Service }

func (a pluginCredentialServiceAdapter) Provider(providerID string) (string, string, pluginCredentialRemote, bool) {
	if a.service == nil || a.service.Registry() == nil || a.service.Runtime() == nil {
		return "", "", nil, false
	}
	for _, record := range a.service.Registry().List() {
		if record.Status != plugins.StatusActive || !declaresProvider(record.RepositoryProviders, providerID) {
			continue
		}
		remote, running := a.service.Runtime().Get(record.ID)
		if !running || remote == nil {
			return "", "", nil, false
		}
		return record.ID, record.Version, remote, true
	}
	return "", "", nil, false
}

func (a pluginCredentialServiceAdapter) AllowsInsecureHTTPForProvider(providerID string) bool {
	return a.service != nil && a.service.AllowsInsecureHTTPForProvider(providerID)
}

func (r pluginGitCredentialResolver) Supports(providerID string) bool {
	_, _, _, found := r.provider(providerID)
	return found
}

func (r pluginGitCredentialResolver) Binding(ctx context.Context, scope gitcredentials.Scope) (string, error) {
	_, _, remote, found := r.provider(scope.ProviderID)
	if !found {
		return "", gitcredentials.ErrUnsupported
	}
	binder, ok := remote.(pluginCredentialBindingRemote)
	if !ok {
		// A legacy plugin can still be active and resolve credentials, but its
		// generation cannot prove a lease remained valid after issuance.
		return "", gitcredentials.ErrUnsupported
	}
	response, err := binder.GetGitCredentialBinding(ctx, &pluginsdk.GitCredentialBindingRequest{
		ProviderID: scope.ProviderID, WorkspaceID: scope.WorkspaceID, TaskID: scope.TaskID,
		SessionID: scope.SessionID, RepositoryID: scope.RepositoryID, Host: scope.Host, Path: scope.Path,
	})
	if err != nil {
		return "", fmt.Errorf("resolve plugin Git credential binding: %w", err)
	}
	if response == nil || strings.TrimSpace(response.Binding) == "" {
		return "", gitcredentials.ErrLeaseRevoked
	}
	return response.Binding, nil
}

func (r pluginGitCredentialResolver) Resolve(ctx context.Context, scope gitcredentials.Scope) (gitcredentials.Credential, error) {
	_, _, remote, found := r.provider(scope.ProviderID)
	if !found {
		return gitcredentials.Credential{}, gitcredentials.ErrUnsupported
	}
	response, err := remote.ResolveGitCredential(ctx, &pluginsdk.ResolveGitCredentialRequest{
		ProviderID: scope.ProviderID, WorkspaceID: scope.WorkspaceID, TaskID: scope.TaskID,
		SessionID: scope.SessionID, RepositoryID: scope.RepositoryID, Host: scope.Host, Path: scope.Path,
	})
	if err != nil {
		return gitcredentials.Credential{}, fmt.Errorf("resolve plugin Git credential: %w", err)
	}
	if response == nil || strings.TrimSpace(response.Username) == "" || strings.TrimSpace(response.Secret) == "" {
		return gitcredentials.Credential{}, gitcredentials.ErrLeaseRevoked
	}
	expiresAt, err := pluginCredentialExpiry(response.ExpiresAt)
	if err != nil {
		return gitcredentials.Credential{}, err
	}
	return gitcredentials.Credential{Username: response.Username, Password: response.Secret, ExpiresAt: expiresAt}, nil
}

func (r pluginGitCredentialResolver) provider(providerID string) (string, string, pluginCredentialRemote, bool) {
	if r.service == nil {
		return "", "", nil, false
	}
	return r.service.Provider(providerID)
}

func declaresProvider(providers []string, want string) bool {
	for _, provider := range providers {
		if strings.EqualFold(strings.TrimSpace(provider), strings.TrimSpace(want)) {
			return true
		}
	}
	return false
}

func pluginCredentialExpiry(raw string) (time.Time, error) {
	if strings.TrimSpace(raw) == "" {
		return time.Time{}, nil
	}
	expiresAt, err := time.Parse(time.RFC3339, raw)
	if err != nil || !expiresAt.After(time.Now()) {
		return time.Time{}, fmt.Errorf("plugin returned invalid Git credential expiry")
	}
	return expiresAt, nil
}

func (a *githubBrokerScopeAuthorizer) AuthorizeGitCredential(ctx context.Context, scope gitcredentials.Scope) error {
	if a == nil || a.repo == nil {
		return fmt.Errorf("task repository is unavailable")
	}
	if err := a.authorizeTaskSession(ctx, scope.WorkspaceID, scope.TaskID, scope.SessionID); err != nil {
		return err
	}
	if scope.RepositoryFree() {
		return a.authorizeWorkspaceAccount(ctx, scope)
	}
	if _, err := a.authorizeTaskRepository(ctx, scope.TaskID, scope.RepositoryID); err != nil {
		return err
	}
	if !strings.EqualFold(scope.ProviderID, gitCredentialGitHubProviderID) {
		return a.authorizeRepositoryIdentity(ctx, scope)
	}
	repository, err := a.repo.GetRepository(ctx, scope.RepositoryID)
	if err != nil {
		return err
	}
	host, _, err := repositoryHTTPSIdentity(repository)
	if err != nil || !strings.EqualFold(host, scope.Host) || normalizedCredentialScheme(scope.Scheme) != gitCredentialHTTPScheme {
		return fmt.Errorf("repository host does not match lease scope")
	}
	owner, repo, err := gitCredentialScopeOwnerRepo(scope.Path)
	if err != nil {
		return err
	}
	if err := a.AuthorizeGitHubRepositoryWithIdentity(
		ctx, scope.WorkspaceID, scope.TaskID, scope.SessionID, scope.RepositoryID,
		owner, repo, scope.IdentityProviderID, scope.ParentProviderID,
	); err == nil {
		return nil
	}
	// Legacy GitHub rows may omit ProviderHost while their persisted clone URL
	// still proves github.com. This fallback is upstream-only. Preserve any
	// provider identity carried by the lease before using that legacy proof;
	// fork credentials must pass the destination check above.
	if !strings.EqualFold(scope.Host, gitCredentialGitHubHost) {
		return fmt.Errorf("repository identity does not match lease scope")
	}
	return a.authorizeLegacyGitHubRepositoryIdentity(ctx, scope)
}

// authorizeWorkspaceAccount covers both repository-free grants. Only the
// scratch grant also requires that the task has no repository.
func (a *githubBrokerScopeAuthorizer) authorizeWorkspaceAccount(ctx context.Context, scope gitcredentials.Scope) error {
	authority, ok := a.provider.(interface {
		AuthorizeScratchCLI(context.Context, string, string, int64) error
	})
	if !ok || scope.ProviderID != gitCredentialGitHubProviderID {
		return gitcredentials.ErrScopeDenied
	}
	session, err := a.repo.GetTaskSession(ctx, scope.SessionID)
	if err != nil || session == nil || session.ExecutorID != scope.ExecutorID || session.ExecutorActorUserID != scope.ActorID {
		return gitcredentials.ErrScopeDenied
	}
	if scope.ScratchCLI {
		if err := a.requireScratchInventory(ctx, session); err != nil {
			return err
		}
	}
	return authority.AuthorizeScratchCLI(ctx, scope.WorkspaceID, scope.ActorID, scope.Generation)
}

// requireScratchInventory keeps the scratch grant away from repository tasks.
func (a *githubBrokerScopeAuthorizer) requireScratchInventory(ctx context.Context, session *taskmodels.TaskSession) error {
	if session.RepositoryID != "" {
		return gitcredentials.ErrScopeDenied
	}
	repositories, err := a.repo.ListTaskRepositories(ctx, session.TaskID)
	if err != nil || len(repositories) != 0 {
		return gitcredentials.ErrScopeDenied
	}
	return nil
}

func gitCredentialScopeOwnerRepo(path string) (string, string, error) {
	trimmed := strings.TrimSuffix(strings.Trim(path, "/"), ".git")
	owner, repo, found := strings.Cut(trimmed, "/")
	if !found || owner == "" || repo == "" || strings.Contains(repo, "/") {
		return "", "", fmt.Errorf("repository identity does not match lease scope")
	}
	return owner, repo, nil
}

func (a *githubBrokerScopeAuthorizer) authorizeRepositoryIdentity(ctx context.Context, scope gitcredentials.Scope) error {
	repository, err := a.repo.GetRepository(ctx, scope.RepositoryID)
	if err != nil {
		return err
	}
	return authorizeRepositoryIdentityRecord(repository, scope, a.allowsInsecureHTTPForProvider(scope.ProviderID))
}

func (a *githubBrokerScopeAuthorizer) authorizeLegacyGitHubRepositoryIdentity(
	ctx context.Context, scope gitcredentials.Scope,
) error {
	if strings.TrimSpace(scope.ParentProviderID) != "" {
		return fmt.Errorf("repository parent identity does not match lease scope")
	}
	repository, err := a.repo.GetRepository(ctx, scope.RepositoryID)
	if err != nil {
		return err
	}
	if identity := strings.TrimSpace(scope.IdentityProviderID); identity != "" &&
		(repository == nil || !strings.EqualFold(strings.TrimSpace(repository.ProviderRepoID), identity)) {
		return fmt.Errorf("repository provider identity does not match lease scope")
	}
	return authorizeRepositoryIdentityRecord(repository, scope, false)
}

func authorizeRepositoryIdentityRecord(
	repository *taskmodels.Repository, scope gitcredentials.Scope, allowInsecureHTTP bool,
) error {
	if repository == nil {
		return fmt.Errorf("repository identity does not match lease scope")
	}
	providerID := strings.TrimSpace(repository.Provider)
	if providerID == "" {
		providerID = gitCredentialGitHubProviderID
	}
	if repository.WorkspaceID != scope.WorkspaceID ||
		!strings.EqualFold(providerID, scope.ProviderID) {
		return fmt.Errorf("repository identity does not match lease scope")
	}
	scheme, host, path, err := repositoryIdentity(repository, allowInsecureHTTP)
	if err != nil || !strings.EqualFold(host, scope.Host) ||
		normalizedCredentialScheme(scheme) != normalizedCredentialScheme(scope.Scheme) ||
		githubauth.CanonicalCredentialPath(path) != githubauth.CanonicalCredentialPath(scope.Path) {
		return fmt.Errorf("repository identity does not match lease scope")
	}
	return nil
}

func normalizedCredentialScheme(raw string) string {
	scheme := strings.ToLower(strings.TrimSpace(raw))
	if scheme == "" {
		return gitCredentialHTTPScheme
	}
	return scheme
}

func repositoryHTTPSIdentity(repository *taskmodels.Repository) (string, string, error) {
	scheme, host, path, err := repositoryIdentity(repository, false)
	if err != nil {
		return "", "", err
	}
	if scheme != gitCredentialHTTPScheme {
		return "", "", fmt.Errorf("repository must use HTTPS")
	}
	return host, path, nil
}

func repositoryIdentity(repository *taskmodels.Repository, allowInsecureHTTP bool) (string, string, string, error) {
	if repository == nil {
		return "", "", "", fmt.Errorf("repository is required")
	}
	identity, err := gitcredentials.ResolveRepositoryIdentity(gitcredentials.RepositoryIdentityInput{
		RepositoryID: repository.ID, Provider: repository.Provider, ProviderHost: repository.ProviderHost,
		ProviderOwner: repository.ProviderOwner, ProviderName: repository.ProviderName, RemoteURL: repository.RemoteURL,
		AllowInsecureHTTP: allowInsecureHTTP,
	})
	if err != nil {
		return "", "", "", err
	}
	return identity.Scheme, identity.Host, identity.Path, nil
}

func (p repositoryCloneCredentialProvider) resolveGitHubCloneCredential(ctx context.Context, request repoclone.GitCredentialRequest, providerID string) (string, string, error) {
	raw := request.ProviderHost
	if raw == "" {
		raw = gitCredentialGitHubHost
	}
	host, err := githubhost.Parse(raw)
	if err != nil {
		return "", "", err
	}
	if err := repoclone.ValidateHTTPSCloneOrigin(request.CloneURL, host.WebURL()); err != nil {
		return "", "", fmt.Errorf("GitHub clone credential origin: %w", err)
	}
	cloneURL, err := url.Parse(request.CloneURL)
	if err != nil || !strings.EqualFold(strings.TrimSuffix(strings.TrimPrefix(cloneURL.Path, "/"), ".git"), request.Owner+"/"+request.Name) {
		return "", "", fmt.Errorf("GitHub clone credential repository does not match the requested scope")
	}
	return p.github.ResolveGitCredentialForHost(ctx, request.WorkspaceID, providerID, host.String(), request.Owner, request.Name)
}

func isValidGitHubProviderHost(raw string) bool {
	_, err := githubhost.Parse(raw)
	return err == nil
}
