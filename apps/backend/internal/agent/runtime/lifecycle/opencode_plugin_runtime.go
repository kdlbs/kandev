package lifecycle

import (
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/managedruntime"
	agentctltypes "github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/internal/common/logger"
	commonopencodeplugin "github.com/kandev/kandev/internal/common/opencodeplugin"
)

// openCodePluginRuntimeFor resolves the typed evidence an eligible launch needs.
// Unsupported families, sources, or versions return nil and a fixed diagnostic
// reason so no plugin files or listeners are prepared.
func openCodePluginRuntimeFor(
	agentConfig agents.Agent,
	options agents.CommandOptions,
	enabled bool,
) (*agentctltypes.OpenCodePluginRuntime, string) {
	if !enabled || agentConfig == nil || agentConfig.ID() != agents.OpenCodeACPAgentID {
		return nil, ""
	}
	if options.ManagedRuntimeFamily != managedruntime.OpenCodeFamilyV2 {
		return nil, commonopencodeplugin.ReasonRuntimeFamilyIneligible
	}
	if options.ManagedRuntimeSource != managedruntime.OpenCodeSourceManaged &&
		options.ManagedRuntimeSource != managedruntime.OpenCodeSourceNative {
		return nil, commonopencodeplugin.ReasonRuntimeSourceIneligible
	}
	version := openCodePluginRuntimeVersion(options)
	if version == "" {
		return nil, commonopencodeplugin.ReasonRuntimeVersionMissing
	}
	if !commonopencodeplugin.SupportsRuntimeVersion(version) {
		return nil, commonopencodeplugin.ReasonRuntimeVersionIneligible
	}
	return &agentctltypes.OpenCodePluginRuntime{
		Family:  string(options.ManagedRuntimeFamily),
		Source:  string(options.ManagedRuntimeSource),
		Version: version,
	}, ""
}

// openCodePluginRuntimeVersion returns the exact version that will own the
// process. Native launches require observed binary evidence and never use the
// command fallback or the managed selection.
func openCodePluginRuntimeVersion(options agents.CommandOptions) string {
	if options.ManagedRuntimeSource == managedruntime.OpenCodeSourceNative {
		return options.NativeRuntimeVersionEvidence
	}
	return options.ManagedRuntimeVersion
}

// logOpenCodePluginEligibility reports a skipped launch without exposing an
// unparsed version string.
func logOpenCodePluginEligibility(
	log *logger.Logger,
	reason string,
	options agents.CommandOptions,
) {
	if log == nil || reason == "" {
		return
	}
	fields := []zap.Field{zap.String("reason", reason)}
	if version := openCodePluginRuntimeVersion(options); version != "" {
		if _, err := commonopencodeplugin.ParseRuntimeVersion(version); err == nil {
			fields = append(fields, zap.String("version", version))
		}
	}
	log.Warn("opencode integration plugin unavailable", fields...)
}
