---
id: 04-integrate
specification_version: 1
title: Use the same ownership rules for every saved write
status: done
wave: 4
depends_on: [03-publish]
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

# Task 04. Use the same ownership rules for every saved write

## Summary

Connect the scoped reader to the compatible Host for collection, optional backfill, saved refresh and reconciliation.

## In scope

Session Cost server/source_reader.go, collector.go, import.go, reconcile.go, usage_history.go, usage_state_privacy.go, plugin.go and matching tests. Update the SDK pin, Go module and manifest only against a compatible version. Test the paired checkout with a private local SDK override before any release.

## Out of scope

Release publication, changed attribution policy, layout changes and live database edits.

## Acceptance

- All retained paths converge to the same scoped totals. Legacy coverage stays incomplete until proven. A missing capability blocks unsafe writes while live-only costs remain available.
- Inspect payload read counters, revisions, pending recovery and final membership. Ensure unchanged files and unselected parents stay closed during routine checks. Compare to the scoped CLI after each operation.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_review_test.go",
    "docs/plans/codex-usage-ownership/evidence/04-integrate/paired-review.json",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_aggregate.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_aggregate_publish.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_aggregate_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_chunks.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_erasure_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_inventory_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_legacy.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_legacy_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_manifest.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_publish.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_publish_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_seal.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_stage.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_stage_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_target_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_report_coverage.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_report_partial_cost_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_snapshot_retention.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_snapshot_retention_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_snapshot_validate.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_snapshot_validation_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_targets.go",
    "apps/backend/internal/analytics/service/usage_history_ownership.go",
    "apps/backend/internal/plugins/host_usage_history.go",
    "apps/backend/internal/plugins/host_usage_ownership.go",
    "apps/backend/internal/plugins/host_usage_ownership_test.go",
    "docs/plans/codex-usage-ownership/evidence/04-integrate/adapter-all-eight-unpinned.json",
    "docs/plans/codex-usage-ownership/evidence/04-integrate/adapter-cost-state.json",
    "docs/plans/codex-usage-ownership/evidence/04-integrate/attempt29-status-failure.json",
    "docs/plans/codex-usage-ownership/evidence/04-integrate/attempt39-scale-diagnostic.json",
    "docs/plans/codex-usage-ownership/evidence/04-integrate/attempt42-scale-api-parity.json",
    "docs/plans/codex-usage-ownership/evidence/04-integrate/attempt43-pricing-preflight.json",
    "docs/plans/codex-usage-ownership/evidence/04-integrate/cancel-teardown-attempt29.json",
    "docs/plans/codex-usage-ownership/evidence/04-integrate/cancellation-abort-order.txt",
    "docs/plans/codex-usage-ownership/evidence/04-integrate/control-priced-provenance.json",
    "docs/plans/codex-usage-ownership/evidence/04-integrate/cost-availability.txt",
    "docs/plans/codex-usage-ownership/evidence/04-integrate/deadline-green.txt",
    "docs/plans/codex-usage-ownership/evidence/04-integrate/deadline-red.txt",
    "docs/plans/codex-usage-ownership/evidence/04-integrate/desktop-phone-pending-seal-smoke.json",
    "docs/plans/codex-usage-ownership/evidence/04-integrate/desktop-phone-smoke-recheck.json",
    "docs/plans/codex-usage-ownership/evidence/04-integrate/first-failure.json",
    "docs/plans/codex-usage-ownership/evidence/04-integrate/installed-control-attempt27.json",
    "docs/plans/codex-usage-ownership/evidence/04-integrate/installed-control-final.json",
    "docs/plans/codex-usage-ownership/evidence/04-integrate/installed-control-reconciliation.json",
    "docs/plans/codex-usage-ownership/evidence/04-integrate/package-host.txt",
    "docs/plans/codex-usage-ownership/evidence/04-integrate/paired-pricing-provenance.json",
    "docs/plans/codex-usage-ownership/evidence/04-integrate/pending-seal-recovery-tests.txt",
    "docs/plans/codex-usage-ownership/evidence/04-integrate/plugin-checks.txt",
    "docs/plans/codex-usage-ownership/evidence/04-integrate/plugin-contract-inputs.json",
    "docs/plans/codex-usage-ownership/evidence/04-integrate/resumed-import-accounting.txt",
    "docs/plans/codex-usage-ownership/evidence/04-integrate/snapshot-validation-green.txt",
    "docs/plans/codex-usage-ownership/evidence/04-integrate/status-503-bridge.txt",
    "docs/plans/codex-usage-ownership/evidence/04-integrate/strict-receipt-green.txt",
    "docs/plans/codex-usage-ownership/evidence/04-integrate/strict-receipt-red.txt",
    "docs/plans/codex-usage-ownership/evidence/04-integrate/timezone-failure.json",
    "docs/plans/plugins/GRPC-CONTRACT.md",
    "pluginsdk/host_usage_history.go",
    "pluginsdk/host_usage_ownership.go",
    "pluginsdk/host_usage_ownership_test.go",
    "pluginsdk/proto/kandev/plugin/v1/plugin.pb.go",
    "pluginsdk/proto/kandev/plugin/v1/plugin.proto",
    "pluginsdk/proto/kandev/plugin/v1/plugin_grpc.pb.go",
    "pluginsdk/usage_history.go",
    "pluginsdk/usage_history_current_target.go",
    "pluginsdk/usage_history_current_target_test.go",
    "pluginsdk/usage_history_retention_test.go",
    "pluginsdk/usage_ownership.go",
    "pluginsdk/usage_ownership_identity.go",
    "pluginsdk/usage_ownership_proto.go",
    "pluginsdk/usage_ownership_test.go",
    "pluginsdk/usage_ownership_validation.go"
  ],
  "scenarios": [
    {
      "id": "integrate",
      "owner": "04-integrate",
      "ac": [
        "AC-COSTS-USAGE-HISTORY-004.7",
        "AC-COSTS-USAGE-HISTORY-004.8",
        "AC-COSTS-USAGE-HISTORY-004.9"
      ],
      "setup": "An active session precedes a later historical import. An unchanged sibling shares a parent with a changed source across a Host page. Legacy totals and an incompatible Host are controls.",
      "action": "Collect without backfill, import in reverse order, restart, append to one file, check daily then weekly, refresh from the composer and perform an explicit rebuild. Disable and re-enable.",
      "expected": "All retained paths converge to the same scoped totals. Legacy coverage stays incomplete until proven. A missing capability blocks unsafe writes while live-only costs remain available.",
      "check": "Inspect payload read counters, revisions, pending recovery and final membership. Ensure unchanged files and unselected parents stay closed during routine checks. Compare to the scoped CLI after each operation.",
      "surfaces": []
    }
  ]
}
```

## Verification

Follow [setup and evidence](plan.md#verification). Exercise every action above. Capture the first failing assertion and the corrected result independently of any aggregate success status.

```bash
(cd "$PLUGIN_ROOT" && go test -count=1 ./server/... && make sdk-check test vet)
make -C "$PLUGIN_ROOT" verify-package-host KANDEV_PACK_ROOT="$PWD"
```

## Files likely touched

- `pluginsdk/host_usage_history.go`
- `pluginsdk/usage_history.go`
- `apps/backend/internal/plugins/host_usage_history.go`

The scope above lists the separate plugin paths where applicable. Include new test files and generated contracts in the evidence inputs before finishing.

## Dependencies

03-publish

## Risks

A toolbar refresh or legacy CLI fallback can bypass the owner index. Exercise both entry points and verify saved usage independently.

## Parallelism

sequential

## Inputs

Use the [ownership design](../../specs/costs/system-design/codex-usage-ownership.md), the [scale failure](../usage-import-reporting/evidence/04-scale/installed-scale-blocked.json) and the scenario inputs.

## Results

```json
[
  {
    "id": "integrate",
    "attempt": 1,
    "observed": "The first installed control uncovered a wire enum mismatch before claim staging, then a missing source timezone on dated claims. A later sealed generation exposed a transient 503 while status authorization queried through the writer pool; strict receipt handling and read-only snapshot validation now keep success tied to committed publication. The current candidate completed the 8-source control and published all claims with exact token parity. Its amount is absent with missing price coverage, but `cost_basis=estimated` violates the contract that cost provenance exists only when an amount is present. Final installed acceptance is blocked pending the Host projection mapper fix and package rerun.",
    "revision": "core a238eeaed126cea5fa21d28a21683375e23d9893-dirty; plugin 4bf08d03a51747f8eb71138a65a249f24d8dc110-dirty; package candidate 975cc269 (installed control); reader 3e78ef416fa83ec74127d586a69d096c7b8cae59cdd57920f18933baf80c620c",
    "digest": "2ffda6fb734ff23c4647895feea7ce6284deccb1a7bf598150bc352bc25b3024",
    "verdict": "blocked",
    "commands": [
      "GOFLAGS=-modfile=/tmp/session-cost-ownership.mod go test -count=1 ./server/...",
      "GOFLAGS=-modfile=/tmp/session-cost-ownership.mod make sdk-check test vet",
      "go test -trimpath ./... (from core pluginsdk/; no override)",
      "make verify-package-host KANDEV_PACK_ROOT=/root/.kandev/tasks/https-github-com-kdl_melx3asr/kandev"
    ],
    "evidence": [
      "docs/plans/codex-usage-ownership/evidence/04-integrate/first-failure.json",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/timezone-failure.json",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/status-503-bridge.txt",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/strict-receipt-red.txt",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/strict-receipt-green.txt",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/cost-availability.txt",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/plugin-checks.txt",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/adapter-all-eight-unpinned.json",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/paired-pricing-provenance.json"
    ],
    "sha256": {
      "docs/plans/codex-usage-ownership/evidence/04-integrate/first-failure.json": "d0517837baaa1182532e7181b55fed0c38b0cc83d5ee2807e1fbf0fee435e05c",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/timezone-failure.json": "914e1525d8be91d930efa84ba6b79efcb2ad29a2cde8effa07377e95827811fa",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/status-503-bridge.txt": "7185c55e588de3ba6219a17d32ba6613e71b3837a681e7be79006b59c6c4a65d",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/strict-receipt-red.txt": "3a3b131f4298b1e028cde1d7555cdffa61dfacaa96662bad97611150eebecb84",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/strict-receipt-green.txt": "05d689366042c1a603f016d4b5de713cae8cc2d8ace20403d34bfc7f87336d78",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/cost-availability.txt": "ee17501d7af2b5bcbc649f9eadbeab2acf4f3330d4b3f71be78b6f45cb4b8b8a",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/plugin-checks.txt": "c6c9dcc957a896dff866127ac45123905f66035c4e7e16b2025025af8495ab27",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/adapter-all-eight-unpinned.json": "42279a6a967194ba3a229f7ee02a8d9188eb45e6554c464255bb4fa96dbebfe4",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/paired-pricing-provenance.json": "fa3da8f0a9206e58344aa0ba4397b0cf2d59f38a353b1a47b7809698306330fe"
    }
  },
  {
    "id": "integrate",
    "attempt": 2,
    "observed": "The matched installed control completed and published all 8 authorized sources with 1,725 claims and exact token parity. The public usage report returned no cost amount, unknown cost basis, and missing cost coverage for the unpriced control. Its UI request returned HTTP 200 and visibly showed the unavailable usage amount and cost basis. The complete server, reader, Node, SDK, vet, and package checks passed.",
    "resolution": "The source reader and Go adapter now round-trip all three Tokscale cost source values and attach the source timezone to dated claims. The Host validates existing snapshots through its read-only path, acknowledges only a matching committed receipt, and leaves legacy rows until an explicit reconstruction proves their dated coverage. Missing amounts carry no public cost basis or pricing provenance; numeric zero remains present and priced. Routine writes use explicit admitted targets and preserve the full prior roster without opening unchanged or unselected payloads.",
    "revision": "core a238eeaed126cea5fa21d28a21683375e23d9893; core file digest cda6b2f36db9d6fdeedc1656ddef8954b5578545d75df1b95d957fff208c109f; plugin 4bf08d03a51747f8eb71138a65a249f24d8dc110; plugin file digest 0176941d8afb51d783c90f274caa6b34f9019ebb9cec51e94cdd4db9597cf207; package 975cc269221f9a1ac31450d02be82766087b507edab6a77c0dada9fd0f2e8088; plugin binary d6821b09e817ad69245c24d26bd9770e1e912374d9677e4a4002740326e05547; reader 3e78ef416fa83ec74127d586a69d096c7b8cae59cdd57920f18933baf80c620c; Host 6b33811d4a6913b6bf1025c5da0446205bf12b253fcb4c393e4b60ef2d0d1eb9",
    "digest": "48f495085ac0f065839b5a7b0bea71ab88ffec74f8370cb33801362a2ea06804",
    "verdict": "pass",
    "commands": [
      "GOFLAGS=-modfile=/tmp/session-cost-ownership.mod go test -count=1 ./server/...",
      "TMPDIR=/root/.cache/kdev-control/runs/ownership-3ff2/tmp CARGO_HOME=/tmp/session-cost-cargo-home CARGO_TARGET_DIR=/tmp/session-cost-reader-target RUST_TARGET_DIR=/tmp/session-cost-reader-target GOFLAGS=-modfile=/tmp/session-cost-ownership.mod make sdk-check test vet",
      "go test -trimpath ./... (from core pluginsdk/; no override)",
      "make verify-package-host KANDEV_PACK_ROOT=/root/.kandev/tasks/https-github-com-kdl_melx3asr/kandev",
      "installed control-only E2E, matched package/Host pair"
    ],
    "evidence": [
      "docs/plans/codex-usage-ownership/evidence/04-integrate/first-failure.json",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/timezone-failure.json",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/status-503-bridge.txt",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/strict-receipt-red.txt",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/strict-receipt-green.txt",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/cost-availability.txt",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/adapter-cost-state.json",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/adapter-all-eight-unpinned.json",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/control-priced-provenance.json",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/paired-pricing-provenance.json",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/deadline-green.txt",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/snapshot-validation-green.txt",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/plugin-checks.txt",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/plugin-contract-inputs.json",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/package-host.txt",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/installed-control-final.json",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/codex-usage-ownership/evidence/04-integrate/sdk-recheck.txt"
    ],
    "sha256": {
      "docs/plans/codex-usage-ownership/evidence/04-integrate/first-failure.json": "d0517837baaa1182532e7181b55fed0c38b0cc83d5ee2807e1fbf0fee435e05c",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/timezone-failure.json": "914e1525d8be91d930efa84ba6b79efcb2ad29a2cde8effa07377e95827811fa",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/status-503-bridge.txt": "7185c55e588de3ba6219a17d32ba6613e71b3837a681e7be79006b59c6c4a65d",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/strict-receipt-red.txt": "3a3b131f4298b1e028cde1d7555cdffa61dfacaa96662bad97611150eebecb84",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/strict-receipt-green.txt": "05d689366042c1a603f016d4b5de713cae8cc2d8ace20403d34bfc7f87336d78",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/cost-availability.txt": "ee17501d7af2b5bcbc649f9eadbeab2acf4f3330d4b3f71be78b6f45cb4b8b8a",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/adapter-cost-state.json": "bd38036b8decd413d970c6f43fa1ca7b906d8045c80a284e5ab0f8835996884d",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/adapter-all-eight-unpinned.json": "42279a6a967194ba3a229f7ee02a8d9188eb45e6554c464255bb4fa96dbebfe4",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/control-priced-provenance.json": "c15810a9d9a9135399efac0a2cf701e8ee8aa54da2432b30ca4e17388571c364",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/paired-pricing-provenance.json": "fa3da8f0a9206e58344aa0ba4397b0cf2d59f38a353b1a47b7809698306330fe",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/deadline-green.txt": "bd536df1dd898008c7494d7b60fba9729c843a350bcf129258d958726b710882",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/snapshot-validation-green.txt": "34e8358d1b12a9cdc71100d7071ed582f2b0bb0ecb0a0830b433c24114d337fc",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/plugin-checks.txt": "c6c9dcc957a896dff866127ac45123905f66035c4e7e16b2025025af8495ab27",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/plugin-contract-inputs.json": "dca868a5d7114718adcbb5e2143a005b14ef0bfe79f05f487f173fd0ac22b3d0",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/package-host.txt": "ae7e74d88925a7444b224705ff663f6364e07342b9728442a2956d3affb62c21",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/installed-control-final.json": "76898dcbf0743f16ea12745af752bb7c090c6d3ce7c60333a96154831d4631de",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/codex-usage-ownership/evidence/04-integrate/sdk-recheck.txt": "31eaec371655378ca84eb517b040752f78853389933c131365feefbc7f5963ec"
    }
  },
  {
    "id": "integrate",
    "observed": "The matched installed control imported all 8 authorized sources, published 1,725 claims across 8 sources, and matched every token total against the pinned Tokscale CLI. The unpriced amount remained absent with unknown basis and missing coverage; the usage API returned HTTP 200 and the UI showed unavailable cost. The pre-import source-access count was zero. A forced daily reconciliation after restart completed with HTTP 200 and advanced its next-due time. The full server and SDK suites include snapshot-retention, multi-page preparation, admitted-source, legacy reconstruction, cancellation, toolbar pending recovery, and reader wire regressions.",
    "resolution": "Closed the paired runtime checks with the private SDK override, while keeping public SDK and Host-version pins unchanged. Cost provenance distinguishes absent pricing from a known zero; role-pinned snapshots survive workspace rollover and publication promotes only a committed generation. Target preparation resumes across bounded pages without opening unchanged payloads.",
    "revision": "core a238eeaed126cea5fa21d28a21683375e23d9893; core files dcf53ce20e5b49da6ab620584de3e6833aebbc7a837b775fa291fd3a7bbd858e; plugin 4bf08d03a51747f8eb71138a65a249f24d8dc110; plugin files 8a601afca58235c3f7fb11c045afe52247ab01f0e0071e56834d1b2fdd9fd8c8; package c874a42b923b4cdd526e84a60694c8e56d08dcdea6bc53c727184468b81dc6cd; plugin binary 36f938ba9470c80e5d538cee03a6e54d4f02111b94572cfb682dc97cafe62701; reader 3e78ef416fa83ec74127d586a69d096c7b8cae59cdd57920f18933baf80c620c; Host 2342271d7037172cca23aba46a032232f0f2ab9bd0613cc373a85f38e745463a",
    "digest": "d3eef06d1d876b79850c0141726faccc82aee38a85721f117bbca4ffe3325916",
    "verdict": "pass",
    "commands": [
      "TMPDIR=/root/.cache/kdev-control/runs/ownership-3ff2/tmp CARGO_HOME=/tmp/session-cost-cargo-home CARGO_TARGET_DIR=/tmp/session-cost-reader-target RUST_TARGET_DIR=/tmp/session-cost-reader-target GOFLAGS=\"-trimpath -modfile=/tmp/session-cost-ownership.mod\" make test vet check-format",
      "go test ./... (from core pluginsdk/, without a module override)",
      "node ../scripts/pluginsdk/check-proto-generation.mjs (from core pluginsdk/)",
      "make verify-package-host KANDEV_PACK_ROOT=/root/.kandev/tasks/https-github-com-kdl_melx3asr/kandev (from paired plugin checkout)",
      "matched installed control import and forced daily reconciliation after restart"
    ],
    "evidence": [
      "docs/plans/codex-usage-ownership/evidence/04-integrate/installed-control-reconciliation.json",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/package-host.txt",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/plugin-checks.txt",
      "docs/plans/usage-import-reporting/evidence/04-integrate/plugin-contract-inputs.json",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/04-integrate/sdk-recheck.txt",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/adapter-all-eight-unpinned.json",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/paired-pricing-provenance.json",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/strict-receipt-green.txt",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/snapshot-validation-green.txt",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/cost-availability.txt"
    ],
    "attempt": 3,
    "sha256": {
      "docs/plans/codex-usage-ownership/evidence/04-integrate/installed-control-reconciliation.json": "60daac52a9f394f94e53255f65107e013128f568378fc304a4c72c0379494656",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/package-host.txt": "bc2e3fa3b8b6b62e4bd26f2186d62110cb94e2a315a8112a5152e8a78b132ca8",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/plugin-checks.txt": "dd7c066322772c0e8816c317d4ddd76f156e6460ed88edd9bb1c02fc93d040ae",
      "docs/plans/usage-import-reporting/evidence/04-integrate/plugin-contract-inputs.json": "858bd8f90f5a84f0a396234bc019c693f7b1b8acd86d32608a60d049c0bb5e51",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/04-integrate/sdk-recheck.txt": "9a9b1ca75a404d36ae405d68f767f9651f48fe200c1895dc3dbe85b782c9ee15",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/adapter-all-eight-unpinned.json": "42279a6a967194ba3a229f7ee02a8d9188eb45e6554c464255bb4fa96dbebfe4",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/paired-pricing-provenance.json": "fa3da8f0a9206e58344aa0ba4397b0cf2d59f38a353b1a47b7809698306330fe",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/strict-receipt-green.txt": "05d689366042c1a603f016d4b5de713cae8cc2d8ace20403d34bfc7f87336d78",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/snapshot-validation-green.txt": "34e8358d1b12a9cdc71100d7071ed582f2b0bb0ecb0a0830b433c24114d337fc",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/cost-availability.txt": "ee17501d7af2b5bcbc649f9eadbeab2acf4f3330d4b3f71be78b6f45cb4b8b8a"
    }
  },
  {
    "id": "integrate",
    "attempt": 4,
    "observed": "Attempt42 used the matched package with the earlier Host. After restart it reported 324 found, 323 imported, and one unverified; token, per-session, and replay-sibling parity matched. The priced assertion returned no aggregate amount with partial coverage because the private scale fixture omitted its custom pricing file. This attempt is preserved as a setup failure for pricing, not as cost parity evidence.",
    "resolution": "The source counts and token attribution are verified independently. A same-config 400-token CLI/reader preflight now confirms $0.004 (40 subcents); the current Host also contains the known-cost subtotal fix and the desktop/phone review passed on the updated pair.",
    "revision": "core a238eeaed126cea5fa21d28a21683375e23d9893; plugin 4bf08d03a51747f8eb71138a65a249f24d8dc110; package 9be5f8567d3f01b01ae68866369c467ffff46499f789961eeb02d74c7d19c58d; plugin binary 07331b8d6fd24a7597dfe72039064b6846789fa40d4c75ccf5013ba13395eb30; reader 3e78ef416fa83ec74127d586a69d096c7b8cae59cdd57920f18933baf80c620c; Host c5363a7af534ce1e4ee5a8aeb36dd5dfe2b7fba44fe084e24178d99d434cacc1",
    "digest": "1343e11871158f11e360ac1f2d91290008d83ca9752910eacbd5eba19c3b4087",
    "verdict": "blocked",
    "commands": [
      "installed 325-target scale restart/resume; matched package/Host pair"
    ],
    "evidence": [
      "docs/plans/codex-usage-ownership/evidence/04-integrate/attempt42-scale-api-parity.json"
    ],
    "sha256": {
      "docs/plans/codex-usage-ownership/evidence/04-integrate/attempt42-scale-api-parity.json": "284e71588ad8d6736ea88d52fcbebf2763602abb45e49c7d3ea7da37debb4c3e"
    }
  },
  {
    "id": "integrate",
    "attempt": 5,
    "observed": "Attempt42 on package 9be5 with the preceding Host confirmed resumed counts of 324 found, 323 imported, and one unverified, with matching token, per-session, and replay-sibling totals. Its priced assertion is preserved as a fixture setup failure because the custom pricing file was absent. The current package/Host pair (package 9be5, Host 76e6) passed archive verification and independent desktop/phone smoke review. Full plugin gates and the reader/CLI 400-token pricing preflight also passed.",
    "resolution": "Final ownership outcomes are counted once after validation, including after index rebuild. The current Host retains a known priced subtotal when another contribution is unknown and marks cost coverage partial; the focused Host regression covers that behavior. Unknown cost stays absent, known zero stays present, and no release pins changed. The full scale matrix remains separately tracked.",
    "revision": "core a238eeaed126cea5fa21d28a21683375e23d9893 files 28cb1b1bf6c9b94e3388462a2f2315b703a0a85f8bc1710b2426ff172977c242; plugin 4bf08d03a51747f8eb71138a65a249f24d8dc110 files a26e334cebf5a64c844df596991d858d23faa7e66be23838f0e1c55f8114ae66; package 9be5f8567d3f01b01ae68866369c467ffff46499f789961eeb02d74c7d19c58d; plugin binary 07331b8d6fd24a7597dfe72039064b6846789fa40d4c75ccf5013ba13395eb30; reader 3e78ef416fa83ec74127d586a69d096c7b8cae59cdd57920f18933baf80c620c; Host 76e6ce5b7b2c6dab48d29da9f5a354a294c8b2f461a7fd70a31fd166ee142e39",
    "digest": "1343e11871158f11e360ac1f2d91290008d83ca9752910eacbd5eba19c3b4087",
    "verdict": "pass",
    "commands": [
      "TMPDIR=/root/.cache/kdev-control/runs/ownership-3ff2/tmp CARGO_HOME=/tmp/session-cost-cargo-home CARGO_TARGET_DIR=/tmp/session-cost-reader-target RUST_TARGET_DIR=/tmp/session-cost-reader-target KANDEV_PACK_ROOT=/root/.kandev/tasks/https-github-com-kdl_melx3asr/kandev GOFLAGS='-trimpath -modfile=/tmp/session-cost-ownership.mod' go test ./server -run '^TestHistoricalUsageHistoryResumeRebuildsTheRetainedIndex$' -count=1",
      "TMPDIR=/root/.cache/kdev-control/runs/ownership-3ff2/tmp CARGO_HOME=/tmp/session-cost-cargo-home CARGO_TARGET_DIR=/tmp/session-cost-reader-target RUST_TARGET_DIR=/tmp/session-cost-reader-target KANDEV_PACK_ROOT=/root/.kandev/tasks/https-github-com-kdl_melx3asr/kandev GOFLAGS='-trimpath -modfile=/tmp/session-cost-ownership.mod' go test ./server -count=1",
      "TMPDIR=/root/.cache/kdev-control/runs/ownership-3ff2/tmp CARGO_HOME=/tmp/session-cost-cargo-home CARGO_TARGET_DIR=/tmp/session-cost-reader-target RUST_TARGET_DIR=/tmp/session-cost-reader-target KANDEV_PACK_ROOT=/root/.kandev/tasks/https-github-com-kdl_melx3asr/kandev GOFLAGS='-trimpath -modfile=/tmp/session-cost-ownership.mod' make sdk-check test vet",
      "make verify-package-host KANDEV_PACK_ROOT=/root/.kandev/tasks/https-github-com-kdl_melx3asr/kandev",
      "paired installed desktop/phone smoke review on package and Host in current pair"
    ],
    "evidence": [
      "docs/plans/codex-usage-ownership/evidence/04-integrate/attempt42-scale-api-parity.json",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/attempt43-pricing-preflight.json",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/desktop-phone-smoke-recheck.json",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/package-host.txt",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/plugin-checks.txt",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/plugin-contract-inputs.json",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/resumed-import-accounting.txt"
    ],
    "sha256": {
      "docs/plans/codex-usage-ownership/evidence/04-integrate/attempt42-scale-api-parity.json": "284e71588ad8d6736ea88d52fcbebf2763602abb45e49c7d3ea7da37debb4c3e",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/attempt43-pricing-preflight.json": "04b38a035de1ec9bceffff61fdfae539323d9e5a2eafcc986787ad0b88f4b569",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/desktop-phone-smoke-recheck.json": "e28a3e25892ea919476720f929787363659db275e1982c7dccece6a9a56a5eff",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/package-host.txt": "90f019786a16be1573229ff273f502d654a859b6998b6c2587abac5d3b27deb3",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/plugin-checks.txt": "1aa1f56c892c79f500ba5572a0a025fa44eda27c32830e3815e3d6ac2a0a5f2b",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/plugin-contract-inputs.json": "41fe7b05be66befa97508377be46b778055dc5a5cfee32eee19ead380c001c5a",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/resumed-import-accounting.txt": "b0e7b7829858a128156d8695c69d5ed61b932f918deed04f8d0b07361961c67a"
    }
  },
  {
    "id": "integrate",
    "attempt": 6,
    "observed": "Attempt49 reproduced the resume defect on the previous paired build: the first 54,820-claim generation sealed and recorded a receipt but did not publish; after restart, the plugin read the same 54,820 claims again and a second Seal failed with scope_changed. The scope generation remained unpublished.",
    "resolution": "Added a bounded private pending-seal checkpoint containing only the exact generation identity, manifest digest/counts, and hashed target outcomes. Resume retries the same Seal and validates its committed receipt without rerunning the claim reader. Cancellation aborts unconfirmed staging first and only recovers a generation after an exact matching sealed/committed conflict.",
    "revision": "Attempt49 package 9be5f8567d3f01b01ae68866369c467ffff46499f789961eeb02d74c7d19c58d; plugin 07331b8d6fd24a7597dfe72039064b6846789fa40d4c75ccf5013ba13395eb30; reader 3e78ef416fa83ec74127d586a69d096c7b8cae59cdd57920f18933baf80c620c; Host 76e6ce5b7b2c6dab48d29da9f5a354a294c8b2f461a7fd70a31fd166ee142e39",
    "digest": "bc413641c67d390644e1f834ff8392080113cf869b99077cef5e999369286672",
    "verdict": "fail",
    "commands": [
      "installed 325-target restart/resume reproduction on the matched package/Host pair"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt49/lifecycle/ownership-scale_restart_resume.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt49/installed-stage-failure.json"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt49/lifecycle/ownership-scale_restart_resume.json": "60ca382f162fdaa0776407d876533a21fc377f200be680cd77de52ac26a34643",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt49/installed-stage-failure.json": "02497f0c17e11c56a6116fcad3edceb6e69baf7beae98d282df7348018a23dd2",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/plugin-contract-inputs.json": "084c2309db3cf2f004060bba2a3d75f938edc100d60140a9aa828f6ad495d6b4"
    }
  },
  {
    "id": "integrate",
    "attempt": 7,
    "observed": "Attempt50 passed the installed pending-seal recovery and repeat gates on the final matched package/Host pair. The durable pending seal completed with exactly one claim-reader pass and no reader claim events after the seal; the restarted import completed 324 found, 323 imported, and one unverified with exact token totals and per-session/replay checks. Repeat import and five weekly reconciliation checkpoints passed. Cancellation cleanup cleared staging, receipt, publication, and reader state in 28 ms. The API cost aggregate was 28,840 subcents versus 28,841 expected, marked matched by the scale oracle gate, with partial coverage and mixed basis. The run stopped before its later changed-API parity gate because the offline CLI executable was unavailable; the complete matrix remains in Task 04-scale.",
    "resolution": "The pending seal is now replayed by generation identity after restart. A pre-seal checkpoint cannot publish on Cancel; Abort is attempted first with a bounded context. Exact receipt validation, real scope-change invalidation, bounded pending-state size/privacy, and source no-reread behavior are covered by server regressions. Independent desktop and phone smoke and package verification passed on the same pair.",
    "revision": "Core a238eeaed126cea5fa21d28a21683375e23d9893; Host 76e6ce5b7b2c6dab48d29da9f5a354a294c8b2f461a7fd70a31fd166ee142e39; plugin 4bf08d03a51747f8eb71138a65a249f24d8dc110; plugin contract file digest 820001e4e10dde8088fdd08cd706f9dacadc29259ff24a0201ea28316394c7ca; package a8cd26a14b77fc45d584acfd01aa89fe43e481bad3e8777803e4cd175c891dda; plugin binary 8d0c8b47d7ca74c7a7a9ea0ccdab5f4661b452068abd5d898d127c8bfb0112f8; reader 0d3dbf5910ab1f6752de79b7dd7bd2b9662f952e84033b1d20bcbc2b71ebed21",
    "digest": "bc413641c67d390644e1f834ff8392080113cf869b99077cef5e999369286672",
    "verdict": "pass",
    "commands": [
      "GOFLAGS='-trimpath -modfile=/tmp/session-cost-ownership.mod' make sdk-check test vet (plugin checkout)",
      "make verify-package-host KANDEV_PACK_ROOT=/root/.kandev/tasks/https-github-com-kdl_melx3asr/kandev",
      "Attempt50 installed 325-target restart/resume, pending-seal replay, repeat import, cancellation teardown, and five weekly reconciliation checkpoints",
      "independent installed desktop and phone smoke on the exact matched package/Host pair"
    ],
    "evidence": [
      "docs/plans/codex-usage-ownership/evidence/04-integrate/plugin-contract-inputs.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/plugin-gates.txt",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/verify-package-host.summary.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/pending-seal-recovery.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/scale-api-parity.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/cancellation-teardown.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/restart-readiness.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/import-progress.jsonl",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/pending-seal-recovery-tests.txt",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/desktop-phone-pending-seal-smoke.json",
      "~/.cache/kdev-control/runs/ownership-3ff2/final-smoke.log",
      "~/.cache/kdev-control/runs/ownership-3ff2/smoke-new.txt",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/partial-ui-state.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/safe-failure-location.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/launcher-result.json"
    ],
    "sha256": {
      "docs/plans/codex-usage-ownership/evidence/04-integrate/plugin-contract-inputs.json": "084c2309db3cf2f004060bba2a3d75f938edc100d60140a9aa828f6ad495d6b4",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/plugin-gates.txt": "baa3198e2c9768be33ffc7e32959d6b5ff50aa421bf41be9483a58acd66d3534",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/verify-package-host.summary.json": "189e60a7aef61614e52064198dd00f00e1ed451ce098c51691ef24c8d0dcf2d1",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/pending-seal-recovery.json": "aa7b68ba2d749d764e591e9962f99ab004e60e40c5734577350e07819dcebcd3",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/scale-api-parity.json": "9f23815ce9875431ff1baeef04d3caa025be5651007a1261f09313f3463dabe4",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/cancellation-teardown.json": "b4b62ce6a4df683946e966b215a1f76b845b1925c690adca8e4a5563977b3020",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/restart-readiness.json": "f819c6b0050cf7312a3c8a9dfcaeea986f1df327c43d24224346d4e2dcaa81c8",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/import-progress.jsonl": "b8b4ea7819eaaff14c2fc60167d099f8aeeb551adbea68a9be9fb25011a37ab6",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/pending-seal-recovery-tests.txt": "711e17efa5826ad6ea8c151f383e2c5355600950ac4ea207e42f2f3f90537879",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/desktop-phone-pending-seal-smoke.json": "719569fda84f36dfc0a40119f7c47841be5516d9b6bfadacf20517fa697f160c",
      "~/.cache/kdev-control/runs/ownership-3ff2/final-smoke.log": "e3502daf46c87dfbe3ec46a95ac165de63e9bff56416ead764cda3b964e9c8c5",
      "~/.cache/kdev-control/runs/ownership-3ff2/smoke-new.txt": "a91ae433e08574737161fe0d1dcd89d4385ed8b123f8128d80b5353bcf02676c",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/partial-ui-state.json": "954e0cc8b388e044d094e490f24c37dce84b55948b08b88f1762e4143254e7c4",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/safe-failure-location.json": "47d975a7b3062f4bde1bf31e36965a6e814795882b43e3dbc36b81c3f2557abb",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/launcher-result.json": "220bd47cf7945a4bfe0f927915d9e87d64e874f8bfb76037f87c6ab6ac4f59c1"
    }
  },
  {
    "id": "integrate",
    "attempt": 8,
    "observed": "Merged SDK race tests and vet, focused Host tests, 12 reader tests, plugin Go tests, 87 Node tests and plugin vet passed. The previous installed scenario and visual checks remain applicable.",
    "resolution": "Regenerated the merged protobuf and checked the additive SDK, required store catalog and public contract changes. The usage implementation and tested UI paths are unchanged.",
    "revision": "Core integration on 5c7be37b6617 and plugin integration on d5e0f77, using a local SDK module override. Earlier installed run revisions are retained above.",
    "digest": "e38dae4787bd2b5af3b3b0f65b760181c5d39b36a3573981357565e26677d695",
    "verdict": "pass",
    "commands": [
      "make -C pluginsdk proto test vet",
      "cd apps/backend && go test -trimpath -tags fts5 ./internal/analytics/repository/sqlite ./internal/plugins/... ./internal/persistence/requiredstores ./internal/persistence/storeconformance -run \"UsageHistory|UsageReport|UsageOwnership|UsageCollection|RequiredStores|TestCatalog|TestUpgrade\"",
      "make sdk-check test vet (plugin with paired SDK override)"
    ],
    "evidence": [
      "docs/plans/codex-usage-ownership/evidence/04-integrate/plugin-contract-inputs.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/plugin-gates.txt",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/verify-package-host.summary.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/pending-seal-recovery.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/scale-api-parity.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/cancellation-teardown.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/restart-readiness.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/import-progress.jsonl",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/pending-seal-recovery-tests.txt",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/desktop-phone-pending-seal-smoke.json",
      "~/.cache/kdev-control/runs/ownership-3ff2/final-smoke.log",
      "~/.cache/kdev-control/runs/ownership-3ff2/smoke-new.txt",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/partial-ui-state.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/safe-failure-location.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/launcher-result.json",
      "~/.cache/kdev-control/runs/ownership-3ff2/sdk-recheck.log",
      "~/.cache/kdev-control/runs/ownership-3ff2/combined-host.log",
      "~/.cache/kdev-control/runs/ownership-3ff2/paired-tests.log",
      "~/.cache/kdev-control/runs/ownership-3ff2/later-tests.log"
    ],
    "sha256": {
      "docs/plans/codex-usage-ownership/evidence/04-integrate/plugin-contract-inputs.json": "084c2309db3cf2f004060bba2a3d75f938edc100d60140a9aa828f6ad495d6b4",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/plugin-gates.txt": "baa3198e2c9768be33ffc7e32959d6b5ff50aa421bf41be9483a58acd66d3534",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/verify-package-host.summary.json": "189e60a7aef61614e52064198dd00f00e1ed451ce098c51691ef24c8d0dcf2d1",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/pending-seal-recovery.json": "aa7b68ba2d749d764e591e9962f99ab004e60e40c5734577350e07819dcebcd3",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/scale-api-parity.json": "9f23815ce9875431ff1baeef04d3caa025be5651007a1261f09313f3463dabe4",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/cancellation-teardown.json": "b4b62ce6a4df683946e966b215a1f76b845b1925c690adca8e4a5563977b3020",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/restart-readiness.json": "f819c6b0050cf7312a3c8a9dfcaeea986f1df327c43d24224346d4e2dcaa81c8",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/import-progress.jsonl": "b8b4ea7819eaaff14c2fc60167d099f8aeeb551adbea68a9be9fb25011a37ab6",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/pending-seal-recovery-tests.txt": "711e17efa5826ad6ea8c151f383e2c5355600950ac4ea207e42f2f3f90537879",
      "docs/plans/codex-usage-ownership/evidence/04-integrate/desktop-phone-pending-seal-smoke.json": "719569fda84f36dfc0a40119f7c47841be5516d9b6bfadacf20517fa697f160c",
      "~/.cache/kdev-control/runs/ownership-3ff2/final-smoke.log": "e3502daf46c87dfbe3ec46a95ac165de63e9bff56416ead764cda3b964e9c8c5",
      "~/.cache/kdev-control/runs/ownership-3ff2/smoke-new.txt": "a91ae433e08574737161fe0d1dcd89d4385ed8b123f8128d80b5353bcf02676c",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/partial-ui-state.json": "954e0cc8b388e044d094e490f24c37dce84b55948b08b88f1762e4143254e7c4",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/safe-failure-location.json": "47d975a7b3062f4bde1bf31e36965a6e814795882b43e3dbc36b81c3f2557abb",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt50/launcher-result.json": "220bd47cf7945a4bfe0f927915d9e87d64e874f8bfb76037f87c6ab6ac4f59c1",
      "~/.cache/kdev-control/runs/ownership-3ff2/sdk-recheck.log": "72719f6f8041678d3d15b62235d3c1298ddb3353a46a9e790cdfd36195849ac9",
      "~/.cache/kdev-control/runs/ownership-3ff2/combined-host.log": "2d3d0b20f0e68cd7321712a3144256b11f8448f89a2053c1f2096b65b59f266f",
      "~/.cache/kdev-control/runs/ownership-3ff2/paired-tests.log": "4291faf21126ca73fb84b8540321d6b4a580f676e99adf02498124e1213186d6",
      "~/.cache/kdev-control/runs/ownership-3ff2/later-tests.log": "1f9bde2b9c45e04c48309724c147853396ae0f529623af95f9ee8c9a5f26277b"
    }
  },
  {
    "id": "integrate",
    "attempt": 9,
    "observed": "18 repository tests passed on SQLite and PostgreSQL 18.6, including a same-currency summary with one missing amount. The plugin recovered both final states and aborted unsealed staging. The SDK race suite and vet passed. The earlier installed and browser evidence predates this focused recheck.",
    "resolution": "Reviewed collector isolation, trusted aggregate repair, partial costs and the sealed and committed cancellation responses. SDK validator helpers preserve the wire format.",
    "revision": "Core ffc2ebbf1b0c7116167d9e125f9645039f265031 with Session Cost 9d7b825b91e7251b8e8ff29e57f4b1139898b047 and a private SDK override.",
    "digest": "54624ddfcc9a215dc3d043e5aea70ec7fc8b9330d03767c3b5ac642b6fddf24b",
    "verdict": "pass",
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
    }
  },
  {
    "id": "integrate",
    "attempt": 10,
    "observed": "Claim transfer and complete history retention passed on SQLite, PostgreSQL 16.16 and 18.6. Only the test version check changed. Prior browser checks still apply.",
    "resolution": "Log the PostgreSQL server version and run the same publication assertions on both supported test images.",
    "revision": "14707d953b145833e0352750a4cdfdb38e1480ec",
    "digest": "025fc2cc473b166548a0e41d1dbc07d922887fbbb0e38f5abbd03203a48fbd6b",
    "verdict": "pass",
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
    }
  }
]
```
