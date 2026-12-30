---
created: 2026-12-29
status: implemented
requirements:
  - REQ-AGENTS-WAKEUP-HOLD-002
  - REQ-AGENTS-WAKEUP-HOLD-004
system_design:
  - ../../specs/agents/system-design/wakeup-hold.md
legacy_specs: []
---

# Compact stopped-agent notice

## Overview

Implement selected mock B in one vertical work order. Agents owns this change
because the notice explains its session-level wakeup hold. The user selected B,
requested Close, and authorized eventual implementation and PR publication.

## Scope

Compact neutral banner, stable placement, incident-scoped browser dismissal,
recovery affordance, details, translations and desktop/phone regressions.
No backend hold, process cancellation, job lifecycle or PR behavior changes.

## Technical approach

Follow the compact-notice section of the existing wakeup-hold design. Separate
the blocked banner from the wrapping chip row. Persist only UI dismissal, keyed
by session and hold revision. Retain all execution authority on the server.

## Decisions

Reuse confirmed B selection and prior dismissal semantics. Browser-local
persistence is sufficient; cross-device dismissal is out of scope. The known
layout defect is sibling flex flow; why the background count changed on reload
is not established and is not required to fix banner geometry.

## UI preview

UI-01 desktop: dedicated full-width banner above composer status actions.
Pause icon; Agent stopped; explanation; Resume agent; Details; Close.
UI-02 phone: title and Close, wrapping explanation, then Resume and Details.
UI-03 dismissed: compact Agent stopped control opens Details and Resume.
UI-04 details: desktop popover or phone drawer; job, started-tool and resume
limitations remain available. Pending disables repeated actions and Close;
failed/uncertain resume retains recovery copy. Chat remains the scroll owner.
The selected B mock defines hierarchy, not literal pixels. Neutral tokens,
no horizontal overflow, and 44px phone hit targets are required.

## Tests

Extend existing wakeup-hold component tests for dismissal/remount, new revision,
session isolation, unavailable storage, pending/failure, details and no API call
on dismiss. Preserve held-state and resume idempotency coverage.

## E2E tests

Extend existing desktop and mobile wakeup-hold specs for count hydration,
reload geometry, dismissal persistence and recovery with zero jobs. Capture
fresh synthetic desktop and phone screenshots for the authorized PR.

## Work orders

- [x] [Task 01: Compact notice](task-01-compact-notice.md)

## Verification results

39 focused component tests, 2 desktop and 1 phone managed E2E tests passed.
Typecheck, changed-file lint, locale checks, specification lint, catalog and public
documentation validation passed. Six desktop/phone states were visually inspected.
See the work order for the hashed evidence receipt.

## Risks

Dismissal must not remove the last resume affordance. Storage failure must not
hide a new incident. Started-tool and new-conversation details must not be lost.
