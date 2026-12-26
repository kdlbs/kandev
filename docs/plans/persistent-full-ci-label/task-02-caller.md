---
id: "02-caller"
specification_version: 1
title: Keep the label active across commits
status: pending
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

Not started.
