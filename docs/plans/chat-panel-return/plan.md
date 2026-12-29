---
created: 2026-12-29
status: implemented
requirements:
  - REQ-UI-TRANSCRIPT-AUTO-SCROLL-001
system_design:
  - ../../specs/ui/system-design/transcript-auto-scroll.md
legacy_specs: []
---

# Keep Chat at the latest reply on panel return

## Overview

Repair two paths that lose the same reader decision. UI owns the reusable
[transcript follow contract](../../specs/ui/requirements/transcript-auto-scroll.md)
across session types. The existing criteria cover both regressions.

## Scope

Restore already-following desktop Chat and preserve explicit reading.
Recover valid saved offsets even when the browser resets to zero. Leave
job execution, transport, phone navigation and preferences unchanged.
Do not reconstruct missing offsets or match rows across replaced history.

## Technical approach

- [#6403](https://github.com/kdlbs/kandev/issues/6403). Open a busy job
  from its chip in an overflowing conversation. On return a native scroll
  at zero can clear follow before the two-frame restore callback checks it.
  The reporter saw a 3649px final gap in one Firefox run. In
  `message-list-native-scroll.ts`, reuse the current intent and placement
  guards before paint and on one bounded layout recheck. Opt Dockview
  Chat out of generic restoration in `apps/packages/ui/src/pannel-session.tsx`.
  Its observer can capture the early bottom and subsequently write the old
  offset even after the second frame. Native Chat owns the final write for
  both following and paused readers. Other consumers retain default behavior.
- [#6404](https://github.com/kdlbs/kandev/issues/6404). Expand the final
  activity group, return to bottom, switch tabs and come back. Removing
  the read context unmounts `MemberList`. Its fresh reveal flag treats
  the reload as inspection, pausing follow. The reporter measured a 561px
  gap after three replies. Tie the delayed reveal to explicit expansion
  in `messages/activity-disclosure.tsx` and `timeline-inspection.tsx`.
  Scope requests to the expanded activity and its view. Subagents keep
  click inspection only. Neither reload may initiate inspection.

Read-only trace at `01e62e0778` matched all five reported source and test
blob IDs. The browser measurements come from the reports.

## Decisions

The #6403 patch treats any gap below 100px as permission to resume.
Under .10 and .20, a deliberate 30px upward scroll stays paused through
return. Reverse that proposed test expectation. Only actual bottom return
or explicit latest navigation resumes enabled follow.

The projected timeline excludes subagents from activity groups in
`timelineActivity` in `apps/backend/internal/task/service/timeline_activity.go`.
Use both expanded siblings and their lazy pages in the browser fixture.
The component test also nests the disclosures with the same owner ID to
prove that child loading cannot reveal the enclosing activity.

## ASCII UI preview

UI-01 and UI-02 show the desktop Chat tab after opening Background work.
The return scenario checks .9 at first paint and .5 after new output.
UI-03 checks .10 and .20 for disabled follow and deliberate reading.

```text
UI-01  First return       UI-02  After group reload     UI-03  Reading
[Chat] Background work    [Chat] Background work        [Chat] Background work
| ...                  |  | v Agent                  |  | earlier reply      |
| last missed message  |  | v Activity               |  | saved position     |
| newest reply         |  | third new reply          |  | [Jump to latest]   |
[Composer]                [Composer]                    [Composer]

Phone control after touch
[Chat]
| v Activity          |
|   member            |
| latest after resume |
[Composer]
```

Only the transcript scrolls. Keep the existing fixed composer, phone safe
areas and touch controls. Phone uses full-height Chat without desktop tabs.
Labels and spacing illustrate existing controls. The required change is
which row stays visible. Today UI-01 can show the oldest row and UI-02
can stop above the third reply.

## Tests

Extend `message-list-native.test.tsx` with “restores follow before the
first activation frame” (.9, .10, .20) and `timeline-inspection.test.tsx`
with “reloading an open group and subagent does not inspect them again” (.5), including
an open subagent. Mount the real panel in the native harness for the late
resize case (.9, .10), including zero-height
activation. Keep default behavior covered by `session-panel-content.test.tsx`.

## E2E tests

Use `tests/chat/auto-scroll-toggle.spec.ts` in Chromium for UI-01 through
UI-03. Record pre-fix Chromium results per case. Manually launch a Firefox
replay on the isolated fixture before and after the change. If Chromium
stays green, rely on failing component regressions and Firefox reproduction. Check shared reading
and recovery in `tests/chat/mobile-auto-scroll-toggle.spec.ts` on mobile-chrome.
The work order maps exact commands and evidence.

## Work orders

- [x] [Task 01: Preserve follow across panel return](task-01-preserve-follow.md)

One order covers both causes because delayed reinspection can undo correct
placement after the first frame. Run the isolated regressions first.

## Risks

A saved gap under 100px can still represent deliberate reading. A stale
reveal can survive hiding during a fetch. Test both before accepting the
combined journey.

## Verification results

The focused baseline exposed seven failures, including stale panel writes,
lost reader offsets and repeated inspections. Follow-up cases caught a
32px shift on a second layout commit and a retry after navigation ended.
The first candidate passed 189 focused tests. Web type checking and changed web file
lint passed. Applying the web lint rules separately to the shared panel
reported the same unused borderSide binding on the base and candidate.

Before the fix Chromium passed the hidden-output case and failed the
expanded case with a 32px first gap and lost follow. The isolated Firefox
replay reproduced both, with first gaps of 474px and 506px and unwanted
older-page reads. After the fix all 15 desktop Chromium tests and both
Firefox replays passed. The first and last samples were at bottom in each
case. The temporary Firefox launcher was removed after capture.

All 14 mobile-chrome cases passed, including touch recovery at 390x844.
Visual review covered five desktop and two phone captures. The work order
records private evidence and hashes. Publication and hosted CI remain
with the PR step.

The correction run reproduced six failures across four review findings.
A claimed unread divider left the transcript at zero, a second return
restored 1600 instead of the corrected 1700, and a disabled wheel lost
its offset across listener changes. Both nested and standalone subagents
requested a second inspection. After correction all 194 focused tests
passed, along with type checking, changed web file lint, both Firefox 151
replays and the 15 desktop and 14 mobile Chromium tests. The second
attempt for each scenario records the refreshed evidence.
