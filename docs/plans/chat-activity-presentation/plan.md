---
created: 2026-12-23
status: implemented
requirements:
  - REQ-UI-COMPACT-ACTIVITY-004
  - REQ-UI-COMPACT-ACTIVITY-005
system_design:
  - ../../specs/ui/system-design/compact-chat-activity.md
legacy_specs: []
---

# Implementation plan for chat activity presentation

## Overview

Keep live work readable in a closed group. After the final response arrives, let readers inspect the completed work through one duration disclosure.

## Scope

### In scope

Use the existing activity projection and disclosure state. Separate action from safe detail, summarize by operation kind and apply the fixed icon slot to expandable rows. Fold eligible completed work around the existing grouped items and retain independent inspection and navigation. Keep the final reply on its existing rendering path.

### Out of scope

No provider changes, new persistence, coordinator redesign, permission changes or terminal renderer replacement.

## Technical approach

First update TurnGroupMessage, ThinkingMessage and ExpandableRow using projected operations and existing FileIcon. Then integrate the completed span into the native transcript with ActivityDisclosures and turn-duration helpers. Reuse existing status, output, scroll and localization paths. Preserve the shared Task Chat and Quick Chat behavior. Each order owns its localized copy and regression checks.

## ASCII UI preview

### UI-01: Live task or Quick Chat, desktop and phone

```text
Before   >  3  Running command pnpm
After    [grid] 3  Running command  pnpm run typecheck...
Gap      [term] 3  Last command     pnpm run typecheck...
Settled  [term] Ran 3 commands
Hover    >      Ran 3 commands
Open     v      Ran 3 commands
         | [term] Check types  pnpm run typecheck
         | [term] Run tests   pnpm test
         | [term] Check UI    pnpm e2e:raw
```

These states share one row. Keep the latest action in the collapsed header while streaming. The live preview supersedes the earlier two-line mock. Only reader activation opens the list. Use muted monospace for secondary detail and the existing status footer for time. In a file group use file-type icons. Thinking uses the same fixed slot. Check 004.1 through 004.3 in the live and inspection journeys.

### UI-02: Completed task or Quick Chat, desktop and phone

```text
Before                    After
User prompt               User prompt
Progress update           Worked for 2m 5s >
4 tool calls              Final response
Final response
2m 5s

Reopened
Worked for 2m 5s v
Progress update
[brain] Thought for 3s
[folder] Read 4 files
Final response
```

The duration opens the intermediate history. Keep direct replies and actionable failures visible without an extra step. Use a neutral activity toggle if timing is unknown. Check 005.1 and 005.2 during completion, navigation and replay.

Both layouts keep one transcript scroll area and the composer in place. On phone retain a visible disclosure cue and 44px touch targets. Ellipsize only long details. The labels and spacing illustrate the hierarchy. Respect reduced motion.

## Tests

- 004.1 maps to turn-group-live-activity.test.tsx for latest live action and gap state.
- 004.2 and 004.3 map to turn-group-message.test.tsx and thinking-message.test.tsx for counts, disclosure and status.
- 005.1 and 005.2 map to message-list-shared.test.tsx and message-list-native.test.tsx for completed boundaries, final reply and navigation.

## E2E tests

Run compact-activity.spec.ts on chromium and mobile-compact-activity.spec.ts on mobile-chrome. Extend the shared journeys for latest and inspect in order 01 and fold and preserve in order 02. Batch the integrated browser checks once per project on stable inputs during implementation. Capture default, hover, running, expanded and completed states with equivalent phone taps. Use local mock agents. Broader suites remain with CI.

## Work orders

- [x] [Task 01: Live tool headers and activity icons](task-01-live-headers.md)
- [x] [Task 02: Completed turn disclosure](task-02-completed-turns.md)

## Verification results

The initial implementation batch passed 355 focused tests, 12 desktop Chromium cases and 8 emulated mobile Chrome cases. The final PR fixup batch passed 239 focused chat and scroll tests, web type checking and full Oxlint. Desktop Chromium passed 14 cases covering compact activity, completed-turn folding, tool completion, shell echo normalization and context compaction; mobile Chrome passed 10 cases covering compact activity, repeated tool grouping, completed-turn preservation and context compaction. The tests used mock agents and seeded transcripts.

## Risks

An old terminal result could replace the running command. Replay out of order and verify the same header and status. Automatic folding can hide active inspection or shift scroll. Complete a turn while paused with a nested command open.
