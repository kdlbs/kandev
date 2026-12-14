---
id: "02-cutover"
title: "Migrate backend identity and consumers atomically"
status: done
wave: 2
depends_on: ["01-packaging"]
plan: "plan.md"
requirements:
  - REQ-PLATFORM-GOMOD-001
  - REQ-PLATFORM-GOMOD-002
  - REQ-PLATFORM-GOMOD-003
acceptance_criteria:
  - AC-PLATFORM-GOMOD-001.1
  - AC-PLATFORM-GOMOD-001.2
  - AC-PLATFORM-GOMOD-002.1
  - AC-PLATFORM-GOMOD-002.2
  - AC-PLATFORM-GOMOD-003.1
  - AC-PLATFORM-GOMOD-003.2
  - AC-PLATFORM-GOMOD-003.3
system_design:
  - ../../specs/platform/system-design/backend-go-module.md
---

# Task 02 — Migrate backend identity and consumers atomically

## Summary

Move the host to `github.com/kdlbs/kandev/apps/backend`. Keep checks effective
throughout the change by shipping the rewrite and all selectors together.

## In scope

1. Before editing save the relative inventory below. Extend existing tests
   first for current routing, license prefix collisions and rejection of either
   backend in the standalone SDK graph. Confirm relevant failures.
2. Rewrite current self-imports and package constants. Inspect generator inputs,
   use normal regeneration where applicable and format changed Go files without
   unrelated churn. Preserve dependency versions, both existing replacements,
   historical documentation, sample URLs and the embedded legacy probe import.
3. Align workflow selectors, shard tests, Windows runner, architecture rules,
   exemptions, license filters and SDK smoke checks. Keep the ordinary hash
   rule. Review the residual search by category and record every live exception.
4. Use docs-maintainer for source upgrade guidance. Show the standalone SDK and
   protobuf mapping, removal of obsolete replacements and a direct-package
   example with matched import, require and local replace. Clarify the SDK
   design's original extraction scope and link the platform design.

## Out of scope

Changing hosted check policy, bypassing checks, external plugin edits, pushing,
publishing, changing the wire contract or making new backend version tags.

## Acceptance

1. The relative package inventory matches. Clean-cache lookup and offline
   compilation show one local host module, with canonical binary metadata.
2. CI covers all expected packages exactly once per intended cohort. Import
   checks retain their budgets and license filtering preserves unrelated names.
3. Both plugin flows, the archived binary and a migrated consumer pass. No
   active command can select the disputed backend by accident.

## Verification

Run the following before editing and retain this shell for the later blocks.
Use a full checkout, Go 1.26, pnpm and sufficient disk for a cold module cache.

```bash
set -euo pipefail
export GOWORK=off
scratch=$(mktemp -d)
trap 'rm -rf "$scratch"' EXIT
(cd apps/backend && go list -mod=readonly -f '{{.Dir}}' ./...) | LC_ALL=C sort > "$scratch/before"
git grep -lF github.com/kandev/kandev -- apps/backend .github scripts config apps/web docs/public > "$scratch/references"
```

After editing, inspect download traces locally. Never publish raw proxy logs.
Use a preinstalled matching Go toolchain and retain normal checksum validation.

```bash
host=github.com/kdlbs/kandev/apps/backend
old=github.com/kandev/kandev
(cd apps/backend && go list -mod=readonly -f '{{.Dir}}' ./...) | LC_ALL=C sort > "$scratch/after"
diff -u "$scratch/before" "$scratch/after"
(
  cd apps/backend
  export GOMODCACHE="$scratch/modules" GOTOOLCHAIN=local
  trap 'test "$GOMODCACHE" = "$scratch/modules" && go clean -modcache' EXIT
  go mod download -x 2>"$scratch/download"
  if grep -F -e "$host" -e "$old" "$scratch/download" >/dev/null; then exit 1; fi
  go mod tidy -diff -x 2>"$scratch/tidy"
  if grep -F -e "$host" -e "$old" "$scratch/tidy" >/dev/null; then exit 1; fi
  export GOPROXY=off
  go mod verify
  test "$(go list -m)" = "$host"
  go list -mod=readonly -tags fts5 -deps -test -f '{{if .Module}}{{.ImportPath}} {{.Module.Path}} {{.Module.Main}}{{end}}' ./... > "$scratch/graph"
  awk -v h="$host" -v o="$old" 'index($1,o"/")==1 || $1==o {bad=1}
    index($1,h"/")==1 {n++; if ($(NF-1)!=h || $NF!="true") bad=1}
    END {exit (bad || !n)}' "$scratch/graph"
  go build -mod=readonly -trimpath -buildvcs=false -tags fts5 -o "$scratch/kandev" ./cmd/kandev
  go build -mod=readonly -trimpath -buildvcs=false -o "$scratch/agentctl" ./cmd/agentctl
  for bin in kandev agentctl; do
    go version -m "$scratch/$bin" | awk -v h="$host" '$1=="mod" && $2==h {ok=1} END {exit !ok}'
  done
)
make -C apps/backend build-agentctl-windows-amd64
make -C apps/backend test
make -C apps/backend lint
python3 .github/scripts/backend-tests-workflow-contract_test.py
python3 .github/scripts/repository-test-shard_test.py
python3 scripts/lint-architecture.test.py
python3 scripts/lint-architecture.py
(cd apps && pnpm --filter @kandev/web test scripts/generate-licenses.test.ts scripts/generate-licenses-fallback.test.ts)
node --test scripts/pluginsdk/consumer-smoke.test.mjs
node scripts/pluginsdk/consumer-smoke.mjs --backend-only
(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/plugins/runtime -run '^TestLegacySDKBinaryHostState$')
git grep -nF "$old" -- apps/backend scripts .github config apps/web docs/public
```

