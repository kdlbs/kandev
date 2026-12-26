# Task 03 fork review validation — attempt 8

Candidate: `4852921e10c86d637aa5f5b95e2ffef219358d24+dirty`.

The fork review adapter still checks the live pull-request head immediately
before posting. The shared checker and pin linter now recognize only the
repository-local reusable-workflow syntax required by the current Actions
contract.

Verification:

- The changed-workflow checker passed for `claude-code-review.yml`.
- `python3 -B .github/scripts/automatic-review-inputs_test.py` — 11 tests
  passed with inherited `BASH_ENV`, `GITHUB_REVIEWS_TOKEN`, and `GH_PAGER`
  removed.
- `python3 -B .github/scripts/claude-code-review-workflow-contract_test.py` —
  14 tests passed.
- `python3 -B .github/scripts/claude-post-pr-review_test.py` — 4 tests passed.
- `node --test .github/scripts/claude-initial-review.test.cjs` — 48 tests
  passed.
- `python3 -B .github/scripts/lint-action-pinning_test.py` — 10 tests passed.
- `python3 -B .github/scripts/lint-action-pinning.py` — all 35 workflow files
  passed.
- `python3 -B scripts/check-workflows.test.py` — 4 tests passed.

No hosted fork run or repository setting was changed.
