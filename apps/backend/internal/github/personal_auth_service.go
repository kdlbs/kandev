package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/credentialrefresh"
)

const personalTokenRefreshMargin = 5 * time.Minute

var (
	ErrPersonalIdentityChanged    = errors.New("refreshed GitHub identity does not match the connected user")
	ErrPersonalTokenInvalid       = errors.New("personal GitHub token is missing or expired")
	ErrPersonalRefreshUnavailable = errors.New("personal GitHub credential refresh is temporarily unavailable")
	ErrPersonalConnectionStale    = errors.New("personal GitHub connection changed")
)

type personalOAuth interface {
	githubAppOAuth
	RefreshUserToken(context.Context, string) (GitHubOAuthTokens, error)
}

// PersonalConnectionRepository owns the atomic boundary between encrypted
// personal secrets and user-connection metadata. Replace must either commit
// all values or preserve the previous row and both previous secrets.
type PersonalConnectionRepository interface {
	GetWorkspaceConnection(context.Context, string) (*WorkspaceConnection, error)
	GetUserConnection(context.Context, string, string) (*UserConnection, error)
	GetPersonalConnectionGeneration(context.Context, string, string) (int64, error)
	GetPersonalTokens(context.Context, string, string) (GitHubOAuthTokens, error)
	GetPersonalTokensForConnection(context.Context, *UserConnection) (GitHubOAuthTokens, error)
	ReplacePersonalConnection(context.Context, *UserConnection, GitHubOAuthTokens, int64) error
	ReplacePersonalConnectionForFlow(
		context.Context,
		*UserConnection,
		GitHubOAuthTokens,
		int64,
		WorkspaceConnectionExpectation,
	) error
	MarkPersonalConnectionInvalid(context.Context, string, string, int64, error) error
	RevokePersonalConnection(context.Context, string, string) error
	RevokePersonalConnectionIfUnchanged(context.Context, *UserConnection) (bool, error)
	RevokeWorkspacePersonalConnections(context.Context, string) error
}

type PersonalAuthConfig struct {
	AppCredentialGeneration int64
	GitHubHost              string
	RegistrationID          string
	ClientID                string
	CallbackURL             string
}

type PersonalAuthStart struct {
	URL       string    `json:"url"`
	State     string    `json:"state"`
	ExpiresAt time.Time `json:"expires_at"`
}

type PersonalAuthCallback struct {
	WorkspaceID string
	UserID      string
	State       string
	Code        string
}

type PersonalAuthResult struct {
	WorkspaceID string
	Connection  UserConnection
}

type PersonalAuthService struct {
	config                PersonalAuthConfig
	flows                 *OAuthFlowManager
	repo                  PersonalConnectionRepository
	oauth                 personalOAuth
	now                   func() time.Time
	refresh               *credentialrefresh.Coordinator
	pendingStore          *personalPendingStore
	workspaceMutationLock func(string) *sync.Mutex
}

type personalPendingStore struct {
	mu      sync.Mutex
	entries map[string]personalPendingReplacement
}

func newPersonalPendingStore() *personalPendingStore {
	return &personalPendingStore{entries: make(map[string]personalPendingReplacement)}
}

type personalPendingReplacement struct {
	connection         UserConnection
	tokens             GitHubOAuthTokens
	expectedGeneration int64
	installationID     int64
	verified           bool
}

func personalPendingKey(workspaceID, userID string) string {
	return workspaceID + "\x00" + userID
}

func NewPersonalAuthService(
	config PersonalAuthConfig,
	flows *OAuthFlowManager,
	repo PersonalConnectionRepository,
	oauth personalOAuth,
) *PersonalAuthService {
	return &PersonalAuthService{
		config: config, flows: flows, repo: repo, oauth: oauth, now: time.Now,
		refresh: credentialrefresh.New(nil), pendingStore: newPersonalPendingStore(),
	}
}

// SetCredentialRefreshCoordinator shares one serialized refresh coordinator
// across App runtimes and provider consumers.
// SetPersonalPendingStore shares retained replacement pairs across App runtime
// replacements. A rotated pair must survive the runtime that started the
// exchange so a transient commit failure does not replay the consumed token.
func (s *PersonalAuthService) setPersonalPendingStore(store *personalPendingStore) {
	if s != nil && store != nil {
		s.pendingStore = store
	}
}

