package github

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

var ErrInstallationAssociationUnverified = errors.New("GitHub App installation association could not be verified")

type GitHubOAuthTokens struct {
	AccessToken      string
	RefreshToken     string
	AccessExpiresAt  time.Time
	RefreshExpiresAt *time.Time
}

type GitHubOAuthUser struct {
	ID    int64  `json:"id"`
	Login string `json:"login"`
}

type githubAppOAuth interface {
	ExchangeUserCode(ctx context.Context, code, pkceVerifier, redirectURI string) (GitHubOAuthTokens, error)
	GetOAuthUser(ctx context.Context, accessToken string) (GitHubOAuthUser, error)
	UserCanAccessInstallation(ctx context.Context, accessToken string, installationID int64) (bool, error)
}

type appInstallationVerifier interface {
	GetInstallation(context.Context, int64) (AppInstallation, error)
}

type appInstallationStore interface {
	GetWorkspaceConnection(context.Context, string) (*WorkspaceConnection, error)
	ReplaceWorkspaceConnection(
		context.Context,
		*WorkspaceConnection,
		WorkspaceConnectionExpectation,
	) error
}

type workspaceConnectionGenerationReader interface {
	GetWorkspaceConnectionCredentialGeneration(context.Context, string) (int64, error)
}

type appInstallationActorStore interface {
	InstallationActorContext(context.Context, string) (context.Context, error)
	ReplaceWorkspaceConnectionForActor(context.Context, string, *WorkspaceConnection, WorkspaceConnectionExpectation) error
}

type AppInstallationConfig struct {
	AppCredentialGeneration int64
	GitHubHost              string
	RegistrationID          string
	Slug                    string
	ClientID                string
	CallbackURL             string
}

type AppInstallationOptions struct {
	TeamManaged    *bool
	InstallationID *int64
}

type AppInstallationStart struct {
	URL       string    `json:"url"`
	State     string    `json:"state"`
	ExpiresAt time.Time `json:"expires_at"`
}

type AppInstallationCallback struct {
	WorkspaceID    string
	UserID         string
	State          string
	Code           string
	SetupAction    string
	InstallationID int64
}

type AppInstallationResult struct {
	WorkspaceID     string
	Installation    AppInstallation
	AuthorizingUser GitHubOAuthUser
}

type AppInstallationService struct {
	config                        AppInstallationConfig
	flows                         *OAuthFlowManager
	store                         appInstallationStore
	app                           appInstallationVerifier
	oauth                         githubAppOAuth
	installationAccessRetryDelays []time.Duration
}

func NewAppInstallationService(
	config AppInstallationConfig,
	flows *OAuthFlowManager,
	store appInstallationStore,
	app appInstallationVerifier,
	oauth githubAppOAuth,
) *AppInstallationService {
	return &AppInstallationService{
		config: config, flows: flows, store: store, app: app, oauth: oauth,
		installationAccessRetryDelays: []time.Duration{
			250 * time.Millisecond, 500 * time.Millisecond, time.Second, 2 * time.Second,
		},
	}
}

func (s *AppInstallationService) Start(
	ctx context.Context,
	workspaceID, userID string,
	options ...AppInstallationOptions,
) (AppInstallationStart, error) {
	if s == nil || s.flows == nil || s.store == nil {
		return AppInstallationStart{}, errors.New("GitHub App installation service is not configured")
	}
	if err := validateAppInstallationConfig(s.config); err != nil {
		return AppInstallationStart{}, err
	}
	var request AppInstallationOptions
	if len(options) > 0 {
		request = options[0]
	}
	if request.InstallationID != nil && (*request.InstallationID <= 0 || strings.TrimSpace(s.config.ClientID) == "") {
		return AppInstallationStart{}, errors.New("positive installation ID and App client ID are required")
	}
	existing, err := s.store.GetWorkspaceConnection(ctx, workspaceID)
	if err != nil {
		return AppInstallationStart{}, fmt.Errorf("load GitHub workspace connection: %w", err)
	}
	team, err := s.authorizeManagement(ctx, workspaceID, request.TeamManaged)
	if err != nil {
		return AppInstallationStart{}, err
	}
	host, err := connectionHost(s.config.GitHubHost)
	if err != nil {
		return AppInstallationStart{}, err
	}
	expected := workspaceConnectionExpectation(existing)
	if generationReader, ok := s.store.(workspaceConnectionGenerationReader); ok {
		expected.CredentialGeneration, err = generationReader.GetWorkspaceConnectionCredentialGeneration(ctx, workspaceID)
		if err != nil {
			return AppInstallationStart{}, fmt.Errorf("load workspace credential generation: %w", err)
		}
	}
	flow, err := s.flows.Start(ctx, OAuthFlowRequest{
		TeamManaged:       team,
		WorkspaceID:       workspaceID,
		UserID:            userID,
		AppRegistrationID: s.config.RegistrationID,
		Kind:              AuthFlowKindAppInstallation,
		RedirectURI:       s.config.CallbackURL, ExpectedAppCredentialGeneration: s.config.AppCredentialGeneration,
		GitHubHost:                         host.String(),
		ExpectedWorkspaceSource:            expected.Source,
		ExpectedWorkspaceGeneration:        expected.CredentialGeneration,
		ExpectedInstallationID:             expected.InstallationID,
		TargetInstallationID:               request.InstallationID,
		ExpectedWorkspaceAppRegistrationID: expected.AppRegistrationID,
	})
	if err != nil {
		return AppInstallationStart{}, err
	}
	return AppInstallationStart{
		URL:   s.startURL(host.String(), flow, request.InstallationID != nil),
		State: flow.State, ExpiresAt: flow.ExpiresAt,
	}, nil
}

