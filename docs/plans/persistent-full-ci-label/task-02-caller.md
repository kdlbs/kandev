---
id: "02-caller"
specification_version: 1
title: Keep the label active across commits
status: done
wave: 2
depends_on: ["01-starter"]
finishes_after: []
plan: plan.md
requirements: [REQ-CI-VERIFY-001, REQ-CI-VERIFY-002]
acceptance_criteria: [AC-CI-VERIFY-001.1, AC-CI-VERIFY-001.6, AC-CI-VERIFY-002.1]
system_design: [../../specs/ci/system-design/review-first-verification.md]
---

# Keep the label active across commits

## Summary

Run admission on pushes to labeled PRs and explain the new behavior.

## In scope

Reuse the first-parent helper checkout from #6286 for both scripts. Add the
push and reopen triggers and share one concurrency group per candidate.
Replace every remove-and-re-add instruction in status text, admission
summaries, CONTRIBUTING.md, GITHUB-OPERATIONS.md and agent guidance. Close
the superseded admission order in the quick prerequisites package.
Recheck its checkout order, whose evidence the shared spec edit made stale.

## Out of scope

Starter logic, suite contents and required contexts.

## Acceptance

- A labeled PR needs no further label action after later commits.
- Unlabeled pushes and unrelated labels allocate no Full CI runner.

## Scenarios

```json
{
  "version": 1,
  "inputs": [".github/workflows/full-ci.yml", ".github/workflows/full-ci-gate.yml", ".github/scripts/full-ci-admission.cjs", ".github/scripts/full-ci-gate.py", ".github/scripts/full-ci-gate_test.py", ".github/scripts/ci-gates_test.py", "GITHUB-OPERATIONS.md", "CONTRIBUTING.md", ".agents/skills/feature-workflow/references/ci.md", ".agents/skills/pr-fixup/references/waiting.md"],
  "scenarios": [
    {"id":"trigger-routes","owner":"02-caller","ac":["AC-CI-VERIFY-001.1","AC-CI-VERIFY-001.6"],"setup":"Labeled, unlabeled, draft and reopened PRs","action":"Evaluate workflow conditions for a push, the request label, an unrelated label and a re-run","expected":"Admission runs only for labeled candidates, suites need its verdict, both scripts use the verified first parent","check":"ci-gates_test.py condition and concurrency table plus parent lookup fixtures","surfaces":[]},
    {"id":"gate-text","owner":"02-caller","ac":["AC-CI-VERIFY-002.1"],"setup":"Current, stale and not-admitted candidates with and without the label","action":"Reconcile each status and read the changed guidance","expected":"Verdict states are unchanged and no text asks to re-add a label for a new commit","check":"full-ci-gate_test.py status payloads and a repository search for the old instruction","surfaces":[]}
  ]
}
```

## Verification

```bash
python3 .github/scripts/ci-gates_test.py
python3 .github/scripts/full-ci-gate_test.py
node --test .github/scripts/full-ci-admission.test.cjs
actionlint .github/workflows/full-ci.yml .github/workflows/full-ci-gate.yml
python3 .github/scripts/lint-harness-files.py --all
zizmor .github/workflows
git diff --check
```

After merge, observe one labeled PR through two pushes without extra label
actions. This observation is not local proof.

## Files likely touched

- `.github/workflows/full-ci.yml`
- `.github/scripts/full-ci-gate.py`, `full-ci-gate_test.py` and `ci-gates_test.py`
- `GITHUB-OPERATIONS.md`, `CONTRIBUTING.md` and the two agent references

## Dependencies

Order 01 on main.

## Risks

The gate guidance package edits the same status text. Reconcile it first.

## Parallelism

sequential

## Inputs

REQ-CI-VERIFY-001 and 002, #6286, quick prerequisites and checkout design.

## Results

```json
[
  {
    "id": "trigger-routes",
    "attempt": 1,
    "revision": "40cc9789b plus the uncommitted order 02 change",
    "digest": "17402c0f019aaa1d266c1e2fa00daa750e699b86dcf9803ac449ef1fdf92f3c8",
    "resolution": "nonvisual",
    "observed": "RED before the change, then the condition and concurrency table passes: admission runs only for the request label or a push or reopen of a labeled PR. Both scripts load from the verified first parent.",
    "evidence": [
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/gate",
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/contract",
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/admission",
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/actionlint",
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/harness"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/gate": "e4b1a6eaf9d6f275cce724a24eddc6ad87438c5200edd67d374e61af4e133119",
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/contract": "cab5e4849940d7156e2fc335c7233eb8be28b8085d6fae4ad51aff3acd0518d1",
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/admission": "057aab68636b737a29683c61c753e49fa28d154f1a3ab45f60d31293aab345c2",
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/actionlint": "0296e0afc2d6d41a7b5d6d6a45f1b67b4e992a69d50e3660df2bb569d8920224",
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/harness": "0f0b12be91a4a2dbd7e9ca1c6203ed4a38d1096b4f35a32f536bc41fba73550f"
    },
    "verdict": "pass"
  },
  {
    "id": "gate-text",
    "attempt": 1,
    "revision": "40cc9789b plus the uncommitted order 02 change",
    "digest": "17402c0f019aaa1d266c1e2fa00daa750e699b86dcf9803ac449ef1fdf92f3c8",
    "resolution": "nonvisual",
    "observed": "RED before the change, then status payload tests pass. A repository search found no instruction to re-add the label for a new commit.",
    "evidence": [
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/gate",
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/contract",
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/admission",
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/actionlint",
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/harness"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/gate": "e4b1a6eaf9d6f275cce724a24eddc6ad87438c5200edd67d374e61af4e133119",
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/contract": "cab5e4849940d7156e2fc335c7233eb8be28b8085d6fae4ad51aff3acd0518d1",
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/admission": "057aab68636b737a29683c61c753e49fa28d154f1a3ab45f60d31293aab345c2",
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/actionlint": "0296e0afc2d6d41a7b5d6d6a45f1b67b4e992a69d50e3660df2bb569d8920224",
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/harness": "0f0b12be91a4a2dbd7e9ca1c6203ed4a38d1096b4f35a32f536bc41fba73550f"
    },
    "verdict": "pass"
  }
]
```

zizmor exits 14 on main and on this change for the same seven high findings.
The observation of a labeled PR through two pushes is pending until merge.
