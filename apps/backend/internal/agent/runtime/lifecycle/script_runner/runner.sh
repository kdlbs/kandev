# args: state-dir limit-seconds command...
state=$1 limit=$2
shift 2
script_dir=${0%/*}
[ "$script_dir" = "$0" ] && script_dir=.
. "$script_dir/common.sh" || exit 125
command_umask=$(umask)
umask 077
mkdir "$state" || exit 125
finish() {
  trap '' TERM HUP INT
  if [ -n "$own_group" ] && stop_group "$pid"; then : >"$state/stopped"; fi
  exit "$1"
}
runner_method=
own_group=
cancelled=
trap 'cancelled=1' TERM HUP INT
exec 3<&0
umask "$command_umask"
if command -v setsid >/dev/null 2>&1; then
  runner_method=setsid
elif command -v perl >/dev/null 2>&1; then
  runner_method=perl
else
  set -m 2>/dev/null
  sleep 30 &
  probe_pid=$!
  probe_group=$(group_of "$probe_pid")
  if [ "$probe_group" = "$probe_pid" ]; then
    kill -s TERM "$probe_pid" 2>/dev/null
    wait "$probe_pid" 2>/dev/null || :
  else
    kill -s KILL "$probe_pid" 2>/dev/null
    wait "$probe_pid" 2>/dev/null || :
    : >"$state/stopped"
    printf '%s\n' 'runner requires setsid, perl, or a shell with job control' >&2
    exit 125
  fi
fi
umask 077
if ! command -v mkfifo >/dev/null 2>&1 || ! mkfifo "$state/start"; then
  : >"$state/stopped"
  printf '%s\n' 'runner could not create the process start gate' >&2
  exit 125
fi
start_script='IFS= read -r _ < "$1"; umask "$2"; shift 2; exec "$@"'
if [ "$runner_method" = setsid ]; then
  setsid /bin/sh -c "$start_script" kandev-script-start "$state/start" "$command_umask" "$@" <&3 3<&- &
elif [ "$runner_method" = perl ]; then
  perl -e 'use POSIX; setsid() > 0 or exit 125; exec { $ARGV[0] } @ARGV; exit 127' \
    /bin/sh -c "$start_script" kandev-script-start "$state/start" "$command_umask" "$@" <&3 3<&- &
else
  (
    IFS= read -r _ <"$state/start"
    umask "$command_umask"
    exec "$@"
  ) <&3 3<&- &
fi
pid=$!
tries=0
while :; do
  if [ "$(group_of "$pid")" = "$pid" ]; then
    own_group=1
    break
  fi
  if ! running "$pid"; then break; fi
  [ "$tries" -lt 50 ] || break
  tries=$((tries + 1))
  sleep 0.1
done
if [ -z "$own_group" ]; then
  kill -s KILL "$pid" 2>/dev/null
  wait "$pid" 2>/dev/null || :
  rm -f "$state/start"
  : >"$state/stopped"
  printf '%s\n' 'runner could not verify a private process group' >&2
  exit 125
fi
exec 3<&-
printf '%s\n%s\n' "$pid" "$(identity "$pid")" >"$state/process" || finish 125
printf 'start\n' >"$state/start" || finish 125
rm -f "$state/start"
deadline=$(($(date +%s) + limit))
while running "$pid"; do
  [ -z "$cancelled" ] || finish 143
  if [ "$(date +%s)" -ge "$deadline" ]; then
    : >"$state/timeout"
    finish 124
  fi
  sleep 0.2
done
[ -z "$cancelled" ] || finish 143
wait "$pid"
code=$?
[ "$code" -eq 0 ] || finish "$code"
rm -rf "${state:?}"
exit 0
