package jira

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	mcptransport "github.com/mark3labs/mcp-go/client/transport"

	"github.com/kdlbs/kandev/apps/backend/internal/credentialrefresh"
)

// Atlassian MCP OAuth 2.1 endpoints. The MCP server acts as both
// authorization server and resource server, proxying to auth.atlassian.com.
// Dynamic Client Registration (RFC 7591) + PKCE (S256) replaces the need for
// a pre-created app — no client_id/client_secret from the developer console.
const (
	mcpResourceURL          = "https://mcp.atlassian.com"
	mcpScopes               = "offline_access read:me read:account read:jira-user read:jira-work write:jira-work search:jira-work"
	mcpStateTTL             = 10 * time.Minute
	oauthPersistenceTimeout = 10 * time.Second
)

var (
	// ErrJiraOAuthReauthorizationRequired reports that the stored grant can no
	// longer rotate and the workspace must reconnect Jira.
	ErrJiraOAuthReauthorizationRequired = errors.New("jira OAuth reauthentication required")
	// ErrJiraOAuthRefreshUnavailable reports a retryable refresh failure.
	ErrJiraOAuthRefreshUnavailable = errors.New("jira OAuth refresh is temporarily unavailable")
)

// mcpTokenResponse is the response from the token endpoint.
type mcpTokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"` // seconds
	Scope        string `json:"scope"`
}

// mcpRegisterResponse is the response from dynamic client registration.
type mcpRegisterResponse struct {
	ClientID                string   `json:"client_id"`
	ClientIDIssuedAt        int64    `json:"client_id_issued_at"`
	RedirectURIs            []string `json:"redirect_uris"`
	GrantTypes              []string `json:"grant_types"`
	TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
}

// mcpPendingState holds the CSRF state + PKCE verifier during the OAuth flow.
type mcpPendingState struct {
	TeamManaged   bool
	State         string
	WorkspaceID   string
	SiteURL       string
	ClientID      string // from dynamic registration
	CodeVerifier  string // PKCE verifier (kept server-side)
	RedirectURI   string
	TokenEndpoint string
	CreatedAt     time.Time
}

type mcpOAuthEndpoints struct {
	Authorization string
	Token         string
	Registration  string
}

// mcpStateManager holds pending OAuth states in memory.
type mcpStateManager struct {
	mu     sync.Mutex
	states map[string]mcpPendingState
}

func newMCPStateManager() *mcpStateManager {
	return &mcpStateManager{states: make(map[string]mcpPendingState)}
}

func (m *mcpStateManager) store(state mcpPendingState) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.states[state.State] = state
	m.cleanupLocked()
}

func (m *mcpStateManager) loadAndDelete(state string) (mcpPendingState, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.states[state]
	if ok {
		delete(m.states, state)
	}
	return s, ok
}

func (m *mcpStateManager) cleanupLocked() {
	cutoff := time.Now().Add(-mcpStateTTL)
	for k, s := range m.states {
		if s.CreatedAt.Before(cutoff) {
			delete(m.states, k)
		}
	}
}

