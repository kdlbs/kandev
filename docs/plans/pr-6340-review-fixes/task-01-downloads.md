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

- Save binds to the checked version. The web sends `?version=` from the preflight ETag. A whole-file GET forwards it as `If-Match`, so agentctl returns 412 when the file was replaced and no replacement bytes are written.
- A resumed transfer (with `Range`) validates the version with `If-Range` instead. A changed file restarts from its first byte, as AC 005.5 requires.
- The check (HEAD) reports a missing file with its reason in the `X-Workspace-Download-Reason` header, because a HEAD response has no body. The status is 404 for both GET and HEAD.
- A helper without the download route reports `download_unsupported` (501), and the web reads small files through the bounded fallback. A plain-text 404 from Gin marks a missing route; the JSON 404 that the helper before the reason header sent for a missing file stays a 404.
- Helpers from before the 413 status sent an over-limit file as a 400, with the message `file too large (max 10MB)` before the download route and `file too large to open` after it. The backend client maps both messages to the too-large response, so the web asks for a helper update instead of showing a generic error.
- Unexpected helper refusals are logged before the 502 response.
- CORS exposes `ETag` to the web client.

Verified:

- `go test -trimpath -race` on `internal/agentctl/server/api`, `internal/task/handlers`, and `internal/agent/runtime/agentctl`, filtered to the download and file-content tests: ok.
- Each new test failed before its fix: the HEAD reason (501 instead of 404), the resume `If-Match`, the legacy 400 (generic error), and the sub-pixel Mermaid allowance.
- `pnpm e2e:run --host --shards 1 --project chromium tests/task/file-tree-download.spec.ts`: 3 passed, after the HEAD change.
- Review round: the new client and handler tests failed before the fix (`expected 404 actual 501`, `expected file_not_found`, `FileTooLargeError` not returned) and pass after it. `go test -trimpath -race` on `internal/agent/runtime/agentctl` and `internal/task/handlers` (download and file-content tests): ok.

Not done:

- Failure correlation: no attempt ID in the download URL, no server-observed failure event, no session event handler, no `File changed. Try downloading again.` feedback (005.8), and no stream-failure report (005.10). Cancelled or paused transfers are therefore not classified either way.
- Native Save with a changed source in a desktop integration harness. No such harness ran.
