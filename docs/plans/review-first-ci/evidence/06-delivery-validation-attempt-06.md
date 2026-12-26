# Task 06 delivery validation — attempt 6

Revision checked: `4852921e10c86d637aa5f5b95e2ffef219358d24+dirty`.

The current delivery and retry-lineage fixtures pass on the review-first
candidate.

Verification:

- `python3 -B scripts/plan.test.py` — 43 tests passed.
- `python3 -B scripts/ci_evidence_test.py` — 21 tests passed.
- `bash scripts/pr-state.test.sh` — all fixtures passed.
- `bash scripts/pr-await.test.sh` — all fixtures passed, including bounded
  reads, same-head review handling, and wait/retry states.
- `git diff --check` — passed.

The fixtures retain exact-head evidence, same-candidate sibling artifacts,
and targeted retry behavior. No PR was opened and no hosted settings changed.
