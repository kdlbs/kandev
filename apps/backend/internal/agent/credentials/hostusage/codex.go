package hostusage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"
)

const codexOAuthClientID = "app_EMoamEEZ73f0CkXaXp7hrann"

type pendingCodexRefresh struct {
	observed  codexAuthTokens
	refreshed codexAuthTokens
}

type codexAuthTokens struct {
	IDToken      string `json:"id_token"`
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	AccountID    string `json:"account_id"`
}

type codexAuthJSON struct {
	Tokens *codexAuthTokens `json:"tokens"`
}

type codexRefreshRequest struct {
	ClientID     string `json:"client_id"`
	GrantType    string `json:"grant_type"`
	RefreshToken string `json:"refresh_token"`
	Scope        string `json:"scope"`
}

type codexRefreshResponse struct {
	IDToken      string `json:"id_token"`
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
}

// HasCodexSubscription reports whether the host Codex login file carries
// ChatGPT OAuth tokens. An auth.json holding only OPENAI_API_KEY is API-key
// billing. It never refreshes the login.
func (a *Adapter) HasCodexSubscription() bool {
	auth, err := readCodexAuth(a.CodexAuthPath())
	return err == nil && auth.Tokens != nil && auth.Tokens.AccessToken != ""
}

// ResolveCodex returns the current ChatGPT access token and account metadata.
func (a *Adapter) ResolveCodex(_ context.Context) (CodexCredential, error) {
	path := a.CodexAuthPath()
	if credential, ok, pendingErr := a.retryPendingCodex(context.Background(), path, ""); ok {
		return credential, pendingErr
	}
	auth, err := readCodexAuth(path)
	if err != nil {
		return CodexCredential{}, err
	}
	if auth.Tokens == nil || auth.Tokens.AccessToken == "" {
		return CodexCredential{}, fmt.Errorf("no ChatGPT login in %s", path)
	}
	return codexCredential(auth.Tokens), nil
}

// RefreshCodex rotates the login after the provider rejected the access token.
// If the host CLI has already replaced that token, the newer login is returned
// without an exchange so the CLI's credential is never consumed or overwritten.
func (a *Adapter) RefreshCodex(
	ctx context.Context,
	rejectedAccessToken string,
) (CodexCredential, error) {
	path := a.CodexAuthPath()
	if credential, ok, pendingErr := a.retryPendingCodex(ctx, path, rejectedAccessToken); ok {
		return credential, pendingErr
	}
	auth, err := readCodexAuth(path)
	if err != nil {
		return CodexCredential{}, err
	}
	tokens := auth.Tokens
	if tokens == nil || tokens.AccessToken == "" {
		return CodexCredential{}, fmt.Errorf("no ChatGPT login in %s", path)
	}
	if rejectedAccessToken != "" && tokens.AccessToken != rejectedAccessToken {
		return codexCredential(tokens), nil
	}
	if tokens.RefreshToken == "" {
		return CodexCredential{}, fmt.Errorf("%w for the ChatGPT login in %s", ErrNoRefreshGrant, path)
	}
	refreshed, err := a.exchangeCodex(ctx, tokens)
	if err != nil {
		return CodexCredential{}, fmt.Errorf("refresh ChatGPT login: %w", err)
	}
	return a.commitCodexRefresh(tokens, refreshed)
}

func (a *Adapter) exchangeCodex(
	ctx context.Context,
	observed *codexAuthTokens,
) (*codexAuthTokens, error) {
	payload := codexRefreshRequest{
		ClientID:     codexOAuthClientID,
		GrantType:    "refresh_token",
		RefreshToken: observed.RefreshToken,
		Scope:        "openid profile email",
	}
	body, err := a.postRefresh(ctx, a.codexRefreshURL, payload)
	if err != nil {
		return nil, err
	}
	var response codexRefreshResponse
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, fmt.Errorf("decode refreshed ChatGPT login: %w", err)
	}
	if response.AccessToken == "" {
		// Never persist an empty access token: that would wipe working
		// credentials and hide Codex usage until the next `codex login`.
		return nil, errors.New("refreshed ChatGPT login has no access token")
	}
	return &codexAuthTokens{
		IDToken:      valueOr(response.IDToken, observed.IDToken),
		AccessToken:  response.AccessToken,
		RefreshToken: valueOr(response.RefreshToken, observed.RefreshToken),
		AccountID:    observed.AccountID,
	}, nil
}

