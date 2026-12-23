---
created: 2026-12-23
status: implemented
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-005
system_design:
  - ../../specs/agents/system-design/background-work.md
legacy_specs: []
---

# Implementation plan for inline background activity

## Overview

Make running work easy to inspect while keeping the conversation and input available. The [desktop and phone requirements](../../specs/agents/requirements/background-work.md#req-agents-background-work-005-desktop-and-phone-experience) own this change.

## Scope

### In scope

Replace the running jobs chip and its popover or inset drawer with a quiet pill and inline summary in the existing composer. Keep job inspection and overview available on desktop and phone. Localize the summary and preserve Monitor identity.

### Out of scope

Workload admission, provider data, output storage, stop semantics, job tabs, history filtering and foreground chat activity stay unchanged.

## Technical approach

Keep one subscription to running work. Coordinate the trigger and full-width panel through ChatStatusBar. Retain the current desktop dock entry and phone inspection surface. Separate inspection lifetime from panel visibility. Derive time only from the current run. See the [composer design](../../specs/agents/system-design/background-work.md#composer-and-independent-entry).

## ASCII UI preview

### UI-01: Desktop and phone composer

```text
Before     ( * 2 Background Jobs )   [popover or drawer]
Collapsed  ( Background  2 )                     [actions]
           [ Continue working on the task...             ]

Expanded                                         [actions]
           +---------------------------------------------+
           | Background activity             View all  x |
           | :: Build all Go targets              2m 14s |
           | :: Run the integration tests            48s |
           +---------------------------------------------+
           [ Continue working on the task...             ]
```

On phone, use the same order with 44px targets and truncate long titles before time. Keep Close, View all and the input reachable with the keyboard open. The pill replaces the panel on dismissal. Both disappear at zero. Inspecting a finished job keeps its detail available. Check both themes and reduced motion.

## Tests

Extend background-work.test.tsx and presentation.test.ts for running membership, manual opening, localized naming, timer evidence, replacement and focus recovery.

## E2E tests

Extend background-work-viewer.spec.ts and mobile-background-work-viewer.spec.ts for UI-01. Exercise background-work-narrow-toolbar.spec.ts alongside desktop coverage. Capture collapsed and expanded states and the last job finishing during inspection. Use existing local fixtures.

## Work orders

- [x] [Task 01: Inline background activity](task-01-inline-background-activity.md)

## Verification results

Passed 80 focused tests, 13 desktop browser cases and 6 mobile Chrome cases. Type checking, localization and changed-file lint passed.

## Risks

The final job can finish with focus in an inspected detail. Complete it while reading output, then navigate Back. Keep the output accessible and the draft unchanged. A replacement run with missing start time must lose the old timer.
