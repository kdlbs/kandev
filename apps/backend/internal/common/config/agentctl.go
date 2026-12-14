package config

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/common/sshlaunch"
)

// InternalAgentctlStartupConfigEnv carries the resolved agentctl-owned startup
// settings from the backend to a managed agentctl process. It is a private
// child-process contract, not an operator-facing configuration variable.
const InternalAgentctlStartupConfigEnv = "KANDEV_INTERNAL_AGENTCTL_STARTUP_CONFIG"

// AgentctlStartupConfig is the resolved configuration contract for a managed
// agentctl process. Configured distinguishes the backend's resolved contract
// from zero-valued structs used by embedded callers and tests.
type AgentctlStartupConfig struct {
	Configured                bool          `json:"configured"`
	IdleTimeout               time.Duration `json:"idleTimeout"`
	IdleReaperInterval        time.Duration `json:"idleReaperInterval"`
	NotificationQueueCapacity int           `json:"notificationQueueCapacity"`
	OTLPEndpoint              string        `json:"otlpEndpoint"`
	// UnownedPeriod and DetachedEventLimit are agentctl-owned agent-survival
	// tunables. Zero means "not resolved by an agent-survival-aware backend";
	// agentctl falls back to its own built-in defaults in that case (see
	// Validate below), the same compatibility posture already used for a
	// backend older than this contract.
	UnownedPeriod      time.Duration `json:"unownedPeriod"`
	DetachedEventLimit int           `json:"detachedEventLimit"`
	// AgentSurvivalEnabled carries the current value of the
	// features.agentSurvival runtime flag for this launch. Unlike
	// UnownedPeriod/DetachedEventLimit, false is not "unresolved" -- a
	// managed launch always sets Configured=true, so false is a meaningful
	// "disabled for this launch" answer agentctl must not second-guess with
	// its own default.
	AgentSurvivalEnabled bool `json:"agentSurvivalEnabled"`
	// AgentBackgroundWorkEnabled carries the effective
	// features.agentBackgroundWork runtime flag for this launch. As with
	// AgentSurvivalEnabled, a managed launch always sets Configured=true, so
	// false is a meaningful "disabled for this launch" answer and never an
	// unresolved value. A backend older than this field omits it, which decodes
	// as false and keeps the provider-neutral behavior.
	AgentBackgroundWorkEnabled bool `json:"agentBackgroundWorkEnabled"`
	// OpenCodePluginEnabled carries the effective features.opencodePlugin value
	// for this launch. A backend older than this field omits it, which decodes
	// as false and preserves the legacy launch.
	OpenCodePluginEnabled bool `json:"opencodePluginEnabled"`
	// PromptCancelJoinTimeout is the managed ACP cancellation acknowledgement bound.
	// Zero preserves agentctl's built-in default for non-E2E launches.
	PromptCancelJoinTimeout time.Duration `json:"promptCancelJoinTimeout"`
	// SSHLaunch binds a managed SSH launch attempt to an owner and a fresh
	// launch generation. The controller echoes it back with its own captured
	// process identity during the handshake. Nil for every non-SSH launch and
	// for a backend that predates the field, which keeps legacy launches
	// working without proof.
	SSHLaunch *sshlaunch.Binding `json:"sshLaunch,omitempty"`
}

// ManagedAgentctlStartupConfig returns the agentctl settings resolved by the
// common startup configuration loader.
func (c *Config) ManagedAgentctlStartupConfig() AgentctlStartupConfig {
	if c == nil {
		return AgentctlStartupConfig{}
	}
	return AgentctlStartupConfig{
		Configured:                 true,
		IdleTimeout:                c.Agentctl.IdleTimeout,
		IdleReaperInterval:         c.Agentctl.IdleReaperInterval,
		NotificationQueueCapacity:  c.Agentctl.NotificationQueueCapacity,
		OTLPEndpoint:               c.Observability.OTLPEndpoint,
		UnownedPeriod:              c.Agentctl.UnownedPeriod,
		DetachedEventLimit:         c.Agentctl.DetachedEventLimit,
		AgentSurvivalEnabled:       c.Features.AgentSurvival,
		AgentBackgroundWorkEnabled: c.Features.AgentBackgroundWork,
		OpenCodePluginEnabled:      c.Features.OpenCodePlugin,
		PromptCancelJoinTimeout:    e2ePromptCancelJoinTimeout(),
	}
}

