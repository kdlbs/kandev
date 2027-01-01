leader_state() {
  if [ -r /proc/self/stat ]; then
    { IFS= read -r line <"/proc/$1/stat"; } 2>/dev/null || return 1
    line=${line##*) }
    printf %s "${line%% *}"
  else
    ps -o stat= -p "$1" 2>/dev/null
  fi
}
running() {
  case $(leader_state "$1") in ''|Z*) return 1 ;; esac
}
group_of() {
  if [ -r /proc/self/stat ]; then
    { IFS= read -r line <"/proc/$1/stat"; } 2>/dev/null || return 1
    line=${line##*) }
    set -- $line
    printf %s "$3"
  else
    ps -o pgid= -p "$1" 2>/dev/null | tr -d ' '
  fi
}
members() {
  if [ -r /proc/self/stat ]; then
    for entry in /proc/[0-9]*/stat; do
      { IFS= read -r line <"$entry"; } 2>/dev/null || continue
      line=${line##*) }
      set -- "$1" $line
      [ "$4" = "$1" ] && [ "$2" != Z ] && return 0
    done
    return 1
  fi
  ps -axo pgid=,stat= | awk -v g="$1" '$1 == g && $2 !~ /^Z/ { f = 1 } END { exit !f }'
}
stop_group() {
  members "$1" || return 0
  kill -s TERM -- "-$1" 2>/dev/null
  tries=0
  while members "$1"; do
    tries=$((tries + 1))
    [ "$tries" -lt 10 ] || kill -s KILL -- "-$1" 2>/dev/null
    [ "$tries" -lt 50 ] || return 1
    sleep 0.2
  done
}
identity() {
  if [ -r /proc/self/stat ]; then
    { IFS= read -r line <"/proc/$1/stat"; } 2>/dev/null || return 1
    line=${line##*) }
    set -- $line
    printf %s "${20}"
  else
    ps -o lstart= -p "$1" 2>/dev/null
  fi
}
