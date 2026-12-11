---
id: "01-read-only-tree-removal"
title: "Remove owner read-only trees"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-SYSTEM-PAGE-READ-ONLY-TREE-REMOVAL-001
acceptance_criteria:
  - AC-SYSTEM-PAGE-READ-ONLY-TREE-REMOVAL-001.1
  - AC-SYSTEM-PAGE-READ-ONLY-TREE-REMOVAL-001.2
  - AC-SYSTEM-PAGE-READ-ONLY-TREE-REMOVAL-001.3
  - AC-SYSTEM-PAGE-READ-ONLY-TREE-REMOVAL-001.4
  - AC-SYSTEM-PAGE-READ-ONLY-TREE-REMOVAL-001.5
system_design:
  - ../../specs/system-page/system-design/storage-read-only-tree-removal.md
---

# Task 01: Remove Owner Read-only Trees

## Summary

Let the Unix descriptor remover repair owner permissions on directories inside the removed tree,
and route the Unix workspace quarantine purge through it.

## In scope

- `fstatatUnixTreeEntry`, `unlinkUnixTreeEntry`, and `grantUnixOwnerDirectoryAccess` in
  `dependency_cleanup_unix.go`.
- Build-tagged `removeQuarantinedTree` and its use in `Provider.permanentDelete`.
- Regression tests named in the plan, and a resolved temporary root in the provider fixture.
- Public documentation in `docs/public/operations.md` and `docs/public/git-operations.md`.

## Out of scope

Windows read-only attributes, eligibility changes, and the later phases in the PR description.

## Acceptance

1. The permission regressions fail before the change and pass after it.
2. Symlink targets keep their mode and contents.
3. Existing storage and worktree package tests still pass.
4. Unix purge accepts symlinks above the common anchor and rejects replacements at or below it.

## Verification

Run from `apps/backend` unless noted. On macOS, set `TMPDIR` to a path without symlinked
ancestors, such as `/private/tmp/kandev-gotest`, because several existing tests compare resolved
temporary paths.

```bash
go test -trimpath -tags fts5 ./internal/system/storage/workspaces -run 'ReadOnly|NoSearch|SymlinkedHomeAncestor|RejectsReplacementSymlink' -count=1 -v
go test -trimpath -tags fts5 -timeout 40m ./internal/system/storage/... ./internal/worktree/... -count=1
GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go test -trimpath -c -o /tmp/kandev-ws-darwin.test ./internal/system/storage/workspaces
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go test -trimpath -c -o /tmp/kandev-ws-windows.test.exe ./internal/system/storage/workspaces
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go vet ./internal/system/storage/workspaces
# from the repository root
cd ../..
bash scripts/lint-go-changed \
  apps/backend/internal/system/storage/workspaces/dependency_cleanup.go \
  apps/backend/internal/system/storage/workspaces/dependency_cleanup_security_unix_test.go \
  apps/backend/internal/system/storage/workspaces/dependency_cleanup_unix.go \
  apps/backend/internal/system/storage/workspaces/dependency_cleanup_windows.go \
  apps/backend/internal/system/storage/workspaces/provider.go \
  apps/backend/internal/system/storage/workspaces/provider_test.go \
  apps/backend/internal/system/storage/workspaces/readonly_removal_unix_test.go
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/backend/internal/system/storage/workspaces/dependency_cleanup_unix.go`
- `apps/backend/internal/system/storage/workspaces/dependency_cleanup_windows.go`
- `apps/backend/internal/system/storage/workspaces/dependency_cleanup_security_unix_test.go`
- `apps/backend/internal/system/storage/workspaces/provider.go`
- `apps/backend/internal/system/storage/workspaces/provider_test.go`
- `apps/backend/internal/system/storage/workspaces/readonly_removal_unix_test.go` (new)
- `docs/public/operations.md`, `docs/public/git-operations.md`
- Owning requirement, system design, this work order, and `plan.md`

## Dependencies

None.

## Risks

Permission repair must never run on a path or on the parent of the tree root. Root test runners
skip the new tests.

## Parallelism

`sequential`

## Inputs

- [Requirements](../../specs/system-page/requirements/read-only-tree-removal.md), requirement 001.
- [System design](../../specs/system-page/system-design/storage-read-only-tree-removal.md).

## Results

Implemented owner-permission repair through held descriptors in the Unix remover, and routed the
Unix workspace quarantine purge through it.

Verification on macOS (Go 1.26.0, `TMPDIR=/private/tmp/kandev-gotest`):

- Red: the four new regressions failed with `permission denied` with the production change
  stashed. Green: all four pass.
- `go test -trimpath -tags fts5 ./internal/system/storage/... -count=1`: all eight packages pass.
- `go test -trimpath -tags fts5 ./internal/worktree -run 'Cleanup|Archive|TaskDir|Handoff|Remov'`:
  one failure, `TestMissingCheckoutRecoveryCleansRemoteOperationRefAfterInterruptedCleanup`, which
  fails identically on the unmodified base because macOS rejects `cd /dev/fd/3`. The full worktree
  package also hits other macOS-only failures (`/dev/fd/3`, set-group-ID semantics, and a
  `TestRefreshLockRetryBudget` hang). None of them touch the changed files. Linux CI is
  authoritative for that package.
- Windows cross-compilation of the workspaces package and Linux `go vet` pass.
- Scoped `scripts/lint-go-changed`: 0 issues. `gofmt -l`: clean.
- `python3 scripts/list-docs.py validate`, `python3 scripts/lint-spec-files.py --all`, and
  `node scripts/validate-public-docs.mjs` pass.

### Linux review follow-up

- Both cases of `TestRemoveQuarantinedTreeRejectsReplacementSymlink` failed before the fix and
  passed after it.
- `go test -trimpath -tags fts5 -timeout 40m ./internal/system/storage/... ./internal/worktree/... -count=1`
  passed for all ten packages.
- The workspace test binary passed all eleven tests in the focused filter above when run as an
  unprivileged user.
- Scoped Go lint reproduced the `unconvert` finding and passed after the mode conversion fix.
- The workspace test binary compiled for macOS arm64 and Windows amd64. Linux `go vet` passed.