func generateRandomString(nBytes int) (string, error) {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// generatePKCEPair creates a code_verifier and code_challenge (S256).
func generatePKCEPair() (verifier, challenge string, err error) {
	verifier, err = generateRandomString(32)
	if err != nil {
		return "", "", err
	}
	h := sha256.Sum256([]byte(verifier))
	challenge = base64.RawURLEncoding.EncodeToString(h[:])
	return verifier, challenge, nil
}

// registerMCPClient performs Dynamic Client Registration (RFC 7591) against
// the MCP server. Returns a client_id that is used for the authorization flow.
// No client_secret is returned — the flow uses PKCE with
// token_endpoint_auth_method="none".
func registerMCPClient(ctx context.Context, client *http.Client, registrationEndpoint, redirectURI string) (string, error) {
	body, _ := json.Marshal(map[string]interface{}{
		"client_name":                "Kandev",
		"redirect_uris":              []string{redirectURI},
		"grant_types":                []string{"authorization_code", "refresh_token"},
		"response_types":             []string{"code"},
		"token_endpoint_auth_method": "none",
		"scope":                      mcpScopes,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, registrationEndpoint, strings.NewReader(string(body)))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("dynamic registration failed (%d): %s", resp.StatusCode, string(raw))
	}
	var reg mcpRegisterResponse
	if err := json.Unmarshal(raw, &reg); err != nil {
		return "", fmt.Errorf("decode registration response: %w", err)
	}
	if reg.ClientID == "" {
		return "", errors.New("registration returned empty client_id")
	}
	return reg.ClientID, nil
}

func discoverMCPOAuthEndpoints(ctx context.Context, client *http.Client) (*mcpOAuthEndpoints, error) {
	handler := mcptransport.NewOAuthHandler(mcptransport.OAuthConfig{HTTPClient: client})
	handler.SetBaseURL(mcpResourceURL)
	metadata, err := handler.GetServerMetadata(ctx)
	if err != nil {
		return nil, fmt.Errorf("discover OAuth server: %w", err)
	}
	if metadata.AuthorizationEndpoint == "" || metadata.TokenEndpoint == "" || metadata.RegistrationEndpoint == "" {
		return nil, errors.New("OAuth server metadata is missing required endpoints")
	}
	return &mcpOAuthEndpoints{
		Authorization: metadata.AuthorizationEndpoint,
		Token:         metadata.TokenEndpoint,
		Registration:  metadata.RegistrationEndpoint,
	}, nil
}

func newMCPOAuthHTTPClient() *http.Client {
	return &http.Client{Timeout: 15 * time.Second}
}

// oauthPersistenceContext keeps credential writes alive after the request
// ends. The token exchange invalidates the previous refresh token, so losing
// the new token between the exchange and persistence would force re-auth.
func oauthPersistenceContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), oauthPersistenceTimeout)
}

// StartOAuthFlow registers a client dynamically, generates PKCE, and builds the
// authorization URL. The user never needs to create an Atlassian app.
func (s *Service) StartOAuthFlow(ctx context.Context, workspaceID, siteURL, redirectURI string, requestedTeam ...*bool) (string, error) {
	if redirectURI == "" {
		return "", errors.New("redirect URI is required")
	}
	resolvedWorkspaceID, err := s.resolveWorkspaceID(ctx, workspaceID)
	if err != nil {
		return "", err
	}
	var requested *bool
	if len(requestedTeam) > 0 {
		requested = requestedTeam[0]
	}
	team, err := s.authorizeConfigManagement(ctx, resolvedWorkspaceID, requested)
	if err != nil {
		return "", err
	}
	client := newMCPOAuthHTTPClient()
	endpoints, err := discoverMCPOAuthEndpoints(ctx, client)
	if err != nil {
		return "", err
	}
	clientID, err := registerMCPClient(ctx, client, endpoints.Registration, redirectURI)
	if err != nil {
		return "", fmt.Errorf("dynamic client registration: %w", err)
	}
	verifier, challenge, err := generatePKCEPair()
	if err != nil {
		return "", fmt.Errorf("generate PKCE: %w", err)
	}
	state, err := generateRandomString(16)
	if err != nil {
		return "", err
	}
	s.oauthStates.store(mcpPendingState{
		TeamManaged:   team,
		State:         state,
		WorkspaceID:   resolvedWorkspaceID,
		SiteURL:       siteURL,
		ClientID:      clientID,
		CodeVerifier:  verifier,
		RedirectURI:   redirectURI,
		TokenEndpoint: endpoints.Token,
		CreatedAt:     time.Now(),
	})
	params := url.Values{
		"response_type":         {"code"},
		"client_id":             {clientID},
		"redirect_uri":          {redirectURI},
		"code_challenge":        {challenge},
		"code_challenge_method": {"S256"},
		"state":                 {state},
		"resource":              {mcpResourceURL},
		"scope":                 {mcpScopes},
	}
	return endpoints.Authorization + "?" + params.Encode(), nil
}

