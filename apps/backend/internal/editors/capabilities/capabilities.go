// Package capabilities resolves editor support from a task session's executor.
package capabilities

import (
	"encoding/json"

	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/task/models"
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
// embedded editor only when the provider's manifest declares the
// embedded_editor capability and the launched environment kept it. That
// effective capability set is recorded on the session's running executor
// record at launch, so a missing record or capability fails closed.
func SupportsEmbeddedVscodeForSession(executorType models.ExecutorType, hostOS string, running *models.ExecutorRunning) bool {
	if executorType == models.ExecutorTypePluginRemote {
		return pluginRunningDeclaresEmbeddedEditor(running)
	}
	return SupportsEmbeddedVscode(executorType, hostOS)
}

func pluginRunningDeclaresEmbeddedEditor(running *models.ExecutorRunning) bool {
	if running == nil || running.Runtime != agentruntime.RuntimePluginRemote {
		return false
	}
	raw, ok := running.Metadata[pluginExecutorMetadataKey]
	if !ok {
		return false
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return false
	}
	var inventory struct {
		Capabilities models.ExecutorProviderCapabilities `json:"capabilities"`
	}
	if err := json.Unmarshal(encoded, &inventory); err != nil {
		return false
	}
	return inventory.Capabilities.EmbeddedEditor
}
