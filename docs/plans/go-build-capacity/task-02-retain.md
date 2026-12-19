---
id: "02-retain"
specification_version: 1
title: "Keep recently used cache entries"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-SYSTEM-PAGE-GO-RETENTION-001
acceptance_criteria:
  - AC-SYSTEM-PAGE-GO-RETENTION-001.1
  - AC-SYSTEM-PAGE-GO-RETENTION-001.2
system_design:
  - ../../specs/system-page/system-design/go-cache-retention.md
---

# Keep recently used cache entries

## Summary

Change discovery and deletion in the shared provider. Exercise explicit and scheduled entry points with injected clocks, capacity and small pass budgets. Update operations guidance for retention and remaining bytes.

## In scope

Deliver the scenarios below using disposable fixtures and the listed integration points.

## Out of scope

Live maintenance, shared cache deletion during verification, platform-wide flags and rendered UI.

## Acceptance

- Both old files disappear, 70 remain and equality deletes nothing. Check on-disk contents and reported successful unlinks.
- Only critical capacity can release eligible hot data. Refreshed and foreign sentinels survive cancellation, stale continuation and restart.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/system/metrics/disk.go",
    "apps/backend/internal/system/storage/gocache/cleanup_hot_protection_test.go",
    "apps/backend/internal/system/storage/gocache/cleanup_session.go",
    "apps/backend/internal/system/storage/gocache/cleanup_session_invalidation_test.go",
    "apps/backend/internal/system/storage/gocache/cleanup_session_ops.go",
    "apps/backend/internal/system/storage/gocache/cleanup_session_recovery_test.go",
    "apps/backend/internal/system/storage/gocache/direct_cleanup.go",
    "apps/backend/internal/system/storage/gocache/direct_cleanup_safety_test.go",
    "apps/backend/internal/system/storage/gocache/direct_cleanup_test.go",
    "apps/backend/internal/system/storage/gocache/provider.go",
    "apps/backend/internal/system/storage/gocache/provider_test.go",
    "apps/backend/internal/system/storage/gocache/retention.go",
    "docs/public/operations.md"
  ],
  "scenarios": [
    {
      "id": "select",
      "ac": [
        "AC-SYSTEM-PAGE-GO-RETENTION-001.1"
      ],
      "owner": "02-retain",
      "setup": "Use a temporary adopted cache with 100 units as trigger, 70 recent and two old 20-unit files, newest first",
      "action": "Run TestCleanupRetention across multiple passes and repeat at exactly 100",
      "expected": "Both old files disappear, 70 remain and equality deletes nothing. Check on-disk contents and reported successful unlinks",
      "check": "(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/system/storage/gocache)",
      "surfaces": []
    },
    {
      "id": "churn",
      "ac": [
        "AC-SYSTEM-PAGE-GO-RETENTION-001.2"
      ],
      "owner": "02-retain",
      "setup": "Construct hot-only excess, fuzz, replaced shard and changed file fixtures with normal, unavailable and critical capacity",
      "action": "Run TestCleanupHotProtection and the existing retained mount and symlink regressions",
      "expected": "Only critical capacity can release eligible hot data. Refreshed and foreign sentinels survive cancellation, stale continuation and restart",
      "check": "(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/system/storage/gocache)",
      "surfaces": []
    }
  ]
}
```

## Verification

Run from the repository root. Retain the command output and independent
observations for each scenario. Cover the failure described under Risks.
These are nonvisual checks.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/system/storage/gocache)
```

## Files likely touched

- `apps/backend/internal/system/storage/gocache/cleanup_session.go`
- `apps/backend/internal/system/storage/gocache/direct_cleanup.go`
- `apps/backend/internal/system/storage/gocache/provider.go`
- `apps/backend/internal/system/storage/gocache/direct_cleanup_test.go`
- `apps/backend/internal/system/storage/gocache/cleanup_session_recovery_test.go`
- `apps/backend/internal/system/storage/gocache/provider_test.go`
- `apps/backend/internal/system/metrics/disk.go`
- `docs/public/operations.md`

## Dependencies

None

## Risks

A stale snapshot can remove a replacement. Swap a shard immediately before unlink and independently read its sentinel.

## Parallelism

sequential

## Inputs

Use the linked design and the scenario fixtures above. Preserve existing
safety and cancellation tests alongside new coverage.

## Results

