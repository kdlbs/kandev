package kubernetes

import "github.com/kandev/kandev/internal/gitcheckout"

const SharedControlEnvironmentKey = "KANDEV_KUBERNETES_SHARED_CONTROL"

// WorkerBootstrapCommand waits for Kandev to install and prepare the worker
// runtime. The auth volume is memory-backed, so a node restart empties it while
// the Pod, its disk-backed runtime volume, and the workspace claim survive. Wait
// for Kandev to re-create the credential file instead of crash-looping.
func WorkerBootstrapCommand() string {
	return `set -eu
while [ ! -f /opt/kandev/start ]; do sleep 1; done
if [ ! -f /run/kandev/auth.env ]; then
  echo 'kandev: waiting for auth volume recovery' >&2
  while [ ! -f /run/kandev/auth.env ]; do sleep 1; done
fi
set -a
. /opt/kandev/runtime.env
. /run/kandev/auth.env
set +a
[ -f /opt/kandev/prepared ] || { echo 'kubernetes preparation marker is missing' >&2; exit 70; }
if [ "${` + gitcheckout.SelectedPullRequestMarker + `:-}" = "1" ]; then
  ` + gitcheckout.SelectedPullRequestCredentialScrubCommands + `
  [ "${` + SharedControlEnvironmentKey + `:-}" = "1" ] || rm -f /run/kandev/auth.env 2>/dev/null || true
fi
if [ -n "${AGENTCTL_DURABLE_STATE_ROOT:-}" ]; then
  umask 077
fi
exec /opt/kandev/agentctl`
}
