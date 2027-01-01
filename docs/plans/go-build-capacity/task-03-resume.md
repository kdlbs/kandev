---
id: "03-resume"
specification_version: 1
title: "Resume only eligible scheduled Go work"
status: done
wave: 2
depends_on: ["02-retain"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-SYSTEM-PAGE-GO-RETENTION-001
acceptance_criteria:
  - AC-SYSTEM-PAGE-GO-RETENTION-001.3
system_design:
  - ../../specs/system-page/system-design/go-cache-retention.md
---

# Resume only eligible scheduled Go work

## Summary

Drive Go-only continuation from the existing scheduler. Share provider session identity across calls, preserve admission and history, and document retry limits. Keep ordinary scheduling independent.

## In scope

Deliver the scenarios below using disposable fixtures and the listed integration points.

## Out of scope

Live maintenance, shared cache deletion during verification, platform-wide flags and rendered UI.

## Acceptance

- The same cache advances and the unrelated provider runs only at its regular due time. Stop after eight continuations or no progress.
- No stale unlink, double charge or unauthorized call occurs. The manual owner completes and history retains genuine failures. Restart waits a full interval.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/backendapp/storage_maintenance.go",
    "apps/backend/internal/backendapp/storage_maintenance_continuation_test.go",
    "apps/backend/internal/backendapp/storage_maintenance_test.go",
    "apps/backend/internal/system/storage/continuation.go",
    "apps/backend/internal/system/storage/gocache/cleanup_session.go",
    "apps/backend/internal/system/storage/mutation_gate.go",
    "apps/backend/internal/system/storage/runner.go",
    "apps/backend/internal/system/storage/runner_go_cache_test.go",
    "apps/backend/internal/system/storage/scheduler.go",
    "apps/backend/internal/system/storage/scheduler_test.go",
    "docs/public/operations.md"
  ],
  "scenarios": [
    {
      "id": "resume",
      "ac": [
        "AC-SYSTEM-PAGE-GO-RETENTION-001.3"
      ],
      "owner": "03-resume",
      "setup": "Inject a timer and a multi-pass cache with one unrelated cleanup spy",
      "action": "Advance 30 seconds after each progress result in TestSchedulerGoContinuation",
      "expected": "The same cache advances and the unrelated provider runs only at its regular due time. Stop after eight continuations or no progress",
      "check": "(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/system/storage ./internal/system/storage/gocache)\n(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'Test.*(StorageMaintenance|GoCache)' ./internal/backendapp)",
      "surfaces": []
    },
    {
      "id": "cancel",
      "ac": [
        "AC-SYSTEM-PAGE-GO-RETENTION-001.3"
      ],
      "owner": "03-resume",
      "setup": "Queue a continuation behind manual work, then separately disable policy, restart, duplicate the wake, cancel and inject a provider error",
      "action": "Run TestGoCacheContinuationAdmission with an active task under both busy policies",
      "expected": "No stale unlink, double charge or unauthorized call occurs. The manual owner completes and history retains genuine failures. Restart waits a full interval",
      "check": "(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/system/storage ./internal/system/storage/gocache)\n(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'Test.*(StorageMaintenance|GoCache)' ./internal/backendapp)",
      "surfaces": []
    }
  ]
}
```

## Verification

Run from the repository root. Retain the command output and independent
observations for each scenario. Cover the failure described under Risks.
These are nonvisual checks. In TestStorageMaintenanceGoCacheContinuation, use the backend composition with a temporary store and independently read run history after the follow-up. Prove exactly one Go-only continuation and no extra quarantine purge.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/system/storage ./internal/system/storage/gocache)
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'Test.*(StorageMaintenance|GoCache)' ./internal/backendapp)
```

## Files likely touched

- `apps/backend/internal/system/storage/scheduler.go`
- `apps/backend/internal/system/storage/scheduler_test.go`
- `apps/backend/internal/system/storage/runner.go`
- `apps/backend/internal/system/storage/runner_go_cache_test.go`
- `apps/backend/internal/system/storage/mutation_gate.go`
- `apps/backend/internal/system/storage/gocache/cleanup_session.go`
- `apps/backend/internal/backendapp/storage_maintenance.go`
- `apps/backend/internal/backendapp/storage_maintenance_test.go`
- `docs/public/operations.md`

## Dependencies

02-retain

## Risks

A full runner can accidentally purge unrelated data. Check provider calls, purge calls and stored history, including in the real backend composition.

