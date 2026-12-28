---
id: 03-publish
specification_version: 1
title: Publish old and new owners together
status: done
wave: 3
depends_on: [02-retain]
finishes_after: []
plan: plan.md
requirements:
  - REQ-COSTS-USAGE-HISTORY-004
acceptance_criteria:
  - AC-COSTS-USAGE-HISTORY-004.7
  - AC-COSTS-USAGE-HISTORY-004.8
  - AC-COSTS-USAGE-HISTORY-004.9
system_design:
  - ../../specs/costs/system-design/codex-usage-ownership.md
---

# Task 03. Publish old and new owners together

## Summary

Resolve overlapping keys across all retained candidates and publish replacements for losing and gaining owners in one visible generation.

## In scope

Reuse revision checks, supersession, projection generations and erasure fences. Support an empty losing group only with complete replacement proof. Recompute affected winners by reverse lookup. Preserve exact model and provider coverage, costs and independent native evidence.

## Out of scope

Release publication, changed attribution policy, layout changes and live database edits.

## Acceptance

- Reports never show two owners or a missing credit during transfer. An empty loser retires only on complete evidence. Independent usage and unresolved history survive.
- Read the old and new generations through summary, daily and session queries and inspect receipts and tombstones. Compare SQLite and PostgreSQL after crash recovery and projection rebuild.

- After session completion creates a new binding for the same transcript and attribution, preserve the original claims and use the new grant for publication. Test newly added daily coverage after the old grant is removed, then compact and publish again without duplicating lifetime totals.
- An idle compaction pass checks each claim source once. `TestUsageOwnershipIdleCompactionStaysFastWithManyClaims` covers 60,000 current claims from 150 sources with stale SQLite statistics and retains every claim.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_review_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_publish.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_publish_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_winner_materialization_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_current_fixture_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_source_adoption_fixture_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_aggregate.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_aggregate_publish.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_aggregate_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_compact.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_compact_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_inventory_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_legacy.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_legacy_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_runtime_repro_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_contract.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_schema.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_stage.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_seal.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_projection_reconcile.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_targets.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_contract_schema.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_snapshot_validate.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_snapshot_validation_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_snapshot_retention.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_snapshot_retention_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_erasure.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_erasure_test.go",
    "apps/backend/internal/analytics/service/usage_history_ownership.go",
    "apps/backend/internal/plugins/host_usage_ownership.go",
    "apps/backend/internal/plugins/host_usage_ownership_test.go",
    "apps/backend/internal/persistence/requiredstores/catalog.go",
    "apps/backend/internal/persistence/storeconformance/testdata/upgrades/v0.93.0/manifest.json",
    "pluginsdk/proto/kandev/plugin/v1/plugin.proto",
    "pluginsdk/proto/kandev/plugin/v1/plugin.pb.go",
    "pluginsdk/proto/kandev/plugin/v1/plugin_grpc.pb.go",
    "pluginsdk/usage_ownership.go",
    "pluginsdk/host_usage_ownership.go",
    "docs/public/plugins-authoring.md",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_contract_admission.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_contract_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_contract_provenance_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_identity.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_index.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_report_aggregate.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_report_partial_cost_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_test.go",
    "docs/specs/costs/system-design/token-usage.md"
  ],
  "scenarios": [
    {
      "id": "publish",
      "owner": "03-publish",
      "ac": [
        "AC-COSTS-USAGE-HISTORY-004.7",
        "AC-COSTS-USAGE-HISTORY-004.8",
        "AC-COSTS-USAGE-HISTORY-004.9"
      ],
      "setup": "Publish a later-ranked source, then stage an earlier-ranked source with a shared key and a distinct key, plus an unreadable source with retained keyed and keyless history. Add a native control and aliases of one transcript.",
      "action": "Seal a complete ownership generation that moves the shared claim, preserves unreadable rows, proves a final empty loser, checks date coverage after winner selection, and includes a range-only PRESERVE. For explicit legacy reconstruction, require the exact pending-import snapshot pin. Attempt publication with a stale grant and an erasure fence, remove or mismatch the pending pin, inject an atomic publication failure, retry, and replay the committed receipt.",
      "expected": "The complete generation transfers the shared key once, retains each proven distinct/keyless claim, leaves aliases and ambiguous work without invented task or session attribution, keeps lifetime usage when a winning claim is outside daily coverage, never promotes an out-of-range loser, retains the native control, and tombstones the empty loser only after complete proof. Stale authorization, erasure state, absent or mismatched import pins publish nothing; failed publication is invisible and retry commits once while atomically promoting the pending snapshot and preserving the previous current pin until commit.",
      "check": "Read summary, daily, and session projections before and after commit; inspect committed output references, tombstones, generation receipts, scope generation, and import snapshot pins. Run the publication and retention cases on SQLite and PostgreSQL 18.6, then run all backend packages with PostgreSQL DSN unset.",
      "surfaces": []
    }
  ]
}
```

## Verification

Follow [setup and evidence](plan.md#verification). Exercise every action above. Capture the first failing assertion and the corrected result independently of any aggregate success status.

```bash
TMPDIR=/tmp GOMAXPROCS=2 go test -p=2 ./internal/analytics/repository/sqlite -run '^(TestUsageOwnershipPublicationMovesClaimsAndRetainsCompleteHistory|TestUsageOwnershipPublicationLeavesAmbiguousAliasesUnallocated|TestOwnershipClaimCoverageUsesInclusiveSourceCalendarDays|TestUsageOwnershipPublicationRejectsStaleGrant|TestUsageOwnershipPublicationRejectsErasureFence|TestUsageOwnershipPublicationPreservesRevokedSource|TestUsageOwnershipPublicationRecoversAfterAtomicFailure)$' -count=1
# With KANDEV_TEST_POSTGRES_DSN loaded from the restricted disposable PostgreSQL 18.6 DSN file:
TMPDIR=/tmp GOMAXPROCS=2 go test -p=2 ./internal/analytics/repository/sqlite -run '^(TestUsageOwnershipPostgresPublicationMovesClaimsAndRetainsCompleteHistory|TestUsageOwnershipPostgresPublicationLeavesAmbiguousAliasesUnallocated|TestUsageOwnershipPostgresPublicationRejectsStaleGrant|TestUsageOwnershipPostgresPublicationRejectsErasureFence|TestUsageOwnershipPostgresPublicationPreservesRevokedSource|TestUsageOwnershipPostgresPublicationRecoversAfterAtomicFailure)$' -count=1
env -u KANDEV_TEST_POSTGRES_DSN TMPDIR=/tmp GOMAXPROCS=2 make -C apps/backend test
GOCACHE=<private /tmp cache> TMPDIR=/tmp GOMAXPROCS=2 bash scripts/lint-go-changed \
  apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_publish.go \
  apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_publish_test.go \
  apps/backend/internal/analytics/repository/sqlite/usage_history_contract.go \
  apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_schema.go \
  apps/backend/internal/analytics/repository/sqlite/usage_history_erasure.go \
  apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_erasure_test.go
