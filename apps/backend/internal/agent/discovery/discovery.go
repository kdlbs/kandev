// Package discovery provides agent installation detection and discovery functionality.
// It delegates to the agents.Agent interface for discovery and model information.
package discovery

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/registry"
	"github.com/kandev/kandev/internal/common/logger"
)

const defaultCacheTTL = 30 * time.Second

// Capabilities describes what the agent supports.
type Capabilities struct {
	SupportsSessionResume bool `json:"supports_session_resume"`
	SupportsShell         bool `json:"supports_shell"`
	SupportsWorkspaceOnly bool `json:"supports_workspace_only"`
}

// Availability represents the result of detecting an agent's installation.
type Availability struct {
	Name              string       `json:"name"`
	SupportsMCP       bool         `json:"supports_mcp"`
	MCPConfigPath     string       `json:"mcp_config_path,omitempty"`
	InstallationPaths []string     `json:"installation_paths,omitempty"`
	Available         bool         `json:"available"`
	MatchedPath       string       `json:"matched_path,omitempty"`
	Capabilities      Capabilities `json:"capabilities"`

	// Host CLI state, populated only for agent types that declare a vendor
	// CLI (agents.HostCLIAgent). Every other agent leaves these empty.
	CLIVersion      string `json:"cli_version,omitempty"`
	CLIVersionError string `json:"cli_version_error,omitempty"`
}

// Registry manages agent discovery using the agents.Agent interface.
//
// The agent list is read from the agent registry on every sweep rather than
// captured once. Custom agents are registered, replaced, and unregistered
// while the backend runs (agent creation, MCP-strategy changes, deletion), and
// a captured list would keep reporting a deleted agent as installed — and keep
// a replaced one's superseded discovery flags — until the next restart.
type Registry struct {
	registry *registry.Registry
	logger   *logger.Logger
	hostCLI  *hostCLIResolver

	mu            sync.Mutex
	lifetime      context.Context
	flight        *sweepResult
	cachedResults []Availability
	cachedAt      time.Time
	cacheTTL      time.Duration
	// generation counts invalidations. A sweep reads the registry when it
	// starts and writes its results when it finishes, so an invalidation can
	// land in between; the sweep carries the generation it began with and
	// discards its results when that no longer matches.
	generation uint64
}

// LoadRegistry creates a new discovery registry backed by the agent registry.
// The registry context bounds shared sweeps independently of request cancellation.
func LoadRegistry(ctx context.Context, reg *registry.Registry, log *logger.Logger) (*Registry, error) {
	return &Registry{
		registry: reg,
		lifetime: ctx,
		logger:   log,
		hostCLI:  newHostCLIResolver(log.Zap()),
		cacheTTL: defaultCacheTTL,
	}, nil
}

// enabledAgents returns the agents a sweep should probe: every enabled entry in
// the agent registry except virtual families, which have no CLI to detect.
func (r *Registry) enabledAgents() []agents.Agent {
	enabled := r.registry.ListEnabled()
	result := make([]agents.Agent, 0, len(enabled))
	for _, ag := range enabled {
		if agents.IsVirtualAgent(ag) {
			continue
		}
		result = append(result, ag)
	}
	return result
}

// ErrDiscoveryFailed means a sweep learned nothing. The next call retries.
var ErrDiscoveryFailed = errors.New("agent discovery failed")

// Detect checks whether each agent is installed by calling IsInstalled.
// Results are cached with a TTL to avoid redundant detection on repeated calls.
func (r *Registry) Detect(ctx context.Context) ([]Availability, error) {
	return r.DetectForHost(ctx, false, nil)
}

type sweepResult struct {
	done    chan struct{}
	results []Availability
	err     error
}

func cloneAvailability(input []Availability) []Availability {
	out := slices.Clone(input)
	for i := range out {
		out[i].InstallationPaths = slices.Clone(out[i].InstallationPaths)
	}
	return out
}

// DetectForHost allows display-only callers to use one extra cache window.
// The sweep holds its own host admission even if the initiating reader leaves.
func (r *Registry) DetectForHost(ctx context.Context, display bool, admit func(context.Context) (context.Context, func(), error)) ([]Availability, error) {
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		r.mu.Lock()
		age := time.Since(r.cachedAt)
		if r.cachedResults != nil && age <= r.cacheTTL {
			cached := r.cachedResults
			r.mu.Unlock()
			return cloneAvailability(cached), nil
		}
		gen := r.generation
		if r.flight == nil {
			r.flight = &sweepResult{done: make(chan struct{})}
			go r.refresh(r.flight, gen, admit)
		}
		flight := r.flight
		cached := r.cachedResults
		r.mu.Unlock()
		if display && cached != nil && age < 2*r.cacheTTL {
			return cloneAvailability(cached), nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-flight.done:
			r.mu.Lock()
			current := gen == r.generation
			r.mu.Unlock()
			if !current {
				continue
			}
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			return cloneAvailability(flight.results), flight.err
		}
	}
}

