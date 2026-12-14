package kubernetes

import "github.com/kdlbs/kandev/apps/backend/internal/gitcheckout"

const SharedControlEnvironmentKey = "KANDEV_KUBERNETES_SHARED_CONTROL"
const AuthVolumeWaitMarkerPath = "/run/kandev/.auth-volume-waiting"

// WorkerBootstrapCommand waits for Kandev to install and prepare the worker
// runtime. The auth volume is memory-backed, so a node restart empties it while
// the Pod, its disk-backed runtime volume, and the workspace claim survive. Wait
// for Kandev to re-create the credential file instead of crash-looping.
func WorkerBootstrapCommand() string {
	return `set -eu
while [ ! -f /opt/kandev/start ]; do sleep 1; done
if [ ! -f /run/kandev/auth.env ]; then
  echo 'kandev: waiting for auth volume recovery' >&2
  : > ` + AuthVolumeWaitMarkerPath + `
  trap 'rm -f ` + AuthVolumeWaitMarkerPath + `' EXIT
  while [ ! -f /run/kandev/auth.env ]; do sleep 0.1; done
  rm -f ` + AuthVolumeWaitMarkerPath + `
  trap - EXIT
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

// legacyWorkerBootstrapCommand remains accepted for warm-pool templates that
// still contain the previous inline command. Those workers need replacement to
// gain the auth-wait marker used for in-place recovery.
func legacyWorkerBootstrapCommand() string {
	return `set -eu
while [ ! -f /opt/kandev/start ]; do sleep 1; done
set -a
. /opt/kandev/runtime.env
. /run/kandev/auth.env
set +a
[ -f /opt/kandev/prepared ] || { echo 'kubernetes preparation marker is missing' >&2; exit 70; }
if [ "${` + gitcheckout.SelectedPullRequestMarker + `:-}" = "1" ]; then
  ` + gitcheckout.SelectedPullRequestCredentialScrubCommands + `
  [ "${` + SharedControlEnvironmentKey + `:-}" = "1" ] || rm -f /run/kandev/auth.env 2>/dev/null || true
fi
exec /opt/kandev/agentctl`
}
