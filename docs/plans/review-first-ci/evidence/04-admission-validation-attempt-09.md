# Task 04 admission validation — attempt 9

Candidate: `4852921e10c86d637aa5f5b95e2ffef219358d24+dirty`.

The one-shot admission, quick/full routing, immutable source attribution,
renamed-path SSO selection, and canonical self-repository workflow calls pass
their local contracts.

Verification:

- The changed-workflow checker passed for `full-ci.yml`, `full-ci-gate.yml`,
  `backend-tests.yml`, `frontend-tests.yml`, `e2e-tests.yml`, and
  `sso-account-lifecycle-validation.yml`.
- `python3 -B .github/scripts/ci-gates_test.py` — 8 tests passed.
- `node --test .github/scripts/full-ci-admission.test.cjs` — 39 tests passed.
- `python3 -B .github/scripts/ci-impact_test.py` — 3 tests passed.
- `python3 -B .github/scripts/external-runner-workflow-contract_test.py` —
  8 tests passed.
- `python3 -B .github/scripts/e2e-tests-workflow-contract_test.py` — 30 tests
  passed.
- `python3 -B .github/scripts/frontend-tests-workflow-contract_test.py` —
  16 tests passed.
- `python3 -B scripts/check-workflows.test.py` — 4 tests passed. Its
  actionlint compatibility is limited to valid, existing `$/.github/workflows`
  references.
- `python3 -B .github/scripts/lint-action-pinning_test.py` — 10 tests passed.
- `python3 -B .github/scripts/lint-action-pinning.py` — all 35 workflow files
  passed.

No hosted workflow settings or experiments changed.
