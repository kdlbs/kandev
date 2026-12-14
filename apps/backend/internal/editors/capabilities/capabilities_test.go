package capabilities

import (
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/agentruntime"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

func TestSupportsEmbeddedVscode(t *testing.T) {
	tests := []struct {
		name         string
		executorType models.ExecutorType
		hostOS       string
		want         bool
	}{
		{name: "local linux", executorType: models.ExecutorTypeLocal, hostOS: "linux", want: true},
		{name: "local macOS", executorType: models.ExecutorTypeLocal, hostOS: "darwin", want: true},
		{name: "local windows", executorType: models.ExecutorTypeLocal, hostOS: "windows", want: false},
		{name: "local unknown host", executorType: models.ExecutorTypeLocal, hostOS: "freebsd", want: false},
		{name: "worktree linux", executorType: models.ExecutorTypeWorktree, hostOS: "linux", want: true},
		{name: "worktree macOS", executorType: models.ExecutorTypeWorktree, hostOS: "darwin", want: true},
		{name: "worktree windows", executorType: models.ExecutorTypeWorktree, hostOS: "windows", want: false},
		{name: "worktree unknown host", executorType: models.ExecutorTypeWorktree, hostOS: "freebsd", want: false},
		{name: "local Docker on Windows host", executorType: models.ExecutorTypeLocalDocker, hostOS: "windows", want: true},
		{name: "remote Docker", executorType: models.ExecutorTypeRemoteDocker, hostOS: "windows", want: true},
		{name: "Sprites", executorType: models.ExecutorTypeSprites, hostOS: "windows", want: true},
		{name: "SSH", executorType: models.ExecutorTypeSSH, hostOS: "windows", want: true},
		{name: "Kubernetes", executorType: models.ExecutorTypeKubernetes, hostOS: "windows", want: true},
		{name: "mock remote fails closed", executorType: models.ExecutorTypeMockRemote, hostOS: "linux", want: false},
		{name: "plugin remote fails closed without session facts", executorType: models.ExecutorTypePluginRemote, hostOS: "linux", want: false},
		{name: "unknown executor fails closed", executorType: models.ExecutorType("future"), hostOS: "linux", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := SupportsEmbeddedVscode(tt.executorType, tt.hostOS); got != tt.want {
				t.Errorf("SupportsEmbeddedVscode(%q, %q) = %v, want %v", tt.executorType, tt.hostOS, got, tt.want)
			}
		})
	}
}

func pluginRunning(runtime agentruntime.Runtime, inventory any) *models.ExecutorRunning {
	return &models.ExecutorRunning{
		Runtime:  runtime,
		Metadata: map[string]interface{}{pluginExecutorMetadataKey: inventory},
	}
}

func TestSupportsEmbeddedVscodeForSession(t *testing.T) {
	withEditor := map[string]any{"phase": "ready", "capabilities": map[string]any{"embedded_editor": true}}
	withoutEditor := map[string]any{"phase": "provisioned", "capabilities": map[string]any{"embedded_editor": false, "terminal": true}}
	manifestOnly := map[string]any{"phase": "allocating", "capabilities": map[string]any{"embedded_editor": true}}
	missingPhase := map[string]any{"capabilities": map[string]any{"embedded_editor": true}}
	typed := struct {
		Phase        string                              `json:"phase"`
		Capabilities models.ExecutorProviderCapabilities `json:"capabilities"`
	}{Phase: "provisioned", Capabilities: models.ExecutorProviderCapabilities{EmbeddedEditor: true}}

	tests := []struct {
		name         string
		executorType models.ExecutorType
		running      *models.ExecutorRunning
		want         bool
	}{
		{name: "plugin with embedded_editor (decoded map)", executorType: models.ExecutorTypePluginRemote, running: pluginRunning(agentruntime.RuntimePluginRemote, withEditor), want: true},
		{name: "plugin with embedded_editor (typed inventory)", executorType: models.ExecutorTypePluginRemote, running: pluginRunning(agentruntime.RuntimePluginRemote, typed), want: true},
		{name: "plugin without embedded_editor", executorType: models.ExecutorTypePluginRemote, running: pluginRunning(agentruntime.RuntimePluginRemote, withoutEditor), want: false},
		{name: "manifest capability while allocating is not effective", executorType: models.ExecutorTypePluginRemote, running: pluginRunning(agentruntime.RuntimePluginRemote, manifestOnly), want: false},
		{name: "inventory without a negotiated phase fails closed", executorType: models.ExecutorTypePluginRemote, running: pluginRunning(agentruntime.RuntimePluginRemote, missingPhase), want: false},
		{name: "plugin without running record", executorType: models.ExecutorTypePluginRemote, running: nil, want: false},
		{name: "plugin record without inventory", executorType: models.ExecutorTypePluginRemote, running: &models.ExecutorRunning{Runtime: agentruntime.RuntimePluginRemote}, want: false},
		{name: "plugin record with malformed inventory", executorType: models.ExecutorTypePluginRemote, running: pluginRunning(agentruntime.RuntimePluginRemote, "oops"), want: false},
		{name: "plugin record from another runtime", executorType: models.ExecutorTypePluginRemote, running: pluginRunning(agentruntime.RuntimeDocker, withEditor), want: false},
		{name: "capability ignored for non-plugin executor", executorType: models.ExecutorTypeMockRemote, running: pluginRunning(agentruntime.RuntimePluginRemote, withEditor), want: false},
		{name: "Docker unchanged", executorType: models.ExecutorTypeLocalDocker, running: nil, want: true},
		{name: "Kubernetes unchanged", executorType: models.ExecutorTypeKubernetes, running: nil, want: true},
		{name: "unknown executor fails closed", executorType: models.ExecutorType("future"), running: nil, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := SupportsEmbeddedVscodeForSession(tt.executorType, "linux", tt.running); got != tt.want {
				t.Errorf("SupportsEmbeddedVscodeForSession() = %v, want %v", got, tt.want)
			}
		})
	}
}
