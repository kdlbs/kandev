---
status: active
system: integrations
created: 2026-12-02
owners:
  - kandev
---

# Linked PR attention in Inbox

## Overview

Operators need to find linked GitHub pull requests waiting on human review, merge, or unresolved blockers after an agent stops working. Needs you shall expose that work alongside agent questions. The integration system owns this capability because provider observations determine its membership and failure semantics; the existing UI system continues to own clarification interactions.

The maintainer's [direction on issue #5652](https://github.com/kdlbs/kandev/issues/5652#issuecomment-7347956397) supersedes the issue's initial proposal for a separate PR tab, workflow-event eligibility, and mandatory closed-PR disposition. The original screenshots are superseded. Implementation and local evidence are tracked in the linked work orders; no deployment is implied.

## Terms

- **Actionable PR:** An attached, open, non-draft GitHub PR on a non-archived, non-ephemeral task with no starting or running agent session, with applicable evidence of a human action defined below.
- **Applicable observation:** Evidence observed for the current PR identity and head; review-policy and mergeability evidence also belongs to its observed base branch and base commit. A provider failure can make it stale without changing its meaning. A changed head invalidates the old head's evidence.
- **Incomplete section:** A section whose relevant data is unavailable, unknown, or only partially enumerated. Incompleteness is distinct from confirmed absence.
- **Attention count:** The number of Needs you rows that [Inbox triage](../../ui/requirements/inbox-triage.md) defines. A task with a question and actionable PRs contributes one item for each. Multiple actionable PRs on one task contribute one PR-task item.

### REQ-INTEGRATIONS-INBOX-PR-ATTENTION-001: Discover human PR work in Needs you

- **AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.1:** With the existing Inbox feature enabled, Needs you shall list tasks with actionable pull requests in the place [Inbox triage](../../ui/requirements/inbox-triage.md) defines. There shall be no PR tab. History and clarification answering shall remain intact.
- **AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.2:** PR eligibility shall derive from current task activity, attached PR lifecycle, and applicable provider observations. It shall require no workflow name, step type, `on_pr_merged` action, or remembered eligibility state. Reading a task or approving an unmerged PR shall not by itself clear its remaining action.
- **AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.3:** A task shall be excluded while any of its agent sessions is STARTING or RUNNING, and shall become eligible again when that ceases if other conditions remain. Waiting, idle, completed, failed, or cancelled sessions shall not exclude a task solely by their state. Tasks with no sessions may qualify.
- **AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.4:** The section shall distinguish requested/required review, requested changes, unresolved review threads, failed checks, merge conflicts, provider workflow approval, and awaiting manual merge. Independent reasons shall remain visible together. Merely enabling auto-fix shall not prove a repair is running.
- **AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.5:** Draft, CI-pending-only, queued-for-merge-only, and automatic-merge-pending-only PRs shall not contribute attention. These waiting conditions shall not hide a separately established human blocker such as a required approval or actionable queue-removal reason. Awaiting manual merge shall require positively observed readiness and absence of an active automatic merge/queue path; missing policy or check evidence shall not imply readiness.
- **AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.6:** Confirmed closure or merge, explicit unlinking, task archival, and task deletion shall remove the corresponding PR attention. A task row shall remain while any sibling PR is actionable. Closing shall preserve task-PR links and history and shall neither mark delivery successful nor introduce acknowledgement. Existing workflow merge/close rules shall remain unchanged.
- **AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.7:** A row shall show task title, task navigation, and each actionable PR's repository/number, provider link, reasons, and stale qualification. Order tasks by task ID ascending and PRs by host/owner/repository/number; status refreshes shall not reorder an otherwise identical set. A large task may continue across bounded pages, but shall remain one displayed task row and contribute only once to the count; incomplete PR groups shall be labeled.
- **AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.8:** The Needs you tab and desktop/mobile Inbox navigation shall use the attention count before Inbox is opened. A capped or partly enumerated list shall disclose that bound. Counts shall carry no warning marker. Zero known items with an unavailable source or unknown status shall not render All caught up.
- **AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.9:** Provider refresh failure shall retain applicable last-known observations with stale disclosure. Fresh negative evidence shall clear the corresponding reason. New-head unknown evidence shall retain earlier human-action context as stale, explicitly identified by its earlier commit, without implying current-head readiness. Changed-base evidence remains subject to applicability checks. An eligible open PR with insufficient evidence shall produce no invented action reason, and shall prevent an empty-Inbox claim.
- **AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.10:** A failed local PR-section read shall enter an explicit unavailable state and clear its displayed rows and count together, without clearing questions. A failed question read shall leave PR work usable. Neither failure shall appear as a successful empty section. Recovery shall remove only the recovered error.
- **AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.11:** When open linked GitHub pull requests exist and configuration or credentials are missing, show a quiet inline connection notice with a relevant settings link; workspaces without GitHub configuration and without open linked GitHub pull requests shall remain complete and quiet. A missing personal GitHub identity shall be reported only when the selected read credential path actually requires it; a working workspace connection shall remain usable without personal GitHub authentication.
- **AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.12:** An authorization problem, a rate limit, a failed Inbox read, or status that several consecutive refreshes did not update shall show, in the Needs you list only, a compact status marker, a credential-safe category such as rate limited or unavailable, and expandable details. A known future retry deadline shall be displayed and respected by manual and automatic attempts. The marker shall remain until recovery is observed, not merely until a timer expires. One failed refresh, or the normal interval between refreshes, shall show no marker. Retry shall coalesce with existing recovery work.
- **AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.13:** Users shall be able to hide the expanded connection/failure explanation for the browser-tab session. A small status marker and a way to reopen details shall remain. Hiding shall not change attention membership, counts, polling, or other users' preferences. Authentication/workspace changes shall isolate the preference; storage failure shall degrade to mount-local hiding. No permanent suppression or popup is required.
- **AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.14:** All reads and retry requests shall enforce workspace visibility and provider repository scope. Access loss shall clear inaccessible rows and fence late results. Source failures shall not reveal credential material or inaccessible repository identities.
- **AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.15:** Reloads, server restarts, reconnects, PR/task events, and workspace/auth changes shall converge to the same derived set. URL-linked PRs shall receive the evidence needed for classification without recreating intentionally retired watches or introducing another polling scheduler. In-flight reads from an obsolete scope shall not update the current view.
- **AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.16:** Desktop and phone shall expose the same reasons and actions with localized copy, keyboard-accessible details/retry/hide controls, visible focus, and status conveyed by text as well as color. Phone notices/actions shall wrap without horizontal clipping.

## Exclusions

GitLab and other providers; new GitHub review, merge, or closure actions; a comprehensive branch-rules engine; workflow changes; permanent notification preferences; background model calls; new runtime flags; persistent Inbox membership or acknowledgement (snooze and Ask agent to fix belong to [Inbox triage](../../ui/requirements/inbox-triage.md)); an all-open-PR dashboard.

## Implementation plans

- [Inbox PR attention](../../../plans/inbox-pr-attention/plan.md)
