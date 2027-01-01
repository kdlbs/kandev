package github

import (
	"context"

	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/kandev/kandev/internal/common/githubhost"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	oauthRandomBytes          = 32
	appInstallationStateTTL   = 10 * time.Minute
	personalOAuthStateTTL     = 10 * time.Minute
	userInstallationsPath     = "/user/installations"
	userInstallationsPageSize = 100
)

var (
	ErrOAuthStateInvalid  = errors.New("GitHub OAuth state is expired, consumed, or invalid")
	ErrOAuthStateMismatch = errors.New("GitHub OAuth state does not match the current request")
	ErrOAuthFlowStale     = errors.New("GitHub authentication changed after authorization started")
)

func workspaceConnectionExpectation(connection *WorkspaceConnection) WorkspaceConnectionExpectation {
	if connection == nil {
		return WorkspaceConnectionExpectation{}
	}
	return WorkspaceConnectionExpectation{
		Source:               connection.Source,
		CredentialGeneration: connection.CredentialGeneration,
		InstallationID:       cloneInt64Pointer(connection.InstallationID),
		AppRegistrationID:    connection.AppRegistrationID,
	}
}

func authFlowWorkspaceExpectation(flow *AuthFlow) WorkspaceConnectionExpectation {
	if flow == nil {
		return WorkspaceConnectionExpectation{}
	}
	expected := WorkspaceConnectionExpectation{
		Source:               flow.ExpectedWorkspaceSource,
		CredentialGeneration: flow.ExpectedWorkspaceGeneration,
		InstallationID:       cloneInt64Pointer(flow.ExpectedInstallationID),
		AppRegistrationID:    flow.ExpectedWorkspaceAppRegistrationID,
	}
	if flow.TargetInstallationID != nil {
		expected.AuthFlowStateHash = flow.StateHash
	}
	return expected
}

func matchesWorkspaceConnectionExpectation(
	connection *WorkspaceConnection,
	expected WorkspaceConnectionExpectation,
) bool {
	if connection == nil {
		return expected.Source == "" && expected.CredentialGeneration == 0 &&
			expected.InstallationID == nil && expected.AppRegistrationID == ""
	}
	return connection.Source == expected.Source &&
		connection.CredentialGeneration == expected.CredentialGeneration &&
		equalInt64Pointers(connection.InstallationID, expected.InstallationID) &&
		connection.AppRegistrationID == expected.AppRegistrationID
}

func cloneInt64Pointer(value *int64) *int64 {
	if value == nil {
		return nil
	}
	cloned := *value
	return &cloned
}

func equalInt64Pointers(left, right *int64) bool {
	return (left == nil && right == nil) ||
		(left != nil && right != nil && *left == *right)
}

// GitHubOAuthError preserves the machine-readable OAuth error code so token
// lifecycle decisions do not depend on parsing user-facing text.
type GitHubOAuthError struct {
	StatusCode  int
	Code        string
	Description string
}

func (e *GitHubOAuthError) Error() string {
	return "GitHub OAuth exchange failed: " + strings.TrimSpace(e.Code+" "+e.Description)
}

type oauthFlowStore interface {
	CreateAuthFlow(context.Context, *AuthFlow) error
	ConsumeAuthFlow(context.Context, string, string, AuthFlowKind, time.Time) (*AuthFlow, error)
}

type OAuthFlowRequest struct {
	TeamManaged                        bool
	RedirectURI                        string
	ExpectedAppCredentialGeneration    int64
	GitHubHost                         string
	WorkspaceID                        string
	UserID                             string
	AppRegistrationID                  string
	Kind                               AuthFlowKind
	ExpectedWorkspaceSource            ConnectionSource
	ExpectedWorkspaceGeneration        int64
	ExpectedInstallationID             *int64
	TargetInstallationID               *int64
	ExpectedWorkspaceAppRegistrationID string
	ExpectedPersonalGeneration         int64
}

type OAuthFlowExpectation = OAuthFlowRequest

type OAuthFlowStart struct {
	State         string
	PKCEChallenge string
	ExpiresAt     time.Time
}

type OAuthFlowManager struct {
	store  oauthFlowStore
	now    func() time.Time
	random io.Reader
}

func NewOAuthFlowManager(store oauthFlowStore) *OAuthFlowManager {
	return &OAuthFlowManager{store: store, now: time.Now, random: rand.Reader}
}

