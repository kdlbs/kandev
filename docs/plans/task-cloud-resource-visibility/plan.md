---
created: 2026-12-26
status: implemented
requirements:
  - REQ-PLATFORM-REMOTE-METRICS-001
system_design:
  - ../../specs/platform/system-design/remote-session-metrics.md
legacy_specs: []
---

# Implementation Plan: Task Cloud Resource Visibility

## Overview

The task cloud hides resource use and machine specifications when status bar
metrics are off, without saying why. Show them for every remote task, and link
to the setting when collection is off.

## Scope

### In scope

- The Resource use section in the desktop popover and phone sheet.
- Its metrics subscription, copy in every locale, and public documentation.

### Out of scope

- Default values of the metrics settings.
- The status bar item, the sampler, and turning collection on in place.

## Technical approach

- `apps/web/components/task/remote-resource-metrics.tsx`: drop the display
  preference gate. Subscribe only for a remote selection. Replace placeholder
  readings with a notice and link when collection is off.

## Tests

| Criteria | Evidence |
|---|---|
| 001.1, 001.4 | `remote-resource-metrics.test.tsx`; desktop and phone `remote-metrics-collection-off` browser specs |
| 001.2, 001.3 | Existing desktop and phone `remote-03-metrics` browser specs, unchanged |

## Work orders

- [x] [Task 01: Show resources in the task cloud](task-01-show-resources.md)

## Verification results

All Task 01 verification commands passed. See the work order Results.

## Risks

- An open task cloud on a remote task now samples metrics even when the status
  bar setting is off. Sampling stops when the cloud closes.
