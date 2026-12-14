package usage

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/credentials/hostusage"
)

const (
	claudeUsageURL   = "https://api.anthropic.com/api/oauth/usage"
	claudeBetaHeader = "oauth-2025-04-20"

	claudeLabel5Hour = "5-hour"
	claudeLabel7Day  = "7-day"
)

// ClaudeUsageClient fetches utilization from the Anthropic OAuth usage API.
// Credential file access and refresh behavior belong to the host-usage
// credential adapter; this client only receives an access value and plan.
type ClaudeUsageClient struct {
	credentials hostusage.ClaudeResolver
	usageURL    string
	httpClient  *http.Client
}

// ClaudeUsageClientOptions configures a Claude quota client. Production wiring
// supplies only Credentials; Endpoint points local fixtures at a test server.
type ClaudeUsageClientOptions struct {
	Credentials hostusage.ClaudeResolver
	Endpoint    string
}

// NewClaudeUsageClient creates a client backed by the injected credential
// resolver.
func NewClaudeUsageClient(options ClaudeUsageClientOptions) *ClaudeUsageClient {
	endpoint := options.Endpoint
	if endpoint == "" {
		endpoint = claudeUsageURL
	}
	return &ClaudeUsageClient{
		credentials: options.Credentials,
		usageURL:    endpoint,
		httpClient:  &http.Client{Timeout: 10 * time.Second},
	}
}

type claudeUsageWindow struct {
	Utilization float64 `json:"utilization"`
	ResetsAt    string  `json:"resets_at,omitempty"`
}

type claudeLimitScope struct {
	Model *struct {
		DisplayName string `json:"display_name"`
	} `json:"model"`
}

type claudeLimit struct {
	Kind     string            `json:"kind"`
	Percent  float64           `json:"percent"`
	ResetsAt string            `json:"resets_at"`
	Scope    *claudeLimitScope `json:"scope"`
}

type claudeUsageResponse struct {
	FiveHour *claudeUsageWindow `json:"five_hour"`
	SevenDay *claudeUsageWindow `json:"seven_day"`
	Limits   []claudeLimit      `json:"limits"`
}

// FetchUsage implements ProviderUsageClient.
func (c *ClaudeUsageClient) FetchUsage(ctx context.Context) (*ProviderUsage, error) {
	if c.credentials == nil {
		return nil, fmt.Errorf("claude usage: no credential resolver configured")
	}
	credential, err := c.credentials.ResolveClaude(ctx)
	if err != nil {
		return nil, fmt.Errorf("claude usage: credentials: %w", err)
	}

	body, err := c.getUsage(ctx, credential.AccessToken)
	if err != nil {
		return nil, err
	}

	var raw claudeUsageResponse
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("claude usage: decode: %w", err)
	}

	now := time.Now()
	return &ProviderUsage{
		Provider:  "anthropic",
		Plan:      credential.Plan,
		Windows:   claudeWindows(raw, now),
		FetchedAt: now,
	}, nil
}

func (c *ClaudeUsageClient) getUsage(ctx context.Context, token string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.usageURL, nil)
	if err != nil {
		return nil, fmt.Errorf("claude usage: build request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("anthropic-beta", claudeBetaHeader)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("claude usage: http: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("claude usage: read body: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, newStatusError("claude", resp.StatusCode, resp.Header)
	}
	return body, nil
}

// claudeWindows prefers the richer limits[] array (session, weekly, per-model
// weekly) and falls back to the legacy five_hour/seven_day pair. Always
// returns a non-nil slice so the API serializes `windows` as an array.
func claudeWindows(raw claudeUsageResponse, now time.Time) []UtilizationWindow {
	if windows := claudeLimitWindows(raw.Limits); len(windows) > 0 {
		return windows
	}
	windows := make([]UtilizationWindow, 0, 2)
	if raw.FiveHour != nil {
		resetAt, synthetic := parseResetAt(raw.FiveHour.ResetsAt, now, 5*time.Hour)
		windows = append(windows, UtilizationWindow{
			Label:            claudeLabel5Hour,
			UtilizationPct:   raw.FiveHour.Utilization,
			ResetAt:          resetAt,
			ResetAtSynthetic: synthetic,
		})
	}
	if raw.SevenDay != nil {
		resetAt, synthetic := parseResetAt(raw.SevenDay.ResetsAt, now, 7*24*time.Hour)
		windows = append(windows, UtilizationWindow{
			Label:            claudeLabel7Day,
			UtilizationPct:   raw.SevenDay.Utilization,
			ResetAt:          resetAt,
			ResetAtSynthetic: synthetic,
		})
	}
	return windows
}

func claudeLimitWindows(limits []claudeLimit) []UtilizationWindow {
	var windows []UtilizationWindow
	for _, l := range limits {
		label := claudeLimitLabel(l)
		if label == "" {
			continue
		}
		resetAt, err := time.Parse(time.RFC3339, l.ResetsAt)
		if err != nil {
			continue
		}
		windows = append(windows, UtilizationWindow{
			Label:          label,
			UtilizationPct: l.Percent,
			ResetAt:        resetAt,
		})
	}
	return windows
}

func claudeLimitLabel(l claudeLimit) string {
	switch l.Kind {
	case "session":
		return claudeLabel5Hour
	case "weekly_all":
		return claudeLabel7Day
	case "weekly_scoped":
		if l.Scope != nil && l.Scope.Model != nil && l.Scope.Model.DisplayName != "" {
			return "7-day (" + l.Scope.Model.DisplayName + ")"
		}
		return "7-day (model)"
	default:
		// Unknown kinds are skipped rather than shown with a cryptic label.
		return ""
	}
}

// parseResetAt parses an ISO timestamp or falls back to now+duration, reporting
// whether the returned reset time was synthesized locally.
func parseResetAt(raw string, now time.Time, windowDuration time.Duration) (time.Time, bool) {
	if raw != "" {
		if t, err := time.Parse(time.RFC3339, raw); err == nil {
			return t, false
		}
	}
	return now.Add(windowDuration), true
}
