---
created: 2026-12-20
status: done
requirements:
  - REQ-TASKS-MIXED-REPOSITORIES-001
  - REQ-TASKS-MIXED-REPOSITORIES-004
  - REQ-TASKS-MIXED-REPOSITORIES-005
  - REQ-TASKS-REPO-ORDER-002
system_design:
  - ../../specs/tasks/system-design/mixed-repository-selection.md
  - ../../specs/tasks/system-design/repository-picker-order.md
legacy_specs: []
---

# Implementation Plan: Repository chip identity after reopening New Task

## Overview

Keep the selected local and remote repositories stable when a user cancels and
reopens the same New Task dialog. The form reset ran before the close snapshot,
so reopening could fall back to last-used defaults and replace a selected local
repository with a remote identity.

One work order covers the dialog-local draft lifecycle, source-aware chip
identity, regression tests, and desktop/phone Playwright coverage.

## Scope

### In scope

- Preserve edited repository sources before Cancel resets the form.
- Restore a saved dialog draft only for the same workspace and create mode.
- Clear the transient draft on successful submission and omit remote branch caches.
- Keep local and remote chip labels and icons tied to their source.
- Verify cancellation, reopening, workspace isolation, and saved GitHub URL recovery.
- Keep the Folders tab open while navigating to a typed path, as required by `AC-TASKS-MIXED-REPOSITORIES-004.3`.
- Keep usage-ordered repository search usable during refresh, as required by `AC-TASKS-REPO-ORDER-002.5`.

### Out of scope

- Changing the backend-owned last-used preference format or its write timing.
- Changing repository identity, provider eligibility, branch policy, or persistence.
- Changing task edit or locked subtask source behavior.

## Technical approach

`useDraftPersistence` in `apps/web/components/task-create-dialog-state.ts` owns a
dialog-local, workspace-keyed source snapshot. `handleCancel` in
`task-create-dialog-submit.tsx` now saves the current source rows before its
existing reset; the next open reapplies that snapshot as a touched draft.
Successful submission clears the transient snapshot. Other close paths keep the
existing close-time snapshot behavior. The workspace defaults effect skips
stale last-used mode updates during a same-workspace draft restore so the
restored rows and `noRepository` state stay aligned.

`task-create-dialog-repo-chip-utils.tsx`, `task-create-dialog-repo-chip-parts.tsx`,
`task-create-dialog-workspace-defaults.ts`, and
`task-create-dialog-remote-repo-picker.tsx` retain local path identity, show the
local device icon, and recover the owner/repository context for saved GitHub URLs.
No backend preference or repository schema changes are required.

## ASCII UI preview

### UI-01: Desktop New Task after cancel and reopen

Entry: Open New Task, add a local repository, cancel, then reopen in the same workspace.

```text
Before fix, after reopen       After fix, after reopen
[github.com/acme/kandev]       [monitor kandev | from: main x] [GitHub acme/kandev | main x]
                               [+ Add]
```

### UI-02: Phone repository manager after cancel and reopen

Entry: Use the repository manager on a phone, cancel New Task, then reopen it.

```text
+----------------------------------+
| Repositories (2)             Done|
| [monitor kandev | from: main  x] |
| [GitHub acme/kandev | main     x]|
| [Add]                            |
+----------------------------------+
```

The local/remote distinction and source order are required; spacing and sample
names are illustrative. The phone uses the existing single repository sheet.
The Cancel action preserves only the current dialog draft; successful task
creation remains the only path that updates backend last-used contents.

## Tests

- `AC-TASKS-MIXED-REPOSITORIES-001.3`: verify the local monitor icon and stable local label with `task-create-dialog-workspace-repo-chips.test.tsx`; verify saved GitHub owner/repository recovery with `task-create-dialog-workspace-defaults.test.tsx`.
- `AC-TASKS-MIXED-REPOSITORIES-005.3`: verify touched-source precedence, workspace isolation, and an explicitly empty saved source snapshot with `task-create-dialog-state.test.ts`; verify close/reopen through the desktop and phone E2E scenarios below.
- Verify remote-origin provenance, empty snapshots, mobile branch controls, and reset behavior with the focused task-create unit suite.

## E2E tests

- `AC-TASKS-MIXED-REPOSITORIES-001.3`, `AC-TASKS-MIXED-REPOSITORIES-005.3`: select a local repository alongside a remote row, cancel without submitting, and reopen the same workspace. Assert the local row remains local with the monitor icon and the remote row retains its GitHub identity. Run the desktop Chromium and phone Pixel 5 projects.
- `AC-TASKS-MIXED-REPOSITORIES-004.3`: run the existing workspace contents specs and verify users can navigate to and confirm a folder without the picker closing during the lookup.

## Work orders

- [x] [Task 01: Preserve repository chip identity after reopening](task-01-repository-chip-reopen.md)

## Verification results

The focused task-create suite passed 60 tests across five files, including the
empty-snapshot cancel/reopen regression. Typecheck, oxlint, Prettier, and
`git diff --check` passed. The E2E web build passed, and desktop Chromium and
phone Pixel 5 each passed one cancel/reopen test. Fresh reviewed captures show
the local monitor icon and GitHub owner/repository label on both viewports.

The QA follow-up passed 75 focused tests and three browser scenarios on each
viewport with retries disabled. The folder and repository pickers stay open
while Go or Refresh is loading. Five desktop cases also passed against the
combined change and current main.

The CI follow-up passed all nine Kubernetes pin tests on both the PR branch
and the merged tree. The test verifies both the direct and wrapped forms of
the same SemVer-tagged E2E build command.

After merging #6052, the upstream workflow test verifies the build version.
The merged tree passed 94 focused tests, 28 workflow contract tests, typecheck,
scoped lint, and three browser scenarios on each viewport with retries disabled.

## Risks

- Cancel, dialog close, and successful submit share reset paths. The implementation must preserve the canceled draft without allowing it to leak across workspaces or survive a successful submission.
