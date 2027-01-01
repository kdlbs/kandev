# args: state-dir. Exits 0 only when the recorded group has stopped.
state=$1
script_dir=${0%/*}
[ "$script_dir" = "$0" ] && script_dir=.
. "$script_dir/common.sh" || exit 3
if [ ! -e "$state/stopped" ]; then
  { IFS= read -r pid; IFS= read -r started; } <"$state/process" 2>/dev/null || exit 3
  case $pid in ''|0|1|*[!0-9]*) exit 3 ;; esac
  now=$(identity "$pid")
  if [ -z "$now" ] || [ "$now" = "$started" ]; then
    stop_group "$pid" || exit 3
  fi
fi
[ ! -e "$state/timeout" ] || echo kandev-script-timeout
rm -rf "${state:?}"
exit 0
