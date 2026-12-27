# Task 02 documentation queue validation — attempt 11

Candidate: `4852921e10c86d637aa5f5b95e2ffef219358d24+dirty`.

The documentation publication queue checks pass against the latest shared CI
design and workflow-checker inputs.

- `python3 scripts/check-workflows.py .github/workflows/pr-docs.yml` — passed.
- `python3 -B .github/scripts/pr-docs-workflow-contract_test.py` — 8 tests
  passed.
- `node --test .github/scripts/pr-docs.test.cjs .github/scripts/pr-docs-git.test.cjs`
  — 120 tests passed.
- No hosted workflow settings or experiments changed.
