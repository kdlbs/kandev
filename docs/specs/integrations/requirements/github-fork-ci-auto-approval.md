---
status: active
system: integrations
created: 2026-12-03
owners:
  - kandev
---

# GitHub fork CI auto-approval requirements

## Overview

A maintainer who routes contributor pull requests to a Kandev review workflow
can let CI start while the review runs. GitHub can otherwise wait for a
maintainer to approve each Actions run. The integration system owns the
approval, the credential boundary, and the approval status that Kandev shows.

## Requirements

### REQ-INTEGRATIONS-GITHUB-FORK-CI-APPROVAL-001: Opt in per Kandev workflow

- **AC-INTEGRATIONS-GITHUB-FORK-CI-APPROVAL-001.1:** An authorized workspace
  manager can enable **Auto-approve CI** under **Advanced settings** on an
  editable Kandev workflow. Advanced settings starts collapsed. The switch
  starts off for existing, new, duplicated, and imported workflows. It takes
  effect when the user saves the workflow.
- **AC-INTEGRATIONS-GITHUB-FORK-CI-APPROVAL-001.2:** Kandev applies the saved
  setting to open GitHub pull requests linked to active tasks in that workflow
  and within the workspace's GitHub repository scope. Future approvals use the
  current task, link, and workflow setting. Drafts qualify when the workflow
  accepts them. Read-only workflows and task sessions cannot grant access.
- **AC-INTEGRATIONS-GITHUB-FORK-CI-APPROVAL-001.3:** A user can see the saved
  policy and its source workflow for the selected PR on desktop and phone.
  The workflow editor is the place to change the policy.

### REQ-INTEGRATIONS-GITHUB-FORK-CI-APPROVAL-002: Start eligible CI runs

- **AC-INTEGRATIONS-GITHUB-FORK-CI-APPROVAL-002.1:** When normal PR sync finds a
  fork CI approval hold on a linked PR, Kandev approves each eligible run in an
  opted-in workflow. Saving the opt-in also checks PRs already waiting in that
  workflow. Approval requires fresh evidence for the current PR head and the run.
- **AC-INTEGRATIONS-GITHUB-FORK-CI-APPROVAL-002.2:** Kandev uses the workspace's
  configured GitHub automation connection on the base repository. Missing
  permission or ambiguous run ownership leaves manual approval available in
  GitHub. Missing checks and other Actions wait states are insufficient.
- **AC-INTEGRATIONS-GITHUB-FORK-CI-APPROVAL-002.3:** Repeated evaluations,
  concurrent task links, and restarts coalesce work for the same run attempt
  within a workspace. A distinct eligible run can start after a new commit or
  rerun. A replaced head or link cannot authorize approval using earlier evidence.
- **AC-INTEGRATIONS-GITHUB-FORK-CI-APPROVAL-002.4:** While GitHub waits for
  approval, the PR status shows the reason and the Actions run link even while
  Automation is collapsed. A rejected automatic approval shows a brief reason
  there. The next GitHub observation determines the CI status.
- **AC-INTEGRATIONS-GITHUB-FORK-CI-APPROVAL-002.5:** A held run that GitHub
  starts for review or review-comment activity on a linked fork PR counts as a
  fork CI approval hold when Kandev can map that run to the PR's current head.
  Kandev shows it as awaiting maintainer approval and approves it like a pull
  request run. A run Kandev cannot map stays generic workflow attention.

### REQ-INTEGRATIONS-GITHUB-FORK-CI-APPROVAL-003: Keep PR status easy to scan

- **AC-INTEGRATIONS-GITHUB-FORK-CI-APPROVAL-003.1:** The desktop PR popover and
  phone PR drawer open with a single collapsed **Automation** row. The row
  summarizes enabled automation or an automation error for the selected PR.
  Checks, reviews, comments, and mergeability remain visible above it.
- **AC-INTEGRATIONS-GITHUB-FORK-CI-APPROVAL-003.2:** Expanding Automation reveals
  the existing scoped controls and their help and recovery actions. Keyboard
  users can operate the disclosure, touch users can tap it, and both can reach
  every action in the existing scroll region. Selecting a different PR starts
  with that PR's collapsed summary.

## Out of scope

- PR review submission, merging, and deployment environment approval.
- Changes to GitHub approval policy, credentials, or runner configuration.
- A separate per-PR approval override or a provider-neutral approval policy.

## Related requirements

- [GitHub workflow attention](github-workflow-attention.md) owns provider
  observation and approval status before automation takes action.
- [Task PR automation controls](../../ui/requirements/ci-pr-automation.md) owns
  the scope and behavior of the five existing switches.
- [GitHub PR follow-up automation](../../office/requirements/automations-pr-follow-up.md)
  owns the filters that route PRs into review workflows.

## Delivery

- [System design](../system-design/github-fork-ci-auto-approval.md)
- [Implementation plan](../../../plans/github-fork-ci-auto-approval/plan.md)
- [Held-run approval fix plan](../../../plans/github-fork-ci-held-run-approval/plan.md)
