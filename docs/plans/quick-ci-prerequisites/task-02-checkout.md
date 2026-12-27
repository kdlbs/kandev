---
id: "02-checkout"
specification_version: 1
title: Bound backend static checkout
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements: [REQ-CI-VERIFY-001]
acceptance_criteria: [AC-CI-VERIFY-001.5]
system_design: [../../specs/ci/system-design/review-first-verification.md]
---

# Bound backend static checkout

## Summary

Fetch just the PR merge and immediate parents on the normal static path.
Retain full history when the shallow repository cannot prove the baseline.

## In scope

Scope checkout assertions to static_checks. Use the verified merge's first
parent as the baseline, not the event base SHA. Preserve safe-directory handling
and credentials policy. Validate the merge before invoking local actions.
Allow one full checkout on a shallow failure, including when no workspace
was created. Revalidate exact HEAD after fallback. Never accept a wrong
source, malformed PR merge or missing parent. Keep diff errors separate from
empty file lists. Confirm the build, SDK and Make targets can use this tree.

## Out of scope

No changes to other jobs, lint limits, caches or timeout.

## Acceptance

- Verified PR merges use bounded history and match the full checkout diff.
- Missing ancestry recovers once or fails visibly. Other event baselines remain intact.

## Scenarios

```json
{
  "version": 1,
  "inputs": [".github/workflows/backend-tests.yml","scripts/backend-lint-workflow.test.mjs","scripts/git_fixture.py","apps/backend/Makefile","scripts/pluginsdk/consumer-smoke.mjs","scripts/pluginsdk/check-proto-generation.mjs"],
  "scenarios": [
    {"id":"merge-parity","owner":"02-checkout","ac":["AC-CI-VERIFY-001.5"],"risk":"high","cadence":"early","setup":"Disposable bare origin with deep divergent branch, unrelated refs a real two-parent merge containing misformatted Go and an event base older than its first parent","action":"Fetch the identical merge via file transport at depth two and with full history. Execute workflow base and gofmt scripts from their job directories","expected":"Fewer reachable commits with identical base, changed paths and lint revision. Both reject the bad file and pass after formatting","check":"backend-lint-workflow.test.mjs PR checkout parity test compares rev-list, diff output and command status","surfaces":[]},
    {"id":"recover-history","owner":"02-checkout","ac":["AC-CI-VERIFY-001.5"],"setup":"Missing parent, failed initial checkout, advanced main, wrong source and invalid Git diff fixtures","action":"Exercise fallback and repeat existing manual, push and merge group cases","expected":"One full-history retry recovers genuine shallow gaps, unresolved identity or diff errors fail, other route bases remain unchanged","check":"backend-lint-workflow.test.mjs fallback table and existing manual backend lint test plus YAML step conditions","surfaces":[]}
  ]
}
```

## Verification

Use isolated Git repositories with inherited overrides cleared. Capture
control and candidate SHAs, reachable object counts, changed file lists,
actual exit codes and checkout predicates. Prove a wrong base cannot turn a
bad file into a green empty diff. Include direct quick and reusable PR paths.

```bash
node --test scripts/backend-lint-workflow.test.mjs
python3 .github/scripts/ci-gates_test.py
actionlint .github/workflows/backend-tests.yml
python3 .github/scripts/lint-action-pinning_test.py
zizmor .github/workflows
git diff --check
```

## Files likely touched

- `.github/workflows/backend-tests.yml`
- `scripts/backend-lint-workflow.test.mjs`

## Dependencies

None.

## Risks

A shallow root can masquerade as the true root. Only full history may
use the existing root fallback for non-PR events.

## Parallelism

sequential

## Inputs

REQ-CI-VERIFY-001, quick prerequisites and checkout, current Git fixture tests.

## Results

