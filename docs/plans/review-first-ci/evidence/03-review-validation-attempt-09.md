# Task 03 fork review validation — attempt 9

Candidate: `4852921e10c86d637aa5f5b95e2ffef219358d24+dirty`.

The workflow-checker compatibility rule now requires an existing direct
reusable target. Review-input, current-head posting and event contracts remain
passing.

Verification:

- The changed-workflow checker passed for `claude-code-review.yml`.
- `python3 -B .github/scripts/automatic-review-inputs_test.py` — 11 tests
  passed with inherited fixture credentials removed and GNU Bash selected.
- `python3 -B .github/scripts/claude-code-review-workflow-contract_test.py` —
  14 tests passed.
- `python3 -B .github/scripts/claude-post-pr-review_test.py` — 4 tests passed.
- `node --test .github/scripts/claude-initial-review.test.cjs` — 48 tests
  passed.
- `python3 -B scripts/check-workflows.test.py` — 6 tests passed.
- `python3 -B .github/scripts/lint-action-pinning_test.py` — 11 tests passed;
  the linter passed all 35 workflow files.
- `git diff --check` — passed.

No hosted fork run or repository setting changed.
