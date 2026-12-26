# Task 03 fork review validation — attempt 7

Candidate: `4852921e10c86d637aa5f5b95e2ffef219358d24+dirty`.

The shared CI design changed again for gate review eligibility. The fork review
posting adapter and immutable-head checks remain unchanged.

Verification:

- `python3 -B scripts/check-workflows.py
  .github/workflows/claude-code-review.yml` — passed.
- `python3 -B .github/scripts/automatic-review-inputs_test.py` — 11 tests
  passed with inherited `BASH_ENV`, `GITHUB_REVIEWS_TOKEN`, and `GH_PAGER`
  removed and the local Python and GNU Bash runtimes selected.
- `python3 -B .github/scripts/claude-code-review-workflow-contract_test.py` —
  14 tests passed.
- `python3 -B .github/scripts/claude-post-pr-review_test.py` — 4 tests passed.
- `node --test .github/scripts/claude-initial-review.test.cjs` — 48 tests
  passed.
- `python3 -B .github/scripts/lint-action-pinning_test.py` — 9 tests passed.
- `python3 -B .github/scripts/lint-action-pinning.py` — all 35 workflow files
  passed.

The current tests continue to reject stale fork review inputs and recheck the
live head immediately before posting. No hosted fork run or repository setting
was changed.
