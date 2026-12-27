---
id: 02-retain
specification_version: 1
title: Stage authorized ownership claims in retained storage
status: done
wave: 2
depends_on: [01-reader]
finishes_after: []
plan: plan.md
requirements:
  - REQ-COSTS-USAGE-HISTORY-004
acceptance_criteria:
  - AC-COSTS-USAGE-HISTORY-004.7
  - AC-COSTS-USAGE-HISTORY-004.9
system_design:
  - ../../specs/costs/system-design/codex-usage-ownership.md
---

# Task 02. Stage authorized ownership claims in retained storage

## Summary

Add a versioned opt-in Host capability to stage bounded private claims and maintain reverse lookups for affected bindings.

## In scope

Define version negotiation, authenticated namespace, chunks, manifest seal, receipt and abort semantics. Implement SDK serialization, Host authorization, SQLite and PostgreSQL migration, generation fencing and cleanup. Test rejection before enabling publication.

## Out of scope

Release publication, changed attribution policy, layout changes and live database edits.

## Acceptance

- No partial generation is visible. Foreign, revoked and erased scope attempts cannot change or reveal another scope. Old clients retain their prior API.
- Inspect transport errors, database rows, reverse lookup plans and aggregate storage bytes. Verify all staged and committed scope data disappears on erasure and delayed retries cannot recreate it.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_review_test.go",
    "pluginsdk/serve_test.go",
    "apps/backend/internal/plugins/host_usage_ownership_error_test.go",
    "apps/backend/internal/analytics/service/usage_history_ownership_test.go",
    "pluginsdk/proto/kandev/plugin/v1/plugin.proto",
    "pluginsdk/proto/kandev/plugin/v1/plugin.pb.go",
    "pluginsdk/proto/kandev/plugin/v1/plugin_grpc.pb.go",
    "pluginsdk/host_call_classification.go",
    "pluginsdk/host_usage_ownership.go",
    "pluginsdk/host_usage_ownership_test.go",
    "pluginsdk/usage_history.go",
    "pluginsdk/usage_history_current_target.go",
    "pluginsdk/usage_ownership.go",
    "pluginsdk/usage_ownership_identity.go",
    "pluginsdk/usage_ownership_proto.go",
    "pluginsdk/usage_ownership_test.go",
    "pluginsdk/usage_ownership_validation.go",
    "apps/backend/internal/plugins/host_usage_ownership.go",
    "apps/backend/internal/plugins/host_usage_ownership_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_contract_schema.go",
    "apps/backend/internal/analytics/repository/usage_history.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_schema.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_contract.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_namespace.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_stage.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_chunks.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_manifest.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_seal.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_publish_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_compact.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_compact_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_inventory_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_legacy.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_legacy_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_snapshot_validate.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_snapshot_validation_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_snapshot_retention.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_snapshot_retention_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_stage_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_target_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_erasure_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_targets.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_current_target.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_erasure.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_projection_reconcile.go",
    "apps/backend/internal/analytics/service/usage_history_ownership.go",
    "apps/backend/internal/persistence/requiredstores/catalog.go",
    "apps/backend/internal/persistence/storeconformance/testdata/upgrades/v0.93.0/manifest.json",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_contract_admission.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_contract_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_contract_provenance_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_identity.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_index.go"
  ],
  "scenarios": [
    {
      "id": "retain",
      "owner": "02-retain",
      "ac": [
        "AC-COSTS-USAGE-HISTORY-004.7",
        "AC-COSTS-USAGE-HISTORY-004.9"
      ],
      "setup": "Two workspaces and two organizations with identical opaque keys, old and new SDK clients, mixed eligible and revoked bindings, an interrupted upload, and a persisted import snapshot.",
      "action": "Replay and reorder chunks, submit an invalid digest and incomplete manifest, revoke one grant, open newer discovery snapshots, release stale snapshot pins, and erase the workspace while history is off. Repeat on PostgreSQL and SQLite.",
      "expected": "No partial generation is visible. Foreign, revoked and erased scope attempts cannot change or reveal another scope. Older Hosts fail closed when retention is not acknowledged. A pinned import snapshot survives newer discoveries; bounded cleanup evicts old ephemeral snapshots while keeping authorized pins and active generations.",
      "check": "Inspect transport errors, snapshot/grant/pin rows, reverse lookup plans and aggregate storage bytes. Verify exact pin release, current authorization and erasure checks, all staged and committed scope data disappear on erasure, and delayed retries cannot recreate it.",
      "surfaces": []
    }
  ]
}
```

## Verification

Follow [setup and evidence](plan.md#verification). Exercise every action above. Capture the first failing assertion and the corrected result independently of any aggregate success status.

```bash
make -C pluginsdk proto
(cd pluginsdk && go test ./...)
make -C apps/backend test
```

## Files likely touched

- `pluginsdk/proto/kandev/plugin/v1/plugin.proto`
- `pluginsdk/proto/kandev/plugin/v1/plugin.pb.go`
- `pluginsdk/proto/kandev/plugin/v1/plugin_grpc.pb.go`
- `pluginsdk/host_call_classification.go`
- `pluginsdk/host_usage_ownership.go`
- `pluginsdk/host_usage_ownership_test.go`
- `pluginsdk/usage_history.go`
- `pluginsdk/usage_history_current_target.go`
- `pluginsdk/usage_ownership.go`
- `pluginsdk/usage_ownership_identity.go`
- `pluginsdk/usage_ownership_proto.go`
- `pluginsdk/usage_ownership_validation.go`
- `pluginsdk/usage_ownership_test.go`
- `apps/backend/internal/plugins/host_usage_ownership.go`
- `apps/backend/internal/plugins/host_usage_ownership_test.go`
- `apps/backend/internal/analytics/repository/usage_history.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_contract_schema.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_schema.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_namespace.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_stage.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_chunks.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_manifest.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_seal.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_stage_test.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_target_test.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_erasure_test.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_targets.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_snapshot_retention.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_snapshot_retention_test.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_current_target.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_erasure.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_projection_reconcile.go`
- `apps/backend/internal/analytics/service/usage_history_ownership.go`

The scope above lists the separate plugin paths where applicable. Include new test files and generated contracts in the evidence inputs before finishing.

## Dependencies

01-reader

## Risks

Staging has negotiated page, chunk, source and byte limits; an overflow rejects the generation and leaves the prior published generation intact. If a target snapshot omits previously covered membership and no opaque prior metadata proves its rank, fingerprint, semantics and revision, the reader defers the complete generation instead of ordering by an opaque handle. Daily coverage ranges come from plugin state and must be included in the manifest for a replacement or range-only update.

## Parallelism

sequential

## Inputs

Use the [ownership design](../../specs/costs/system-design/codex-usage-ownership.md), the [scale failure](../usage-import-reporting/evidence/04-scale/installed-scale-blocked.json) and the scenario inputs.

## Results

```json
[
  {
    "id": "retain",
    "attempt": 1,
    "revision": "a238eeaed126cea5fa21d28a21683375e23d9893-dirty",
    "digest": "23dab5a1fb9af7baf1873733c2fff869ca86e74cf570d53ef34f65d3fe2d5d0f",
    "observed": "The first focused run accepted a manifest page and then returned conflict for an exact replay, despite the request digest matching the stored digest.",
    "evidence": [
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/codex-usage-ownership/evidence/02-retain-first-failure.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/codex-usage-ownership/evidence/02-retain-first-failure.txt": "a1c1a598d333bf87e7dc8a30cf69f6d1d5c483561e0f2fbc75f54841cb6314d2"
    },
    "verdict": "fail"
  },
  {
    "id": "retain",
    "attempt": 2,
    "revision": "a238eeaed126cea5fa21d28a21683375e23d9893-dirty",
    "digest": "23dab5a1fb9af7baf1873733c2fff869ca86e74cf570d53ef34f65d3fe2d5d0f",
    "observed": "Manifest replay now returns the stored accepted result before any insert. The exact replay regression passes, and the staging, authorization, snapshot, cleanup, erasure, Host capability, and receipt scenarios pass against SQLite and PostgreSQL 18.6. Proto regeneration and the full pluginsdk suite pass. The initial full backend suite exited 2 on unrelated mcpconfig and long-TMPDIR Unix-socket failures plus two Task 03 publisher tests; focused short-TMPDIR reruns passed for the mcpconfig and socket cases, and Task 03 later reported its focused SQLite and PostgreSQL suites green.",
    "commands": [
      "TMPDIR=/tmp go test -trimpath ./internal/analytics/repository/sqlite -run '^TestUsageOwnershipGenerationStagesCompleteInventoryBeforeSeal$' -count=1 -v",
      "KANDEV_TEST_POSTGRES_DSN loaded from the restricted disposable DSN file; TMPDIR=/tmp go test -trimpath ./internal/analytics/repository/sqlite ./internal/plugins -run '^(TestUsageOwnership(...))$' -count=1",
      "TMPDIR=/tmp make -C pluginsdk proto",
      "cd pluginsdk && TMPDIR=/tmp go test -trimpath ./...",
      "TMPDIR=/tmp make -C apps/backend test",
      "TMPDIR=/tmp go test -trimpath ./internal/agent/mcpconfig ./internal/agentctl/llmproxy ./internal/sshtransport -run '^(TestAggregateCursorMCPAuthExcludesLegacyConfiguredTaskRootSlug|TestLLMProxyUnixSocketFallback|TestBuildAuthMethodsIdentityAgentOverridesEnvironment)$' -count=1",
      "git diff --check",
      "bash scripts/lint-go-changed"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/ownership-3ff2/task02-manifest-replay-green.log",
      "~/.cache/kdev-control/runs/ownership-3ff2/task02-staging-postgres.log",
      "~/.cache/kdev-control/runs/ownership-3ff2/task02-proto.log",
      "~/.cache/kdev-control/runs/ownership-3ff2/task02-sdk-tests.log",
      "~/.cache/kdev-control/runs/ownership-3ff2/task02-quality-checks.log",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/codex-usage-ownership/evidence/02-retain-backend-full-suite.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/ownership-3ff2/task02-manifest-replay-green.log": "69b6d56249c2a78149825f6ea7d5cb0ed2a3e0d501512293dea0452669f94895",
      "~/.cache/kdev-control/runs/ownership-3ff2/task02-staging-postgres.log": "71b3cfe17f2a688225853f082ace42b1da6cc906cb1e5dd8ff3b53f893a2e21f",
      "~/.cache/kdev-control/runs/ownership-3ff2/task02-proto.log": "12d82bbd46f89e767b477d40f9a8e687117e9b2f324b18a8cf4638cce0f7d49a",
      "~/.cache/kdev-control/runs/ownership-3ff2/task02-sdk-tests.log": "d881e73e2bad821c34a9f3900fae29b35f3ed1f6785f3ae46699082204c86627",
      "~/.cache/kdev-control/runs/ownership-3ff2/task02-quality-checks.log": "5388f155b77026d12265c7028cf37ac5f8c891b004d237441fb9831ee2ffdc64",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/codex-usage-ownership/evidence/02-retain-backend-full-suite.txt": "eca1a2dc567c2c5d5ec5602798240dc764be7d1bb82971c36644c710dcbeee00"
    },
    "verdict": "pass",
    "resolution": "The replay check now returns the existing accepted page result when its digest matches, before staging the page again. Focused SQLite and PostgreSQL verification passed, including authorization revocation, redacted-source preservation, interrupted upload, schema replay, cleanup, erasure fences, and scope-bounded storage."
  },
  {
    "id": "retain",
    "attempt": 3,
    "revision": "a238eeaed126cea5fa21d28a21683375e23d9893-dirty",
    "digest": "0fbf57ed35f5305ef4f0a3c0d5d85c8048621a2fc97113090a7834c33e69037b",
    "observed": "The final persistence-conformance run initially treated the new ownership and snapshot-grant tables as unexpected omissions from the v0.93.0 fixture inventory.",
    "commands": [
      "TMPDIR=/root/.cache/kdev-control/runs/ownership-3ff2/tmp GOMAXPROCS=2 go test -trimpath -run '^TestUsageOwnership' ./internal/analytics/repository/sqlite -count=1",
      "KANDEV_TEST_POSTGRES_DSN loaded from the restricted disposable PostgreSQL 18.6 DSN file; TMPDIR=/root/.cache/kdev-control/runs/ownership-3ff2/tmp GOMAXPROCS=2 go test -trimpath -run '^TestUsageOwnershipPostgres' ./internal/analytics/repository/sqlite -count=1",
      "KANDEV_TEST_POSTGRES_DSN loaded from the restricted disposable PostgreSQL 18.6 DSN file; GOCACHE=<private /tmp cache> TMPDIR=/tmp GOMAXPROCS=2 go test -race -trimpath ./internal/persistence/storeconformance -run '^TestPreviousStableUpgrade$' -count=1 -timeout=180s",
      "GOCACHE=<private /tmp cache> TMPDIR=/tmp GOMAXPROCS=2 go run -trimpath ./cmd/sqlguard ./internal",
      "bash scripts/lint-go-changed <all changed backend Go files>"
    ],
    "evidence": [
      "docs/plans/codex-usage-ownership/evidence/02-retain-final-followup.json"
    ],
    "sha256": {
      "docs/plans/codex-usage-ownership/evidence/02-retain-final-followup.json": "05c9bb3770517f6e892c76b538c0c6a42691ceae2eceb22750f354d9a333214a"
    },
    "verdict": "pass",
    "resolution": "The v0.93.0 fixture manifest now lists the ownership tables and snapshot-grant table as intentionally absent in that prior schema, without changing fixture bytes. The focused ownership SQLite and PostgreSQL suites, targeted upgrade conformance on both databases, SQL guard and changed-Go lint passed. The full persistence-conformance run had no other failure; its initial TMPDIR attempt was stopped under root-cache disk pressure."
  },
  {
    "id": "retain",
    "attempt": 4,
    "revision": "a238eeaed126cea5fa21d28a21683375e23d9893-dirty",
    "digest": "755a0db1e75a743231df3e3c051b3c4ee876c34c9ccf6316077985115cca38c4",
    "observed": "The independent handoff check identified three undeclared test inputs. All three are included in this recheck.",
    "commands": [
      "cd pluginsdk && go test -count=1 ./...",
      "cd apps/backend && go test -count=1 -run Ownership ./internal/analytics/service ./internal/plugins ./internal/analytics/repository/sqlite"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/ownership-3ff2/root-sdk.log",
      "~/.cache/kdev-control/runs/ownership-3ff2/root-retain.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/ownership-3ff2/root-sdk.log": "f4bf80e974d10e68cf446e5f29026b32ba295e7935efdf1401117262feff551e",
      "~/.cache/kdev-control/runs/ownership-3ff2/root-retain.log": "6da0aca5a04bd85783707e5a1227ad0b48a68058c808594e3ae206cd6f614a56"
    },
    "verdict": "pass",
    "resolution": "The SDK, service, Host and SQLite ownership checks passed in the isolated review checkout. The previous PostgreSQL results cover the same implementation."
  },
  {
    "id": "retain",
    "attempt": 5,
    "revision": "a238eeaed126cea5fa21d28a21683375e23d9893-dirty",
    "digest": "54efda1845d2b704871228f135d545c1c1d00a1a9cdacca07b7083919c8ad876",
    "observed": "Restart-time authorization failed after a newer discovery snapshot deleted the persisted import snapshot. Host now keeps durable current, pending and reconciliation pins, acknowledges role operations, and bounds unpinned snapshots. The original missing-snapshot failure was recorded before the retention change.",
    "commands": [
      "GOCACHE=/tmp/kdev-ownership-snapshot-gocache TMPDIR=/tmp GOMAXPROCS=2 go test -trimpath ./internal/analytics/repository/sqlite -run '^TestUsageOwnership' -count=1",
      "KANDEV_TEST_POSTGRES_DSN loaded from the restricted disposable PostgreSQL 18.6 DSN file; GOCACHE=/tmp/kdev-ownership-snapshot-gocache TMPDIR=/tmp GOMAXPROCS=2 go test -trimpath ./internal/analytics/repository/sqlite -run '^TestUsageOwnershipPostgres' -count=1",
      "GOCACHE=/tmp/kdev-ownership-snapshot-gocache TMPDIR=/tmp GOMAXPROCS=2 go test -race -trimpath ./internal/persistence/storeconformance -run '^TestPreviousStableUpgrade$' -count=1 -timeout=180s (KANDEV_TEST_POSTGRES_DSN loaded from the restricted disposable PostgreSQL 18.6 DSN file)",
      "GOCACHE=/tmp/kdev-ownership-snapshot-gocache TMPDIR=/tmp GOMAXPROCS=2 go run -trimpath ./cmd/sqlguard ./internal",
      "GOCACHE=/tmp/kdev-ownership-snapshot-gocache TMPDIR=/tmp GOMAXPROCS=2 bash scripts/lint-go-changed apps/backend/internal/analytics/repository/sqlite/usage_history_snapshot_retention.go apps/backend/internal/analytics/repository/sqlite/usage_history_snapshot_retention_test.go apps/backend/internal/analytics/repository/sqlite/usage_history_targets.go apps/backend/internal/analytics/repository/sqlite/usage_history_contract_schema.go apps/backend/internal/analytics/repository/sqlite/usage_history_erasure.go apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_publish.go apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_legacy_test.go apps/backend/internal/persistence/requiredstores/catalog.go",
      "gofmt -l apps/backend/internal/analytics/repository/sqlite/usage_history_snapshot_retention.go apps/backend/internal/analytics/repository/sqlite/usage_history_snapshot_retention_test.go apps/backend/internal/analytics/repository/sqlite/usage_history_targets.go apps/backend/internal/analytics/repository/sqlite/usage_history_contract_schema.go apps/backend/internal/analytics/repository/sqlite/usage_history_erasure.go apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_publish.go apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_legacy_test.go apps/backend/internal/persistence/requiredstores/catalog.go; git diff --check",
      "GOFLAGS='-trimpath -modfile=/tmp/session-cost-ownership.mod' go test -trimpath . -run '^TestUsageTargetSnapshotRetention' -count=1 (pluginsdk)",
      "GOFLAGS='-trimpath -modfile=/tmp/session-cost-ownership.mod' go test ./server -run '^(TestStartupDoesNotResumeWorkersUntilSnapshotPinsAreRestored|TestPersistedSnapshotsAreRetainedBeforeWorkersResume|TestReviewSourceContractImportRestartsPreparationAndRevalidatesLegacyTarget|TestHistoricalTrustedLongIntervalCancelsDuringBoundedRead|TestHistoricalImportResumesAndPersistsDatedUsage)$' -count=1 (plugin checkout)"
    ],
    "evidence": [
      "docs/plans/codex-usage-ownership/evidence/02-retain-snapshot-lifecycle.json"
    ],
    "sha256": {
      "docs/plans/codex-usage-ownership/evidence/02-retain-snapshot-lifecycle.json": "e6d15e0d5e1f54771b0f44c9dfdc9c1515535be851851eb20796559e8c86d757"
    },
    "verdict": "pass",
    "resolution": "The snapshot lifecycle regression remains green on SQLite and PostgreSQL 18.6. Authorization is checked before retaining an existing snapshot; pinned checkpoints survive newer discoveries and restarts; exact stale releases cannot clear a newer pin; and erasure clears pin rows. The v0.93.0 fixture-upgrade test passes under race instrumentation on both databases, SQL guard and changed-Go lint are clean, and the SDK plus plugin startup-retention tests pass. The full backend suite was not repeated for this follow-up; focused ownership and upgrade checks were run after the Host change."
  },
  {
    "id": "retain",
    "attempt": 6,
    "revision": "a238eeaed126cea5fa21d28a21683375e23d9893-dirty",
    "digest": "69fa8ee68e02ef09780d92dfa3659d1d283f747f5438e0338af3e81f18901b1c",
    "observed": "The end review found two contract-test mismatches: the snapshot test expected immediate eviction despite the 16-entry ephemeral retention contract, and an observation against a stale binding after workspace transfer returned a top-level not-found error. The focused run also showed public v1 ownership_key input was marked proven.",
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
      "docs/plans/codex-usage-ownership/evidence/02-retain-ownership-regressions.json",
      "~/.cache/kdev-control/runs/ownership-3ff2/task02-03-followup-focused.txt",
      "~/.cache/kdev-control/runs/ownership-3ff2/task02-03-followup-history-report.txt",
      "~/.cache/kdev-control/runs/ownership-3ff2/task02-03-followup-ownership.txt",
      "~/.cache/kdev-control/runs/ownership-3ff2/task02-03-followup-lint.txt",
      "~/.cache/kdev-control/runs/ownership-3ff2/task02-03-followup-postgres-ownership.txt",
      "~/.cache/kdev-control/runs/ownership-3ff2/task02-03-followup-postgres-contract-probe.txt"
    ],
    "sha256": {
      "docs/plans/codex-usage-ownership/evidence/02-retain-ownership-regressions.json": "85fb3a82c6058d455d1229f21b96aa2f53ab19e19fd42febff5ea51556b18de4",
      "~/.cache/kdev-control/runs/ownership-3ff2/task02-03-followup-focused.txt": "c39486ba42cc0c0d6b3943e100c8fd6b582ad399ce7dd52c8c640d42bf12a58c",
      "~/.cache/kdev-control/runs/ownership-3ff2/task02-03-followup-history-report.txt": "275e32020ef992d458406f86988fcb9cca31407d8088a1ed566e30f256b930d2",
      "~/.cache/kdev-control/runs/ownership-3ff2/task02-03-followup-ownership.txt": "7bb7bcca79e5646e91c5d2bd7f51647928853bb44ae286244929a21aadca9617",
      "~/.cache/kdev-control/runs/ownership-3ff2/task02-03-followup-lint.txt": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/ownership-3ff2/task02-03-followup-postgres-ownership.txt": "a95ad335aa8578ef4b188b7938745375da6b608439b428de1312592740477701",
      "~/.cache/kdev-control/runs/ownership-3ff2/task02-03-followup-postgres-contract-probe.txt": "d661b8f69dac7952a0f97e9977b8e3ab03a9dde44fe89cce09dcf102ad563582"
    },
    "verdict": "pass",
    "resolution": "The snapshot test now checks retained snapshot isolation and stale behavior after the 16-entry boundary. Scope prelocking now touches only an existing current scope represented by submitted bindings, leaving a stale transferred binding to receive item-level rejection without creating a scope for the new organization. Public ownership_key provenance is denied; internal publication remains a separate trusted path and retained output mappings revalidate provenance during reindex. PostgreSQL 18.6 ownership, scope-transfer rejection, and trusted/internal plus untrusted/public provenance reindex checks also passed in a separate disposable container, which was removed after verification.",
    "limitations": [
      "The PostgreSQL transfer and reindex assertions used a temporary package-local probe removed after the passing run."
    ]
  },
  {
    "id": "retain",
    "attempt": 7,
    "revision": "Core integration on 5c7be37b6617 and plugin integration on d5e0f77, using a local SDK module override. Earlier installed run revisions are retained above.",
    "digest": "34c60226cc34d1d5e7f3aeb063c06a3f35243370a1322ecf6a822a460be106a3",
    "observed": "Merged SDK race tests and vet, focused Host tests, 12 reader tests, plugin Go tests, 87 Node tests and plugin vet passed. The previous installed scenario and visual checks remain applicable.",
    "commands": [
      "make -C pluginsdk proto test vet",
      "cd apps/backend && go test -trimpath -tags fts5 ./internal/analytics/repository/sqlite ./internal/plugins/... ./internal/persistence/requiredstores ./internal/persistence/storeconformance -run \"UsageHistory|UsageReport|UsageOwnership|UsageCollection|RequiredStores|TestCatalog|TestUpgrade\"",
      "make sdk-check test vet (plugin with paired SDK override)"
    ],
    "evidence": [
      "docs/plans/codex-usage-ownership/evidence/02-retain-ownership-regressions.json",
      "~/.cache/kdev-control/runs/ownership-3ff2/task02-03-followup-focused.txt",
      "~/.cache/kdev-control/runs/ownership-3ff2/task02-03-followup-history-report.txt",
      "~/.cache/kdev-control/runs/ownership-3ff2/task02-03-followup-ownership.txt",
      "~/.cache/kdev-control/runs/ownership-3ff2/task02-03-followup-lint.txt",
      "~/.cache/kdev-control/runs/ownership-3ff2/task02-03-followup-postgres-ownership.txt",
      "~/.cache/kdev-control/runs/ownership-3ff2/task02-03-followup-postgres-contract-probe.txt",
      "~/.cache/kdev-control/runs/ownership-3ff2/sdk-recheck.log",
      "~/.cache/kdev-control/runs/ownership-3ff2/combined-host.log",
      "~/.cache/kdev-control/runs/ownership-3ff2/paired-tests.log",
      "~/.cache/kdev-control/runs/ownership-3ff2/later-tests.log"
    ],
    "sha256": {
      "docs/plans/codex-usage-ownership/evidence/02-retain-ownership-regressions.json": "85fb3a82c6058d455d1229f21b96aa2f53ab19e19fd42febff5ea51556b18de4",
      "~/.cache/kdev-control/runs/ownership-3ff2/task02-03-followup-focused.txt": "c39486ba42cc0c0d6b3943e100c8fd6b582ad399ce7dd52c8c640d42bf12a58c",
      "~/.cache/kdev-control/runs/ownership-3ff2/task02-03-followup-history-report.txt": "275e32020ef992d458406f86988fcb9cca31407d8088a1ed566e30f256b930d2",
      "~/.cache/kdev-control/runs/ownership-3ff2/task02-03-followup-ownership.txt": "7bb7bcca79e5646e91c5d2bd7f51647928853bb44ae286244929a21aadca9617",
      "~/.cache/kdev-control/runs/ownership-3ff2/task02-03-followup-lint.txt": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/ownership-3ff2/task02-03-followup-postgres-ownership.txt": "a95ad335aa8578ef4b188b7938745375da6b608439b428de1312592740477701",
      "~/.cache/kdev-control/runs/ownership-3ff2/task02-03-followup-postgres-contract-probe.txt": "d661b8f69dac7952a0f97e9977b8e3ab03a9dde44fe89cce09dcf102ad563582",
      "~/.cache/kdev-control/runs/ownership-3ff2/sdk-recheck.log": "72719f6f8041678d3d15b62235d3c1298ddb3353a46a9e790cdfd36195849ac9",
      "~/.cache/kdev-control/runs/ownership-3ff2/combined-host.log": "2d3d0b20f0e68cd7321712a3144256b11f8448f89a2053c1f2096b65b59f266f",
      "~/.cache/kdev-control/runs/ownership-3ff2/paired-tests.log": "4291faf21126ca73fb84b8540321d6b4a580f676e99adf02498124e1213186d6",
      "~/.cache/kdev-control/runs/ownership-3ff2/later-tests.log": "1f9bde2b9c45e04c48309724c147853396ae0f529623af95f9ee8c9a5f26277b"
    },
    "verdict": "pass",
    "resolution": "Regenerated the merged protobuf and checked the additive SDK, required store catalog and public contract changes. The usage implementation and tested UI paths are unchanged.",
    "limitations": [
      "The PostgreSQL transfer and reindex assertions used a temporary package-local probe removed after the passing run."
    ]
  },
  {
    "id": "retain",
    "attempt": 8,
    "revision": "Core ffc2ebbf1b0c7116167d9e125f9645039f265031 with Session Cost 9d7b825b91e7251b8e8ff29e57f4b1139898b047 and a private SDK override.",
    "digest": "6bec85dde4ee3208c2c0f27765e907d208ce88d3e30951bc62425e1607435bb7",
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
    "resolution": "Reviewed collector isolation, trusted aggregate repair, partial costs and the sealed and committed cancellation responses. SDK validator helpers preserve the wire format.",
    "limitations": [
      "The PostgreSQL transfer and reindex assertions used a temporary package-local probe removed after the passing run."
    ]
  },
  {
    "id": "retain",
    "attempt": 9,
    "revision": "14707d953b145833e0352750a4cdfdb38e1480ec",
    "digest": "587e265c74035966f24efc2435873874065c9929cfb1962a2bbf8389023853aa",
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
    "resolution": "Log the PostgreSQL server version and run the same publication assertions on both supported test images.",
    "limitations": [
      "The PostgreSQL transfer and reindex assertions used a temporary package-local probe removed after the passing run."
    ]
  }
]
```