func (s *PersonalAuthService) SetCredentialRefreshCoordinator(coordinator *credentialrefresh.Coordinator) {
	if s != nil && coordinator != nil {
		s.refresh = coordinator
	}
}

func (s *PersonalAuthService) SetWorkspaceMutationLock(lock func(string) *sync.Mutex) {
	if s != nil {
		s.workspaceMutationLock = lock
	}
}

func (s *PersonalAuthService) Start(
	ctx context.Context,
	workspaceID, userID string,
) (PersonalAuthStart, error) {
	if s == nil || s.flows == nil || s.repo == nil {
		return PersonalAuthStart{}, errors.New("personal GitHub authentication is not configured")
	}
	if err := validatePersonalAuthConfig(s.config); err != nil {
		return PersonalAuthStart{}, err
	}
	workspace, err := s.requireActiveAppWorkspace(ctx, workspaceID)
	if err != nil {
		return PersonalAuthStart{}, err
	}
	personalGeneration, err := s.repo.GetPersonalConnectionGeneration(ctx, workspaceID, userID)
	if err != nil {
		return PersonalAuthStart{}, fmt.Errorf("load personal GitHub connection: %w", err)
	}
	host, err := connectionHost(workspace.GitHubHost)
	if err != nil {
		return PersonalAuthStart{}, err
	}
	configuredHost, err := connectionHost(s.config.GitHubHost)
	if err != nil || host.String() != configuredHost.String() {
		return PersonalAuthStart{}, ErrOAuthFlowStale
	}
	expected := workspaceConnectionExpectation(workspace)
	flow, err := s.flows.Start(ctx, OAuthFlowRequest{
		WorkspaceID:       workspaceID,
		UserID:            userID,
		AppRegistrationID: s.config.RegistrationID,
		Kind:              AuthFlowKindPersonal,
		RedirectURI:       s.config.CallbackURL, ExpectedAppCredentialGeneration: s.config.AppCredentialGeneration,
		GitHubHost:                         host.String(),
		ExpectedWorkspaceSource:            expected.Source,
		ExpectedWorkspaceGeneration:        expected.CredentialGeneration,
		ExpectedInstallationID:             expected.InstallationID,
		ExpectedWorkspaceAppRegistrationID: expected.AppRegistrationID,
		ExpectedPersonalGeneration:         personalGeneration,
	})
	if err != nil {
		return PersonalAuthStart{}, err
	}
	authorizeURL := &url.URL{Scheme: "https", Host: host.String(), Path: "/login/oauth/authorize"}
	query := authorizeURL.Query()
	query.Set("client_id", s.config.ClientID)
	query.Set("redirect_uri", s.config.CallbackURL)
	query.Set("state", flow.State)
	if flow.PKCEChallenge != "" {
		query.Set("code_challenge", flow.PKCEChallenge)
		query.Set("code_challenge_method", "S256")
	}
	authorizeURL.RawQuery = query.Encode()
	return PersonalAuthStart{URL: authorizeURL.String(), State: flow.State, ExpiresAt: flow.ExpiresAt}, nil
}

func (s *PersonalAuthService) Complete(
	ctx context.Context,
	callback PersonalAuthCallback,
) (PersonalAuthResult, error) {
	if s == nil || s.flows == nil || s.repo == nil || s.oauth == nil {
		return PersonalAuthResult{}, errors.New("personal GitHub authentication is not configured")
	}
	flow, err := consumeCallbackFlow(
		ctx, s.flows, callback.State, callback.WorkspaceID, callback.UserID,
		s.config.RegistrationID, AuthFlowKindPersonal,
	)
	if err != nil {
		return PersonalAuthResult{}, err
	}
	unlock := s.lockWorkspace(flow.WorkspaceID)
	defer unlock()
	workspace, err := s.requireActiveAppWorkspace(ctx, flow.WorkspaceID)
	if err != nil {
		return PersonalAuthResult{}, err
	}
	if !matchesWorkspaceConnectionExpectation(workspace, authFlowWorkspaceExpectation(flow)) {
		return PersonalAuthResult{}, ErrOAuthFlowStale
	}
	tokens, user, err := s.verifyPersonalCallback(ctx, callback, flow, *workspace.InstallationID)
	if err != nil {
		return PersonalAuthResult{}, err
	}
	connection, err := s.savePersonalConnection(ctx, flow, user, tokens)
	if err != nil {
		return PersonalAuthResult{}, err
	}
	return PersonalAuthResult{WorkspaceID: flow.WorkspaceID, Connection: connection}, nil
}

