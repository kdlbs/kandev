---
created: 2026-12-03
status: done
requirements:
  - REQ-INTEGRATIONS-GITHUB-TASK-PR-ENTRY-001
system_design:
  - ../../specs/integrations/system-design/github-task-pr-entry-status.md
legacy_specs: []
---

# Show GitHub PR status when a task opens

## Overview

Use the sidebar's compact PR status for the first render of the desktop
top bar and the desktop and phone composer. The existing shared sync
supplies the full records and actions.

The diagnosis held `github.task_pr.sync` in a temporary component test.
The sidebar icon showed a failure while both task controls were absent.
One response made both controls appear. The probe and four existing
suites passed, with 24 tests in total. The probe was removed.

## Scope

This work order covers the native GitHub indicators in the selected task.
It includes the chat and passthrough composers through `PRStatusChip`.
The standard GitHub association path also covers configured GitHub hosts.

Embedded cross-workspace conversations use scoped PR detail.
[Shared sync](../../specs/integrations/system-design/github-task-pr-sync-coordination.md)
and [CI classification](../../specs/integrations/system-design/github-pr-ci-bubble.md)

## Technical approach

1. Select the current task's summary from `taskOverview.byId`. Apply its
   scope, the detail load state, and the scoped unlink tombstone.
2. Share the compact presentation between `PRTopbarButton` and
   `PRStatusChip`. Use the existing glyph, colors, and translated labels.
3. Give `PRTopbarButton` the ID of the rendered task. Let full PR records
   replace the compact display as soon as the existing hook returns them.

One work order covers both placements and their common data path.

## ASCII UI preview

**UI-01 Desktop task view** (sidebar selection, details pending)

```text
Current                                  Proposed
Top bar    [other status]                Top bar    [other status] [PR #42]
Chat       ...                           Chat       ...
Composer   [Message                 ]    Composer   [CI PR glyph]
                                                    [Message             ]
```

**UI-02 Phone task view** (task picker selection, details pending)

```text
Current                    Proposed
[Task name            v]   [Task name            v]
 Chat                       Chat
 [Message             ]     [CI PR glyph]
                            [Message             ]
```

The brackets show placement. The initial display uses the known color and
count. It is read-only. The full controls occupy these slots on receipt of
the records. On a phone, tapping the full chip opens the existing bottom
drawer. Both views map to criteria 001.1 through 001.3.

## Tests

| Criteria suffix | Evidence                                                                                      |
| --------------- | --------------------------------------------------------------------------------------------- |
| .2              | `pr-entry-status.test.tsx` covers one terminal PR and multiple linked PRs.                    |
| .4              | `pr-entry-status.test.tsx` covers task and workspace switches, unlink, and an empty response. |
| .1, .3          | `task-pr-sync-resource.test.ts` covers the shared request lifecycle.                          |

The suffixes refer to `AC-INTEGRATIONS-GITHUB-TASK-PR-ENTRY-001`.
The focused top bar and chip suites cover full-record behavior.

## E2E tests

| Project and spec                                              | Criteria   | Flow                                                                                                                    |
| ------------------------------------------------------------- | ---------- | ----------------------------------------------------------------------------------------------------------------------- |
| Chromium, `pr-sidebar-background-refresh.spec.ts`             | .1, .2, .3 | Click the task row while its PR sync is held. Inspect the two indicators before release. Open PR details after release. |
| Mobile Chrome, `mobile-pr-sidebar-background-refresh.spec.ts` | .1, .2, .3 | Tap the task in the picker. Inspect the chip before release. Tap the full chip to open its drawer.                      |

## Work orders

- [x] [Task 01 — Show known PR status on entry](task-01-show-known-pr-status.md)

## Verification results

Implemented on 2026-12-03. The focused Vitest suites passed 104 tests, the
PR/chat/passthrough regression suites passed 1216 tests, and both new browser
cases passed after holding the target `github.task_pr.sync` frame. Full-record
interactions passed on desktop and phone. Review follow-up made the pending
terminal notice read-only until full records qualify, preserved legacy workflow
approval badges, and consolidated summary selection behind the runtime
selector. Phone evidence uses Chromium Pixel 5 emulation; physical-device
validation was unavailable and remains a follow-up closure gate.
[Work-order evidence](task-01-show-known-pr-status.md#results)

## Risks

The compact summary can lag unlink or another provider change. The work
order covers scope checks, clears from an empty detail response, and the
handoff to scoped records. Use a held response in E2E to isolate the
render dependency from variable network timing.
