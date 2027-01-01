#!/usr/bin/env bash
set -euo pipefail

repo_root="$(git rev-parse --show-toplevel)"
tmp_base="$(mktemp -d)"
trap 'rm -rf -- "$tmp_base"' EXIT
tmp_dir="$tmp_base/with space"
mkdir -p "$tmp_dir"

fail() {
  printf 'go-cache-reuse: %s\n' "$1" >&2
  exit 1
}

make_plan() (
  cd "$1"
  unset GOFLAGS
  make -s -n "$2"
)

has_trimpath() {
  case " $1 " in
    *" -trimpath "*) return 0 ;;
    *) return 1 ;;
  esac
}

root_build_plan="$(make_plan "$repo_root" build-backend)"
backend_build_plan="$(make_plan "$repo_root/apps/backend" build)"
has_trimpath "$root_build_plan" || fail "root backend build must delegate to trimmed Go build targets"
has_trimpath "$backend_build_plan" || fail "backend build targets must pass -trimpath explicitly"

cache_dir="$tmp_dir/cache"
source_dir_a="$tmp_dir/source-a"
source_dir_b="$tmp_dir/source-b"
mkdir -p "$cache_dir" "$source_dir_a" "$source_dir_b"

wrapper="$tmp_dir/recording-tool-wrapper"
wrapper_log="$tmp_dir/recording-tool-wrapper.log"
cat >"$wrapper" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
tool="$1"
shift
printf '%s\n' "${tool##*/}" >>"$TOOL_WRAPPER_LOG"
exec "$tool" "$@"
EOF
chmod +x "$wrapper"
export TOOL_WRAPPER_LOG="$wrapper_log"
# Keep inherited flags and append the probe wrapper as a quoted GOFLAGS token
# so both GOFLAGS parsing and nested -toolexec parsing preserve spaced paths.
caller_goflags="${GOFLAGS-}"
export GOFLAGS="${caller_goflags:+$caller_goflags }'-toolexec=\"$wrapper\"'"

write_fixture() {
  local source_dir="$1"
  cat >"$source_dir/go.mod" <<'EOF'
module example.com/cachefixture

go 1.24
EOF
  cat >"$source_dir/main.go" <<'EOF'
package main

func value() string { return "same" }

func main() { println(value()) }
EOF
  cat >"$source_dir/main_test.go" <<'EOF'
package main

import "testing"

func TestValue(t *testing.T) {
	if value() != "same" {
		t.Fatal(value())
	}
}
EOF
}

write_fixture "$source_dir_a"
write_fixture "$source_dir_b"

build_artifact() (
  cd "$1"
  GOCACHE="$cache_dir" go list -export -trimpath -buildvcs=false -f '{{.Export}} {{.BuildID}}' .
)

test_artifact() (
  cd "$1"
  GOCACHE="$cache_dir" go list -test -export -trimpath -buildvcs=false \
    -f '{{if .ForTest}}{{.Export}} {{.BuildID}}{{end}}' .
)

artifact_path() {
  local path id
  read -r path id <<<"$1"
  printf '%s' "$path"
}

artifact_id() {
  local path id
  read -r path id <<<"$1"
  printf '%s' "$id"
}

assert_same_artifact() {
  local label="$1" expected="$2" actual="$3"
  [[ -n "$(artifact_path "$expected")" && -n "$(artifact_id "$expected")" ]] ||
    fail "$label artifact path and build ID were not reported: '$expected'"
  [[ "$(artifact_path "$expected")" == "$(artifact_path "$actual")" ]] ||
    fail "$label did not reuse the same export path: '$(artifact_path "$expected")' != '$(artifact_path "$actual")'"
  [[ "$(artifact_id "$expected")" == "$(artifact_id "$actual")" ]] ||
    fail "$label did not reuse the same build ID: '$(artifact_id "$expected")' != '$(artifact_id "$actual")'"
}

assert_changed_artifact() {
  local label="$1" before="$2" after="$3"
  [[ "$(artifact_id "$before")" != "$(artifact_id "$after")" ]] ||
    fail "$label did not invalidate the build ID after source changed: '$before'"
}

build_a="$(build_artifact "$source_dir_a")"
build_b="$(build_artifact "$source_dir_b")"
test_a="$(test_artifact "$source_dir_a")"
test_b="$(test_artifact "$source_dir_b")"
[[ -n "$test_a" && -n "$test_b" ]] || fail "test package compilation artifact was not reported"
assert_same_artifact "build" "$build_a" "$build_b"
assert_same_artifact "test compilation" "$test_a" "$test_b"

(cd "$source_dir_a" && GOCACHE="$cache_dir" go test -trimpath -buildvcs=false ./...)
(cd "$source_dir_b" && GOCACHE="$cache_dir" go test -trimpath -buildvcs=false ./...)

[[ -s "$wrapper_log" ]] || fail "caller's -toolexec wrapper was not invoked"
grep -qx 'compile' "$wrapper_log" || fail "caller's -toolexec wrapper did not observe compilation"

cat >"$source_dir_b/main_test.go" <<'EOF'
package main

import "testing"

func TestValue(t *testing.T) {
	got := value()
	if got != "same" {
		t.Fatal(got)
	}
}
EOF
test_b_after_test_edit="$(test_artifact "$source_dir_b")"
build_b_after_test_edit="$(build_artifact "$source_dir_b")"
assert_changed_artifact "test compilation" "$test_b" "$test_b_after_test_edit"
assert_same_artifact "non-test build after test-only edit" "$build_b" "$build_b_after_test_edit"
(cd "$source_dir_b" && GOCACHE="$cache_dir" go test -trimpath -buildvcs=false ./...)

cat >"$source_dir_b/main.go" <<'EOF'
package main

func value() string { return "changed" }

func main() { println(value()) }
EOF
cat >"$source_dir_b/main_test.go" <<'EOF'
package main

import "testing"

func TestValue(t *testing.T) {
	got := value()
	if got != "changed" {
		t.Fatal(got)
	}
}
EOF
build_b_after_source_edit="$(build_artifact "$source_dir_b")"
test_b_after_source_edit="$(test_artifact "$source_dir_b")"
assert_changed_artifact "build" "$build_b" "$build_b_after_source_edit"
assert_changed_artifact "test compilation after source edit" "$test_b_after_test_edit" "$test_b_after_source_edit"
(cd "$source_dir_b" && GOCACHE="$cache_dir" go test -trimpath -buildvcs=false ./...)

printf 'Go cache trimpath reuse and source invalidation checks passed.\n'