func (m *OAuthFlowManager) Start(ctx context.Context, request OAuthFlowRequest) (OAuthFlowStart, error) {
	if m == nil || m.store == nil {
		return OAuthFlowStart{}, errors.New("GitHub OAuth flow store is not configured")
	}
	if request.WorkspaceID == "" || request.UserID == "" || request.AppRegistrationID == "" {
		return OAuthFlowStart{}, errors.New("workspace, user, and App registration are required for GitHub OAuth")
	}
	host, err := connectionHost(request.GitHubHost)
	if err != nil {
		return OAuthFlowStart{}, err
	}
	policy := OAuthPolicyPKCES256
	if host.Family() == githubhost.EnterpriseFamily {
		policy = OAuthPolicyConfidentialCode
	}
	ttl, err := oauthFlowTTL(request.Kind)
	if err != nil {
		return OAuthFlowStart{}, err
	}
	state, err := randomBase64URL(m.random)
	if err != nil {
		return OAuthFlowStart{}, fmt.Errorf("generate GitHub OAuth state: %w", err)
	}

	var verifier, challenge string
	if policy == OAuthPolicyPKCES256 && (request.Kind == AuthFlowKindPersonal ||
		(request.Kind == AuthFlowKindAppInstallation && request.TargetInstallationID != nil)) {
		verifier, err = randomBase64URL(m.random)
		if err != nil {
			return OAuthFlowStart{}, fmt.Errorf("generate GitHub OAuth PKCE verifier: %w", err)
		}
		challengeDigest := sha256.Sum256([]byte(verifier))
		challenge = base64.RawURLEncoding.EncodeToString(challengeDigest[:])
	}

	now := m.now().UTC()
	stateDigest := sha256.Sum256([]byte(state))
	flow := &AuthFlow{
		TeamManaged: request.TeamManaged,
		GitHubHost:  host.String(), OAuthPolicy: policy,
		RedirectURI: request.RedirectURI, ExpectedAppCredentialGeneration: request.ExpectedAppCredentialGeneration,
		StateHash:                          stateDigestString(stateDigest),
		WorkspaceID:                        request.WorkspaceID,
		UserID:                             request.UserID,
		AppRegistrationID:                  request.AppRegistrationID,
		Kind:                               request.Kind,
		PKCEVerifier:                       verifier,
		ExpectedWorkspaceSource:            request.ExpectedWorkspaceSource,
		ExpectedWorkspaceGeneration:        request.ExpectedWorkspaceGeneration,
		ExpectedInstallationID:             request.ExpectedInstallationID,
		TargetInstallationID:               cloneInt64Pointer(request.TargetInstallationID),
		ExpectedWorkspaceAppRegistrationID: request.ExpectedWorkspaceAppRegistrationID,
		ExpectedPersonalGeneration:         request.ExpectedPersonalGeneration,
		ExpiresAt:                          now.Add(ttl),
		CreatedAt:                          now,
	}
	if err := m.store.CreateAuthFlow(ctx, flow); err != nil {
		return OAuthFlowStart{}, fmt.Errorf("persist GitHub OAuth flow: %w", err)
	}
	return OAuthFlowStart{State: state, PKCEChallenge: challenge, ExpiresAt: flow.ExpiresAt}, nil
}

func (m *OAuthFlowManager) Consume(
	ctx context.Context,
	state string,
	expected OAuthFlowExpectation,
) (*AuthFlow, error) {
	flow, err := m.ConsumeBound(ctx, state, expected.AppRegistrationID, expected.Kind)
	if err != nil {
		return nil, err
	}
	if flow.WorkspaceID != expected.WorkspaceID || flow.UserID != expected.UserID {
		return nil, ErrOAuthStateMismatch
	}
	return flow, nil
}

// ConsumeBound is for public callbacks that receive only the opaque state.
// The workspace and user are recovered from the consumed server-side row,
// never from untrusted callback query parameters.
func (m *OAuthFlowManager) ConsumeBound(
	ctx context.Context,
	state string,
	registrationID string,
	expectedKind AuthFlowKind,
) (*AuthFlow, error) {
	if m == nil || m.store == nil || state == "" {
		return nil, ErrOAuthStateInvalid
	}
	digest := sha256.Sum256([]byte(state))
	flow, err := m.store.ConsumeAuthFlow(
		ctx, stateDigestString(digest), registrationID, expectedKind, m.now().UTC(),
	)
	if err != nil {
		if errors.Is(err, ErrAuthFlowUnavailable) {
			return nil, ErrOAuthStateInvalid
		}
		return nil, fmt.Errorf("consume GitHub OAuth flow: %w", err)
	}
	if flow == nil || flow.Kind != expectedKind || flow.AppRegistrationID != registrationID {
		return nil, ErrOAuthStateMismatch
	}
	return flow, nil
}