```json
[
  {
    "id": "select",
    "attempt": 1,
    "revision": "5222000876b3a58b7690e00ae1f4278e978d56a4 (working tree)",
    "digest": "470b9d776f103cc18695add647572bc0857c9d9ed34e4007ea380681edc2c97f",
    "observed": "TestCleanupRetention, boundary and target tests pass: two old entries are removed across bounded passes, recent entries remain, equality at the 100-byte trigger deletes nothing, successful unlinks account for 40 bytes against the 75-byte goal, and the target is floor(3*max_bytes/4).",
    "evidence": [
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/evidence/02-select.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/evidence/02-select.txt": "ce17766131604819dd9fae03701ee8836c3759f3db477dba46f1a950c002f565"
    },
    "verdict": "pass"
  },
  {
    "id": "churn",
    "attempt": 1,
    "revision": "5222000876b3a58b7690e00ae1f4278e978d56a4 (working tree)",
    "digest": "470b9d776f103cc18695add647572bc0857c9d9ed34e4007ea380681edc2c97f",
    "observed": "TestCleanupHotProtection, TestCleanupHotProtectionRevalidatesCapacity and retained-session safety tests pass. Normal and unavailable capacity preserve hot entries and fuzz; critical capacity releases eligible hot entries; resumed deletion revalidates capacity before each hot unlink and protects remaining hot entries on recovered or unknown capacity. Reviewer fixture TestReviewRecoverCapacity confirms the second pass at 50% free removes 0 bytes with hot_entries_protected.",
    "evidence": [
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/evidence/02-churn.txt",
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/evidence/02-recover-capacity.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/evidence/02-churn.txt": "586e91060e659995d0a5cb5790151149fb142cb3fb66d31368bc66eb6f61f43a",
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/evidence/02-recover-capacity.txt": "b656c1da657c8b27505c4516b559d09d71027d8bc992a0d61cfaa1d1aaf13042"
    },
    "verdict": "pass"
  },
  {
    "id": "select",
    "attempt": 2,
    "revision": "d4a197793cd34baa4a5a77fdb5922d9ba49576de",
    "digest": "8b5989c982fc8b6f6e3edf7a0a9560e14529f7870e607cc0032fe1917be0d11e",
    "resolution": "Review corrections verified: prioritize cold candidates within the bounded window; use final BytesAfter measurement before selection fallback.",
    "observed": "TestCleanupRetention, capacity boundary, target bytes, cold-over-hot bounded-window selection and final-measurement target regressions pass: old entries disappear across bounded passes, recent entries remain, equality deletes nothing, cold candidates are not displaced by hot entries in one bucket, and a complete BytesAfter decides whether the target was met.",
    "evidence": [
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/02-select.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/02-select.txt": "f8c0bb71c425d0445847a16b70062590ad70c538040c0571cc82ea8823c46894"
    },
    "verdict": "pass"
  },
  {
    "id": "churn",
    "attempt": 2,
    "revision": "d4a197793cd34baa4a5a77fdb5922d9ba49576de",
    "digest": "8b5989c982fc8b6f6e3edf7a0a9560e14529f7870e607cc0032fe1917be0d11e",
    "resolution": "Review corrections verified: retire selection on path/mount invalidation, recheck cancellation after probe, budget resumable directory validation; heavy-lift pruning cursor disposition documented.",
    "observed": "Hot protection, capacity revalidation, retained-session replacement, symlink/mount safety and invalidation retirement tests pass. Changed path or mount identity retires the selection, cancellation is rechecked after a successful capacity probe, and resumable validation is budgeted across retained directories. The heavy-lift directory-pruning budget cursor remains a documented follow-up with no correctness failure.",
    "evidence": [
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/02-churn.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/02-churn.txt": "bef62b58ffda924889945c189d489f72945beb8e16e9032d5d25a536a82a6afe"
    },
    "verdict": "pass"
  },
  {
    "id": "select",
    "attempt": 3,
    "revision": "76f2c2a3bc7c8474207de4346f5608884e76e233",
    "digest": "21fd804025c86d255ad54b4e9557c578093b7a3b26ab38af1a7fa792472bd295",
    "resolution": "High regression correction: retained directory validation now covers the completed discovery set before deletion authorization.",
    "observed": "The full gocache package suite passes, including retention boundary/target tests, cold-over-hot candidate selection and final-measurement target tests: old entries disappear across bounded passes, recent entries remain, equality deletes nothing, and complete BytesAfter decides whether the target was met.",
    "evidence": [
      "/root/.cache/kdev-control/runs/ez7-corrections-2/evidence/02-verification.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/ez7-corrections-2/evidence/02-verification.txt": "487df61dcb1925cfc618d39c0522fdef9db1388cef0fc9266073c69c113bda1e"
    },
    "verdict": "pass"
  },
  {
    "id": "churn",
    "attempt": 3,
    "revision": "76f2c2a3bc7c8474207de4346f5608884e76e233",
    "digest": "21fd804025c86d255ad54b4e9557c578093b7a3b26ab38af1a7fa792472bd295",
    "resolution": "Reviewer high regression fixed: validate the completed discovery set before deletion authorization and resume validation safely under small budgets.",
    "observed": "The full gocache package suite and the reviewer TestReviewLateReplacement fixture pass: four cold shards totaling 120 bytes with a 100-byte trigger and budget 2 retain 90 bytes after three discovery passes and replacement of shard b with an empty directory, reclaim 0 bytes on every pass, and finish cleanly at 90 bytes. New TestCleanupValidatesDirectoriesDiscoveredAfterResume covers the same small-budget replacement path. Directory validation is charged to the shared budget and resumes through its cursor before deletion authorization.",
    "evidence": [
      "/root/.cache/kdev-control/runs/ez7-corrections-2/evidence/02-review-late-replacement.txt",
      "/root/.cache/kdev-control/runs/ez7-corrections-2/evidence/02-verification.txt",
      "/root/.cache/kdev-control/runs/ez7-corrections-2/evidence/go-lint.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/ez7-corrections-2/evidence/02-review-late-replacement.txt": "7ffc3595dc158fac0cea2c2216eef66d3454d79e5eee1299db9453cde569c255",
      "/root/.cache/kdev-control/runs/ez7-corrections-2/evidence/02-verification.txt": "487df61dcb1925cfc618d39c0522fdef9db1388cef0fc9266073c69c113bda1e",
      "/root/.cache/kdev-control/runs/ez7-corrections-2/evidence/go-lint.txt": "96f3b506b364a4db7fa0eba338d8985541c0504652fa9d2ee3c467deddff3c0d"
    },
    "verdict": "pass"
  },
  {
    "id": "select",
    "attempt": 4,
    "revision": "ce4bd54fef9c83afc7d794bfe1869d089e4f5100",
    "digest": "1e0a82b4d06e4bde73affeb022cf318071955d6f1936ad15ae5cacbd093e419f",
    "resolution": "Regression correction: validate retained directory parents across pauses and preserve validation cursor progress.",
    "observed": "Full gocache package suite passes on the revised validation authority inputs: retention boundary/target tests, cold-over-hot candidate window and final-measurement target checks all pass; directory validation authority is now required before deletion and preserves resumable progress.",
    "evidence": [
      "/root/.cache/kdev-control/runs/ez7-corrections-3/evidence/02-verification.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/ez7-corrections-3/evidence/02-verification.txt": "ee1d406435694c04277a5c9c3019b513dcc8eb12e4ae7bac37e678c1a36f6e9e"
    },
    "verdict": "pass"
  },
  {
    "id": "churn",
    "attempt": 4,
    "revision": "ce4bd54fef9c83afc7d794bfe1869d089e4f5100",
    "digest": "1e0a82b4d06e4bde73affeb022cf318071955d6f1936ad15ae5cacbd093e419f",
    "resolution": "Reviewer high regression fixed: detect parent-directory mutations across validation pauses, retain validation cursor without reset, and verify authority before first unlink.",
    "observed": "Full gocache suite, race check and reviewer validation_test.go regressions pass three repeats: TestReviewDuringValidation keeps four cold 30-byte shards at zero reclaimed after replacing b between validation passes or after validation before first unlink, then completes at 90 bytes; TestReviewLateReplacement and TestReviewRecoverCapacity also pass. New state-predicate subtests cover paused validation and validated-before-first-unlink replacement.",
    "evidence": [
      "/root/.cache/kdev-control/runs/ez7-corrections-3/evidence/02-race.txt",
      "/root/.cache/kdev-control/runs/ez7-corrections-3/evidence/02-review-regressions.txt",
      "/root/.cache/kdev-control/runs/ez7-corrections-3/evidence/02-verification.txt",
      "/root/.cache/kdev-control/runs/ez7-corrections-3/evidence/go-lint.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/ez7-corrections-3/evidence/02-race.txt": "38283cea99ad832d48e659d614fc122002cf8a7e2932ab0489025fa9cb76367a",
      "/root/.cache/kdev-control/runs/ez7-corrections-3/evidence/02-review-regressions.txt": "c4321953906087a9e0168f3093ac9e91869fae2c8f694942935e47490e4f8763",
      "/root/.cache/kdev-control/runs/ez7-corrections-3/evidence/02-verification.txt": "ee1d406435694c04277a5c9c3019b513dcc8eb12e4ae7bac37e678c1a36f6e9e",
      "/root/.cache/kdev-control/runs/ez7-corrections-3/evidence/go-lint.txt": "ac2aa02e477d7fc62d11d354a2e979d57fdfaa2ccf01af234c52bf5b419ec424"
    },
    "verdict": "pass"
  }
]
```
