# Task 05 gate validation — attempt 11

Candidate: `4852921e10c86d637aa5f5b95e2ffef219358d24+dirty`.

The latest independent review reproduced three gaps. The regression suite first
failed with five failures and two errors before production changes. The fixes
now ensure:

- Neutral `COMMENTED` reviews do not supersede approvals or change requests;
  reviewer history is keyed by stable GitHub user ID.
- Review submission, edit, and dismissal events recompute and publish the
  status for the same live source head, without a push or another request
  label.
- Every declared reusable-workflow reference, including skipped SSO, is
  validated against the tested candidate before SSO applicability is evaluated.

Verification:

- `python3 -B .github/scripts/full-ci-gate_test.py` — 72 tests passed.
- `python3 -B .github/scripts/ci-gates_test.py` — 8 tests passed.
- `python3 -B scripts/ci_evidence_test.py` — 21 tests passed.
- `node --test .github/scripts/full-ci-admission.test.cjs` — 39 tests passed.
- The changed-workflow checker passed for `full-ci.yml` and
  `full-ci-gate.yml`.
- `actionlint .github/workflows/full-ci.yml .github/workflows/full-ci-gate.yml`
  — passed.
- `python3 -B .github/scripts/lint-action-pinning.py` — all 35 workflow files
  passed.
- Python compilation and `git diff --check` — passed.

No hosted workflow settings or experiments changed. Browser shard, hosted
failure-path, matched capacity, and disposable cutover evidence remain open in
Tasks 07–10.
