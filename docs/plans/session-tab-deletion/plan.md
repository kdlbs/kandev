---
created: 2026-12-27
status: implemented
requirements:
  - REQ-TASKS-SESSION-SHUTDOWN-RECOVERY-001
  - REQ-EXECUTORS-K8S-FAILURE-RECOVERY-001
system_design:
  - ../../specs/tasks/system-design/session-shutdown-recovery.md
  - ../../specs/executors/system-design/kubernetes-failure-recovery.md
legacy_specs: []
---

# Implementation Plan: Session tab deletion

## Overview

Keep progress on the tab being deleted. First reproduce the disappearing control with a delayed response, then connect it to shared pending state and verify recovery.

## Scope

### In scope

Desktop delete-on-close tabs and their context menus.

### Out of scope

Phone menus, hide-panel behavior, other session actions and backend cleanup.

## Technical approach

Follow [Desktop tab deletion](../../specs/tasks/system-design/session-shutdown-recovery.md#desktop-tab-deletion-6). Pass a tab preference through SessionActionFeedback and SessionShutdownEntry. In session-tab.tsx render the existing busy control independently of action eligibility. In session-shutdown-feedback.ts omit pending notification creation while retaining actionable errors.

## ASCII UI preview

Desktop session strip (AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.6, Chromium held delete)

```text
Ready          [1 Ultra x] [2 Luna  ]
Pending        [1 Ultra o] [2 Luna  ]
Switched       [1 Ultra o] [2 Luna x]
Success                    [2 Luna  ]
Failed         [1 Ultra x] [2 Luna  ]   Toast [Retry]
```

The fixed tab strip sits above the scrolling conversation. The rotating ring (o) replaces the close icon in its existing slot. Only the target is disabled. Labels and spacing are illustrative. Retry appears only for recoverable errors. Phone session menus keep their existing feedback.

## Tests

AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.6 in use-session-tab-delete.test.ts (both origins request tab feedback) and use-session-actions.recovery.test.ts (only errors create a toast and retry clears it).

## E2E tests

AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.6 in Chromium tests/task/session-shutdown.spec.ts covers delayed confirmation, switching, removal and failure. Run mobile-chrome tests/task/mobile-session-shutdown.spec.ts for unchanged phone progress.

## Work orders

- [x] [Task 01: Show progress in the close button](task-01-tab-spinner.md)
- [x] [Task 02: Settle stopped Kubernetes agents after restart](task-02-kubernetes-restart.md)

## Decisions

On 2026-12-27 the requested CI repair added an independent backend regression fix. Container shard 1 reproduced a stalled startup guard in the existing Kubernetes restart journey before opening the task UI. The tab interaction and the Kubernetes test expectations stay unchanged.

## Risks

A blocked session can lose its close control. Hold the request while activating its sibling to expose this.

## Verification results

Focused unit, desktop, emulated phone and Kubernetes restart checks passed. See the [work order results](task-01-tab-spinner.md#results).