// CompleteOAuthFlow exchanges the authorization code for tokens (using PKCE,
// no client_secret), resolves the cloudId, and persists config + secrets.
func (s *Service) CompleteOAuthFlow(ctx context.Context, code, state string) (*JiraConfig, error) {
	st, ok := s.oauthStates.loadAndDelete(state)
	if !ok || time.Since(st.CreatedAt) > mcpStateTTL {
		return nil, errors.New("invalid or expired OAuth state")
	}
	// Bind the completing user to the workspace the flow was started for, so a
	// leaked state cannot persist a victim's tokens into someone else's workspace.
	if err := s.authorizeWorkspaceAccess(ctx, st.WorkspaceID); err != nil {
		return nil, fmt.Errorf("authorize workspace: %w", err)
	}
	if _, err := s.authorizeConfigManagement(ctx, st.WorkspaceID, &st.TeamManaged); err != nil {
		return nil, err
	}
	tok, err := exchangeMCPCode(ctx, newMCPOAuthHTTPClient(), st.TokenEndpoint, st.ClientID, code, st.RedirectURI, st.CodeVerifier)
	if err != nil {
		return nil, fmt.Errorf("token exchange: %w", err)
	}
	// cloudId is required for every MCP tool call; a workspace saved without it
	// looks connected but fails on every request, so fail the flow loudly here.
	cloudID, err := resolveCloudIDViaMCP(ctx, tok.AccessToken, st.SiteURL)
	if err != nil {
		return nil, fmt.Errorf("resolve Atlassian cloud ID for %q: %w", st.SiteURL, err)
	}
	expiresAt := time.Now().Add(time.Duration(tok.ExpiresIn) * time.Second)
	cfg := &JiraConfig{
		WorkspaceID:    st.WorkspaceID,
		SiteURL:        st.SiteURL,
		AuthMethod:     AuthMethodOAuth,
		InstanceType:   InstanceTypeCloud,
		ClientID:       st.ClientID,
		CloudID:        cloudID,
		TokenExpiresAt: &expiresAt,
	}
	// UpsertConfigForWorkspace is a full-row write; carry over user-owned fields
	// so connecting OAuth doesn't wipe an existing email / default project key.
	if existing, err := s.store.GetConfigForWorkspace(ctx, st.WorkspaceID); err == nil && existing != nil {
		cfg.Email = existing.Email
		cfg.DefaultProjectKey = existing.DefaultProjectKey
	}
	if tok.AccessToken == "" || tok.RefreshToken == "" {
		return nil, errors.New("token endpoint did not return the required access and refresh tokens")
	}
	persistCtx, cancel := oauthPersistenceContext(ctx)
	defer cancel()
	s.oauthCommitMu.Lock()
	defer s.oauthCommitMu.Unlock()
	team, err := s.authorizeConfigManagement(persistCtx, st.WorkspaceID, &st.TeamManaged)
	if err != nil {
		return nil, err
	}
	cfg.TeamManaged = team
	cfg.CanManage = s.teamManagement.CanManage(persistCtx, st.WorkspaceID, team)
	// Persist the rotating refresh token first. A later failure then leaves a
	// credential that can recover, instead of retaining an invalidated token.
	if err := s.secrets.Set(persistCtx, OAuthRefreshTokenKeyForWorkspace(st.WorkspaceID), "oauth_refresh_token", tok.RefreshToken); err != nil {
		return nil, fmt.Errorf("store refresh token: %w", err)
	}
	if err := s.secrets.Set(persistCtx, OAuthAccessTokenKeyForWorkspace(st.WorkspaceID), "oauth_access_token", tok.AccessToken); err != nil {
		return nil, fmt.Errorf("store access token: %w", err)
	}
	if err := s.store.UpsertConfigForWorkspace(persistCtx, st.WorkspaceID, cfg); err != nil {
		return nil, fmt.Errorf("persist config: %w", err)
	}
	s.invalidateClient(st.WorkspaceID)
	return cfg, nil
}

