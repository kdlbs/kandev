---
id: "01-recovery"
specification_version: 1
title: "Verify recovery and approval freshness"
status: pending
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLUGINS-TRUSTED-RECOVERY-001
acceptance_criteria:
  - AC-PLUGINS-TRUSTED-RECOVERY-001.1
  - AC-PLUGINS-TRUSTED-RECOVERY-001.2
  - AC-PLUGINS-TRUSTED-RECOVERY-001.3
  - AC-PLUGINS-TRUSTED-RECOVERY-001.4
  - AC-PLUGINS-TRUSTED-RECOVERY-001.5
system_design:
  - ../../specs/plugins/system-design/trusted-recovery.md
---

# Task 01. Verify recovery and approval freshness

## Summary

Pin the supported recovery boundary with existing local fixtures. Test the
authorization transition first and retain independent proof of each runtime.

## In scope

Extend the exact admission and enable cases listed in the plan. Reuse loader
and supervisor coverage. Reconcile the support policy with the tested paths.

## Out of scope

Production changes, new permissions, hostile samples, real external processes,
UI or E2E changes and claims of confinement.

## Acceptance

- Denied fresh commands leave the writer untouched and current authority works.
- Disk and service agree after retry. Supervisor and loader limits remain intact.
- The policy identifies unsupported execution and release prerequisites.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/plugins/host_exact.go",
    "apps/backend/internal/plugins/host_exact_test.go",
    "apps/backend/internal/plugins/approval_service.go",
    "apps/backend/internal/plugins/approval_store.go",
    "apps/backend/internal/plugins/state/command_store.go",
    "apps/backend/internal/plugins/service_lifecycle.go",
    "apps/backend/internal/plugins/service_install.go",
    "apps/backend/internal/plugins/service_test.go",
    "apps/backend/internal/plugins/store/fs_store.go",
    "apps/backend/internal/plugins/runtime/process.go",
    "apps/backend/internal/plugins/runtime/process_test.go",
    "apps/web/lib/plugins/host.ts",
    "apps/web/lib/plugins/registry.ts",
    "apps/web/lib/plugins/host-lifecycle.test.ts",
    "docs/decisions/2026-12-25-plugin-replacement-boundaries.md"
  ],
  "scenarios": [
    {
      "id":"fresh-authority","owner":"01-recovery","ac":["AC-PLUGINS-TRUSTED-RECOVERY-001.4"],
      "risk":"high","cadence":"early","surfaces":[],
      "setup":"Grant exact task writes to installation A in workspace A with a counting writer.",
      "action":"Use fresh commands in unapproved B, after revocation in A, then with old and current revisions after regrant in A.",
      "expected":"Missing, revoked and stale approvals deny without writer calls. Current revision applies once.",
      "check":"TestExactHostAdmission and TestExactHostAdmissionSerializesApprovalRevocation with writer counts and command statuses"
    },
    {
      "id":"enable-retry","owner":"01-recovery","ac":["AC-PLUGINS-TRUSTED-RECOVERY-001.2"],"surfaces":[],
      "setup":"Disable a test installation with writable temporary storage.",
      "action":"Fail fake start, reread disk, clear the fixture error, explicitly enable and reread disk again.",
      "expected":"Error with diagnostic and timestamp becomes active with both fields cleared in service and store.",
      "check":"TestServiceEnableFailurePersistsDiagnosticAndSuccessfulRetryClearsIt with FSStore.Get after each transition"
    },
    {
      "id":"bounded-restart","owner":"01-recovery","ac":["AC-PLUGINS-TRUSTED-RECOVERY-001.3"],"surfaces":[],
      "setup":"Use process fixture with three allowed attempts and fake spawn.",
      "action":"Exhaust retries and separately stop during backoff.",
      "expected":"Three failed attempts with exhaustion notification, zero spawns on stop.",
      "check":"Both selected TestProcess_HandleFailureAndRestart cases with spawn counters"
    },
    {
      "id":"publication","owner":"01-recovery","ac":["AC-PLUGINS-TRUSTED-RECOVERY-001.1"],"surfaces":[],
      "setup":"Use the loader fake importer with a ready view and a separate deferred initializer.",
      "action":"Reject invalid and throwing replacements and release the deferred initializer after timeout.",
      "expected":"Previous contribution remains ready on rejection and late navigation entry stays absent.",
      "check":"host-lifecycle.test.ts registry identity, lifecycle and late registration assertions"
    },
    {
      "id":"support-policy","owner":"01-recovery","ac":["AC-PLUGINS-TRUSTED-RECOVERY-001.5"],"surfaces":[],
      "setup":"Open the final R04 audit, paired design and tested source.",
      "action":"Compare trust tiers and release gates to loader, supervisor and exact admission outcomes.",
      "expected":"Each tier names authority and recovery limits. No ambient confinement or untrusted distribution support is implied.",
      "check":"Record a per-tier source and limitation checklist using the inspection below"
    }
  ]
}
```

## Verification

Run from the root. Install dependencies in a fresh checkout. Run admission
first before relying on recovery. Use distinct request and idempotency IDs
for each transition, valid task inputs and the same manifest. Check denial
reasons and writer count deltas so replay or invalid input cannot mask a
stale grant. Keep the existing successful replay and conflict assertions.
Repeat on the integrated candidate if inputs change.

```bash
set -e
(cd apps && pnpm install --frozen-lockfile)
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -v -run '^(TestExactHostAdmission|TestExactHostAdmissionSerializesApprovalRevocation|TestServiceEnableFailurePersistsDiagnosticAndSuccessfulRetryClearsIt|TestProcess_HandleFailureAndRestart_GivesUpAfterMaxAttempts|TestProcess_HandleFailureAndRestart_StopDuringBackoffSkipsSpawn)$' ./internal/plugins ./internal/plugins/runtime)
(cd apps/web && pnpm exec vitest run lib/plugins/host-lifecycle.test.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.test.py
python3 scripts/lint-spec-files.py --all
git diff --check
```

For support-policy, record the host fallback owner, trusted browser and
native ambient access, and untrusted exclusions against the audit. Check
that provenance, confinement, budgets, authorization and independent startup
remain release gates. Save private test output and the signed-off inspection
notes with revision and hashes per scenario. No visual behavior changes.

## Files likely touched

- `apps/backend/internal/plugins/host_exact_test.go`
- `apps/backend/internal/plugins/service_test.go`

## Dependencies

No preceding order. Require explicit implementation authority and reconcile
the R04 dependency with the coordinator before starting.

## Risks

A failed positive control invalidates denial evidence. If behavior contradicts
the policy, preserve the failure and report the gap before any runtime work.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/plugins/requirements/trusted-recovery.md),
[design](../../specs/plugins/system-design/trusted-recovery.md) and the existing
fixtures listed above.

## Results

Pending.
