---
id: "01-select"
specification_version: 1
title: Prove merged direct attempt selection
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements: [REQ-CI-PR-CLEANUP-001]
acceptance_criteria: [AC-CI-PR-CLEANUP-001.1, AC-CI-PR-CLEANUP-001.2]
system_design: [../../specs/ci/system-design/obsolete-pr-cleanup.md]
---

# Task 01. Prove merged direct attempt selection

## Summary

Reuse existing cleanup predicates and implement complete merged-only write
eligibility for an exact direct Backend or E2E attempt. Prove both #6245
run IDs and attempt 2 are selectable with no direct associations.

## In scope

- Verify trusted event and merged state, source ref, exact workflow and
  run/event/attempt, commit and open-branch ownership, immutable workflow
  provenance, and hosted teardown safety. Keep API writes outside the
  selection path.
- Record proposal and exclusion reasons using bounded identity receipts.
  Reproduce the archived post-merge occupied minutes and queued job
  counts with read-only inputs. Reuse existing observer fixtures first.

## Out of scope

An observer-only deployment milestone, configuration edits, requiring P0 to
land, and changes to admission or existing teardown jobs.

## Acceptance

- The frozen #6245 pre-cancellation replay selects both exact attempts.
  The terminal snapshots and changes to owner, state, attempt, workflow,
  runner provenance or required teardown proof exclude the target.