func (s *PersonalAuthService) verifyPersonalCallback(
	ctx context.Context,
	callback PersonalAuthCallback,
	flow *AuthFlow,
	installationID int64,
) (GitHubOAuthTokens, GitHubOAuthUser, error) {
	if err := validateAuthFlowRegistration(flow, s.config.GitHubHost, s.config.AppCredentialGeneration, s.config.CallbackURL); err != nil {
		return GitHubOAuthTokens{}, GitHubOAuthUser{}, err
	}
	if callback.Code == "" || (defaultOAuthPolicy(flow.OAuthPolicy) == OAuthPolicyPKCES256 && flow.PKCEVerifier == "") {
		return GitHubOAuthTokens{}, GitHubOAuthUser{}, ErrPersonalTokenInvalid
	}
	tokens, err := s.oauth.ExchangeUserCode(ctx, callback.Code, flow.PKCEVerifier, s.config.CallbackURL)
	if err != nil {
		return GitHubOAuthTokens{}, GitHubOAuthUser{}, fmt.Errorf(
			"exchange personal GitHub authorization: %w", err,
		)
	}
	if err := validatePersonalTokens(tokens, s.now()); err != nil {
		return GitHubOAuthTokens{}, GitHubOAuthUser{}, err
	}
	user, err := s.oauth.GetOAuthUser(ctx, tokens.AccessToken)
	if err != nil || user.ID <= 0 || strings.TrimSpace(user.Login) == "" {
		return GitHubOAuthTokens{}, GitHubOAuthUser{}, fmt.Errorf(
			"verify personal GitHub user: %w", associationError(err),
		)
	}
	accessible, err := s.oauth.UserCanAccessInstallation(ctx, tokens.AccessToken, installationID)
	if err != nil || !accessible {
		return GitHubOAuthTokens{}, GitHubOAuthUser{}, fmt.Errorf(
			"verify personal GitHub installation access: %w", associationError(err),
		)
	}
	return tokens, user, nil
}

func (s *PersonalAuthService) savePersonalConnection(
	ctx context.Context,
	flow *AuthFlow,
	user GitHubOAuthUser,
	tokens GitHubOAuthTokens,
) (UserConnection, error) {
	existing, err := s.repo.GetUserConnection(ctx, flow.WorkspaceID, flow.UserID)
	if err != nil {
		return UserConnection{}, fmt.Errorf("load personal GitHub connection: %w", err)
	}
	currentGeneration, err := s.repo.GetPersonalConnectionGeneration(ctx, flow.WorkspaceID, flow.UserID)
	if err != nil {
		return UserConnection{}, fmt.Errorf("load personal GitHub generation: %w", err)
	}
	connection := newUserConnection(
		flow.WorkspaceID, flow.UserID, flow.AppRegistrationID, user, tokens, existing,
	)
	connection.CredentialGeneration = flow.ExpectedPersonalGeneration + 1
	if currentGeneration != flow.ExpectedPersonalGeneration {
		return UserConnection{}, ErrOAuthFlowStale
	}
	if err := s.repo.ReplacePersonalConnectionForFlow(
		ctx,
		&connection,
		tokens,
		flow.ExpectedPersonalGeneration,
		authFlowWorkspaceExpectation(flow),
	); err != nil {
		return UserConnection{}, fmt.Errorf("atomically save personal GitHub connection: %w", err)
	}
	return connection, nil
}

