---
status: draft
system: ui
requirements:
  - REQ-UI-CONVERSATION-FIRST-001
created: 2026-12-23
owners:
  - kandev
---

# Conversation-first history design

## Purpose and mapping

UI owns the bounded native transcript shared by Task Chat and Quick Chat.
Tasks owns storage and authorization, Agents owns operation semantics and
Platform owns subscription readiness. For `REQ-UI-CONVERSATION-FIRST-001`,
criteria .1-.2 and .10-.11 map to Reads and Inspection, .3 and .6-.8 to
Placement, .4 and .12 to Live reconciliation, .5 and .9 to Inspection, and
.12-.14 to Consumer migration. See [timeline decision](../../../decisions/2026-12-23-conversation-first-history.md).

## Reads

Add opt-in `projection: "timeline_v1"` to WS `message.list`, and the
equivalent query to session HTTP history. Return an explicitly discriminated
window, not fake messages: `{projection, rows, before, has_more, turns,
timeline_coverage, pending_actions, context}`. Rows are chronological projected messages
or `activity_group` summaries. Start with 20 **visible** rows newest first
in selection, reverse once for display. The exclusive before cursor points
to the oldest source boundary; support `around` an original ID with a
containing row and member locator. Reject mixed cursors. Honor prompt #1,
existing prompt ordinals and pinned prompt lookup. `timeline_coverage` gives
one entry per represented turn: turn ID, first/last visible keys, whether
each edge is complete and whether the interval is contiguous. Never populate
raw `turn_coverage.message_ids` from scanned members. Retain raw coverage
only for raw reads. Pending
actions outside the page use the existing authoritative pending state and
deduplicate by ID. Never infer a closed turn from partial coverage.

Use one task service projector for negotiated reads in `message_handlers.go`
and disclosure reads. Within a consistent read use
the repository's normalized time plus ID ordering, scanning backward in
bounded chunks with only classification and summary fields, not full tool
payloads. Carry the unfinished boundary across chunks; stop after the last
complete run and lookahead. Fetch projected visible messages by ID in bulk.
Honor context cancellation and request deadlines; do not publish truncated
counts. A run may require linear server work; benchmark long runs before
activation. No whole-session preload or per-operation queries.

### Visibility before grouping

The server projects persisted messages in this order, matching
`processed-message-filtering.ts`, `chat-activity.ts` and the
[compact activity contract](compact-chat-activity.md):

1. Resolve tool, parent, permission and active clarification scope before
   filtering. Retain pending controls independently of their owner's visibility.
   Apply `filterVisibleMessages` rules for dismissed push errors, startup
   status, child and setup rows, visible types, linked/automatic/resolved
   permissions and active clarification. Deduplicate recovery stamps and boot
   resumes, remove superseded empty-turn notices using **unfiltered** evidence,
   collapse todo snapshots by turn, then correlated and legacy plan snapshots.
2. Resolve cross-chunk facts through batched session/turn-scoped lookups in
   the same snapshot (latest todo with prior deltas, plan neighbors, latest
   resume, tool linkage, output evidence, recovery winner). Carry unfinished
   runs and unresolved neighbors across chunk edges. Never pick a winner from
   a partial chunk, let a hidden row split a run, or expose half a pair.
3. Apply `groupActivityMessages` boundaries, then `describeActivity` pairing,
   distinct operation counting and outcome rules. Test raw fixture to final
   rows, not just prefiltered inputs. Client-only synthetic descriptions,
   preparation and local status rows, Codex policy-warning pairing, transient
   dismissals, translations and disclosure state remain client-side; they
   must not redefine persisted membership or run the raw filter a second time.

Leading thinking stays separate; buffer ambiguous thinking until its preceding
boundary is known. Prose, turn changes, independent jobs, subagents,
compaction, rich output and interactive rows retain their boundaries. Never
combine unknown turns. Preserve todo, failure and permission projections.
Use shared synthetic Go/TS examples at every possible page cut.

Summary fields: stable `turn-group-<first message ID>` scoped to session,
turn ID, last source ID, structural epoch, content revision, distinct
operation count, independent `running`, `failed`, `cancelled` facts,
`fold_eligible`, optional duration, action counts
and bounded safe live preview. No command bodies or growing ID arrays.
Use existing safe labels and localize in the client. If an edit splits or
merges a run, re-resolve the inspected member rather than reusing its index.

