---
status: draft
system: integrations
requirements:
  - REQ-INTEGRATIONS-GITHUB-FORK-CI-APPROVAL-001
  - REQ-INTEGRATIONS-GITHUB-FORK-CI-APPROVAL-002
  - REQ-INTEGRATIONS-GITHUB-FORK-CI-APPROVAL-003
---

# GitHub fork CI auto-approval system design

## Boundaries

The GitHub integration owns the evaluation, approval request, and result.
Workflow settings grant authority. The PR disclosure shows the effective policy
and holds the existing per-PR controls. The
[workflow attention design](github-workflow-attention.md) owns the provider
observation used to find candidates.

| Requirement | Design |
| --- | --- |
| `REQ-INTEGRATIONS-GITHUB-FORK-CI-APPROVAL-001` | [Workflow policy](#workflow-policy) |
| `REQ-INTEGRATIONS-GITHUB-FORK-CI-APPROVAL-002` | [Evaluate and approve](#evaluate-and-approve) |
| `REQ-INTEGRATIONS-GITHUB-FORK-CI-APPROVAL-003` | [PR disclosure](#pr-disclosure) |

## Workflow policy

Add `auto_approve_fork_ci` to `models.Workflow` and the workflow DTO. Persist
it on `workflows` with a false default in SQLite and PostgreSQL. Pass a
nullable field through `WorkflowFieldUpdate` and the existing workflow update
transports. An omitted field preserves the stored value. The workflow service
enforces workspace management and workflow mutability on HTTP and WebSocket
updates. Synced and protected workflows reject changes to the setting.
Creation, duplication, workspace cloning, and portable imports start with the
default. The workflow export format excludes the opt-in.

Put **Auto-approve CI** under **Advanced settings** in the existing workflow
card. Start the section collapsed and follow the existing profile advanced
options pattern. Use the same Save and Discard actions. The help text reads
“Starts GitHub Actions runs for linked fork PRs when GitHub requires maintainer
approval.” Use touch-sized targets for the disclosure and switch on phones.

## Evaluate and approve

Add approval to the existing PR CI automation evaluation. Use the Actions
attention result from normal PR sync. A run with `approval_required` wakes
the same CI automation worker even when the displayed notice is unchanged.
Use the workflow update event to recheck known waiting PRs on opt-in. The
worker reads the task's current workflow and PR link before it acts. Ordinary
sync supplies evidence for links Kandev already tracks.

Read the current PR head and Actions runs with the workspace credential. Use
the existing run selector and approval classifier to verify each candidate.
This verifies the exact run ID and attempt for the current fork head and
distinguishes a fork approval hold from other Actions wait states.

Use GitHub's PR association when present. For the empty association shape,
require exact base repository, fork identity, head branch, and SHA. Confirm
that a complete PR listing for the fork branch maps the run to one PR in the
base repository. A partial listing or a second possible match requires manual
approval. The head, link, policy, repository scope, and credential must still
match at submission. The API binds the mutation to a run ID. Its
request has no PR-head or run-attempt precondition, so a concurrent provider
change can race the final read. Kandev never substitutes a different run ID.
[GitHub workflow runs REST API](https://docs.github.com/en/rest/actions/workflow-runs#approve-a-workflow-run-for-a-fork-pull-request)

Add GitHub.com's public-fork approval request to `GHClient` and `TokenClient`.
Use the workspace automation credential and the existing repository scope and
host checks. GitHub enforces write access on the base repository. App
installations need `actions: write`.

Use one durable claim per workspace, base repository, and GitHub run attempt.
This prevents duplicate requests across tasks and restarts. A failure that
proves the request never left Kandev (local admission, or a client that could
not start) releases the claim so a later eligible sync can retry. A request
that may have reached GitHub keeps its claim and is not repeated. A missing
permission or ambiguous ownership is detected before the claim and can be
retried after the connection or evidence changes. In every case, manual
approval remains available in GitHub. Use the existing PR automation feedback
to show a short error beside the run link while GitHub still reports the same
hold. The PR automation feedback keeps one approval-error slot per PR; the
most recent failed run attempt owns it while that run remains in attention.
After success, invalidate the Actions cache and let normal PR sync show the
actual CI status.

## PR disclosure

Reuse `PRCIPopover`, `PRCIAutomationControls`, and the shared `Collapsible`
primitive. Keep the PR header, checks, review, comments, mergeability, and
`PRWorkflowAttentionNotice` ahead of the Automation row. Keep blocked CI
approval and its GitHub link in the notice. In the collapsed row use **None
enabled**, a localized enabled count, or **Needs attention** for automation
errors. During option loading, use the busy state until the count is known.
Count the five existing switches and the effective fork CI policy.

Expand in place to show the workflow policy, existing CI switches, and review
follow-up controls. Put the PR scope, help, and prompt edit affordances inside
the disclosure. Use a single disclosure for the section and a heading for
review follow-up. Keep the existing selected-PR data and actions. Open the
section by keyboard or pointer. Closing the popover or changing the selected
PR resets the section to collapsed.

On a phone, tap the PR chip to open the existing `PRStatusChipDrawer`. The
same disclosure uses one touch target and expands within the drawer's single
scroll body. Keep its header, dynamic viewport limit, and safe-area clearance.
Use the drawer and touch hit areas for the phone layout and coarse pointers.
The trigger and row actions have at least 44 px of hit area in those layouts.
Desktop keeps its compact controls. Dismissal returns focus to the opener.
Localize all new status and help copy through the existing catalogs.

## Related decisions

- [Scope fork CI approval to Kandev workflows](../../../decisions/2026-12-03-scope-fork-ci-approval-to-kandev-workflows.md)
- [Bind GitHub auto-merge attempts to the reviewed head](../../../decisions/2026-08-28-bind-github-auto-merge-attempts-to-reviewed-head.md)