```json
[
  {
    "id": "merge-parity",
    "attempt": 1,
    "revision": "9b90c08973 + local changes",
    "digest": "97fb29761b6351fba2c9e07652bb8b09ac4ab280c8b916eb37998f47679b102f",
    "resolution": "Rechecked the focused regressions and workflow contracts on the integrated tree.",
    "observed": "Depth two reached three commits versus five with full history. Both selected the same merge parent and rejected the same changed file until formatted.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-ci.kMrSq2/checkout",
      "/root/.cache/kdev-control/runs/quick-ci.kMrSq2/contracts"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-ci.kMrSq2/checkout": "0a4a2b896a23bbb562f52d375ad3a4d68137111f11514c533d8f37942f7c4ce4",
      "/root/.cache/kdev-control/runs/quick-ci.kMrSq2/contracts": "10d8e5968cc8008df50d3f71a623074a58f50bf2471204ae20c84c2a720890c6"
    },
    "verdict": "pass"
  },
  {
    "id": "recover-history",
    "attempt": 1,
    "revision": "9b90c08973 + local changes",
    "digest": "97fb29761b6351fba2c9e07652bb8b09ac4ab280c8b916eb37998f47679b102f",
    "resolution": "Rechecked the focused regressions and workflow contracts on the integrated tree.",
    "observed": "Depth one failed validation and recovered with full history. Wrong source and bad diff failed. Push, group and manual controls passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-ci.kMrSq2/checkout",
      "/root/.cache/kdev-control/runs/quick-ci.kMrSq2/contracts"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-ci.kMrSq2/checkout": "0a4a2b896a23bbb562f52d375ad3a4d68137111f11514c533d8f37942f7c4ce4",
      "/root/.cache/kdev-control/runs/quick-ci.kMrSq2/contracts": "10d8e5968cc8008df50d3f71a623074a58f50bf2471204ae20c84c2a720890c6"
    },
    "verdict": "pass"
  },
  {
    "id": "merge-parity",
    "attempt": 2,
    "revision": "cce95dd81f + PR A changes",
    "digest": "3d5480772c87e7768ea298c88713368da10e86b5c4de1b4b62e1f77c0b417bdf",
    "resolution": "Baseline is now the verified merge's first parent. The event base SHA assertion rejected a base older than that parent.",
    "observed": "With an event base behind the first parent, depth two reached three commits versus five with full history. Both selected the first parent and rejected the same changed file until formatted.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-ci-prep.yFvCht/checkout",
      "/root/.cache/kdev-control/runs/quick-ci-prep.yFvCht/contracts",
      "/root/.cache/kdev-control/runs/quick-ci-prep.yFvCht/broader",
      "/root/.cache/kdev-control/runs/quick-ci-prep.yFvCht/red-checkout.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-ci-prep.yFvCht/checkout": "be9822259c682aff33b4da9e98ac3a084208bd1a0e3734454d990bb6bbaf13e6",
      "/root/.cache/kdev-control/runs/quick-ci-prep.yFvCht/contracts": "e5c4acda7bb7f963d76af44c10fec049a788f1ccf5b5b529bc3c470096eddf4a",
      "/root/.cache/kdev-control/runs/quick-ci-prep.yFvCht/broader": "12c1f3ec323a18becdd77c2149b5c621fd56ed73787a9570a64473532fc0bb41",
      "/root/.cache/kdev-control/runs/quick-ci-prep.yFvCht/red-checkout.log": "3cf61df6b7f31cddb172e0b85d190115f00e19d7e9b30968ba8dc643a0a6134a"
    },
    "verdict": "pass"
  },
  {
    "id": "recover-history",
    "attempt": 2,
    "revision": "cce95dd81f + PR A changes",
    "digest": "3d5480772c87e7768ea298c88713368da10e86b5c4de1b4b62e1f77c0b417bdf",
    "resolution": "Baseline is now the verified merge's first parent. The event base SHA assertion rejected a base older than that parent.",
    "observed": "Depth one failed validation and recovered with full history. Wrong checkout, wrong source and bad diff failed. Push, group and manual controls passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-ci-prep.yFvCht/checkout",
      "/root/.cache/kdev-control/runs/quick-ci-prep.yFvCht/contracts",
      "/root/.cache/kdev-control/runs/quick-ci-prep.yFvCht/broader",
      "/root/.cache/kdev-control/runs/quick-ci-prep.yFvCht/red-checkout.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-ci-prep.yFvCht/checkout": "be9822259c682aff33b4da9e98ac3a084208bd1a0e3734454d990bb6bbaf13e6",
      "/root/.cache/kdev-control/runs/quick-ci-prep.yFvCht/contracts": "e5c4acda7bb7f963d76af44c10fec049a788f1ccf5b5b529bc3c470096eddf4a",
      "/root/.cache/kdev-control/runs/quick-ci-prep.yFvCht/broader": "12c1f3ec323a18becdd77c2149b5c621fd56ed73787a9570a64473532fc0bb41",
      "/root/.cache/kdev-control/runs/quick-ci-prep.yFvCht/red-checkout.log": "3cf61df6b7f31cddb172e0b85d190115f00e19d7e9b30968ba8dc643a0a6134a"
    },
    "verdict": "pass"
  },
  {
    "id": "merge-parity",
    "attempt": 3,
    "revision": "8439cce20 + PR A changes",
    "digest": "e093821499e51f3235c1fefa5c823968d01bd1e5ccaf507611e990b9de160972",
    "resolution": "Restacked on the merged base and repeated after review changes to the plan and design.",
    "observed": "Depth two reached three commits versus five with full history. Both selected the first parent and rejected the same changed file until formatted.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-ci-final-a.6gkplW/checkout",
      "/root/.cache/kdev-control/runs/quick-ci-final-a.6gkplW/contracts",
      "/root/.cache/kdev-control/runs/quick-ci-final-a.6gkplW/broader",
      "/root/.cache/kdev-control/runs/quick-ci-final-a.6gkplW/red-checkout.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-ci-final-a.6gkplW/checkout": "749f5eb3861c20af8fc1319ab39969e021e3480cab67bc492a68c917a3be144d",
      "/root/.cache/kdev-control/runs/quick-ci-final-a.6gkplW/contracts": "12884125bb726bfd9463abb8bf77944bd80d79135f1feb192856bcd3e018a157",
      "/root/.cache/kdev-control/runs/quick-ci-final-a.6gkplW/broader": "3a82e75adb3ee760d4c510875245da77739a7d40f8a7a3c0670c5ef13649fd6a",
      "/root/.cache/kdev-control/runs/quick-ci-final-a.6gkplW/red-checkout.log": "3cf61df6b7f31cddb172e0b85d190115f00e19d7e9b30968ba8dc643a0a6134a"
    },
    "verdict": "pass"
  },
  {
    "id": "recover-history",
    "attempt": 3,
    "revision": "8439cce20 + PR A changes",
    "digest": "e093821499e51f3235c1fefa5c823968d01bd1e5ccaf507611e990b9de160972",
    "resolution": "Restacked on the merged base and repeated after review changes to the plan and design.",
    "observed": "Depth one failed validation and recovered with full history. Wrong checkout, wrong source and bad diff failed. Push, group and manual controls passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-ci-final-a.6gkplW/checkout",
      "/root/.cache/kdev-control/runs/quick-ci-final-a.6gkplW/contracts",
      "/root/.cache/kdev-control/runs/quick-ci-final-a.6gkplW/broader",
      "/root/.cache/kdev-control/runs/quick-ci-final-a.6gkplW/red-checkout.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-ci-final-a.6gkplW/checkout": "749f5eb3861c20af8fc1319ab39969e021e3480cab67bc492a68c917a3be144d",
      "/root/.cache/kdev-control/runs/quick-ci-final-a.6gkplW/contracts": "12884125bb726bfd9463abb8bf77944bd80d79135f1feb192856bcd3e018a157",
      "/root/.cache/kdev-control/runs/quick-ci-final-a.6gkplW/broader": "3a82e75adb3ee760d4c510875245da77739a7d40f8a7a3c0670c5ef13649fd6a",
      "/root/.cache/kdev-control/runs/quick-ci-final-a.6gkplW/red-checkout.log": "3cf61df6b7f31cddb172e0b85d190115f00e19d7e9b30968ba8dc643a0a6134a"
    },
    "verdict": "pass"
  },
  {
    "id": "merge-parity",
    "attempt": 4,
    "revision": "40cc9789b plus the uncommitted order 02 change",
    "digest": "c3845d88c9df391adc2bd4707e7540b20834523ec1037be41ef185110ff9175b",
    "resolution": "nonvisual",
    "observed": "Rechecked after the shared design edit: the depth-two and full-history control tests pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/checkout"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/checkout": "c63ffb6f1c4d294dba8c1aa24efd580f2167fb318fd1218cc03746c202ab8614"
    },
    "verdict": "pass"
  },
  {
    "id": "recover-history",
    "attempt": 4,
    "revision": "40cc9789b plus the uncommitted order 02 change",
    "digest": "c3845d88c9df391adc2bd4707e7540b20834523ec1037be41ef185110ff9175b",
    "resolution": "nonvisual",
    "observed": "Rechecked after the shared design edit: the history recovery tests pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/checkout"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/checkout": "c63ffb6f1c4d294dba8c1aa24efd580f2167fb318fd1218cc03746c202ab8614"
    },
    "verdict": "pass"
  }
]
```
