package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// GitHubOAuthTokenIdentity is the bounded identity evidence from GitHub's
// token-verification endpoint. The response carries more fields; only these
// are decoded.
type GitHubOAuthTokenIdentity struct {
	User struct {
		ID    int64  `json:"id"`
		Login string `json:"login"`
	} `json:"user"`
	App struct {
		ClientID string `json:"client_id"`
		ID       int64  `json:"id"`
	} `json:"app"`
	ExpiresAt time.Time `json:"expires_at"`
}

// CheckToken verifies an OAuth access token against its App client and returns
// the authorizing user and App identity.
func (c *GitHubOAuthClient) CheckToken(
	ctx context.Context,
	accessToken string,
) (GitHubOAuthTokenIdentity, error) {
	if c == nil || c.clientID == "" || c.clientSecret == "" {
		return GitHubOAuthTokenIdentity{}, errors.New("GitHub App OAuth client is not configured")
	}
	body, err := json.Marshal(map[string]string{"access_token": accessToken})
	if err != nil {
		return GitHubOAuthTokenIdentity{}, err
	}
	endpoint := strings.TrimRight(c.apiBaseURL, "/") + "/applications/" + c.clientID + "/token"
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(string(body)))
	if err != nil {
		return GitHubOAuthTokenIdentity{}, err
	}
	request.SetBasicAuth(c.clientID, c.clientSecret)
	request.Header.Set("Accept", githubAccept)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-GitHub-Api-Version", githubAPIVersion)
	response, err := doGitHubRequest(c.httpClient, request)
	if err != nil {
		return GitHubOAuthTokenIdentity{}, fmt.Errorf("verify GitHub OAuth token: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode == http.StatusNotFound || response.StatusCode == http.StatusUnauthorized {
		return GitHubOAuthTokenIdentity{}, &GitHubOAuthError{
			StatusCode:  response.StatusCode,
			Code:        "invalid_grant",
			Description: "GitHub token verification was rejected",
		}
	}
	if response.StatusCode != http.StatusOK {
		return GitHubOAuthTokenIdentity{}, &GitHubAPIError{
			StatusCode: response.StatusCode, Endpoint: "/applications/token",
		}
	}
	var identity GitHubOAuthTokenIdentity
	if err := json.NewDecoder(io.LimitReader(response.Body, maxGitHubAppResponseSize)).Decode(&identity); err != nil {
		return GitHubOAuthTokenIdentity{}, fmt.Errorf("decode GitHub token verification: %w", err)
	}
	return identity, nil
}
