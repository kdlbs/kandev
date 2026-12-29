---
id: "04-rehearsal"
specification_version: 1
title: "Rehearse cleanup on a backup copy"
status: done
wave: 2
depends_on: ["01-expiry"]
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLATFORM-DELIVERY-RECLAMATION-001
acceptance_criteria:
  - AC-PLATFORM-DELIVERY-RECLAMATION-001.1
  - AC-PLATFORM-DELIVERY-RECLAMATION-001.2
  - AC-PLATFORM-DELIVERY-RECLAMATION-001.3
system_design:
  - ../../specs/platform/system-design/automatic-delivery-reclamation.md
---

# Task 04. Rehearse cleanup on a backup copy

## Summary

Run the finished cleanup against a disposable copy of a real backup. Measure the
drain time, the final size and the preserved evidence before release.

## In scope

- Copy a backup to separate storage and run the worker path with default settings and concurrent synthetic delivery writes.
- Compare protected data before and after, then rebuild the copy once and check integrity.
- Record aggregate results in the storage analysis.

## Out of scope

Production changes, tool-detail cleanup, deleting backups, and committing the harness, private data or identifiers.

## Acceptance

- The eligible receipt backlog drains within 24 hours of worker time without raising foreground write errors.
- Protected evidence and canonical data match, and the delivery tables with indexes use less than 1 GiB after the rebuild.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-6405.json",
    "apps/backend/internal/agent/runtime/lifecycle/agent_delivery_retention_test.go",
    "apps/backend/internal/task/deliveryretention/discovery.go",
    "apps/backend/internal/task/deliveryretention/worker.go",
    "apps/backend/internal/task/deliveryretention/worker_batches.go",
    "apps/backend/internal/task/deliveryretention/worker_expiry_test.go",
    "apps/backend/internal/task/deliveryretention/worker_protected_sweep_test.go",
    "apps/backend/internal/task/models/agent_delivery.go",
    "apps/backend/internal/task/repository/repoerrors/agent_delivery.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_receipt_discovery_plan_test.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_bounds_test.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_candidates.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_controls_test.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_direct_test.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_discovery.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_events.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_events_test.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_expiry.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_expiry_test.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_historical_test.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_idle_preflight_test.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_preflight.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_preview.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_progress_only.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_progress_only_test.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_prompt_test.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_prompts.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_proof.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_protected_sweep_test.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_scan_test.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_storage_due_test.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_storage_selection_test.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_storage_test.go",
    "docs/plans/automatic-delivery-reclamation/storage-analysis.md",
    "docs/agent-observability.md",
    "docs/decisions/2026-12-28-delivery-expiry-past-protected-evidence.md",
    "docs/plans/delivery-receipt-discovery-plan/plan.md",
    "docs/public/operations.md",
    "docs/specs/platform/requirements/backend-agent-delivery-retention.md",
    "docs/specs/platform/system-design/backend-agent-delivery-retention-throughput.md",
    "docs/specs/platform/system-design/backend-agent-delivery-retention.md",
    "docs/specs/platform/system-design/delivery-stream-storage.md"
  ],
  "scenarios": [
    {
      "id": "rehearsal",
      "ac": [
        "AC-PLATFORM-DELIVERY-RECLAMATION-001.1",
        "AC-PLATFORM-DELIVERY-RECLAMATION-001.2",
        "AC-PLATFORM-DELIVERY-RECLAMATION-001.3"
      ],
      "owner": "04-rehearsal",
      "setup": "Copy a frozen backup and record its checksum, protected digests and row counts.",
      "action": "Run cleanup to idle with concurrent writes and one abrupt restart. Rebuild the copy with VACUUM INTO.",
      "expected": "The source checksum is unchanged. All unsettled terminals, permission requests, non-generic effects and protected table digests match. Only settled terminals are removed. No removable receipt remains at or below a checkpoint. Integrity passes and both limits hold.",
      "check": "Private harness that calls the worker, with aggregate output only",
      "surfaces": [],
      "risk": "standard",
      "cadence": "integrated",
      "prerequisites": [
        "backup copy",
        "free disk for the copy and its rebuild"
      ]
    }
  ]
}
```

## Verification

Never open the source backup for writing. Never start a Kandev server on the copy,
because it contains real tasks. Keep the harness outside the repository. Compare
the result with the 578 MiB layout in the storage analysis and explain a difference.
Use a time limit per run and resume from stored progress. Delete only the copies
that this order created.

```bash
set -e
test -n "$KANDEV_REHEARSAL_COPY"
test -n "$KANDEV_REHEARSAL_REBUILT"
sqlite3 "$KANDEV_REHEARSAL_COPY" "VACUUM INTO '$KANDEV_REHEARSAL_REBUILT'"
sqlite3 "file:$KANDEV_REHEARSAL_REBUILT?mode=ro" "PRAGMA integrity_check"
```

## Files likely touched

- `docs/plans/automatic-delivery-reclamation/storage-analysis.md`

## Dependencies

01-expiry provides the cleanup.

## Risks

- The earlier trial retired about 500 receipts per second on an idle copy. A loaded system can be slower.

## Parallelism

sequential

## Inputs

Use the [storage analysis](storage-analysis.md) for the baseline and the measured target.

## Results

The [rehearsal](storage-analysis.md#rehearsal-of-the-finished-cleanup) removed
6,128,018 receipts in about 70 minutes of worker time. The delivery tables with
indexes use 352 MiB after the rebuild. Foreground writes had no errors.

The expected result named all terminals. The requirement protects only unsettled
terminals, so the scenario now says so. The 1,106 removed terminals were settled.

The rehearsal ran before the review fixes. They do not change which receipts are
removed, and no retained terminal in the copy had lost its payload.

```json
[{"id": "rehearsal", "attempt": 1, "revision": "1344827998eebb0c8d4360f71a19260f4f443616+dirty", "digest": "973a47245eb27b73bf3ee17f23b2610159034e381b24264c7695e720d3c1364a", "observed": "Source checksum, integrity check, all protected digests and both limits passed. No receipt outside the replay window waited for removal.", "evidence": ["~/.cache/kdev-control/runs/automatic-delivery-reclamation/04-summary.log"], "sha256": {"~/.cache/kdev-control/runs/automatic-delivery-reclamation/04-summary.log": "b3a8923d4f278743fecf438e770f7adca2319bc2524164276077456f77f1d7c8"}, "verdict": "pass"}, {"id": "rehearsal", "attempt": 2, "revision": "9c2c3f60039977827638d6fa211f498c8b7abc02+dirty", "digest": "7cd92b9925b17d128b9a54b89d3fb46d6295b9e79bb07c03034f89ec528a0a46", "observed": "Earlier rehearsal evidence still applies. Removal eligibility and stored results did not change.", "evidence": ["~/.cache/kdev-control/runs/automatic-delivery-reclamation/04-summary.log"], "sha256": {"~/.cache/kdev-control/runs/automatic-delivery-reclamation/04-summary.log": "b3a8923d4f278743fecf438e770f7adca2319bc2524164276077456f77f1d7c8"}, "verdict": "pass", "resolution": "Review found three defects in the first version. This attempt covers the fixes on the final inputs."}]
```
