---
created: 2026-12-30
status: draft
requirements:
  - REQ-TASKS-AGENT-SUBSCRIPTIONS-005
system_design:
  - ../../specs/tasks/system-design/agent-subscriptions.md
legacy_specs: []
---
# Implementation Plan: Subscription watch chip

## Overview

Move the watch entry point from session chrome to the conversation status row,
opening the existing subscriptions UI. One vertical work order owns the change.
Tasks remains the owner because subscription identity and lifecycle are task
contracts. No new architecture or agent-specific transport is required.

## Scope

In scope: session-scoped chip, removal of desktop/mobile tab indicators, panel
entry and focus, existing row actions, localization, desktop/phone regressions.
Out of scope: new subscription creation UI, delivery changes, new providers,
ACP changes, filters, polling, and redesigning unrelated panel content.
Publication is deferred to the assigned PR step.

## Decisions

User confirmed the chip and removal of the tab bell on 2026-12-30. Reuse the
existing task-wide grouped panel, with no new filtering model. Zero watches
hides the chip; menu access remains. This is a routine presentation choice.
The concept board may exaggerate button width; the sizing contract below wins.

## Technical approach

See the owning design Frontend section. Add SubscriptionWatchChip beside
BackgroundWorkChip, use the existing session-scoping contract and task-level hydration, open the summary popover/drawer first, then View all
via addSubscriptionsPanel or a full-height touch drawer, and explicitly
select Watching on activation. Audit non-dock conversation hosts and provide
shared panel-content fallback where needed. Remove both bell consumers.
Update the public agent-communication subscriptions section during implementation.

## UI previews

The generated concept board at `apps/web/.pr-assets/subscription-watch-chip-concept.png`
(ignored local preview) shows UI-01 through UI-03. It is illustrative,
not implementation evidence. Per the current Kandev rendering instruction,
conversation previews use images rather than ASCII or a separate HTML app.

- **UI-01 / desktop and phone chat:** Clean agent tabs with no watch counts.
  Above the input: Background jobs chip, then Watching 1 chip, then existing
  queue controls. Both chips retain their own meanings. Watching hides at zero.
- **UI-02 / desktop panel:** Subscriptions header; Watching, Watched by,
  History tabs; subscriber-session heading and count; watch rows with target,
  mode, events, last wake, age, delivery status and Stop watching. The header
  stays fixed and the list scrolls. The chip opens a session-scoped popover. View all focuses the same panel
  and selects Watching. All sessions remain visible, grouped by subscriber.
- **UI-03 / phone:** Chip opens a background-jobs-style summary bottom drawer; View all
  opens the existing full-height subscriptions content, with Back to chat, three compact tabs, and stacked rows. One list
  scroll owner; safe-area clearance. Chip/button sizing matches background jobs,
  including 44px minimum touch targets. Stop watching is intrinsic-width, not a full-width
  destructive primary action. Closing restores chip/composer focus.
- **UI-04 / recovery:** No initial numeric claim while loading. Initial error
  gives a Subscriptions action; panel offers Retry. Cached refresh failure
  marks data stale. Removal failure keeps the row and error visible. Removing
  the last watch leaves the open panel and History accessible. Canceling the
  confirmation leaves the watch intact.

These groupings, entry points and states are required; mock text and spacing
are illustrative. UI-01/02/03 cover 005.7/11/13; UI-04 covers 005.5/6/12.

## Tests

Reuse selector and hook tests for scoping and stale reads; extend chat status
bar coverage only for the new integration. Existing Playwright cases own
rendered markup, confirmation, focus, recovery and responsive behavior.

## E2E tests

Task 01 maps each AC to five scenarios in the existing desktop/phone panel and
real mock-agent subscription tests. Simulated read errors prove UI recovery;
real API readback proves persisted removal. No live third-party credentials
are needed for this presentation change. Broad backend verification is not
required; all focused frontend checks stay local without later-gate waivers.

## Work orders

- [ ] [Task 01: Composer watch chip and panel entry](task-01-watch-chip.md)
- [ ] [Task 02: Compact summary rows](task-02-compact-summary.md)
- [ ] [Task 03: Two-line panel rows](task-03-panel-rows.md)

## Verification results

Design handoff returned `action=ready`. Catalog validation, full specification
lint, 36 specification-linter tests and diff whitespace checks passed.
Implementation now passes 29 focused unit tests and seven distinct desktop and
seven distinct phone browser journeys, including direct chip recovery and session
switching. All nine peer review findings are addressed. TypeScript,
changed-file lint, locale integrity, docs validation and format checks pass.
Actual screenshots and SHA-256-bound scenario receipts are in Task 01.
Publication remains deferred; no commit or PR was created.

Task 02 supersedes the summary-row appearance in Task 01's captures and
receipts. Its own evidence is in the Task 02 work order.

## Risks

Removing bell consumers must not remove task-level hydration. A task-wide panel
count can differ from a session chip, so retain visible subscriber headings.
The highest-risk flow is switching sessions during a late read, then removing
the last watch: no other-session count, closed panel or lost focus is allowed.
Existing package receipts remain historical; this package owns fresh UI proof.

## Screenshot-based alternatives (2026-12-30)

The user requested closer Kandev styling and before/after choices. Actual
current desktop chat, desktop panel and 390px phone captures are in ignored
`apps/web/.pr-assets/watch-before-{chat,panel,phone}.png`. They use synthetic
sessions and a watch in an isolated instance; they prove the existing rendered
layout, not live provider delivery. The instance was stopped after capture.

Options A (direct side panel), B (quick popover with View all), and C (inline
list above composer) are screenshot-based image mockups, not running UI. The
user selected B and explicitly authorized implementation, matching background
jobs popover/drawer behavior. Requirements, design and scenarios now use B. All options
remove the session-tab watch indicator and retain the existing full list.

## Compact summary rows (2026-12-30)

A design check on the running app found that summary rows reused the full panel
card: 114 to 154px each on desktop, so two of three watches needed scrolling.
The user approved a two-line mock that also lists each watch's conditions, and
authorized implementation. Task 02 owns it. The user then approved the matching panel
mocks, owned by Task 03.
