---
id: "05-cell-ownership"
specification_version: 1
title: "Gate future cell ownership on consumer equivalence"
status: pending
wave: 5
depends_on: ["04-comparison"]
finishes_after: []
plan: plan.md
requirements:
  - REQ-CI-SSO-002
acceptance_criteria:
  - AC-CI-SSO-002.1
  - AC-CI-SSO-002.2
system_design:
  - ../../specs/ci/system-design/sso-integration-verification.md
---

# Task 05 – Gate future cell ownership on consumer equivalence

## Summary

Keep the current ten-cell behavior while reconciling every consumer of the
[ten-cell contract](cell-contract-inventory.md). This order does not select a
45-cell or 75-cell target. It can propose a future fixed shard set only after
all owners accept the exact evidence and fingerprint contract.

## In scope

Inventory of all current consumers, historical evidence, strict unsharded and
fixed-shard verification, cross-job reconciliation in the SSO verdict, consumer
wording, Order 06 prerequisite fingerprints and receipt migration.

## Out of scope

Changing what a cell checks, rewriting historical evidence, and Order 06
implementation.

## Acceptance

- Team SSO orders 01–05, binary rollback and core 06 owners accept one exact
  revised contract and its input fingerprints before any job runs fewer than
  ten cells.
- Unsharded verification remains strict at ten cells. A fixed, versioned shard
  manifest and the full verdict reject missing, duplicate, stale, wrong-engine
  and wrong-attempt shards; the final target set is exactly the owner-approved
  contract rather than a preselected total.
- Historical ten-cell reports remain intact and any affected receipts are
  refreshed only with new, equivalent evidence.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".github/workflows/sso-account-lifecycle-validation.yml",
    ".github/scripts/sso-test-results.py",
    ".github/scripts/sso_test_results_test.py",
    "apps/backend/internal/backendapp/sso_upgrade_cells_test.go"
  ],
  "scenarios": [
    {
      "id": "cell-ownership-migration",
      "ac": [
        "AC-CI-SSO-002.1",
        "AC-CI-SSO-002.2"
      ],
      "owner": "05-cell-ownership",
      "setup": "Owner-approved revised contract and fingerprints, retained historical ten-cell reports, and a fixed expected shard manifest.",
      "action": "Prove cell equivalence under the accepted shard split, run strict per-shard and full-verdict reconciliation, and remove, duplicate or relabel a shard, cell, engine or attempt.",
      "expected": "Unsharded verification remains strict at ten. Only the exact owner-approved shard set passes the verdict; the prior ten-cell reports remain readable.",
      "check": "Run checker shard cases and one separately authorized hosted equivalence run with cross-job reconciliation.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early",
      "verification_kind": "hosted",
      "prerequisites": [
        "Consumer owners' acceptance",
        "Historical ten-cell evidence inventory",
        "Strict unsharded, shard and full-verdict contract",
        "Order 06 freeze finished or rebaselined on exact input fingerprints",
        "Explicit user authorization for hosted equivalence proof"
      ]
    }
  ]
}
```

## Verification

```bash
PYTHONDONTWRITEBYTECODE=1 python3 .github/scripts/sso_test_results_test.py
python3 scripts/check-workflows.py .github/workflows/sso-account-lifecycle-validation.yml
python3 scripts/plan.py validate docs/plans/team-sso
python3 scripts/plan.py validate docs/plans/sso-binary-rollback
```

## Files likely touched

- `.github/workflows/sso-account-lifecycle-validation.yml`
- `.github/scripts/sso-test-results.py`
- `.github/scripts/sso_test_results_test.py`
- `apps/backend/internal/backendapp/sso_upgrade_cells_test.go`
- `docs/plans/team-sso/**`, `docs/plans/sso-binary-rollback/**` (with their owners)

## Dependencies

`04-comparison`

## Risks

A job-result verdict cannot detect a missing shard. Some SQLite behavior could
depend on the job environment.

## Parallelism

`sequential`

## Inputs

- [Cell contract inventory](cell-contract-inventory.md) and the paired CI design.

## Results

Pending.
