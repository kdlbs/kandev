---
status: current
system: ui
requirements:
  - REQ-UI-COMPACT-ACTIVITY-001
  - REQ-UI-COMPACT-ACTIVITY-002
  - REQ-UI-COMPACT-ACTIVITY-003
  - REQ-UI-COMPACT-ACTIVITY-004
  - REQ-UI-COMPACT-ACTIVITY-005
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
| REQ-UI-COMPACT-ACTIVITY-003 | [Execution identity](#execution-identity), [Live header](#live-header), [Outcomes](#outcomes) |
| REQ-UI-COMPACT-ACTIVITY-004 | [Activity presentation](#activity-presentation) |
| REQ-UI-COMPACT-ACTIVITY-005 | [Completed turns](#completed-turns) |

## Rows

In apps/web/hooks/use-processed-messages.ts extend groupActivityMessages for the native chat path. Start a TurnGroup on the first ordinary call, key by first message ID as today and append only within the same known turn. Keep lone Thinking native. Retain interleaved Thinking in history as a possible live preview without counting it. Keep leading standalone Thinking stable. Flush on prose, user input, visible interactive items, turn changes and independent work. Never merge across an unknown turn. Give unidentified single tools a compact standalone disclosure. Keep original IDs available for search, unread, pagination, links and navigation. Leave upstream filtering and coordinator projections intact.

| Evidence | Projection |
| --- | --- |
| Ordinary tool metadata | One contribution per distinct operation, updates replace existing content. Derive action from normalized kind and safe basename, known tool label or localized generic fallback. |
| normalized.shell_exec.background true | Independent row keyed by launch message. Show launched when only launch is confirmed. Use explicit job evidence for job status. |
| normalized.kind subagent_task | Keep top level and chronological. Reuse isSubagentEffectivelyActive, childrenByParentToolCallId and existing result, metrics and lifecycle presentation. Child tools stay nested. |
| No explicit async marker or parent | Do not infer identity or completion from elapsed time, simultaneous requests or titles. Keep unassociated visible calls accessible. |

In TurnGroupMessage select the last still-running call by transcript order. Between calls apply the live header rules below. After the run closes use reliable counts by action and elapsed time if known, else a pluralized tool count. Keep cancellations visible in the header and prior failures inspectable in the expanded group. Never restart a settled spinner on replay. A stale nonterminal ordinary call after interruption gets a neutral stopped or unavailable status. Preserve [subagent observability](../requirements/subagent-observability.md) including the collapsed result line. Observe the [background lifecycle limitation](../../../decisions/2026-11-01-claude-async-task-lifecycle-capability.md).

## Execution identity

Trace a sanitized ACP v2 replay through bindTerminal and projectTerminal in apps/backend/internal/agentctl/server/adapter/transport/acpv2/tools.go. Compare the source tool, terminal, normalized events and saved messages. Distinguish provider-only orchestration from emitted visible messages. A missing wire capture cannot prove a dropped event. Cover exposed events in the replay and keep provider-private content out of previews and fixtures.

Use explicit one-to-one linkage when present. For stored Codex v2 history, validate the bridge mapping before using the observed paired IDs (same encoded session prefix, terminal:exec-<id> and exec-<id>). Require the same session, turn, foreground run, parent, exact execution ID and matching shell command. Never use timing, command text alone or arbitrary prefix stripping. If the mapping cannot be established or identities conflict, retain both records and report the gap. Exclude background and multi-terminal work. Do not rewrite history or collapse distinct tool IDs at the transport, where terminal lifecycle updates still matter.

In chat-activity.ts build a run-local index in one pass, then project counts and inspection entries from the same ordered operations. Keep original message membership for navigation, search and disclosure. Anchor to the first seen member and resolve both IDs to the same entry. Keep the tool's title and the actual output owner's ID for lazy fetch. Retain access to both sets of details if they differ. Reconcile replacements by ID before pairing. Terminal exit evidence survives an empty tool success. Preserve a reported error or nonzero final exit and distinguish cancellation from an ordinary error. Do not settle a still-live tool from terminal launch alone.

## Live header

Derive the current action from visible transcript order and active turn identity. In message-list-native.tsx and message-list-shared.tsx separate the last group from the item at the conversation tail. Scope fallback to that tail. The streaming prose ID excludes Thinking. Do not use it to identify reasoning or infer activity from elapsed time.

| Evidence in order of precedence | Presentation |
| --- | --- |
| Closed or interrupted turn | Settled count and known duration or stopped status. No motion. |
| Pending user input | Keep the existing actionable prompt and waiting state. |
| Running or pending foreground tool | Latest live call by original order, fixed GridSpinner, localized action and safe detail. Its group owns the live status and elapsed time even when newer prose follows. Keep independent jobs separate. |
| Active tail group ending in Thinking | GridSpinner and Thinking with the existing ThinkingMessage plain first meaningful line. Empty preview uses the label alone. Update chunks in place. |
| Active tail group with no current action | Keep the count and GridSpinner and show Working. No invented tool or reasoning. |
| Active turn with no running foreground group and a non-group tail | Show Working once in AgentStatus. |

Preserve leading standalone Thinking. Use the existing tool label helpers for file basenames, search, plan and generic tools. For shell use the safe activity presentation below, falling back to the program or generic command label. Avoid shell bodies, output and raw arguments. Place the live grid between count and action and the turn's elapsed time after it.

For AC-UI-COMPACT-ACTIVITY-004.6 lay out `TurnGroupHeader` as a flex row holding a shrinkable disclosure button followed by the fixed-width timer. Keep the timer outside the button so assistive technology still exposes it. Stretch the button's hit area over the row with a pseudo-element and let pointer events pass through the timer.

In message-list-native.tsx decide once per render which row owns the live status. When a foreground group in the active turn has a running operation, the latest such group owns status and time even if newer prose follows it. Otherwise, the tail foreground group owns status between actions. If neither condition applies, AgentStatus owns it. Pass one owner decision to the transcript and footer so a running group never creates a duplicate Working row. Keep ownership within a group while its operations transition; hand off after it settles or the transcript tail changes. This applies equally to local and projected groups.

Both owners use the same timer hook, seeded from the active turn's start, so a handover keeps the elapsed time. Keep the disclosure button's accessible name stable, announce status changes through a separate polite status region, and expose elapsed time as a timer with live announcements off so every-second ticks do not interrupt the reader. For streaming Thinking, announce the stable Working status rather than repeating changing summary text. Hide the decorative spinner from assistive technology. Waiting, background, error and settled states keep their existing AgentStatus presentation, and independent jobs never own the live status.

Keep ContextCompactionMessage outside tool groups. In CompactionHeaderContent and statusIcon center both local icon wrappers with flex alignment so inline grid baseline spacing cannot shift the active indicator. Preserve the existing label and indicator selectors, active-turn guard and metadata layout. Measure the grid box itself against the label, independent of cube animation. Leave shared GridSpinner styling unchanged.

## Outcomes

Keep the operation count and cancellation status in the header. Render failures only in the expanded operation rows, using shared activity status to preserve their outcomes. CommandEntry must render a fixed error icon, localized accessible failure and available exit code outside the truncating title. Surface failed read, search and edit operations too. Split failed or cancelled members out of repeat summaries so a single expansion exposes them. Preserve successful edit checks and keep ordinary successes quiet. Never fetch output to decide status.

Use the existing phone disclosure and single transcript scroll owner. Keep a 44px touch target and reserve cancellation space before truncating detail. Use all supported i18next locales, stable button names, accessible descriptions and a single status announcement on meaningful changes. Use static status cues under reduced motion. Apply the inspection and recovery rules below to paired entries and label changes.

## Inspection

Render compact chronological summaries in TurnGroupContent. Keep compactTurnGroupMessages lossless for repeats. Reveal existing MessageRenderer content on explicit operation selection and avoid a second redundant command toggle. Preserve the separate ShellOutputDisclosure and [lazy fetch contract](../../../decisions/0042-project-shell-output-and-fetch-on-demand.md), including retry, abort on ancestor close and stale-response guards. Suppress running defaults only inside compact activity. The status reset in useExpandState must not erase manual choices there.

Use list-local disclosure state keyed by session and original message identity, including nested controls. Preserve surviving choices across same-session replacements. On prepend merging a partial run transfer the prior choice via its surviving first member, keeping an inspected child open. On split retain the open owner containing that child. Clear removed entries and reset on session replacement or reload. Reuse the current permission map and handler, project each pending request once outside collapsible ancestors by tool ID, suppress its duplicate inside and retain unavailable feedback. Keep clarification controls on their existing independent path. Resolve into history without taking focus from a reader.

Reuse disclosure buttons and GridSpinner. Use regular muted labels, monospace detail and one count per group. Keep counts and status fixed, truncate only descriptive text, expose the full accessible label and state. No hover dependency. Keep focus on the activated button, returning to the nearest surviving disclosure if a focused child disappears. Localize with i18next across supported locales. Use the existing TaskLayout phone Chat and full-height Quick Chat composer and safe areas. Expand inline for conversational continuity. One transcript scroll root, with bounded output scrolling inside it. Use compact desktop controls and at least 44px phone/coarse targets, including at narrow fine-pointer widths.

## Scroll ownership

Extend the [native transcript coordinator](transcript-auto-scroll.md) in apps/web/components/task/chat. No independent scrollIntoView calls from tools.

1. For passive updates leave enabled latest following to message-list-native-scroll.ts, useFollowIntent and existing resize and motion paths. Maintain stable row height for title changes. Keep normal append commits free of synchronous layout reads. Include footer and composer geometry in settlement. Never mark a reader as following because an update falls within the near-bottom threshold.
2. On explicit closed-to-open activation of a foreground group, pass its identity and reveal intent from useActivityDisclosure through TranscriptInspectionContext to the native scroll owner. Pause any competing follow motion. After layout measure the expanded group bottom against the visible transcript bottom excluding any overlap from the composer, keyboard and safe area. Avoid subtracting already excluded space. Apply only positive overflow to scrollTop, clamped to range. Skip competing header correction for this activation and rebase the reading anchor after the write. A group that fits stays fully visible. A tall group ends at its last entry. Keep keyboard focus on the disclosure without a second focus scroll. Consume the intent once, even with automatic following disabled. Do not retry on later tools, output loads or restored disclosure state. Cancel on reader input, collapse, navigation, session or root replacement. Reconcile follow from the resulting gap and saved preference. Never target the document or unrelated newer messages.
3. On collapse or nested disclosure, before changing layout, invoke TranscriptInspectionContext as ThinkingMessage does. Wire all levels including repeated summaries and output. Capture the activated button offset relative to the visible root. Cancel pending motion, resize catch-up and stale wheel intent, suppress native overflow anchoring and use the existing inspection pause. Keep this independent of animation mode. A link, selection or permission action is not a toggle.
4. For these anchored toggles, before paint apply only the residual offset delta to the current scrollTop, clamped to the new range. Mark it as an internal correction. Reconcile releaseAtBottom even without a scroll event. If output is loading, keep the inspection anchor through the first deferred body layout so an initially tiny placeholder cannot trigger premature follow. Release on error, close or settlement according to the actual bottom gap. A newer reader gesture or explicit jump invalidates pending correction immediately.
5. While reading, extend TranscriptReadingAnchorBoundary beyond its preparation-only guard for activity structure changes. Prefer the activated header, then the first surviving visible child or message with stable identity. A tall parent's top cannot represent a child inside it. Use captureVisibleReadingAnchor and measureReadingAnchorCorrection with nested identity support. For descendant-only async reflow retain the last stable offset while paused and reconcile in the existing resize path before paint. Rebase after real scroll or viewport changes. Do not recorrect the same delta twice. Missing anchor falls back to the nearest surviving visible sibling, then clamped offset. Disabled follow keeps its frozen offset for ordinary appends, including at bottom. Preserve the disabled policy after inspection.
6. Keep nested gesture classification in chat-scroll-motion.ts. Only outer movement changes reader intent. On genuine return to bottom or Jump to latest release inspection. Respect the current toggle on the next append. Never persist an inspection pause as a preference.

## Recovery

Recheck session, root, visibility, navigation ownership and reader generation before every deferred correction. Skip hidden or detached geometry. Cancel stale work on replacement. Initial placement, unread targeting, explicit navigation and existing layout or prepend restoration each retain their own placement authority. Resolve a hidden message ID to its owning header before placement. Do not fetch hidden output. Let prepend restore once against the remapped anchor. A removed target cannot authorize a jump to latest. Restore measurable cached history then reconcile refresh only if still eligible, including failed refresh and reconnect. Resume a hidden follower at latest and a hidden reader at their own position. Preserve existing per-session disabled storage. No new timers, transcript logging or persistence.

## Activity presentation

In `TurnGroupMessage` derive the header from the same ordered operations as inspection. Keep `useActivityDisclosure` in charge of opening a group. No stream event, timer, status or command text may open it or change its identity. Reserve the count and status width. Use one localized action and a shrinkable single-line monospace detail, ellipsized independently. Use the existing GridSpinner in the live slot, never a second timer or output preview. Between calls follow the live header ownership rules. Move to a settled summary on a boundary or settlement.

In `activity-label.ts` keep existing string consumers working. For foreground rows use a normalized file basename, short displayable code search query or command description. Show a short recognizable invocation such as `pnpm run typecheck` when its words are safe to display. For opaque commands, assignments, secrets, scripts, multiline or uncertain input use the existing program or generic fallback. Never copy raw arguments into titles or accessible names. Keep specialized content in its existing disclosure.

Count projected operations before repeat compression. Use localized plurals for homogeneous reads, edits, commands and searches, and a generic tool count for unknown or mixed groups. Avoid repeating a numeric badge alongside a counted label. Preserve background jobs, permission controls and cancellation cues. Use the existing FileIcon with path and basename for expanded reads. Keep links and file actions separately focusable. Show one muted command title and optional distinct compact preview. Reuse existing command, diff and output bodies.

Use one fixed icon slot in TurnGroupHeader, CommandEntry and the relevant ExpandableRow paths. Crossfade semantic icon and chevron on row hover or focus-visible, keep the expanded chevron visible and preserve running and error status independently. Use a persistent disclosure cue on touch, a 44px target and no motion with reduced motion. Do not change unrelated consumers. Use existing Thinking content and reliable timing only. Localize new labels in chat across all shipped locales.

For AC-UI-COMPACT-ACTIVITY-004.4 let the centered flex layout of `TurnGroupHeader` position the fixed `ActivityIcon` slot without a vertical transform. Keep the shared icon transitions, touch chevron and nested command layout unchanged.

For AC-UI-COMPACT-ACTIVITY-004.5 keep the existing summary branch in `useActivityPresentation`. In `durationSuffix` retain `parseTurnTimestamp`, the first creation and last update bounds, nearest-second rounding and positive interval guard. Format the resulting seconds with `formatPromptDuration` from `apps/web/lib/turn-duration.ts`, passing the existing task duration units for hours, minutes and seconds from the translation hook. Keep the separator inside the valid suffix. Recompute on message replacement. This applies consistently to settled mixed and single-kind groups without changing turn timing.

## Completed turns

At the shared native transcript rendering boundary derive eligible spans from the existing ordered items and per-session turn records. Keep original message IDs, ordering and per-item rendering. Scope disclosure ownership by session and turn through ActivityDisclosures. Use the confirmed final assistant ID when present. Otherwise require a complete, settled successful turn with a unique trailing ordinary assistant response after work. When terminal evidence, identity or history boundaries are uncertain, leave items visible. Never classify by prose text, inactivity or elapsed time. Leave change cards and response metadata attached to the original reply.

For an eligible span insert one toggle before its intermediate items. Suppress only the enclosed items when closed. Keep the final reply and prompt in their original render paths. Reuse messageTurnDurationSeconds and formatPromptDuration as in MessageActions. Do not duplicate a standalone duration beneath that reply. Preserve prompt hover metadata. Retain the existing layout for direct answers and turns with a failure, cancellation, pending interaction, independent active job, interleaved user content or a rich result that would be hidden.

Activate default folding only when no manually opened child, focus, selection or paused reading target would be lost. Explicit user choices win on subsequent reconciliation. Keep child keys and disclosure state when reopening. Resolve hidden search, unread and deep-link targets to the owning turn before revealing nested rows. Integrate with existing inspection anchors and scroll ownership. Clamp only when necessary. Reuse duration formatting and session-local state on refresh without writing new preferences. Verify with late completion, partial history, replay and session switches.
