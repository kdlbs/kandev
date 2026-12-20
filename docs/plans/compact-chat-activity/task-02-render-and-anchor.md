---
id: "02-render-and-anchor"
specification_version: 1
title: "Render compact activity and preserve reading position"
status: in_progress
wave: 2
depends_on: [01-project-activity]
finishes_after: []
plan: plan.md
requirements:
  - REQ-UI-COMPACT-ACTIVITY-001
  - REQ-UI-COMPACT-ACTIVITY-002
system_design:
  - ../../specs/ui/system-design/compact-chat-activity.md
acceptance_criteria:
  - AC-UI-COMPACT-ACTIVITY-001.1
  - AC-UI-COMPACT-ACTIVITY-001.2
  - AC-UI-COMPACT-ACTIVITY-001.3
  - AC-UI-COMPACT-ACTIVITY-001.4
  - AC-UI-COMPACT-ACTIVITY-001.5
  - AC-UI-COMPACT-ACTIVITY-002.1
  - AC-UI-COMPACT-ACTIVITY-002.2
  - AC-UI-COMPACT-ACTIVITY-002.3
  - AC-UI-COMPACT-ACTIVITY-002.4
---

# Render compact activity and preserve reading position

## Summary

Enable the compact projection in native chat. Pair disclosure and scroll changes so the first rendered version respects inspection.

## In scope

Wire native rows, nested output, actions, localized labels, focus, history mapping and the existing coordinator. Audit selectors expecting individual tools to be open. Update affected fixtures and inputs before capturing proof.

## Out of scope

Provider ingestion, persistent preferences and coordinator-specific visuals.

## Acceptance

- All live and settled UI-01 states are reachable with independent keyboard and touch disclosure.
- Navigation, permission handling and lazy output work even with closed ancestors.
- Frame traces and subsequent output establish reader and follower behavior across both viewports.