func (s *AppInstallationService) startURL(host string, flow OAuthFlowStart, existing bool) string {
	entry := &url.URL{Scheme: "https", Host: host, Path: "/apps/" + s.config.Slug + "/installations/new"}
	query := entry.Query()
	query.Set("state", flow.State)
	if existing {
		entry.Path = "/login/oauth/authorize"
		query.Set("client_id", s.config.ClientID)
		query.Set("redirect_uri", s.config.CallbackURL)
		if flow.PKCEChallenge != "" {
			query.Set("code_challenge", flow.PKCEChallenge)
			query.Set("code_challenge_method", "S256")
		}
	}
	entry.RawQuery = query.Encode()
	return entry.String()
}

func (s *AppInstallationService) Complete(
	ctx context.Context,
	callback AppInstallationCallback,
) (AppInstallationResult, error) {
	if s == nil || s.flows == nil || s.store == nil || s.app == nil || s.oauth == nil {
		return AppInstallationResult{}, errors.New("GitHub App installation service is not configured")
	}
	flow, err := consumeCallbackFlow(
		ctx, s.flows, callback.State, callback.WorkspaceID, callback.UserID,
		s.config.RegistrationID, AuthFlowKindAppInstallation,
	)
	if err != nil {
		return AppInstallationResult{}, err
	}
	if err := validateAuthFlowRegistration(flow, s.config.GitHubHost, s.config.AppCredentialGeneration, s.config.CallbackURL); err != nil {
		return AppInstallationResult{}, err
	}
	actorCtx := ctx
	actorStore, attributed := s.store.(appInstallationActorStore)
	if attributed {
		actorCtx, err = actorStore.InstallationActorContext(ctx, flow.UserID)
		if err != nil {
			return AppInstallationResult{}, err
		}
	}
	if _, err := s.authorizeManagement(actorCtx, flow.WorkspaceID, &flow.TeamManaged); err != nil {
		return AppInstallationResult{}, err
	}
	installation, user, err := s.verifyInstallationCallback(actorCtx, callback, flow)
	if err != nil {
		return AppInstallationResult{}, err
	}
	connection := s.newInstallationConnection(flow, installation)
	if attributed {
		err = actorStore.ReplaceWorkspaceConnectionForActor(ctx, flow.UserID, connection, authFlowWorkspaceExpectation(flow))
	} else {
		err = s.store.ReplaceWorkspaceConnection(actorCtx, connection, authFlowWorkspaceExpectation(flow))
	}
	if err != nil {
		return AppInstallationResult{}, fmt.Errorf("save GitHub App installation: %w", err)
	}
	return AppInstallationResult{
		WorkspaceID: flow.WorkspaceID, Installation: installation, AuthorizingUser: user,
	}, nil
}

