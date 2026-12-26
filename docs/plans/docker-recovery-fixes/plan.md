---
created: 2026-12-26
status: done
requirements:
  - REQ-PLATFORM-REMOTE-CONTINUITY-001
  - REQ-PLATFORM-REMOTE-CONTINUITY-003
system_design:
  - ../../specs/platform/system-design/remote-executor-continuity.md
legacy_specs: []
---

# Docker recovery fixes

## Overview

Resolve [#6271](https://github.com/kdlbs/kandev/issues/6271) workspace loss on
account replacement and [#6272](https://github.com/kdlbs/kandev/issues/6272)
missing output after SSH transport loss. Both causes are present in this checkout.
Platform owns the shared lifecycle and recovery contract; executor adapters implement it.
Execute work order 01 then 02 sequentially; neither needs the other's implementation.

## Scope

Preserve established Docker compute for internal replacement and reopen its journal.
Restore Remote Docker transport using existing authenticated restart attachment.
No UI layout/copy, routing policy, Kubernetes changes or ACP capability rollout.
Publication is deferred to the assigned PR step.

## Technical approach

See the exact source paths and boundaries in each work order. Reuse existing
stop policy, volume verification, staged refresh and delivery reconciliation;
add no new scheduler, persistence schema or dependency.
Local Docker receives preservation changes; Remote Docker receives preservation
and SSH transport recovery. SSH remains the recovery reference. Other runtimes
retain their current budget and policy. Missing capabilities fail conservatively.

## Requirement conformance

AC-PLATFORM-REMOTE-CONTINUITY-001.1 and .2 already require verified recovery
without prompt replay. Criterion 003.3 clarifies the previously implicit internal
Docker replacement and allocation-rollback contract. Existing journal/storage
boundaries remain authoritative. The paired design adds the concrete correction.
No architectural boundary or new ADR is needed.

## Tests

Work orders map each criterion to focused lifecycle regressions, negative controls
and one integrated journey. Reporter patches inform the diagnosis but are not
accepted implementation or locally passing proof. Read-only traces establish the
missing interface, runtime budget branch, stop-reason branch and journal-init branch.

## E2E tests

Use isolated mock-agent runtime journeys in each order. Browser markup is unchanged;
assert persisted transcript and original container/file identity at the runtime boundary.
Required SSH/Docker infrastructure is an implementation prerequisite, not a waived check.

## Work orders

- [x] [Task 01: Preserve workspace](task-01-preserve-workspace.md)
- [x] [Task 02: Reconnect delivery](task-02-reconnect-delivery.md)

## Verification results

Both work orders passed their final focused race checks and the six-case managed container matrix. Local and Remote Docker fallback preserve the container and uncommitted sentinel; transport loss, sustained outage, restart, and restart plus disconnect recover exactly one persisted answer. Local Docker retained-journal initialization and replacement failure guard regressions failed before their fixes and now pass. Formatting, specification validation, and public documentation checks passed. Historical failures remain in Results. The corrected live run required successful fault injection and observed transport loss. The first combined run exposed a stream-attachment race; both restart journeys passed after the repair. PR review added two managed proxy regressions, both verified with the race detector.

PR review corrections are verified locally. Hosted review and CI are tracked on [PR #6278](https://github.com/kdlbs/kandev/pull/6278).

## Risks

Staged reconnect races, missing-container versus missing-file errors, and credentials
on successor processes require explicit negative tests. The reported relation to
#5308 is unverified and is not included in this package.
