package kubernetes

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/gitcheckout"
	"github.com/stretchr/testify/require"
)

func TestWorkerBootstrapAppliesDurableStateUmask(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires POSIX umask semantics")
	}
	root := t.TempDir()
	workerDir, authDir := filepath.Join(root, "worker"), filepath.Join(root, "auth")
	require.NoError(t, os.Mkdir(workerDir, 0o700))
	require.NoError(t, os.Mkdir(authDir, 0o700))
	for _, marker := range []string{"start", "prepared"} {
		require.NoError(t, os.WriteFile(filepath.Join(workerDir, marker), nil, 0o600))
	}
	require.NoError(t, os.WriteFile(filepath.Join(workerDir, "runtime.env"), nil, 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(authDir, "auth.env"),
		[]byte("AGENTCTL_DURABLE_STATE_ROOT=/var/lib/kandev/sessions\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(workerDir, "agentctl"), []byte("#!/bin/sh\numask\n"), 0o700))

	command := strings.NewReplacer("/opt/kandev", workerDir, "/run/kandev", authDir).Replace(WorkerBootstrapCommand())
	output, err := exec.CommandContext(t.Context(), "sh", "-c", command).CombinedOutput()

	require.NoError(t, err, "%s", output)
	require.Equal(t, "0077", strings.TrimSpace(string(output)))
}

func TestSelectedCheckoutSharedWorkerRestartsWithControlNonce(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires Linux shell semantics")
	}
	root := t.TempDir()
	workerDir, authDir := filepath.Join(root, "worker"), filepath.Join(root, "auth")
	require.NoError(t, os.Mkdir(workerDir, 0o700))
	require.NoError(t, os.Mkdir(authDir, 0o700))
	for _, marker := range []string{"start", "prepared"} {
		require.NoError(t, os.WriteFile(filepath.Join(workerDir, marker), nil, 0o600))
	}
	runtimeEnv := gitcheckout.SelectedPullRequestMarker + "=1\n" + SharedControlEnvironmentKey + "=1\n"
	require.NoError(t, os.WriteFile(filepath.Join(workerDir, "runtime.env"), []byte(runtimeEnv), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(authDir, "auth.env"), []byte("AGENTCTL_BOOTSTRAP_NONCE=control-nonce\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(workerDir, "agentctl"), []byte("#!/bin/sh\nprintf '%s/%s' \"${AGENTCTL_BOOTSTRAP_NONCE:-}\" \"${GH_TOKEN:-scrubbed}\"\n"), 0o700))
	command := strings.NewReplacer("/opt/kandev", workerDir, "/run/kandev", authDir).Replace(WorkerBootstrapCommand())
	for range 2 {
		child := exec.CommandContext(t.Context(), "sh", "-c", command)
		child.Env = append(os.Environ(), "GH_TOKEN=credential")
		output, err := child.CombinedOutput()
		require.NoError(t, err, "%s", output)
		require.Equal(t, "control-nonce/scrubbed", string(output))
	}
}
