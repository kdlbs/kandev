package hostusage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"
)

type claudeCredentials struct {
	ClaudeAiOauth *claudeOAuthToken `json:"claudeAiOauth"`
}

type pendingClaudeRefresh struct {
	observed  claudeOAuthToken
	refreshed claudeOAuthToken
}

type claudeOAuthToken struct {
	AccessToken      string `json:"accessToken"`
	RefreshToken     string `json:"refreshToken,omitempty"`
	ExpiresAt        int64  `json:"expiresAt"` // Unix milliseconds
	SubscriptionType string `json:"subscriptionType,omitempty"`
}

type claudeRefreshRequest struct {
	GrantType    string `json:"grant_type"`
	RefreshToken string `json:"refresh_token"`
}

type claudeRefreshResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"` // seconds
}

// HasClaudeSubscription reports whether the host Claude login file carries an
// OAuth (subscription) access token. It never refreshes the login.
func (a *Adapter) HasClaudeSubscription() bool {
	creds, err := readClaudeCredentials(a.ClaudeCredentialsPath())
	return err == nil && creds.ClaudeAiOauth != nil && creds.ClaudeAiOauth.AccessToken != ""
}

// ResolveClaude returns a usable access token plus the subscription plan. It
// refreshes and persists a login that is expired or inside the expiry margin.
func (a *Adapter) ResolveClaude(ctx context.Context) (ClaudeCredential, error) {
	path := a.ClaudeCredentialsPath()
	if credential, ok, pendingErr := a.retryPendingClaude(ctx, path); ok {
		return credential, pendingErr
	}
	creds, err := readClaudeCredentials(path)
	if err != nil {
		return ClaudeCredential{}, err
	}
	token := creds.ClaudeAiOauth
	if token == nil || token.AccessToken == "" {
		return ClaudeCredential{}, fmt.Errorf("no Claude subscription login in %s", path)
	}
	if time.Until(time.UnixMilli(token.ExpiresAt)) > claudeExpiryMargin {
		return claudeCredential(token), nil
	}
	if token.RefreshToken == "" {
		return ClaudeCredential{}, fmt.Errorf("%w for the expired Claude login in %s", ErrNoRefreshGrant, path)
	}
	return a.refreshClaude(ctx, token)
}

func (a *Adapter) refreshClaude(ctx context.Context, observed *claudeOAuthToken) (ClaudeCredential, error) {
	return a.refreshClaudeFrom(ctx, observed, observed)
}

func (a *Adapter) refreshClaudeFrom(
	ctx context.Context,
	exchange, commit *claudeOAuthToken,
) (ClaudeCredential, error) {
	payload := claudeRefreshRequest{GrantType: "refresh_token", RefreshToken: exchange.RefreshToken}
	body, err := a.postRefresh(ctx, a.claudeRefreshURL, payload)
	if err != nil {
		return ClaudeCredential{}, fmt.Errorf("refresh Claude login: %w", err)
	}
	var response claudeRefreshResponse
	if err := json.Unmarshal(body, &response); err != nil {
		return ClaudeCredential{}, fmt.Errorf("decode refreshed Claude login: %w", err)
	}
	if response.AccessToken == "" {
		return ClaudeCredential{}, errors.New("refreshed Claude login has no access token")
	}
	refreshed := &claudeOAuthToken{
		AccessToken:      response.AccessToken,
		RefreshToken:     response.RefreshToken,
		ExpiresAt:        time.Now().Add(time.Duration(response.ExpiresIn) * time.Second).UnixMilli(),
		SubscriptionType: exchange.SubscriptionType,
	}
	if refreshed.RefreshToken == "" {
		refreshed.RefreshToken = exchange.RefreshToken
	}
	return a.commitClaudeRefresh(commit, refreshed)
}

