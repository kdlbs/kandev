# Task 05 gate validation — attempt 8

Revision checked: `4852921e10c86d637aa5f5b95e2ffef219358d24+dirty`.

The Full CI gate now validates the exact allowlisted reusable-workflow
inventory and each referenced child workflow SHA, then checks qualified child
verdicts and parent gates without requiring synthetic wrapper REST jobs. Its
admission marker also requires a successful workflow-definition revision step
whose `GITHUB_WORKFLOW_SHA` equals the tested candidate SHA. Unknown SSO impact
requires successful SSO child evidence; omission requires complete irrelevant
path evidence and the successful backend selector step.

The new gate regressions first failed for absent or stale reusable-workflow
references, absent or stale root definition proof, missing standalone wrapper
rows, and incomplete-file SSO impact despite a successful SSO result. The
collector regression first failed to reject a newer admission marker without
root definition proof. After corrections:

- `python3 .github/scripts/full-ci-gate_test.py` — 55 tests passed.
- `python3 .github/scripts/ci-gates_test.py` — 8 tests passed.
- `python3 scripts/check-workflows.py .github/workflows/full-ci.yml .github/workflows/full-ci-gate.yml` — passed.
- Python compilation and `git diff --check` — passed.
- Action-pinning tests — 9 passed; the actual linter passes for all 35 workflows.
- Focused zizmor on `full-ci.yml` and `full-ci-gate.yml` — no findings.

The repository-wide zizmor scan exits 14 on existing findings in other
workflows (257 reported, 2 informational, 3 low, 7 high); the focused scan of
the affected files is clean. No hosted workflow mode, status publisher,
production setting or ruleset changed. Hosted proof of the new workflow-SHA
step remains part of the blocked disposable cutover work.