func (s *AppInstallationService) verifyInstallationCallback(
	ctx context.Context,
	callback AppInstallationCallback,
	flow *AuthFlow,
) (AppInstallation, GitHubOAuthUser, error) {
	var verifier string
	if flow.TargetInstallationID != nil {
		if *flow.TargetInstallationID <= 0 ||
			(callback.InstallationID != 0 && callback.InstallationID != *flow.TargetInstallationID) {
			return AppInstallation{}, GitHubOAuthUser{}, ErrInstallationAssociationUnverified
		}
		callback.InstallationID = *flow.TargetInstallationID
		verifier = flow.PKCEVerifier
		if defaultOAuthPolicy(flow.OAuthPolicy) == OAuthPolicyPKCES256 && verifier == "" {
			return AppInstallation{}, GitHubOAuthUser{}, ErrInstallationAssociationUnverified
		}
	}
	if callback.InstallationID <= 0 {
		return AppInstallation{}, GitHubOAuthUser{}, fmt.Errorf(
			"validate GitHub App installation ID: %w", ErrInstallationAssociationUnverified,
		)
	}
	if callback.Code == "" {
		return AppInstallation{}, GitHubOAuthUser{}, fmt.Errorf(
			"validate GitHub App authorizer code: %w", ErrInstallationAssociationUnverified,
		)
	}

	// Automatic OAuth-on-install has no caller-supplied PKCE challenge;
	// existing-installation authorization uses its persisted verifier.
	tokens, err := s.oauth.ExchangeUserCode(ctx, callback.Code, verifier, s.config.CallbackURL)
	if err != nil || tokens.AccessToken == "" {
		return AppInstallation{}, GitHubOAuthUser{}, fmt.Errorf(
			"exchange GitHub App authorizer code: %w", associationError(err),
		)
	}
	user, err := s.oauth.GetOAuthUser(ctx, tokens.AccessToken)
	if err != nil || user.ID <= 0 || strings.TrimSpace(user.Login) == "" {
		return AppInstallation{}, GitHubOAuthUser{}, fmt.Errorf(
			"verify GitHub App authorizing user: %w", associationError(err),
		)
	}
	accessible, err := s.userCanAccessInstallation(ctx, tokens.AccessToken, callback.InstallationID)
	if err != nil || !accessible {
		return AppInstallation{}, GitHubOAuthUser{}, fmt.Errorf(
			"verify GitHub App installation access: %w", associationError(err),
		)
	}
	installation, err := s.app.GetInstallation(ctx, callback.InstallationID)
	if err != nil || installation.ID != callback.InstallationID {
		return AppInstallation{}, GitHubOAuthUser{}, fmt.Errorf(
			"verify GitHub App installation: %w", associationError(err),
		)
	}
	return installation, user, nil
}

func (s *AppInstallationService) userCanAccessInstallation(
	ctx context.Context,
	accessToken string,
	installationID int64,
) (bool, error) {
	for attempt := 0; ; attempt++ {
		accessible, err := s.oauth.UserCanAccessInstallation(ctx, accessToken, installationID)
		if err != nil || accessible || attempt >= len(s.installationAccessRetryDelays) {
			return accessible, err
		}
		timer := time.NewTimer(s.installationAccessRetryDelays[attempt])
		select {
		case <-ctx.Done():
			timer.Stop()
			return false, ctx.Err()
		case <-timer.C:
		}
	}
}

func (s *AppInstallationService) newInstallationConnection(
	flow *AuthFlow,
	installation AppInstallation,
) *WorkspaceConnection {
	status := ConnectionStatusActive
	if installation.SuspendedAt != nil {
		status = ConnectionStatusSuspended
	}
	return &WorkspaceConnection{
		TeamManaged:              flow.TeamManaged,
		WorkspaceID:              flow.WorkspaceID,
		Source:                   ConnectionSourceGitHubAppInstallation,
		GitHubHost:               defaultAuthFlowHost(flow.GitHubHost),
		InstallationID:           &installation.ID,
		InstallationAccountLogin: installation.AccountLogin,
		InstallationAccountType:  installation.AccountType,
		AppRegistrationID:        flow.AppRegistrationID,
		Status:                   status,
		CredentialGeneration:     flow.ExpectedWorkspaceGeneration + 1,
	}
}

func validateAppInstallationConfig(config AppInstallationConfig) error {
	if strings.TrimSpace(config.RegistrationID) == "" {
		return errors.New("GitHub App registration ID is required")
	}
	if !validGitHubAppSlug(config.Slug) {
		return errors.New("GitHub App slug is required")
	}
	callback, err := url.Parse(config.CallbackURL)
	if err != nil || !callback.IsAbs() || callback.Host == "" {
		return errors.New("GitHub App callback URL must be absolute")
	}
	return nil
}

func validGitHubAppSlug(slug string) bool {
	if slug == "" {
		return false
	}
	for _, character := range slug {
		if (character < 'a' || character > 'z') && (character < '0' || character > '9') && character != '-' {
			return false
		}
	}
	return true
}

func associationError(error) error {
	return ErrInstallationAssociationUnverified
}

func consumeCallbackFlow(
	ctx context.Context,
	flows *OAuthFlowManager,
	state, workspaceID, userID string,
	registrationID string,
	kind AuthFlowKind,
) (*AuthFlow, error) {
	if workspaceID == "" && userID == "" {
		return flows.ConsumeBound(ctx, state, registrationID, kind)
	}
	return flows.Consume(ctx, state, OAuthFlowExpectation{
		WorkspaceID:       workspaceID,
		UserID:            userID,
		AppRegistrationID: registrationID,
		Kind:              kind,
	})
}

func (s *AppInstallationService) authorizeManagement(ctx context.Context, workspaceID string, requested *bool) (bool, error) {
	if authorizer, ok := s.store.(interface {
		AuthorizeConnectionManagement(context.Context, string, *bool) (bool, error)
	}); ok {
		return authorizer.AuthorizeConnectionManagement(ctx, workspaceID, requested)
	}
	if requested != nil {
		return *requested, nil
	}
	return false, nil
}
