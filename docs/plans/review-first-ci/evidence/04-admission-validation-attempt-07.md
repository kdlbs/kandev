# Task 04 admission validation — attempt 7

Revision checked: `4852921e10c86d637aa5f5b95e2ffef219358d24+dirty`.

The shared CI-gate contract fixture now asserts repository-qualified workflow
path normalization through the current repository identity. The fresh
admission and gate checks pass:

- `node --test .github/scripts/full-ci-admission.test.cjs` — 39 tests passed.
- `python3 -B .github/scripts/ci-gates_test.py` — 8 tests passed.
- `python3 -B scripts/check-workflows.py .github/workflows/full-ci.yml .github/workflows/full-ci-gate.yml` — passed; actionlint is unavailable.
- The action-pinning linter passes all 35 workflow files.
- The focused zizmor scan of `full-ci.yml` and `full-ci-gate.yml` has no findings.

The admission and reusable-suite workflow YAML has not changed since attempt 6;
the existing contract and actual-checker results in
`04-admission-validation-attempt-06.md` remain applicable. No hosted settings
or workflow experiments changed.
