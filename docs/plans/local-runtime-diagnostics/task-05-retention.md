---
id: "05-retention"
specification_version: 1
title: "Bound SQLite retention scans"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLATFORM-LOCAL-RUNTIME-001
acceptance_criteria:
  - AC-PLATFORM-LOCAL-RUNTIME-001.5
system_design:
  - ../../specs/platform/system-design/local-runtime-diagnostics.md
---

# Task 05: Bound SQLite retention scans

## Summary

Both scans make forward progress within the existing budget on the measured fixture. Restart skips no eligible rows and leaves protected data intact.

## In scope

Capture EXPLAIN QUERY PLAN and rows visited for both queries. Restrict work to ordered indexed windows before expensive checks where equivalent. Preserve eligibility predicates, batch limits, cursor order and transactional progress. Roll back interrupted writes. Compare ten matched runs and foreground writer latency.

## Out of scope

Live instance mutations, global timeout increases and unrelated refactors.

## Acceptance

- AC-PLATFORM-LOCAL-RUNTIME-001.5 must hold under the scenario below.
- Preserve the negative control and record the before and after results.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_compaction_cache_test.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_candidates.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_discovery.go",
    "apps/backend/internal/task/deliveryretention/worker_batches.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_budget_test.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_scan_support_test.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_scan_test.go"
  ],
  "scenarios": [
    {
      "id": "retention",
      "ac": [
        "AC-PLATFORM-LOCAL-RUNTIME-001.5"
      ],
      "owner": "05-retention",
      "setup": "Seed many protected streams, sparse eligible rows and an interrupted batch",
      "action": "Compare discovery and candidate query plans, force a timeout, reopen the database and drain eligible work",
      "expected": "Both scans make forward progress within the existing budget on the measured fixture. Restart skips no eligible rows and leaves protected data intact.",
      "check": "(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'TestRetentionScanProgress|TestDeliveryRetentionWorkerDeadlineBatchLimit|TestDeliveryRetentionStorageCompaction|TestDeliveryRetentionPublicWorkBudget' ./internal/task/repository/sqlite ./internal/task/deliveryretention)",
      "surfaces": []
    }
  ]
}
```

## Verification

Run the exact-selection and cached-statement cases on SQLite and PostgreSQL 16 under the race detector. Each invocation uses a bounded fixture deadline. The public deadline test still exercises the production budget.

Seed many protected streams, sparse eligible rows and an interrupted batch. Compare discovery and candidate query plans, force a timeout, reopen the database and drain eligible work. Both scans make forward progress within the existing budget on the measured fixture. Restart skips no eligible rows and leaves protected data intact.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'TestRetentionScanProgress|TestDeliveryRetentionWorkerDeadlineBatchLimit|TestDeliveryRetentionStorageCompaction|TestDeliveryRetentionPublicWorkBudget' ./internal/task/repository/sqlite ./internal/task/deliveryretention)
(cd apps/backend && KANDEV_RETENTION_SCAN_BENCHMARK=1 go test -trimpath -tags fts5 -count=1 -run 'TestRetentionScanProgress|TestDeliveryRetentionWorkerDeadlineBatchLimit' ./internal/task/repository/sqlite ./internal/task/deliveryretention -v)
```

Save the failing baseline and passing assertions. Verify at the service boundary. No rendered surface changes. Confirm the named tests execute. Record any new inputs before collecting final evidence.

## Files likely touched

- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_candidates.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_discovery.go`
- `apps/backend/internal/task/deliveryretention/worker_batches.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_budget_test.go`

## Dependencies

None.

## Risks

Skipping protected or eligible events across a cursor boundary. Exercise the paired failure case before accepting the change.

## Parallelism

Independent. Run managed browser projects sequentially.

## Inputs

[REQ-PLATFORM-LOCAL-RUNTIME-001](../../specs/platform/requirements/local-runtime-diagnostics.md) and [control flow](../../specs/platform/system-design/local-runtime-diagnostics.md).

## Results

```json
[
  {
    "id": "retention",
    "attempt": 1,
    "revision": "3044a5a369 + working tree",
    "digest": "bc74da5e283e365931b3a6df0918e424eaf02b77374cef65b874c455593eaf22",
    "observed": "The scans used idx_agent_delivery_inbox_retention_eligible for compaction discovery (200 rows), idx_agent_delivery_inbox_retention_receipts with cursor primary-key lookups (400 rows), and bounded candidate primary-key lookups (2,600 rows for 200 candidates). The 250 ms post-progress deadline rolled back the discovery vector; reopening drained all eligible rows and retained protected payloads and receipts. Ten runs seeded 4,000 protected streams and 16 eligible rows per scan, drained in 80 batches with one frontier wrap, and measured total p50/p95 472.1/522.3 ms, batch p50/p95 5.65/8.94 ms, and writer p50/p95 3.87/5.48 ms. Existing indexes and candidate bounds met the measured scenario, so no production SQL change was justified.",
    "evidence": [
      ".local-proof/05/retention-scan-small-final.log",
      ".local-proof/05/retention-scan-final-check.log",
      ".local-proof/05/retention-scan-matched.log",
      ".local-proof/05/retention-lint.log"
    ],
    "sha256": {
      ".local-proof/05/retention-scan-small-final.log": "9e268e5bba51131ea5aade478efbd47af392717941ab919db7c454c3f55ab48f",
      ".local-proof/05/retention-scan-final-check.log": "3a8f218857585494906a47f097ca68b1bb183175b473f8a8251039dfcf3987aa",
      ".local-proof/05/retention-scan-matched.log": "80da98434deb3af158c0156d89875a75a2d31577816ab5aafc96bfc8e8c237b2",
      ".local-proof/05/retention-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "The scan correctness and service-boundary checks passed, and the benchmark confirms bounded progress and foreground latency. Retained the existing production SQL because no query change was warranted by the measured fixture."
  },
  {
    "id": "retention",
    "attempt": 2,
    "revision": "3044a5a369 + working tree",
    "digest": "4593af4ebcd4990ae5b823f7b372a6ee916e564b207e3cdbc6a3a49985926ff8",
    "observed": "The final default check and opt-in ten-run benchmark passed. Discovery used the expected ordered partial indexes; the forced deadline rolled back its progress vector and restart drained all eligible rows while preserving protected payloads and receipts. Ten runs each drained 80 batches with one frontier wrap; total drain p50/p95 was 472.1/522.3 ms, batch p50/p95 5.65/8.94 ms, and writer p50/p95 3.87/5.48 ms. Scoped lint reported zero issues.",
    "evidence": [
      ".local-proof/05/retention-scan-final-check.log",
      ".local-proof/05/retention-scan-matched.log",
      ".local-proof/05/retention-lint.log"
    ],
    "sha256": {
      ".local-proof/05/retention-scan-final-check.log": "3a8f218857585494906a47f097ca68b1bb183175b473f8a8251039dfcf3987aa",
      ".local-proof/05/retention-scan-matched.log": "80da98434deb3af158c0156d89875a75a2d31577816ab5aafc96bfc8e8c237b2",
      ".local-proof/05/retention-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "Final verification reconfirmed bounded scan progress, restart correctness and the foreground writer budget; no SQL production change was justified."
  },
  {
    "id": "retention",
    "attempt": 3,
    "revision": "6b7d24416e517aa8f067a2af304a576becd210ef",
    "digest": "47113ef98d280a5253a452bcd37149193d5243fe643f217ea9e5821ffff350a2",
    "observed": "Sparse retention drained and rollback preserved the protected records.",
    "evidence": [
      ".local-proof/final/05.log"
    ],
    "sha256": {
      ".local-proof/final/05.log": "47907ff82e88b95105e040487c7778afa31b8b5954cb82d727f9d3c07ec01600"
    },
    "verdict": "pass",
    "resolution": "Rechecked after integrating main and addressing PR review findings."
  },
  {
    "id": "retention",
    "attempt": 4,
    "revision": "4ca2a3334478429e36b0c78fcdb7a09682cd7132",
    "digest": "f8d590c57cc69d712b775166485fe683253ab4217ede802397fd4a0f4ff21eb2",
    "observed": "The compaction fixture verified exact row selection and prepared statement reuse on SQLite and PostgreSQL 16 under the race detector. Its independent deadline allowed the transaction to commit. Public timeout, rollback, and sparse retention tests also passed.",
    "evidence": [
      ".local-proof/fixup/pg1-local-after.log"
    ],
    "sha256": {
      ".local-proof/fixup/pg1-local-after.log": "c68c7267f1c19a248c5d7d425e9dcee1909af912fe250cbd705769b79cb94bbe"
    },
    "verdict": "pass",
    "resolution": "Separated the CI compaction fixture from the production work budget."
  }
]
```
