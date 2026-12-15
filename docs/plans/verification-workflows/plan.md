---
created: 2026-12-15
status: in_progress
requirements:
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-001
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-002
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-003
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-004
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-005
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-006
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-007
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-008
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-009
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-010
system_design:
  - ../../specs/platform/system-design/verification-workflows.md
legacy_specs: []
---

# Verification workflows and repository work orders

## Overview

Build on [the merged pilot](../agent-verification/plan.md) at 7ff5c09b487c. Extend the working reader, controls, QA skills and map in place. Deliver [platform verification](../../specs/platform/requirements/verification-workflows.md) through repository skills, scripts, fixtures and tests only.

## Scope

Phases 1 and 2 enforce evidence and compute readiness. Phases 3 through 7 improve controls, coverage, QA, reporting and maintenance. Phase 8 lets the current agent continue through authorized work orders. The existing UI is a test target. No product UI or backend changes, task dispatch, automatic merging, external publication or production-data tests.

## Technical approach

Extend the [platform design](../../specs/platform/system-design/verification-workflows.md) in place. Keep the existing plan format for this bootstrap package so the base branch validator can read it. New packages use versioned evidence. The CLI reports eligibility. The current agent owns authorization, visual review and continuation. Managed Playwright tests own disposable data and exercise the existing product.


## Tests

Each row names the proposed owning regression for both criteria. Extend existing cases first and record final case names and actual observations in the corresponding order.

- AC-PLATFORM-VERIFICATION-WORKFLOWS-001.1 and .2 → scripts/plan.test.py / test_scenario_evidence.
- AC-PLATFORM-VERIFICATION-WORKFLOWS-002.1 and .2 → scripts/plan.test.py / test_transitive_gates.
- AC-PLATFORM-VERIFICATION-WORKFLOWS-003.1 and .2 → scripts/kdev-control.test.mjs / host ownership and recovery.
- AC-PLATFORM-VERIFICATION-WORKFLOWS-004.1 and .2 → scripts/kdev-control.test.mjs / control round trip.
- AC-PLATFORM-VERIFICATION-WORKFLOWS-005.1 and .2 → scripts/kdev-control.test.mjs / persisted journey effects.
- AC-PLATFORM-VERIFICATION-WORKFLOWS-006.1 and .2 → scripts/kdev-control.test.mjs / inventory reconciliation.
- AC-PLATFORM-VERIFICATION-WORKFLOWS-007.1 and .2 → scripts/kdev-control.test.mjs / risk selection and retry budget.
- AC-PLATFORM-VERIFICATION-WORKFLOWS-008.1 and .2 → scripts/kdev-control.test.mjs / bundle retention and matched baselines.
- AC-PLATFORM-VERIFICATION-WORKFLOWS-009.1 and .2 → scripts/kdev-control.test.mjs / schedule overlap and cursor recovery.
- AC-PLATFORM-VERIFICATION-WORKFLOWS-010.1 and .2 → scripts/plan.test.py / test_continuation.

## E2E tests

The runtime and control smoke fixtures in orders 03 and 04 exercise their two criteria on each host. Order 05 covers both pilot criteria via managed desktop and phone cases. Orders 06 through 09 consume those runs and add inventory, retry, evidence and scheduling fixtures.


## Work orders

- [x] [Task 01 Record evidence and resume safely](task-01-scenario-records.md) (phase 1, wave 1, no prerequisites)
- [x] [Task 02 Compute eligibility consistently](task-02-dependency-gates.md) (phase 2, wave 2, after 1)
- [ ] [Task 03 Operate disposable verification instances](task-03-control-runtime.md) (phase 3, wave 1, no prerequisites)
- [ ] [Task 04 Drive and inspect user actions](task-04-browser-controls.md) (phase 3, wave 2, after 3)
- [ ] [Task 05 Prove the three pilot journeys](task-05-pilot-journeys.md) (phase 4, wave 3, after 4)
- [ ] [Task 06 Cover all supported user surfaces](task-06-feature-map.md) (phase 4, wave 4, after 5)
- [ ] [Task 07 Select risk probes and recover](task-07-qa-loop.md) (phase 5, wave 5, after 2, 6)
- [ ] [Task 08 Publish local evidence per criterion](task-08-evidence-bundles.md) (phase 6, wave 6, after 7)
- [ ] [Task 09 Maintain coverage as the application changes](task-09-maintenance.md) (phase 7, wave 7, after 8)
- [ ] [Task 10 Continue authorized work](task-10-continuation.md) (phase 8, wave 8, after 2, 7, 8, 9)

## Verification results

The implementation extends the merged pilot at 7ff5c09b487c. Linux setup, controls, two-instance reset, interrupted startup, dependency validation, inventory, repair limits and comparison fixtures passed. The managed smoke run on the production build passed five desktop and four phone cases. Native Windows and macOS verification is outstanding. Order 03 remains open and dependent orders carry their observations without claiming package closure. No production code, provider configuration or schedule changed.

## Risks

Host support, evidence privacy, false positives from noisy browser timing and conflicting launches require negative tests. Refresh readiness after each change and stop on repeated failures. Scheduling requires explicit configuration.

## PR verification follow-up

`python3 scripts/plan.test.py` passed 13 tests, including legacy scenario prose and status-only edits. `node --test scripts/kdev-control.test.mjs` passed 15 tests, including pending browser actions, parameterized routes, staged-only changes and failed sweep history. The Linux desktop smoke passed locally with Rust 1.90 after CI timed out on packaged readiness. Native Windows coverage for the new cancellation case awaits CI.
