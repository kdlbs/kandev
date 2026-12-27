---
status: active
system: integrations
created: 2026-09-10
owners:
  - kandev
---

# GitHub Workflow Attention Requirements

## Overview

Users need to distinguish workflows that require approval from tests that failed.
The integration system owns this provider state and its task presentation.
The shared [task summary](../../ui/requirements/pr-task-status-summary.md) owns disclosure layout and interaction.

The November 11 amendment reconciles requirement 003 with the implemented [corner-badge fix](../../../plans/pr-conflict-corner-badge/plan.md).
Existing provider collection, caching, and approval eligibility remain implemented. Only badge presentation changes.

## Requirements

### REQ-INTEGRATIONS-GITHUB-WORKFLOW-ATTENTION-001: Workflow attention

**Intent:** Show why CI cannot proceed, including workflows with no check results.

#### Acceptance criteria

- **AC-INTEGRATIONS-GITHUB-WORKFLOW-ATTENTION-001.1:** When a current-head workflow requires maintainer approval, Kandev shall show that reason even when no checks exist.
- **AC-INTEGRATIONS-GITHUB-WORKFLOW-ATTENTION-001.2:** Approval-only workflows shall not count as failed, passed, or running checks. They shall not trigger CI repair rounds or enable automatic merging.
- **AC-INTEGRATIONS-GITHUB-WORKFLOW-ATTENTION-001.3:** Desktop task summaries and the existing phone PR drawer shall show the same localized reason. Detailed surfaces shall link to GitHub.
- **AC-INTEGRATIONS-GITHUB-WORKFLOW-ATTENTION-001.4:** When approval and failed checks coexist, Kandev shall show both. Each linked PR shall retain its own status.
- **AC-INTEGRATIONS-GITHUB-WORKFLOW-ATTENTION-001.5:** After approval, cancellation, rerun, or a head change, the next successful provider refresh shall reconcile the reason. Explicit refresh shall bypass cached Actions observations. Reloads shall retain the latest stored observation.
- **AC-INTEGRATIONS-GITHUB-WORKFLOW-ATTENTION-001.6:** Missing checks or unstable mergeability alone shall not imply approval. Unavailable provider evidence shall remain distinct from an observed absence of approval gates.
- **AC-INTEGRATIONS-GITHUB-WORKFLOW-ATTENTION-001.7:** When GitHub requires an action but the reason is ambiguous, Kandev shall show "Workflow needs attention" instead of an approval claim.
- **AC-INTEGRATIONS-GITHUB-WORKFLOW-ATTENTION-001.8:** An approval reason shall replace unexplained "unstable" copy in the affected summary. Independent conflicts, reviews, queue state, and actual failures shall remain visible.
- **AC-INTEGRATIONS-GITHUB-WORKFLOW-ATTENTION-001.9:** Automatic monitoring shall refresh workflow attention for every open known PR on the same one-minute cadence as its check status, including when many monitored PRs share one GitHub principal. When local admission defers that refresh, the attempt shall resume at its retry boundary without waiting for the next minute. Until it completes, the stored observation shall remain unchanged and shall not be marked stale.
- **AC-INTEGRATIONS-GITHUB-WORKFLOW-ATTENTION-001.10:** When the job evidence that classifies an action-required workflow is unavailable, Kandev shall treat the observation as unavailable. It shall neither claim approval nor claim generic workflow attention from that missing evidence.
- **AC-INTEGRATIONS-GITHUB-WORKFLOW-ATTENTION-001.11:** When a verified approval hold is followed by incomplete association data for the same open PR, head and run on its first attempt, a previously unreported attempt number shall not cause the lock or explanation to change. A different run, a later attempt or a definitive result shall use its own evidence.
- **AC-INTEGRATIONS-GITHUB-WORKFLOW-ATTENTION-001.12:** When successful checks coexist with a workflow approval hold, desktop and phone details shall explain that approval lets the named workflow run. They shall show the check outcome separately and shall make no claim that the workflow is required or optional for merging without provider evidence.

### REQ-INTEGRATIONS-GITHUB-WORKFLOW-ATTENTION-002: Bounded Actions caching

- **AC-INTEGRATIONS-GITHUB-WORKFLOW-ATTENTION-002.1:** Equivalent Actions reads shall share cached results and concurrent fetches within one credential scope, repository, and head SHA. Different credentials shall never share results.
- **AC-INTEGRATIONS-GITHUB-WORKFLOW-ATTENTION-002.2:** Background observations shall expire after 30 seconds for empty, pending, running, or attention-required results. Nonempty completed results without attention requirements shall expire after 5 minutes, including success and failure.
- **AC-INTEGRATIONS-GITHUB-WORKFLOW-ATTENTION-002.3:** A head change, credential change, or explicit refresh shall prevent reuse of the affected stale observation. Same-SHA reruns shall become visible after expiry and the next successful poll.
- **AC-INTEGRATIONS-GITHUB-WORKFLOW-ATTENTION-002.4:** Provider errors shall not become cached absence. Cached observations shall not become merge eligibility evidence. Classification shall remain specific to each PR, including fork identity.

