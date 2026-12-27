---
id: "01-verify-history"
specification_version: 1
title: "Verify resolved interruptions during reattachment"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-REMOTE-CONTINUITY-005
  - REQ-PLATFORM-REMOTE-CONTINUITY-006
system_design:
  - ../../specs/platform/system-design/remote-executor-continuity.md
acceptance_criteria:
  - AC-PLATFORM-REMOTE-CONTINUITY-006.4
  - AC-PLATFORM-REMOTE-CONTINUITY-005.11
---

# Task 01 Verify resolved interruptions during reattachment

## Summary

Verify resolved interruptions during reattachment under the [remote continuity contract](../../specs/platform/requirements/remote-executor-continuity.md).

## In scope

Extend TestRemoteSettledReattach first. The exact-one check currently rejects the ordered pair. Extend the fixture to persist actual reasons, stream IDs and distinct creation and resolution times. Carry the pinned stream into the filter as well as the final check. Keep existing single-resume handling. Add TestRemoteProofReason for the broad fallback.

## Out of scope

Provider calls, presentation, SQL writes to repair history and changing admission.

## Acceptance

- Both repository paths accept the precise two-record sequence under the design's identity and timing constraints.
- Every uncertain interruption blocks adoption. Preserve duplicate-resume rejection, cursor checks and owner protections.
- Unclassified proof failures yield recovery_blocked. Explicit missing submission, authentication and replay evidence retain their own reasons.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/task/repository/sqlite/remote_recovery_settled_history.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_historical.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_progress.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_progress_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_settled_reattach_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_ordered_history_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/durable_adoption.go"
  ],
  "scenarios": [
    {
      "id": "ordered-history",
      "ac": [
        "AC-PLATFORM-REMOTE-CONTINUITY-006.4"
      ],
      "owner": "01-verify-history",
      "setup": "Running owner, omitted settled pin, equal cursors and two older interruptions, one with reconnect then resume and one with resume alone",
      "action": "Filter and attempt attachment twice, varying SQL row order",
      "expected": "Same execution, cleared guard, no new prompt, unchanged history",
      "check": "TestRemoteSettledReattach with real SQLite",
      "surfaces": []
    },
    {
      "id": "unsafe-history",
      "ac": [
        "AC-PLATFORM-REMOTE-CONTINUITY-006.4",
        "AC-PLATFORM-REMOTE-CONTINUITY-005.11"
      ],
      "owner": "01-verify-history",
      "setup": "Add a second resume, open block, wrong stream, reversed timestamps, conflict, newer uncertain submission or cursor gap separately",
      "action": "Retry each and compare explicit missing submission against generic proof rejection",
      "expected": "All invalid histories remain guarded and only specific missing evidence maps to missing_submission",
      "check": "TestRemoteSettledReattach and TestRemoteProofReason",
      "surfaces": []
    }
  ]
}
```

## Verification

Record failing then passing assertions for the ordered pair. Capture guard state, original execution, cursor and dispatch count. The critical risk is accepting ambiguous work. Mix valid and invalid rows and retain all current rejection cases. This check is nonvisual.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run '^(TestRemoteSettledReattach|TestRemoteProofReason)$' ./internal/agent/runtime/lifecycle)
git diff --check
```

## Files likely touched

- `apps/backend/internal/task/repository/sqlite/remote_recovery_settled_history.go`
- `apps/backend/internal/agent/runtime/lifecycle/remote_recovery_historical.go`
- `apps/backend/internal/agent/runtime/lifecycle/remote_recovery_progress.go`
- `apps/backend/internal/agent/runtime/lifecycle/remote_recovery_progress_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/remote_recovery_settled_reattach_test.go`

## Dependencies

None.

## Risks

Never count resolved rows without checking their action, identity and chronology.

## Parallelism

Sequential.

## Inputs

[Retained ownership and reporting](../../specs/platform/system-design/remote-executor-continuity.md) and the scenario fixtures above.

## Results