[Full plan preview](plan.md#ascii-ui-preview)

## ASCII UI preview

UI-01. Task Chat or Quick Chat, desktop and phone. Current running group from the supplied screenshot, then proposed live, inspected and settled states. Covers AC-UI-COMPACT-ACTIVITY-001.1 through .5 and AC-UI-COMPACT-ACTIVITY-002.1 through .4 in the activity browser cases.

```text
Before
  I found two guides that mention the toolbar.
  v [7] kandev: edit_task_plan_kandev ...
    | Editing files
    | rg ... [multiple lines]
    | cwd: ...
    | > Output
    | ...

Live (first call -> seventh in the same slot)
  I found two guides that mention the toolbar.
  > [1] Searching toolbar references ...

  I found two guides that mention the toolbar.
  > [7] Updating task plan ...
  > [>] Running toolbar tests ...
  > [@] Docs reviewer / Reading quick-chat.md ...

Inspect one entry
  > [7] Updating task plan ...
  > [>] Running toolbar tests ...
  v [@] Docs reviewer / Reading quick-chat.md ...
    | > Read toolbar.md
    |   Reading quick-chat.md ...

Inspect a command
  v [3] Updating task plan ...
    | v Searched toolbar references
    |   rg -n toolbar docs/public
    |   cwd: /kdlbs-kandev
    |   > Output (1.9 KB)
    | > Read quick-chat.md
    | > Updating task plan ...
                          [Jump to latest]
  [Composer                              Send]

Waiting / recovery
  > [7] Waiting for approval
  Allow edits to quick-chat.md?  [Deny] [Allow]
  > [>] Toolbar tests failed
  v Output unavailable                 [Retry]

Settled
  > [8] Read 5 files, edited 2 files  34s  OK
  I updated both guides and the task plan.

Phone, inspecting with newer content below
  > [7] Updating task plan ...
  v [@] Docs reviewer ...
    | > Read toolbar.md
    | > Reading quick-chat.md ...
                 [Jump to latest]
  [Message                  Send]
```

Preserve the chevron, badge or icon, muted action, trailing grid spinner while running and independent hierarchy. Text, sample data and spacing illustrate states. Waiting, failure and retry are separate examples. The transcript scrolls above the fixed composer. Jump stays outside scrolling content. Reuse full-height phone Chat with safe areas, a 44px minimum tap target, truncated secondary labels and no sideways page scroll. Output may scroll within its bounds.
## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/hooks/chat-activity.ts",
    "apps/web/hooks/chat-activity.test.ts",
    "apps/web/components/task/chat/types.ts",
    "apps/web/lib/types/http.ts",
    "apps/web/hooks/use-processed-messages.ts",
    "apps/web/hooks/use-processed-messages.test.ts",
    "apps/web/components/task/chat/message-list-shared.tsx",
    "apps/web/components/task/chat/message-list-native.tsx",
    "apps/web/components/task/chat/message-list-native.test.tsx",
    "apps/web/components/task/chat/message-list-native-scroll.ts",
    "apps/web/components/task/chat/message-list-native-scroll.test.ts",
    "apps/web/components/task/chat/chat-motion.tsx",
    "apps/web/components/task/chat/chat-scroll-motion.ts",
    "apps/web/components/task/chat/use-chat-scroll-motion.ts",
    "apps/web/components/task/chat/use-chat-scroll-motion.test.tsx",
    "apps/web/components/task/chat/message-renderer.tsx",
    "apps/web/components/task/chat/messages/turn-group-message.tsx",
    "apps/web/components/task/chat/messages/turn-group-message.test.tsx",
    "apps/web/components/task/chat/messages/tool-subagent-message.tsx",
    "apps/web/components/task/chat/messages/tool-subagent-message.test.tsx",
    "apps/web/components/task/chat/messages/expandable-row.tsx",
    "apps/web/components/task/chat/messages/use-expand-state.ts",
    "apps/web/components/task/chat/messages/tool-execute-message.tsx",
    "apps/web/components/task/chat/messages/tool-execute-message.test.tsx",
    "apps/web/components/task/chat/messages/shell-output-disclosure.tsx",
    "apps/web/components/task/chat/messages/permission-action-row.tsx",
    "apps/web/components/task/chat/messages/thinking-message.tsx",
    "apps/web/e2e/fixtures/test-base.ts",
    "apps/web/e2e/helpers/transcript-scroll.ts",
    "apps/web/e2e/playwright.config.ts",
    "apps/web/e2e/tests/chat/reading-stability-helpers.ts",
    "apps/web/src/locales/en/chat.json",
    "apps/web/src/locales/fr/chat.json",
    "apps/web/src/locales/ja/chat.json",
    "apps/web/src/locales/ko/chat.json",
    "apps/web/src/locales/pseudo/chat.json",
    "apps/web/src/locales/pt-pt/chat.json",
    "apps/web/src/locales/zh-cn/chat.json",
    "apps/web/src/locales/zh-hk/chat.json",
    "apps/web/src/locales/zh-tw/chat.json",
    "apps/web/e2e/tests/chat/compact-activity.spec.ts",
    "apps/web/e2e/tests/chat/auto-scroll-toggle.spec.ts",
    "apps/web/e2e/tests/chat/subagent.spec.ts",
    "apps/web/e2e/tests/chat/tool-execute-output.spec.ts",
    "apps/web/e2e/tests/chat/automatic-permission-presentation.spec.ts",
    "apps/web/e2e/tests/chat/unread-divider.spec.ts",
    "apps/web/e2e/tests/chat/mobile-compact-activity.spec.ts",
    "apps/web/e2e/tests/chat/mobile-auto-scroll-toggle.spec.ts",
    "apps/web/e2e/tests/chat/mobile-subagent.spec.ts",
    "apps/web/e2e/tests/chat/mobile-tool-execute-output.spec.ts",
    "apps/web/e2e/tests/chat/mobile-automatic-permission-presentation.spec.ts",
    "apps/web/e2e/tests/chat/mobile-unread-divider.spec.ts",
    "apps/web/components/task/chat/messages/activity-disclosure.tsx",
    "apps/web/components/task/chat/messages/activity-label.ts",
    "apps/web/components/task/chat/messages/activity-permissions.tsx",
    "apps/web/e2e/tests/chat/compact-activity-helpers.ts",
    "apps/web/components/task/chat/use-chat-panel-state.ts",
    "apps/web/e2e/helpers/tool-file-opening.ts",
    "apps/web/e2e/tests/chat/shell-output-echo.spec.ts",
    "apps/web/e2e/tests/system/mobile-tool-payload-retention.spec.ts",
    "apps/web/e2e/tests/system/tool-payload-retention.spec.ts",
    "apps/web/components/task/chat/messages/tool-edit-message.tsx",
    "apps/web/components/task/chat/messages/tool-edit-message.test.tsx",
    "apps/web/components/task/chat/messages/tool-read-message.test.tsx",
    "apps/web/components/task/task-chat-panel.tsx",
    "apps/web/components/task/task-chat-panel.scroll-target.test.tsx",
    "apps/web/e2e/helpers/incremental-shell-output.ts",
    "apps/web/e2e/helpers/posted-context.ts",
    "apps/web/e2e/pages/session-page.ts",
    "apps/web/e2e/tests/chat/durable-agent-message-segments.spec.ts",
    "apps/web/e2e/tests/chat/mcp-list-counts-helpers.ts",
    "apps/web/e2e/tests/chat/message-pagination-helpers.ts",
    "apps/web/e2e/tests/chat/message-pagination.spec.ts",
    "apps/web/e2e/tests/chat/mobile-message-pagination.spec.ts",
    "apps/web/e2e/tests/chat/permission-approval.spec.ts",
    "apps/web/e2e/tests/chat/quick-chat-created-task-environment-flow.ts",
    "apps/web/e2e/tests/docker/quick-chat-environment.spec.ts",
    "apps/web/e2e/tests/review/mobile-walkthrough.spec.ts",
    "apps/web/e2e/tests/review/walkthrough.spec.ts",
    "apps/web/e2e/tests/session/resilient-output-delivery.spec.ts",
    "apps/web/e2e/tests/session/stall-notice-recovery.spec.ts",
    "apps/web/e2e/tests/task/chat-read-absolute-workspace-path.spec.ts",
    "apps/web/e2e/tests/task/chat-read-multi-file.spec.ts",
    "apps/web/e2e/tests/task/chat-read-tilde-missing.spec.ts",
    "apps/web/e2e/tests/task/mobile-file-viewer.spec.ts",
    "apps/web/e2e/tests/task/opencode-scheduled-turn.spec.ts"
  ],
  "scenarios": [
    {
      "id": "interrupt",
      "ac": [
        "AC-UI-COMPACT-ACTIVITY-002.1",
        "AC-UI-COMPACT-ACTIVITY-002.2",
        "AC-UI-COMPACT-ACTIVITY-002.3",
        "AC-UI-COMPACT-ACTIVITY-002.4"
      ],
      "owner": "02-render-and-anchor",
      "setup": "Queued motion, wheel catch-up and delayed resize",
      "action": "Inspect, replace root, fire stale callback, reverse resize and scroll order",
      "expected": "No pending write, saved preference intact, normal append avoids synchronous layout reads",
      "check": "Vitest interrupt, reading and restore with instrumented setters and geometry getters",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "live",
      "ac": [
        "AC-UI-COMPACT-ACTIVITY-001.1",
        "AC-UI-COMPACT-ACTIVITY-001.4",
        "AC-UI-COMPACT-ACTIVITY-002.1"
      ],
      "owner": "02-render-and-anchor",
      "setup": "Follow latest in task and Quick Chat, initially short then overflowing",
      "action": "Send multiline prompt, stream first to seventh tool, interleave Thinking, resize composer, end with prose and new turn",
      "expected": "One stable line per run, accurate summary and separate reply, latest footer visible",
      "check": "Compare row keys, counts, height, bottom gap and prompt bounds against UI-01",
      "surfaces": [
        "desktop/first",
        "desktop/seventh",
        "desktop/settled",
        "phone/first",
        "phone/seventh",
        "phone/settled"
      ],
      "cadence": "integrated"
    },
    {
      "id": "parallel",
      "ac": [
        "AC-UI-COMPACT-ACTIVITY-001.2",
        "AC-UI-COMPACT-ACTIVITY-001.3",
        "AC-UI-COMPACT-ACTIVITY-001.4",
        "AC-UI-COMPACT-ACTIVITY-001.5"
      ],
      "owner": "02-render-and-anchor",
      "setup": "Two background commands and two same-name agents with long titles",
      "action": "Open one reviewer, append children and finish siblings out of order, cancel one, replay",
      "expected": "Only chosen body opens, child count, result, failure or cancellation and status remain accurate",
      "check": "UI-01 compare sibling IDs, accessible states, focus, hitboxes and overflow",
      "surfaces": [
        "desktop/parallel",
        "desktop/reviewer",
        "desktop/cancelled",
        "phone/parallel",
        "phone/reviewer",
        "phone/cancelled"
      ],
      "cadence": "integrated"
    },
    {
      "id": "inspect",
      "ac": [
        "AC-UI-COMPACT-ACTIVITY-001.3",
        "AC-UI-COMPACT-ACTIVITY-001.5",
        "AC-UI-COMPACT-ACTIVITY-002.2",
        "AC-UI-COMPACT-ACTIVITY-002.3"
      ],
      "owner": "02-render-and-anchor",
      "setup": "At latest with tall history, repeated commands and delayed output, each motion mode",
      "action": "Toggle group, repeat, command and output by keyboard or tap, delay response, fail then retry, stream and collapse rapidly",
      "expected": "Each header holds, choices survive changes, hidden output stops fetching, focus remains, short range clamps",
      "check": "UI-01 frame trace, aria-expanded, network counts, retry body and following after a fitting toggle",
      "surfaces": [
        "desktop/history",
        "desktop/command",
        "desktop/loading",
        "desktop/retry",
        "desktop/collapsed",
        "phone/history",
        "phone/command",
        "phone/loading",
        "phone/retry",
        "phone/collapsed"
      ],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "attention",
      "ac": [
        "AC-UI-COMPACT-ACTIVITY-001.4",
        "AC-UI-COMPACT-ACTIVITY-001.5",
        "AC-UI-COMPACT-ACTIVITY-002.1",
        "AC-UI-COMPACT-ACTIVITY-002.3"
      ],
      "owner": "02-render-and-anchor",
      "setup": "Closed group with nested permission, separate question and failed tool, run following and paused",
      "action": "Allow once, repeat with deny, answer question, complete later call",
      "expected": "Exactly one usable action per request, no hidden question or lost failure, paused reader stays put",
      "check": "UI-01 request and response counts, resolved controls, failure label and frame trace",
      "surfaces": [
        "desktop/approval",
        "desktop/denied",
        "desktop/question",
        "desktop/failed",
        "phone/approval",
        "phone/denied",
        "phone/question",
        "phone/failed"
      ],
      "cadence": "integrated"
    },
    {
      "id": "reading",
      "ac": [
        "AC-UI-COMPACT-ACTIVITY-002.1",
        "AC-UI-COMPACT-ACTIVITY-002.2",
        "AC-UI-COMPACT-ACTIVITY-002.3"
      ],
      "owner": "02-render-and-anchor",
      "setup": "Overflow with follow on, off at bottom and paused near bottom in separate runs",
      "action": "Move up slightly during motion, scroll output to edge then chain, settle work above and below, return manually or Jump and append",
      "expected": "Hold visible row, preserve disabled offset, resume only enabled, one-time jump works",
      "check": "Frame trace, nested and outer offsets, gap, toggle and next reply on UI-01",
      "surfaces": [
        "desktop/paused",
        "desktop/disabled",
        "desktop/nested",
        "desktop/returned",
        "phone/paused",
        "phone/disabled",
        "phone/nested",
        "phone/returned"
      ],
      "cadence": "integrated"
    },
    {
      "id": "restore",
      "ac": [
        "AC-UI-COMPACT-ACTIVITY-001.3",
        "AC-UI-COMPACT-ACTIVITY-002.3",
        "AC-UI-COMPACT-ACTIVITY-002.4"
      ],
      "owner": "02-render-and-anchor",
      "setup": "Open child in partial history, two sessions, cached Quick Chat and unread target",
      "action": "Prepend matching history, resize, hide and reactivate desktop tab or switch phone session, reconnect, fail refresh, navigate to grouped then removed target",
      "expected": "Surviving child stays open on prepend, no double correction, own session placement and navigation win over stale output",
      "check": "Track IDs, offsets, target visibility and pagination requests across UI-01 restoration",
      "surfaces": [
        "desktop/prepend",
        "desktop/resized",
        "desktop/switched",
        "desktop/reconnected",
        "desktop/targeted",
        "phone/prepend",
        "phone/resized",
        "phone/switched",
        "phone/reconnected",
        "phone/targeted"
      ],
      "cadence": "integrated"
    }
  ]
}
```

## Verification

Run interrupt and inspect first. The most serious failure is a single painted jump while a late output response races another disclosure. Seed deterministic held turns, arm watchWs before navigation and causal waits before actions. Use the existing reading stability helper pattern. Sample each animation frame from before input through settled layout and a subsequent append. Record scrollTop, root height, content height, header or surviving child offset, focus, row identity and bottom gap. Require maximum reachable displacement <= 1 CSS px across all frames. At clamps assert the actual nearest edge. For followers require a settled gap below 3px and an unclipped footer. Verify no bounce on reversal.

Exercise normal, reduced and disabled motion. Include wheel, touch, keyboard and scrollbar input, nested boundary chaining, off-at-bottom append, explicit re-enable, loading and disappearing preparation, hidden tab delivery, idle and active refresh, desktop pane resizing and phone keyboard-sized viewport shrink and restore. Check phone and narrow fine-pointer targets >= 44px, long pseudo labels and no page overflow. Compare each capture to UI-01 with the [UI review](../../../.agents/skills/qa/references/ui-review.md). Retain desktop and phone captures for every surface plus traces and request logs. Use the managed build and matching suites below. Run the new cases in Task Chat and cover live, inspect, reading and restore in Quick Chat as well.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/task/task-chat-panel.scroll-target.test.tsx components/task/chat/messages/tool-read-message.test.tsx components/task/chat/messages/tool-edit-message.test.tsx hooks/chat-activity.test.ts hooks/use-processed-messages.test.ts components/task/chat/message-list-native.test.tsx components/task/chat/message-list-native-scroll.test.ts components/task/chat/use-chat-scroll-motion.test.tsx components/task/chat/messages/turn-group-message.test.tsx components/task/chat/messages/tool-subagent-message.test.tsx components/task/chat/messages/tool-execute-message.test.tsx)
(cd apps/web && pnpm exec oxlint -c oxlint.config.mjs --deny-warnings hooks/chat-activity.ts hooks/chat-activity.test.ts components/task/chat/types.ts lib/types/http.ts hooks/use-processed-messages.ts hooks/use-processed-messages.test.ts components/task/chat/message-list-shared.tsx components/task/chat/message-list-native.tsx components/task/chat/message-list-native.test.tsx components/task/chat/message-list-native-scroll.ts components/task/chat/message-list-native-scroll.test.ts components/task/chat/chat-motion.tsx components/task/chat/chat-scroll-motion.ts components/task/chat/use-chat-scroll-motion.ts components/task/chat/use-chat-scroll-motion.test.tsx components/task/chat/message-renderer.tsx components/task/chat/messages/turn-group-message.tsx components/task/chat/messages/turn-group-message.test.tsx components/task/chat/messages/tool-subagent-message.tsx components/task/chat/messages/tool-subagent-message.test.tsx components/task/chat/messages/expandable-row.tsx components/task/chat/messages/use-expand-state.ts components/task/chat/messages/tool-execute-message.tsx components/task/chat/messages/tool-execute-message.test.tsx components/task/chat/messages/shell-output-disclosure.tsx components/task/chat/messages/permission-action-row.tsx components/task/chat/messages/thinking-message.tsx)
(cd apps/web && pnpm run i18n:check && pnpm run typecheck)
make build-web
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/chat/compact-activity.spec.ts tests/chat/auto-scroll-toggle.spec.ts tests/chat/subagent.spec.ts tests/chat/tool-execute-output.spec.ts tests/chat/automatic-permission-presentation.spec.ts tests/chat/unread-divider.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/chat/mobile-compact-activity.spec.ts tests/chat/mobile-auto-scroll-toggle.spec.ts tests/chat/mobile-subagent.spec.ts tests/chat/mobile-tool-execute-output.spec.ts tests/chat/mobile-automatic-permission-presentation.spec.ts tests/chat/mobile-unread-divider.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.test.py
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/web/hooks/use-processed-messages.ts`
- `apps/web/components/task/chat/message-list-native.tsx`
- `apps/web/components/task/chat/message-list-native-scroll.ts`
- `apps/web/components/task/chat/messages/turn-group-message.tsx`
- `apps/web/components/task/chat/messages/tool-subagent-message.tsx`
- `apps/web/src/locales/en/chat.json`
- `apps/web/src/locales/fr/chat.json`
- `apps/web/src/locales/ja/chat.json`
- `apps/web/src/locales/ko/chat.json`
- `apps/web/src/locales/pseudo/chat.json`
- `apps/web/src/locales/pt-pt/chat.json`
- `apps/web/src/locales/zh-cn/chat.json`
- `apps/web/src/locales/zh-hk/chat.json`
- `apps/web/src/locales/zh-tw/chat.json`
- `apps/web/e2e/tests/chat/compact-activity.spec.ts`
- `apps/web/e2e/tests/chat/mobile-compact-activity.spec.ts`

