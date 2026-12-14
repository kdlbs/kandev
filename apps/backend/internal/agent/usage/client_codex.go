package usage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/credentials/hostusage"
)

const codexUsageURL = "https://chatgpt.com/backend-api/wham/usage"

// CodexUsageClient fetches utilization from the ChatGPT Codex usage API.
// Credential file access and rotation belong to the host-usage credential
// adapter; this client only receives an access value and account metadata.
type CodexUsageClient struct {
	credentials hostusage.CodexResolver
	usageURL    string
	httpClient  *http.Client
}

// CodexUsageClientOptions configures a Codex quota client. Production wiring
// supplies only Credentials; Endpoint points local fixtures at a test server.
type CodexUsageClientOptions struct {
	Credentials hostusage.CodexResolver
	Endpoint    string
}

// NewCodexUsageClient creates a client backed by the injected credential
// resolver.
func NewCodexUsageClient(options CodexUsageClientOptions) *CodexUsageClient {
	endpoint := options.Endpoint
	if endpoint == "" {
		endpoint = codexUsageURL
	}
	return &CodexUsageClient{
		credentials: options.Credentials,
		usageURL:    endpoint,
		httpClient:  &http.Client{Timeout: 10 * time.Second},
	}
}

type codexWindow struct {
	UsedPercent        float64 `json:"used_percent"`
	LimitWindowSeconds int64   `json:"limit_window_seconds"`
	ResetAfterSeconds  int64   `json:"reset_after_seconds"`
	ResetAt            int64   `json:"reset_at"` // Unix seconds
}

type codexUsageResponse struct {
	PlanType  string `json:"plan_type"`
	RateLimit struct {
		PrimaryWindow   *codexWindow `json:"primary_window"`
		SecondaryWindow *codexWindow `json:"secondary_window"`
	} `json:"rate_limit"`
}

// FetchUsage implements ProviderUsageClient.
func (c *CodexUsageClient) FetchUsage(ctx context.Context) (*ProviderUsage, error) {
	if c.credentials == nil {
		return nil, fmt.Errorf("codex usage: no credential resolver configured")
	}
	credential, err := c.credentials.ResolveCodex(ctx)
	if err != nil {
		return nil, fmt.Errorf("codex usage: credentials: %w", err)
	}

	body, statusErr, err := c.getUsage(ctx, credential)
	if err != nil {
		return nil, err
	}
	if statusErr != nil && statusErr.StatusCode() == http.StatusUnauthorized {
		body, statusErr, err = c.retryAfterUnauthorized(ctx, credential, statusErr)
		if err != nil {
			return nil, err
		}
	}
	if statusErr != nil {
		return nil, statusErr
	}
	return parseCodexUsage(body, time.Now())
}

// retryAfterUnauthorized performs the single 401 retry with refreshed access
// material. Without a refresh grant the original typed status is preserved so
// the cache's status and pacing behavior does not change.
func (c *CodexUsageClient) retryAfterUnauthorized(
	ctx context.Context,
	rejected hostusage.CodexCredential,
	rejectedStatus *statusError,
) ([]byte, *statusError, error) {
	refreshed, err := c.credentials.RefreshCodex(ctx, rejected.AccessToken)
	if errors.Is(err, hostusage.ErrNoRefreshGrant) {
		return nil, rejectedStatus, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("codex usage: refresh login: %w", err)
	}
	return c.getUsage(ctx, refreshed)
}

// getUsage returns the response body for an OK response and nil otherwise, so
// the caller reads a non-OK status from statusErr rather than from a magic code.
func (c *CodexUsageClient) getUsage(
	ctx context.Context,
	credential hostusage.CodexCredential,
) ([]byte, *statusError, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.usageURL, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("codex usage: build request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+credential.AccessToken)
	if credential.AccountID != "" {
		req.Header.Set("chatgpt-account-id", credential.AccountID)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, nil, fmt.Errorf("codex usage: http: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, nil, fmt.Errorf("codex usage: read body: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, newStatusError("codex", resp.StatusCode, resp.Header), nil
	}
	return body, nil, nil
}

func parseCodexUsage(body []byte, now time.Time) (*ProviderUsage, error) {
	var raw codexUsageResponse
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("codex usage: decode: %w", err)
	}
	// Non-nil so the API serializes `windows` as an array even when empty.
	windows := make([]UtilizationWindow, 0, 2)
	for _, w := range []*codexWindow{raw.RateLimit.PrimaryWindow, raw.RateLimit.SecondaryWindow} {
		if w == nil {
			continue
		}
		resetAt, synthetic := codexResetAt(w, now)
		windows = append(windows, UtilizationWindow{
			Label:            codexWindowLabel(w.LimitWindowSeconds),
			UtilizationPct:   w.UsedPercent,
			ResetAt:          resetAt,
			ResetAtSynthetic: synthetic,
		})
	}
	return &ProviderUsage{
		Provider:  "openai",
		Plan:      raw.PlanType,
		Windows:   windows,
		FetchedAt: now,
	}, nil
}

// codexWindowLabel renders a window duration like the Claude labels:
// 18000 s → "5-hour", 604800 s → "7-day", 2592000 s → "30-day".
func codexWindowLabel(seconds int64) string {
	hours := seconds / 3600
	switch {
	case hours <= 0:
		return "current"
	case hours < 24:
		return fmt.Sprintf("%d-hour", hours)
	default:
		return fmt.Sprintf("%d-day", hours/24)
	}
}

func codexResetAt(w *codexWindow, now time.Time) (time.Time, bool) {
	if w.ResetAt > 0 {
		return time.Unix(w.ResetAt, 0), false
	}
	if w.ResetAfterSeconds > 0 {
		return now.Add(time.Duration(w.ResetAfterSeconds) * time.Second), false
	}
	return now, true
}