For `REQ-UI-COMPACT-ACTIVITY-005`, compute `fold_eligible` only for nonempty
routine groups with all operations complete, no input requests, background
work or protected permission calls. A failed and a cancelled operation set
both facts. In `completed-turns.ts` use this evidence for projected groups
in `routine`, preserving existing successful-turn, final-answer and inspection
guards. Missing evidence means false. Fold only after pages join contiguously
from prompt to final answer with both edges confirmed, never across a gap.

### Member reads

An independent subagent row has `children: {count, status, latest_action,
epoch, revision}` for its direct children, not a serialized child list.
Keep identity, result and metrics; apply the same shape recursively only
to returned child rows. Resolve the authoritative parent tool ID within
the session, never by title. Unresolved or cyclic links cannot hide work.
Add `GET /api/v1/task-sessions/:id/subagents/:message_id/children` alongside
`GET /api/v1/task-sessions/:id/activity-groups/:group_id`. Both accept epoch,
exclusive original-ID cursor or `around` member and at most 50 operations.
Return ordered projected members, both continuation directions, epoch and
revision. A nested `around` returns the ordered ancestor locator path so
only one page per ancestor is needed. Keep paired
IDs together. Validate session access and membership on every request,
including lookup and cursor; return indistinguishable not-found for missing
or foreign objects and conflict only for an incompatible structural epoch.
Derive the epoch from ownership and ordered membership **through the issued
cursor fence** (prefix digest at the page's high-water member); validate
that same prefix on continuation. Tail appends and status changes advance
content revision only. Merge deltas by operation ID and freshness. Deletion,
reordering, reparenting or split/merge invalidating the prefix requires
re-resolution, not mixing pages. Enforce
retention and [output projection](../../../decisions/0042-project-shell-output-and-fetch-on-demand.md).
Do not change unqualified list, search, plugin or passthrough contracts.

## Consumer migration

Task 02 owns the raw-reader audit and supplies selectors and scoped reads.
Task 04 switches the audited readers with the native entry point and verifies
that no compact path depends on raw hydration. Raw `historyInitialized` requires a
successful raw window for this session/generation; neither a live add nor a
timeline response sets it. Track projected readiness separately, including
confirmed empty, and distinguish unknown from authoritative absence. Merge
newer live facts over a snapshot by ID. Keep raw-only panels on their own
explicit bounded hook; never fabricate a full `messages.bySession`.

| Reader | Source when compact |
| --- | --- |
| `use-task-pending-input.ts` and action controls | Use session pending projection and task fallback until authoritative pending scope arrives, then timeline `pending_actions` plus newer live changes. Never test array existence for hydration. |
| `message-history.ts`, `tiptap-input.tsx` | Timeline prompt entries plus cursor-paged `author_type=user` reads for recall and Ctrl+R, retaining entity references. Supply original immediate-neighbor duplicate evidence on the filtered read; do not collapse identical prompts separated by non-user rows. |
| `new-session-dialog.tsx`, `new-subtask-dialog.tsx` | Initial prompt from timeline context for the selected parent, else bounded ascending user read, limit one. |
| `use-prompt-suggestion.ts` | Authoritative turn slice, then context's latest prompt/response identity for the turn key. |
| `dockview-todo-panel-sync.ts`, `todos-panel-content.tsx` | Existing live todos plus latest collapsed todo state in context, including the deferred panel recheck. Do not mount a raw chat fetch for the panel. |
| `prepare-progress.tsx` | Current preparation state and setup step summaries from context; page older steps explicitly if needed, not via visible chat rows. |
| `use-automatic-recovery-chat-owner.ts`, `action-message-recovery-history.tsx`, `agent-status.tsx` | Current session and turn state plus latest recovery resolution, boot outcome, timestamps and current activity from context; page recovery history on explicit inspection. |
| `use-continue-turn-error.ts` | Current retry fact plus live transitions; confirm accepted continuation by original message ID in the timeline or a scoped ID lookup, not by the presence of any new row. |
| `action-message-state.ts` | Project resolution, later activity and successful/failed boot evidence per visible notice. Preserve error stamp matching and exact-stamp restrictions; unrelated later boots cannot clear a stamped error. |
| `background-work/wakeup-chip.tsx` | Context's last status **or user** row identity and cancellation bit, superseded by newer live evidence. Keep the OpenCode guard; a newer prompt clears the stop target. |
| `use-message-navigation.ts` | Ordered user IDs from loaded timeline pages, plus user-only cursor reads at boundaries and projected `around` for the selected ID. Do not derive neighbors from deduplicated recall entries. |
| `lib/ws/handlers/turns.ts` | `completePendingToolCalls` may operate on live raw rows only as a legacy cache repair. Independently settle projected foreground summaries and open pages from the turn event and terminal reconciliation, preserving detached jobs and permission outcomes. |
| `lib/ws/handlers/empty-turn-notice.ts` | Turn-scoped last user command, output and subagent-dispatch evidence from projected context plus newer live events; deduplicate by notice ID. Defer the decision while evidence is unknown; preserve ephemeral and passthrough exclusions. |
| `message-renderer.tsx`, `use-clarification-group.ts`, `use-late-clarification-message.ts` | Bundle projected clarification siblings by session and pending ID, including off-page siblings via scoped lookup. Refresh authoritative session and pending state before late answers; never substitute a raw history fill. Resolve child tools through the member reader. |
| `use-assistant-sandbox-references.ts`, `assistant-sandbox-references.ts` | Resolve a visible reference from its projected source association or a scoped reference lookup, never through automatic older raw pages. |
| `git-push-error-dismiss-button.tsx` | After successful dismissal, update the projected row by original ID; mirror to raw only if present. |

`context` carries these bounded facts even when outside the visible window,
never hidden operation arrays. Scope to authorized session and current visit;
refresh with the window. For longer setup/recovery lists provide an exclusive
cursor per kind and bounded continuation through the projected session read.
Missing context is unknown, not a negative result. Task 02 records direct,
aliased and imperative readers, their reachable modes and replacement sources
or live-only justification. Unclassified compact readers block activation.

## Placement

Go `boot_state_task_detail.go` and `lib/ssr/session-page-state.ts` each
request up to 50 raw messages on direct load; legacy WS latest requests 100.
The Go shell reads `timeline-v1` from the served index's
`kandev-boot-capabilities` token list. Without it, for passthrough, or when
`has_more` is false, keep raw history. A partial native window for a capable
shell instead receives `timelineBoot: {sessionId, window}` with 20 visible
rows (50 when seeking an unread boundary) and the associated turn state.
Omit raw cache entries. If projection fails, log the failure and leave
`history_mode: "deferred"` for a subscribed read. Web enrichment without a
store defers partial history; navigation with a store skips raw enrichment.
Recognize older raw boot windows by their paired pagination metadata and
message array, never by live rows alone. No capability cookie or user-agent
inference.

Seed only the selected session of the owning task, never replacing an
existing timeline or initialized raw cache. Display the snapshot without
waiting for subscription; reconcile once subscribed. Direct desktop task
entry prepares Dockview alongside locale loading before React mounts.
Phone and touch tablet entry keep the responsive layout. Align the initial
portal with its slot before paint; keep refresh notices out of document flow
when cached rows are present, including during panel activation.
Measure direct navigation,
not a warmed sibling switch. The activation budget is a median increase
of at most 100 ms versus the unchanged build for each short prose fixture.
If missed, stop activation and investigate the complete-window read and
placement through refresh.

In `useChatPanelState`
select compact mode before loading; isolate timeline cursors, cache keys and
hydration status from `messages.bySession`. Reuse readiness and fetch guards
in `useSessionMessages`. After subscription the client sends
`projection: "timeline_v1"` on the first compact read and requires the echoed marker.
Request 20 visible rows, or 50 when the unread divider needs context for
an existing read cursor. Summary-only refresh uses `summary_only=true` on
the activity group endpoint without fetching member rows.
Only explicit lack of support or an old unmarked
raw response selects legacy mode for that generation, never a transient
failure. Retain the raw path's [freshness rules](transcript-history-freshness.md).

Compose summary render items in `useProcessedMessages` without regrouping
their neighbors. Feed all visible non-group message consumers, including
pending controls, footer and completed-turn spans. Do not treat a group-only
window as empty. In `message-list-native-scroll.ts` keep the existing
[position owner](transcript-auto-scroll.md); measure in the actual panel and
place in a layout effect before revealing rows. When geometry is unavailable
keep the existing loading surface, never a timed mask. Reuse correctly placed
same-session content while refreshing. Resolve explicit/unread targets first;
restore a saved row and offset when available, with existing pixel fallback.
Reader input cancels deferred placement. Keep the existing empty/error retry.

Disable automatic raw sentinel loads in timeline mode. Fill an underfull
viewport one projected page at a time only while needed, stopping on exhaustion,
no progress or reader intent. For upward input retain the
[20 new text parts target and safety cap](task-prompt-transcript-visibility.md#text-aware-load-batches)
using projected pages; stage a batch before publishing. Capture a surviving
visible row and offset or followed bottom before every commit, correct before
paint including resize, and keep loading feedback out of document flow.

## Live reconciliation

Subscribe before reading. Reuse existing session message notifications;
do not inject incoming raw tool rows into the timeline. Immediately merge
actionable controls and streaming prose by ID and freshness. Invalidate the
affected summary on tool, thinking, boundary, deletion or settle events.
Apply append/status deltas to the active header using stable operation IDs
and prior contributions from a bounded visit-local change map. When the
previous contribution is unknown, request a targeted authoritative summary.
On the server keep a disposable active-run accumulator seeded by the initial
scan, keyed by authorized session and run. Update counters and prefix digests
incrementally on committed append/replacement, retaining only classification
facts, not payloads. Bound by active subscriptions and release on last
detach. Invalidate on uncertain order, missed events or structural changes;
rebuild from authoritative rows on repair, never trust a stale accumulator.
No persistent cache. Coalesce dirty reads per window in fixed 250 ms
intervals (no trailing debounce starvation). One in-flight read per window;
mark dirty during it and issue one trailing read. Preserve newer live edits
and tombstones over the request baseline; discard stale session generations.
Replace intersecting covered ranges atomically, retaining untouched older
pages. Refresh an affected open page, never a collapsed member list. Reconnect
and final settlement reconcile the latest window and invalidate stale detail.
Pending actions bypass coalescing. With a healthy local stream of 20 changes/s
for 30 s after a 2,000-operation seed, allow at most 120 periodic refreshes
plus one final reconcile and at most 1 s receipt-to-visible lag. After the
seed, count classified source rows including cache rebuilds: at most
`4 * changes + final_run_size` for append/status traffic including one
terminal reconciliation. Count full rescans separately; none during the
steady stream. Test reconnect/structural repair separately.

## Inspection

Use the existing disclosure and scroll coordinator. Cache pages separately
by session, owner, structural epoch and cursor for the current visit. The session
loader owns shared flights; detaching a waiter aborts only on last release.
Collapse cancels interest and descendant output polling; switch clears visit
state. Ignore late responses. On conflict or missing owner (including loss
of the first member), resolve `around` the inspected surviving original ID
or visible member anchor, transfer focus and disclosure to its new owner
and retry once while open. If now standalone, reveal it directly. Only a
missing target is unavailable; show inline retry for transient failures.
An explicit search hit, deep link or unread member uses projected `around`
and the ancestor path, not `useSessionSearch`'s raw page loop. Replace
`useDrainOlderMessages` for jump-to-start with an ascending first user lookup
then projected `around` (oldest visible page if no prompt). Ctrl+R pages
user-only reads on demand, with its own cursor, never the raw drain. Keep
existing drains for legacy mode only.
Load shell details only through the existing output disclosure.

Reuse the desktop panel and phone TaskLayout/full-height Quick Chat, one
transcript scroller above the safe-area composer. Keep inline focus on the
trigger, announce loading/errors once, support keyboard activation and
44px phone/coarse targets. Truncate preview text, not counts or controls.
Use i18next across locales. No new telemetry or stored transcript copies.