func (s *PersonalAuthService) ResolvePersonalToken(
	ctx context.Context,
	workspaceID, userID string,
) (string, *UserConnection, error) {
	if s == nil || s.repo == nil || s.oauth == nil {
		return "", nil, ErrGitHubPersonalRequired
	}
	workspace, err := s.requireActiveAppWorkspace(ctx, workspaceID)
	if err != nil {
		return "", nil, err
	}
	connection, tokens, err := s.loadPersonalConnection(ctx, workspaceID, userID)
	if errors.Is(err, ErrPersonalConnectionStale) {
		// A rotation can overlap both snapshot reads. Use the shared refresh
		// to observe its committed connection before returning a token.
		return s.coalescedPersonalTokenRefresh(ctx, workspaceID, userID, *workspace.InstallationID)
	}
	if err != nil {
		return "", nil, err
	}
	if token, pendingConnection, pendingErr := s.retryPendingPersonalReplacement(ctx, workspaceID, userID, connection); pendingErr != nil {
		if !errors.Is(pendingErr, ErrPersonalConnectionStale) {
			return "", nil, pendingErr
		}
	} else if token != "" {
		return token, pendingConnection, nil
	}
	now := s.now().UTC()
	if personalTokenFresh(tokens, now) {
		return tokens.AccessToken, connection, nil
	}
	return s.coalescedPersonalTokenRefresh(ctx, workspaceID, userID, *workspace.InstallationID)
}

type personalRefreshResult struct {
	token      string
	connection *UserConnection
}

func (s *PersonalAuthService) coalescedPersonalTokenRefresh(
	ctx context.Context,
	workspaceID, userID string,
	installationID int64,
) (string, *UserConnection, error) {
	if s.refresh == nil {
		s.refresh = credentialrefresh.New(nil)
	}
	value, err := s.refresh.Do(ctx, s.refreshKey(workspaceID, userID), func(refreshCtx context.Context) (any, error) {
		connection, tokens, loadErr := s.loadPersonalConnection(refreshCtx, workspaceID, userID)
		if loadErr != nil {
			return nil, loadErr
		}
		if token, pendingConnection, pendingErr := s.retryPendingPersonalReplacement(
			refreshCtx, workspaceID, userID, connection,
		); pendingErr != nil {
			if !errors.Is(pendingErr, ErrPersonalConnectionStale) {
				return nil, pendingErr
			}
		} else if token != "" {
			return personalRefreshResult{token: token, connection: pendingConnection}, nil
		}
		now := s.now().UTC()
		if personalTokenFresh(tokens, now) {
			return personalRefreshResult{token: tokens.AccessToken, connection: connection}, nil
		}
		token, refreshedConnection, refreshErr := s.refreshPersonalToken(
			refreshCtx, workspaceID, userID, installationID, connection, tokens, now,
		)
		if refreshErr != nil {
			return nil, refreshErr
		}
		return personalRefreshResult{token: token, connection: refreshedConnection}, nil
	})
	if err != nil {
		return "", nil, err
	}
	value, err = s.recheckPersonalRefreshAuthority(ctx, workspaceID, userID, installationID, value)
	if err != nil {
		return "", nil, err
	}
	result := value.(personalRefreshResult)
	return result.token, result.connection, nil
}