## Parallelism

sequential

## Inputs

Use the linked design and the scenario fixtures above. Preserve existing
safety and cancellation tests alongside new coverage.

## Results

```json
[
  {
    "id": "resume",
    "attempt": 1,
    "revision": "5222000876b3a58b7690e00ae1f4278e978d56a4 (working tree)",
    "digest": "8113bb2e4d01bd5021eac0be544d1f8117ddad7628d3cf6a9c1effbba7eb23d4",
    "observed": "TestSchedulerGoContinuation and backend composition TestStorageMaintenanceGoCacheContinuation pass: the same live session advances with 30-second follow-ups, at most eight follow-ups arm, a full due run supersedes, and persisted history records one Go-only continuation while the unrelated provider runs only at its regular interval.",
    "evidence": [
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/evidence/03-resume.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/evidence/03-resume.txt": "1b9ac185d59f8aec41f08ee31edc37a0bc6bcfd26eefc1a74a0442346a2d2da7"
    },
    "verdict": "pass"
  },
  {
    "id": "cancel",
    "attempt": 1,
    "revision": "5222000876b3a58b7690e00ae1f4278e978d56a4 (working tree)",
    "digest": "8113bb2e4d01bd5021eac0be544d1f8117ddad7628d3cf6a9c1effbba7eb23d4",
    "observed": "TestGoCacheContinuationAdmission and backend continuation tests pass: busy admission, policy disable, restart, duplicate wake, cancellation and provider errors prevent stale unlink or unauthorized calls, manual owner completes, and history retains genuine failures.",
    "evidence": [
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/evidence/03-resume.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/evidence/03-resume.txt": "1b9ac185d59f8aec41f08ee31edc37a0bc6bcfd26eefc1a74a0442346a2d2da7"
    },
    "verdict": "pass"
  },
  {
    "id": "resume",
    "attempt": 2,
    "revision": "d4a197793cd34baa4a5a77fdb5922d9ba49576de",
    "digest": "c56ed11b05a3dbd977a5e6ded9fb0b6a38c14657864ac2d6837e64bde95ac670",
    "resolution": "Review corrections verified: lease-captured continuation identity/progress and budget-only non-nil error admission with poisoned-token and genuine-failure regressions.",
    "observed": "TestSchedulerGoContinuation, TestGoCacheContinuationAdmission and backend composition TestStorageMaintenanceGoCacheContinuation pass: continuation token and progress are captured inside the run maintenance lease via ScheduledRunOutcome, the scheduler never re-reads legacy status after lease release, a poisoned replacement session token is not adopted, non-nil budget-only errors may continue, at most eight follow-ups arm, and persisted history records one Go-only continuation.",
    "evidence": [
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/03-resume.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/03-resume.txt": "afa80effb833b08ee6bc2f1f1ce945c79e6b3495f6f1dbc48eae5dff16cbd01c"
    },
    "verdict": "pass"
  },
  {
    "id": "cancel",
    "attempt": 2,
    "revision": "d4a197793cd34baa4a5a77fdb5922d9ba49576de",
    "digest": "c56ed11b05a3dbd977a5e6ded9fb0b6a38c14657864ac2d6837e64bde95ac670",
    "resolution": "Review correction re-run: continuation admission rejects a live manual replacement session after the scheduled lease releases.",
    "observed": "Busy admission, policy disable, restart, duplicate wake, cancellation, manual-session ownership and genuine provider failures prevent stale unlink or unauthorized continuation. The manual owner completes, genuine failures stop follow-ups, and history retains failures.",
    "evidence": [
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/03-resume.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/03-resume.txt": "afa80effb833b08ee6bc2f1f1ce945c79e6b3495f6f1dbc48eae5dff16cbd01c"
    },
    "verdict": "pass"
  },
  {
    "id": "resume",
    "attempt": 3,
    "revision": "76f2c2a3bc7c8474207de4346f5608884e76e233",
    "digest": "e2ea388cb4fafe423bed7351c534822edf58311d8f7651707668bd1a54093403",
    "resolution": "Recheck after retained directory validation correction; continuation behavior unchanged.",
    "observed": "Storage and backendapp continuation tests pass on the final retained-directory validation inputs: lease-captured continuation identity/progress, budget-only non-nil error admission, poisoned-token rejection, bounded follow-ups and one Go-only continuation with history readback remain intact.",
    "evidence": [
      "/root/.cache/kdev-control/runs/ez7-corrections-2/evidence/03-resume.txt",
      "/root/.cache/kdev-control/runs/ez7-corrections-2/evidence/go-lint.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/ez7-corrections-2/evidence/03-resume.txt": "d972ac3f6f03003067821f4c59b114311aa1eea718b0256b88cb6d266f7692e1",
      "/root/.cache/kdev-control/runs/ez7-corrections-2/evidence/go-lint.txt": "96f3b506b364a4db7fa0eba338d8985541c0504652fa9d2ee3c467deddff3c0d"
    },
    "verdict": "pass"
  },
  {
    "id": "cancel",
    "attempt": 3,
    "revision": "76f2c2a3bc7c8474207de4346f5608884e76e233",
    "digest": "e2ea388cb4fafe423bed7351c534822edf58311d8f7651707668bd1a54093403",
    "resolution": "Recheck after retained directory validation correction; cancellation and admission unchanged.",
    "observed": "Storage and backendapp admission tests pass on the final inputs: busy admission, policy disable, restart, duplicate wake, cancellation, manual-session ownership and genuine failures prevent stale unlink or unauthorized continuation; canceled retained validation still closes the cursor and preserves files.",
    "evidence": [
      "/root/.cache/kdev-control/runs/ez7-corrections-2/evidence/03-resume.txt",
      "/root/.cache/kdev-control/runs/ez7-corrections-2/evidence/go-lint.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/ez7-corrections-2/evidence/03-resume.txt": "d972ac3f6f03003067821f4c59b114311aa1eea718b0256b88cb6d266f7692e1",
      "/root/.cache/kdev-control/runs/ez7-corrections-2/evidence/go-lint.txt": "96f3b506b364a4db7fa0eba338d8985541c0504652fa9d2ee3c467deddff3c0d"
    },
    "verdict": "pass"
  },
  {
    "id": "resume",
    "attempt": 4,
    "revision": "ce4bd54fef9c83afc7d794bfe1869d089e4f5100",
    "digest": "8ea1edbb724f446b0ba16e87104a11ef8cc15d4ff0c3872c045f972c63cd7a5d",
    "resolution": "Recheck after retained directory mutation detection correction; continuation behavior unchanged.",
    "observed": "Storage and backendapp continuation tests pass on the revised validation inputs: lease-captured continuation identity/progress, budget-only non-nil error admission, poisoned-token rejection, bounded follow-ups and persisted Go-only continuation remain intact with validation progress preserved across passes.",
    "evidence": [
      "/root/.cache/kdev-control/runs/ez7-corrections-3/evidence/03-resume.txt",
      "/root/.cache/kdev-control/runs/ez7-corrections-3/evidence/go-lint.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/ez7-corrections-3/evidence/03-resume.txt": "53e33d507b83248ea19335690bdea9f84c8669338fd5e74f3a4fffc516a84fa1",
      "/root/.cache/kdev-control/runs/ez7-corrections-3/evidence/go-lint.txt": "ac2aa02e477d7fc62d11d354a2e979d57fdfaa2ccf01af234c52bf5b419ec424"
    },
    "verdict": "pass"
  },
  {
    "id": "cancel",
    "attempt": 4,
    "revision": "ce4bd54fef9c83afc7d794bfe1869d089e4f5100",
    "digest": "8ea1edbb724f446b0ba16e87104a11ef8cc15d4ff0c3872c045f972c63cd7a5d",
    "resolution": "Recheck after retained directory mutation detection correction; admission and cancellation unchanged.",
    "observed": "Storage and backendapp admission tests pass on the revised inputs: busy admission, policy disable, restart, duplicate wake, cancellation, manual-session ownership and genuine failures still prevent stale unlink or unauthorized continuation; canceled validation closes its cursor safely.",
    "evidence": [
      "/root/.cache/kdev-control/runs/ez7-corrections-3/evidence/03-resume.txt",
      "/root/.cache/kdev-control/runs/ez7-corrections-3/evidence/go-lint.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/ez7-corrections-3/evidence/03-resume.txt": "53e33d507b83248ea19335690bdea9f84c8669338fd5e74f3a4fffc516a84fa1",
      "/root/.cache/kdev-control/runs/ez7-corrections-3/evidence/go-lint.txt": "ac2aa02e477d7fc62d11d354a2e979d57fdfaa2ccf01af234c52bf5b419ec424"
    },
    "verdict": "pass"
  }
]
```