// RefreshOAuthToken uses the stored refresh token to get a new access token.
// PKCE-based flow: only client_id is sent (no client_secret). Refresh tokens
// are rotating, so every concurrent caller for one workspace shares one
// backend exchange.
func (s *Service) RefreshOAuthToken(ctx context.Context, workspaceID, staleToken string) error {
	resolvedWorkspaceID, err := s.resolveWorkspaceID(ctx, workspaceID)
	if err != nil {
		return err
	}
	workspaceID = resolvedWorkspaceID
	if s.oauthRefresh == nil {
		s.oauthRefresh = credentialrefresh.New(nil)
	}
	if staleToken != "" && s.oauthRefreshAlreadyCompleted(ctx, workspaceID, staleToken) {
		return nil
	}
	snapshot := ""
	if staleToken == "" {
		snapshot = s.currentOAuthAccessToken(ctx, workspaceID)
	}
	for attempt := 0; attempt < 2; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		value, err := s.oauthRefresh.Do(ctx, s.oauthRefreshKey(workspaceID), func(refreshCtx context.Context) (any, error) {
			return s.rotateOAuthToken(refreshCtx, workspaceID, staleToken, snapshot, staleToken == "" && attempt > 0)
		})
		if err != nil {
			return err
		}
		outcome, _ := value.(jiraOAuthRefreshOutcome)
		if outcome.rotated || outcome.replaced || outcome.missing || staleToken != "" {
			return s.settleOAuthRefreshOutcome(ctx, workspaceID, staleToken, snapshot, outcome)
		}
		if s.currentOAuthAccessToken(ctx, workspaceID) != snapshot {
			return nil
		}
		if attempt == 0 {
			continue
		}
		return ErrJiraOAuthRefreshUnavailable
	}
	return ErrJiraOAuthRefreshUnavailable
}

type jiraOAuthRefreshOutcome struct {
	rotated  bool
	replaced bool
	missing  bool
}

func (s *Service) settleOAuthRefreshOutcome(
	ctx context.Context,
	workspaceID, staleToken, snapshot string,
	outcome jiraOAuthRefreshOutcome,
) error {
	if outcome.rotated {
		return nil
	}
	current := s.currentOAuthAccessToken(ctx, workspaceID)
	if outcome.missing {
		return ErrJiraOAuthReauthorizationRequired
	}
	if staleToken != "" {
		if current == "" {
			return ErrJiraOAuthReauthorizationRequired
		}
		if current != staleToken {
			return nil
		}
		return ErrJiraOAuthRefreshUnavailable
	}
	if outcome.replaced {
		if snapshot != "" && current == snapshot {
			return ErrJiraOAuthReauthorizationRequired
		}
		return nil
	}
	if snapshot == "" || current != snapshot {
		return nil
	}
	return ErrJiraOAuthRefreshUnavailable
}

func (s *Service) oauthRefreshKey(workspaceID string) string {
	return credentialrefresh.ProviderJira + ":" + OAuthRefreshTokenKeyForWorkspace(workspaceID)
}

func (s *Service) currentOAuthAccessToken(ctx context.Context, workspaceID string) string {
	token, err := s.secrets.Reveal(ctx, OAuthAccessTokenKeyForWorkspace(workspaceID))
	if err != nil {
		return ""
	}
	return token
}

// jiraPendingOAuth retains a rotated pair until its store commit succeeds.
type jiraPendingOAuth struct {
	previousRefreshToken string
	clientID             string
	token                mcpTokenResponse
}

func (s *Service) rememberPendingOAuth(workspaceID string, pending jiraPendingOAuth) {
	s.oauthPendingMu.Lock()
	if s.oauthPending == nil {
		s.oauthPending = make(map[string]jiraPendingOAuth)
	}
	s.oauthPending[workspaceID] = pending
	s.oauthPendingMu.Unlock()
}

func (s *Service) pendingOAuth(workspaceID string) (jiraPendingOAuth, bool) {
	s.oauthPendingMu.Lock()
	defer s.oauthPendingMu.Unlock()
	pending, ok := s.oauthPending[workspaceID]
	return pending, ok
}

func (s *Service) clearPendingOAuth(workspaceID string) {
	s.oauthPendingMu.Lock()
	delete(s.oauthPending, workspaceID)
	s.oauthPendingMu.Unlock()
}

