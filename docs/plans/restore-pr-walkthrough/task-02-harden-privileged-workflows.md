---
id: "02-harden-privileged-workflows"
title: "Tighten Claude permissions and isolate trusted OpenCode review"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-CI-ACTIONS-SECURITY-001
  - REQ-CI-PR-REVIEW-004
acceptance_criteria:
  - AC-CI-ACTIONS-SECURITY-001.3
  - AC-CI-PR-REVIEW-004.1
system_design:
  - ../../specs/ci/system-design/privileged-workflow-inputs.md
  - ../../specs/ci/system-design/unified-contributor-pr-automation.md
---

# Tighten Claude permissions and isolate trusted OpenCode review

The pinned Claude action returns the supplied GitHub token before requesting
OIDC. The fork label endpoint accepts pull request write permission.
[Pinned action token handler](https://github.com/anthropics/claude-code-action/blob/ae68417a745a5df4b2124873632bd73a2255e6f6/src/github/token.ts#L792) · [GitHub label API](https://docs.github.com/en/rest/issues/labels#add-labels-to-an-issue)

The OpenCode review App key belongs to a dedicated environment. The
walkthrough already has a repository model credential. Its generation job can
use that credential directly. [Trusted review design](../../../decisions/2026-07-23-opencode-review-evidence-trust.md)

## Acceptance

- Claude fork review uses the existing token override without OIDC permission.
  The label job keeps only pull request write access.
- The `opencode-review-trusted` environment has one deployment branch rule
  for `main`. Same-repository OpenCode review is the sole workflow job that
  references it. Walkthrough generation uses the existing repository key.
- The existing workflow contract tests cover the permission and environment
  boundaries.

## Verification

```bash
python3 .github/scripts/claude-code-review-workflow-contract_test.py
python3 .github/scripts/pr-walkthrough-workflow-contract_test.py
python3 .github/scripts/opencode-code-review-workflow-contract_test.py
python3 .github/scripts/lint-action-pinning_test.py
zizmor --offline .github/workflows
git diff --check
gh api repos/kdlbs/kandev/environments/opencode-review-trusted/deployment-branch-policies
```

## Files and dependencies

- `.github/workflows/claude-code-review.yml` and
  `.github/workflows/pr-walkthrough.yml`.
- The existing Claude and walkthrough workflow contract tests.
- Repository administration access for the branch rule.

## Results

The three changed contract cases failed on the original workflows and passed
after the patch. All 90 workflow contract tests and the nine action pinning
tests passed. The history and nine PR body helper tests also passed.
`zizmor --offline .github/workflows` reported the same ten findings as the
baseline. Specification lint and `git diff --check` passed.

GitHub readback lists only the `main` branch rule for
`opencode-review-trusted` (rule 69430112). The workspace patch makes the
environment exclusive to review after merge. Trusted OpenCode review is
disabled and the environment has zero secrets. CodeQL default setup is
`not-configured`.
