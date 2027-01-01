---
status: current
system: ui
requirements:
  - REQ-UI-TRANSCRIPT-AUTO-SCROLL-001
created: 2026-08-27
updated: 2026-12-29
owners:
  - kandev
---

# Transcript Auto-scroll Stability System Design

## Purpose and boundaries

This design keeps an enabled transcript pinned during streamed updates and
restores that bottom-follow intent when a persistent desktop session panel
becomes visible or a task switch rebuilds Dockview for another environment. It
does not force browser layout during each React commit. It preserves
disabled-state freezing, reader-owned positions, explicit navigation, prepend
restoration, and catch-up after the user enables auto-scroll again.

## Requirement mapping

| Requirement                         | Design section                                                                                                                                                                                                                                                                                        |
| ----------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `REQ-UI-TRANSCRIPT-AUTO-SCROLL-001` | [Bottom placement](#bottom-placement), [Persistent-panel visibility lifecycle](#persistent-panel-visibility-lifecycle), [Environment-change rebuild lifecycle](#environment-change-rebuild-lifecycle), [Interaction boundaries](#interaction-boundaries), [Responsive behavior](#responsive-behavior) |

## Bottom placement

`message-list-native-scroll.ts` owns one helper that places the native scroll
container at its maximum vertical offset with a write-only scroll command. The
common message-update and work-start paths call this helper when chat motion
is disabled. They do not read
`scrollHeight`, `clientHeight`, a bounding rectangle, or computed style before
the write.

The helper writes `2_147_483_647`, which is the largest signed 32-bit integer.
Chromium, Gecko, and WebKit clamp this positive offset to the current maximum.
The helper must not write `Number.MAX_SAFE_INTEGER`. WebKit resolves that value
to the top of the scroll container.

The existing near-bottom reference remains the decision input. The helper does
not add a second animation frame, smooth scrolling, or a resize observer.

When chat motion is enabled, the same policy requests the cancelable frame
controller in [Chat Motion](chat-motion.md). That controller reads geometry only
in scheduled frames. Initial placement, restoration, and prepend compensation
remain immediate and cancel any active motion before placing the viewport.

Tests instrument the immediate append path. A `scrollHeight` getter fails the test
if that path reads it. The scroll setter records the WebKit-safe offset.

## Persistent-panel visibility lifecycle

Desktop Dockview renders panel content through persistent portals. An inactive
session transcript can therefore be mounted and receive messages while its
scroll container has zero or detached geometry. `usePanelActive` supplies the
authoritative group-local visibility signal to `TaskChatPanel`, which passes it
to the native transcript scroll coordinator as `isVisible`.

Dockview's panel `isVisible` property means the panel is the selected tab in
its own group. Its `isActive` property additionally requires that group to own
global Dockview focus. The transcript uses `isVisible` and
`onDidVisibilityChange`; clicking a side-by-side Files or Changes group cannot
make a still-rendered Chat panel ineligible for initial placement or read
tracking.

Geometry-based initialization and divider placement do not consume their
one-time completion state while `isVisible` is false. An inactive mount
still uses initial placement on first show. Only a previously placed
session can resume a saved reading position.

Dockview 4.13.1 opens and lays out content in `doSetActivePanel` before
emitting the active-panel change. Its visibility event reflects selection.
Neither that event nor `usePanelActive` guarantees a measurable scroll root.
In particular, `usePortalSlot` acquires the portal before appending its
element in an effect, and overlay positioning can wait for a frame.

The unread-divider settling deadline starts when the transcript is first
visible and resets for each hidden-to-visible activation. Time spent in an
inactive persistent portal does not consume the four-second reassertion window.
The deadline remains fixed during that visit, so later layout changes can
reconcile the divider only while the activation is still settling.

Give the native coordinator sole ownership of vertical restoration for
Dockview Chat. Pass the host distinction (`panelId !== null` in
`TaskChatPanel`) through `NativeMessageList` to opt out of the generic
`SessionPanelContent` offset observer for that root throughout its lifetime.
Use a default-on restore prop. Cancel outstanding generic callbacks on
opt-out or cleanup. Files, side panels, phone and non-Dockview hosts retain
the default. A comparison with the offset at observer delivery cannot
detect an earlier layout write. The observer could capture the new bottom
and queue an old saved offset after both Chat frames. No generic restore
may be queued for the opted-out root. On a claimed return use
`releasePortalScrollRestoration` for that element to retire any competing
portal snapshot retry. Do not disturb nested scrollers.

The coordinator applies this priority on each write:

1. A pending Dockview layout restore or explicit message-navigation target
   retains ownership and suppresses automatic placement.
2. A visit-scoped unread divider takes ownership when it places its target.
   Cancel pending corrections then. Until then, restore the saved position
   or follow as usual. A reader claim can prevent the divider from moving
   the transcript even when the target exists.
3. A disabled auto-scroll preference or an enabled reader who previously moved
   away from the bottom keeps the saved absolute offset.
4. An enabled reader with bottom-follow intent receives the shared write-only
   bottom placement.

Retain the last valid visible follow decision and absolute offset for
the same root and session. Reuse the native offset bookkeeping, including
the disabled frozen offset. Never sample a detached or zero-height root.
Clear stale gesture timing on hide or session change. Preserve a wheel
gesture across listener changes until the corresponding scroll arrives.
Freeze the last visible offset on hide. On reactivation
of a placed session, enter a pending state before scroll reconciliation.
In a layout effect, place a connected, positive-size viewport immediately.
Otherwise observe the root until its first positive size and place directly
in the resize callback before paint. Disconnect on success or cancellation.
While this activation owns placement, reapply it in layout when a
second commit mounts the timeline loading rows. Do not measure content
on message commits. Check again via `scheduleAfterPanelRestore` once
after placement for late layout changes. This is a bounded correction, independent of observer order.

Restore the remembered offset even after a browser reset to zero for a
paused or disabled reader. Clamp to available content, preserving the
original target for the bounded correction. Remember each actual position
after writing so a later pause without movement preserves the latest
offset even if the browser emits no scroll event. Without a valid offset leave
the reader in control. Exact row reconstruction across replaced or reflowed
history is outside this offset contract. Defer automatic older pagination
for both readers and followers until placement, then check current sentinel
geometry. A reader genuinely restored near the top can still load history.

While pending through the final correction, `useFollowIntent` must not let
a bare scroll event replace the saved decision or offset. Use fresh outer
wheel, touch movement, scroll keys and scrollbar input from the native input
handlers to distinguish reader action. Ignore gestures consumed by nested
controls. Cancel queued writes on a scrollbar track press or thumb grab
before movement. Upward dragging pauses follow, and release without movement
keeps the existing decision. Apply normal input rules immediately, including
a deliberate 30px upward scroll. Cancel observer and frames on fresh input,
inspection, competing navigation, preference change, hide, unmount or
session replacement. Release protection on cancellation or completion.
Scope callbacks to the same activation, session and root.

Expanded disclosures survive timeline replacement. Keep reveal permission
separate from `ActivityDisclosures` open state. Keep immediate click
inspection for both groups and agents. Only explicit group expansion
arms a delayed reveal keyed by view, activity kind and owner. Consume
it once on the first successful page while its toggle remains expanded.
A subagent can exceed the viewport. Keep its header anchored without
revealing the bottom of its row when children arrive. Drop requests on collapse, owner removal,
view loss, superseding reader action or target navigation. Passive remount,
refresh and programmatic opens never arm a reveal. Preserve target-path
acknowledgement through `view.revealed()` and unrelated disclosures.

The visibility lifecycle uses component refs only. It does not add persisted
scroll state or change the existing per-session disabled-position storage.

## Scroll-position persistence

Each native transcript producer defers its scroll-position capture by one
animation frame. The capture uses the current visible position or its existing
frozen or remembered position, then calls the synchronous
`setTranscriptScrollTop` action with the existing per-session storage key.
Producers keep independent frame queues.

Cancelling or flushing a queue invalidates its scheduled callback. A late
callback cannot capture a detached position, consume a replacement frame or
repeat a synchronous flush. Cancellation drops the pending capture without
publishing. A later schedule can create a new frame normally.

Detaching a confirmed placement synchronously flushes its current position,
including an unscheduled final capture. Detaching an unfinished initial
placement for the same session cancels its pending capture. Session replacement
retains the outgoing session's existing final-capture rule. Message delivery,
permissions, turn completion, reader intent, native following and generic
restore for other panels retain their current owners and timing.

## Environment-change rebuild lifecycle

`buildEnvSwitchAction` distinguishes an environment-changing task switch from
same-environment session activation before it mutates Dockview. A cross-
environment switch arms a tokened initial-placement request for the incoming
session. The request is independent of `pendingChatScrollTop`: the latter keeps
owning same-transcript layout rebuilds, while the environment-switch request
must never capture or replay the outgoing session's absolute offset.

The incoming native transcript treats a matching request as a reactivation even
when its panel remains logically visible through the rebuild. The request owns
two bounded placement phases whenever cached rows are already available and no
unread-divider target owns entry:

1. After Dockview restoration makes the panel measurable, provisional
   placement resolves against the incoming session's cached rows. Enabled
   auto-scroll selects the newest cached message; disabled auto-scroll selects
   the incoming session's saved offset. This phase does not clear the request.
2. After the latest-window refresh settles, final placement resolves against
   the reconciled rows and clears the request conditionally.

Both phases use `scheduleAfterPanelRestore` and re-check the live session,
visibility, and competing owners before writing. This prevents cached content
from appearing at the browser's default `scrollTop = 0` while preserving a
final correction when the refresh changes the current window. A transcript
without cached rows keeps the existing loading presentation and performs only
the final phase. An active unread-divider target keeps its existing
visit-scoped placement and does not receive the provisional bottom or saved-
offset write.

Each placement resolves ownership in this order:

1. A pending explicit navigation target or same-transcript layout restore keeps
   priority.
2. Disabled auto-scroll restores
   `transcriptAutoScroll.scrollTopBySessionId[sessionId]`, with
   `getStoredAutoScrollTop(sessionId)` as its storage fallback.
3. Enabled auto-scroll places the transcript at its current native maximum.

Final completion conditionally clears the same token so a superseded switch
cannot consume a newer request. While a matching request remains pending, the
older-history intersection sentinel is blocked. Releasing that block is an
eligibility transition, not proof that the sentinel remains at the top. Before
replaying an intersection observed while blocked, `useLazyLoadSentinel` invokes
the consumer's current-geometry predicate. The transcript starts pagination
only if the current sentinel and scroll root remain inside the preload region.
The same current-geometry rule applies when a stale request hands an observed
intersection to a replacement view or a scroll gesture retries a disarmed
sentinel. Prepend anchoring can emit an upward scroll before the observer
reports its exit, so a cached intersection alone cannot authorize a retry.

Same-environment session switches return before arming this lifecycle.
Maximize, un-maximize, preset, and custom-layout rebuilds retain the existing
`pendingChatScrollTop` path and do not request session initialization.

## Initial placement completion and explicit latest navigation

The native coordinator owns initial placement for every session visit, including
visits without a Dockview environment-switch token. History refresh readiness
selects provisional versus final placement in both cases. A provisional write
cannot consume final placement. A visit identity guards callbacks across session
changes, hidden panels, and unmounts.

Placement distinguishes a temporary blocker from a successful transfer of
ownership. Explicit navigation, an unread target, and a valid same-transcript
layout restore retain priority. A matching restore can complete initialization
only through its actual application. An unrelated or stale restore cannot
consume the incoming session's placement. The existing layout restore producer
must identify its session and generation if those cannot otherwise be proven.
A transient programmatic lock defers placement until release. User navigation
cancels pending automatic placement instead of triggering a later bottom write.

The coordinator observes blocker release explicitly. It does not depend on an
unrelated message update. Provisional placement records success only after an
actual write. Initial geometry must be visible and measurable. Older-history
pagination remains blocked until placement completes or transfers to a valid
owner, including ordinary visits without an environment-switch token.

The existing bottom-follow lifecycle also handles content-size changes. A
content ResizeObserver can wake the guarded controller when asynchronous rows
change size. The follow-intent observer also records geometry on content resize,
including changes that emit no scroll event. Content growth preserves follow for
native restoration in either direction within the size change. Content shrinkage
preserves follow only for matching upward anchoring within the size change.
Automatic writes stop on reader interaction, disabled auto-scroll, explicit
navigation, hidden panels, or session replacement. It disconnects on cleanup. Initial placement stays
immediate. Normal append commits retain the write-only path and chat-motion
contract. No unbounded frame retry loop is introduced.

`MessageListHandle` exposes an explicit latest-position action. The native list
implements it with the shared WebKit-safe bottom helper, cancels older motion
and initial callbacks, and refreshes near-bottom state. It does not mutate the
auto-scroll preference. Existing last-prompt and start navigation keep their
meaning. The action targets the transcript end, including grouped assistant
output, rather than looking up the last user-message identifier.

The native transcript reports whether content remains below the viewport through
`hasTranscriptProgressedPastView`. A shared localized Button appears above the
composer, outside the scrolling content, only while that condition is true.
It remains available when optional navigation controls are hidden. Desktop uses
a compact 28px control. Phone and coarse-pointer layouts use at least 44px.
The phone retains the full-height Chat surface, safe-area clearance, and one
vertical scroll owner. Keyboard activation keeps focus on a stable transcript
or composer target when the button disappears.

## Live-turn follow intent

The follow controller separates reader intent from current distance to the
bottom. Sending from a bottom-following position preserves that intent across
the optimistic prompt, composer resize, working-state changes, and content growth.
A scroll event caused by application placement or browser layout does not by
itself establish reader intent.

Upward wheel, touch, keyboard, and scrollbar movement cancels follow intent.
This input handling exists independently of the animation driver and OS motion
preference. Small upward movements do not inherit the ordinary 100px proximity
heuristic. A working-state transition cannot clear the reader's pause. Returning
to the bottom or explicit latest navigation can clear it when auto-scroll is
enabled. The saved preference and temporary reader pause remain separate state.

Content-size and viewport-size correction use this same intent. The complete
footer, including `AgentStatus`, belongs to the content boundary. A delayed
running-status render must not remain clipped merely because message identity
and `isWorking` did not change. Scheduled correction rechecks user intent and
session identity before writing. Motion settings choose the movement style,
not whether reader gestures are respected.

## Quick Chat history and resize settlement

Quick Chat uses the same initial-placement lifecycle as task Chat.
`QuickChatMessageSurface` forwards `panelState.historyRefreshPending` to
`MessageList`, separately from `messagesLoading`. Cached rows can remain visible
while a latest-window refresh is pending. Their placement is provisional until
that refresh settles. Automatic agent recovery does not own transcript placement.
The Tasks [resumption design](../../tasks/system-design/quick-chat-session-resumption.md)
continues to own recovery policy and session identity.

Content resize and native scroll notifications can arrive in either order.
`useFollowIntent` retains the immediately preceding measurement, the
pre-reflow baseline, and the interval's peak geometry needed to attribute
native movement to content reflow until that movement is reconciled, including
growth followed by shrinkage across multiple resizes. A content measurement
alone must not erase that evidence while automatic placement is blocked.
Blocker release retains the existing guarded correction for pending content
growth. Explicit reader input still cancels following immediately. Disabled
auto-scroll, unread targets, navigation, and session replacement retain their
existing guards. The correction adds no timer loop or synchronous measurement
to message commits.

A connection change invalidates an in-flight cached refresh. Its provisional
placement settles immediately instead of waiting for a request whose
generation can no longer commit; the reconnect recovery path owns subsequent
history updates.

Desktop Quick Chat retains its floating dialog and expanded view. Phone Quick
Chat retains the full-height dialog, safe-area clearance, and fixed composer.
The native transcript remains the single vertical scroll owner in each view.
History settlement and delayed footer layout keep the latest row and active
`AgentStatus` within that viewport while bottom-follow intent remains active.
Required tests cover a disposable backend restart, cached refresh, both notification
orders, and reader cancellation on desktop and phone. These cases map to
`AC-UI-TRANSCRIPT-AUTO-SCROLL-001.16`, `.17`, `.19`, and `.20`.

## Interaction boundaries

The optimization does not replace geometry reads that answer a user-action
question. Scroll events can still read geometry to decide whether the reader
is near the bottom. Re-enabling auto-scroll can still compare the viewport with
content to decide whether catch-up is necessary. Pagination and prepend
restoration retain their existing measurements.

The write-only helper runs only when all existing guards allow automatic
placement:

- auto-scroll is enabled.
- The transcript is visible, or a visibility-activation catch-up is running
  after panel restoration.
- The reader is near the bottom.
- No user programmatic scroll lock is active.
- No layout restoration is pending.
- No environment-switch initial placement is pending for the session, except
  when that matching request is executing its own provisional or final write.

Disabled auto-scroll continues to restore the captured `scrollTop`. New
content cannot move that frozen position through application code or browser
overflow anchoring.

## Responsive behavior

Desktop and mobile use the same native transcript, store state, and bottom
placement helper. The transcript remains the only vertical scroll owner. The explicit latest-message action uses the same scroll owner on both surfaces.

The inactive persistent-portal state exists only in the desktop Dockview
workbench. Mobile renders one selected `TaskChatPanel` and replaces its session
input instead of keeping inactive session panels mounted. Mobile therefore
keeps `isVisible` true and retains its initial, enabled, and disabled scroll
behavior through the shared coordinator. A mobile task switch with cached rows
must also place the incoming transcript before a background refresh can expose
the browser-default top, but it does not consume Dockview's environment-switch
placement request.

The nearest mobile exemplar is the current full-height task Chat tab selected
by `TaskLayout` in `apps/web/components/task/task-layout.tsx`. The transcript is
the only vertical scroll region; the task header and composer retain their
existing safe-area handling. Desktop and mobile Playwright scenarios must prove
immediate cached placement, final refresh reconciliation, enabled bottom
pinning, and disabled position restoration.

## Failure modes

- If the container is not mounted, the helper performs no work.
- If a transcript is mounted but hidden behind another tab in its group,
  one-time placement remains pending until the panel becomes visible and
  measurable.
- If a panel becomes hidden again before the post-restore frames complete, the
  scheduled placement is cancelled.
- Chromium, Gecko, and WebKit clamp the signed 32-bit maximum to the native
  maximum scroll position.
- An offset outside WebKit's safe range can resolve to zero and move the
  transcript to the top.
- If a layout restore or explicit navigation owns the scroll, the existing
  guards suppress bottom placement until that owner releases control.
- If a newer environment switch supersedes a pending placement, the older
  token cannot clear or position the newer session.
- If the latest-window refresh is slow, cached rows remain at their provisional
  position and automatic older-history pagination stays blocked.
- If the incoming history refresh fails, the request resolves against the
  session history that remains available; it does not fall back to the outgoing
  session's offset.

## Observability

Debug logging records provisional placement, final placement, and request
completion with the session identifier, placement token, selected owner, and
scroll geometry. Pagination start logging retains its trigger and geometry so
diagnostics can distinguish a real top reach from a rejected stale
intersection. Message content and saved offsets are not logged.

## Related decisions

- [Isolate Replaceable Session Stream Traffic](../../../decisions/2026-08-02-isolate-replaceable-session-stream-traffic.md)

## Implementation plans

- [Chat panel return](../../../plans/chat-panel-return/plan.md)
- [Quick Chat restart scroll](../../../plans/quick-chat-restart-scroll/plan.md)
- [Initial history placement and latest navigation](../../../plans/transcript-initial-history-placement/plan.md)
- [Earlier task-switch continuity](../../../plans/transcript-task-switch-continuity/plan.md)

The new package extends ordinary entry and completion handling. Earlier completed
packages remain historical delivery records, not evidence for the new criteria.

## Native input settlement

Pending upward intent belongs to its session and observed scroll origin.
An old-edge scroll event cannot consume that intent while the reader remains
at the old bottom. An away-from-bottom observation clears the pending origin
but preserves reading mode. A later return to the measured bottom resumes
following. Fresh downward keys (End, PageDown, ArrowDown, and unshifted Space),
downward touch movement, and explicit latest navigation supersede pending
upward intent. Keys handled by nested editable controls or prevented events
do not.

A recent positive pixel wheel may record the bottom that its delta can reach.
When its native scroll reaches that observed edge within the existing input
window, the follow owner can catch up to content that grew after the wheel.
Partial wheels, zoom gestures, competing input, inactive owners, and disabled
following do not authorize that catch-up. Current content-reflow safeguards
continue to preserve following independently of reader input.

## Nested scrolling and multiline sends

For AC-UI-TRANSCRIPT-AUTO-SCROLL-001.19 through .22, classify the gesture
before cancelling follow. In `chat-scroll-motion.ts`, inspect only ancestors
between the event target and transcript. If a scrollable descendant can
consume vertical input in that direction, leave its native behavior intact.
Respect contained overscroll at boundaries. Passive wheel and touch listeners
may observe the nested surface after the browser applied its final scroll step.
At a chaining edge keep follow pending until the transcript itself moves
upward; a child that only reaches its own edge must not pause follow, while a
subsequent genuine upward gesture that scrolls the transcript pauses it.
Re-evaluate each touch move as the inner surface reaches its limit. Share
this decision with wheel bookkeeping in `message-list-native-scroll.ts` so
inner movement cannot resume a paused reader either. Preserve zoom, editable
keys and scrollbar handling. Keep the desktop anchored prompt and phone tool
surfaces native.

Follow the existing enabled bottom state through composer shrink, prompt
commit, indicator layout and reply growth. Reuse the viewport and content
resize paths and bounded motion. Never assume that sending grants permission
to override a reader, saved preference, unread target or navigation lock.
Verify prompt bounds separately from the remaining scroll distance.

## Holding a visible row across preparation changes

For AC-UI-TRANSCRIPT-AUTO-SCROLL-001.20 and .23, the native list must preserve
the screen coordinate of a surviving message when the preparation row enters
or leaves above it. Keep the eligibility rules in `use-processed-messages.ts`.
At the list boundary compare preparation presence across updates. Only on a
structural transition during paused reading, capture a visible stable message
key and its offset from the scroll root before DOM mutation. A small React
snapshot boundary can read the previous DOM in `getSnapshotBeforeUpdate`
and apply the correction in `componentDidUpdate` before paint. Reuse the
native row lookup and prepend offset calculation. Add the measured offset
difference to the current scroll position, clamped to the available range.
This handles expanded status heights and upstream anchoring without a fixed
pixel constant. Avoid layout reads on ordinary streaming commits.

Restrict correction to the same visible session and root. Skip missing
anchors, hidden panels, initial placement, explicit navigation and an active
prepend restore. Preserve disabled offset freezing and enabled bottom follow.
Do not start a motion or classify the correction as reader input. A subsequent
deliberate return to latest must still resume follow. Measure a visible row
through completion in desktop and phone browsers, including the frame when
the preparation row vanishes. A constant scroll offset alone cannot establish
that the reader's text stayed still.

## Reading expanded thinking

For AC-UI-TRANSCRIPT-AUTO-SCROLL-001.24, treat an explicit Thinking toggle
as a reading action before the row mutates. Expose a transcript-local callback
to ThinkingMessage through React context with a safe fallback outside a list.
Keep ExpandableRow and unrelated clicks unchanged. The native coordinator
cancels pending motion and resize follow, clears stale wheel catch-up and
uses its existing reader pause. Leave the saved preference untouched.

Suppress native overflow anchoring on this scroll root before the toggle
commits. A visible TranscriptAutoScrollAnchor can otherwise move the reader
even with application follow paused. Keep suppression during inspection,
respecting the existing disabled and motion policies on release. Reconcile
against the resulting bottom gap after layout, including collapse without
a scroll event. At the bottom clear the inspection pause and allow normal
enabled following. Use existing bottom return and Jump to latest handling
for later returns. Clear local state on root or session replacement and
cleanup. Preserve navigation and restore priority. Avoid repeated offset
writes or timers. Desktop and phone keep one native scroll owner.

Use identical padding, wrapping and type metrics for plain code and the
highlighted Shiki result so that loading syntax colors preserves line layout.

Test the header's screen coordinate frame by frame through multiline expansion,
delayed rendering and collapse. Verify reduced motion with browser anchoring
available and verify fresh output after returning to latest.