// rotateOAuthToken is the shared leader body. It re-reads the grant inside the
// flight, keeps the rejected-token check authoritative, and never publishes a
// candidate that failed persistence.
func (s *Service) rotateOAuthToken(
	ctx context.Context,
	workspaceID, staleToken, snapshot string,
	force bool,
) (jiraOAuthRefreshOutcome, error) {
	outcome := credentialrefresh.OutcomeUnavailable
	defer func() {
		s.oauthRefresh.Record(credentialrefresh.ProviderJira, outcome)
	}()
	if pending, ok := s.pendingOAuth(workspaceID); ok {
		commit, err := s.persistRefreshedOAuthToken(
			ctx, workspaceID, pending.previousRefreshToken, pending.clientID, &pending.token,
		)
		if err != nil {
			return jiraOAuthRefreshOutcome{}, ErrJiraOAuthRefreshUnavailable
		}
		s.clearPendingOAuth(workspaceID)
		return s.pendingOAuthCommitOutcome(commit, &outcome)
	}
	refreshToken, clientID, proceed, err := s.oauthRotationInputs(ctx, workspaceID, staleToken, snapshot, force)
	if err != nil || !proceed {
		return jiraOAuthRefreshOutcome{}, err
	}
	endpoints, err := discoverMCPOAuthEndpoints(ctx, newMCPOAuthHTTPClient())
	if err != nil {
		return jiraOAuthRefreshOutcome{}, ErrJiraOAuthRefreshUnavailable
	}
	tok, err := refreshMCPToken(ctx, newMCPOAuthHTTPClient(), endpoints.Token, clientID, refreshToken)
	if err != nil {
		if isDefinitiveJiraOAuthFailure(err) {
			outcome = credentialrefresh.OutcomeAuthRequired
			return jiraOAuthRefreshOutcome{}, ErrJiraOAuthReauthorizationRequired
		}
		return jiraOAuthRefreshOutcome{}, ErrJiraOAuthRefreshUnavailable
	}
	if tok.AccessToken == "" {
		outcome = credentialrefresh.OutcomeAuthRequired
		return jiraOAuthRefreshOutcome{}, ErrJiraOAuthReauthorizationRequired
	}
	s.rememberPendingOAuth(workspaceID, jiraPendingOAuth{
		previousRefreshToken: refreshToken, clientID: clientID, token: *tok,
	})
	commit, err := s.persistRefreshedOAuthToken(ctx, workspaceID, refreshToken, clientID, tok)
	if err != nil {
		// The issuer consumed the predecessor. Retry the commit once inside the
		// flight and keep the pair for the next flight if the store still fails.
		commit, err = s.persistRefreshedOAuthToken(ctx, workspaceID, refreshToken, clientID, tok)
	}
	if err != nil {
		return jiraOAuthRefreshOutcome{}, ErrJiraOAuthRefreshUnavailable
	}
	s.clearPendingOAuth(workspaceID)
	return s.pendingOAuthCommitOutcome(commit, &outcome)
}

func (s *Service) pendingOAuthCommitOutcome(
	commit jiraOAuthCommit,
	outcome *string,
) (jiraOAuthRefreshOutcome, error) {
	switch commit {
	case jiraOAuthCommitCommitted:
		*outcome = credentialrefresh.OutcomeOK
		return jiraOAuthRefreshOutcome{rotated: true}, nil
	case jiraOAuthCommitReplaced:
		return jiraOAuthRefreshOutcome{replaced: true}, nil
	case jiraOAuthCommitMissing:
		*outcome = credentialrefresh.OutcomeAuthRequired
		return jiraOAuthRefreshOutcome{missing: true}, nil
	default:
		return jiraOAuthRefreshOutcome{}, ErrJiraOAuthRefreshUnavailable
	}
}

