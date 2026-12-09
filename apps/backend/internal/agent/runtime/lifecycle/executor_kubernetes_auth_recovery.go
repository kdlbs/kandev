package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"

	kubeexecutor "github.com/kandev/kandev/internal/agent/kubernetes"
)

// restoreKubernetesAuthVolume re-creates the memory-backed control credential
// the managed entrypoint sources before it starts agentctl. A node or container
// restart empties the tmpfs auth volume while the Pod, its disk-backed runtime
// volume, and the workspace claim survive, so reconnecting must re-create the
// credential instead of failing the session.
func (r *KubernetesExecutor) restoreKubernetesAuthVolume(
	ctx context.Context,
	runtime *kubernetesRuntimeClient,
	req *ExecutorCreateRequest,
	pod *corev1.Pod,
	container string,
) error {
	if req.BootstrapNonce == "" {
		return errors.New("kubernetes lifecycle: auth volume was re-created but the bootstrap nonce is unavailable")
	}
	if req.CheckpointRuntimeInventory != nil {
		if err := checkpointKubernetesRuntimeInventory(ctx, req, req.Metadata); err != nil {
			return err
		}
	}
	if err := r.restoreKubernetesRecoveryEnvironment(ctx, req); err != nil {
		return err
	}
	data, err := kubernetesSerializeEnvironment(kubernetesPodAuthEnvironment(req, req.BootstrapNonce))
	if err != nil {
		return err
	}
	if !executorOwnsAgentAuth(req) {
		if err := kubernetesEnsureHomeDirectory(ctx, runtime.streams, pod, container, kubernetesSessionHome(req)); err != nil {
			return fmt.Errorf("kubernetes lifecycle: restore auth home: %w", err)
		}
	}
	if err := kubernetesWriteFile(ctx, runtime.streams, pod, container, kubernetesAuthEnvPath, data, 0o600); err != nil {
		return fmt.Errorf("kubernetes lifecycle: restore auth volume: %w", err)
	}
	return nil
}

func kubernetesEnsureHomeDirectory(
	ctx context.Context,
	streams *kubeexecutor.StreamOperations,
	pod *corev1.Pod,
	container, home string,
) error {
	if !kubernetesSafeAbsolutePath(home) {
		return fmt.Errorf("unsafe Kubernetes home directory %q", home)
	}
	for _, component := range strings.Split(strings.TrimPrefix(home, "/"), "/") {
		if !kubernetesSafeComponent(component) {
			return fmt.Errorf("unsafe Kubernetes home directory %q", home)
		}
	}
	command := `set -efu
umask 077
directory=` + shellQuote(home) + `
current=
old_ifs=$IFS
IFS=/
set -- $directory
IFS=$old_ifs
for component in "$@"; do
  [ -n "$component" ] || continue
  current="$current/$component"
  [ ! -L "$current" ] || exit 73
  if [ -e "$current" ]; then
    [ -d "$current" ] || exit 73
  else
    mkdir -p "$current"
  fi
done
[ ! -L "$directory" ] || exit 73
[ -d "$directory" ] || exit 73
chmod 0700 "$directory"`
	// The Kubernetes exec subresource rejects requests that carry no stream,
	// so wire discard writers even though the output is ignored.
	return streams.Exec(ctx, kubeexecutor.ExecRequest{
		Namespace: pod.Namespace, Pod: pod.Name, PodUID: pod.UID, Container: container,
		Command: []string{"sh", "-c", command},
		Stdout:  io.Discard, Stderr: io.Discard,
	})
}

func (r *KubernetesExecutor) kubernetesWorkerWaitingForAuthVolume(
	ctx context.Context,
	runtime *kubernetesRuntimeClient,
	pod *corev1.Pod,
	container string,
) bool {
	probeCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	uploader := kubernetesPodFileUploader{streams: runtime.streams, pod: pod, container: container}
	_, err := uploader.ReadFile(probeCtx, kubeexecutor.AuthVolumeWaitMarkerPath)
	return err == nil
}
