---
status: draft
system: ui
requirements:
  - REQ-UI-COMPACT-ACTIVITY-001
  - REQ-UI-COMPACT-ACTIVITY-002
created: 2026-12-19
owners:
  - kandev
---

# Compact chat activity system design

## Purpose and boundaries

The shared native Task Chat and Quick Chat renderer projects existing session messages. No API, database, event, provider capability or permission changes. Preserve coordinator activity chips, special interactive messages, context compaction and rich output on their own rendering paths.

## Requirement mapping

| Requirement | Design sections |
| --- | --- |
| REQ-UI-COMPACT-ACTIVITY-001 | [Rows](#rows), [Inspection](#inspection) |
| REQ-UI-COMPACT-ACTIVITY-002 | [Scroll ownership](#scroll-ownership), [Recovery](#recovery) |

## Rows

In apps/web/hooks/use-processed-messages.ts extend groupActivityMessages for the native chat path. Start a TurnGroup on the first ordinary call, key by first message ID as today and append only within the same known turn. Keep lone Thinking native. Retain interleaved Thinking in history without sourcing the action or count from it. Keep leading standalone Thinking stable. Flush on prose, user input, visible interactive items, turn changes and independent work. Never merge across an unknown turn. Give unidentified single tools a compact standalone disclosure. Keep original IDs available for search, unread, pagination, links and navigation. Leave upstream filtering and coordinator projections intact.

| Evidence | Projection |
| --- | --- |
| Ordinary tool metadata | One contribution per distinct message, updates replace existing content. Derive action from normalized kind and safe basename, known tool label or localized generic fallback. |
| normalized.shell_exec.background true | Independent row keyed by launch message. Show launched when only launch is confirmed. Use explicit job evidence for job status. |
| normalized.kind subagent_task | Keep top level and chronological. Reuse isSubagentEffectivelyActive, childrenByParentToolCallId and existing result, metrics and lifecycle presentation. Child tools stay nested. |
| No explicit async marker or parent | Do not infer identity or completion from elapsed time, simultaneous requests or titles. Keep unassociated visible calls accessible. |

In TurnGroupMessage select the last still-running call by transcript order. Between calls show the last action without a spinner. After the run closes use reliable counts by action and elapsed time if known, else a pluralized tool count. Keep failure or cancellation visible alongside subsequent activity. Never restart a settled spinner on replay. A stale nonterminal ordinary call after interruption gets a neutral stopped or unavailable status. Preserve [subagent observability](../requirements/subagent-observability.md) including the collapsed result line. Observe the [background lifecycle limitation](../../../decisions/2026-11-01-claude-async-task-lifecycle-capability.md).

## Inspection

Render compact chronological summaries in TurnGroupContent. Keep compactTurnGroupMessages lossless for repeats. Reveal existing MessageRenderer content on explicit operation selection and avoid a second redundant command toggle. Preserve the separate ShellOutputDisclosure and [lazy fetch contract](../../../decisions/0042-project-shell-output-and-fetch-on-demand.md), including retry, abort on ancestor close and stale-response guards. Suppress running defaults only inside compact activity. The status reset in useExpandState must not erase manual choices there.

Use list-local disclosure state keyed by session and original message identity, including nested controls. Preserve surviving choices across same-session replacements. On prepend merging a partial run transfer the prior choice via its surviving first member, keeping an inspected child open. On split retain the open owner containing that child. Clear removed entries and reset on session replacement or reload. Reuse the current permission map and handler, project each pending request once outside collapsible ancestors by tool ID, suppress its duplicate inside and retain unavailable feedback. Keep clarification controls on their existing independent path. Resolve into history without taking focus from a reader.

Reuse disclosure buttons, muted monospace labels, count badge and GridSpinner. Keep counts and status fixed, truncate only descriptive text, expose the full accessible label and state. No hover dependency. Keep focus on the activated button, returning to the nearest surviving disclosure if a focused child disappears. Localize with i18next across supported locales. Use the existing TaskLayout phone Chat and full-height Quick Chat composer and safe areas. Expand inline for conversational continuity. One transcript scroll root, with bounded output scrolling inside it. Use compact desktop controls and at least 44px phone/coarse targets, including at narrow fine-pointer widths.

## Scroll ownership

Extend the [native transcript coordinator](transcript-auto-scroll.md) in apps/web/components/task/chat. No independent scrollIntoView calls from tools.

1. For passive updates leave enabled latest following to message-list-native-scroll.ts, useFollowIntent and existing resize and motion paths. Maintain stable row height for title changes. Keep normal append commits free of synchronous layout reads. Include footer and composer geometry in settlement. Never mark a reader as following because an update falls within the near-bottom threshold.
2. On intentional disclosure, before changing layout, invoke TranscriptInspectionContext as ThinkingMessage does. Wire all levels including repeated summaries and output. Capture the activated button offset relative to the visible root. Cancel pending motion, resize catch-up and stale wheel intent, suppress native overflow anchoring and use the existing inspection pause. Keep this independent of animation mode. A link, selection or permission action is not a toggle.
3. Before paint apply only the residual offset delta to the current scrollTop, clamped to the new range. Mark it as an internal correction. Reconcile releaseAtBottom even without a scroll event. If output is loading, keep the inspection anchor through the first deferred body layout so an initially tiny placeholder cannot trigger premature follow. Release on error, close or settlement according to the actual bottom gap. A newer reader gesture or explicit jump invalidates pending correction immediately.
4. While reading, extend TranscriptReadingAnchorBoundary beyond its preparation-only guard for activity structure changes. Prefer the activated header, then the first surviving visible child or message with stable identity. A tall parent's top cannot represent a child inside it. Use captureVisibleReadingAnchor and measureReadingAnchorCorrection with nested identity support. For descendant-only async reflow retain the last stable offset while paused and reconcile in the existing resize path before paint. Rebase after real scroll or viewport changes. Do not recorrect the same delta twice. Missing anchor falls back to the nearest surviving visible sibling, then clamped offset. Disabled follow keeps its frozen offset for ordinary appends, including at bottom. Preserve the disabled policy after inspection.
5. Keep nested gesture classification in chat-scroll-motion.ts. Only outer movement changes reader intent. On genuine return to bottom or Jump to latest release inspection. Respect the current toggle on the next append. Never persist an inspection pause as a preference.

## Recovery

Recheck session, root, visibility, navigation ownership and reader generation before every deferred correction. Skip hidden or detached geometry. Cancel stale work on replacement. Initial placement, unread targeting, explicit navigation and existing layout or prepend restoration each retain their own placement authority. Resolve a hidden message ID to its owning header before placement. Do not fetch hidden output. Let prepend restore once against the remapped anchor. A removed target cannot authorize a jump to latest. Restore measurable cached history then reconcile refresh only if still eligible, including failed refresh and reconnect. Resume a hidden follower at latest and a hidden reader at their own position. Preserve existing per-session disabled storage. No new timers, transcript logging or persistence.