// oauthRotationInputs decides whether this leader must exchange. It re-reads
// the live grant and config inside the flight.
func (s *Service) oauthRotationInputs(
	ctx context.Context,
	workspaceID, staleToken, snapshot string,
	force bool,
) (refreshToken, clientID string, proceed bool, err error) {
	current := s.currentOAuthAccessToken(ctx, workspaceID)
	if staleToken != "" && current != "" && current != staleToken {
		return "", "", false, nil
	}
	if staleToken == "" && !force && snapshot != "" && current != snapshot {
		return "", "", false, nil
	}
	refreshToken, err = s.secrets.Reveal(ctx, OAuthRefreshTokenKeyForWorkspace(workspaceID))
	if err != nil {
		return "", "", false, ErrJiraOAuthRefreshUnavailable
	}
	if refreshToken == "" {
		return "", "", false, ErrJiraOAuthReauthorizationRequired
	}
	cfg, err := s.store.GetConfigForWorkspace(ctx, workspaceID)
	if err != nil {
		return "", "", false, ErrJiraOAuthRefreshUnavailable
	}
	if cfg == nil || cfg.AuthMethod != AuthMethodOAuth {
		return "", "", false, ErrJiraOAuthReauthorizationRequired
	}
	return refreshToken, cfg.ClientID, true, nil
}

func isDefinitiveJiraOAuthFailure(err error) bool {
	text := strings.ToLower(err.Error())
	return strings.Contains(text, "invalid_grant") ||
		strings.Contains(text, "invalid_client") ||
		strings.Contains(text, "unauthorized") ||
		strings.Contains(text, "returned 401") ||
		strings.Contains(text, "returned 400")
}

func (s *Service) oauthRefreshAlreadyCompleted(ctx context.Context, workspaceID, staleToken string) bool {
	if staleToken == "" {
		return false
	}
	current, err := s.secrets.Reveal(ctx, OAuthAccessTokenKeyForWorkspace(workspaceID))
	return err == nil && current != "" && current != staleToken
}

// persistRefreshedOAuthToken stores a rotated pair. The guard, writes, expiry,
// and client invalidation share one short commit boundary so a reconnect or
// disconnect cannot be overwritten by a late response.
type jiraOAuthCommit uint8

const (
	jiraOAuthCommitDiscarded jiraOAuthCommit = iota
	jiraOAuthCommitCommitted
	jiraOAuthCommitReplaced
	jiraOAuthCommitMissing
)

func (s *Service) persistRefreshedOAuthToken(
	ctx context.Context,
	workspaceID, previousRefreshToken, clientID string,
	tok *mcpTokenResponse,
) (jiraOAuthCommit, error) {
	s.oauthCommitMu.Lock()
	defer s.oauthCommitMu.Unlock()
	persistCtx, cancel := oauthPersistenceContext(ctx)
	defer cancel()
	newRefreshToken := tok.RefreshToken
	if newRefreshToken == "" {
		newRefreshToken = previousRefreshToken
	}
	state, err := s.oauthGrantState(persistCtx, workspaceID, previousRefreshToken, newRefreshToken, clientID)
	if err != nil {
		return jiraOAuthCommitDiscarded, err
	}
	if state != jiraOAuthCommitDiscarded {
		return state, nil
	}
	if err := s.secrets.Set(persistCtx, OAuthRefreshTokenKeyForWorkspace(workspaceID), "oauth_refresh_token", newRefreshToken); err != nil {
		return jiraOAuthCommitDiscarded, fmt.Errorf("store refresh token: %w", err)
	}
	if err := s.secrets.Set(persistCtx, OAuthAccessTokenKeyForWorkspace(workspaceID), "oauth_access_token", tok.AccessToken); err != nil {
		return jiraOAuthCommitDiscarded, fmt.Errorf("store access token: %w", err)
	}
	expiresAt := time.Now().Add(time.Duration(tok.ExpiresIn) * time.Second)
	if err := s.store.UpdateTokenExpiryForWorkspace(persistCtx, workspaceID, expiresAt); err != nil {
		return jiraOAuthCommitDiscarded, fmt.Errorf("update token expiry: %w", err)
	}
	s.invalidateClient(workspaceID)
	return jiraOAuthCommitCommitted, nil
}

