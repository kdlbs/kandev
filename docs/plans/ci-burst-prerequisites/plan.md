---
created: 2026-12-19
status: implemented
requirements:
  - REQ-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-001
  - REQ-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-002
  - REQ-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-003
  - REQ-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-004
system_design:
  - ../../specs/platform/system-design/external-e2e-runner-capacity.md
legacy_specs: []
---

# Implementation Plan: Burst capacity for CI prerequisites and backend tests

## Overview

Use the existing operator switch during queue spikes. Start the work that
releases test shards immediately on the configured tiers and sample the
backend workload. One order owns selection and the tests that enforce it.
This extends the [completed pilot](../external-e2e-runner-capacity/plan.md).

## Scope

### In scope

- Three change detectors, E2E build, backend static, ordinary and repository tests.
- Update the operator runbook, including rollback and the cost of prerequisites.

### Out of scope

- Live variable edits, new pools, queue automation, provider settings, UI,
  service jobs, Docker/Kind tests, desktop, SDK jobs, other workflows and releases.

## Technical approach

Apply the [placement decision](../../decisions/2026-12-19-ci-burst-prerequisites.md).
Check permissions first. Select the four prerequisites directly in the
three workflow files. Extend backend family data in the existing composite
action call. Reuse `build_plan` and the frontend matrix pattern. Keep a single
source for each shard list. No additional bootstrap job or provider API is needed.

## Tests

The order groups the linked [criteria](../../specs/platform/requirements/external-e2e-runner-capacity.md)
by scenario. In `.github/scripts/external-runner-workflow-contract_test.py`,
cover trust with `test_burst_permission_boundary`, direct selection with
`test_burst_prerequisites` and real workflow JSON through the planner with
`test_backend_uses_planner_and_keeps_services_and_windows_hosted`.
Retain package execution and cohort assertions in
`backend-tests-workflow-contract_test.py` and the dependency checks in
`ci-gates_test.py`. The order lists the complete regression commands.

## Work orders

- [x] [Task 01: Route prerequisites and backend verification](task-01-route-burst.md)

## Verification results

Runner selection, gates, action pinning, frontend, backend and browser contracts
passed along with 4,400 local expression evaluations. The backend suite
passed after warming the Go cache.
See the [work order](task-01-route-burst.md) for the remaining check.

## Risks

The switch may already be enabled when a PR runs. The first run with changed
workflow files can incur costs and expose its read-only job tokens to Ubicloud.
Check the configured fleet before publishing. Measure queue and execution
separately across three comparable busy runs before widening eligibility.

## Decisions

2026-12-19. The operator selected the first expansion after the CI review.
Keep the existing 0% rollback. Apply the prerequisite exception only at a
positive percentage. The prior pilot remains the historical delivery record.
