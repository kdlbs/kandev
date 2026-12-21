package lifecycle

import (
	"slices"
	"sync"

	agentctltypes "github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/internal/task/models"
)

// executionReloadEnvironment tracks the keys an environment reload removed
// from an execution's runtime environment.
type executionReloadEnvironment struct {
	mu sync.Mutex
	// pending marks that the next agent configure call applies a reload.
	pending bool
	// pendingUnset lists the keys the next agent configure call removes from
	// the agentctl instance environment.
	pendingUnset []string
	// removed lists the keys new local terminals drop from the inherited host
	// environment until the runtime environment binds them again.
	removed []string
}

// replaceRuntimeEnvironmentForReload installs a reloaded runtime environment
// and the keys the next configure call must remove.
func (e *AgentExecution) replaceRuntimeEnvironmentForReload(env map[string]string, unset []string) {
	e.setRuntimeEnvironment(env)
	e.reloadEnv.mu.Lock()
	defer e.reloadEnv.mu.Unlock()
	e.reloadEnv.pending = true
	e.reloadEnv.pendingUnset = slices.Clone(unset)
}

// pendingEnvironmentReload returns the reload the next configure call applies,
// with the keys to remove that configureEnv does not set again. It returns nil
// when no reload is pending.
func (e *AgentExecution) pendingEnvironmentReload(configureEnv map[string]string) *agentctltypes.AgentEnvironmentReload {
	e.reloadEnv.mu.Lock()
	defer e.reloadEnv.mu.Unlock()
	if !e.reloadEnv.pending {
		return nil
	}
	reload := &agentctltypes.AgentEnvironmentReload{}
	for _, key := range e.reloadEnv.pendingUnset {
		if _, set := configureEnv[key]; !set {
			reload.UnsetEnv = append(reload.UnsetEnv, key)
		}
	}
	return reload
}

func (e *AgentExecution) clearPendingEnvironmentReload() {
	e.reloadEnv.mu.Lock()
	defer e.reloadEnv.mu.Unlock()
	e.reloadEnv.pending = false
	e.reloadEnv.pendingUnset = nil
}

// recordRemovedEnvironment adds unset keys to the removed set and drops keys
// that env binds again.
func (e *AgentExecution) recordRemovedEnvironment(unset []string, env map[string]string) {
	e.reloadEnv.mu.Lock()
	defer e.reloadEnv.mu.Unlock()
	next := make([]string, 0, len(e.reloadEnv.removed)+len(unset))
	for _, key := range append(slices.Clone(e.reloadEnv.removed), unset...) {
		if _, set := env[key]; set || slices.Contains(next, key) {
			continue
		}
		next = append(next, key)
	}
	e.reloadEnv.removed = next
}

// RemovedEnvironmentKeys returns the keys a reload removed that the runtime
// environment does not bind again.
func (e *AgentExecution) RemovedEnvironmentKeys() []string {
	if e == nil {
		return nil
	}
	e.reloadEnv.mu.Lock()
	defer e.reloadEnv.mu.Unlock()
	return slices.Clone(e.reloadEnv.removed)
}

const (
	shellEnvKey        = "SHELL"
	shellCommandEnvKey = "AGENTCTL_SHELL_COMMAND"
)

// launchPreferredShellEnvironment returns the preferred shell values a launch
// applied to env. Launch sets both keys together, and only it sets the
// agentctl shell command.
func launchPreferredShellEnvironment(env map[string]string) map[string]string {
	command := env[shellCommandEnvKey]
	if command == "" {
		return nil
	}
	return map[string]string{shellEnvKey: env[shellEnvKey], shellCommandEnvKey: command}
}

// withoutPreferredShellProfile drops the profile's shell variables when a
// preferred shell replaces them, as launch does.
func withoutPreferredShellProfile(profile *models.ExecutorProfile, preferredShell map[string]string) *models.ExecutorProfile {
	if profile == nil || len(preferredShell) == 0 {
		return profile
	}
	filtered := *profile
	filtered.EnvVars = slices.DeleteFunc(slices.Clone(profile.EnvVars), func(value models.ProfileEnvVar) bool {
		return value.Key == shellEnvKey || value.Key == shellCommandEnvKey
	})
	return &filtered
}