func oauthFlowTTL(kind AuthFlowKind) (time.Duration, error) {
	switch kind {
	case AuthFlowKindAppInstallation:
		return appInstallationStateTTL, nil
	case AuthFlowKindPersonal:
		return personalOAuthStateTTL, nil
	default:
		return 0, fmt.Errorf("unsupported GitHub OAuth flow kind %q", kind)
	}
}

func randomBase64URL(source io.Reader) (string, error) {
	value := make([]byte, oauthRandomBytes)
	if _, err := io.ReadFull(source, value); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(value), nil
}

func stateDigestString(digest [sha256.Size]byte) string {
	return hex.EncodeToString(digest[:])
}

// GitHubOAuthClient implements GitHub App user authorization and refresh. It
// never persists tokens; callers hand successful results to the atomic
// personal-connection repository.
type GitHubOAuthClient struct {
	clientID     string
	clientSecret string
	httpClient   *http.Client
	webBaseURL   string
	apiBaseURL   string
	now          func() time.Time
}

func NewGitHubOAuthClient(clientID, clientSecret string) *GitHubOAuthClient {
	return NewGitHubOAuthClientForHost(clientID, clientSecret, githubhost.Public())
}

func NewGitHubOAuthClientForHost(clientID, clientSecret string, host githubhost.Host) *GitHubOAuthClient {
	return &GitHubOAuthClient{
		clientID: clientID, clientSecret: clientSecret,
		httpClient: newGitHubHTTPClient(30 * time.Second),
		webBaseURL: host.WebURL(), apiBaseURL: host.RESTURL(), now: time.Now,
	}
}

func (c *GitHubOAuthClient) ExchangeUserCode(
	ctx context.Context,
	code, pkceVerifier, redirectURI string,
) (GitHubOAuthTokens, error) {
	form := url.Values{
		"client_id":     {c.clientID},
		"client_secret": {c.clientSecret},
		"code":          {code},
		"redirect_uri":  {redirectURI},
	}
	if pkceVerifier != "" {
		form.Set("code_verifier", pkceVerifier)
	}
	return c.exchangeTokens(ctx, form)
}

func (c *GitHubOAuthClient) RefreshUserToken(
	ctx context.Context,
	refreshToken string,
) (GitHubOAuthTokens, error) {
	return c.exchangeTokens(ctx, url.Values{
		"client_id":     {c.clientID},
		"client_secret": {c.clientSecret},
		"grant_type":    {"refresh_token"},
		"refresh_token": {refreshToken},
	})
}

