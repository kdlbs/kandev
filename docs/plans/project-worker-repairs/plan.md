---
created: 2026-12-16
status: done
requirements:
  - REQ-PROJECTS-WORKERS-001
system_design:
  - ../../specs/projects/system-design/worker-lifecycle.md
legacy_specs: []
---

# Implementation Plan: Project worker review repairs

## Overview

Correct the four findings from [PR 5953](https://github.com/kdlbs/kandev/pull/5953)
at fec35c1 under [orders 04 and 05](../project-worker-lifecycle/plan.md).
[Requirements](../../specs/projects/requirements/worker-lifecycle.md) and [design](../../specs/projects/system-design/worker-lifecycle.md) remain authoritative.

## Scope

### In scope

Protect local work, preserve the archive choice and recover the creation form.

### Out of scope

Changing ordinary archive or qualifying a provider. The original package
still owns live Copilot verification and full feature approval.

## Technical approach

Under the existing archive fence, fail closed on unverifiable tracked files.
Keep project reads free of review creation side effects. Keep drafts within
one project dialog and clear them on success or explicit dismissal.
Use AppNavSheet as the phone exemplar, one scrolling body, fixed actions,
safe-area clearance and 44px targets on phones and coarse pointers.

## ASCII UI preview

```text
UI-04  Desktop  [Settings | Workers | History]                  [Close]
                [Worker title and instructions] [Create worker]
       Phone    [Project                         Close] fixed
                [Settings | Workers | History]
                [Title, instructions, archive choice] scroll
                [Error and retained values after rejection]
                [Create worker] fixed above safe area
```

## Tests

Run the Projects Go suite against real disposable Git repositories and a
controlled interleaving. Run web component tests, type checking and changed-file lint.

## E2E tests

Run both Projects suites, repeat the coordinator profile timeout and inspect
the desktop and simulated phone states. Check a 360×465 viewport separately.

## Work orders

- [x] [Task 01: Protect hidden local edits](task-01-archive.md)
- [x] [Task 02: Preserve the worker archive choice](task-02-choice.md)
- [x] [Task 03: Keep worker drafts and actions available](task-03-form.md)

## Verification results

All three repair orders passed their targeted checks. The Projects Go suite,
28 component tests, type checking and changed-file lint passed. All eight
desktop and three simulated phone journeys passed with mock providers,
including the earlier coordinator profile timeout. Its original cause remains
unknown. Separate browser probes exercised retry and focus on both layouts.
Physical devices, live Copilot and the full feature handoff remain outside
this correction package.

## Risks

A false clean result can delete local changes. An overly broad guard can
retain clean workers. Verify both paths and replay the original probes.
