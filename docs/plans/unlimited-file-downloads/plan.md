---
created: 2026-12-27
status: implemented
requirements:
  - REQ-UI-WORKSPACE-FILE-TRANSFER-005
  - REQ-UI-WORKSPACE-FILE-TRANSFER-006
system_design:
  - ../../specs/ui/system-design/workspace-file-transfer.md
legacy_specs: []
---

# Implementation Plan: Unlimited file downloads

## Overview

Stream workspace downloads over HTTP with no Kandev size or duration limit, then give files that are too large to open a clear screen with a Download button.

## Scope

### In scope

- Tree and preview-toolbar downloads of any size, with byte-range resume.
- Session responsiveness and idle suspension during long downloads.
- The too-large screen on desktop, tablet and phone.

### Out of scope

- The 10 MB editor read limit and the 100 MB upload limit.
- Folder archives, a download manager and snapshots of files being modified.
- Limits in a user's reverse proxy, browser or device storage.

## Technical approach

- **Stream:** agentctl serves an open file through `http.ServeContent`. The backend relays it with a fixed buffer, no write deadline and no total client timeout.
- **Session lock:** release the agentctl client lease once response headers arrive. Holding it would block the session behind any pending replacement. A counter keeps idle suspension away. A download that meets a started suspension waits for its outcome, then resolves the workspace again.
- **Web:** a `HEAD` check reports errors in Kandev, then the browser downloads the URL and owns progress.
- **Too-large files:** a typed `413` becomes one read-only file state shared by every open path.

This is the smallest approach without a new limit. It uses the standard library for ranges and existing helpers for access, paths and URL downloads. No dependency, setting or flag is added.

| Executor connection | Expected behavior | Evidence |
| --- | --- | --- |
| Local and direct host/port (including tunnels) | Full transfer and range resume | Handler tests and browser test |
| Provider-issued endpoint lease | Same client path; an open response outlives lease refresh | Client test with the endpoint transport |
| Hosted remote executors | Same HTTP path; provider proxies can impose their own limits | Not tested locally |

## ASCII UI preview

Content, order and the Download button are required. Spacing is illustrative. The menu and toolbar controls do not change.

UI-01: File above the editor read limit, all entry points (AC-UI-WORKSPACE-FILE-TRANSFER-006.1, 006.2)

```text
Desktop / tablet                          Phone
+-------------------------------------+   +----------------------+
| backups/prod.dump      [link] [dl]  |   | prod.dump [dl][Close]|
+-------------------------------------+   +----------------------+
|              (file-off)             |   |      (file-off)      |
|      This file is too large to open |   |  This file is too    |
|               30.0 GB               |   |  large to open       |
|            [ dl  Download ]         |   |       30.0 GB        |
+-------------------------------------+   | [  dl  Download    ] |
                                          +----------------------+
```

## Tests

| Criterion | Evidence |
| --- | --- |
| 005.1, 005.5, 005.7 | `workspace_download_test.go` in `server/process` and `server/api`; `workspace_file_download_handlers_test.go` |
| 005.2, 005.3, 005.6 | `client_workspace_download_test.go`; `workspace_file_download_handlers_test.go` |
| 005.4 | `workspace_file_download_handlers_test.go`; `lifecycle/workspace_download_test.go` |
| 005.1, 005.6 (web) | `use-file-operations.test.ts`, `workspace-file-api.test.ts` |
| 006.4 | `workspace-file-transfer.spec.ts` (existing unpreviewable file test) |
| 006.1, 006.3 | `workspace_file_handlers_test.go`, `file-browser-actions.test.ts`, `file-editor-panel.workspace-sync.test.tsx`, `task-center-panel-restoration.test.ts` |

## E2E tests

| Criterion | File | Project |
| --- | --- | --- |
| 005.1, 005.6 | `file-tree-download.spec.ts` | chromium |
| 006.1, 006.2 | `workspace-file-transfer.spec.ts`, `mobile-file-viewer.spec.ts` | chromium, mobile-chrome |

## Work orders

- [x] [Task 01: Stream files from the workspace](task-01-stream-route.md)
- [x] [Task 02: Download through the browser](task-02-browser-download.md)
- [x] [Task 03: Offer Download for files too large to open](task-03-too-large-screen.md)

## Verification results

Passed: focused Go tests with the race detector, web unit tests, typecheck, translation checks, lint, and 9 desktop and 13 phone browser tests on macOS. A 30 GB file downloaded through an isolated instance with one interruption and resume; the checksum matched and memory did not grow. Hosted CI, hosted remote executors and physical devices were not tested.

## Decisions

- 2026-12-27: The download-error browser test makes the availability check return 404 instead of deleting the listed file. Deleting it can remove the tree row before the menu opens. Handler tests cover missing files.
- 2026-12-27: File types that Kandev never reads as text, such as `.zip`, keep the existing preview-unavailable screen with its Download button. They cannot be opened at any size, so the size limit is not the reason. The user agreed to narrow criterion 006.1 and add 006.4. No code changes.

## Risks

- A long-lived response could freeze a session if the client lease is held. Task 01 proves this first.
- A user's reverse proxy can still limit response time or buffer to disk.
- Restarting Kandev or the workspace ends an active download. Resume depends on the browser.
- Some browsers may retry from the start instead of resuming.
