---
created: 2026-12-28
status: partial
requirements:
  - REQ-UI-WORKSPACE-FILE-TRANSFER-005
  - REQ-UI-WORKSPACE-FILE-TRANSFER-006
  - REQ-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-002
  - REQ-UI-MERMAID-RENDERING-004
system_design:
  - ../../specs/ui/system-design/workspace-file-transfer.md
  - ../../specs/ui/system-design/sidebar-effective-task-tree-state.md
  - ../../specs/ui/system-design/mermaid-frame-height.md
legacy_specs: []
---

# Implementation Plan: PR 6340 review fixes

## Overview

Correct the download handoff, sidebar activity counts, and automatic diagram sizing, then publish the verified changes to PR #6340.

## Scope

### In scope

- Desktop Save version binding, legacy helper compatibility, and transfer failures the app can observe.
- Late plugin viewer registration and open files that exceed the read limit during refresh.
- Nested phone group activity and authoritative counts when local sidebar summaries are missing.
- Initial horizontal scrollbar clearance and related error, timeout, and plan wording.

### Out of scope

- A replacement for the browser download manager, file snapshots, and new sidebar presentation.

## Technical approach

Bind the download to its checked representation, keep the bounded legacy read available for confirmed old helpers, and reuse existing feedback. Calculate activity on every phone facet row and let the existing server query handle unknown local state. Derive diagram height from the initial drawing plus occupied scrollbar space.

## ASCII UI preview

```text
Desktop                                 Phone
File changed. Try downloading again.    File changed. Try downloading again.
[Files > Download]                      [Files > Download]

Sidebar                                 Plugin group
Parent                                  Parent
  (working ring) Subproject              (working ring) Subproject
    Running task                            Running task

Wide diagram (desktop and phone)
[ full drawing height                ]
[ horizontal scrollbar when needed   ]
```

## Tests

- Download lifecycle, version and legacy fallback: existing Go HTTP and web download tests (005.2, 005.5–005.10).
- Sidebar count authority and nested rows: mobile facet and local sidebar tests (002.1, 002.4, 002.7).
- Diagram overflow: measure rendered chat/plan frame against the drawing with classic scrollbars (004.4).

## E2E tests

- `file-tree-download.spec.ts` (chromium) and the desktop native Save coverage (005.6, 005.8).
- `mobile-sidebar-group-activity.spec.ts` (mobile-chrome, 002.7).
- `mermaid-fit.spec.ts` and `mobile-mermaid-fit.spec.ts` (chromium and mobile-chrome, 004.4).

## Work orders

- [ ] [Task 01: Preserve download identity and compatibility](task-01-downloads.md) (partial: failure correlation not implemented)
- [x] [Task 02: Keep sidebar activity counts authoritative](task-02-sidebar.md)
- [x] [Task 03: Fit diagrams above horizontal scrollbars](task-03-diagrams.md)
- [x] [Task 04: Keep large-file viewers current](task-04-file-viewers.md)

## Verification results

Commands run from `apps/backend` and `apps/web`. All exited 0 unless noted.

- Go: `go test -trimpath -race ./internal/task/handlers ./internal/agent/runtime/agentctl ./internal/agentctl/server/api -run 'WorkspaceFileDownload|FileDownload' -count=1`: ok in all three packages.
- Go, full packages (not filtered): `internal/agent/runtime/agentctl` and `internal/agentctl/types/...` pass. `internal/agentctl/server/api` and `internal/task/handlers` each have failures that also occur on `main` on macOS (`/var` symlink paths, git-status timing). `internal/backendapp` has three failures with `/var` symlink and fixture errors; they were not run on `main`.
- Web unit: `pnpm exec vitest run` over the twelve suites for tasks 01 to 04 (facets, file-tab, mobile viewer, file-editor workspace sync, file-editors-sync, use-file-operations, workspace-file-api, file-download, sidebar-local conformance and view, task-overview-coverage, mermaid-utils): 12 files, 283 tests passed.
- `pnpm run typecheck`: passed after a type error in `mobile-task-list-facets.ts` was fixed.
- `pnpm run lint`: passed.
- E2E (`pnpm e2e:run --host --shards 1 --project <project>`):
  - chromium `tests/task/file-tree-download.spec.ts`: 3 passed.
  - mobile-chrome `tests/task/mobile-sidebar-group-activity.spec.ts`: 1 passed.
  - chromium `tests/task/sidebar-group-activity.spec.ts`: 1 passed.
  - chromium `tests/chat/mermaid-fit.spec.ts` and `tests/chat/mermaid-classic-scrollbar.spec.ts`: 6 passed.
  - mobile-chrome `tests/chat/mobile-mermaid-fit.spec.ts`: 4 passed.

Not verified: native Save with a changed source in a desktop integration harness. Failure correlation for Task 01 is not implemented.

Review round (PR #6354 fixup), run after the fix commit's changes were in place:

- Go: `go test -trimpath -race -count=1 ./internal/agent/runtime/agentctl ./internal/task/handlers -run 'WorkspaceFileDownload|FileDownload|OpenWorkspaceFileDownload|RequestFileContent'` (from `apps/backend`): ok in both packages. The new JSON-404, plain-text-404, and legacy too-large tests failed before the fix.
- `gofmt -l` on the changed Go files: clean.
- Web unit: `pnpm exec vitest run components/shared/mermaid-utils.test.ts components/task/mobile/mobile-task-list-facets.test.ts` (from `apps/web`): 2 files, 63 tests passed.
- `pnpm exec prettier --check` and `pnpm exec oxlint --deny-warnings` on the six changed web files: pass.
- `pnpm run typecheck` (from `apps/web`): 0 errors.
- E2E `tests/chat/mermaid-classic-scrollbar.spec.ts` and `tests/chat/mermaid-fit.spec.ts` on chromium: 6 passed, from the earlier run before the test-only observer rewrite. The browser suite does not exercise the plan-editor resize path (see task-03 Results).

## Risks

- Browser-only failures remain in native download UI. The absence of a completion signal cannot prove failure.
- Legacy helpers cannot provide unlimited streaming without replacement.
- Classic scrollbar measurements must exercise an environment where scrollbars occupy layout space.

## Decisions

- External absolute-path downloads remain uncapped. ADR 0016 records the read-only access,
  the separate 10 MB content-read limit, and the unchanged workspace boundary for writes.