- Receipts distinguish observed occupancy, never-started jobs and candidate
  selection. Selection uses trusted metadata and no mutators.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".github/scripts/full-ci-gate.py",
    ".github/scripts/full-ci-gate_test.py",
    ".github/workflows/backend-tests.yml",
    ".github/workflows/e2e-tests.yml",
    ".github/workflows/full-ci-gate.yml",
    ".github/actions/plan-external-runners/action.yml",
    ".github/scripts/runner-plan.py",
    ".github/scripts/ci-shadow.py"
  ],
  "scenarios": [
    {
      "id": "cleanup-6245-selection",
      "ac": ["AC-CI-PR-CLEANUP-001.1", "AC-CI-PR-CLEANUP-001.2"],
      "owner": "01-select",
      "setup": "Replay #6245 and exact Backend and E2E attempt 2 metadata, empty associations, unique owner, exact source branch/ref, verified test merge, audited workflow blobs and hosted jobs",
      "action": "Run the unchanged observer then the proposed writer selector with fake read-only transport and compare actual charged job intervals to the recorded cutoff",
      "expected": "Both real run IDs are selected in the reconstructed active snapshot, neither is selected when terminal, and runner occupancy excludes completed/suppressed work and queue-only jobs",
      "check": "Add CleanupTests.test_cleanup_6245_selection; keep the public identity fixture small and the raw REST rows private",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "cleanup-merged-protection",
      "ac": ["AC-CI-PR-CLEANUP-001.2"],
      "owner": "01-select",
      "setup": "One valid merged fork target plus closed-unmerged, reopened, shared-commit, open-source-branch, reused fork ref, expired event, post-merge rerun, held, unknown definition and external resource cases",
      "action": "Break each identity and teardown assertion independently, including malformed or truncated pages and rate-limited ownership reads",
      "expected": "A single ambiguous or unknown field prevents selection; protected paths and the active PR receive no proposal for a write",
      "check": "Add CleanupTests.test_cleanup_merged_protection and assert the fake transport never executes candidate-provided code or any mutator",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    }
  ]
}
```

## Verification

The earliest consequential failure is considering any empty run association
to be unique ownership. Require both named #6245 runs as positive controls
and a second open-PR or commit owner as negatives. Preserve the exact
attempt during readback. A required action is exempt from on-host execution
because this policy is exercised through fake Actions transport.

```bash
python3 .github/scripts/full-ci-gate_test.py CleanupTests
git diff --check
```

## Files likely touched

- `.github/scripts/full-ci-gate.py`, cleanup policy only
- `.github/scripts/full-ci-gate_test.py`, cleanup fixtures and regression cases

## Dependencies

None.

## Risks

The provider may omit event or definition metadata for another fork.
An unaudited graph or unavailable proof is ineligible for writes.
Review the exact local helper manifest for externally persistent resources.

## Parallelism

Sequential within P1. P0 can proceed independently on its own sections.

## Results

```json
[
  {
    "id": "cleanup-6245-selection",
    "attempt": 1,
    "revision": "0a73c8bf962e66c107537f44cb6af7090ceceae5-dirty",
    "digest": "876f54b67439814acc1a1c86b7da32e7a98c34a87cc94d56a1c607d7ff344b9b",
    "observed": "python3 .github/scripts/full-ci-gate_test.py CleanupTests passed (17 tests). The frozen #6245 fixture selected Backend 52096526200 and E2E 52096525990 at attempt 2 with empty pull_requests, and selected neither after terminal status. The unchanged observer replay selected both archived active snapshots and rejected a second commit owner and terminal snapshots. Replayed cutoff totals were 17 running jobs, 26 unassigned queued jobs, and five jobs started after merge; observed hosted occupancy was 67.6 minutes by 11:28:29 UTC and 93.9 minutes at 11:30:14 UTC. The label ambiguity regression was observed failing before the exact-one-label guard and passing afterward.",
    "evidence": [
      ".github/scripts/full-ci-gate.py",
      ".github/scripts/full-ci-gate_test.py",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-01-select.json",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/replay.py",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/pull.json",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/backend.json",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/backend-attempt.json",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/backend-jobs.json",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/e2e.json",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/e2e-attempt.json",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/e2e-jobs.json"
    ],
    "sha256": {
      ".github/scripts/full-ci-gate.py": "713c954305dabaee73ff9fe27d1df16cd5fe213b13f7316ad6a033e4c5570bc3",
      ".github/scripts/full-ci-gate_test.py": "1a771a13f0788737efdd92a34b231eefd94f6b7cc83fe2acda710cdfde98bfa7",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-01-select.json": "f6902393b148ac5fc0911e8f646ab9b3216cc5d454981d2557364b8dccfc95ee",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/replay.py": "cc8da8d1f008bf24d39cb97e815bd4635ccbf54243013e206f0fc76f759cc503",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/pull.json": "d66f0bfe320867af46f551e8413363a410e5e227b096cf2b5fc8dc742be26cb1",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/backend.json": "256366be2b36510f16ab2e8ee3d387d57a27fa195039b7097f55dfc6ac5573ba",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/backend-attempt.json": "b98fb28ac0b66399a8ca23ac407b289f9daf9c9249a8ceca1d48395c6dc477f1",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/backend-jobs.json": "2371bd8eb9cc380908ebdead2d3c5f7e44ae9570508ce51fbca87945bed2b265",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/e2e.json": "52704f5f063da205319fca0d2ede125a611b4be7140d4f2fc967c110e6725b42",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/e2e-attempt.json": "67c10969f4cde7526af116180c2fdf52c20a058ed61962dc78591a76a0493126",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/e2e-jobs.json": "5cfee32234736e7d2e284509f9cbad467b9d4104d49ddf9120e1d6196940f9a8"
    },
    "verdict": "pass"
  },
  {
    "id": "cleanup-merged-protection",
    "attempt": 1,
    "revision": "0a73c8bf962e66c107537f44cb6af7090ceceae5-dirty",
    "digest": "876f54b67439814acc1a1c86b7da32e7a98c34a87cc94d56a1c607d7ff344b9b",
    "observed": "CleanupTests passed with controls for unmerged and reopened PRs, branch movement, multiple commit owners, open branch claims, event age, post-merge attempts, workflow identity, external or ambiguous runners, missing tested-revision proof, invalid signatures and API errors. Writer controls issued no cancel for every excluded run ID; API errors stopped before any cancel.",
    "evidence": [
      ".github/scripts/full-ci-gate.py",
      ".github/scripts/full-ci-gate_test.py",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-01-select.json"
    ],
    "sha256": {
      ".github/scripts/full-ci-gate.py": "713c954305dabaee73ff9fe27d1df16cd5fe213b13f7316ad6a033e4c5570bc3",
      ".github/scripts/full-ci-gate_test.py": "1a771a13f0788737efdd92a34b231eefd94f6b7cc83fe2acda710cdfde98bfa7",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-01-select.json": "f6902393b148ac5fc0911e8f646ab9b3216cc5d454981d2557364b8dccfc95ee"
    },
    "verdict": "pass"
  },
  {
    "id": "cleanup-6245-selection",
    "attempt": 2,
    "revision": "0a73c8bf962e66c107537f44cb6af7090ceceae5-dirty",
    "digest": "148a32e9b55a80e15e592ab8b53edec6cc276c6e4b8789f723452541769804a7",
    "observed": "The 23 CleanupTests passed on the corrected writer. The frozen #6245 fixture still selected Backend 52096526200 and E2E 52096525990 at attempt 2 with empty associations, and excluded both when terminal. The archived run replay and measured occupancy evidence remain unchanged.",
    "evidence": [
      ".github/scripts/full-ci-gate.py",
      ".github/scripts/full-ci-gate_test.py",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-01-select.json",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/replay.py",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/pull.json",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/backend.json",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/backend-attempt.json",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/backend-jobs.json",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/e2e.json",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/e2e-attempt.json",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/e2e-jobs.json",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-2.json"
    ],
    "sha256": {
      ".github/scripts/full-ci-gate.py": "631a5e806dd992744e705f722d4d445a891f59908b69b880f76cc09ee32cc453",
      ".github/scripts/full-ci-gate_test.py": "f3fdbe45c141da2398749fe25f40228ddbaa5d843d324dec07511ccfa1a6e93d",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-01-select.json": "f6902393b148ac5fc0911e8f646ab9b3216cc5d454981d2557364b8dccfc95ee",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/replay.py": "cc8da8d1f008bf24d39cb97e815bd4635ccbf54243013e206f0fc76f759cc503",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/pull.json": "d66f0bfe320867af46f551e8413363a410e5e227b096cf2b5fc8dc742be26cb1",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/backend.json": "256366be2b36510f16ab2e8ee3d387d57a27fa195039b7097f55dfc6ac5573ba",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/backend-attempt.json": "b98fb28ac0b66399a8ca23ac407b289f9daf9c9249a8ceca1d48395c6dc477f1",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/backend-jobs.json": "2371bd8eb9cc380908ebdead2d3c5f7e44ae9570508ce51fbca87945bed2b265",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/e2e.json": "52704f5f063da205319fca0d2ede125a611b4be7140d4f2fc967c110e6725b42",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/e2e-attempt.json": "67c10969f4cde7526af116180c2fdf52c20a058ed61962dc78591a76a0493126",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/e2e-jobs.json": "5cfee32234736e7d2e284509f9cbad467b9d4104d49ddf9120e1d6196940f9a8",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-2.json": "0333fa92374ccc7d7340bdc26b7154078ee3db63096458a5c7cc93b5b667179b"
    },
    "verdict": "pass",
    "resolution": "Replayed the affected checks after the review correction and refreshed the bound source, test and evidence hashes."
  },
  {
    "id": "cleanup-merged-protection",
    "attempt": 2,
    "revision": "0a73c8bf962e66c107537f44cb6af7090ceceae5-dirty",
    "digest": "148a32e9b55a80e15e592ab8b53edec6cc276c6e4b8789f723452541769804a7",
    "observed": "The 23 CleanupTests passed with protection controls for unmerged and reopened PRs, branch movement, multiple commit owners, open branch claims, event age, post-merge attempts, workflow identity, external or ambiguous runners, missing proof, invalid signatures and API errors. Writer controls issued no cancellation for excluded targets.",
    "evidence": [
      ".github/scripts/full-ci-gate.py",
      ".github/scripts/full-ci-gate_test.py",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-01-select.json",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-2.json"
    ],
    "sha256": {
      ".github/scripts/full-ci-gate.py": "631a5e806dd992744e705f722d4d445a891f59908b69b880f76cc09ee32cc453",
      ".github/scripts/full-ci-gate_test.py": "f3fdbe45c141da2398749fe25f40228ddbaa5d843d324dec07511ccfa1a6e93d",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-01-select.json": "f6902393b148ac5fc0911e8f646ab9b3216cc5d454981d2557364b8dccfc95ee",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-2.json": "0333fa92374ccc7d7340bdc26b7154078ee3db63096458a5c7cc93b5b667179b"
    },
    "verdict": "pass",
    "resolution": "Replayed the affected checks after the review correction and refreshed the bound source, test and evidence hashes."
  },
  {
    "id": "cleanup-6245-selection",
    "attempt": 3,
    "revision": "0a73c8bf962e66c107537f44cb6af7090ceceae5-dirty",
    "digest": "8ee654f258e4816ec40730e70410522a428cb1d0c467cbc64d63b1098eca8132",
    "observed": "The 23 CleanupTests passed with the additional ci-shadow.py audit pin. The frozen #6245 fixture still selected Backend 52096526200 and E2E 52096525990 at attempt 2 with empty associations, and excluded both when terminal. The archived run replay and measured occupancy evidence remain unchanged.",
    "evidence": [
      ".github/scripts/full-ci-gate.py",
      ".github/scripts/full-ci-gate_test.py",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-01-select.json",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/replay.py",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/pull.json",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/backend.json",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/backend-attempt.json",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/backend-jobs.json",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/e2e.json",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/e2e-attempt.json",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/e2e-jobs.json",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-2.json",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-3.json"
    ],
    "sha256": {
      ".github/scripts/full-ci-gate.py": "f7a7c7c2d125b3868382a03b4c069ac3eac5bdd7bb29f40e104d19c3e8c1b83e",
      ".github/scripts/full-ci-gate_test.py": "db4d53b64b337e97a9e62ea3bdb49b61cfe404b9b10b3aeeb38043385a41c7f0",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-01-select.json": "f6902393b148ac5fc0911e8f646ab9b3216cc5d454981d2557364b8dccfc95ee",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/replay.py": "cc8da8d1f008bf24d39cb97e815bd4635ccbf54243013e206f0fc76f759cc503",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/pull.json": "d66f0bfe320867af46f551e8413363a410e5e227b096cf2b5fc8dc742be26cb1",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/backend.json": "256366be2b36510f16ab2e8ee3d387d57a27fa195039b7097f55dfc6ac5573ba",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/backend-attempt.json": "b98fb28ac0b66399a8ca23ac407b289f9daf9c9249a8ceca1d48395c6dc477f1",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/backend-jobs.json": "2371bd8eb9cc380908ebdead2d3c5f7e44ae9570508ce51fbca87945bed2b265",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/e2e.json": "52704f5f063da205319fca0d2ede125a611b4be7140d4f2fc967c110e6725b42",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/e2e-attempt.json": "67c10969f4cde7526af116180c2fdf52c20a058ed61962dc78591a76a0493126",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/e2e-jobs.json": "5cfee32234736e7d2e284509f9cbad467b9d4104d49ddf9120e1d6196940f9a8",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-2.json": "0333fa92374ccc7d7340bdc26b7154078ee3db63096458a5c7cc93b5b667179b",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-3.json": "c71aa99d26f83b97cf173209ee08ef0a71c9514116c359f1f429c7f1adc0f63c"
    },
    "verdict": "pass",
    "resolution": "Added the audited ci-shadow.py blob to the E2E cleanup boundary, then replayed affected tests and refreshed evidence hashes."
  },
  {
    "id": "cleanup-merged-protection",
    "attempt": 3,
    "revision": "0a73c8bf962e66c107537f44cb6af7090ceceae5-dirty",
    "digest": "8ee654f258e4816ec40730e70410522a428cb1d0c467cbc64d63b1098eca8132",
    "observed": "The 23 CleanupTests passed with protection controls for unmerged and reopened PRs, branch movement, multiple commit owners, open branch claims, event age, post-merge attempts, workflow identity, external or ambiguous runners, missing proof, invalid signatures and API errors. A changed ci-shadow.py blob excludes both targets before any POST.",
    "evidence": [
      ".github/scripts/full-ci-gate.py",
      ".github/scripts/full-ci-gate_test.py",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-01-select.json",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-2.json",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-3.json"
    ],
    "sha256": {
      ".github/scripts/full-ci-gate.py": "f7a7c7c2d125b3868382a03b4c069ac3eac5bdd7bb29f40e104d19c3e8c1b83e",
      ".github/scripts/full-ci-gate_test.py": "db4d53b64b337e97a9e62ea3bdb49b61cfe404b9b10b3aeeb38043385a41c7f0",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-01-select.json": "f6902393b148ac5fc0911e8f646ab9b3216cc5d454981d2557364b8dccfc95ee",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-2.json": "0333fa92374ccc7d7340bdc26b7154078ee3db63096458a5c7cc93b5b667179b",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-3.json": "c71aa99d26f83b97cf173209ee08ef0a71c9514116c359f1f429c7f1adc0f63c"
    },
    "verdict": "pass",
    "resolution": "Added the audited ci-shadow.py blob to the E2E cleanup boundary, then replayed affected tests and refreshed evidence hashes."
  },
  {
    "id": "cleanup-6245-selection",
    "attempt": 4,
    "revision": "0a73c8bf962e66c107537f44cb6af7090ceceae5-dirty",
    "digest": "66ef2f1f1684a3c63318a99a46d09ce4ea6c7de6de6f13a85355ef319cd963bf",
    "observed": "The 24 CleanupTests passed on the updated writer. The frozen #6245 fixture still selected Backend 52096526200 and E2E 52096525990 at attempt 2 with empty associations, and excluded both when terminal. The archived run replay and measured occupancy evidence remain unchanged.",
    "evidence": [
      ".github/scripts/full-ci-gate.py",
      ".github/scripts/full-ci-gate_test.py",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-01-select.json",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/replay.py",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/pull.json",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/backend.json",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/backend-attempt.json",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/backend-jobs.json",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/e2e.json",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/e2e-attempt.json",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/e2e-jobs.json",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-2.json",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-3.json",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-4.json"
    ],
    "sha256": {
      ".github/scripts/full-ci-gate.py": "af4e94f76627962cf3f1dcbbabaab9e06cb0f373fc1981745efa080bd3dda87e",
      ".github/scripts/full-ci-gate_test.py": "586c712336634c8f36cf50bf98d08dcde69bee094582102fae7caef035549365",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-01-select.json": "f6902393b148ac5fc0911e8f646ab9b3216cc5d454981d2557364b8dccfc95ee",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/replay.py": "cc8da8d1f008bf24d39cb97e815bd4635ccbf54243013e206f0fc76f759cc503",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/pull.json": "d66f0bfe320867af46f551e8413363a410e5e227b096cf2b5fc8dc742be26cb1",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/backend.json": "256366be2b36510f16ab2e8ee3d387d57a27fa195039b7097f55dfc6ac5573ba",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/backend-attempt.json": "b98fb28ac0b66399a8ca23ac407b289f9daf9c9249a8ceca1d48395c6dc477f1",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/backend-jobs.json": "2371bd8eb9cc380908ebdead2d3c5f7e44ae9570508ce51fbca87945bed2b265",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/e2e.json": "52704f5f063da205319fca0d2ede125a611b4be7140d4f2fc967c110e6725b42",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/e2e-attempt.json": "67c10969f4cde7526af116180c2fdf52c20a058ed61962dc78591a76a0493126",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/pr-6245/e2e-jobs.json": "5cfee32234736e7d2e284509f9cbad467b9d4104d49ddf9120e1d6196940f9a8",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-2.json": "0333fa92374ccc7d7340bdc26b7154078ee3db63096458a5c7cc93b5b667179b",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-3.json": "c71aa99d26f83b97cf173209ee08ef0a71c9514116c359f1f429c7f1adc0f63c",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-4.json": "f9624b6b143e869457a2426c060110a4ce4f6244b2614dc873529921e70e069a"
    },
    "verdict": "pass",
    "resolution": "Normalized HTTPError body-read transport failures and replayed the exact-attempt readback regression."
  },
  {
    "id": "cleanup-merged-protection",
    "attempt": 4,
    "revision": "0a73c8bf962e66c107537f44cb6af7090ceceae5-dirty",
    "digest": "66ef2f1f1684a3c63318a99a46d09ce4ea6c7de6de6f13a85355ef319cd963bf",
    "observed": "The 24 CleanupTests passed with protection controls for unmerged and reopened PRs, branch movement, multiple commit owners, open branch claims, event age, post-merge attempts, workflow identity, external or ambiguous runners, missing proof, invalid signatures, changed allocator blobs and API errors.",
    "evidence": [
      ".github/scripts/full-ci-gate.py",
      ".github/scripts/full-ci-gate_test.py",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-01-select.json",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-2.json",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-3.json",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-4.json"
    ],
    "sha256": {
      ".github/scripts/full-ci-gate.py": "af4e94f76627962cf3f1dcbbabaab9e06cb0f373fc1981745efa080bd3dda87e",
      ".github/scripts/full-ci-gate_test.py": "586c712336634c8f36cf50bf98d08dcde69bee094582102fae7caef035549365",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-01-select.json": "f6902393b148ac5fc0911e8f646ab9b3216cc5d454981d2557364b8dccfc95ee",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-2.json": "0333fa92374ccc7d7340bdc26b7154078ee3db63096458a5c7cc93b5b667179b",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-3.json": "c71aa99d26f83b97cf173209ee08ef0a71c9514116c359f1f429c7f1adc0f63c",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-4.json": "f9624b6b143e869457a2426c060110a4ce4f6244b2614dc873529921e70e069a"
    },
    "verdict": "pass",
    "resolution": "Normalized HTTPError body-read transport failures and replayed the exact-attempt readback regression."
  }
]
```
