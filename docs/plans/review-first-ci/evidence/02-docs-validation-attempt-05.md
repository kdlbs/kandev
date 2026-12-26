# Task 02 documentation concurrency validation — attempt 5

Candidate: `4852921e10c86d637aa5f5b95e2ffef219358d24+dirty`.

The shared CI system design changed again for review lifecycle and exact child
workflow evidence. Documentation publication behavior remains independent of
that gate contract.

Verification:

- `python3 -B scripts/check-workflows.py .github/workflows/pr-docs.yml` —
  passed.
- `python3 -B .github/scripts/pr-docs-workflow-contract_test.py` — 8 tests
  passed.
- `node --test .github/scripts/pr-docs.test.cjs
  .github/scripts/pr-docs-git.test.cjs` — 120 tests passed.
- `git diff --check` — passed.

The current tests continue to cover the exception-generation fence, group
failure blocking ordinary publication, and late-writer suppression. No hosted
workflow settings or experiments changed.
