---
created: 2026-12-23
status: in_progress
requirements:
  - REQ-UI-CONVERSATION-FIRST-001
system_design:
  - ../../specs/ui/system-design/conversation-first-history.md
legacy_specs: []
---

# Implementation plan: Conversation-first history

## Overview

The recording shows a sparse transcript, successively larger tool groups
under "Loading older messages", then a jump to the latest response. This
does not prove which fetch initiated pagination. Reproduce the visible
failure and count requests before optimizing. Deliver the same conversation
with one summary per collapsed run and no background download of its members.

## Scope

Native compact Task Chat and Quick Chat, including direct boot, switches,
upward pagination, live recovery and targeted inspection. Preserve raw API
consumers, noncompact presentation, retention and agent behavior. No
virtualizer, persistent aggregate table, cosmetic delay or speculative prefetch.

## Technical approach

Follow the [requirements](../../specs/ui/requirements/conversation-first-history.md),
[design](../../specs/ui/system-design/conversation-first-history.md) and
[decision](../../decisions/2026-12-23-conversation-first-history.md).

0. Capture the unmodified browser baseline and identify pagination callers.
   Stop if raw history is not driving the recorded work.
1. Prove the opt-in projection against real session ordering and existing
   grouping fixtures. Server work is a release risk, not a free optimization.
2. Build a session-scoped client for timeline, disclosure and live reads.
   Audit raw-history readers and assign a source to each compact consumer.
   Keep callers on the existing path until both inspection and recovery work.
3. Deliver disclosure and targeted navigation against the opt-in reader
   before enabling it for native sessions.
4. Switch native entry, store consumers and both boot builders together.
   Place the first visible window and repeat the baseline journey.

| Consumer | Selection | Expected behavior and proof |
| --- | --- | --- |
| Native compact, supported | Negotiated shell snapshot, subscribed WS reconciliation | Ordered summaries and scoped HTTP inspection; parity fixture and frame probe |
| Cached client, legacy server or passthrough | Raw boot or unsupported projection | Raw cursor and freshness unchanged; previous-client compatibility test |
| Plugins, other raw readers | Unqualified list | No summary rows or cursor changes; handler test |

## ASCII UI preview

UI-01: Reload running task, desktop panel or full-height phone chat (.3-.4, .6-.8, .11-.14).
The recording shows partial groups shifting under a loading row. Instead:

```text
Loading conversation...      ->  Latest response
                                 > 300 tools   Testing
                                 Permission request  [Review]
                                 [Composer              Send]
```

UI-02: Inspect a run in place on either surface (.5, .9-.10).

```text
v 300 tools   Testing
  Loading operations...  |  Unavailable [Retry]
  > Run checks              [Show output]
  [Older operations]
v Subagent   300 children   Reading files
  > Nested agent            Testing
```

States separated by `|` are alternatives. Keep the surrounding transcript
visible. Counts, action order and inline recovery matter; copy is illustrative.
Reuse the compact activity disclosure from `mobile-compact-activity.spec.ts`,
not a modal. Phone task navigation opens TaskLayout or full-height Quick Chat;
one shared timeline scrolls above the fixed safe-area composer. Verify 44px
touch targets, visible focus and no horizontal overflow. No new desktop panes.

## Tests

All suffixes refer to `AC-UI-CONVERSATION-FIRST-001`.

- .1-.2, .4, .10-.12, .14: handlers `TestTimelineProjection`,
  `TestTimelineMembers`, repository `TestTimelineCursorSQLite` and
  `TestTimelineCursorPostgres`, service `TestTimelineLiveBudget` and
  `BenchmarkTimelineProjection` in the respective `timeline_test.go` files.
- .1-.5, .7-.10, .12-.14: `use-session-timeline.test.ts` cases `entry`,
  `live reconciliation`, `member isolation`, `consumer context`;
  `processed-message-filtering.test.ts` and `chat-activity.test.ts` compare
  shared raw examples through filtering, grouping and pairing.
- .5, .9-.10, .13: `timeline-inspection.test.tsx` cases `live paging`,
  `nested target` and `prompt navigation`. .11: `completed-turns.test.ts`
  case `projected fold eligibility`. .3, .7-.8: `TestBootTimeline` and
  `session-page-state.test.ts` case `deferred history`.

## E2E tests

