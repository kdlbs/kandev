package kubernetes

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/gitcheckout"
	"github.com/stretchr/testify/require"
)

func TestWorkerBootstrapWaitsForRecoveredAuthVolume(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires Linux shell semantics")
	}
	root := t.TempDir()
	workerDir, authDir := filepath.Join(root, "worker"), filepath.Join(root, "auth")
	require.NoError(t, os.Mkdir(workerDir, 0o700))
	require.NoError(t, os.Mkdir(authDir, 0o700))
	// The disk-backed runtime volume and its markers survive a node restart.
	for _, marker := range []string{"start", "prepared"} {
		require.NoError(t, os.WriteFile(filepath.Join(workerDir, marker), nil, 0o600))
	}
	require.NoError(t, os.WriteFile(filepath.Join(workerDir, "runtime.env"), nil, 0o600))
	// The memory-backed auth volume is empty until Kandev re-creates the file.
	started := filepath.Join(workerDir, "agentctl-started")
	agentctl := "#!/bin/sh\nprintf '%s' \"${AGENTCTL_BOOTSTRAP_NONCE:-}\" > '" + started + "'\n"
	require.NoError(t, os.WriteFile(filepath.Join(workerDir, "agentctl"), []byte(agentctl), 0o700))

	command := strings.NewReplacer("/opt/kandev", workerDir, "/run/kandev", authDir).Replace(WorkerBootstrapCommand())
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	child := exec.CommandContext(ctx, "sh", "-c", command)
	require.NoError(t, child.Start())
	t.Cleanup(func() { _ = child.Process.Kill() })
	exited := make(chan error, 1)
	go func() { exited <- child.Wait() }()

	select {
	case err := <-exited:
		t.Fatalf("entrypoint exited before the auth volume was recovered: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	_, err := os.Stat(filepath.Join(authDir, ".auth-volume-waiting"))
	require.NoError(t, err, "waiting worker must publish recovery evidence")
	_, err = os.Stat(started)
	require.True(t, os.IsNotExist(err), "agentctl must not start before the auth volume is recovered")

	require.NoError(t, os.WriteFile(filepath.Join(authDir, "auth.env"), []byte("AGENTCTL_BOOTSTRAP_NONCE=recovered-nonce\n"), 0o600))
	select {
	case waitErr := <-exited:
		require.NoError(t, waitErr)
	case <-ctx.Done():
		t.Fatal("entrypoint did not start agentctl after the auth volume was recovered")
	}
	output, err := os.ReadFile(started)
	require.NoError(t, err)
	require.Equal(t, "recovered-nonce", string(output))
	_, err = os.Stat(filepath.Join(authDir, ".auth-volume-waiting"))
	require.True(t, os.IsNotExist(err), "worker must remove recovery evidence before starting agentctl")
}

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
