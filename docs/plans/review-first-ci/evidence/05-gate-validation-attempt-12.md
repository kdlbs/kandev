# Task 05 gate validation — attempt 12

Candidate: `4852921e10c86d637aa5f5b95e2ffef219358d24+dirty`.

The latest gate regressions remain green. Neutral reviews do not supersede
decisive reviews; review submission, edits, and dismissal reconcile the same
live head; and every declared reusable-workflow reference, including skipped
SSO, is checked against the tested candidate.

Verification:

- `python3 -B .github/scripts/full-ci-gate_test.py` — 72 tests passed.
- `python3 -B .github/scripts/ci-gates_test.py` — 8 tests passed.
- `python3 -B scripts/ci_evidence_test.py` — 21 tests passed.
- `node --test .github/scripts/full-ci-admission.test.cjs` — 39 tests passed.
- The changed-workflow checker passed for `full-ci.yml`, `full-ci-gate.yml`,
  and the four suite workflows.
- `python3 -B .github/scripts/lint-action-pinning_test.py` — 10 tests passed;
  `python3 -B .github/scripts/lint-action-pinning.py` passed all 35 workflow
  files.
- `python3 -B scripts/check-workflows.test.py` — 4 tests passed, including
  the narrow actionlint compatibility test for a valid existing
  `$/.github/workflows` reference.
- Focused zizmor on `full-ci.yml` and `full-ci-gate.yml` reported no findings.
- Python compilation passed.

The installed actionlint version rejects GitHub's dedicated `$/.github/workflows`
syntax; the repository checker filters only that exact diagnostic after
validating the target path. No hosted workflow settings or experiments
changed. Independent review of this candidate is pending.