## Dependencies

01-project-activity supplies the compact mode and member lookup.

## Risks

A late measurement may override a navigation or browser anchoring may compete with inspection.

## Parallelism

`sequential`

## Inputs

[Requirements](../../specs/ui/requirements/compact-chat-activity.md) and [design](../../specs/ui/system-design/compact-chat-activity.md). Use the scenario input list for source and fixture dependencies.

## Resume

```json
{
  "progress": "Implemented native activity groups, job disclosures, permission handling, labels, output and reading anchors. Fixed the loss of manual detail state across parent collapse. Keep unknown turns separate per the design and retain the member lookup fallback for navigation.",
  "files": "See Scenarios inputs for native chat, tests, locale catalogs and Playwright helpers.",
  "evidence": "Eleven Vitest suites passed 382 tests. Four regressions failed before remediation and passed afterward for invalid date rollover, activity insertion above the reader, equal-height output settlement and disclosure transfer when splitting a group. Live activity tests now wait for command delivery and turn completion. Both compact runs and the two desktop compaction recovery cases passed. Reproduced and fixed missed navigation to folded tools, focus loss on the second command and premature follow on placeholder resize. The new read test failed at reopening before the fix and passed afterward. Both compact activity cases passed on desktop and phone with retries disabled, with zero pixels of header movement. Eleven adjacent desktop and nine phone tests passed for nested scrolling, approvals, subagent and output behavior. Used the PR workflow backend and plugin artifacts with the local web build after shared compiler contention. All 32 cases from the earlier failed CI run passed across local desktop, mobile and Docker reruns. The tool-only opening cases verify zero older requests before upward input and a visible stored prompt afterward. Both viewport runs also verified deep pagination and the prepend anchor. Private logs are in .kandev/fix.",
  "remaining": "Complete the remaining browser evidence. Verify the running and settled views in both chat surfaces, especially delayed output, gesture interruption and session restoration.",
  "next": "Run the managed desktop and phone journeys in Verification with matching binaries. Inspect frame traces, permission counts, follow behavior and captures. Record the scenario receipts before marking this order done."
}
```

## Results

```json
[]
```
