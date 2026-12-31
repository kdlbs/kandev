---
id: "02-compact-summary"
specification_version: 1
title: "Compact summary rows"
status: in_progress
wave: 2
depends_on:
  - "01-watch-chip"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-AGENT-SUBSCRIPTIONS-005
acceptance_criteria:
  - AC-TASKS-AGENT-SUBSCRIPTIONS-005.14
system_design:
  - ../../specs/tasks/system-design/agent-subscriptions.md
---
# Task 02: Compact summary rows

## Summary

Show each watch in the chip summary on two lines, with clean names, its latest
state and the conditions that notify the agent.

## In scope

`SubscriptionCompactRow`, shared title and delivery helpers, target names in the
panel read, localized copy, public docs and affected browser assertions.

## Out of scope

Panel cards, tabs and history; delivery; change-request events (Task 03 of the
agent subscriptions plan). Pull request rows render from fixtures until then.

## Acceptance

- Rows are at most 50px high on desktop and 60px on touch, without horizontal
  scrolling. Stop buttons are at least 28px, or 44px on touch.
- Only the watch's own events are listed. An ended-only watch says so.
- Waiting mode, the last event, or the last check time appears as the state. A
  delivery problem replaces it.
- Names come from the same workspace only; a failed lookup keeps stored labels.

## UI previews

- **UI-05 / summary:** icon by target kind; title and right-aligned state;
  "Notify when:" with conditions; icon-only stop button. No row dividers.
  Approved mock: ignored local `apps/web/.pr-assets/watch-qa-conditions.png`.

Full composition: [plan previews](plan.md#ui-previews).

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/task/handlers/agent_subscriptions_handlers.go",
    "apps/backend/internal/task/handlers/agent_subscriptions_handlers_test.go",
    "apps/web/components/task/subscriptions/subscription-compact-row.tsx",
    "apps/web/components/task/subscriptions/subscription-display.ts",
    "apps/web/components/task/subscriptions/subscription-display.test.ts",
    "apps/web/components/task/subscriptions/subscription-watch-summary.tsx",
    "apps/web/e2e/tests/chat/subscriptions-panel-helpers.ts"
  ],
  "scenarios": [
    {
      "id": "compact-summary",
      "ac": [
        "AC-TASKS-AGENT-SUBSCRIPTIONS-005.14"
      ],
      "owner": "02-compact-summary",
      "setup": "Watches of each target kind: waiting, already notified, last checked, and retrying delivery with a long task name",
      "action": "Open the chip summary on desktop and phone",
      "expected": "Two-line rows within the height limits, clean names, own conditions only, retry state in place of the normal state, no horizontal scrolling",
      "check": "Focused handler, unit and existing subscription Playwright cases; inspect captures.",
      "surfaces": [
        "desktop/summary",
        "phone/summary"
      ]
    }
  ]
}
```

## Verification

```bash
(cd apps/backend && go test ./internal/task/handlers -run AgentSubscription)
(cd apps/web && npx vitest run components/task/subscriptions)
(cd apps/web && pnpm run typecheck && pnpm run i18n:check)
(cd apps/web && e2e/scripts/run-e2e.sh --host -- tests/chat/subscriptions-panel.spec.ts tests/chat/subscription-watch-review.spec.ts tests/chat/agent-subscriptions.spec.ts)
(cd apps/web && e2e/scripts/run-e2e.sh --host --no-build --project mobile-chrome -- tests/chat/mobile-subscriptions-panel.spec.ts tests/chat/mobile-subscription-watch-review.spec.ts tests/chat/mobile-agent-subscriptions.spec.ts)
```

## Results

Handler tests, 40 focused web unit tests, TypeScript, changed-file lint and locale
checks pass. Seven desktop and seven phone browser cases pass. In the running
app with fixture watches, rows measure 45px on desktop and 56px on a 390px
phone with no overflow. Captures: ignored local
`apps/web/.pr-assets/watch-compact-{desktop,phone}.png`. Pull request rows were
checked with fixtures only.

Checks passed before Task 03. Shared rows change in Task 03, so final receipts
are captured once in the closing QA pass.
