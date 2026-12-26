---
id: "01-admission"
specification_version: 1
title: Require six quick successes
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements: [REQ-CI-VERIFY-001]
acceptance_criteria: [AC-CI-VERIFY-001.6]
system_design: [../../specs/ci/system-design/review-first-verification.md]
---

# Require six quick successes

## Summary

Keep one read-only runner for admission. Expose a positive output only
after the current candidate and all six quick proofs qualify.

## In scope

Read exact workflow ID/path and PR association for each quick verdict. Fail
closed on missing or conflicting pages, identity or API errors. Recheck the
live label, repository, source and merge after reads. Require the source as the
merge's second parent. Run both admission scripts from the merge's first parent
so an older base snapshot can still be admitted. A newer main tip or an older
base snapshot alone does not deny. Distinguish stale revision, failed check and
pending or unavailable evidence in the job summary. A refused request starts
later through the [persistent label](../persistent-full-ci-label/plan.md). Keep
existing duplicate and targeted retry outcomes. Preserve an earlier valid full
set on a denied duplicate. Update operator instructions.

## Out of scope

No new status writer, reviewer attestation, fork approval or changes to suite logic.

## Acceptance

- Only a candidate with six current passes releases the marker and suite jobs.
- A refused request releases nothing until a later decision qualifies.
- A dropped or failed check still blocks trusted publication.

## Scenarios

```json
{
  "version": 1,
  "inputs": [".github/workflows/full-ci.yml", ".github/scripts/full-ci-admission.cjs", ".github/scripts/full-ci-admission.test.cjs", ".github/scripts/full-ci-gate.py", ".github/scripts/full-ci-gate_test.py", ".github/scripts/ci-gates_test.py", "GITHUB-OPERATIONS.md"],
  "scenarios": [
    {"id":"early-label","owner":"01-admission","ac":["AC-CI-VERIFY-001.6"],"risk":"high","cadence":"early","setup":"Five current passes and backend pending","action":"Decide, complete backend, then decide again for the same candidate","expected":"The first decision denies and releases no suite, the second admits","check":"full-ci-gate_test.py test_quick_admission_identity and StarterTests, ci-gates_test.py test_preflight_controls_admission","surfaces":[]},
    {"id":"candidate-drift","owner":"01-admission","ac":["AC-CI-VERIFY-001.6"],"setup":"Eligible drafts and forks with a complete quick history","action":"Vary one job at a time through skipped, neutral, failed, cancelled, held, missing, duplicate and wrong merge. Move the label, source or merge during reads, give the merge wrong parents, truncate a page and advance only main past the base snapshot","expected":"No matrix for any invalid input, current and advanced-main controls succeed, gate rejects incomplete evidence","check":"full-ci-gate_test.py test_quick_admission_identity and test_advanced_main_alone_does_not_deny with fake API trace plus existing Node duplicate and retry cases","surfaces":[]},
    {"id":"helper-source","owner":"01-admission","ac":["AC-CI-VERIFY-001.6"],"risk":"high","cadence":"early","setup":"A tested merge whose base parent has the helper while the event base may not","action":"Resolve the parent with good, reordered, missing, extra and unreadable parent lists","expected":"Both admission scripts run from the verified first parent and every invalid lookup fails","check":"ci-gates_test.py test_quick_admission_helper_comes_from_the_merge_base_parent","surfaces":[]},
    {"id":"fork-association","owner":"01-admission","ac":["AC-CI-VERIFY-001.6"],"risk":"high","cadence":"early","setup":"A fork run with no linked PR and an empty commit lookup, as GitHub returns them","action":"Match through the open head branch with one, none, repeated and wrong results, with and without admission mode","expected":"Admission links exactly the current PR, every other result and the gate path link nothing","check":"full-ci-gate_test.py test_fork_runs_link_through_the_open_head_branch_only_for_admission and test_admission_mode_supplies_the_event_head","surfaces":[]}
  ]
}
```

## Verification

Record the failing early-label fixture before fixing it. Retain the decision,
summary and downstream job truth table. Repeat with a newer failed run over an
older pass.

```bash
python3 .github/scripts/full-ci-gate_test.py
python3 .github/scripts/ci-gates_test.py
node --test .github/scripts/full-ci-admission.test.cjs
actionlint .github/workflows/full-ci.yml
python3 .github/scripts/lint-action-pinning_test.py
zizmor .github/workflows
git diff --check
```

