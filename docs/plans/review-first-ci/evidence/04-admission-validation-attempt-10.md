# Task 04 admission validation — attempt 10

Candidate: `4852921e10c86d637aa5f5b95e2ffef219358d24+dirty`.

The hardened local-workflow compatibility validation passes alongside the
admission and reusable-suite contracts.

Verification:

- The changed-workflow checker passed for the Full CI, gate, backend,
  frontend, E2E and SSO workflows.
- `node --test .github/scripts/full-ci-admission.test.cjs` — 39 tests passed.
- `python3 -B .github/scripts/ci-impact_test.py` — 3 tests passed.
- `python3 -B .github/scripts/external-runner-workflow-contract_test.py` —
  8 tests passed.
- `python3 -B .github/scripts/frontend-tests-workflow-contract_test.py` —
  16 tests passed.
- `python3 -B .github/scripts/e2e-tests-workflow-contract_test.py` — 30 tests
  passed.
- `python3 -B .github/scripts/backend-tests-workflow-contract_test.py` — 34
  tests passed with GNU Bash and Go 1.26 selected.
- `python3 -B scripts/check-workflows.test.py` — 6 tests passed.
- `python3 -B .github/scripts/lint-action-pinning_test.py` — 11 tests passed;
  the linter passed all 35 workflow files.
- `git diff --check` — passed.

No hosted workflow settings or experiments changed.