```json
[
  {
    "id": "ordered-history",
    "attempt": 1,
    "revision": "1b4e00dfac3a77a79554b545d702d243da197d2a",
    "digest": "4192aee9e8c1dc162349ddcd3a325ac62e472872c66aa99bf01fd370a07a69be",
    "observed": "Working tree. TestRemoteSettledReattach originally rejected the ordered pair. The repository now filters both older interruptions and reattaches twice with the guard cleared, original execution, unchanged historical submission and cursor, and zero prompt dispatches.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/1.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/1.log": "eacaaa26ae7a9add50118dbf12b5e63c5ce7a78135dfd86a83fd31bbad55eaf3"
    }
  },
  {
    "id": "unsafe-history",
    "attempt": 1,
    "revision": "1b4e00dfac3a77a79554b545d702d243da197d2a",
    "digest": "4192aee9e8c1dc162349ddcd3a325ac62e472872c66aa99bf01fd370a07a69be",
    "observed": "Working tree. TestRemoteSettledReattach kept overlapping, open, extra-resume, mismatched stream and existing unsafe cases guarded. TestRemoteProofReason originally received missing_submission for a failed historical proof. It now receives recovery_blocked while specific errors retain their causes.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/1.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/1.log": "eacaaa26ae7a9add50118dbf12b5e63c5ce7a78135dfd86a83fd31bbad55eaf3"
    }
  },
  {
    "id": "ordered-history",
    "attempt": 2,
    "revision": "beebc35d64f279c31d1a62708b1f2b96ab03db58",
    "digest": "62f92f651b72529b7ee04abc2c5a075abe98cf003f7db75888f19b924b677c01",
    "observed": "After review, the live filter accepts the ordered pair while the general filter retains it. The focused real-SQLite recovery cases and changed-file Go lint passed.",
    "resolution": "Kept the two-record exception on live attachment and retained the original filtering rules for stopped settlement.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/6169-go.log",
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/6169-lint.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/6169-go.log": "e3cae210e0726ca800401645d285df4050f531a34ae0794782f956a426b6a63b",
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/6169-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass"
  },
  {
    "id": "unsafe-history",
    "attempt": 2,
    "revision": "beebc35d64f279c31d1a62708b1f2b96ab03db58",
    "digest": "62f92f651b72529b7ee04abc2c5a075abe98cf003f7db75888f19b924b677c01",
    "observed": "After review, the live filter accepts the ordered pair while the general filter retains it. The focused real-SQLite recovery cases and changed-file Go lint passed.",
    "resolution": "Kept the two-record exception on live attachment and retained the original filtering rules for stopped settlement.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/6169-go.log",
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/6169-lint.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/6169-go.log": "e3cae210e0726ca800401645d285df4050f531a34ae0794782f956a426b6a63b",
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/6169-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass"
  },
  {
    "id": "ordered-history",
    "attempt": 3,
    "revision": "beebc35d64f279c31d1a62708b1f2b96ab03db58",
    "digest": "a47702efbf44086f40aa826b18d0e5317bc7c2b75e2b499e75152784209b1a90",
    "observed": "The live-owner filter accepts the verified ordered pair and reattaches the existing owner without dispatching a prompt. The general recovery filter retains the older interrupted row.",
    "resolution": "Verified the review correction in the working tree. Prior results describe the original implementation.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/6169-go.log",
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/6169-lint.log"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/6169-go.log": "e3cae210e0726ca800401645d285df4050f531a34ae0794782f956a426b6a63b",
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/6169-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  },
  {
    "id": "unsafe-history",
    "attempt": 3,
    "revision": "beebc35d64f279c31d1a62708b1f2b96ab03db58",
    "digest": "a47702efbf44086f40aa826b18d0e5317bc7c2b75e2b499e75152784209b1a90",
    "observed": "The stopped recovery tests and invalid history cases passed. Conflicts stay guarded. Scoped Go lint found no issues.",
    "resolution": "Verified the review correction in the working tree. Prior results describe the original implementation.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/6169-go.log",
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/6169-lint.log"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/6169-go.log": "e3cae210e0726ca800401645d285df4050f531a34ae0794782f956a426b6a63b",
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/6169-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  }
]
```
