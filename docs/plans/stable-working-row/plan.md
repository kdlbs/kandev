---
created: 2026-12-25
status: implemented
requirements:
  - REQ-UI-COMPACT-ACTIVITY-003
  - REQ-UI-COMPACT-ACTIVITY-004
system_design:
  - ../../specs/ui/system-design/compact-chat-activity.md
legacy_specs: []
---

# Implementation Plan: One stable live row

## Overview

Show a running turn's status and elapsed time once, on the last line of the chat. While the last line is the turn's tool group, that group's header carries the status. Otherwise the separate Working row does. One work order delivers this because the header and footer must change together.

## Root cause

`renderCoarseRunningStatus` in `agent-status.tsx` returns `null` when `hasCurrentActivity` is true. That value is true while a tool group is `running` and false between calls, so the row unmounts and remounts on each transition.

The former AC-UI-COMPACT-ACTIVITY-003.3 required Working only between actions, so this package amends it with AC-UI-COMPACT-ACTIVITY-004.1 and AC-UI-COMPACT-ACTIVITY-004.5. PR #6176 made the toggle more frequent. The local check also treated trailing Thinking as current activity, but projected groups carry only the server's `running` flag, and `timelineIndex.summary` skips Thinking.

This was established by reading the code. The regression test in Task 01 must reproduce it before the fix.

## Decisions

2026-12-25. The user compared keeping two rows, moving the action into the Working row, and merging everything into the tool row. They chose the merged tool row.

Ownership depends on the last transcript item, not on whether a call is running. The live row therefore changes place only when a message or a new group is added.

## Scope

### In scope

- One live row with an uninterrupted timer in Task Chat and Quick Chat, on desktop and phone.
- Working in the active tail group's header between calls, for local and projected groups.
- Removal of the predicate that served the old hiding rule.

### Out of scope

- Server timeline projection, refresh timing and restoring filenames or commands to projected summaries.
- Background jobs, subagents, waiting, error and settled presentation.

Publication is deferred to the assigned PR step.

## Technical approach

- `message-list-native.tsx`: derive one `tailOwnsLiveStatus` value using the design's ownership rule. Pass it to the tail group and through `MessageListFooter` to `AgentStatus`.
- `agent-status.tsx`: replace the `hasCurrentActivity` check with that value. Remove `projectedActivity` and `activeTurnMessages`. Export the existing running timer and active turn hooks for reuse.
- `message-list-shared.tsx`: pass the value through `MessageItem`.
- `turn-group-message.tsx`: when the group owns the status, show count, grid, action or `task:working`, then elapsed time, in both the local and projected branches. Let the action and detail truncate before the time. Hide the ticking time from the button's accessible name.
- `chat-activity.ts`: delete `hasVisibleCurrentActivity`, which has no other caller, and its two tests.

This reuses the existing labels, timer and tail detection. A debounce was rejected because longer calls would still toggle the row.

`SessionPage.agentStatus()` matches either the footer status or the header indicator. Exactly one must render, or its strict locator fails.

## ASCII UI preview

UI-01: Running turn. Covers AC-UI-COMPACT-ACTIVITY-003.3, 004.1 and 004.5. One live row, its last-line position and the visible time are required. Spacing is illustrative.

```text
Before first tool   I'll check the workflow.
                    Working... [*] 12s

Tool running        > 8 [*] Running command . 3m 44s
Between tools       > 8 [*] Working... . 3m 45s
Next tool           > 9 [*] Editing . 3m 46s

After a message     > 9 tool calls . 52s
                    I resolved the conflict.
                    Working... [*] 3m 50s

Tools resume        > 9 tool calls . 52s
                    I resolved the conflict.
                    > 1 [*] Running command . 3m 53s

Turn ends           Settled group summaries. No live row.
```

Phone uses the same order in the single transcript scroll area above the composer. The header keeps its 44px target, and long text shrinks before the time:

```text
> 8 [*] Running comm... . 3m 44s
```

## Tests

- AC-UI-COMPACT-ACTIVITY-003.3: new `apps/web/components/task/chat/message-list-live-row.test.tsx`, "keeps one live row through tool transitions" and "hands the live row over at transcript boundaries".
- AC-UI-COMPACT-ACTIVITY-004.1 and 004.5: extend `turn-group-live-activity.test.tsx` with "shows Working and elapsed time between calls".

## E2E tests

- All three criteria: update `apps/web/e2e/tests/chat/compact-activity-helpers.ts`, run by `compact-activity.spec.ts` (`chromium`) and `mobile-compact-activity.spec.ts` (`mobile-chrome`).

## Work orders

- [x] [Task 01: Show one stable live row](task-01-stable-row.md)

## Verification results

Task 01 is implemented and verified on desktop and phone. See its [results](task-01-stable-row.md#results).

- The regression test reproduced the root cause before the fix.
- The ownership rule lives in `live-status-owner.ts`. The timer and active turn hooks moved to `messages/turn-elapsed-time.tsx`, shared by both owners.
- The live header failure reported in PR #6176 did not reproduce on a clean checkout.

## Risks

- Browser tests that expect a settled summary such as "Ran 7 commands" between calls must move that check to after a message or turn end.
- PR #6176 reports that the compact-activity live header test already fails on clean `main`. Record the baseline first and keep that failure separate.
- If a call is still running after a later message, its group keeps its own indicator while the Working row shows below.
- `docs/plans/live-chat-activity` records the earlier rule as history. The amended criteria are authoritative.