### REQ-INTEGRATIONS-GITHUB-WORKFLOW-ATTENTION-003: Task approval badge

**Intent:** Identify a workflow approval gate directly from a task's PR status icon.

**User story:** As a maintainer, I want an approval badge so I can find workflows that need my action.

#### Acceptance criteria

- **AC-INTEGRATIONS-GITHUB-WORKFLOW-ATTENTION-003.1:** When eligible approval wins the shared badge priority, the task icon shall show an amber padlock before disclosure. [GitHub PR CI bubble](github-pr-ci-bubble.md) defines that priority.
- **AC-INTEGRATIONS-GITHUB-WORKFLOW-ATTENTION-003.2:** The approval badge shall appear at upper right when idle or below the spinner during activity without changing the PR icon's status color. It shall use amber `#D97706` in light mode and `#FBBF24` in dark mode, with a background halo. Existing automation dots shall remain visible clear of both status markers.
- **AC-INTEGRATIONS-GITHUB-WORKFLOW-ATTENTION-003.3:** When conflicts and approval coexist, the red conflict triangle shall occupy the shared symbol position and hide the approval lock. The accessible name and status disclosure shall identify both conditions.
- **AC-INTEGRATIONS-GITHUB-WORKFLOW-ATTENTION-003.4:** Without prior eligible approval evidence, missing checks, pending checks, unavailable evidence, and ambiguous action-required evidence shall not produce the approval badge. The badge shall disappear after an authoritative observation clears approval, a head change, PR closure, PR merge, or unlinking.
- **AC-INTEGRATIONS-GITHUB-WORKFLOW-ATTENTION-003.5:** A failed refresh shall retain a last-known approval badge only for the same open PR head. The detailed disclosure shall retain the existing stale-evidence explanation.
- **AC-INTEGRATIONS-GITHUB-WORKFLOW-ATTENTION-003.6:** Approval on any open linked PR shall contribute to the shared badge priority. A conflict on any open sibling shall take visual priority. Details shall attribute each condition to its PR, and terminal siblings shall contribute neither condition.
- **AC-INTEGRATIONS-GITHUB-WORKFLOW-ATTENTION-003.7:** Compact task rows, hydrated task rows, and rows restored after reload shall agree on approval visibility. Rendering a badge shall not add provider reads or session subscriptions.
- **AC-INTEGRATIONS-GITHUB-WORKFLOW-ATTENTION-003.8:** The existing desktop hover/focus disclosure and phone tap disclosure shall explain approval with localized text. The icon's accessible name shall include the approval reason. Touch users shall reach the explanation through the existing PR drawer without hover, task navigation, or layout overflow caused by the badge.
- **AC-INTEGRATIONS-GITHUB-WORKFLOW-ATTENTION-003.9:** For the same current observation, the compact sidebar, hydrated row and top bar shall agree on the PR color and corner marker before and after reload. For a clean open non-draft PR with passed checks, one requested review and a confirmed workflow hold, all shall show yellow with a lock. Generic workflow attention shall show yellow with a warning triangle. Clearing the hold with only the review outstanding shall restore blue with no corner marker. Higher priority lifecycle, queue, draft, conflict and failure states retain their existing priority.

## Out of scope

- Approving, rerunning, cancelling, or merging GitHub workflows or pull requests.
- Changing repository policy, credentials, or permissions automatically.
- Deployment environment approvals and provider-neutral automation redesign.
- Reclassifying existing third-party check conclusions without workflow evidence.

## Implementation plans

- [Workflow attention](../../../plans/github-workflow-attention/plan.md)

- [Polling efficiency](../../../plans/watch-task-cleanup/plan.md)
- [Task approval badge](../../../plans/github-workflow-approval-badge/plan.md)

- [Preserve PR details after approval clears](../../../plans/pr-task-disclosure-negative-projection/plan.md).
- [Workflow approval freshness](../../../plans/github-workflow-approval-freshness/plan.md)
- [GitHub PR CI bubble](../../../plans/github-pr-ci-bubble/plan.md)
- [Restore the PR conflict corner badge](../../../plans/pr-conflict-corner-badge/plan.md)
- [Consistent GitHub PR status and combined badges](../../../plans/github-pr-indicator-parity/plan.md)