func (s *Service) oauthGrantState(
	ctx context.Context,
	workspaceID, previousRefreshToken, newRefreshToken, clientID string,
) (jiraOAuthCommit, error) {
	cfg, err := s.store.GetConfigForWorkspace(ctx, workspaceID)
	if err != nil {
		return jiraOAuthCommitDiscarded, err
	}
	if cfg == nil || cfg.AuthMethod != AuthMethodOAuth {
		return jiraOAuthCommitMissing, nil
	}
	if cfg.ClientID != clientID {
		return jiraOAuthCommitReplaced, nil
	}
	current, err := s.secrets.Reveal(ctx, OAuthRefreshTokenKeyForWorkspace(workspaceID))
	if err != nil {
		return jiraOAuthCommitDiscarded, err
	}
	switch current {
	case "":
		return jiraOAuthCommitMissing, nil
	case previousRefreshToken, newRefreshToken:
		// The new value means an earlier attempt wrote the refresh secret but
		// did not finish the access token or expiry; complete that commit.
		return jiraOAuthCommitDiscarded, nil
	default:
		return jiraOAuthCommitReplaced, nil
	}
}

// exchangeMCPCode swaps the authorization code for tokens using PKCE.
// No client_secret is sent — token_endpoint_auth_method="none".
func exchangeMCPCode(ctx context.Context, client *http.Client, tokenEndpoint, clientID, code, redirectURI, codeVerifier string) (*mcpTokenResponse, error) {
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {redirectURI},
		"client_id":     {clientID},
		"code_verifier": {codeVerifier},
		"resource":      {mcpResourceURL},
	}
	return postMCPTokenRequest(ctx, client, tokenEndpoint, form.Encode())
}

// refreshMCPToken uses a refresh token to get a new access token. Only
// client_id is sent (no client_secret — PKCE public client).
func refreshMCPToken(ctx context.Context, client *http.Client, tokenEndpoint, clientID, refreshToken string) (*mcpTokenResponse, error) {
	form := url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {refreshToken},
		"client_id":     {clientID},
		"resource":      {mcpResourceURL},
	}
	return postMCPTokenRequest(ctx, client, tokenEndpoint, form.Encode())
}

func postMCPTokenRequest(ctx context.Context, client *http.Client, tokenEndpoint, body string) (*mcpTokenResponse, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenEndpoint, strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var errResp struct {
			Error            string `json:"error"`
			ErrorDescription string `json:"error_description"`
		}
		_ = json.Unmarshal(raw, &errResp)
		if errResp.Error != "" {
			return nil, fmt.Errorf("%s: %s", errResp.Error, errResp.ErrorDescription)
		}
		return nil, fmt.Errorf("token endpoint returned %d: %s", resp.StatusCode, string(raw))
	}
	var tok mcpTokenResponse
	if err := json.Unmarshal(raw, &tok); err != nil {
		return nil, fmt.Errorf("decode token response: %w", err)
	}
	return &tok, nil
}

// resolveCloudIDViaMCP uses the MCP getAccessibleAtlassianResources tool to
// resolve the cloudId. The MCP OAuth token doesn't work for direct
// api.atlassian.com calls, but it works through the MCP server.
func resolveCloudIDViaMCP(ctx context.Context, accessToken, siteURL string) (string, error) {
	client := NewMCPClient(accessToken, "", "", siteURL)
	result, err := client.call(ctx, "tools/call", map[string]interface{}{
		"name": "getAccessibleAtlassianResources", "arguments": map[string]interface{}{},
	})
	if err != nil {
		return "", err
	}
	return matchAccessibleResource(result, siteURL)
}

// matchAccessibleResource parses accessible-resources JSON and matches by URL.
func matchAccessibleResource(raw, siteURL string) (string, error) {
	var resources []accessibleResource
	if err := json.Unmarshal([]byte(raw), &resources); err != nil {
		return "", fmt.Errorf("decode accessible-resources: %w", err)
	}
	normalized := strings.TrimRight(siteURL, "/")
	if normalized != "" && !strings.Contains(normalized, "://") {
		normalized = "https://" + normalized
	}
	for _, r := range resources {
		if strings.TrimRight(r.URL, "/") == normalized {
			return r.ID, nil
		}
	}
	return "", fmt.Errorf("site URL %q not found in accessible resources", siteURL)
}

// (resolveCloudID removed — the MCP OAuth token doesn't work for direct
// api.atlassian.com calls, so resolveCloudIDViaMCP is used instead.)

// accessibleResource is one entry from the accessible-resources response.
type accessibleResource struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	URL    string   `json:"url"`
	Scopes []string `json:"scopes"`
}
