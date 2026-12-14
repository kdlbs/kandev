package lifecycle

import (
	"go.uber.org/zap"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/managedruntime"
	agentctltypes "github.com/kdlbs/kandev/apps/backend/internal/agentctl/types"
	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	commonopencodeplugin "github.com/kdlbs/kandev/apps/backend/internal/common/opencodeplugin"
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

// openCodePluginRuntimeVersion returns the version of the command that will own
// the process. A native command requires observed binary evidence. Managed
// commands, including a native selection that runs the managed package on a
// remote executor, use the selected managed version.
func openCodePluginRuntimeVersion(options agents.CommandOptions) string {
	if options.ManagedRuntimeSource == managedruntime.OpenCodeSourceNative && options.PreferNativeBinary {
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
	if reason == commonopencodeplugin.ReasonRuntimeFamilyIneligible ||
		reason == commonopencodeplugin.ReasonRuntimeSourceIneligible {
		log.Info("opencode integration plugin unavailable", fields...)
		return
	}
	log.Warn("opencode integration plugin unavailable", fields...)
}
