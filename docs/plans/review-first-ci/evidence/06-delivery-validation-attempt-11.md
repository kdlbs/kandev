# Task 06 delivery and retry-lineage validation — attempt 11

Candidate: `53e9dccbfb7f8e77467ba3f4b23700da1d642b49+dirty`.

- `python3 scripts/plan.test.py` — 43 tests passed, including the referenced-receipt handoff-scope regression.
- `python3 scripts/ci_evidence_test.py` — 21 tests passed.
- `env -u BASH_ENV bash scripts/pr-state.test.sh` — all fixtures passed.
- `env -u BASH_ENV PR_AWAIT_NO_TIMEOUT=1 bash scripts/pr-await.test.sh` — all fixtures passed, including the strict-deadline finding case.
- `git diff --check` — passed.

The test-first handoff-scope change now keeps verified Markdown receipts in the
declared implementation diff while still rejecting unrelated Markdown changes.
No hosted workflows or remote settings were changed.