Task 00 records the before measurements for .3, .6-.7. Task 04 owns
integrated .3-.14 via `tests/chat/conversation-first.spec.ts` (chromium)
and `tests/chat/mobile-conversation-first.spec.ts` (mobile-chrome), shared
`running reload`, `inspect and recover` and `reader parity` journeys. Compare identical
synthetic fixtures, production builds, viewport and connection conditions.
Record bytes, requests, time to first correctly placed response and maximum
frame displacement, not just final screenshots. All checks local at Implement;
no mandatory evidence deferred to PR CI.

## Work orders

- [ ] [Task 00: Establish the reload baseline](task-00-baseline.md)
- [ ] [Task 01: Project session history and resolve members](task-01-projection.md)
- [ ] [Task 02: Reconcile timeline and member reads](task-02-reconciliation.md)
- [ ] [Task 03: Inspect activity and navigate by original ID](task-03-inspection.md)
- [ ] [Task 04: Activate conversation-first native chat](task-04-native-chat.md)

## Decisions

2026-12-23: Design review correction against existing compact activity and
auto-scroll contracts. `running-reload` now requires one CSS pixel, not two
(.6, previously within .3). Separate navigation (.9) from inspection (.5),
and entry, loading and traffic (.3, .7-.8). The new baseline, projection,
consumer, inspection and activation checks precede any implementation proof;
there are no completed attempts to reuse. The later negotiated boot change
preserves raw history for unnegotiated clients.

Rollback: revert the activation change and redeploy matched assets and server.
The earlier orders are opt-in, raw lists and storage remain intact, and a
new client falls back on an old server. No migration, data repair or runtime
flag is required. Confirm both mixed-version directions before activation.

2026-12-23: Follow-up review adds `short-before` and `short-entry` (.3)
for the extra subscription wait, and `reader-audit` and `no-raw-dependency`
(.4, .7, .9, .12-.14) for indirect readers. Task 00 and Task 04 compare
five cold direct loads per prose fixture; more than 100 ms added median
latency for either blocks activation regardless of tool-heavy gains. Task 02
owns the inventory and Task 04 verifies the activated paths without raw history.

## Verification results

Resume: PR review fixes and a rebase onto a newer `main` changed the inputs
of Tasks 00-04 after their receipts, so those tasks are in progress again.
After the fixes, all 25,060 web tests, the focused Go timeline tests,
type-check and lint passed. Chromium passed 29 of 30 and phone passed 28 of
28. The Chromium failure (live activity header position) also reproduces 4/4
on a clean build of the new base. Not done: rerunning the work-order
verification commands, the reload performance comparison, and measurements
for delayed panel restore and 600-event live lag.

Task 00 attempt 2 reproduced automatic HTTP traversal following initial
placement. In each of five reloads per size, a 300-operation run triggered
11 older pages and a 2,000-operation run triggered 96. The latest row moved
360.625 CSS px while the bottom gap remained zero. See [Task 00](task-00-baseline.md#results).

CI on the pushed branch then showed failures that the focused local runs had
not covered: content lost from fast turns, a missing refresh state, and the
coordinator copilot losing its cards. All are fixed, and specs that assumed
the old 50-row raw window now assert the 20-row timeline window. Work-order
receipts are still not rerun.

2026-12-25: the desktop layout preload was removed. Mounting the layout early
left a newly created session's list unloaded and hid its Start control. The
`layout2` timings below included the preload and no longer describe this build.

2026-12-24: deferred boot missed the first-visible timing budget. Replace
it on negotiated task documents with projected boot and prepare the desktop
layout before mounting. In the `layout2` Chromium sample, five reloads each
at 300/2,000 operations had zero older requests, zero measured displacement
and 53,491/53,534 median history bytes including the snapshot (previously
209,443/1,205,375). First-visible medians were 643/638 ms versus 656/666 ms.
The original response moved until 1,303/3,424 ms median. Short 2/50-row
medians were 587/1,045 ms against 863/1,088 ms. These local synthetic
measurements have substantial timing variability.

The fresh original-build run repeated 11/96 older requests per reload and
360.625 px movement; first-correct medians were 764/719 ms. The next desktop
candidate measured 549/583 ms, zero older requests and zero displacement.
The full desktop run passed 27/28; the active unread case passed three
focused repeats with a visible-tail prerequisite. Mobile passed all 24
cases on the preceding build. Activation remains in progress pending
the remaining integrated evidence in Task 04.

## Risks

Server classification could move latency off the browser without reducing
it. Splitting one run across cursors, treating pending actions as members,
or allowing stale boot data to overwrite live changes would be regressions.
Do not enable the path with unresolved parity, load or scroll failures.