// commitCodexRefresh writes the rotated tokens only while auth.json still
// matches the snapshot that produced the exchange. A newer host CLI login wins.
func (a *Adapter) commitCodexRefresh(
	observed, refreshed *codexAuthTokens,
) (CodexCredential, error) {
	path := a.CodexAuthPath()
	data, err := os.ReadFile(path)
	if err != nil {
		a.logError("codex usage: read refreshed auth: %v\n", err)
		a.rememberPendingCodex(path, observed, refreshed)
		return CodexCredential{}, errors.New("codex login could not be updated after refresh")
	}
	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		a.logError("codex usage: parse refreshed auth: %v\n", err)
		a.rememberPendingCodex(path, observed, refreshed)
		return CodexCredential{}, errors.New("codex login could not be updated after refresh")
	}
	tokens, _ := root["tokens"].(map[string]any)
	if tokens == nil || !codexSnapshotMatches(tokens, observed) {
		if current := codexCredentialFromRoot(tokens); current.AccessToken != "" {
			return current, nil
		}
		return CodexCredential{}, errors.New("chatgpt login changed while refreshing")
	}
	tokens["id_token"] = refreshed.IDToken
	tokens["access_token"] = refreshed.AccessToken
	tokens["refresh_token"] = refreshed.RefreshToken
	tokens["account_id"] = refreshed.AccountID
	root["tokens"] = tokens
	root["last_refresh"] = time.Now().UTC().Format(time.RFC3339)
	out, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		a.logError("codex usage: encode refreshed auth: %v\n", err)
		a.rememberPendingCodex(path, observed, refreshed)
		return CodexCredential{}, errors.New("codex login could not be encoded after refresh")
	}
	live, committed, err := commitFileSnapshot(path, data, out, 0o600)
	if err != nil {
		a.logError("codex usage: persist refreshed tokens: %v\n", err)
		a.rememberPendingCodex(path, observed, refreshed)
		return CodexCredential{}, errors.New("codex login could not be persisted after refresh")
	}
	if !committed {
		a.clearPendingCodex(path)
		if current := codexCredentialFromFile(live); current.AccessToken != "" {
			return current, nil
		}
		return CodexCredential{}, errors.New("codex login changed while refreshing")
	}
	a.clearPendingCodex(path)
	return codexCredential(refreshed), nil
}

func (a *Adapter) rememberPendingCodex(path string, observed, refreshed *codexAuthTokens) {
	a.pendingMu.Lock()
	defer a.pendingMu.Unlock()
	if a.pendingCodex == nil {
		a.pendingCodex = make(map[string]pendingCodexRefresh)
	}
	a.pendingCodex[path] = pendingCodexRefresh{observed: *observed, refreshed: *refreshed}
}

func (a *Adapter) clearPendingCodex(path string) {
	a.pendingMu.Lock()
	defer a.pendingMu.Unlock()
	delete(a.pendingCodex, path)
}

func (a *Adapter) retryPendingCodex(
	ctx context.Context,
	path, rejectedAccessToken string,
) (CodexCredential, bool, error) {
	a.pendingMu.Lock()
	pending, ok := a.pendingCodex[path]
	a.pendingMu.Unlock()
	if !ok {
		return CodexCredential{}, false, nil
	}
	auth, err := readCodexAuth(path)
	if err != nil || auth.Tokens == nil {
		if rejectedAccessToken != "" && rejectedAccessToken == pending.refreshed.AccessToken {
			return CodexCredential{}, true, err
		}
		return codexCredential(&pending.refreshed), true, nil
	}
	if auth.Tokens.AccessToken != pending.observed.AccessToken ||
		auth.Tokens.RefreshToken != pending.observed.RefreshToken {
		a.clearPendingCodex(path)
		return CodexCredential{}, false, nil
	}
	if rejectedAccessToken != "" && rejectedAccessToken == pending.refreshed.AccessToken {
		refreshed, err := a.exchangeCodex(ctx, &pending.refreshed)
		if err != nil {
			if isDefinitiveRefreshError(err) {
				a.clearPendingCodex(path)
			}
			return CodexCredential{}, true, err
		}
		credential, err := a.commitCodexRefresh(&pending.observed, refreshed)
		if err != nil {
			return CodexCredential{}, true, err
		}
		a.clearPendingCodex(path)
		return credential, true, nil
	}
	credential, err := a.commitCodexRefresh(&pending.observed, &pending.refreshed)
	if err != nil {
		return codexCredential(&pending.refreshed), true, nil
	}
	a.clearPendingCodex(path)
	return credential, true, nil
}

func codexSnapshotMatches(tokens map[string]any, observed *codexAuthTokens) bool {
	access, _ := tokens["access_token"].(string)
	refresh, _ := tokens["refresh_token"].(string)
	return access == observed.AccessToken && refresh == observed.RefreshToken
}

func codexCredentialFromFile(data []byte) CodexCredential {
	var root map[string]any
	if json.Unmarshal(data, &root) != nil {
		return CodexCredential{}
	}
	tokens, _ := root["tokens"].(map[string]any)
	return codexCredentialFromRoot(tokens)
}

func codexCredentialFromRoot(tokens map[string]any) CodexCredential {
	access, _ := tokens["access_token"].(string)
	accountID, _ := tokens["account_id"].(string)
	return CodexCredential{AccessToken: access, AccountID: accountID}
}

func codexCredential(tokens *codexAuthTokens) CodexCredential {
	return CodexCredential{AccessToken: tokens.AccessToken, AccountID: tokens.AccountID}
}

func readCodexAuth(path string) (*codexAuthJSON, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	var auth codexAuthJSON
	if err := json.Unmarshal(data, &auth); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	return &auth, nil
}

func valueOr(value, fallback string) string {
	if value != "" {
		return value
	}
	return fallback
}
