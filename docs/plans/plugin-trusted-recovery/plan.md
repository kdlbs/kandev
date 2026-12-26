---
created: 2026-12-26
status: draft
requirements:
  - REQ-PLUGINS-TRUSTED-RECOVERY-001
system_design:
  - ../../specs/plugins/system-design/trusted-recovery.md
legacy_specs: []
---

# Trusted plugin recovery verification

## Overview

R17 verifies the [support policy](../../specs/plugins/requirements/trusted-recovery.md)
against existing host boundaries. Start with approval freshness because a
recovered plugin could otherwise write under a retired approval. Then check
persistent status and the independent supervisor and browser contracts.

## Scope

One test-only increment. Preserve all runtime, SDK, package, UI and E2E
behavior. No new isolation mechanism, operator startup switch, distribution,
attack simulation, production plugin or resource benchmark. No rendered
changes or viewport-specific proof. Publication is deferred to the assigned PR step.

## Technical approach and tests

Use existing fixtures in the [plugin package](../../../apps/backend/internal/plugins)
and [web loader](../../../apps/web/lib/plugins). No migrations or new dependencies.
The suffixes below refer to AC-PLUGINS-TRUSTED-RECOVERY-001.

| AC | Contract and evidence | Limit |
| --- | --- | --- |
| .4 | Extend host_exact_test.go TestExactHostAdmission for workspace and revision changes. Retain TestExactHostAdmissionSerializesApprovalRevocation. | Exact task writes over Host v2 only |
| .2 | Extend service_test.go TestServiceEnableFailurePersistsDiagnosticAndSuccessfulRetryClearsIt with independent disk readback after retry | Writable installation store and fake runtime |
| .3 | Reuse runtime/process_test.go TestProcess_HandleFailureAndRestart_GivesUpAfterMaxAttempts and TestProcess_HandleFailureAndRestart_StopDuringBackoffSkipsSpawn | One supervised failure episode |
| .1 | Reuse host-lifecycle.test.ts cases for invalid Changes replacement, failed initialization and late registration | Responsive same-origin tab only |
| .5 | Compare the [design](../../specs/plugins/system-design/trusted-recovery.md) against the [audit](../../decisions/2026-12-25-plugin-replacement-boundaries.md) and source on the final stack | Unsupported shapes remain gated |

## Decisions

On 2026-12-26 the overnight coordinator allowed provisional design using
[R04 #6240](https://github.com/kdlbs/kandev/pull/6240) at 1640bbdc1d42.
Final acceptance remains pending. Reconcile R04 changes before implementation
and repeat checks on the R05 stack. R05 publishes first after #6244. Only
target R05's eventual head with separate publication authority.

## Work orders

- [ ] [Task 01. Verify recovery and approval freshness](task-01-recovery.md)

## Verification results

Pending. Design-time baseline checks do not certify the extended assertions.

## Risks

A cached receipt can hide an authorization error. Memory-only status checks
can miss a persisted failure. A passing fixture cannot establish OS isolation,
actor or session enforcement on other paths, or recovery during a blocked UI.
Keep existing CI and release gates intact. No required local check moves to CI.
