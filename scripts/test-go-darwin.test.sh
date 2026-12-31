#!/usr/bin/env bash
set -euo pipefail
repo=$(cd "$(dirname "$0")/.." && pwd -P)
wrapper="$repo/scripts/test-go-darwin.sh"
root=$(mktemp -d "${TMPDIR:-/tmp}/kandev-wrapper-test.XXXXXX")
trap 'rm -rf "$root"' EXIT
# Bash 3.2 does not apply errexit to a failed [[ ]] or a negated command.
fail() {
  echo "wrapper check failed at line ${BASH_LINENO[0]}: $*" >&2
  exit 1
}
record="$root/record"
mode_record="$root/mode"
cat >"$root/child" <<'CHILD'
#!/usr/bin/env bash
printf '%s\n' "$TMPDIR" "$#" "$@" "${KANDEV_POISON-unset}" "${npm_config_poison-unset}" "${KANDEV_MULTILINE-unset}" >"$RECORD"
if [[ $(uname -s) == Darwin ]]; then
  stat -f '%Lp' "$TMPDIR" >"$MODE_RECORD"
fi
exit "${CHILD_STATUS:-0}"
CHILD
chmod +x "$root/child"
export RECORD="$record" MODE_RECORD="$mode_record" KANDEV_POISON=bad npm_config_poison=bad
export $'KANDEV_MULTILINE=foo\nBAR=bad'
if [[ $(uname -s) == Darwin ]]; then
  "$wrapper" "$root/child" 'arg with spaces' ''
  short=$(sed -n '1p' "$record")
  [[ "$short" == /private/tmp/* && ${#short} -lt 40 ]] || fail 'assertion'
  [[ $(cat "$mode_record") == 700 ]] || fail 'assertion'
  [[ ! -e "$short" ]] || fail 'assertion'
else
  "$wrapper" "$root/child" 'arg with spaces' ''
  [[ $(sed -n '1p' "$record") == "${TMPDIR-}" ]] || fail 'assertion'
fi
[[ $(sed -n '2p' "$record") == 2 ]] || fail 'assertion'
[[ $(sed -n '3p' "$record") == 'arg with spaces' && -z $(sed -n '4p' "$record") ]] || fail 'assertion'
if [[ $(uname -s) == Darwin ]]; then
  [[ $(sed -n '5p' "$record") == unset && $(sed -n '6p' "$record") == unset && $(sed -n '7p' "$record") == unset ]] || fail 'assertion'
fi
set +e
CHILD_STATUS=23 "$wrapper" "$root/child" fail >/dev/null
status=$?
set -e
[[ $status == 23 ]] || fail 'assertion'
set +e
"$wrapper" >/dev/null 2>&1
status=$?
set -e
[[ $status == 64 ]] || fail 'assertion'
# Opt-in test settings survive; ambient runtime settings do not.
if [[ $(uname -s) == Darwin ]]; then
  kept=(KANDEV_TEST_POSTGRES_DSN KANDEV_E2E_CONTAINERS KANDEV_DEBUG_AGENT_MESSAGES KANDEV_DEBUG_LOG_DIR KANDEV_SEARCH_SCALE KANDEV_PI_MCP_CONFORMANCE_BIN
    KANDEV_OPENCODE_REAL_E2E KANDEV_CURSOR_NATIVE_MCP_SMOKE KANDEV_CURSOR_AGENT_BIN
    KANDEV_DOCKER_STORAGE_CANARY_IMAGE KANDEV_AGENTCTL_LINUX_AMD64_BINARY KANDEV_ACP_PREVIEW_PEER
    KANDEV_DESKTOP_NATIVE_NOTIFICATIONS KANDEV_SSH_TEST_RESTART_ROOT)
  removed=(KANDEV_HOME_DIR KANDEV_TASK_ID KANDEV_DEBUG_PPROF_ENABLED KANDEV_FEATURES_OFFICE npm_config_prefix)
  assignments=()
  for name in "${kept[@]}" "${removed[@]}"; do assignments+=("$name=set"); done
  env "${assignments[@]}" "$wrapper" env >"$root/env"
  for name in "${kept[@]}"; do grep -qx "$name=set" "$root/env" || fail "$name was removed"; done
  for name in "${removed[@]}"; do
    if grep -q "^$name=" "$root/env"; then fail "$name leaked"; fi
  done
  # A read-only leftover neither blocks cleanup nor replaces the child status.
  cat >"$root/readonly" <<'READONLY'
#!/usr/bin/env bash
mkdir "$TMPDIR/locked"
touch "$TMPDIR/locked/file"
chmod 500 "$TMPDIR/locked"
printf '%s' "$TMPDIR" >"$MARKER"
exit "$CHILD_STATUS"
READONLY
  chmod +x "$root/readonly"
  for expected in 0 23; do
    status=0
    MARKER="$root/locked-marker" CHILD_STATUS=$expected "$wrapper" "$root/readonly" || status=$?
    [[ $status == "$expected" ]] || fail "status $status, want $expected"
    leftover=$(cat "$root/locked-marker")
    [[ ! -e "$leftover" ]] || fail "$leftover was not removed"
  done
fi
# Exercise non-Darwin dispatch with a fake uname while retaining the real child.
mkdir "$root/fakebin"
printf '#!/bin/sh\necho Linux\n' >"$root/fakebin/uname"
chmod +x "$root/fakebin/uname"
PATH="$root/fakebin:$PATH" "$wrapper" "$root/child" passthrough
[[ $(sed -n '3p' "$record") == passthrough ]] || fail 'assertion'
# Cancellation: the owned descendant ignores TERM and records the TMPDIR state.
if [[ $(uname -s) == Darwin ]]; then
cat >"$root/slow" <<'SLOW'
#!/usr/bin/env bash
trap '' TERM
sleep 30 &
echo "$TMPDIR $!" >"$MARKER"
wait
SLOW
chmod +x "$root/slow"
export MARKER="$root/marker"
"$wrapper" "$root/slow" & wrapper_pid=$!
for _ in {1..100}; do [[ -s "$MARKER" ]] && break; sleep .02; done
read -r owned_tmp descendant <"$MARKER"
[[ -d "$owned_tmp" && $(stat -f '%Lp' "$owned_tmp") == 700 ]] || fail 'assertion'
kill -TERM "$wrapper_pid"
set +e
wait "$wrapper_pid"
status=$?
set -e
[[ $status == 143 ]] || fail 'assertion'
[[ ! -e "$owned_tmp" ]] || fail 'assertion'
for _ in {1..100}; do kill -0 "$descendant" 2>/dev/null || break; sleep .02; done
if kill -0 "$descendant" 2>/dev/null; then fail "descendant $descendant survived cancellation"; fi
fi
printf 'wrapper checks passed on %s\n' "$(uname -s)"
