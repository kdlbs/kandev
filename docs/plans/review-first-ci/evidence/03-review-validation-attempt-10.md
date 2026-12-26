# Task 03 fork review validation — attempt 10

Candidate: `4852921e10c86d637aa5f5b95e2ffef219358d24+dirty`.

The fork review input and posting boundaries pass on the current workflow
inputs. The automatic-input fixtures pass when inherited shell and GitHub CLI
credential overrides are removed from their subprocess environment.

Verification:

- `python3 scripts/check-workflows.py .github/workflows/claude-code-review.yml`
  — passed.
- `env -u BASH_ENV -u GH_TOKEN -u GITHUB_TOKEN -u GH_ENTERPRISE_TOKEN
  python3 -B .github/scripts/automatic-review-inputs_test.py` — 11 tests
  passed.
- `python3 -B .github/scripts/claude-code-review-workflow-contract_test.py`
  — 14 tests passed.
- `python3 -B .github/scripts/claude-post-pr-review_test.py` — 4 tests passed.
- `node --test .github/scripts/claude-initial-review.test.cjs` — 48 tests
  passed.
- `python3 -B .github/scripts/lint-action-pinning_test.py` — 11 tests passed;
  the linter passed all 36 workflow files.
- No hosted fork run or repository setting changed.
