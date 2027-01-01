# Task 05 gate validation — attempt 10

Revision checked: `4852921e10c86d637aa5f5b95e2ffef219358d24+dirty`.

The attempt-9 regressions now pass:

- Workflow paths in GitHub's repository-qualified form normalize only for the
  current base repository. Run matching, referenced-workflow inventory,
  workflow identity resolution and event target resolution accept that shape;
  another repository remains rejected.
- A declared SSO reusable-workflow reference does not force the SSO child when
  complete file metadata proves SSO irrelevant and the backend selector step
  succeeds. Unknown impact still requires successful SSO evidence.
- A changed workflow definition, or incomplete changed-file metadata, requires
  an approved review on the current PR head by a non-author human owner,
  member or collaborator. Stale approvals, self-approvals, bot approvals,
  non-member approvals and current changes-requested reviews do not qualify.
  An unavailable review history fails closed.

Verification:

- `python3 -B .github/scripts/full-ci-gate_test.py` — 63 tests passed.
- `python3 -B .github/scripts/ci-gates_test.py` — 8 tests passed.
- `python3 -B scripts/ci_evidence_test.py` — 21 tests passed.
- `node --test .github/scripts/full-ci-admission.test.cjs` — 39 tests passed.
- `python3 -B scripts/check-workflows.py .github/workflows/full-ci.yml .github/workflows/full-ci-gate.yml` — passed; actionlint is unavailable in this environment.
- `python3 -B .github/scripts/lint-action-pinning.py` — all 35 workflow files passed.
- Focused zizmor scan of `full-ci.yml` and `full-ci-gate.yml` — no findings.
- Python compilation and `git diff --check` — passed.
- Specification registry validation and spec lint — passed.

No hosted workflow settings or experiments changed.
