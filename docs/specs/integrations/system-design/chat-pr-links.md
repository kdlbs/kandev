---
status: current
system: integrations
requirements:
  - REQ-INTEGRATIONS-CHAT-PR-001
  - REQ-INTEGRATIONS-CHAT-PR-002
---

# GitHub pull requests in chat

## Purpose and boundaries

Integrations supplies identity and visibility. Chat renders a projection of
message content. Only a deliberate tool invocation can create an observation.
Existing branch detection and manual management keep their own entry points.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| REQ-INTEGRATIONS-CHAT-PR-001 | [Message projection](#message-projection) |
| REQ-INTEGRATIONS-CHAT-PR-002 | [Registration](#registration) |

## Message projection

### Inline placement

For AC-INTEGRATIONS-CHAT-PR-001.1, remove all trailing ChatPrCards mounts
in user-message-body.tsx and agent-message-content.tsx, including raw mode.
Scope the enhancement to visible prose. Compose a shared Markdown anchor
renderer with UserMessageMarkdown's prepared prompt components and the
agent task reference renderer. Delegate unmatched links unchanged. Keep
plan rendering, raw source, tool output and hidden instructions outside the
enhancement. Preserve task chips, message copy and comment selection.

Use parseChatGitHubPullRequestURL on rendered hrefs and the existing prose
allowlist from chat-pr-links.ts. Keep the original validated href including
file paths, query and fragment for navigation. Use normalized owner/repo
and number only for matching. Replace plain URL, #N or PR #N labels with
one chip. Keep descriptive children as a linked prefix in the same control,
followed by the chip. Allow the prefix to wrap. Never nest anchors.

### Metadata and geometry

For AC-INTEGRATIONS-CHAT-PR-001.3, .5 and .6, convert the list in chat-pr-cards.tsx
to a ChatPrProvider around the visible ChatPrMarkdown subtree. Reuse its distinct
targets, task and workspace guards, public host checks and chat-pr-card-lookup.ts
invalidation. Repeated occurrences read one identity through context. Keep
viewer data outside cached Markdown and avoid per-link subscriptions to the
entire task list. No new fetches on hover, persistence or association writes.

The browser does not filter lookups by the workspace repository list. The PR
info endpoint owns access: it enforces the workspace GitHub repository scope
and the viewer's credential, and a refusal settles as a failed lookup. Run at
most six lookups at once and queue the rest. Reuse a successful result for one
minute per viewer scope and workspace, so remounting a message does not repeat
its requests. Do not reuse failures.

Render a nonwrapping inline-flex chip styled like TaskMentionChip immediately
from the URL. Reserve the same PRStatusGlyph slot, including its absolute CI
corner, and tabular number in every state. Keep font, padding, border and
line metrics constant. Derive the color from the PR state and draft flag alone,
for task and provider data alike. Green marks an open, non-draft PR, which is ready
for review. Use muted for drafts and
unavailable data. Leave the CI corner empty. Align the number by its cap height
with the center of the glyph. Never insert titles into the line,
remount on status changes or compensate by scrolling the transcript.

### Details

For AC-INTEGRATIONS-CHAT-PR-001.2, .4 and .5, share one details body between
a portalled Tooltip like AgentTaskReference and a phone or coarse-pointer
bottom Drawer. Desktop keeps an external anchor with noopener noreferrer.
Hover and focus disclose details, Escape dismisses, and Enter follows the
link. Touch uses a button that preserves the chip appearance with a 44px
minimum hit height and a separate external link in the drawer. Restore focus
without scrolling on dismissal. Constrain
long content to the viewport. Name the trigger by repository and number
even before hydration. Keep status text accessible independently of color.

Show identity immediately and only authorized fields as they arrive.
Show taskPrDetailsLoading while an eligible target has no result or title.
A failed lookup settles as empty metadata for this mount and scope, clearing
the loading label. Remounting allows a fresh lookup. Reuse
localized state and checks labels, terminal badges and the decorative
yellow, green and red checks accents for pending, success and failure.
Keep unstable neutral. Update open details in place and clear stale data
on access changes. Localize any new action labels in all supported locales.

## Registration

Extend manage_task_change_request_kandev with a distinct link-only input
(operation=link, association_mode=observation, url). Bind to the calling task.
Reject mixed identity fields and user-supplied execution identity. Preserve
[explicit management](task-change-link-mcp.md) and its attachment validation.
Update that contract alongside implementation to describe the alternative input.
Resolve the URL server-side to the existing provider, repository_id and number.
Several workspace entries can name one GitHub repository, such as a provider
clone and a local checkout. They identify the same PR, so select one. Use the
entry that already holds this task's association for the PR number, whether
active or detached, so a repeated registration never adds a second row and a
tombstone stays suppressed. Otherwise use the first match in task attachment
order, then the oldest match. Every recheck requires the selected entry to
remain a live match.
Check caller access to task and repository in the same workspace before lookup,
verify the returned base repository and number, then recheck before commit.
Require the selected provider host to match the URL host before lookup, and
carry the resolved credential fence through the commit lock so a connection
change cannot save an older client's result. No fallback to a similarly named
checkout. Return a generic unavailable result on denied or unresolved identity
without disclosing private metadata. Resolution failures still return the
task's active link set when it can be read.

In sysprompt.go, when both tools are available, instruct agents to register
confirmed work URLs individually and reconcile get_task_change_requests_kandev
before reporting. Ignore background links. Report incomplete registration
without blocking PR creation or claiming a missing link succeeded.

For AC-INTEGRATIONS-CHAT-PR-002.1 the repository PR and fixup instructions
repeat the observation step when each work URL is confirmed. Compare every
expected URL with the calling task's active links before the final report.
A chat badge or one successful association cannot establish completeness.
This guidance does not infer work from transcript links or authorize backfill.

## Persistence and recovery

Use github_task_prs with a distinct observation source, preserving prior source
values on SQLite and PostgreSQL. Serialize against detach and branch association
at the existing identity key. Check detach tombstones before insert. An existing
active row wins. An independent authorized watch can adopt an observation
through normal discovery, preserving a single row. Publish existing task PR
events after commit. Reload from durable rows on reconnect or lost response.
Reuse exact unlink and suppression. No chat scan or retry worker.

## Security and observability

Project observations in authorized task reads, useTaskPR and PRTopbarButton even
without a checkout. Exclude observations from comparison selection, mutation,
automation fan-out, workflow triggers and watch creation at the service boundary.
Permit read-only status refresh and unlink. Filter revoked access on reads.
Use existing structured tool outcomes for linked, already linked, suppressed and
unavailable results. Log task identity and outcome without raw private URLs.

## Related decisions

- [Shared provider identity and tools](../../../decisions/2026-09-14-provider-neutral-change-request-mcp.md)
