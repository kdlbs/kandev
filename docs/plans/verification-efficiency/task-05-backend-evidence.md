---
id: "05-backend-evidence"
specification_version: 1
title: "Require backend evidence before retiring repeat executions"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-CI-PERFORMANCE-012
acceptance_criteria:
  - AC-PLATFORM-CI-PERFORMANCE-012.5
  - AC-PLATFORM-CI-PERFORMANCE-012.7
system_design:
  - ../../specs/platform/system-design/verification-efficiency.md
---

# Task 05 — Require backend evidence before retiring repeat executions

## Summary

Missing required package evidence, skipped SQLite work, malformed output, cancellation or test failure cannot produce a green backend gate.

## In scope

Replace the static duplicate only after comparing the uninstrumented catalog selection to race and atomic coverage output. Require exactly one shard to own the package. Check complete original JSONL in the owning shard and preserve pipe failures, report uploads and SQL guard. Update test_sql_guard_and_local_conformance_are_explicit to exercise the replacement. Inspect the poisoned job and dependencies before excluding only TestDurableDeliveryDefaultRetentionExceedsFormerStreamLimit there. Require its normal shard pass first. Inspect existing Go lint cache restore/save keys and time separately. Leave cache policy unchanged without measured evidence.

## Out of scope

Removing the stress boundary, dropping new ambient tests by allowlist, changing PostgreSQL 16/18, native Windows, repository cohorts, credentials, permissions or lint scope.

## Acceptance

- Missing required package evidence, skipped SQLite work, malformed output, cancellation or test failure cannot produce a green backend gate.
- Preserve any distinct execution mode. Record precisely which repetitions remain, their rationale and observed cache state.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".github/workflows/backend-tests.yml",
    ".github/scripts/backend-tests-workflow-contract_test.py",
    ".github/scripts/go-cache-identity.mjs",
    ".github/scripts/go-cache-identity.test.mjs",
    "apps/backend/internal/persistence/storeconformance/suite_test.go",
    "apps/backend/internal/persistence/storeconformance/upgrade_test.go",
    "apps/backend/internal/agentctl/server/process/durable_detached_output_test.go"
  ],
  "scenarios": [
    {
      "id": "backend-contract",
      "ac": [
        "AC-PLATFORM-CI-PERFORMANCE-012.5",
        "AC-PLATFORM-CI-PERFORMANCE-012.7"
      ],
      "owner": "05-backend-evidence",
      "setup": "Use valid and corrupted native JSONL fixtures and the existing four-shard selector.",
      "action": "Remove a required child, replace it with a skip, duplicate an owner, inject a failing exit and add an unrelated new process case.",
      "expected": "Every missing or failed requirement blocks success. Unrelated new process cases still run with poisoned variables.",
      "check": "Extend and run the workflow contract tests below. Check real normal evidence against the previous static selection and report retained jobs if equivalence is unproved.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    }
  ]
}
```

## Verification

Run from the repository root with the plan prerequisites. Preserve before and after results and the exact changed identities.

```bash
set -eu
proof=$(mktemp -d)
printf '%s\n' "$proof"
python3 .github/scripts/backend-tests-workflow-contract_test.py
node --test .github/scripts/go-cache-identity.test.mjs
(cd apps/backend && go test -trimpath -race -run '^(TestStoreCatalogCompleteness|TestStoreConformance|TestUpgradeFixtureManifest|TestPreviousStableUpgrade)$' ./internal/persistence/storeconformance -json > "$proof/static.jsonl")
(cd apps/backend && go test -trimpath -race -covermode=atomic -coverprofile="$proof/store.out" -json ./internal/persistence/storeconformance > "$proof/shard.jsonl")
(cd apps/backend && go test -trimpath -race -run '^TestDurableDeliveryDefaultRetentionExceedsFormerStreamLimit$' -json ./internal/agentctl/server/process > "$proof/retention.jsonl")
git diff --check
```

## Files likely touched

- `.github/workflows/backend-tests.yml`
- `.github/scripts/backend-tests-workflow-contract_test.py`
- `.github/scripts/go-cache-identity.mjs`
- `.github/scripts/go-cache-identity.test.mjs`
- `apps/backend/internal/persistence/storeconformance/suite_test.go`
- `apps/backend/internal/persistence/storeconformance/upgrade_test.go`
- `apps/backend/internal/agentctl/server/process/durable_detached_output_test.go`

## Dependencies

None

## Risks

Parent passes can hide missing SQLite children. Use the actual historical tag from the current fixture. Preserve benign PostgreSQL skips only in the no-DSN cohort. Keep large logs private.

## Parallelism

sequential

## Inputs

[Requirement 012](../../specs/platform/requirements/ci-performance.md) and [verification design](../../specs/platform/system-design/verification-efficiency.md). The scenario inputs include read-only controls.

## Results

Removed the duplicate static Go race conformance step; ordinary owning shard validates complete JSONL for four required tests and required SQLite children; poisoned job excludes only the exact durable retention stress test.

```json
[
  {
    "id": "backend-contract",
    "attempt": 1,
    "revision": "post-push workflow indentation correction on 2026-12-19 audit implementation",
    "digest": "9999bed2c56fcc1e18bc04cb5f2db20e0af848afc4d7f1e146049ae347f45615",
    "observed": "Real static and full-shard JSONL (race + atomic coverage) both validate: four required tests pass once, all required SQLite children pass (307 events), no missing/skipped SQLite or changed outcomes; pgx no-DSN skips allowed. After correcting embedded YAML block-scalar indentation, 29 contract tests passed, YAML bash -n passed, both native JSONL proofs revalidated exit 0, 9 go-cache tests passed; retention test passed in 82.15s; cache policy unchanged.",
    "verdict": "pass",
    "evidence": [
      "docs/plans/verification-efficiency/evidence/task-05/backend-contract.txt"
    ],
    "sha256": {
      "docs/plans/verification-efficiency/evidence/task-05/backend-contract.txt": "1ecb6d1c02ad746290771dac9487f6be7eae98a29562d08ba581068a3780044c"
    }
  }
]
```