func (c *GitHubOAuthClient) GetOAuthUser(ctx context.Context, accessToken string) (GitHubOAuthUser, error) {
	request, err := c.apiRequest(ctx, http.MethodGet, "/user", accessToken)
	if err != nil {
		return GitHubOAuthUser{}, err
	}
	response, err := doGitHubRequest(c.httpClient, request)
	if err != nil {
		return GitHubOAuthUser{}, fmt.Errorf("request GitHub OAuth user: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode >= http.StatusBadRequest {
		return GitHubOAuthUser{}, &GitHubAPIError{StatusCode: response.StatusCode, Endpoint: "/user"}
	}
	var user GitHubOAuthUser
	if err := json.NewDecoder(io.LimitReader(response.Body, maxGitHubAppResponseSize)).Decode(&user); err != nil {
		return GitHubOAuthUser{}, fmt.Errorf("decode GitHub OAuth user: %w", err)
	}
	return user, nil
}

// githubUserInstallationsPage is one page of the installations a user access
// token can see. GitHub exposes no singular user-installation lookup.
type githubUserInstallationsPage struct {
	TotalCount    int `json:"total_count"`
	Installations []struct {
		ID int64 `json:"id"`
	} `json:"installations"`
}

// UserCanAccessInstallation reports whether the authorizing user can access the
// exact App installation. It pages the documented installation list endpoint so
// an accessible installation on a later page still counts, while unrelated
// installations never authorize the selected one.
func (c *GitHubOAuthClient) UserCanAccessInstallation(
	ctx context.Context,
	accessToken string,
	installationID int64,
) (bool, error) {
	if installationID <= 0 {
		return false, nil
	}
	fetched := 0
	for page := 1; ; page++ {
		result, err := c.userInstallationsPage(ctx, accessToken, page)
		if err != nil {
			return false, err
		}
		for _, installation := range result.Installations {
			if installation.ID == installationID {
				return true, nil
			}
		}
		fetched += len(result.Installations)
		if len(result.Installations) == 0 || fetched >= result.TotalCount {
			return false, nil
		}
	}
}

func (c *GitHubOAuthClient) userInstallationsPage(
	ctx context.Context,
	accessToken string,
	page int,
) (githubUserInstallationsPage, error) {
	request, err := c.apiRequest(
		ctx, http.MethodGet,
		fmt.Sprintf("%s?per_page=%d&page=%d", userInstallationsPath, userInstallationsPageSize, page),
		accessToken,
	)
	if err != nil {
		return githubUserInstallationsPage{}, err
	}
	response, err := doGitHubRequest(c.httpClient, request)
	if err != nil {
		return githubUserInstallationsPage{}, fmt.Errorf("request GitHub user installations: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return githubUserInstallationsPage{}, &GitHubAPIError{
			StatusCode: response.StatusCode, Endpoint: userInstallationsPath,
		}
	}
	var result githubUserInstallationsPage
	if err := json.NewDecoder(io.LimitReader(response.Body, maxGitHubAppResponseSize)).Decode(&result); err != nil {
		return githubUserInstallationsPage{}, fmt.Errorf("decode GitHub user installations: %w", err)
	}
	return result, nil
}

func (c *GitHubOAuthClient) exchangeTokens(ctx context.Context, form url.Values) (GitHubOAuthTokens, error) {
	if c == nil || c.clientID == "" || c.clientSecret == "" {
		return GitHubOAuthTokens{}, errors.New("GitHub App OAuth client is not configured")
	}
	request, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		strings.TrimRight(c.webBaseURL, "/")+"/login/oauth/access_token",
		strings.NewReader(form.Encode()),
	)
	if err != nil {
		return GitHubOAuthTokens{}, err
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := doGitHubRequest(c.httpClient, request)
	if err != nil {
		return GitHubOAuthTokens{}, fmt.Errorf("exchange GitHub OAuth token: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	var body struct {
		AccessToken           string `json:"access_token"`
		RefreshToken          string `json:"refresh_token"`
		ExpiresIn             int64  `json:"expires_in"`
		RefreshTokenExpiresIn int64  `json:"refresh_token_expires_in"`
		Error                 string `json:"error"`
		ErrorDescription      string `json:"error_description"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, maxGitHubAppResponseSize)).Decode(&body); err != nil {
		return GitHubOAuthTokens{}, fmt.Errorf("decode GitHub OAuth token response: %w", err)
	}
	if response.StatusCode >= http.StatusBadRequest || body.Error != "" {
		return GitHubOAuthTokens{}, &GitHubOAuthError{
			StatusCode: response.StatusCode,
			Code:       body.Error, Description: body.ErrorDescription,
		}
	}
	now := c.now().UTC()
	tokens := GitHubOAuthTokens{
		AccessToken:  body.AccessToken,
		RefreshToken: body.RefreshToken,
	}
	if body.ExpiresIn > 0 {
		tokens.AccessExpiresAt = now.Add(time.Duration(body.ExpiresIn) * time.Second)
	}
	if body.RefreshTokenExpiresIn > 0 {
		expiresAt := now.Add(time.Duration(body.RefreshTokenExpiresIn) * time.Second)
		tokens.RefreshExpiresAt = &expiresAt
	}
	return tokens, nil
}

func (c *GitHubOAuthClient) apiRequest(
	ctx context.Context,
	method, endpoint, accessToken string,
) (*http.Request, error) {
	request, err := http.NewRequestWithContext(
		ctx, method, strings.TrimRight(c.apiBaseURL, "/")+endpoint, nil,
	)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Accept", githubAccept)
	request.Header.Set("Authorization", "Bearer "+accessToken)
	request.Header.Set("X-GitHub-Api-Version", githubAPIVersion)
	return request, nil
}

func validateAuthFlowRegistration(flow *AuthFlow, hostname string, generation int64, redirectURI string) error {
	host, err := connectionHost(hostname)
	if err != nil || flow == nil || defaultAuthFlowHost(flow.GitHubHost) != host.String() || flow.ExpectedAppCredentialGeneration != generation {
		return ErrOAuthFlowStale
	}
	if flow.RedirectURI != "" && flow.RedirectURI != redirectURI {
		return ErrOAuthFlowStale
	}
	switch defaultOAuthPolicy(flow.OAuthPolicy) {
	case OAuthPolicyPKCES256, OAuthPolicyConfidentialCode:
	default:
		return ErrOAuthFlowStale
	}
	return nil
}
