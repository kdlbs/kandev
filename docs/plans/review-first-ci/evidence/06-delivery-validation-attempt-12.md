# Task 06 validation, attempt 12

Candidate base: `53e9dccbfb7f8e77467ba3f4b23700da1d642b49` plus local changes.

- `python3 scripts/plan.test.py` passed (43 tests).
- `python3 scripts/ci_evidence_test.py` passed (23 tests), including failed-admission blocking and valid retry lineage.
- `bash scripts/pr-state.test.sh` passed.
- `bash scripts/pr-await.test.sh` failed at the strict-deadline finding case: it returned deadline (exit 2) instead of the expected finding (exit 1). The test shell inherited `BASH_ENV`; the same suite is being rerun with injected shell and GitHub hooks removed.
