---
id: "01-admission"
specification_version: 1
title: Require six quick successes
status: in_progress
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

Use the original parent run creation timestamp even on rerun. Read exact
workflow ID/path and PR association for each quick verdict. Fail closed on
missing or conflicting pages, identity, timestamps or API errors. Recheck
the live label, repository, source and merge after reads. Require the
source as the merge's second parent. Run the helper from the merge's first
parent so an older base snapshot can still be admitted. A newer main tip or an older base
snapshot alone does not deny. Distinguish stale revision, failed check,
pending or unavailable evidence, and late completion in the job summary.
Require removing and reapplying the label after recovery. Keep existing
duplicate and targeted retry outcomes. Preserve an earlier valid full set
on a denied duplicate. Update operator instructions.

## Out of scope

No new status writer, reviewer attestation, fork approval or changes to suite logic.

## Acceptance

- Only a qualifying first request releases the marker and suite jobs.
- Pending or late proof never becomes an implicit request after a queue delay.
- A dropped or failed check still blocks trusted publication.

## Scenarios

```json
{
  "version": 1,
  "inputs": [".github/workflows/full-ci.yml", ".github/scripts/full-ci-admission.cjs", ".github/scripts/full-ci-admission.test.cjs", ".github/scripts/full-ci-gate.py", ".github/scripts/full-ci-gate_test.py", ".github/scripts/ci-gates_test.py", "GITHUB-OPERATIONS.md"],
  "scenarios": [
    {"id":"early-label","owner":"01-admission","ac":["AC-CI-VERIFY-001.6"],"risk":"high","cadence":"early","setup":"Five current passes and backend pending at request creation","action":"Complete backend while queued, then rerun the same request and finally reapply the label after success","expected":"First two decisions deny, fresh request admits exactly once","check":"full-ci-gate_test.py test_quick_request_cutoff and ci-gates_test.py test_preflight_controls_admission inspect outputs and all downstream predicates","surfaces":[]},
    {"id":"candidate-drift","owner":"01-admission","ac":["AC-CI-VERIFY-001.6"],"setup":"Eligible drafts and forks with a complete quick history","action":"Vary one job at a time through skipped, neutral, failed, cancelled, held, missing, duplicate and wrong merge. Move the label, source or merge during reads, give the merge wrong parents, truncate a page and advance only main past the base snapshot","expected":"No matrix for any invalid input, current and advanced-main controls succeed, gate rejects incomplete evidence","check":"full-ci-gate_test.py test_quick_admission_identity and test_advanced_main_alone_does_not_deny with fake API trace plus existing Node duplicate and retry cases","surfaces":[]},
    {"id":"helper-source","owner":"01-admission","ac":["AC-CI-VERIFY-001.6"],"risk":"high","cadence":"early","setup":"A tested merge whose base parent has the helper while the event base may not","action":"Resolve the parent with good, reordered, missing, extra and unreadable parent lists","expected":"Only the helper runs from the verified first parent in its own path, the JS decision stays on the event base and every invalid lookup fails","check":"ci-gates_test.py test_quick_admission_helper_comes_from_the_merge_base_parent","surfaces":[]},
    {"id":"fork-association","owner":"01-admission","ac":["AC-CI-VERIFY-001.6"],"risk":"high","cadence":"early","setup":"A fork run with no linked PR and an empty commit lookup, as GitHub returns them","action":"Match through the open head branch with one, none, repeated and wrong results, with and without admission mode","expected":"Admission links exactly the current PR, every other result and the gate path link nothing","check":"full-ci-gate_test.py test_fork_runs_link_through_the_open_head_branch_only_for_admission and test_admission_mode_supplies_the_event_head","surfaces":[]}
  ]
}
```

## Verification

Record the failing early-label fixture before fixing it. Retain the exact
cutoff, attempts, decision, summary and downstream job truth table. Repeat
with a same-second completion and a newer failed run over an older pass.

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

## Resume

```json
{"progress": "Helper and its tests are ready in PR A.", "files": ".github/scripts/full-ci-gate.py, .github/scripts/full-ci-gate_test.py", "evidence": "Gate tests pass. Attempt 1 results below predate the Decisions in plan.md.", "remaining": "Caller, contract test, operator instructions and current results.", "next": "Deliver PR B after PR A is on main."}
```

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
  }
]
```
