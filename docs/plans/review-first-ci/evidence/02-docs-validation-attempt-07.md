# Task 02 documentation concurrency validation — attempt 7

Candidate: `4852921e10c86d637aa5f5b95e2ffef219358d24+dirty`.

The shared workflow-checker compatibility rule now accepts only an existing,
direct, reusable workflow target. Documentation publication behavior remains
unchanged.

Verification:

- The changed-workflow checker passed for `pr-docs.yml`.
- `python3 -B .github/scripts/pr-docs-workflow-contract_test.py` — 8 tests
  passed.
- `node --test .github/scripts/pr-docs.test.cjs
  .github/scripts/pr-docs-git.test.cjs` — 120 tests passed.
- `python3 -B scripts/check-workflows.test.py` — 6 tests passed.
- `python3 -B .github/scripts/lint-action-pinning_test.py` — 11 tests passed;
  the linter passed all 35 workflow files.
- `git diff --check` — passed.

No hosted workflow settings or experiments changed.
