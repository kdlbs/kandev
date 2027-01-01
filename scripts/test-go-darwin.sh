#!/usr/bin/env bash
set -euo pipefail
if (($# == 0)); then
  echo "usage: test-go-darwin.sh <command> [args...]" >&2
  exit 64
fi
if [[ $(uname -s) != Darwin ]]; then
  exec "$@"
fi
scratch=$(mktemp -d /private/tmp/kgt.XXXXXXXX)
scratch=$(cd "$scratch" && pwd -P)
chmod 700 "$scratch"
child_pid=
cleanup() {
  local status=$?
  trap - EXIT INT TERM HUP
  if [[ -n "$child_pid" ]]; then
    kill -TERM -- "-$child_pid" 2>/dev/null || true
    for _ in {1..50}; do
      kill -0 -- "-$child_pid" 2>/dev/null || break
      sleep 0.1
    done
    if kill -0 -- "-$child_pid" 2>/dev/null; then
      kill -KILL -- "-$child_pid" 2>/dev/null || true
      for _ in {1..20}; do
        kill -0 -- "-$child_pid" 2>/dev/null || break
        sleep 0.1
      done
    fi
    wait "$child_pid" 2>/dev/null || true
    if kill -0 -- "-$child_pid" 2>/dev/null; then
      echo "owned test process group still active; retaining $scratch" >&2
      exit 125
    fi
  fi
  # Tests can leave read-only directories. Cleanup never replaces their status.
  chmod -R u+rwX "$scratch" 2>/dev/null || true
  rm -rf -- "$scratch" || echo "could not remove $scratch" >&2
  exit "$status"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
trap 'exit 129' HUP
# Ambient Kandev runtime settings are removed. Settings that opt into a test or
# its diagnostics are the caller's request and survive.
for name in $(compgen -e); do
  case "$name" in
    KANDEV_TEST_*|KANDEV_E2E_*|KANDEV_QUALIFY_*|KANDEV_SSO_*|KANDEV_RUN_SSO_*) ;;
    KANDEV_RETENTION_*|KANDEV_USAGE_BENCH_*|KANDEV_REMOTE_CONTINUITY_*) ;;
    KANDEV_COPILOT_NATIVE_*|KANDEV_DESKTOP_SMOKE*|KANDEV_PERMISSION_MODE_E2E*) ;;
    KANDEV_*_CONFORMANCE_*|KANDEV_CODEX_APP_SERVER_E2E|KANDEV_PROXY_QUALIFY) ;;
    KANDEV_DEBUG_AGENT_MESSAGES|KANDEV_DEBUG_LOG_DIR|KANDEV_RECORD_ACP_COMPATIBILITY) ;;
    KANDEV_SEARCH_SCALE|KANDEV_CLEANUP_BENCH_GIB|KANDEV_TURN_CHECKPOINT_BENCHMARK) ;;
    KANDEV_SIDEBAR_MEMORY_MATRIX|KANDEV_DURABLE_STATE_QUALIFY|KANDEV_LARGE_UPGRADE_DIR) ;;
    KANDEV_CANDIDATE_BIN|KANDEV_RELEASE_BIN|KANDEV_RELEASE_SHA256) ;;
    KANDEV_*_REAL_E2E|KANDEV_CURSOR_*|KANDEV_AGENTCTL_*_BINARY|KANDEV_ACP_PREVIEW_*) ;;
    KANDEV_DOCKER_STORAGE_CANARY_IMAGE|KANDEV_DESKTOP_NATIVE_NOTIFICATIONS) ;;
    KANDEV_SSH_TEST_RESTART_ROOT) ;;
    KANDEV_*|npm_config_*) unset "$name" ;;
  esac
done
export TMPDIR="$scratch"
set -m
"$@" &
child_pid=$!
set +m
wait "$child_pid"
