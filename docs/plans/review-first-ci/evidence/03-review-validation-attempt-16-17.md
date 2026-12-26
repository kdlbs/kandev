# Task 03 stale-review validation — attempts 16–17

Candidate: `53e9dccbfb7f8e77467ba3f4b23700da1d642b49+dirty`.

Attempt 16 failed because the test process inherited the managed GitHub CLI
environment; the CLI rejected its target URL before the review-input boundary
could be exercised. No credential values are retained here.

Attempt 17 reran the same checks with `BASH_ENV` and injected GitHub and Claude
credential variables removed:

- `python3 scripts/check-workflows.py .github/workflows/claude-code-review.yml` — passed.
- `python3 .github/scripts/automatic-review-inputs_test.py` — 11 tests passed.
- `python3 .github/scripts/claude-code-review-workflow-contract_test.py` — 14 tests passed.
- `python3 .github/scripts/claude-post-pr-review_test.py` — 4 tests passed.
- `python3 .github/scripts/lint-action-pinning.py` — all 36 workflow files passed.
- `node --test .github/scripts/claude-initial-review.test.cjs` — 48 tests passed.

The clean rerun passed. The repository-wide `zizmor .github/workflows` scan
remains non-green as recorded in `rebase-53e9dcc.md`; the focused Full CI gate
scan is recorded separately under Task 05.
