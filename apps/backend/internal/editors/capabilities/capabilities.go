// Package capabilities resolves editor support from a task session's executor.
package capabilities

import (
	"encoding/json"

	"github.com/kdlbs/kandev/apps/backend/internal/agentruntime"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

// pluginExecutorMetadataKey is the executor_running metadata key under which
// the plugin executor inventory (including the launch-time capabilities) is
// stored. It mirrors lifecycle.MetadataKeyPluginExecutor.
const pluginExecutorMetadataKey = "plugin_executor"

const (
	hostOSLinux  = "linux"
	hostOSDarwin = "darwin"
)

// SupportsEmbeddedVscode reports whether the executor can run Kandev's
// code-server-based embedded editor. Unknown and test-only executors fail
// closed so callers never advertise an unsupported launch path.
func SupportsEmbeddedVscode(executorType models.ExecutorType, hostOS string) bool {
	switch executorType {
	case models.ExecutorTypeLocal, models.ExecutorTypeWorktree:
		return hostOS == hostOSLinux || hostOS == hostOSDarwin
	case models.ExecutorTypeLocalDocker, models.ExecutorTypeRemoteDocker,
		models.ExecutorTypeSprites, models.ExecutorTypeSSH, models.ExecutorTypeKubernetes:
		return true
	default:
		return false
	}
}

// SupportsEmbeddedVscodeForSession extends SupportsEmbeddedVscode with
// per-session facts. Plugin executors have no static answer: they support the
// embedded editor only after resource negotiation records the effective
// capability set on the session's running executor record.
func SupportsEmbeddedVscodeForSession(executorType models.ExecutorType, hostOS string, running *models.ExecutorRunning) bool {
	if executorType == models.ExecutorTypePluginRemote {
		return pluginRunningDeclaresEmbeddedEditor(running)
	}
	return SupportsEmbeddedVscode(executorType, hostOS)
}

// SupportsPluginRemoteEmbeddedVscode reports whether a plugin runtime's
// negotiated inventory allows code-server to run.
func SupportsPluginRemoteEmbeddedVscode(runtime agentruntime.Runtime, metadata map[string]interface{}) bool {
	if runtime != agentruntime.RuntimePluginRemote {
		return false
	}
	raw, ok := metadata[pluginExecutorMetadataKey]
	if !ok {
		return false
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return false
	}
	var inventory struct {
		Phase        string                              `json:"phase"`
		Capabilities models.ExecutorProviderCapabilities `json:"capabilities"`
	}
	if err := json.Unmarshal(encoded, &inventory); err != nil {
		return false
	}
	return pluginExecutorPhaseHasEffectiveCapabilities(inventory.Phase) && inventory.Capabilities.EmbeddedEditor
}

func pluginRunningDeclaresEmbeddedEditor(running *models.ExecutorRunning) bool {
	return running != nil && SupportsPluginRemoteEmbeddedVscode(running.Runtime, running.Metadata)
}

func pluginExecutorPhaseHasEffectiveCapabilities(phase string) bool {
	switch phase {
	case "artifact_staging", "bootstrapping", "provisioned", "ready":
		return true
	default:
		return false
	}
}