// recheckPersonalRefreshAuthority keeps revocation and reconnect authoritative.
// A caller that waited on a shared flight receives the current committed view,
// never a candidate that a newer connection replaced.
func (s *PersonalAuthService) recheckPersonalRefreshAuthority(
	ctx context.Context,
	workspaceID, userID string,
	installationID int64,
	value any,
) (any, error) {
	result := value.(personalRefreshResult)
	workspace, err := s.requireActiveAppWorkspace(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	if workspace.InstallationID == nil || *workspace.InstallationID != installationID {
		return nil, ErrPersonalConnectionStale
	}
	current, tokens, err := s.loadPersonalConnection(ctx, workspaceID, userID)
	if err != nil {
		return nil, err
	}
	if result.connection == nil || current.CredentialGeneration <= result.connection.CredentialGeneration {
		return result, nil
	}
	if personalTokenFresh(tokens, s.now().UTC()) {
		return personalRefreshResult{token: tokens.AccessToken, connection: current}, nil
	}
	return nil, ErrPersonalConnectionStale
}

func personalTokenFresh(tokens GitHubOAuthTokens, now time.Time) bool {
	return tokens.AccessToken != "" &&
		(tokens.AccessExpiresAt.IsZero() || tokens.AccessExpiresAt.After(now.Add(personalTokenRefreshMargin)))
}

func (s *PersonalAuthService) refreshKey(workspaceID, userID string) string {
	host := s.config.GitHubHost
	if canonical, err := connectionHost(host); err == nil {
		host = canonical.String()
	}
	return credentialrefresh.ProviderGitHub + ":" +
		UserRefreshTokenSecretKeyForHost(workspaceID, userID, host)
}

func (s *PersonalAuthService) loadPersonalConnection(
	ctx context.Context,
	workspaceID, userID string,
) (*UserConnection, GitHubOAuthTokens, error) {
	for attempt := 0; ; attempt++ {
		connection, err := s.repo.GetUserConnection(ctx, workspaceID, userID)
		if err != nil {
			return nil, GitHubOAuthTokens{}, fmt.Errorf("load personal GitHub connection: %w", err)
		}
		if connection == nil || connection.Status != ConnectionStatusActive {
			return nil, GitHubOAuthTokens{}, ErrGitHubPersonalRequired
		}
		if connection.AppRegistrationID != s.config.RegistrationID {
			return nil, GitHubOAuthTokens{}, ErrGitHubPersonalRequired
		}
		tokens, err := s.repo.GetPersonalTokensForConnection(ctx, connection)
		if errors.Is(err, ErrPersonalConnectionStale) && attempt == 0 {
			continue
		}
		if err != nil {
			return nil, GitHubOAuthTokens{}, fmt.Errorf("load personal GitHub tokens: %w", err)
		}
		return connection, tokens, nil
	}
}

func (s *PersonalAuthService) refreshPersonalToken(
	ctx context.Context,
	workspaceID, userID string,
	installationID int64,
	connection *UserConnection,
	tokens GitHubOAuthTokens,
	now time.Time,
) (string, *UserConnection, error) {
	outcome := credentialrefresh.OutcomeUnavailable
	defer func() { s.refresh.Record(credentialrefresh.ProviderGitHub, outcome) }()
	if tokens.RefreshToken == "" || (tokens.RefreshExpiresAt != nil && !tokens.RefreshExpiresAt.After(now)) {
		outcome = credentialrefresh.OutcomeAuthRequired
		s.markInvalid(ctx, workspaceID, userID, connection.CredentialGeneration, ErrPersonalTokenInvalid)
		return "", nil, ErrPersonalTokenInvalid
	}

	refreshed, err := s.oauth.RefreshUserToken(ctx, tokens.RefreshToken)
	if err != nil {
		if isDefinitivePersonalAuthFailure(err) {
			outcome = credentialrefresh.OutcomeAuthRequired
			s.markInvalid(ctx, workspaceID, userID, connection.CredentialGeneration, err)
			return "", nil, ErrPersonalTokenInvalid
		}
		return "", nil, ErrPersonalRefreshUnavailable
	}
	if err := validatePersonalTokens(refreshed, now); err != nil {
		outcome = credentialrefresh.OutcomeAuthRequired
		s.markInvalid(ctx, workspaceID, userID, connection.CredentialGeneration, err)
		return "", nil, err
	}
	user, err := s.verifyRefreshedPersonalUser(ctx, workspaceID, userID, installationID, connection, refreshed)
	if err != nil {
		if isDefinitivePersonalAuthFailure(err) || errors.Is(err, ErrPersonalTokenInvalid) ||
			errors.Is(err, ErrPersonalIdentityChanged) ||
			errors.Is(err, ErrInstallationAssociationUnverified) {
			outcome = credentialrefresh.OutcomeAuthRequired
			return "", nil, err
		}
		s.rememberPendingPersonalPair(
			workspaceID, userID, *connection, refreshed, connection.CredentialGeneration,
			installationID, false,
		)
		return "", nil, err
	}
	replacement := newUserConnection(
		workspaceID, userID, s.config.RegistrationID, user, refreshed, connection,
	)
	if err := s.replacePersonalConnectionWithRetry(
		ctx, &replacement, refreshed, connection.CredentialGeneration, installationID,
	); err != nil {
		if errors.Is(err, ErrPersonalConnectionStale) || errors.Is(err, ErrOAuthFlowStale) {
			return "", nil, err
		}
		return "", nil, ErrPersonalRefreshUnavailable
	}
	outcome = credentialrefresh.OutcomeOK
	return refreshed.AccessToken, &replacement, nil
}

func (s *PersonalAuthService) replacePersonalConnectionWithRetry(
	ctx context.Context,
	connection *UserConnection,
	tokens GitHubOAuthTokens,
	expectedGeneration int64,
	installationID int64,
) error {
	err := s.repo.ReplacePersonalConnection(ctx, connection, tokens, expectedGeneration)
	if err == nil || errors.Is(err, ErrPersonalConnectionStale) || errors.Is(err, ErrOAuthFlowStale) {
		if err == nil {
			s.clearPendingPersonalReplacement(connection.WorkspaceID, connection.UserID)
		}
		return err
	}
	retryErr := s.repo.ReplacePersonalConnection(ctx, connection, tokens, expectedGeneration)
	if retryErr == nil {
		s.clearPendingPersonalReplacement(connection.WorkspaceID, connection.UserID)
		return nil
	}
	if errors.Is(retryErr, ErrPersonalConnectionStale) || errors.Is(retryErr, ErrOAuthFlowStale) {
		return retryErr
	}
	s.rememberPendingPersonalPair(
		connection.WorkspaceID, connection.UserID, *connection, tokens,
		expectedGeneration, installationID, true,
	)
	return retryErr
}

func (s *PersonalAuthService) rememberPendingPersonalPair(
	workspaceID, userID string,
	connection UserConnection,
	tokens GitHubOAuthTokens,
	expectedGeneration int64,
	installationID int64,
	verified bool,
) {
	s.pendingStore.mu.Lock()
	s.pendingStore.entries[personalPendingKey(workspaceID, userID)] = personalPendingReplacement{
		connection: connection, tokens: tokens,
		expectedGeneration: expectedGeneration,
		installationID:     installationID, verified: verified,
	}
	s.pendingStore.mu.Unlock()
}

func (s *PersonalAuthService) retryPendingPersonalReplacement(
	ctx context.Context,
	workspaceID, userID string,
	connection *UserConnection,
) (string, *UserConnection, error) {
	s.pendingStore.mu.Lock()
	pending, ok := s.pendingStore.entries[personalPendingKey(workspaceID, userID)]
	s.pendingStore.mu.Unlock()
	if !ok {
		return "", nil, nil
	}
	if connection == nil || pending.expectedGeneration != connection.CredentialGeneration {
		s.clearPendingPersonalReplacement(workspaceID, userID)
		return "", nil, ErrPersonalConnectionStale
	}
	replacement := pending.connection
	if !pending.verified {
		user, err := s.verifyRefreshedPersonalUser(
			ctx, workspaceID, userID, pending.installationID, connection, pending.tokens,
		)
		if err != nil {
			if isDefinitivePersonalAuthFailure(err) || errors.Is(err, ErrPersonalIdentityChanged) ||
				errors.Is(err, ErrInstallationAssociationUnverified) {
				s.clearPendingPersonalReplacement(workspaceID, userID)
			}
			return "", nil, err
		}
		replacement = newUserConnection(
			workspaceID, userID, s.config.RegistrationID, user, pending.tokens, connection,
		)
	}
	if err := s.repo.ReplacePersonalConnection(ctx, &replacement, pending.tokens, pending.expectedGeneration); err != nil {
		if errors.Is(err, ErrPersonalConnectionStale) || errors.Is(err, ErrOAuthFlowStale) {
			s.clearPendingPersonalReplacement(workspaceID, userID)
			return "", nil, ErrPersonalConnectionStale
		}
		return "", nil, ErrPersonalRefreshUnavailable
	}
	s.clearPendingPersonalReplacement(workspaceID, userID)
	return pending.tokens.AccessToken, &replacement, nil
}

func (s *PersonalAuthService) clearPendingPersonalReplacement(workspaceID, userID string) {
	s.pendingStore.mu.Lock()
	delete(s.pendingStore.entries, personalPendingKey(workspaceID, userID))
	s.pendingStore.mu.Unlock()
}

func (s *PersonalAuthService) verifyRefreshedPersonalUser(
	ctx context.Context,
	workspaceID, userID string,
	installationID int64,
	connection *UserConnection,
	refreshed GitHubOAuthTokens,
) (GitHubOAuthUser, error) {
	user, err := s.oauth.GetOAuthUser(ctx, refreshed.AccessToken)
	if err != nil && !isDefinitivePersonalAuthFailure(err) {
		user, err = s.oauth.GetOAuthUser(ctx, refreshed.AccessToken)
	}
	if err != nil {
		if isDefinitivePersonalAuthFailure(err) {
			s.markInvalid(ctx, workspaceID, userID, connection.CredentialGeneration, err)
			return GitHubOAuthUser{}, ErrPersonalTokenInvalid
		}
		return GitHubOAuthUser{}, ErrPersonalRefreshUnavailable
	}
	if user.ID != connection.GitHubUserID {
		s.markInvalid(ctx, workspaceID, userID, connection.CredentialGeneration, ErrPersonalIdentityChanged)
		return GitHubOAuthUser{}, ErrPersonalIdentityChanged
	}
	accessible, err := s.oauth.UserCanAccessInstallation(ctx, refreshed.AccessToken, installationID)
	if err != nil {
		if !isDefinitivePersonalAuthFailure(err) {
			return GitHubOAuthUser{}, ErrPersonalRefreshUnavailable
		}
		s.markInvalid(ctx, workspaceID, userID, connection.CredentialGeneration, ErrInstallationAssociationUnverified)
		return GitHubOAuthUser{}, ErrInstallationAssociationUnverified
	}
	if !accessible {
		s.markInvalid(ctx, workspaceID, userID, connection.CredentialGeneration, ErrInstallationAssociationUnverified)
		return GitHubOAuthUser{}, ErrInstallationAssociationUnverified
	}
	return user, nil
}

func (s *PersonalAuthService) Revoke(ctx context.Context, workspaceID, userID string) error {
	if s == nil || s.repo == nil {
		return nil
	}
	unlock := s.lockWorkspace(workspaceID)
	defer unlock()
	return s.repo.RevokePersonalConnection(ctx, workspaceID, userID)
}

func (s *PersonalAuthService) lockWorkspace(workspaceID string) func() {
	if s.workspaceMutationLock == nil {
		return func() {}
	}
	lock := s.workspaceMutationLock(workspaceID)
	lock.Lock()
	return lock.Unlock
}

func (s *PersonalAuthService) RevokeWorkspace(ctx context.Context, workspaceID string) error {
	if s == nil || s.repo == nil {
		return nil
	}
	return s.repo.RevokeWorkspacePersonalConnections(ctx, workspaceID)
}

func (s *PersonalAuthService) ReconcileAuthorizationRevocation(
	ctx context.Context,
	snapshot *UserConnection,
) (bool, error) {
	if s == nil || s.repo == nil || s.oauth == nil || snapshot == nil {
		return false, nil
	}
	unlock := s.lockWorkspace(snapshot.WorkspaceID)
	defer unlock()
	current, err := s.repo.GetUserConnection(ctx, snapshot.WorkspaceID, snapshot.UserID)
	if err != nil || !sameUserConnectionVersion(current, snapshot) {
		return false, err
	}
	tokens, err := s.repo.GetPersonalTokens(ctx, snapshot.WorkspaceID, snapshot.UserID)
	if err != nil {
		return false, err
	}
	user, err := s.oauth.GetOAuthUser(ctx, tokens.AccessToken)
	if err == nil && user.ID == current.GitHubUserID {
		return false, nil
	}
	if err != nil && !isDefinitivePersonalAuthFailure(err) {
		return false, err
	}
	return s.repo.RevokePersonalConnectionIfUnchanged(ctx, current)
}

func isDefinitivePersonalAuthFailure(err error) bool {
	var oauthErr *GitHubOAuthError
	if errors.As(err, &oauthErr) {
		return oauthErr.Code == "invalid_grant" || oauthErr.StatusCode == http.StatusUnauthorized
	}
	var apiErr *GitHubAPIError
	return errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusUnauthorized
}

func (s *PersonalAuthService) requireActiveAppWorkspace(
	ctx context.Context,
	workspaceID string,
) (*WorkspaceConnection, error) {
	connection, err := s.repo.GetWorkspaceConnection(ctx, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("load GitHub workspace connection: %w", err)
	}
	if connection == nil || connection.Source != ConnectionSourceGitHubAppInstallation ||
		connection.Status != ConnectionStatusActive || connection.InstallationID == nil ||
		connection.AppRegistrationID != s.config.RegistrationID {
		return nil, ErrGitHubPersonalRequired
	}
	host, err := connectionHost(connection.GitHubHost)
	configuredHost, configuredErr := connectionHost(s.config.GitHubHost)
	if err != nil || configuredErr != nil || host.String() != configuredHost.String() {
		return nil, ErrGitHubPersonalRequired
	}
	return connection, nil
}

func (s *PersonalAuthService) markInvalid(
	ctx context.Context,
	workspaceID, userID string,
	expectedGeneration int64,
	reason error,
) {
	_ = s.repo.MarkPersonalConnectionInvalid(
		ctx, workspaceID, userID, expectedGeneration, fixedPersonalAuthReason(reason),
	)
}

// fixedPersonalAuthReason keeps raw provider diagnostics out of durable
// connection metadata. The caller still receives the detailed error.
func fixedPersonalAuthReason(reason error) error {
	switch {
	case errors.Is(reason, ErrPersonalIdentityChanged):
		return ErrPersonalIdentityChanged
	case errors.Is(reason, ErrInstallationAssociationUnverified):
		return ErrInstallationAssociationUnverified
	default:
		return ErrPersonalTokenInvalid
	}
}

func personalConnectionGeneration(connection *UserConnection) int64 {
	if connection == nil {
		return 0
	}
	return connection.CredentialGeneration
}

func sameUserConnectionVersion(current, expected *UserConnection) bool {
	return current != nil && expected != nil &&
		current.WorkspaceID == expected.WorkspaceID && current.UserID == expected.UserID &&
		current.AppRegistrationID == expected.AppRegistrationID &&
		current.GitHubUserID == expected.GitHubUserID &&
		current.CredentialGeneration == expected.CredentialGeneration &&
		current.UpdatedAt.Equal(expected.UpdatedAt)
}

func newUserConnection(
	workspaceID, userID, registrationID string,
	user GitHubOAuthUser,
	tokens GitHubOAuthTokens,
	existing *UserConnection,
) UserConnection {
	generation := int64(1)
	var createdAt time.Time
	if existing != nil {
		generation = existing.CredentialGeneration + 1
		createdAt = existing.CreatedAt
	}
	return UserConnection{
		WorkspaceID:          workspaceID,
		UserID:               userID,
		AppRegistrationID:    registrationID,
		GitHubUserID:         user.ID,
		Login:                user.Login,
		Status:               ConnectionStatusActive,
		AccessExpiresAt:      tokens.AccessExpiresAt,
		RefreshExpiresAt:     tokens.RefreshExpiresAt,
		CredentialGeneration: generation,
		CreatedAt:            createdAt,
	}
}

func validatePersonalTokens(tokens GitHubOAuthTokens, now time.Time) error {
	if tokens.AccessToken == "" || (!tokens.AccessExpiresAt.IsZero() && !tokens.AccessExpiresAt.After(now)) {
		return ErrPersonalTokenInvalid
	}
	if tokens.RefreshExpiresAt != nil && !tokens.RefreshExpiresAt.After(now) {
		return ErrPersonalTokenInvalid
	}
	return nil
}

func validatePersonalAuthConfig(config PersonalAuthConfig) error {
	if strings.TrimSpace(config.RegistrationID) == "" {
		return errors.New("GitHub App registration ID is required")
	}
	if strings.TrimSpace(config.ClientID) == "" {
		return errors.New("GitHub App client ID is required")
	}
	callback, err := url.Parse(config.CallbackURL)
	if err != nil || !callback.IsAbs() || callback.Host == "" {
		return errors.New("personal GitHub callback URL must be absolute")
	}
	return nil
}
