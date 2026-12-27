# Task 05 gate review regressions — attempt 9

Candidate: `4852921e10c86d637aa5f5b95e2ffef219358d24+dirty`.

The independent review found three gaps:

- GitHub repository-qualified workflow paths were rejected by path matching.
- A declared SSO reusable-workflow reference made the gate require the SSO
  child even when complete file metadata proved SSO impact irrelevant and the
  backend selector succeeded.
- Matching `GITHUB_WORKFLOW_SHA` to the tested candidate did not prove that a
  changed verification workflow received an independent current-head review.

Before production changes, `python3 -B .github/scripts/full-ci-gate_test.py`
ran 61 tests and failed on the new regressions: qualified paths, legitimate
SSO omission, missing/stale/self/non-member workflow approvals, and the
workflow-path helper signature. These were the expected failures for the three
reported behaviors; the existing cases remained green.

The changes are being addressed in Task 05. No hosted settings or workflow
experiments were changed.
