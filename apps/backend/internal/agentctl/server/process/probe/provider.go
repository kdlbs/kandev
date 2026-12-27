package probe

import (
	"strings"
	"time"
)

// ProviderWorkloadEnvKey identifies provider descendants independently of the
// task workspace. It is an activity marker and grants no tool authority.
const ProviderWorkloadEnvKey = "KANDEV_PROVIDER_WORKLOAD_ID"

type providerEnvironmentReader interface {
	StartTimeDatum(int) (int64, error)
	HasProviderWorkloadID(int, string) (bool, error)
}

type providerProbeReader struct {
	processTableReader
	providerEnvironmentReader
}

func (r providerProbeReader) HasSessionID(pid int, id string) (bool, error) {
	return r.HasProviderWorkloadID(pid, id)
}

// ProbeProviderBackgroundWorkloads preserves descendant and orphan checks while
// excluding workspace processes that share only the task session ID. Platforms
// without complete provider environment evidence cannot authorize replacement.
func ProbeProviderBackgroundWorkloads(agentPID int, turnStart time.Time, owner string) (Result, error) {
	return probeProviderWithReader(platformProcessTableReader(), agentPID, turnStart, owner)
}

func probeProviderWithReader(reader processTableReader, agentPID int, turnStart time.Time, owner string) (Result, error) {
	env, ok := reader.(providerEnvironmentReader)
	if !ok || owner == "" || turnStart.IsZero() {
		return ResultUnknown, nil
	}
	// Fail closed if this host cannot read the marker, even when the
	// process tree has no remaining descendants.
	if marked, err := env.HasProviderWorkloadID(agentPID, owner); err != nil || !marked {
		return ResultUnknown, err
	}
	return probeWorkloads(providerProbeReader{processTableReader: reader, providerEnvironmentReader: env}, agentPID, turnStart, owner, providerWorkloadMatches, nil)
}

func providerWorkloadMatches(p processInfo, turnStart time.Time) bool {
	// Linux truncates codex-code-mode-host to 15 bytes in comm. Its cells can
	// outlive their turn, so a newer turn cannot establish that the host is idle.
	return p.Name == "codex-code-mode" || strings.HasPrefix(strings.ToLower(p.Name), "codex-code-mode-") || startedDuringTurn(p, turnStart)
}