Repeat [Task 01 verification](task-01-packaging.md#verification). Exercise a
local consumer without modifying any real plugin. This standard-library-only package needs no SDK or ACP overrides.

```bash
(
  root=$PWD
  mkdir "$scratch/consumer"
  cd "$scratch/consumer"
  go mod init example.org/consumer
  go mod edit -require="$host@v0.0.0" -replace="$host=$root/apps/backend"
  printf 'package main\nimport ws "%s/pkg/websocket"\nfunc main(){println(ws.ActionHealthCheck)}\n' "$host" > main.go
  GOPROXY=off go build -mod=mod -trimpath .
)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

Run the [plan's coverage preflight](plan.md#large-change-delivery) on the
complete proposed diff. Inspect the ordinary shard loads and actual Windows
runner results when CI is available. Record unavailable hosted evidence.

## Files likely touched

- `apps/backend/go.mod`, Go files under `cmd`, `internal` and `pkg`, especially
  `cmd/windows-process-tests/runner.go` and the legacy SDK test.
- `.github/workflows/backend-tests.yml`, `.github/scripts/repository-test-shard.py`
  and their Python contract tests.
- `config/architecture-lint/*.json`, `scripts/architecture_lint{,_tests}/`,
  `apps/web/scripts/generate-licenses*.ts`, `scripts/pluginsdk/consumer-smoke*.mjs`.
- [Authoring guide](../../public/plugins-authoring.md) and
  [SDK design](../../specs/plugins/system-design/sdk-distribution.md).

## Dependencies

Task 01, including pnpm setup. Read scoped repository guidance before editing.

## Risks

A partial change can make source checks pass vacuously. Reject missing
inventory, newly skipped tests, new exemptions or mixed module identities.
Revert the entire cutover if these cannot be reconciled. Keep Task 01.
Do not replace an unavailable legacy revision with a current build.

## Results

Implemented on 2026-12-14 from base `db1f69dc0648`, with Task 01 applied.

- Changed `apps/backend/go.mod` to `github.com/kdlbs/kandev/apps/backend` and
  rewrote every current backend self-import across 9,632 Go files. Preserved
  the archived v0.97.0 probe import, historical PR URL fixtures and migration
  examples.
- Updated backend test selectors and shard constants, workflow contract tests,
  the Windows runner package constant, architecture-lint roots and baseline
  identities, the exact license boundary filter, and the SDK consumer smoke
  check.
- Added coverage for exact license boundaries and for rejecting both backend
  module names in standalone SDK consumer graphs.
- Architecture baseline growth comparison normalizes the one-time module-path
  rewrite, so reviewed exemptions stay grandfathered while new allowances remain
  rejected. Tests cover the rewrite and a look-alike module path.
- The relative package inventory matched all 467 pre-change entries.
  `go mod tidy -diff` was clean, `go mod verify` passed, and the offline test
  graph contained 1,319 backend package/test nodes, all in the local main
  module. Cold-cache download and tidy traces contained neither backend name.
- Warm and cold-module offline builds produced `kandev` and `agentctl` with
  canonical module metadata. `make build-agentctl-windows-amd64` passed.
- `make test` covered all 467 packages with no failures. The first invocation
  reached 412 packages before the one-hour shell limit; the remaining 54 passed
  directly. The SQLite repository package exceeded Go's default 10-minute
  timeout and passed in 882s with the dedicated CI matrix's 120-minute budget.
- `make lint` reported 0 issues.
- Workflow contract tests (26), repository shard tests (7), architecture-lint
  tests (99), architecture lint, license tests (14) and SDK consumer smoke
  tests (9) passed. Local backend-only Go SDK smoke passed.
- `TestLegacySDKBinaryHostState`, a migrated source consumer importing
  `pkg/websocket`, and the staged plugin repack/verification passed.
- Documentation validators, `git diff --check` and the plan coverage preflight
  passed.
- Environment: Go 1.26.0 toolchain; no hosted CI evidence was collected.
- Residual old-path matches are intentional: two historical URL fixtures, the
  archived legacy probe import, migration documentation, the consumer rejection
  list and a license negative test.
