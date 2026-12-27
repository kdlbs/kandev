# Task 05 Full CI gate validation — attempt 13

Candidate: `4852921e10c86d637aa5f5b95e2ffef219358d24+dirty`.

Local regression checks pass, but the independent review identified a
permissions blocker: `pull_request_review` runs for public fork PRs with a
read-only `GITHUB_TOKEN`, so the current gate's status write can be denied.
The fake API tests do not model GitHub's fork-token restriction. Do not enable
or rely on this review-event publisher until its trusted write path is
redesigned and verified.

Verification:

- `python3 -B .github/scripts/full-ci-gate_test.py` — 72 tests passed.
- `python3 -B .github/scripts/ci-gates_test.py` — 8 tests passed.
- `python3 -B scripts/ci_evidence_test.py` — 21 tests passed.
- `node --test .github/scripts/full-ci-admission.test.cjs` — 39 tests passed.
- `python3 -B scripts/check-workflows.test.py` — 6 tests passed.
- `python3 -B .github/scripts/lint-action-pinning_test.py` — 11 tests passed;
  the linter passed all 35 workflow files.
- The changed Full CI workflows passed the repository checker; `actionlint`
  was unavailable in the local environment.
- No hosted workflow settings or experiments changed.

Status remains blocked pending a safe metadata-only review signal and a trusted
publisher bound to the live PR, repository and source head.
