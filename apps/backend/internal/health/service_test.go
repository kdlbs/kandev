package health

import (
	"context"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/common/logger"
)

func newTestLogger() *logger.Logger {
	log, _ := logger.NewLogger(logger.LoggingConfig{
		Level:      "error",
		Format:     "json",
		OutputPath: "stderr",
	})
	return log
}

func TestRunChecks_NoCheckers(t *testing.T) {
	svc := NewService(newTestLogger())
	result := svc.RunChecks(context.Background())
	if !result.Healthy {
		t.Error("expected healthy = true with no checkers")
	}
	if len(result.Issues) != 0 {
		t.Errorf("expected 0 issues, got %d", len(result.Issues))
	}
	if result.GitHubAuthentication != "" {
		t.Errorf("GitHub authentication = %q, want omitted without its checker", result.GitHubAuthentication)
	}
}

func TestRunChecks_UnconfiguredGitHubIsPassing(t *testing.T) {
	svc := NewService(newTestLogger(), NewGitHubChecker(&mockGitHubProvider{}))
	result := svc.RunChecks(context.Background())
	if !result.Healthy || len(result.Issues) != 0 {
		t.Fatalf("result = %+v, want healthy with no issues", result)
	}
	if result.GitHubAuthentication != GitHubAuthenticationNotConfigured {
		t.Errorf("GitHub authentication = %q, want %q", result.GitHubAuthentication, GitHubAuthenticationNotConfigured)
	}
	if len(result.Checks) != 1 || !result.Checks[0].Passing {
		t.Errorf("checks = %+v, want GitHub check passing", result.Checks)
	}
}

func TestRunChecks_GitHubAuthenticationUsesSameProviderRead(t *testing.T) {
	provider := &countingGitHubProvider{health: GitHubConnectionHealth{Active: 1, Invalid: 1}}
	result := NewService(newTestLogger(), NewGitHubChecker(provider)).RunChecks(context.Background())
	if provider.reads != 1 {
		t.Fatalf("provider reads = %d, want one", provider.reads)
	}
	if result.GitHubAuthentication != GitHubAuthenticationAvailable {
		t.Errorf("GitHub authentication = %q, want %q", result.GitHubAuthentication, GitHubAuthenticationAvailable)
	}
	if len(result.Issues) != 1 || result.Issues[0].ID != "github_workspace_connections_unhealthy" {
		t.Errorf("issues = %+v, want the degraded connection issue from the same snapshot", result.Issues)
	}
}

func TestRunChecks_AllHealthy(t *testing.T) {
	svc := NewService(newTestLogger(),
		NewGitHubChecker(&mockGitHubProvider{health: GitHubConnectionHealth{Active: 1}}),
		NewAgentChecker(&mockAgentProvider{available: true}),
	)
	result := svc.RunChecks(context.Background())
	if !result.Healthy {
		t.Error("expected healthy = true")
	}
	if len(result.Issues) != 0 {
		t.Errorf("expected 0 issues, got %d", len(result.Issues))
	}
}

func TestRunChecks_WithWarnings(t *testing.T) {
	svc := NewService(newTestLogger(),
		NewGitHubChecker(nil), // will produce a warning
		NewAgentChecker(&mockAgentProvider{available: true}),
	)
	result := svc.RunChecks(context.Background())
	if result.Healthy {
		t.Error("expected healthy = false with warnings")
	}
	if len(result.Issues) != 1 {
		t.Fatalf("expected 1 issue, got %d", len(result.Issues))
	}
	if result.Issues[0].ID != "github_unavailable" {
		t.Errorf("issue ID = %q, want %q", result.Issues[0].ID, "github_unavailable")
	}
	if result.GitHubAuthentication != GitHubAuthenticationUnknown {
		t.Errorf("GitHub authentication = %q, want %q", result.GitHubAuthentication, GitHubAuthenticationUnknown)
	}
}

func TestRunChecks_GitHubStatusFailureRemainsUnknown(t *testing.T) {
	svc := NewService(newTestLogger(), NewGitHubChecker(&mockGitHubProvider{err: errors.New("read failed")}))
	result := svc.RunChecks(context.Background())
	if result.GitHubAuthentication != GitHubAuthenticationUnknown {
		t.Errorf("GitHub authentication = %q, want %q", result.GitHubAuthentication, GitHubAuthenticationUnknown)
	}
	if len(result.Issues) != 1 || result.Issues[0].ID != "github_status_unavailable" {
		t.Errorf("issues = %+v, want github_status_unavailable", result.Issues)
	}
}

func TestRunChecks_MultipleIssues(t *testing.T) {
	svc := NewService(newTestLogger(),
		NewGitHubChecker(nil), // warning
		NewAgentChecker(&mockAgentProvider{available: false}), // warning
	)
	result := svc.RunChecks(context.Background())
	if result.Healthy {
		t.Error("expected healthy = false")
	}
	if len(result.Issues) != 2 {
		t.Fatalf("expected 2 issues, got %d", len(result.Issues))
	}
}

func TestRunChecks_InfoOnlyIsHealthy(t *testing.T) {
	// A checker that returns only info-severity issues
	infoChecker := &staticChecker{issues: []Issue{{
		ID:       "info_only",
		Category: "system",
		Title:    "Info message",
		Severity: SeverityInfo,
	}}}
	svc := NewService(newTestLogger(), infoChecker)
	result := svc.RunChecks(context.Background())
	if !result.Healthy {
		t.Error("expected healthy = true with info-only issues")
	}
	if len(result.Issues) != 1 {
		t.Errorf("expected 1 issue, got %d", len(result.Issues))
	}
}

// staticChecker is a test helper that returns fixed issues.
type staticChecker struct {
	issues []Issue
}

func (c *staticChecker) Check(_ context.Context) []Issue {
	return c.issues
}

func (c *staticChecker) Name() string     { return "Static check" }
func (c *staticChecker) Category() string { return "system" }

type countingGitHubProvider struct {
	health GitHubConnectionHealth
	reads  int
}

func (p *countingGitHubProvider) GitHubConnectionHealth(context.Context) (GitHubConnectionHealth, error) {
	p.reads++
	return p.health, nil
}
