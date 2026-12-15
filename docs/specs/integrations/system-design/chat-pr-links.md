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

In user-message-body.tsx and agent-message-content.tsx, use the same parsed
Markdown link destinations as the visible message, including autolinks.
Collect only prose links. Skip hidden content, code and tool records.
Validate HTTPS github.com with no credentials or custom port and path
/owner/repo/pull/positive-safe-integer with optional suffix, query or fragment.
Share parseGitHubPullRequestURL logic without expanding manual link acceptance.
Normalize owner and repository case for equality. Keep inline links intact.
Render an ordered group below the message with stable keys across stream updates.
Recompute from loaded text on replay, without another persisted message type.

Join against viewer-authorized task PR data by full identity. Use existing
workspace-scoped provider lookup only for visible, authorized, known repositories,
deduplicated per workspace and identity. Never fetch arbitrary destinations.
Discard stale responses on task or access changes. On unavailable data show the
canonical link alone. Each localized card is a single accessible external anchor
with wrapping text and textual status alongside existing GitHub indicators.

### Card status colors

For AC-INTEGRATIONS-CHAT-PR-001.3, pass the matching TaskPR through
getPRStatusColor in pr-task-icon.tsx during taskPRMetadata projection.
Carry that class to PRStatusGlyph.colorClassName in ChatPrCard. Resolve
merged and closed from the effective state first, including provider fallback,
using CHANGE_REQUEST_STATUS_COLORS.merged and .danger for icon and badge
accent. Keep other provider-only states neutral. Preserve the existing CI
corner. Derive presentation on render so scope changes clear old colors.

For AC-INTEGRATIONS-CHAT-PR-001.4, use the same checksState as checksLabelKey
for a small color accent beside the checks label. Use warning for pending,
passing for success and danger for failure. Keep unstable text neutral.
Use subtle terminal badge backgrounds with readable foreground text. Keep
accents decorative, retain localized text and wrapping, and leave inline
links unchanged. No new reads, stored state or association changes.

## Registration

Extend manage_task_change_request_kandev with a distinct link-only input
(operation=link, association_mode=observation, url). Bind to the calling task.
Reject mixed identity fields and user-supplied execution identity. Preserve
[explicit management](task-change-link-mcp.md) and its attachment validation.
Update that contract alongside implementation to describe the alternative input.
Resolve the URL server-side to the existing provider, repository_id and number.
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
