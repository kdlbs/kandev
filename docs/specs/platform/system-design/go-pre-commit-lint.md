---
status: current
system: platform
requirements:
  - REQ-PLATFORM-GO-PRE-COMMIT-LINT-001
---

# Go pre-commit lint system design

## Purpose and boundaries

The local Go lint hook selects package targets from pre-commit's filenames.
Platform owns this contributor feedback contract alongside
[CI performance](ci-performance.md). Hosted workflow authorization remains
with the CI system.

## Requirement mapping

| Requirement | Design sections |
| --- | --- |
| `REQ-PLATFORM-GO-PRE-COMMIT-LINT-001` | [Selection and execution](#selection-and-execution), [Repository context and failures](#repository-context-and-failures), [Verification boundaries](#verification-boundaries) |

## Selection and execution

Routine commits and merges retain gofmt. Package lint belongs to Backend
Static Checks on PRs affecting backend Go files. Check the actual job and
step before relying on coverage. A skipped job or fork hold provides no
proof. For explicit diagnosis use the manual pre-commit stage.

`.pre-commit-config.yaml` passes repository-relative filenames to
`bash scripts/lint-go-changed` and sets `require_serial: true`. The existing
`^apps/backend/.*\.go$` filter controls eligibility. Pre-commit continues to
own staging, exclusion of removed files, and temporary handling of unstaged edits.

The wrapper accepts backend Go paths, converts each to its containing directory
relative to `apps/backend`, and deduplicates the package argument array. Root
files select `.`; nested files select their exact `./internal/example` package,
without a recursive `/...` suffix. Quoted arrays preserve argument boundaries.
An empty package array exits successfully before resolving the comparison base.

Each non-empty batch invokes one `golangci-lint run` with those packages,
`--new-from-rev` set to the existing resolver result, and `--timeout=5m` by default.
`KANDEV_GO_LINT_TIMEOUT` accepts whole minutes from `1m` to `30m` for
a deliberate manual run. Keep the host wrapper and lock limits active.
Pre-commit may split exceptionally large filename lists into serial batches.
Dependencies can still be loaded for type information.

The wrapper exports `GOMEMLIMIT=3GiB` and `GOMAXPROCS` only when no non-empty
value is supplied. `GOMAXPROCS` defaults to the online CPU count from `getconf`,
up to eight, or two when that count is unavailable. The memory target, not the
CPU count, is the main control on lint memory. It passes `--concurrency` from the effective `GOMAXPROCS`.
When `GOFLAGS` has no `-p=N` setting, the wrapper appends `-p=$GOMAXPROCS` to
bound Go build workers without dropping other flags. An explicit `-p=N`
remains authoritative.

Resolve effective Go flags in the backend module when the process has no
GOFLAGS setting. Add missing trimpath and parallelism defaults without
overriding explicit flags or dropping the host tool wrapper.

`GOMEMLIMIT` is a soft target for each Go process, not a ceiling on RSS or the
combined process tree. Selected packages can still have large dependencies.
Harness instructions run lint and race/build suites sequentially and leave
routine full-backend lint to CI. An explicitly requested full local scan needs
OS-level resource limits covering its subprocesses.

For local changes, pass repository-relative Go paths to the wrapper. For a
committed PR diff, run `pre-commit run --hook-stage manual go-lint --from-ref <base-sha> --to-ref HEAD`.
For non-default PR targets, set the existing `kandev.lintBaseRef` Git config
to the intended local remote-tracking ref before invoking the hook. File
selection and comparison-base resolution are separate; `--new-from-rev`
filters findings after analysis and does not restrict package loading.

## Repository context and failures

Before Git discovery, the wrapper clears `GIT_DIR`, `GIT_WORK_TREE`,
`GIT_COMMON_DIR`, `GIT_INDEX_FILE`, `GIT_OBJECT_DIRECTORY`, and
`GIT_ALTERNATE_OBJECT_DIRECTORIES`. It locates the checkout from the wrapper's
own path, then runs `scripts/resolve-go-lint-base --comparison-base` there.
Authentication and transport environment settings remain available.

The resolver retains configured-base, canonical-upstream, merge-base, and
incoming-base-merge behavior. A resolution failure exits before lint. The
wrapper uses `exec` for the linter so its diagnostics and failure status reach
pre-commit directly. There is no fallback to a different comparison base or to
backend-wide analysis.

## Verification boundaries

`scripts/lint-go-changed.test.py` exercises real Git and pre-commit with a
recording linter at the external process boundary. It covers staged selection,
package deduplication, root and nested packages, empty selections, unstaged-edit
restoration, linter failures, invalid bases, and inherited Git overrides.
It also records the linter environment to verify resource defaults, explicit
overrides, and preservation of other Go flags at the subprocess boundary.
`scripts/resolve-go-lint-base.test.sh` retains the existing resolver coverage.

`apps/backend/Makefile` selects `./...`, and so does
`.github/workflows/backend-tests.yml` for main pushes, merge groups and manual
runs. Main pushes also refresh the shared caches.

Pull-request lint selects the packages of changed, renamed or deleted backend Go
files, drops `testdata` and directories with nothing to build under the lint
build tags, and skips the step when none remain. A change to `.golangci.yml`
selects `./...`, as do `go.mod` and `go.sum`. Whenever a package is selected,
the `e2e`-tagged packages are added: no other pull-request job compiles them.
Findings are already limited to changed lines, so other unchanged dependents
contribute none; their compile errors remain the build and test jobs'
responsibility. Loading every package dominated the hosted step even with a
restored Go cache, because one widely imported change recompiles much of the
backend. `scripts/backend-lint-workflow.test.mjs` covers the selection.

The hosted lint step uses a 5 GiB soft memory target per Go process, two
analysis CPUs, and two build workers. The 20-minute lint budget covers cold
package loading and analysis. The 35-minute static check budget also covers
the build, SDK checks, conformance tests, and cleanup.
