---
id: "01-downloads"
title: "Preserve download identity and compatibility"
status: pending
wave: 1
depends_on: []
plan: plan.md
requirements:
  - REQ-UI-WORKSPACE-FILE-TRANSFER-005
acceptance_criteria:
  - AC-UI-WORKSPACE-FILE-TRANSFER-005.2
  - AC-UI-WORKSPACE-FILE-TRANSFER-005.5
  - AC-UI-WORKSPACE-FILE-TRANSFER-005.6
  - AC-UI-WORKSPACE-FILE-TRANSFER-005.7
  - AC-UI-WORKSPACE-FILE-TRANSFER-005.8
  - AC-UI-WORKSPACE-FILE-TRANSFER-005.9
  - AC-UI-WORKSPACE-FILE-TRANSFER-005.10
system_design:
  - ../../specs/ui/system-design/workspace-file-transfer.md
---

# Task 01: Preserve download identity and compatibility

## Summary

Extend `workspace-file-api.ts`, `use-file-operations.ts`, `workspace_file_download_handlers.go`, and the agentctl download route. Bind the native Save retry to the checked version and keep resume behavior intact. Extend the existing bounded read for a helper that demonstrably lacks the route. Correlate explicit reported failures to the originating attempt instead of treating cancellation or silence as failed.

- A replacement between Save prompt and final request returns a version conflict without writing replacement bytes.
- A legacy helper downloads a small file and reports an upgrade for an over-limit file. A missing file on a current helper stays missing.
- Failure after preflight is surfaced once when observable. A paused or cancelled transfer is never reported as a server failure just for being silent.

Use the existing download error toast on desktop and phone, as shown in the [plan preview](plan.md#ascii-ui-preview).

## Verification

- `cd apps/backend && go test -trimpath -race ./internal/task/handlers ./internal/agent/runtime/agentctl ./internal/agentctl/server/api -run 'WorkspaceFileDownload|FileDownload' -count=1`
- `cd apps/web && pnpm exec vitest run hooks/use-file-operations.test.ts lib/api/domains/workspace-file-api.test.ts`
- `cd apps/web && pnpm e2e:run --project chromium tests/task/file-tree-download.spec.ts`
- Exercise native Save with a changed source in the desktop integration harness and verify that the chosen destination remains untouched.

## Results

Status stays `pending`. Part of the work order is implemented and verified; failure correlation is not.

Implemented:

- Save binds to the checked version. The web sends `?version=` from the preflight ETag, the backend maps it to an upstream `If-Match`, and agentctl `ServeContent` returns 412 when the file was replaced. No replacement bytes are written.
- Legacy helpers: a helper route miss is reported as 501 `download_unsupported`, and the web reads small files through the bounded fallback and reports an upgrade for over-limit files. A missing file on a current helper stays 404 with reason `file_not_found`.
- CORS exposes `ETag` so the web can read the version cross-origin.

Verified:

- `cd apps/backend && go test -trimpath -race ./internal/task/handlers ./internal/agent/runtime/agentctl ./internal/agentctl/server/api -run 'WorkspaceFileDownload|FileDownload' -count=1`: all three packages `ok`.
- `pnpm exec vitest run hooks/use-file-operations.test.ts lib/api/domains/workspace-file-api.test.ts`: pass (part of the 283-test web run below).
- `pnpm e2e:run --project chromium tests/task/file-tree-download.spec.ts`: 3 passed.

Not done:

- Failure correlation: no attempt ID in the download URL, no server-observed failure event, no session event handler, no `File changed. Try downloading again.` feedback (005.8), and no stream-failure report (005.10). Cancelled or paused transfers are therefore not classified either way.
- Native Save with a changed source in a desktop integration harness. No such harness ran.
