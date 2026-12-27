# Task 06 delivery validation — attempt 5

Revision checked: `4852921e10c86d637aa5f5b95e2ffef219358d24+dirty`.

The re-review regressions reproduced these failures before their fixes:

- Expanded reusable-workflow runs failed because the gate expected synthetic
  wrapper job rows; missing or stale referenced child workflow definitions
  could still pass.
- Incomplete changed-file metadata blocked a successful SSO suite instead of
  treating impact as unknown and requiring SSO.
- A newer cancelled admission marker without a successful candidate-revision
  step fell through to an older passing run.
- The caller workflow definition SHA was not proven by either the gate or the
  evidence collector.

The gate now validates the exact allowlisted reusable-workflow references and
their candidate SHAs, plus a successful admission-job proof that
`GITHUB_WORKFLOW_SHA` equals the tested candidate. Unknown SSO impact requires
successful SSO child evidence. The collector rejects incomplete current
admission proof and still allows explicit skipped non-admissions and valid
same-candidate sibling artifacts across targeted retry attempts.

Focused verification passed:

- `python3 .github/scripts/full-ci-gate_test.py` — 55 tests.
- `python3 scripts/ci_evidence_test.py` — 21 tests.
- `node --test .github/scripts/full-ci-admission.test.cjs` — 39 tests.
- `python3 .github/scripts/ci-gates_test.py` — 8 tests.
- `python3 scripts/plan.test.py` — 43 tests.
- `bash scripts/pr-state.test.sh` — all fixtures passed.
- `bash scripts/pr-await.test.sh` — 110 fixtures passed.
- The changed-workflow checker passed on `full-ci.yml`, `full-ci-gate.yml`,
  and the five admission/suite workflows. The pinning linter passes all 35
  workflows; its test suite passes 9.
- Python compilation and `git diff --check` passed.
- Focused zizmor on `full-ci.yml` and `full-ci-gate.yml` found no findings.
  The repository-wide scan exits 14 on existing findings outside these
  workflows.

No PR was opened and no hosted workflow settings or experiments changed.
Complete browser-shard, hosted failure-path, capacity and disposable cutover
evidence remains open in Tasks 07–10.

## Current-input Task 06 replay

- `python3 -B scripts/plan.test.py` — 43 tests passed.
- `python3 -B scripts/ci_evidence_test.py` — 21 tests passed.
- `bash scripts/pr-state.test.sh` — all fixtures passed.
- `bash scripts/pr-await.test.sh` — all 110 fixtures passed.
- `git diff --check` — passed.