// e2ePromptCancelJoinTimeout resolves the profile-owned cancellation bound for
// managed agentctl processes. Keep selector truthiness aligned with profiles.
func e2ePromptCancelJoinTimeout() time.Duration {
	if !isProfileTruthy(os.Getenv("KANDEV_E2E_MOCK")) {
		return 0
	}
	value, err := time.ParseDuration(strings.TrimSpace(os.Getenv("KANDEV_E2E_PROMPT_CANCEL_JOIN_TIMEOUT")))
	if err != nil || value <= 0 {
		return 0
	}
	return value
}

func isProfileTruthy(value string) bool {
	switch strings.TrimSpace(value) {
	case "true", "1", "yes", "on":
		return true
	default:
		return false
	}
}

// Validate checks the child contract before it crosses a process boundary.
func (c AgentctlStartupConfig) Validate() error {
	if !c.Configured {
		return fmt.Errorf("agentctl startup configuration is not resolved")
	}
	if c.IdleTimeout < 0 {
		return fmt.Errorf("agentctl idle timeout must be zero or greater")
	}
	if c.IdleReaperInterval <= 0 {
		return fmt.Errorf("agentctl idle reaper interval must be positive")
	}
	if c.NotificationQueueCapacity < 1024 || c.NotificationQueueCapacity > 131072 {
		return fmt.Errorf("agentctl notification queue capacity must be between 1024 and 131072")
	}
	// Zero means "not resolved by an agent-survival-aware caller"; agentctl
	// substitutes its own built-in default in that case. Any other value must
	// already be within the contract's accepted range.
	if c.UnownedPeriod < 0 {
		return fmt.Errorf("agentctl unowned period must be zero (unset) or positive")
	}
	if c.PromptCancelJoinTimeout < 0 {
		return fmt.Errorf("agentctl prompt cancel join timeout must be zero or greater")
	}
	if c.DetachedEventLimit != 0 && (c.DetachedEventLimit < 1 || c.DetachedEventLimit > 10000) {
		return fmt.Errorf("agentctl detached event limit must be zero (unset) or between 1 and 10000")
	}
	if c.SSHLaunch != nil {
		if err := c.SSHLaunch.Validate(); err != nil {
			return fmt.Errorf("agentctl SSH launch binding: %w", err)
		}
	}
	return nil
}

// EncodeAgentctlStartupConfig serializes a validated child contract for the
// private environment handoff used by local, container, and remote launches.
func EncodeAgentctlStartupConfig(c AgentctlStartupConfig) (string, error) {
	if err := c.Validate(); err != nil {
		return "", err
	}
	data, err := json.Marshal(c)
	if err != nil {
		return "", fmt.Errorf("encode agentctl startup configuration: %w", err)
	}
	return string(data), nil
}

// DecodeAgentctlStartupConfig parses and validates a private child contract.
func DecodeAgentctlStartupConfig(raw string) (AgentctlStartupConfig, error) {
	if strings.TrimSpace(raw) == "" {
		return AgentctlStartupConfig{}, fmt.Errorf("agentctl startup configuration is empty")
	}
	var c AgentctlStartupConfig
	if err := json.Unmarshal([]byte(raw), &c); err != nil {
		return AgentctlStartupConfig{}, fmt.Errorf("decode agentctl startup configuration: %w", err)
	}
	if err := c.Validate(); err != nil {
		return AgentctlStartupConfig{}, err
	}
	return c, nil
}