// commitClaudeRefresh writes the rotated grant only while the host file still
// matches the snapshot that produced the exchange. A newer host CLI login wins,
// because the exchange may have consumed a grant the CLI has already replaced.
func (a *Adapter) commitClaudeRefresh(
	observed, refreshed *claudeOAuthToken,
) (ClaudeCredential, error) {
	path := a.ClaudeCredentialsPath()
	data, err := os.ReadFile(path)
	if err != nil {
		a.logError("claude usage: read refreshed login: %v\n", err)
		a.rememberPendingClaude(path, observed, refreshed)
		return ClaudeCredential{}, errors.New("claude login could not be updated after refresh")
	}
	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		a.logError("claude usage: parse refreshed login: %v\n", err)
		a.rememberPendingClaude(path, observed, refreshed)
		return ClaudeCredential{}, errors.New("claude login could not be updated after refresh")
	}
	oauth, _ := root["claudeAiOauth"].(map[string]any)
	if oauth == nil || !claudeSnapshotMatches(oauth, observed) {
		if current := claudeCredentialFromRoot(oauth); current.AccessToken != "" {
			return current, nil
		}
		return ClaudeCredential{}, errors.New("claude login changed while refreshing")
	}
	oauth["accessToken"] = refreshed.AccessToken
	oauth["refreshToken"] = refreshed.RefreshToken
	oauth["expiresAt"] = refreshed.ExpiresAt
	root["claudeAiOauth"] = oauth
	out, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		a.logError("claude usage: encode refreshed login: %v\n", err)
		a.rememberPendingClaude(path, observed, refreshed)
		return ClaudeCredential{}, errors.New("claude login could not be encoded after refresh")
	}
	live, committed, err := commitFileSnapshot(path, data, out, 0o600)
	if err != nil {
		a.logError("claude usage: persist refreshed token: %v\n", err)
		a.rememberPendingClaude(path, observed, refreshed)
		return ClaudeCredential{}, errors.New("claude login could not be persisted after refresh")
	}
	if !committed {
		a.clearPendingClaude(path)
		if current := claudeCredentialFromFile(live); current.AccessToken != "" {
			return current, nil
		}
		return ClaudeCredential{}, errors.New("claude login changed while refreshing")
	}
	a.clearPendingClaude(path)
	return claudeCredential(refreshed), nil
}

func (a *Adapter) rememberPendingClaude(path string, observed, refreshed *claudeOAuthToken) {
	a.pendingMu.Lock()
	defer a.pendingMu.Unlock()
	if a.pendingClaude == nil {
		a.pendingClaude = make(map[string]pendingClaudeRefresh)
	}
	a.pendingClaude[path] = pendingClaudeRefresh{observed: *observed, refreshed: *refreshed}
}

func (a *Adapter) clearPendingClaude(path string) {
	a.pendingMu.Lock()
	defer a.pendingMu.Unlock()
	delete(a.pendingClaude, path)
}

func (a *Adapter) retryPendingClaude(
	ctx context.Context,
	path string,
) (ClaudeCredential, bool, error) {
	a.pendingMu.Lock()
	pending, ok := a.pendingClaude[path]
	a.pendingMu.Unlock()
	if !ok {
		return ClaudeCredential{}, false, nil
	}
	usable := pending.refreshed.ExpiresAt > time.Now().Add(claudeExpiryMargin).UnixMilli()
	creds, err := readClaudeCredentials(path)
	if err != nil || creds.ClaudeAiOauth == nil {
		if !usable {
			return ClaudeCredential{}, true, err
		}
		return claudeCredential(&pending.refreshed), true, nil
	}
	if creds.ClaudeAiOauth.AccessToken != pending.observed.AccessToken ||
		creds.ClaudeAiOauth.RefreshToken != pending.observed.RefreshToken {
		a.clearPendingClaude(path)
		return ClaudeCredential{}, false, nil
	}
	if !usable {
		credential, err := a.refreshClaudeFrom(ctx, &pending.refreshed, &pending.observed)
		if err != nil && isDefinitiveRefreshError(err) {
			a.clearPendingClaude(path)
		}
		return credential, true, err
	}
	credential, err := a.commitClaudeRefresh(&pending.observed, &pending.refreshed)
	if err != nil {
		return claudeCredential(&pending.refreshed), true, nil
	}
	a.clearPendingClaude(path)
	return credential, true, nil
}

func claudeSnapshotMatches(oauth map[string]any, observed *claudeOAuthToken) bool {
	access, _ := oauth["accessToken"].(string)
	refresh, _ := oauth["refreshToken"].(string)
	return access == observed.AccessToken && refresh == observed.RefreshToken
}

func claudeCredentialFromFile(data []byte) ClaudeCredential {
	var root map[string]any
	if json.Unmarshal(data, &root) != nil {
		return ClaudeCredential{}
	}
	oauth, _ := root["claudeAiOauth"].(map[string]any)
	return claudeCredentialFromRoot(oauth)
}

func claudeCredentialFromRoot(oauth map[string]any) ClaudeCredential {
	access, _ := oauth["accessToken"].(string)
	plan, _ := oauth["subscriptionType"].(string)
	return ClaudeCredential{AccessToken: access, Plan: plan}
}

func claudeCredential(token *claudeOAuthToken) ClaudeCredential {
	return ClaudeCredential{AccessToken: token.AccessToken, Plan: token.SubscriptionType}
}

func readClaudeCredentials(path string) (*claudeCredentials, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	var creds claudeCredentials
	if err := json.Unmarshal(data, &creds); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	return &creds, nil
}
