package backendapp

import (
	"context"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/registry"
	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	settingsmodels "github.com/kandev/kandev/internal/agent/settings/models"
	"github.com/kandev/kandev/internal/plugins"
	"github.com/kdlbs/kandev/pluginsdk"
)

type providerUsageAgentReader interface {
	GetAgent(context.Context, string) (*settingsmodels.Agent, error)
}

type providerUsageCredentialSource interface {
	UsesDefaultHostAuth(context.Context, string, agents.Agent, string, []string) bool
}

func providerUsageAdmission(manager providerUsageCredentialSource, registry *registry.Registry, usage *plugins.Service, agentReader providerUsageAgentReader) agentruntime.ProviderUsageAdmission {
	return func(ctx context.Context, sessionID string, profile *settingsmodels.AgentProfile) func(time.Time) time.Time {
		home, err := os.UserHomeDir()
		if err != nil || !keywordProfileUsesHostCredentials(profile, home) {
			return nil
		}
		agent, err := agentReader.GetAgent(ctx, profile.AgentID)
		if err != nil || agent == nil {
			return nil
		}
		config, ok := registry.Get(agent.Name)
		if !ok || !manager.UsesDefaultHostAuth(ctx, sessionID, config, home, keywordCredentialOverrideKeys) {
			return nil
		}
		provider, model := providerUsageCandidate(agent.Name, profile.Model)
		return func(now time.Time) time.Time {
			return providerUsageDeadline(usage.ProviderUsage(provider, now), model, now)
		}
	}
}

func providerUsageCandidate(agent, model string) (string, string) {
	switch agent {
	case claudeACPAgentID:
		return "claude", model
	case "codex-acp", "codex-app-server":
		return "codex", model
	case "opencode", "opencode-acp":
		if provider, id, found := strings.Cut(model, "/"); found {
			return provider, id
		}
	}
	return agent, model
}

func providerUsageDeadline(observations []*pluginsdk.ProviderUsageObservation, model string, now time.Time) time.Time {
	if len(observations) != 1 {
		return time.Time{}
	}
	row := observations[0]
	if row.AccountKey != "default" || (row.AvailabilityState != "available" && row.AvailabilityState != "quota_exhausted") {
		return time.Time{}
	}
	var deadline time.Time
	for _, window := range row.Windows {
		if window.GetUtilization() != 1 || window.ResetsAt == nil ||
			(len(window.Models) > 0 && !slices.Contains(window.Models, model)) {
			continue
		}
		until := window.ResetsAt.AsTime()
		if expiry := row.ExpiresAt.AsTime(); expiry.Before(until) {
			until = expiry
		}
		if until.After(now) && until.After(deadline) {
			deadline = until
		}
	}
	return deadline
}
