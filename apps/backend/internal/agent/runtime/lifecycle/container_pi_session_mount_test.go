package lifecycle

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
)

// TestLocalDockerPiSessionMountCarriesSeededFiles is the regression guard for
// the Local Docker launch defect: Pi used to declare a session-dir template but
// no container target, so the seeded auth.json and selected pi.config files
// were never reachable through the session bind mount.
func TestLocalDockerPiSessionMountCarriesSeededFiles(t *testing.T) {
	hostHome := seedTestHostHome(t)
	files := map[string]string{
		"auth.json":     `{"anthropic":{"type":"oauth"}}`,
		"settings.json": `{"theme":"dark"}`,
		"models.json":   `{"providers":{"custom":{"apiKey":"env:CUSTOM_KEY"}}}`,
	}
	for name, body := range files {
		writeFile(t, hostHome, ".pi/agent/"+name, []byte(body))
	}

	kandevHome := t.TempDir()
	const instanceID = "0123456789abcdef"
	instanceRoot := InstanceSessionRoot(kandevHome, instanceID)

	require.NoError(t, seedAgentSessionDir(
		context.Background(), agents.NewPiACP(), instanceRoot,
		newSeederTestLogger(t), []string{"pi.config"}, authFileMethodsForAgent(agents.NewPiACP()), nil,
	))

	source, target, err := localContainerHostFiles{
		commandBuilder: NewCommandBuilder(),
		kandevHomeDir:  kandevHome,
	}.SessionDir(agents.NewPiACP(), instanceID)
	require.NoError(t, err)
	require.Equal(t, "/root/.pi", target,
		"Pi must declare a container session target or its seeded files are dropped")
	require.NotEmpty(t, source, "the session mount source must be the seeded per-instance dir")

	for name, body := range files {
		full := filepath.Join(source, "agent", name)
		data, err := os.ReadFile(full)
		require.NoError(t, err, "%s missing from the mounted session dir", name)
		require.Equal(t, body, string(data), "%s content differs", name)
		info, err := os.Stat(full)
		require.NoError(t, err)
		require.Equal(t, os.FileMode(0o600), info.Mode().Perm(), "%s must be owner-only", name)
	}
}
