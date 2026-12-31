---
id: "03-panel-rows"
specification_version: 1
title: "Two-line panel rows"
status: in_progress
wave: 3
depends_on:
  - "02-compact-summary"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-AGENT-SUBSCRIPTIONS-005
acceptance_criteria:
  - AC-TASKS-AGENT-SUBSCRIPTIONS-005.2
  - AC-TASKS-AGENT-SUBSCRIPTIONS-005.3
  - AC-TASKS-AGENT-SUBSCRIPTIONS-005.4
  - AC-TASKS-AGENT-SUBSCRIPTIONS-005.10
  - AC-TASKS-AGENT-SUBSCRIPTIONS-005.15
system_design:
  - ../../specs/tasks/system-design/agent-subscriptions.md
---
# Task 03: Two-line panel rows

## Summary

Replace the panel's cards with the summary's two-line rows in all three tabs.

## In scope

- One shared row for the summary and the panel. Remove `SubscriptionRow` once
  nothing uses it.
- Expandable details: Observing or Waiting, age, wake count, last wake, last
  check and delivery retry timing. The row's text is the disclosure control; the
  target link and stop button stay separate controls.
- Watched by rows titled with the watcher's task and session. The read adds
  `subscriber_task_title` and `subscriber_session_name` under the same
  workspace rule as target names.
- History rows with end reason, time and wake count.
- PR automation as compact rows that keep the existing popover controls.
- `checks_stalled` copy: "CI stuck {{time}}" as state. It is not a condition.
- Remove the desktop panel's inner title and session count badges.
- Localized copy in every locale, public docs, updated browser cases.

## Out of scope

Tabs, removal confirmation, loading and error states, and delivery.

## UI previews

- **UI-06 / panel:** approved before/after mocks in ignored local
  `apps/web/.pr-assets/panel-before-after-{desktop,phone}.png`. The mock shows
  one row expanded. Details start collapsed. Row spacing matches the summary.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/task/handlers/agent_subscriptions_handlers.go",
    "apps/backend/internal/task/handlers/agent_subscriptions_handlers_test.go",
    "apps/web/lib/api/domains/agent-subscriptions-api.ts",
    "apps/web/components/task/subscriptions/subscription-compact-row.tsx",
    "apps/web/components/task/subscriptions/subscription-display.ts",
    "apps/web/components/task/subscriptions/subscription-display.test.ts",
    "apps/web/components/task/subscriptions/subscription-lists.tsx",
    "apps/web/components/task/subscriptions/subscriptions-panel.tsx",
    "apps/web/src/locales/en/task.json",
    "apps/web/e2e/tests/chat/subscriptions-panel-helpers.ts",
    "apps/web/e2e/tests/chat/agent-subscriptions-helpers.ts",
    "apps/web/e2e/tests/chat/subscriptions-panel.spec.ts",
    "apps/web/e2e/tests/chat/mobile-subscriptions-panel.spec.ts",
    "docs/public/agent-communication.md"
  ],
  "scenarios": [
    {
      "id": "panel-rows",
      "ac": [
        "AC-TASKS-AGENT-SUBSCRIPTIONS-005.15",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-005.2",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-005.3",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-005.4",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-005.10"
      ],
      "owner": "03-panel-rows",
      "setup": "One, then two subscriber sessions; a waiting, a retrying and a stalled-CI watch; a watcher from another task; ended watches; one pull request with automation on",
      "action": "Open each tab on desktop and phone; expand and collapse a row by pointer and keyboard; open a target link; cancel and confirm removal",
      "expected": "Two-line rows; details only in the expanded row; session headings only with two sessions; the watcher's task named in Watched by; end reason and wake count in History; retry timing in details; one panel title on phone and none on desktop; controls at least 44px on touch; no horizontal scrolling",
      "check": "Extend the existing subscriptions-panel Playwright cases on both projects; inspect captures.",
      "surfaces": [
        "desktop/watching",
        "desktop/watched-by",
        "desktop/history",
        "phone/watching",
        "phone/watched-by",
        "phone/history"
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

Implemented the shared compact row across Watching, Watched by, and History.
Details start collapsed behind an accessible disclosure button; target links
and Stop watching remain sibling controls. Watched by rows show the watcher
task and session from same-workspace backend projections. History shows the
end reason, end time, and wake count. PR automation controls keep their existing
popover behavior. `checks_stalled` appears as a CI stuck state and is omitted
from selectable conditions. Desktop panel title and session count badges are
removed. Copy is present in all locales, including hand-edited `zh-hk` and
`zh-tw`, and the pseudo catalog was regenerated.

- `TestAgentSubscriptionsHandlersNameTargets` covers watcher and target names,
  including same-workspace visibility.
- Desktop panel E2E checks collapsed/expanded keyboard behavior, separate
  target link, details, retry timing, conditional session headings, watcher
  title, CI stuck state, PR conditions, History, and removal. The full desktop
  set also covers watch-chip behavior and focus recovery.
- Phone panel E2E checks 44px disclosure and link targets, the same tab content,
  details and removal, plus responsive containment. The full phone set also
  covers watch-chip behavior and focus recovery.
- The first desktop E2E attempts found stale selectors and summary-fixture
  assumptions. Those assertions and the retry-details check were corrected;
  the final full desktop and phone commands both passed.

Verification passed:

```text
(cd apps/backend && go test ./internal/task/handlers -run AgentSubscription) — PASS
(cd apps/web && npx vitest run components/task/subscriptions) — PASS (13 tests)
(cd apps/web && pnpm run typecheck && pnpm run i18n:check) — PASS
(cd apps/web && e2e/scripts/run-e2e.sh --host -- tests/chat/subscriptions-panel.spec.ts tests/chat/subscription-watch-review.spec.ts tests/chat/agent-subscriptions.spec.ts) — PASS (7 tests)
(cd apps/web && e2e/scripts/run-e2e.sh --host --no-build --project mobile-chrome -- tests/chat/mobile-subscriptions-panel.spec.ts tests/chat/mobile-subscription-watch-review.spec.ts tests/chat/mobile-agent-subscriptions.spec.ts) — PASS (7 tests)
git diff --check — PASS
```

Final visual QA then changed the panel to match UI-06:

- Titles link on desktop. On touch the link is in the details, so titles keep
  their width. A chevron marks rows that expand.
- Details sit under the row on one line and no longer move the row's icons.
- History rows do not expand: they show end reason, time, wake count and last
  wake, and link to the target.
- PR automation uses compact rows. `PRStatusChip` replaces the read-only
  `PRTaskIcon`, so the panel reaches the automation switches.
- The responsive summary check waits for the open animation. It had measured a
  scaled popover once.

After these changes the desktop (7) and phone (7) specs passed, except one run
of the responsive check described above. With the wait added, that check
passed 12 of 12 desktop and 3 of 3 phone repeats. Typecheck, lint, i18n and
component tests passed.

Captures: ignored local `apps/web/.pr-assets/final-{desktop,phone}.png` and
`final-message-desktop.png`.

Status stays `in_progress` until delivery records receipts for the final files.