```

## Files likely touched

- `apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_publish.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_aggregate.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_publish_test.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_winner_materialization_test.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_current_fixture_test.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_source_adoption_fixture_test.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_contract.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_schema.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_erasure.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_erasure_test.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_targets.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_report_aggregate.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_report_partial_cost_test.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_test.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_contract_schema.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_snapshot_retention.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_snapshot_retention_test.go`

The scope above lists the separate plugin paths where applicable. Include new test files and generated contracts in the evidence inputs before finishing.

## Dependencies

02-retain

## Risks

Per-binding partial successes cannot implement the transfer. Preserve a consistent read generation throughout pagination and reject mixed-version state.

## Parallelism

sequential

## Inputs

Use the [ownership design](../../specs/costs/system-design/codex-usage-ownership.md), the [scale failure](../usage-import-reporting/evidence/04-scale/installed-scale-blocked.json) and the scenario inputs.

## Results

```json
[
  {
    "id": "publish",
    "attempt": 1,
    "revision": "a238eeaed126cea5fa21d28a21683375e23d9893-dirty",
    "digest": "2557c55981f12279eaaf3499f2f20f10a69e133925eeb5b726d252d9c45d7cca",
    "observed": "The first focused SQLite publication attempt could not resolve the committed output reference; the repository returned `published ownership output reference is missing`.",
    "evidence": [
      "~/.cache/kdev-control/runs/ownership-3ff2/task03-first-failure.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/ownership-3ff2/task03-first-failure.txt": "3ab673b32df23c1ef74ad874a0c99a79977021ca8ed302a56899fc5546129519"
    },
    "verdict": "fail"
  },
  {
    "id": "publish",
    "attempt": 2,
    "revision": "a238eeaed126cea5fa21d28a21683375e23d9893-dirty",
    "digest": "2557c55981f12279eaaf3499f2f20f10a69e133925eeb5b726d252d9c45d7cca",
    "observed": "Publication now commits all winners, output ownership rows, projection generations and the receipt atomically. The focused SQLite suite and PostgreSQL 18.6 parity suite passed. The full backend run passed the Task 03 repository package; its only failure was the unrelated `TestSidebarQueryMaximumInputMemory` test timing out at the default 10 minutes under concurrent load. That test passed in 5.706 seconds when rerun alone with the same cache and deadline. The initial shared-cache run lost build-cache artifacts across concurrent builds and was replaced by the private-cache run. Changed-Go lint passed with zero issues after publisher refactoring; a redundant post-run repeat was blocked by the repository guard because another task's linter was active.",
    "commands": [
      "TMPDIR=/root/.cache/kdev-control/runs/ownership-3ff2/tmp GOMAXPROCS=2 go test -p=2 ./internal/analytics/repository/sqlite -run '^(TestUsageOwnershipPublicationMovesClaimsAndRetainsCompleteHistory|TestUsageOwnershipPublicationLeavesAmbiguousAliasesUnallocated|TestOwnershipClaimCoverageUsesInclusiveSourceCalendarDays|TestUsageOwnershipPublicationRejectsStaleGrant|TestUsageOwnershipPublicationRejectsErasureFence|TestUsageOwnershipPublicationPreservesRevokedSource|TestUsageOwnershipPublicationRecoversAfterAtomicFailure)$' -count=1",
      "KANDEV_TEST_POSTGRES_DSN loaded from the restricted disposable PostgreSQL 18.6 DSN file; GOMAXPROCS=2 go test -p=2 ./internal/analytics/repository/sqlite -run '^(TestUsageOwnershipPostgresPublicationMovesClaimsAndRetainsCompleteHistory|TestUsageOwnershipPostgresPublicationLeavesAmbiguousAliasesUnallocated|TestUsageOwnershipPostgresPublicationRejectsStaleGrant|TestUsageOwnershipPostgresPublicationRejectsErasureFence|TestUsageOwnershipPostgresPublicationPreservesRevokedSource|TestUsageOwnershipPostgresPublicationRecoversAfterAtomicFailure)$' -count=1",
      "env -u KANDEV_TEST_POSTGRES_DSN GOCACHE=<private /tmp cache> TMPDIR=/tmp GOMAXPROCS=2 make -C apps/backend test",
      "GOCACHE=<same private /tmp cache> TMPDIR=/tmp GOMAXPROCS=2 go test -trimpath -tags fts5 -count=1 -run '^TestSidebarQueryMaximumInputMemory$' ./internal/task/repository/sqlite",
      "GOCACHE=<private /tmp cache> TMPDIR=/tmp GOMAXPROCS=2 bash scripts/lint-go-changed apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_publish.go apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_publish_test.go apps/backend/internal/analytics/repository/sqlite/usage_history_contract.go apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_schema.go apps/backend/internal/analytics/repository/sqlite/usage_history_erasure.go apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_erasure_test.go",
      "gofmt -l <Task 03 Go files> and git diff --check <Task 03 tracked files>"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/ownership-3ff2/task03-focused-sqlite.txt",
      "~/.cache/kdev-control/runs/ownership-3ff2/task03-focused-postgres.txt",
      "~/.cache/kdev-control/runs/ownership-3ff2/task03-backend-package.txt",
      "~/.cache/kdev-control/runs/ownership-3ff2/task03-full-backend-private-cache.txt",
      "~/.cache/kdev-control/runs/ownership-3ff2/task03-sidebar-memory-rerun.txt",
      "~/.cache/kdev-control/runs/ownership-3ff2/task03-full-backend-sqlite.txt",
      "~/.cache/kdev-control/runs/ownership-3ff2/task03-lint-go-changed.txt",
      "~/.cache/kdev-control/runs/ownership-3ff2/task03-lint-go-changed-first.txt",
      "~/.cache/kdev-control/runs/ownership-3ff2/task03-quality-checks.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/ownership-3ff2/task03-focused-sqlite.txt": "e499f1b24e6dfde0ae2bc0ca8d00d8195a07ee5e74ff616e868f4c3ad27a0c0b",
      "~/.cache/kdev-control/runs/ownership-3ff2/task03-focused-postgres.txt": "d93eded4d863cdf83ec35ec858a7dbf4506e3129bf7ea4c19558f344c019165c",
      "~/.cache/kdev-control/runs/ownership-3ff2/task03-backend-package.txt": "04d330a15b3181ef2d84013df6033a767677dc86ca6b1819fde53a5bf10a6537",
      "~/.cache/kdev-control/runs/ownership-3ff2/task03-full-backend-private-cache.txt": "9739a9802b84961f84b794325fd56e5fe94242c64266a85c783025da8859ef69",
      "~/.cache/kdev-control/runs/ownership-3ff2/task03-sidebar-memory-rerun.txt": "9dc16371545a66512818461ddca58d4c3c49b3d1c5784e91ae51ace6a121d8de",
      "~/.cache/kdev-control/runs/ownership-3ff2/task03-full-backend-sqlite.txt": "5b6b8b284be1e31f161d40e93713716dd9d7969d6b62471dc0f7df7961ad3150",
      "~/.cache/kdev-control/runs/ownership-3ff2/task03-lint-go-changed.txt": "f6b5f909a77907626b362ff8a8acfcffa4580d1afdc4ff20466fbe946186b1ad",
      "~/.cache/kdev-control/runs/ownership-3ff2/task03-lint-go-changed-first.txt": "816fac38a5c34c61651f2afb59bf7d5cf70b0f760a2662ce47ce0202442c204a",
      "~/.cache/kdev-control/runs/ownership-3ff2/task03-quality-checks.txt": "c85836c8767d02920127b5171c2823d65804464e5d0067e47c75e3f884d624c9"
    },
    "verdict": "pass",
    "resolution": "The missing output reference came from passing an already canonical collector identity through a lookup that prepended the collector prefix again. Passing the canonical identity fixed the lookup. SQLite publication tests and PostgreSQL 18.6 parity passed, covering transfer, empty-loser proof, aliases and unallocated ambiguous work, source-calendar coverage, stale authorization, erasure fencing, revoked-source copy-forward, atomic rollback/retry and receipt replay. The full backend run found only one unrelated 10-minute memory-test timeout amid concurrent builds; the isolated rerun passed under the same deadline. Changed-Go lint passed with zero issues after publisher refactoring; a redundant post-run repeat was blocked by the repository guard because another task's linter was active."
  },
  {
    "id": "publish",
    "attempt": 3,
    "revision": "a238eeaed126cea5fa21d28a21683375e23d9893-dirty",
    "digest": "b06fc5dead0233d3896dd03144b80021f8b262caa10ab84c2b5df493a2c5580a",
    "observed": "The first compaction regression dropped a latest claim after a second collector published in the same scope; legacy reconstruction accepted a dated row without coverage; and the cost regression returned estimated basis for an unpriced claim. Each issue now has a focused regression and passes on the corrected code.",
    "commands": [
      "GOCACHE=<private /tmp cache> TMPDIR=/tmp GOMAXPROCS=2 go test -trimpath -run '^TestUsageOwnership' ./internal/analytics/repository/sqlite -count=1",
      "KANDEV_TEST_POSTGRES_DSN loaded from the restricted disposable PostgreSQL 18.6 DSN file; GOCACHE=<private /tmp cache> TMPDIR=/tmp GOMAXPROCS=2 go test -trimpath -run '^TestUsageOwnershipPostgres' ./internal/analytics/repository/sqlite -count=1",
      "GOCACHE=<private /tmp cache> TMPDIR=/tmp GOMAXPROCS=2 bash scripts/lint-go-changed <three changed ownership publisher Go files>",
      "git diff --check",
      "gofmt -l <three changed ownership publisher Go files>"
    ],
    "evidence": [
      "docs/plans/codex-usage-ownership/evidence/03-publish-final-followup.json",
      "docs/plans/codex-usage-ownership/evidence/03-publish-cost-basis.json"
    ],
    "sha256": {
      "docs/plans/codex-usage-ownership/evidence/03-publish-final-followup.json": "85c85202c5ad63b2e7840db19f1cc78c4933d3790d468c202628b125c9cd0faa",
      "docs/plans/codex-usage-ownership/evidence/03-publish-cost-basis.json": "5e3c9a8cd59ddc2a7ec502b835590a6f1c3dfa5afb10a96191847d588c700dfb"
    },
    "verdict": "pass",
    "resolution": "Compaction retains the latest generation per collector in a shared scope; legacy reconstruction requires every dated prior row's source day and timezone in replacement coverage; and missing cost maps to unknown basis without provenance while numeric zero remains present. SQLite and PostgreSQL ownership suites passed, as did the targeted changed-Go linter. The corrected installed control completed all 8 sources and confirmed missing-cost basis and coverage; the separate full scale run is pending the visible unavailable-cost UI assertion."
  },
  {
    "id": "publish",
    "attempt": 4,
    "revision": "a238eeaed126cea5fa21d28a21683375e23d9893-dirty",
    "digest": "79decf3783c5da91019526a40762aabc21d9389724bdd6dc0257783f1f533f72",
    "observed": "The first regression run showed a sealed legacy reconstruction could publish with no import_pending pin: the test expected ErrUsageNotVisible but publication returned nil. Publication now fails closed on absent or mismatched pins and promotes the exact pending snapshot atomically on successful commit.",
    "commands": [
      "GOCACHE=/tmp/kdev-ownership-snapshot-gocache TMPDIR=/tmp GOMAXPROCS=2 go test -trimpath ./internal/analytics/repository/sqlite -run '^TestUsageOwnership' -count=1",
      "KANDEV_TEST_POSTGRES_DSN loaded from the restricted disposable PostgreSQL 18.6 DSN file; GOCACHE=/tmp/kdev-ownership-snapshot-gocache TMPDIR=/tmp GOMAXPROCS=2 go test -trimpath ./internal/analytics/repository/sqlite -run '^TestUsageOwnershipPostgres' -count=1",
      "GOCACHE=/tmp/kdev-ownership-snapshot-gocache TMPDIR=/tmp GOMAXPROCS=2 go test -race -trimpath ./internal/persistence/storeconformance -run '^TestPreviousStableUpgrade$' -count=1 -timeout=180s (KANDEV_TEST_POSTGRES_DSN loaded from the restricted disposable PostgreSQL 18.6 DSN file)",
      "GOCACHE=/tmp/kdev-ownership-snapshot-gocache TMPDIR=/tmp GOMAXPROCS=2 go run -trimpath ./cmd/sqlguard ./internal",
      "GOCACHE=/tmp/kdev-ownership-snapshot-gocache TMPDIR=/tmp GOMAXPROCS=2 bash scripts/lint-go-changed apps/backend/internal/analytics/repository/sqlite/usage_history_snapshot_retention.go apps/backend/internal/analytics/repository/sqlite/usage_history_snapshot_retention_test.go apps/backend/internal/analytics/repository/sqlite/usage_history_targets.go apps/backend/internal/analytics/repository/sqlite/usage_history_contract_schema.go apps/backend/internal/analytics/repository/sqlite/usage_history_erasure.go apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_publish.go apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_legacy_test.go apps/backend/internal/persistence/requiredstores/catalog.go",
      "gofmt -l apps/backend/internal/analytics/repository/sqlite/usage_history_snapshot_retention.go apps/backend/internal/analytics/repository/sqlite/usage_history_snapshot_retention_test.go apps/backend/internal/analytics/repository/sqlite/usage_history_targets.go apps/backend/internal/analytics/repository/sqlite/usage_history_contract_schema.go apps/backend/internal/analytics/repository/sqlite/usage_history_erasure.go apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_publish.go apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_legacy_test.go apps/backend/internal/persistence/requiredstores/catalog.go; git diff --check"
    ],
    "evidence": [
      "docs/plans/codex-usage-ownership/evidence/03-publish-snapshot-retention.json"
    ],
    "sha256": {
      "docs/plans/codex-usage-ownership/evidence/03-publish-snapshot-retention.json": "2dfab5821f6da53d5acde2cb4b4323af8863548fdf3cc0f522a113a922ecce93"
    },
    "verdict": "pass",
    "resolution": "Exact current-snapshot authorization is required before reconstruction publication. Missing or mismatched pending pins leave legacy observations and scope generation unchanged. An injected publication failure rolls back projection/output changes and keeps the previous import_current and new import_pending pins; retry commits, retires prior legacy observations, promotes pending to current, removes pending, and replays the same committed receipt. SQLite and PostgreSQL 18.6 ownership suites, upgrade race test, SQL guard, changed-Go lint, formatting and whitespace checks all pass."
  },
  {
    "id": "publish",
    "attempt": 5,
    "revision": "a238eeaed126cea5fa21d28a21683375e23d9893-dirty",
    "digest": "598e63b68b6c14334b25e307343c7a0caa186aa9cc322cdd0c909fb94e22fa8a",
    "observed": "The first realistic second-generation SQLite profile found an unindexed LEFT JOIN on a computed previous-winner identity. With 104,877 current claims and 104,877 prior winners, the first 500-row winner page had not returned after more than three minutes. The publisher now materializes previous winners once into a primary-keyed transaction table, materializes the complete winner set once, and pages that indexed result. A 324-source/104,877-claim benchmark measured 368.7 ms/op for first publication with no previous winners and 714.9 ms/op for repeat PRESERVE with all prior winners. The query plan searches prior by identity key, winner selection preserves keyed and keyless ties, cancellation rollback removes temporary tables, and focused SQLite and PostgreSQL 18.6 suites pass. The rebuilt installed control imported all 8 sources, committed its generation, exposed unavailable cost as null/missing in API and UI, and completed forced daily reconciliation with HTTP 200.",
    "commands": [
      "GOCACHE=/tmp/kdev-ownership-publish-gocache TMPDIR=/tmp GOMAXPROCS=2 go test -trimpath ./internal/analytics/repository/sqlite -run '^(TestUsageOwnershipWinnerMaterializationIndexesPriorIdentityAndKeepsTies|TestUsageOwnershipPublicationTempTablesAreRemovedAfterCancellation)$' -bench '^BenchmarkUsageOwnershipWinnerMaterialization324Sources105kClaims$' -benchtime=1x -count=1 -v",
      "GOCACHE=/tmp/kdev-ownership-publish-gocache TMPDIR=/tmp GOMAXPROCS=2 go test -trimpath ./internal/analytics/repository/sqlite -run '^TestUsageOwnership' -count=1",
      "KANDEV_TEST_POSTGRES_DSN loaded from the restricted disposable PostgreSQL 18.6 DSN file; GOCACHE=/tmp/kdev-ownership-publish-gocache TMPDIR=/tmp GOMAXPROCS=2 go test -trimpath ./internal/analytics/repository/sqlite -run '^TestUsageOwnership' -count=1",
      "bash scripts/lint-go-changed apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_publish.go apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_winner_materialization_test.go apps/backend/internal/analytics/repository/sqlite/usage_history_current_fixture_test.go apps/backend/internal/analytics/repository/sqlite/usage_history_source_adoption_fixture_test.go (first attempt was blocked by the shared guard while an unrelated golangci-lint run was active; recheck passed with zero issues)",
      "Rebuilt installed control attempt 27: 8 sources/1,725 claims imported, publication committed, status HTTP 200, unavailable cost remained null/missing and visible, forced daily reconciliation completed HTTP 200",
      "gofmt -l <Task 03 publisher and benchmark Go files>; git diff --check"
    ],
    "evidence": [
      "docs/plans/codex-usage-ownership/evidence/03-publish-winner-materialization.json",
      "docs/plans/codex-usage-ownership/evidence/03-publish-installed-control.json"
    ],
    "sha256": {
      "docs/plans/codex-usage-ownership/evidence/03-publish-winner-materialization.json": "6bbdd1de287e7da1ff78247ffe6563662860389570a5ce6b3077a0419d82ee9e",
      "docs/plans/codex-usage-ownership/evidence/03-publish-installed-control.json": "b61c9bb205860379332ddc50994d59a162c142be47f1ace57f032ae13fd189c7"
    },
    "verdict": "pass",
    "resolution": "Winner identity selection now uses an indexed temporary previous-winner relation rather than rescanning the previous set for each candidate. The complete winner relation is materialized once, so 500-row output pages no longer recompute winner ranking. Temporary state is dropped before commit; a canceled transaction rollback leaves no pooled-connection temp state. Exact prior identity preference remains ahead of binding tie-breaks for both keyed and keyless claims. SQLite and PostgreSQL 18.6 ownership suites pass, changed-Go lint recheck passed with zero issues, and installed control attempt 27 completed the import, verified null/missing cost visibility, and completed forced daily reconciliation."
  },
  {
    "id": "publish",
    "attempt": 6,
    "revision": "a238eeaed126cea5fa21d28a21683375e23d9893-dirty",
    "digest": "bff659387165a6400f7a177bd72c44e8f925eeec75bec50279faf30fcd0d93bb",
    "observed": "The public observation API accepted ownership_key as proven provenance, allowing caller-supplied identity data to enter the internal cross-source ownership partition. The internal publisher needs this identity scheme for winner grouping.",
    "commands": [
      "TMPDIR=/tmp go test -trimpath ./internal/analytics/repository/sqlite -run '^(TestUsageHistoryContractSnapshotSurvivesAdditionDeletionAndResume|TestUsageHistoryContractScopeTransferAndErasureFailClosed|TestUsageHistoryPublicObservationCannotClaimInternalOwnershipKey)$' -count=1 -v",
      "TMPDIR=/tmp go test -trimpath ./internal/analytics/repository/sqlite -run 'UsageHistory|UsageReport' -count=1",
      "TMPDIR=/tmp go test -trimpath ./internal/analytics/repository/sqlite -run 'UsageOwnership' -count=1",
      "gofmt -l <changed Go files>; git diff --check",
      "TMPDIR=/tmp bash scripts/lint-go-changed apps/backend/internal/analytics/repository/sqlite/usage_history_contract.go apps/backend/internal/analytics/repository/sqlite/usage_history_contract_admission.go apps/backend/internal/analytics/repository/sqlite/usage_history_contract_test.go apps/backend/internal/analytics/repository/sqlite/usage_history_contract_provenance_test.go apps/backend/internal/analytics/repository/sqlite/usage_history_identity.go apps/backend/internal/analytics/repository/sqlite/usage_history_index.go apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_publish.go",
      "KANDEV_TEST_POSTGRES_DSN loaded from a restricted temporary file; TMPDIR=/tmp go test -trimpath ./internal/analytics/repository/sqlite -run '^TestUsageOwnershipPostgres' -count=1 -v",
      "KANDEV_TEST_POSTGRES_DSN loaded from a restricted temporary file; TMPDIR=/tmp go test -trimpath ./internal/analytics/repository/sqlite -run '^TestTemporaryUsageHistoryPostgres' -count=1 -v"
    ],
    "evidence": [
      "docs/plans/codex-usage-ownership/evidence/03-publish-ownership-key-provenance.json",
      "~/.cache/kdev-control/runs/ownership-3ff2/task02-03-followup-focused.txt",
      "~/.cache/kdev-control/runs/ownership-3ff2/task02-03-followup-history-report.txt",
      "~/.cache/kdev-control/runs/ownership-3ff2/task02-03-followup-ownership.txt",
      "~/.cache/kdev-control/runs/ownership-3ff2/task02-03-followup-lint.txt",
      "~/.cache/kdev-control/runs/ownership-3ff2/task02-03-followup-postgres-ownership.txt",
      "~/.cache/kdev-control/runs/ownership-3ff2/task02-03-followup-postgres-contract-probe.txt"
    ],
    "sha256": {
      "docs/plans/codex-usage-ownership/evidence/03-publish-ownership-key-provenance.json": "6fe2019d6871d76c0d0bed685d63fae18dda0f74ad22798c88aec915b878ca7f",
      "~/.cache/kdev-control/runs/ownership-3ff2/task02-03-followup-focused.txt": "c39486ba42cc0c0d6b3943e100c8fd6b582ad399ce7dd52c8c640d42bf12a58c",
      "~/.cache/kdev-control/runs/ownership-3ff2/task02-03-followup-history-report.txt": "275e32020ef992d458406f86988fcb9cca31407d8088a1ed566e30f256b930d2",
      "~/.cache/kdev-control/runs/ownership-3ff2/task02-03-followup-ownership.txt": "7bb7bcca79e5646e91c5d2bd7f51647928853bb44ae286244929a21aadca9617",
      "~/.cache/kdev-control/runs/ownership-3ff2/task02-03-followup-lint.txt": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/ownership-3ff2/task02-03-followup-postgres-ownership.txt": "a95ad335aa8578ef4b188b7938745375da6b608439b428de1312592740477701",
      "~/.cache/kdev-control/runs/ownership-3ff2/task02-03-followup-postgres-contract-probe.txt": "d661b8f69dac7952a0f97e9977b8e3ab03a9dde44fe89cce09dcf102ad563582"
    },
    "verdict": "pass",
    "resolution": "Ownership-key provenance is trusted only on the private publication path. Reindexing restores that status only when the retained internal output mapping, binding, payload digest, key identity and stored item all match. Public v1 input remains unproven and receives a subject-scoped partition. PostgreSQL 18.6 ownership, scope-transfer rejection, and trusted/internal plus untrusted/public provenance reindex checks also passed in a separate disposable container, which was removed after verification.",
    "limitations": [
      "The PostgreSQL transfer and reindex assertions used a temporary package-local probe removed after the passing run."
    ]
  },
  {
    "id": "publish",
    "attempt": 7,
    "revision": "a238eeaed126cea5fa21d28a21683375e23d9893-dirty",
    "digest": "1e6183521dcffa7909fcdcff69f429e6fa03bd0a06046714328921fc6447c1cf",
    "observed": "The first ownership publication report query showed USD, mixed basis, and partial coverage but omitted the 28,798-subcent known subtotal when one claim had unknown cost. The single nonempty currency was USD. The aggregate now shows the known partial subtotal and keeps the rate unavailable; unrelated priced work remains excluded.",
    "commands": [
      "TMPDIR=/root/.cache/kdev-control/runs/ownership-3ff2/tmp go test ./internal/analytics/repository/sqlite -run '^TestUsageOwnershipReportTotalsExposeKnownCostSubtotalWithUnknownCost$' -count=1 -v",
      "TMPDIR=/root/.cache/kdev-control/runs/ownership-3ff2/tmp GOMAXPROCS=2 go test -p=2 ./internal/analytics/repository/sqlite -run '^(TestUsageReportTotalsExposeKnownCostSubtotalWithUnknownCost|TestUsageOwnershipReportTotalsExposeKnownCostSubtotalWithUnknownCost|TestSessionUsagePreservesUnknownAndZeroValues|TestUsageHistoryReportDecimalCurrenciesAndRateSort|TestUsageHistoryMetricApplicabilityForNativeAndReportedCost|TestUsageOwnershipAggregateAccumulatesExactCostBeforeRounding|TestUsageOwnershipAggregateMissingCostKeepsUnknownBasis)$' -count=1",
      "GOMAXPROCS=2 go test -p=2 ./internal/analytics/repository/sqlite -run '^(TestUsageOwnershipPostgresReportTotalsExposeKnownCostSubtotalWithUnknownCost|TestSessionUsagePreservesUnknownAndZeroValues|TestUsageHistoryReportDecimalCurrenciesAndRateSort|TestUsageHistoryMetricApplicabilityForNativeAndReportedCost)$' -count=1",
      "TMPDIR=/root/.cache/kdev-control/runs/ownership-3ff2/tmp GOMAXPROCS=2 go test -p=2 ./internal/analytics/repository/sqlite -count=1",
      "TMPDIR=/root/.cache/kdev-control/runs/ownership-3ff2/tmp GOMAXPROCS=2 bash scripts/lint-go-changed apps/backend/internal/analytics/repository/sqlite/usage_history_report_aggregate.go apps/backend/internal/analytics/repository/sqlite/usage_history_report_partial_cost_test.go apps/backend/internal/analytics/repository/sqlite/usage_test.go apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_publish.go apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_aggregate.go",
      "gofmt -l apps/backend/internal/analytics/repository/sqlite/usage_history_report_aggregate.go apps/backend/internal/analytics/repository/sqlite/usage_history_report_partial_cost_test.go apps/backend/internal/analytics/repository/sqlite/usage_test.go apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_publish.go apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_aggregate.go",
      "git diff --check"
    ],
    "evidence": [
      "docs/plans/codex-usage-ownership/evidence/03-publish-partial-cost.json"
    ],
    "sha256": {
      "docs/plans/codex-usage-ownership/evidence/03-publish-partial-cost.json": "131a5b8d7405f6f8fd37c81eeba3946c6def5e176043dc3c7615201ea7496362"
    },
    "verdict": "pass",
    "resolution": "The aggregate returns a known same-currency subtotal when cost coverage is partial, but includes only cost amounts with matched rate evidence in that case. Complete-cost totals retain their existing sum behavior. The mixed-currency guard still prevents cross-currency totals, while the effective rate continues to require complete matched coverage. SQLite daily and monthly summary paths, PostgreSQL 18.6 parity, unknown and known-zero cases, unrelated-price applicability, and the full SQLite repository package passed. Changed-Go lint, gofmt, and diff checks also passed. The paired installed control with the seeded USD custom-pricing fixture is being rechecked separately."
  },
  {
    "id": "publish",
    "attempt": 8,
    "revision": "Core integration on 5c7be37b6617 and plugin integration on d5e0f77, using a local SDK module override. Earlier installed run revisions are retained above.",
    "digest": "cb175d4ed40c1bb967da3e66cf685780ec7f05521b814369b99885520c2e5aaa",
    "observed": "Merged SDK race tests and vet, focused Host tests, 12 reader tests, plugin Go tests, 87 Node tests and plugin vet passed. The previous installed scenario and visual checks remain applicable.",
    "commands": [
      "make -C pluginsdk proto test vet",
      "cd apps/backend && go test -trimpath -tags fts5 ./internal/analytics/repository/sqlite ./internal/plugins/... ./internal/persistence/requiredstores ./internal/persistence/storeconformance -run \"UsageHistory|UsageReport|UsageOwnership|UsageCollection|RequiredStores|TestCatalog|TestUpgrade\"",
      "make sdk-check test vet (plugin with paired SDK override)"
    ],
    "evidence": [
      "docs/plans/codex-usage-ownership/evidence/03-publish-partial-cost.json",
      "~/.cache/kdev-control/runs/ownership-3ff2/sdk-recheck.log",
      "~/.cache/kdev-control/runs/ownership-3ff2/combined-host.log",
      "~/.cache/kdev-control/runs/ownership-3ff2/paired-tests.log",
      "~/.cache/kdev-control/runs/ownership-3ff2/later-tests.log"
    ],
    "sha256": {
      "docs/plans/codex-usage-ownership/evidence/03-publish-partial-cost.json": "131a5b8d7405f6f8fd37c81eeba3946c6def5e176043dc3c7615201ea7496362",
      "~/.cache/kdev-control/runs/ownership-3ff2/sdk-recheck.log": "72719f6f8041678d3d15b62235d3c1298ddb3353a46a9e790cdfd36195849ac9",
      "~/.cache/kdev-control/runs/ownership-3ff2/combined-host.log": "2d3d0b20f0e68cd7321712a3144256b11f8448f89a2053c1f2096b65b59f266f",
      "~/.cache/kdev-control/runs/ownership-3ff2/paired-tests.log": "4291faf21126ca73fb84b8540321d6b4a580f676e99adf02498124e1213186d6",
      "~/.cache/kdev-control/runs/ownership-3ff2/later-tests.log": "1f9bde2b9c45e04c48309724c147853396ae0f529623af95f9ee8c9a5f26277b"
    },
    "verdict": "pass",
    "resolution": "Regenerated the merged protobuf and checked the additive SDK, required store catalog and public contract changes. The usage implementation and tested UI paths are unchanged."
  },
  {
    "id": "publish",
    "attempt": 9,
    "revision": "Core ffc2ebbf1b0c7116167d9e125f9645039f265031 with Session Cost 9d7b825b91e7251b8e8ff29e57f4b1139898b047 and a private SDK override.",
    "digest": "987bac5434e22f8896698b9683d92fe52d1d715897e6b471c5242a6ed32aad76",
    "observed": "18 repository tests passed on SQLite and PostgreSQL 18.6, including a same-currency summary with one missing amount. The plugin recovered both final states and aborted unsealed staging. The SDK race suite and vet passed. The earlier installed and browser evidence predates this focused recheck.",
    "commands": [
      "go test -trimpath -tags fts5 -count=1 -v ./internal/analytics/repository/sqlite -run \"TestUsageHistoryMetricApplicabilityForNativeAndReportedCost|TestUsageOwnership(Postgres)?(Generation|SealRevalidates|PreserveUses|AggregateRepair|ReportTotals)|TestUsage(Postgres)?ReportTotals\" with disposable PostgreSQL 18.6",
      "make -C pluginsdk test vet",
      "go test -count=1 -v ./server -run \"Test(Cancel|ImportScopeChange|ImportRetriesDurable|GenericCollectionRetries|ReviewOnlyRequestedFreshSource|PendingOwnershipSeal)\" with paired SDK in isolated review checkout"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/ownership-3ff2/postgres-review-final.log",
      "~/.cache/kdev-control/runs/ownership-3ff2/fixup-plugin.log",
      "~/.cache/kdev-control/runs/ownership-3ff2/fixup-sdk.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/ownership-3ff2/postgres-review-final.log": "d85d430d14eb2da95b0b5cb395ab8607ff1f9825db8461c31457cd72048d6a0a",
      "~/.cache/kdev-control/runs/ownership-3ff2/fixup-plugin.log": "3119965550245bd732dbf1d67d2a732285ea559d53c22e2cf9979cb6c86d55a1",
      "~/.cache/kdev-control/runs/ownership-3ff2/fixup-sdk.log": "9c72c59ab7b1415763eaa88b8be00d0ae01c86d63ab49137e085a4634ce54086"
    },
    "verdict": "pass",
    "resolution": "Reviewed collector isolation, trusted aggregate repair, partial costs and the sealed and committed cancellation responses. SDK validator helpers preserve the wire format."
  },
  {
    "id": "publish",
    "attempt": 10,
    "revision": "14707d953b145833e0352750a4cdfdb38e1480ec",
    "digest": "8e3bbd39320e4cd92385e189a58b777af0f3be5ba0cb1890635febec0f8642fe",
    "observed": "Claim transfer and complete history retention passed on SQLite, PostgreSQL 16.16 and 18.6. Only the test version check changed. Prior browser checks still apply.",
    "commands": [
      "go test -trimpath -tags fts5 -count=1 -v ./internal/analytics/repository/sqlite -run '^TestUsageOwnership(Postgres)?PublicationMovesClaimsAndRetainsCompleteHistory$' with disposable postgres:16 and postgres:18.6"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/ownership-3ff2/publication-pg16.log",
      "~/.cache/kdev-control/runs/ownership-3ff2/publication-pg18.6.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/ownership-3ff2/publication-pg16.log": "898f139ce8dc876abc1c8ef172c0de73deefe790898f370d96b9b563394c5310",
      "~/.cache/kdev-control/runs/ownership-3ff2/publication-pg18.6.log": "7f7fd06e0f8729417f0ef8b5ebee77cc5bd40e1b813d5f090769c118ec1e1c5c"
    },
    "verdict": "pass",
    "resolution": "Log the PostgreSQL server version and run the same publication assertions on both supported test images."
  }
]
```
