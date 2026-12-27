# Task 04 admission validation — attempt 6

Revision checked: `4852921e10c86d637aa5f5b95e2ffef219358d24+dirty`.

The shared `full-ci.yml` candidate gained an explicit successful check that
the caller workflow definition SHA equals the tested candidate SHA. Admission
behavior and fork routing remain unchanged. After this workflow input changed,
the Task 04 checks passed:

- `node --test .github/scripts/full-ci-admission.test.cjs` — 39 tests.
- `python3 .github/scripts/ci-gates_test.py` — 8 tests.
- `python3 .github/scripts/ci-impact_test.py` — 3 tests.
- `python3 .github/scripts/external-runner-workflow-contract_test.py` — 8 tests.
- `python3 .github/scripts/e2e-tests-workflow-contract_test.py` — 30 tests.
- `python3 .github/scripts/frontend-tests-workflow-contract_test.py` — 16 tests.
- `python3 scripts/check-workflows.test.py` — 2 compatibility tests.
- The actual workflow checker passed for `full-ci.yml`, backend, frontend,
  E2E and SSO workflows.
- The pinning tests pass 9; the actual linter confirms all 35 workflow files
  have SHA-pinned action references.

The E2E contract suite emitted two non-fatal `go: command not found` messages
from local fixtures, while all 30 assertions passed. The focused zizmor scan
of `full-ci.yml` and `full-ci-gate.yml` found no findings. The repository-wide
scan exits 14 for existing findings in other workflows; its findings match
the prior baseline. No hosted workflow mode or production setting was changed.
