# Task 06 delivery validation — attempt 9

Candidate: `4852921e10c86d637aa5f5b95e2ffef219358d24+dirty`.

Delivery and retry-lineage checks pass on the refreshed shared CI design.

- `python3 -B scripts/plan.test.py` — 43 tests passed.
- `python3 -B scripts/ci_evidence_test.py` — 21 tests passed.
- `env -u BASH_ENV bash scripts/pr-state.test.sh` — 57 fixtures passed.
- `env -u BASH_ENV PR_AWAIT_NO_TIMEOUT=1 bash scripts/pr-await.test.sh` — 98 fixtures passed using the supported shell fallback.
- `git diff --check` — passed.
- The default GNU `timeout` path is not used because this host previously denied its process-group setup. No PR or hosted settings changed.
