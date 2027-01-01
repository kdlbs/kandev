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

Removed the duplicate static Go race conformance step; complete inventory requires exactly one owning shard; ordinary owning shard validates four required tests, required SQLite roots and descendants, harness child and manifest tag; the owning normal shard also validates one pass for the exact durable retention stress test; poisoned job excludes only the exact durable retention stress case while normal flow retains direct positive coverage.

```json
[
  {
    "id": "backend-contract",
    "attempt": 1,
    "revision": "review fixup separation of Go stderr from JSON evidence and Python catalog drift guard on 2026-12-19 audit implementation",
    "digest": "19a8a3062094b71419b68ba580106c6a55ea61bf77b46d6a6550e9b4899e5d45",
    "observed": "All four shards reject absent/duplicate storeconformance inventory and require the deterministic partition owner; real static and full-shard JSONL validate exit 0 with required SQLite roots, base/capability descendants (307 child events), harness engine-behavior and historical tag. Omitted/skipped task/crud and capability descendants fail; absent package/owner events, malformed/exit/duplicate cases fail. Review fixup redirects go test stderr to an uploaded diagnostics log, preserves exit propagation, accepts stderr download diagnostics without polluting JSONL, and compares workflow/test SQLite expectations against requiredstores.Catalog(); 8 targeted contract tests passed (including catalog guard and stderr-noise fixture). Prior full contract 30/30, 9 go-cache tests and 82.15s normal retention run passed; cache policy unchanged.",
    "verdict": "pass",
    "evidence": [
      "docs/plans/verification-efficiency/evidence/task-05/backend-contract.txt"
    ],
    "sha256": {
      "docs/plans/verification-efficiency/evidence/task-05/backend-contract.txt": "d7f425ac33caadb618451f3fd2f607bbdb023ca931c07a7012ee8a10d3b6cb8d"
    }
  },
  {
    "id": "backend-contract",
    "attempt": 2,
    "revision": "review fixup requires normal owning shard durable retention pass evidence on 2026-12-20 audit implementation",
    "digest": "a6e210173f7fc6b5aa415a409577f5b2741c0cb74373dc056e7738ff8b441b1c",
    "observed": "Run tests requires the durable retention process package exactly once in inventory and verifies the deterministic owner shard. The owning normal shard JSONL validator requires one owning package pass and exactly one pass for TestDurableDeliveryDefaultRetentionExceedsFormerStreamLimit; missing, skipped, duplicate, malformed or failed evidence fails closed. Full workflow contract suite passed 33/33 including retention validator cases, missing retention package inventory rejection on all shards, retention owner allocation and shell fixture execution; check-workflows.py, list-docs validate and spec lint passed.",
    "resolution": "Prior attempt covered only storeconformance package evidence; the normal shard now also requires the exact durable retention test pass before relying on the poisoned-job exclusion.",
    "verdict": "pass",
    "evidence": [
      "docs/plans/verification-efficiency/evidence/task-05/backend-contract.txt"
    ],
    "sha256": {
      "docs/plans/verification-efficiency/evidence/task-05/backend-contract.txt": "9cd5a9cbc3e272a3f09ec5bca350963aead3d6d0515d797b47c7086c891fff2f"
    }
  }
]
```
