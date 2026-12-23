---
created: 2026-12-23
status: implemented
requirements:
  - REQ-PLATFORM-NOTIFICATIONS-001
system_design:
  - ../../specs/platform/system-design/resumable-turn-notifications.md
legacy_specs: []
---

# Notify on resumable turn errors

## Overview

[Issue #6117](https://github.com/kdlbs/kandev/issues/6117) reproduces by
subscribing to failure and completion, then exhausting a usage limit with no
failover. The agent waits for input with a resume action and no delivery.
At 5292bb9219, the gateway excludes error-terminated completions and
`failedSessionOccurrence` requires entry into FAILED. Neither accepts this pair
of events. The [notification contract](../../specs/platform/requirements/notifications.md)
needs a separate occurrence for this outcome.

## Scope

One vertical change covers settlement, provider delivery and native identity.
Keep session state, retry policy, chat, subscription settings and error text
recovery (#6115) unchanged. Publication is deferred to the assigned PR step.

## Technical approach

Start with a failing provider capture and trace it back to the three settlement
paths in the [design](../../specs/platform/system-design/resumable-turn-notifications.md).
Add the internal event in `events/types.go`, wire `notification_webpush.go` to
the existing delivery service, then preserve its key in the Local handler.
This reuses the provider ledger without a migration or a new setting.

| Provider and transport | Identity and behavior | Evidence and fallback |
|---|---|---|
| Apprise HTTP, Web Push and System via shared dispatch | Subscribed owner receives session.failed per failed turn | Capture provider, skip unscoped events and unsubscribed providers |
| Local WebSocket to native | Scoped turn occurrence reaches native dispatch | Handler spy, retain session ID for ordinary terminal events |

## Tests

Within `apps/backend/internal/`, extend `orchestrator/event_handlers_turn_failure_test.go`
and `event_handlers_transient_retained_runtime_test.go` for .19 and .20.
Keep `backendapp/gateway_git_association_test.go` TestErrorTerminatedTurnDoesNotNotify
for .2. The work order names each new case and command.

## E2E tests

For .19 and .20 exercise the in-memory bus through SQLite and a recording
provider in `backendapp/notification_webpush_test.go`, then verify the Local
envelope in `apps/web/lib/ws/handlers/notifications.test.ts`. No rendered
layout or browser journey changes. No real provider credentials required.

## Work orders

- [x] [Task 01: Deliver resumable turn failures](task-01-deliver.md)

## Verification results

All four scenarios passed on the local candidate. The work order records
the commands and proof. The focused run passed 13 Go tests and 41 Vitest
tests. Oxlint, specification validation, specification lint and diff checks
passed. Apprise delivery used a recording adapter. Hosted CI and live device
delivery were outside the local checks.

## Risks

Premature delivery during automatic recovery creates false alarms. Session-only
native IDs hide later turns. A lost bus publication remains best effort.