## Files likely touched

- `.github/workflows/full-ci.yml`
- `.github/scripts/full-ci-gate.py` and `full-ci-gate_test.py`
- `.github/scripts/ci-gates_test.py`
- `GITHUB-OPERATIONS.md`

## Dependencies

None.

## Risks

Referencing the preliminary JS output directly would admit work even when
the final check fails. Exercise every consumer.

## Parallelism

sequential

## Inputs

REQ-CI-VERIFY-001, quick prerequisites and checkout, existing verified job fixtures.

## Results

```json
[
  {
    "id": "early-label",
    "attempt": 1,
    "revision": "9b90c08973 + local changes",
    "digest": "9b74601accf8b25b05ab235c465bf7337d4c45bef59f0017458fcc131825f281",
    "resolution": "Rechecked the focused regressions and workflow contracts on the integrated tree.",
    "observed": "A missing, tied or late completion denied the original request including rerun. A later fresh request passed. Only the final decision gates expensive jobs.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-ci.kMrSq2/gate",
      "/root/.cache/kdev-control/runs/quick-ci.kMrSq2/contracts",
      "/root/.cache/kdev-control/runs/quick-ci.kMrSq2/admission"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-ci.kMrSq2/gate": "72601c2514827336432a0d391c2e8417f5c8f237e558926343cad2152ee6881c",
      "/root/.cache/kdev-control/runs/quick-ci.kMrSq2/contracts": "10d8e5968cc8008df50d3f71a623074a58f50bf2471204ae20c84c2a720890c6",
      "/root/.cache/kdev-control/runs/quick-ci.kMrSq2/admission": "00c71aab1d26ac01e683eb6985a81f80186239c5da976ba9f08cce95b7bf6186"
    },
    "verdict": "pass"
  },
  {
    "id": "candidate-drift",
    "attempt": 1,
    "revision": "9b90c08973 + local changes",
    "digest": "9b74601accf8b25b05ab235c465bf7337d4c45bef59f0017458fcc131825f281",
    "resolution": "Rechecked the focused regressions and workflow contracts on the integrated tree.",
    "observed": "All six checks rejected bad verdicts. Stale merge, source or main, unavailable evidence and incomplete or repeated history denied admission.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-ci.kMrSq2/gate",
      "/root/.cache/kdev-control/runs/quick-ci.kMrSq2/contracts",
      "/root/.cache/kdev-control/runs/quick-ci.kMrSq2/admission"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-ci.kMrSq2/gate": "72601c2514827336432a0d391c2e8417f5c8f237e558926343cad2152ee6881c",
      "/root/.cache/kdev-control/runs/quick-ci.kMrSq2/contracts": "10d8e5968cc8008df50d3f71a623074a58f50bf2471204ae20c84c2a720890c6",
      "/root/.cache/kdev-control/runs/quick-ci.kMrSq2/admission": "00c71aab1d26ac01e683eb6985a81f80186239c5da976ba9f08cce95b7bf6186"
    },
    "verdict": "pass"
  },
  {
    "id": "early-label",
    "attempt": 2,
    "revision": "cce95dd81f + PR A and PR B changes",
    "digest": "139953dfece9c0d4bf1039dead74c0f5d58fa207257a453c7febf3f8260fc244",
    "resolution": "Live main tip and base-snapshot parent comparisons removed. Added the caller on top of the helper.",
    "observed": "A missing, tied or late completion denied the original request including rerun. A later fresh request passed. Only the final decision gates expensive jobs.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-ci-prep-caller.vbI1dA/gate",
      "/root/.cache/kdev-control/runs/quick-ci-prep-caller.vbI1dA/contracts",
      "/root/.cache/kdev-control/runs/quick-ci-prep-caller.vbI1dA/admission",
      "/root/.cache/kdev-control/runs/quick-ci-prep-caller.vbI1dA/red-gate.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-ci-prep-caller.vbI1dA/gate": "77eb723cfffe21d45c60b94921cb6c231b4dd140d25544bd0398f3cb84e5ed87",
      "/root/.cache/kdev-control/runs/quick-ci-prep-caller.vbI1dA/contracts": "f7fdeb14787b7fa6a86311dc80d7083c3049ee7f29c52b0e07d65f055f6bca1a",
      "/root/.cache/kdev-control/runs/quick-ci-prep-caller.vbI1dA/admission": "571f8042ca00793f3a919eddaf20b6bc4601932fcb3bd8630697e1b1dbd9c33b",
      "/root/.cache/kdev-control/runs/quick-ci-prep-caller.vbI1dA/red-gate.log": "e0c0e6e5f406e7257ffabac83ed75dcbe8a10d995b0d1657601edcd159a0836c"
    },
    "verdict": "pass"
  },
  {
    "id": "candidate-drift",
    "attempt": 2,
    "revision": "cce95dd81f + PR A and PR B changes",
    "digest": "139953dfece9c0d4bf1039dead74c0f5d58fa207257a453c7febf3f8260fc244",
    "resolution": "Live main tip and base-snapshot parent comparisons removed. Added the caller on top of the helper.",
    "observed": "All six checks rejected bad verdicts. Changed label, source or merge, wrong parents, unavailable evidence and repeated history denied. A main advance past the base snapshot alone still admitted.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-ci-prep-caller.vbI1dA/gate",
      "/root/.cache/kdev-control/runs/quick-ci-prep-caller.vbI1dA/contracts",
      "/root/.cache/kdev-control/runs/quick-ci-prep-caller.vbI1dA/admission",
      "/root/.cache/kdev-control/runs/quick-ci-prep-caller.vbI1dA/red-gate.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-ci-prep-caller.vbI1dA/gate": "77eb723cfffe21d45c60b94921cb6c231b4dd140d25544bd0398f3cb84e5ed87",
      "/root/.cache/kdev-control/runs/quick-ci-prep-caller.vbI1dA/contracts": "f7fdeb14787b7fa6a86311dc80d7083c3049ee7f29c52b0e07d65f055f6bca1a",
      "/root/.cache/kdev-control/runs/quick-ci-prep-caller.vbI1dA/admission": "571f8042ca00793f3a919eddaf20b6bc4601932fcb3bd8630697e1b1dbd9c33b",
      "/root/.cache/kdev-control/runs/quick-ci-prep-caller.vbI1dA/red-gate.log": "e0c0e6e5f406e7257ffabac83ed75dcbe8a10d995b0d1657601edcd159a0836c"
    },
    "verdict": "pass"
  },
  {
    "id": "early-label",
    "attempt": 3,
    "revision": "8439cce20 + PR A and PR B changes",
    "digest": "8f5777bc4be71b1de7eb99e7ddbfc16b79f91e420a1b9733ce71e594652351c9",
    "resolution": "Helper now runs from the merge base parent and admission links fork runs, both after review of attempt 2 inputs.",
    "observed": "A missing, tied or late completion denied the original request including rerun. A later fresh request passed. Only the final decision gates expensive jobs.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-ci-final-b.lYcTL2/gate",
      "/root/.cache/kdev-control/runs/quick-ci-final-b.lYcTL2/gates-contract",
      "/root/.cache/kdev-control/runs/quick-ci-final-b.lYcTL2/admission",
      "/root/.cache/kdev-control/runs/quick-ci-final-b.lYcTL2/contracts",
      "/root/.cache/kdev-control/runs/quick-ci-final-b.lYcTL2/red-gate.log",
      "/root/.cache/kdev-control/runs/quick-ci-final-b.lYcTL2/red-helper-source.log",
      "/root/.cache/kdev-control/runs/quick-ci-final-b.lYcTL2/red-fork.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-ci-final-b.lYcTL2/gate": "05db2d36dc89bd0a9c63b48dd125e270cc19dc2293d34d27510b236183e3b47e",
      "/root/.cache/kdev-control/runs/quick-ci-final-b.lYcTL2/gates-contract": "de3ce602a60ac06fa61e2c7125e3e6fc5a10aee814c36b7017f11a64ca73398f",
      "/root/.cache/kdev-control/runs/quick-ci-final-b.lYcTL2/admission": "17ed9248143b9b49663a120bc96ced515a754bda16babce215a0bc89777cfeee",
      "/root/.cache/kdev-control/runs/quick-ci-final-b.lYcTL2/contracts": "6e74381b3cd3ec0b2626507e6bb5a7aed5540d4a664c2001e32fa3c52e4c801b",
      "/root/.cache/kdev-control/runs/quick-ci-final-b.lYcTL2/red-gate.log": "e0c0e6e5f406e7257ffabac83ed75dcbe8a10d995b0d1657601edcd159a0836c",
      "/root/.cache/kdev-control/runs/quick-ci-final-b.lYcTL2/red-helper-source.log": "19c557d8f9ac6527ed2a7edc81e28e941b83abbb1eeab166c5ec0cd82a931f73",
      "/root/.cache/kdev-control/runs/quick-ci-final-b.lYcTL2/red-fork.log": "27d1b366e6215d2470eb516ffc94b4dbfe3b45194cf83a6f7edda609611a1c28"
    },
    "verdict": "pass"
  },
  {
    "id": "candidate-drift",
    "attempt": 3,
    "revision": "8439cce20 + PR A and PR B changes",
    "digest": "8f5777bc4be71b1de7eb99e7ddbfc16b79f91e420a1b9733ce71e594652351c9",
    "resolution": "Helper now runs from the merge base parent and admission links fork runs, both after review of attempt 2 inputs.",
    "observed": "All six checks rejected bad verdicts. Changed label, source or merge, wrong parents, unavailable evidence and repeated history denied. A main advance past the base snapshot alone still admitted.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-ci-final-b.lYcTL2/gate",
      "/root/.cache/kdev-control/runs/quick-ci-final-b.lYcTL2/gates-contract",
      "/root/.cache/kdev-control/runs/quick-ci-final-b.lYcTL2/admission",
      "/root/.cache/kdev-control/runs/quick-ci-final-b.lYcTL2/contracts",
      "/root/.cache/kdev-control/runs/quick-ci-final-b.lYcTL2/red-gate.log",
      "/root/.cache/kdev-control/runs/quick-ci-final-b.lYcTL2/red-helper-source.log",
      "/root/.cache/kdev-control/runs/quick-ci-final-b.lYcTL2/red-fork.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-ci-final-b.lYcTL2/gate": "05db2d36dc89bd0a9c63b48dd125e270cc19dc2293d34d27510b236183e3b47e",
      "/root/.cache/kdev-control/runs/quick-ci-final-b.lYcTL2/gates-contract": "de3ce602a60ac06fa61e2c7125e3e6fc5a10aee814c36b7017f11a64ca73398f",
      "/root/.cache/kdev-control/runs/quick-ci-final-b.lYcTL2/admission": "17ed9248143b9b49663a120bc96ced515a754bda16babce215a0bc89777cfeee",
      "/root/.cache/kdev-control/runs/quick-ci-final-b.lYcTL2/contracts": "6e74381b3cd3ec0b2626507e6bb5a7aed5540d4a664c2001e32fa3c52e4c801b",
      "/root/.cache/kdev-control/runs/quick-ci-final-b.lYcTL2/red-gate.log": "e0c0e6e5f406e7257ffabac83ed75dcbe8a10d995b0d1657601edcd159a0836c",
      "/root/.cache/kdev-control/runs/quick-ci-final-b.lYcTL2/red-helper-source.log": "19c557d8f9ac6527ed2a7edc81e28e941b83abbb1eeab166c5ec0cd82a931f73",
      "/root/.cache/kdev-control/runs/quick-ci-final-b.lYcTL2/red-fork.log": "27d1b366e6215d2470eb516ffc94b4dbfe3b45194cf83a6f7edda609611a1c28"
    },
    "verdict": "pass"
  },
  {
    "id": "helper-source",
    "attempt": 1,
    "revision": "8439cce20 + PR A and PR B changes",
    "digest": "8f5777bc4be71b1de7eb99e7ddbfc16b79f91e420a1b9733ce71e594652351c9",
    "resolution": "Helper now runs from the merge base parent and admission links fork runs, both after review of attempt 2 inputs.",
    "observed": "The helper ran only from a verified first parent in its own path while the JS decision stayed on the event base. Reordered, missing, extra and unreadable parents failed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-ci-final-b.lYcTL2/gate",
      "/root/.cache/kdev-control/runs/quick-ci-final-b.lYcTL2/gates-contract",
      "/root/.cache/kdev-control/runs/quick-ci-final-b.lYcTL2/admission",
      "/root/.cache/kdev-control/runs/quick-ci-final-b.lYcTL2/contracts",
      "/root/.cache/kdev-control/runs/quick-ci-final-b.lYcTL2/red-gate.log",
      "/root/.cache/kdev-control/runs/quick-ci-final-b.lYcTL2/red-helper-source.log",
      "/root/.cache/kdev-control/runs/quick-ci-final-b.lYcTL2/red-fork.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-ci-final-b.lYcTL2/gate": "05db2d36dc89bd0a9c63b48dd125e270cc19dc2293d34d27510b236183e3b47e",
      "/root/.cache/kdev-control/runs/quick-ci-final-b.lYcTL2/gates-contract": "de3ce602a60ac06fa61e2c7125e3e6fc5a10aee814c36b7017f11a64ca73398f",
      "/root/.cache/kdev-control/runs/quick-ci-final-b.lYcTL2/admission": "17ed9248143b9b49663a120bc96ced515a754bda16babce215a0bc89777cfeee",
      "/root/.cache/kdev-control/runs/quick-ci-final-b.lYcTL2/contracts": "6e74381b3cd3ec0b2626507e6bb5a7aed5540d4a664c2001e32fa3c52e4c801b",
      "/root/.cache/kdev-control/runs/quick-ci-final-b.lYcTL2/red-gate.log": "e0c0e6e5f406e7257ffabac83ed75dcbe8a10d995b0d1657601edcd159a0836c",
      "/root/.cache/kdev-control/runs/quick-ci-final-b.lYcTL2/red-helper-source.log": "19c557d8f9ac6527ed2a7edc81e28e941b83abbb1eeab166c5ec0cd82a931f73",
      "/root/.cache/kdev-control/runs/quick-ci-final-b.lYcTL2/red-fork.log": "27d1b366e6215d2470eb516ffc94b4dbfe3b45194cf83a6f7edda609611a1c28"
    },
    "verdict": "pass"
  },
  {
    "id": "fork-association",
    "attempt": 1,
    "revision": "8439cce20 + PR A and PR B changes",
    "digest": "8f5777bc4be71b1de7eb99e7ddbfc16b79f91e420a1b9733ce71e594652351c9",
    "resolution": "Helper now runs from the merge base parent and admission links fork runs, both after review of attempt 2 inputs.",
    "observed": "Admission linked a fork run only for one matching open PR. Empty, repeated and wrong results and the gate path linked nothing. A read-only live probe matched two fork PRs that were invisible without the lookup.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-ci-final-b.lYcTL2/gate",
      "/root/.cache/kdev-control/runs/quick-ci-final-b.lYcTL2/gates-contract",
      "/root/.cache/kdev-control/runs/quick-ci-final-b.lYcTL2/admission",
      "/root/.cache/kdev-control/runs/quick-ci-final-b.lYcTL2/contracts",
      "/root/.cache/kdev-control/runs/quick-ci-final-b.lYcTL2/red-gate.log",
      "/root/.cache/kdev-control/runs/quick-ci-final-b.lYcTL2/red-helper-source.log",
      "/root/.cache/kdev-control/runs/quick-ci-final-b.lYcTL2/red-fork.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-ci-final-b.lYcTL2/gate": "05db2d36dc89bd0a9c63b48dd125e270cc19dc2293d34d27510b236183e3b47e",
      "/root/.cache/kdev-control/runs/quick-ci-final-b.lYcTL2/gates-contract": "de3ce602a60ac06fa61e2c7125e3e6fc5a10aee814c36b7017f11a64ca73398f",
      "/root/.cache/kdev-control/runs/quick-ci-final-b.lYcTL2/admission": "17ed9248143b9b49663a120bc96ced515a754bda16babce215a0bc89777cfeee",
      "/root/.cache/kdev-control/runs/quick-ci-final-b.lYcTL2/contracts": "6e74381b3cd3ec0b2626507e6bb5a7aed5540d4a664c2001e32fa3c52e4c801b",
      "/root/.cache/kdev-control/runs/quick-ci-final-b.lYcTL2/red-gate.log": "e0c0e6e5f406e7257ffabac83ed75dcbe8a10d995b0d1657601edcd159a0836c",
      "/root/.cache/kdev-control/runs/quick-ci-final-b.lYcTL2/red-helper-source.log": "19c557d8f9ac6527ed2a7edc81e28e941b83abbb1eeab166c5ec0cd82a931f73",
      "/root/.cache/kdev-control/runs/quick-ci-final-b.lYcTL2/red-fork.log": "27d1b366e6215d2470eb516ffc94b4dbfe3b45194cf83a6f7edda609611a1c28"
    },
    "verdict": "pass"
  },
  {
    "id": "early-label",
    "attempt": 4,
    "revision": "40cc9789b plus the uncommitted order 02 change",
    "digest": "2ee6bd89c14c38a31858ed9a2aa250a622fa2f52105505e1f4fdf038d1e4beb4",
    "resolution": "nonvisual",
    "observed": "A candidate with pending backend is denied with no suite output and admitted once the check passes.",
    "evidence": [
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/gate",
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/contract",
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/admission",
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/actionlint"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/gate": "e4b1a6eaf9d6f275cce724a24eddc6ad87438c5200edd67d374e61af4e133119",
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/contract": "cab5e4849940d7156e2fc335c7233eb8be28b8085d6fae4ad51aff3acd0518d1",
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/admission": "057aab68636b737a29683c61c753e49fa28d154f1a3ab45f60d31293aab345c2",
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/actionlint": "0296e0afc2d6d41a7b5d6d6a45f1b67b4e992a69d50e3660df2bb569d8920224"
    },
    "verdict": "pass"
  },
  {
    "id": "candidate-drift",
    "attempt": 4,
    "revision": "40cc9789b plus the uncommitted order 02 change",
    "digest": "2ee6bd89c14c38a31858ed9a2aa250a622fa2f52105505e1f4fdf038d1e4beb4",
    "resolution": "nonvisual",
    "observed": "The identity and denial tables and the Node duplicate and retry cases pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/gate",
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/contract",
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/admission",
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/actionlint"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/gate": "e4b1a6eaf9d6f275cce724a24eddc6ad87438c5200edd67d374e61af4e133119",
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/contract": "cab5e4849940d7156e2fc335c7233eb8be28b8085d6fae4ad51aff3acd0518d1",
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/admission": "057aab68636b737a29683c61c753e49fa28d154f1a3ab45f60d31293aab345c2",
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/actionlint": "0296e0afc2d6d41a7b5d6d6a45f1b67b4e992a69d50e3660df2bb569d8920224"
    },
    "verdict": "pass"
  },
  {
    "id": "helper-source",
    "attempt": 2,
    "revision": "40cc9789b plus the uncommitted order 02 change",
    "digest": "2ee6bd89c14c38a31858ed9a2aa250a622fa2f52105505e1f4fdf038d1e4beb4",
    "resolution": "nonvisual",
    "observed": "Both admission scripts come from the verified first parent; every invalid parent list fails.",
    "evidence": [
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/gate",
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/contract",
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/admission",
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/actionlint"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/gate": "e4b1a6eaf9d6f275cce724a24eddc6ad87438c5200edd67d374e61af4e133119",
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/contract": "cab5e4849940d7156e2fc335c7233eb8be28b8085d6fae4ad51aff3acd0518d1",
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/admission": "057aab68636b737a29683c61c753e49fa28d154f1a3ab45f60d31293aab345c2",
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/actionlint": "0296e0afc2d6d41a7b5d6d6a45f1b67b4e992a69d50e3660df2bb569d8920224"
    },
    "verdict": "pass"
  },
  {
    "id": "fork-association",
    "attempt": 2,
    "revision": "40cc9789b plus the uncommitted order 02 change",
    "digest": "2ee6bd89c14c38a31858ed9a2aa250a622fa2f52105505e1f4fdf038d1e4beb4",
    "resolution": "nonvisual",
    "observed": "Fork association tests pass for admission and stay closed for the gate path.",
    "evidence": [
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/gate",
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/contract",
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/admission",
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/actionlint"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/gate": "e4b1a6eaf9d6f275cce724a24eddc6ad87438c5200edd67d374e61af4e133119",
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/contract": "cab5e4849940d7156e2fc335c7233eb8be28b8085d6fae4ad51aff3acd0518d1",
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/admission": "057aab68636b737a29683c61c753e49fa28d154f1a3ab45f60d31293aab345c2",
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/actionlint": "0296e0afc2d6d41a7b5d6d6a45f1b67b4e992a69d50e3660df2bb569d8920224"
    },
    "verdict": "pass"
  }
]
```