func (r *Registry) refresh(f *sweepResult, gen uint64, admit func(context.Context) (context.Context, func(), error)) {
	ctx := r.lifetime
	if ctx == nil {
		ctx = context.Background()
	}
	if admit != nil {
		var release func()
		ctx, release, f.err = admit(ctx)
		if f.err == nil {
			defer release()
		}
	}
	complete := false
	if f.err == nil {
		f.results, complete, f.err = r.sweep(ctx)
		if ctx.Err() != nil {
			f.err = ctx.Err()
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if gen == r.generation {
		r.flight = nil
		if complete && f.err == nil {
			r.cachedResults = f.results
			r.cachedAt = time.Now()
		}
	}
	close(f.done)
}

// InvalidateCache fences both completed and in-flight results.
func (r *Registry) InvalidateCache() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cachedResults = nil
	r.cachedAt = time.Time{}
	r.flight = nil
	r.generation++
	r.InvalidateHostCLICache()
}

const detectAllTimeout = 15 * time.Second

// detectAll runs IsInstalled for all agents concurrently.
// A timeout bounds the overall detection to prevent hanging when agent
// binaries are missing or unresponsive (e.g. fresh K8s deploy).
func (r *Registry) detectAll(ctx context.Context) []Availability {
	results, _, _ := r.sweep(ctx)
	return results
}

// sweep reports whether every probe answered. It fails only when no probe did,
// so one hung or broken CLI cannot hide the agents that are installed.
func (r *Registry) sweep(ctx context.Context) ([]Availability, bool, error) {
	ctx, cancel := context.WithTimeout(ctx, detectAllTimeout)
	defer cancel()

	sweep := r.enabledAgents()
	slots, valid, probeErr := r.probeAll(ctx, sweep)

	results := make([]Availability, 0, len(sweep))
	for i, v := range valid {
		if v {
			results = append(results, slots[i])
		}
	}
	if len(sweep) > 0 && len(results) == 0 {
		cause := ctx.Err()
		if cause == nil {
			cause = probeErr
		}
		return nil, false, fmt.Errorf("%w: %w", ErrDiscoveryFailed, cause)
	}
	return results, len(results) == len(sweep) && ctx.Err() == nil, nil
}

// indexedResult is one agent's probe outcome, keyed by its position in the sweep.
type indexedResult struct {
	index int
	avail Availability
	err   error
}

// probeAgent runs IsInstalled for one agent and converts the answer.
func probeAgent(ctx context.Context, idx int, ag agents.Agent) indexedResult {
	result, err := ag.IsInstalled(ctx)
	if err != nil {
		return indexedResult{index: idx, err: err}
	}

	mcpPath := ""
	if len(result.MCPConfigPaths) > 0 {
		mcpPath = result.MCPConfigPaths[0]
	}

	return indexedResult{
		index: idx,
		avail: Availability{
			Name:              ag.ID(),
			SupportsMCP:       result.SupportsMCP,
			MCPConfigPath:     mcpPath,
			InstallationPaths: result.InstallationPaths,
			Available:         result.Available,
			MatchedPath:       result.MatchedPath,
			Capabilities: Capabilities{
				SupportsSessionResume: result.Capabilities.SupportsSessionResume,
				SupportsShell:         result.Capabilities.SupportsShell,
				SupportsWorkspaceOnly: result.Capabilities.SupportsWorkspaceOnly,
			},
		},
	}
}

// probeAll runs every probe concurrently and returns outcomes in sweep order.
// When ctx expires first, it returns the probes that answered so far. The
// version checks it started have finished before it returns.
func (r *Registry) probeAll(ctx context.Context, sweep []agents.Agent) ([]Availability, []bool, error) {
	ch := make(chan indexedResult, len(sweep))
	for i, ag := range sweep {
		go func(idx int, ag agents.Agent) {
			ch <- probeAgent(ctx, idx, ag)
		}(i, ag)
	}

	slots := make([]Availability, len(sweep))
	valid := make([]bool, len(sweep))
	var versionChecks sync.WaitGroup
	defer versionChecks.Wait()
	var probeErr error
	for range sweep {
		select {
		case res := <-ch:
			if res.err != nil {
				probeErr = res.err
				r.logger.Warn("discovery: detect failed for agent",
					zap.String("agent", sweep[res.index].ID()),
					zap.Error(res.err),
				)
				continue
			}
			slots[res.index] = res.avail
			valid[res.index] = true
			versionChecks.Add(1)
			go func(index int) {
				defer versionChecks.Done()
				r.ApplyHostCLI(ctx, r.registry.Get, slots[index:index+1])
			}(res.index)
		case <-ctx.Done():
			r.logger.Warn("discovery: detectAll timed out, returning partial results")
			return slots, valid, probeErr
		}
	}
	return slots, valid, probeErr
}
