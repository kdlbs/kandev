---
id: "01-watch-chip"
specification_version: 1
title: "Composer watch chip and panel entry"
status: in_progress
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-AGENT-SUBSCRIPTIONS-005
acceptance_criteria:
  - AC-TASKS-AGENT-SUBSCRIPTIONS-005.5
  - AC-TASKS-AGENT-SUBSCRIPTIONS-005.6
  - AC-TASKS-AGENT-SUBSCRIPTIONS-005.7
  - AC-TASKS-AGENT-SUBSCRIPTIONS-005.8
  - AC-TASKS-AGENT-SUBSCRIPTIONS-005.9
  - AC-TASKS-AGENT-SUBSCRIPTIONS-005.10
  - AC-TASKS-AGENT-SUBSCRIPTIONS-005.11
  - AC-TASKS-AGENT-SUBSCRIPTIONS-005.12
  - AC-TASKS-AGENT-SUBSCRIPTIONS-005.13
system_design:
  - ../../specs/tasks/system-design/agent-subscriptions.md
---
# Task 01: Composer watch chip and panel entry

## Summary

Deliver the chip and reuse the subscriptions panel on desktop and phones.
Remove old session indicators without changing watch delivery.

## In scope

Chip, panel-open intent, focus, zero/error states, localized row-action label,
removing tab indicators, public documentation and affected existing regressions.

## Out of scope

Backend delivery, new providers, manual subscription creation and new filters.

## Acceptance

- Session counts and panel navigation match 005.7/11/12 in every chat host.
- Existing confirmation, modes, history and retries remain usable.
- Desktop and phone captures prove sizing, focus, overflow and localization.

## UI previews

The generated concept board shows UI-01 through UI-03. It is illustrative,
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

Full composition: [plan previews](plan.md#ui-previews).

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/task/chat/chat-status-bar.tsx",
    "apps/web/components/task/chat/chat-status-bar.test.tsx",
    "apps/web/components/task/subscriptions/subscription-watch-chip.tsx",
    "apps/web/components/task/subscriptions/subscriptions-panel.tsx",
    "apps/web/components/task/subscriptions/subscriptions-mobile-area.tsx",
    "apps/web/components/task/subscriptions/subscriptions-panel-primitives.tsx",
    "apps/web/components/task/session-tab.tsx",
    "apps/web/components/task/mobile/mobile-sessions-section.tsx",
    "apps/web/components/task/mobile/session-mobile-layout.tsx",
    "apps/web/lib/state/dockview-store.ts",
    "apps/web/lib/state/dockview-extra-panel-actions.ts",
    "apps/web/lib/state/slices/agent-subscriptions/agent-subscriptions-slice.ts",
    "apps/web/hooks/domains/task/use-task-subscriptions.ts",
    "apps/web/lib/state/slices/agent-subscriptions/agent-subscriptions-slice.test.ts",
    "apps/web/hooks/domains/task/use-task-subscriptions.test.tsx",
    "docs/public/agent-communication.md",
    "apps/web/e2e/tests/chat/mobile-agent-subscriptions.spec.ts",
    "apps/web/e2e/tests/chat/subscriptions-panel-helpers.ts",
    "apps/web/e2e/tests/chat/mobile-subscriptions-panel.spec.ts",
    "apps/web/e2e/tests/chat/agent-subscriptions.spec.ts",
    "apps/web/e2e/tests/chat/agent-subscriptions-helpers.ts",
    "apps/web/e2e/tests/chat/subscriptions-panel.spec.ts",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-tw/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/components/task/subscriptions/subscription-watch-summary.tsx",
    "apps/web/components/task/subscriptions/subscription-watch-surfaces.tsx",
    "apps/web/components/task/dockview-panel-content.tsx",
    "docs/plans/agent-subscriptions/plan.md",
    "docs/plans/agent-subscription-reliability/plan.md",
    "apps/web/hooks/domains/task/task-subscriptions-loader.ts",
    "apps/web/e2e/tests/chat/subscription-watch-review.spec.ts",
    "apps/web/e2e/tests/chat/mobile-subscription-watch-review.spec.ts",
    "apps/web/e2e/tests/chat/subscription-watch-review-helpers.ts"
  ],
  "scenarios": [
    {
      "id": "session-chip",
      "ac": [
        "AC-TASKS-AGENT-SUBSCRIPTIONS-005.7",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-005.11",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-005.13"
      ],
      "owner": "01-watch-chip",
      "setup": "Two sessions with distinct active observe/wait watches and a background job",
      "action": "Switch sessions; activate the chip twice; reopen from History; keyboard activate",
      "expected": "Counts stay scoped; no tab/mobile-row bell; session summary opens; View all opens one panel on Watching; jobs remain separate",
      "check": "Extend existing subscriptions-panel and agent-subscriptions Playwright cases; inspect retained captures using QA UI review guide.",
      "surfaces": [
        "desktop/chat",
        "desktop/panel",
        "phone/chat",
        "phone/panel"
      ]
    },
    {
      "id": "removal",
      "ac": [
        "AC-TASKS-AGENT-SUBSCRIPTIONS-005.5",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-005.12"
      ],
      "owner": "01-watch-chip",
      "setup": "One active watch and unsent composer draft",
      "action": "Open chip; cancel removal; then confirm; inspect History and close",
      "expected": "Cancel preserves row; confirmed removal clears chip, preserves panel and draft, records History; focus returns to composer",
      "check": "Extend existing subscriptions-panel and agent-subscriptions Playwright cases; inspect retained captures using QA UI review guide.",
      "surfaces": [
        "desktop/removal",
        "phone/removal"
      ]
    },
    {
      "id": "recovery",
      "ac": [
        "AC-TASKS-AGENT-SUBSCRIPTIONS-005.6",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-005.12"
      ],
      "owner": "01-watch-chip",
      "setup": "Initial read delayed then failed; cached read fails; retry succeeds; zero watches",
      "action": "Open menu when chip absent; retry; switch task during delayed response",
      "expected": "No false numeric count, no cross-task data, visible retry/stale states; recovery restores current count",
      "check": "Extend existing subscriptions-panel and agent-subscriptions Playwright cases; inspect retained captures using QA UI review guide.",
      "surfaces": [
        "desktop/error",
        "desktop/empty",
        "phone/error",
        "phone/empty"
      ]
    },
    {
      "id": "responsive-copy",
      "ac": [
        "AC-TASKS-AGENT-SUBSCRIPTIONS-005.8",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-005.9",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-005.10",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-005.13"
      ],
      "owner": "01-watch-chip",
      "setup": "Long target names, both modes, pending retry and translated labels",
      "action": "Open by chip at 375px, 767px, 768px and desktop; inspect capture, back and focus",
      "expected": "One scroll owner; no horizontal overflow; background-jobs sizing with 44px phone hit areas; modes/retries readable",
      "check": "Extend existing subscriptions-panel and agent-subscriptions Playwright cases; inspect retained captures using QA UI review guide.",
      "surfaces": [
        "desktop/long-labels",
        "phone/long-labels",
        "phone/narrow-fine-pointer",
        "tablet/summary"
      ]
    },
    {
      "id": "live-journey",
      "ac": [
        "AC-TASKS-AGENT-SUBSCRIPTIONS-005.7",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-005.11",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-005.12"
      ],
      "owner": "01-watch-chip",
      "setup": "Real backend mock-agent subscription scenario",
      "action": "Subscribe through MCP, open chip, deliver event, reload and remove through real API",
      "expected": "Live chip and panel agree; wake/removal persist without changing delivery semantics",
      "check": "Extend existing subscriptions-panel and agent-subscriptions Playwright cases; inspect retained captures using QA UI review guide.",
      "surfaces": [
        "desktop/live",
        "phone/live"
      ]
    }
  ],
  "deleted": [
    "apps/web/components/task/subscriptions/subscription-bell-count.tsx"
  ]
}
```

## Verification

Run the scenarios above, extending existing cases before adding tests. Use the
managed E2E runner on a fresh build; do not overlap runs. Read /e2e before
execution. Capture each declared surface and inspect visual quality and
simplicity through the QA UI review guide. The session-chip and removal flows
expose stale identity and disappearing-trigger bugs. Add any additional files
actually touched to inputs before recording evidence. Run changed-file lint
for the final TS/TSX list and the affected app build through managed E2E.
Install workspace dependencies from apps with pnpm install --frozen-lockfile
if this checkout has no node_modules.

```bash
(cd apps/web && pnpm exec vitest run lib/state/slices/agent-subscriptions/agent-subscriptions-slice.test.ts hooks/domains/task/use-task-subscriptions.test.tsx components/task/chat/chat-status-bar.test.tsx)
(cd apps/web && pnpm run i18n:check)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/chat/subscriptions-panel.spec.ts tests/chat/agent-subscriptions.spec.ts tests/chat/subscription-watch-review.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/chat/mobile-subscriptions-panel.spec.ts tests/chat/mobile-agent-subscriptions.spec.ts tests/chat/mobile-subscription-watch-review.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
python3 scripts/plan.py handoff docs/plans/subscription-watch-chip --phase implement --json
git diff --check
```

## Files likely touched

The Scenarios inputs enumerate likely source, locales, tests and public docs.
Delete subscription-bell-count.tsx only after confirming no remaining consumers;
if deleted, declare it in the scenario manifest's deleted list.

## Dependencies

None. Current subscription panel and APIs already exist.

## Risks

Task/session scope mismatch, stale reads, duplicate panels, hidden mobile entry,
and a vanished chip stealing keyboard focus. Preserve backend auth on removal.

## Parallelism

sequential

## Inputs

Owning requirement 005 and design Frontend; existing BackgroundWorkChip,
SubscriptionsMobileArea and task layout provide the interaction patterns.

## Results

Review correction: attempt 1 inferred chip scoping from helper coverage and did not
exercise chip error entry. Attempt 2 supersedes those claims with direct chip
journeys on both projects. All nine peer findings are addressed; no commit or PR.

Implemented the user-selected option B. Verification uses local browser emulation
and mock agents, not hosted providers or physical devices. The first missing-chip
regression, stale-build interruption and rendered empty-popover defect are retained
with their resolutions in the verification report. The final anchor fix has fresh
desktop full-suite and phone removal/focus proof; unaffected phone proof is reused.

```json
[
  {
    "id": "session-chip",
    "attempt": 1,
    "revision": "d4e3867497b74427128d54522cd3834428541e96",
    "digest": "6542266a2a1a5d0cae1270920bd51e078a2af32927b1ec95af72a41e7f0176d2",
    "observed": "Desktop and phone chip-to-summary-to-panel flows pass; both modes render, old badges are absent, History re-entry selects Watching once. Existing selector tests verify distinct task/session ownership.",
    "evidence": [
      "apps/web/.pr-assets/watch-implementation/verification.json"
    ],
    "sha256": {
      "apps/web/.pr-assets/watch-implementation/phone-final/chat-mobile-subscriptions--c889c--populated-row-into-history-mobile-chrome/watch-chip-phone.png": "ed0028ebc1185307cdec987ff3949f2cb3e03e1e429fcd836d6a8ad76f621b30",
      "apps/web/.pr-assets/watch-implementation/desktop-final/chat-subscriptions-panel-d-9d5ae--populated-row-into-history-chromium/watch-chip-desktop.png": "c2ad577f428aae9e221061d356da5392af96ada0ef06d479ed77428f99928c9f",
      "apps/web/.pr-assets/watch-implementation/phone-final/chat-mobile-subscriptions--c889c--populated-row-into-history-mobile-chrome/phone-watching-modes.png": "b86067b27932609ff10ec35bbf1f118e88219ce8aa0990603765b8669f0c0c4d",
      "apps/web/.pr-assets/watch-implementation/verification.json": "ebf83f42ed903a87db71c9d07ec71b0f16b5e5e8bb64d6030961377f836bc60c",
      "apps/web/.pr-assets/watch-implementation/desktop-final/chat-subscriptions-panel-d-9d5ae--populated-row-into-history-chromium/desktop-watching-modes.png": "81b8cc6a9b37112b2ad815fe41500f95f26a566f51b5d2965b4c848dfa81b642"
    },
    "verdict": "pass",
    "review": {
      "desktop/chat": {
        "capture": "apps/web/.pr-assets/watch-implementation/desktop-final/chat-subscriptions-panel-d-9d5ae--populated-row-into-history-chromium/watch-chip-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Watching is beside the composer and opens the session summary in one action.",
        "visual_verdict": "pass",
        "visual": "Compact chip and top/start popover use background-jobs sizing; no tab bell."
      },
      "desktop/panel": {
        "capture": "apps/web/.pr-assets/watch-implementation/desktop-final/chat-subscriptions-panel-d-9d5ae--populated-row-into-history-chromium/desktop-watching-modes.png",
        "simplicity_verdict": "pass",
        "simplicity": "View all opens the existing panel; reopening from History selects Watching without duplication.",
        "visual_verdict": "pass",
        "visual": "Grouped rows, modes and tabs remain legible."
      },
      "phone/chat": {
        "capture": "apps/web/.pr-assets/watch-implementation/phone-final/chat-mobile-subscriptions--c889c--populated-row-into-history-mobile-chrome/watch-chip-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "A touch chip opens the summary; View all is in the fixed header.",
        "visual_verdict": "pass",
        "visual": "375px drawer has reachable close and view-all controls without horizontal overflow."
      },
      "phone/panel": {
        "capture": "apps/web/.pr-assets/watch-implementation/phone-final/chat-mobile-subscriptions--c889c--populated-row-into-history-mobile-chrome/phone-watching-modes.png",
        "simplicity_verdict": "pass",
        "simplicity": "View all opens the full list and Back returns to the chat.",
        "visual_verdict": "pass",
        "visual": "Full-height content keeps header and tabs above scrolling rows."
      }
    }
  },
  {
    "id": "removal",
    "attempt": 1,
    "revision": "d4e3867497b74427128d54522cd3834428541e96",
    "digest": "6542266a2a1a5d0cae1270920bd51e078a2af32927b1ec95af72a41e7f0176d2",
    "observed": "Cancel, failed deletion, retry, last-watch removal, empty-summary anchoring, unsent draft and focus return pass on desktop and phone. Closed focused chip expiry also returns focus to the composer.",
    "evidence": [
      "apps/web/.pr-assets/watch-implementation/verification.json"
    ],
    "sha256": {
      "apps/web/.pr-assets/watch-implementation/verification.json": "ebf83f42ed903a87db71c9d07ec71b0f16b5e5e8bb64d6030961377f836bc60c",
      "apps/web/.pr-assets/watch-implementation/phone-recheck/chat-mobile-subscriptions--c22e5-moval-preserve-the-composer-mobile-chrome/watch-phone-removed.png": "157b9c3a99cd5b2288a2c575064fdfcb46711bf50078cfb6cc0831e635676d7b",
      "apps/web/.pr-assets/watch-implementation/desktop-final/chat-subscriptions-panel-s-4da40-moval-preserve-the-composer-chromium/watch-desktop-removed.png": "9cc83d52f5ca45da44138313d8ef0557e786c95de12563038ab72fe4ffde3610"
    },
    "verdict": "pass",
    "review": {
      "desktop/removal": {
        "capture": "apps/web/.pr-assets/watch-implementation/desktop-final/chat-subscriptions-panel-s-4da40-moval-preserve-the-composer-chromium/watch-desktop-removed.png",
        "simplicity_verdict": "pass",
        "simplicity": "Cancel preserves rows; failure permits retry; success keeps View all available and preserves the draft.",
        "visual_verdict": "pass",
        "visual": "Empty popover stays anchored above the composer after its chip disappears."
      },
      "phone/removal": {
        "capture": "apps/web/.pr-assets/watch-implementation/phone-recheck/chat-mobile-subscriptions--c22e5-moval-preserve-the-composer-mobile-chrome/watch-phone-removed.png",
        "simplicity_verdict": "pass",
        "simplicity": "Cancel and failed removal preserve the watch; closing after success restores composer focus and draft.",
        "visual_verdict": "pass",
        "visual": "Empty drawer retains a readable explanation and reachable close control."
      }
    }
  },
  {
    "id": "recovery",
    "attempt": 1,
    "revision": "d4e3867497b74427128d54522cd3834428541e96",
    "digest": "6542266a2a1a5d0cae1270920bd51e078a2af32927b1ec95af72a41e7f0176d2",
    "observed": "Read failure and retry to empty pass on desktop/phone. Hook tests verify cached watches survive refresh/removal failures and late old-task responses cannot replace selected-task data.",
    "evidence": [
      "apps/web/.pr-assets/watch-implementation/verification.json"
    ],
    "sha256": {
      "apps/web/.pr-assets/watch-implementation/desktop-final/chat-subscriptions-panel-d-7c75c-ad-error-to-the-empty-state-chromium/subscriptions-desktop-empty.png": "0d15d892956bc76faba6a4c608730891b3fda30f7f1bad295a810f1cfd9e1c9e",
      "apps/web/.pr-assets/watch-implementation/phone-final/chat-mobile-subscriptions--ca576-ntained-and-returns-to-chat-mobile-chrome/subscriptions-phone-error.png": "d2ab9d66a2d3f61e3c4a51cf42214e058c09e477c73d140e9f00eabbb2b4d52d",
      "apps/web/.pr-assets/watch-implementation/desktop-final/chat-subscriptions-panel-d-7c75c-ad-error-to-the-empty-state-chromium/subscriptions-desktop-error.png": "c1443771a47682bbca5113a9b350fe17c41d5961547bb1516036d3f5605cc4f0",
      "apps/web/.pr-assets/watch-implementation/phone-final/chat-mobile-subscriptions--ca576-ntained-and-returns-to-chat-mobile-chrome/subscriptions-phone-empty.png": "bd265001fe7d68c6a7323919fb6283fa111b7b9030eb9394ba2b8b75b6ea99f8",
      "apps/web/.pr-assets/watch-implementation/verification.json": "ebf83f42ed903a87db71c9d07ec71b0f16b5e5e8bb64d6030961377f836bc60c"
    },
    "verdict": "pass",
    "review": {
      "desktop/error": {
        "capture": "apps/web/.pr-assets/watch-implementation/desktop-final/chat-subscriptions-panel-d-7c75c-ad-error-to-the-empty-state-chromium/subscriptions-desktop-error.png",
        "simplicity_verdict": "pass",
        "simplicity": "Read failure exposes Retry without fabricating a zero count.",
        "visual_verdict": "pass",
        "visual": "Error and retry action are visible at the top of the panel."
      },
      "desktop/empty": {
        "capture": "apps/web/.pr-assets/watch-implementation/desktop-final/chat-subscriptions-panel-d-7c75c-ad-error-to-the-empty-state-chromium/subscriptions-desktop-empty.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retry restores the empty list; menu access remains available.",
        "visual_verdict": "pass",
        "visual": "Empty explanation and three tabs fit the panel."
      },
      "phone/error": {
        "capture": "apps/web/.pr-assets/watch-implementation/phone-final/chat-mobile-subscriptions--ca576-ntained-and-returns-to-chat-mobile-chrome/subscriptions-phone-error.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retry is reachable in the existing phone view.",
        "visual_verdict": "pass",
        "visual": "Error wraps within 375px and Retry has a 44px target."
      },
      "phone/empty": {
        "capture": "apps/web/.pr-assets/watch-implementation/phone-final/chat-mobile-subscriptions--ca576-ntained-and-returns-to-chat-mobile-chrome/subscriptions-phone-empty.png",
        "simplicity_verdict": "pass",
        "simplicity": "Empty state explains how watches are created; Back returns to chat.",
        "visual_verdict": "pass",
        "visual": "Tabs and message remain contained without horizontal scrolling."
      }
    }
  },
  {
    "id": "responsive-copy",
    "attempt": 1,
    "revision": "d4e3867497b74427128d54522cd3834428541e96",
    "digest": "6542266a2a1a5d0cae1270920bd51e078a2af32927b1ec95af72a41e7f0176d2",
    "observed": "375px phone, 568x320 landscape, 767px fine pointer and 768px fine/coarse pointer summaries pass with long labels, translated copy and reachable final-row actions. All supported locales validate.",
    "evidence": [
      "apps/web/.pr-assets/watch-implementation/verification.json"
    ],
    "sha256": {
      "apps/web/.pr-assets/watch-implementation/desktop-final/chat-subscriptions-panel-w-27138-nt-at-responsive-boundaries-chromium/watch-fine-768.png": "8ee47db90f95e6cee3f1aaaf8d90813dde172dfa8ea5d45bca752cd2bd19670e",
      "apps/web/.pr-assets/watch-implementation/desktop-final/chat-subscriptions-panel-w-27138-nt-at-responsive-boundaries-chromium/watch-fine-767.png": "263a84fa851991e517f81b04f6c5d1c82e5ad7c4a8cb8593ae75d933264caa14",
      "apps/web/.pr-assets/watch-implementation/verification.json": "ebf83f42ed903a87db71c9d07ec71b0f16b5e5e8bb64d6030961377f836bc60c",
      "apps/web/.pr-assets/watch-implementation/phone-final/chat-mobile-subscriptions--89ee6-nt-at-responsive-boundaries-mobile-chrome/watch-touch-768.png": "3a35d26edd1ba3b267357cedec37bbb377c952f32821a3ebc1d25cbd93c60027",
      "apps/web/.pr-assets/watch-implementation/phone-final/chat-mobile-subscriptions--89ee6-nt-at-responsive-boundaries-mobile-chrome/watch-touch-375.png": "aec4a8d01cf77f24bcabde7aa2dfe1d01498fd5e045a7b466471d7aa82a0909d"
    },
    "verdict": "pass",
    "review": {
      "desktop/long-labels": {
        "capture": "apps/web/.pr-assets/watch-implementation/desktop-final/chat-subscriptions-panel-w-27138-nt-at-responsive-boundaries-chromium/watch-fine-768.png",
        "simplicity_verdict": "pass",
        "simplicity": "Long names and translated actions stay reachable in the summary.",
        "visual_verdict": "pass",
        "visual": "At 768px fine pointer, text wraps inside the bounded popover."
      },
      "phone/long-labels": {
        "capture": "apps/web/.pr-assets/watch-implementation/phone-final/chat-mobile-subscriptions--89ee6-nt-at-responsive-boundaries-mobile-chrome/watch-touch-375.png",
        "simplicity_verdict": "pass",
        "simplicity": "Last-row action remains reachable by scrolling the list.",
        "visual_verdict": "pass",
        "visual": "Long target names wrap within 375px without hiding action hit targets."
      },
      "phone/narrow-fine-pointer": {
        "capture": "apps/web/.pr-assets/watch-implementation/desktop-final/chat-subscriptions-panel-w-27138-nt-at-responsive-boundaries-chromium/watch-fine-767.png",
        "simplicity_verdict": "pass",
        "simplicity": "Narrow fine-pointer layout uses the same summary drawer entry.",
        "visual_verdict": "pass",
        "visual": "767px drawer keeps header actions separate from the scrolling list."
      },
      "tablet/summary": {
        "capture": "apps/web/.pr-assets/watch-implementation/phone-final/chat-mobile-subscriptions--89ee6-nt-at-responsive-boundaries-mobile-chrome/watch-touch-768.png",
        "simplicity_verdict": "pass",
        "simplicity": "Coarse pointer retains drawer interaction at tablet width.",
        "visual_verdict": "pass",
        "visual": "Translated rows and header remain contained at 768px."
      }
    }
  },
  {
    "id": "live-journey",
    "attempt": 1,
    "revision": "d4e3867497b74427128d54522cd3834428541e96",
    "digest": "6542266a2a1a5d0cae1270920bd51e078a2af32927b1ec95af72a41e7f0176d2",
    "observed": "Real backend mock-agent MCP subscriptions, chip summary, panel, exactly one persisted wake, reload and authorized removal pass on desktop and phone.",
    "evidence": [
      "apps/web/.pr-assets/watch-implementation/verification.json"
    ],
    "sha256": {
      "apps/web/.pr-assets/watch-implementation/verification.json": "ebf83f42ed903a87db71c9d07ec71b0f16b5e5e8bb64d6030961377f836bc60c",
      "apps/web/.pr-assets/watch-implementation/phone-final/chat-mobile-agent-subscrip-0273a-rsisted-wake-and-removes-it-mobile-chrome/phone-live-summary.png": "715acee421d5e0d078e128294b0fc5d14e038465acb0dcb71b981f3024ea0c94",
      "apps/web/.pr-assets/watch-implementation/desktop-final/chat-agent-subscriptions-d-12adb-rsisted-wake-and-removes-it-chromium/desktop-live-summary.png": "aee0786a4b4074bd15f7b1efd5947ac004f1ccfbeac9f40684fbc11d2b60e80f"
    },
    "verdict": "pass",
    "review": {
      "desktop/live": {
        "capture": "apps/web/.pr-assets/watch-implementation/desktop-final/chat-agent-subscriptions-d-12adb-rsisted-wake-and-removes-it-chromium/desktop-live-summary.png",
        "simplicity_verdict": "pass",
        "simplicity": "Real MCP-created watch opens through the chip, persists through reload and can be removed.",
        "visual_verdict": "pass",
        "visual": "Target, observe mode and event labels are readable in the summary."
      },
      "phone/live": {
        "capture": "apps/web/.pr-assets/watch-implementation/phone-final/chat-mobile-agent-subscrip-0273a-rsisted-wake-and-removes-it-mobile-chrome/phone-live-summary.png",
        "simplicity_verdict": "pass",
        "simplicity": "Real MCP watch is reachable through the phone chip and full list.",
        "visual_verdict": "pass",
        "visual": "Touch drawer wraps the actual target label and retains controls."
      }
    }
  },
  {
    "id": "session-chip",
    "attempt": 2,
    "revision": "d4e3867497b74427128d54522cd3834428541e96",
    "digest": "efbb2f44c2a82e9e6c61a1ed65c5fcff50b8ed036c894b09cdf252c17000d5eb",
    "observed": "Actual desktop and phone chip tests switch between two distinct owner sessions with counts 2 and 1, exclude ended and other-session rows, and assert switching adds no reads. View all resets an existing History panel even when crypto.randomUUID is unavailable. Shared loader tests cover multiple mounts, subscription events, automation changes, reconnect, StrictMode and standalone reentry.",
    "resolution": "Addressed peer review findings; previous attempts remain historical. See report for corrected coverage and retained visual evidence.",
    "evidence": [
      "apps/web/.pr-assets/watch-review/verification.json"
    ],
    "sha256": {
      "apps/web/.pr-assets/watch-review/verification.json": "b81a6ff278bc58e1330f675befc9f30e78a913069c74b9358c3a78ba489fa4d3",
      "apps/web/.pr-assets/watch-review/phone/chat-mobile-subscriptions--c889c--populated-row-into-history-mobile-chrome/watch-chip-phone.png": "ed0028ebc1185307cdec987ff3949f2cb3e03e1e429fcd836d6a8ad76f621b30",
      "apps/web/.pr-assets/watch-implementation/desktop-final/chat-subscriptions-panel-d-9d5ae--populated-row-into-history-chromium/watch-chip-desktop.png": "c2ad577f428aae9e221061d356da5392af96ada0ef06d479ed77428f99928c9f",
      "apps/web/.pr-assets/watch-implementation/phone-final/chat-mobile-subscriptions--c889c--populated-row-into-history-mobile-chrome/phone-watching-modes.png": "b86067b27932609ff10ec35bbf1f118e88219ce8aa0990603765b8669f0c0c4d",
      "apps/web/.pr-assets/watch-implementation/desktop-final/chat-subscriptions-panel-d-9d5ae--populated-row-into-history-chromium/desktop-watching-modes.png": "81b8cc6a9b37112b2ad815fe41500f95f26a566f51b5d2965b4c848dfa81b642"
    },
    "verdict": "pass",
    "review": {
      "desktop/chat": {
        "capture": "apps/web/.pr-assets/watch-implementation/desktop-final/chat-subscriptions-panel-d-9d5ae--populated-row-into-history-chromium/watch-chip-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Watching is beside the composer and opens the session summary in one action.",
        "visual_verdict": "pass",
        "visual": "Compact chip and top/start popover use background-jobs sizing; no tab bell."
      },
      "desktop/panel": {
        "capture": "apps/web/.pr-assets/watch-implementation/desktop-final/chat-subscriptions-panel-d-9d5ae--populated-row-into-history-chromium/desktop-watching-modes.png",
        "simplicity_verdict": "pass",
        "simplicity": "View all opens the existing panel; reopening from History selects Watching without duplication.",
        "visual_verdict": "pass",
        "visual": "Grouped rows, modes and tabs remain legible."
      },
      "phone/chat": {
        "capture": "apps/web/.pr-assets/watch-review/phone/chat-mobile-subscriptions--c889c--populated-row-into-history-mobile-chrome/watch-chip-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The chip opens the session summary and View all opens the full list.",
        "visual_verdict": "pass",
        "visual": "Background-jobs-style drawer has fixed header actions and contained scrolling rows."
      },
      "phone/panel": {
        "capture": "apps/web/.pr-assets/watch-implementation/phone-final/chat-mobile-subscriptions--c889c--populated-row-into-history-mobile-chrome/phone-watching-modes.png",
        "simplicity_verdict": "pass",
        "simplicity": "View all opens the full list and Back returns to the chat.",
        "visual_verdict": "pass",
        "visual": "Full-height content keeps header and tabs above scrolling rows."
      }
    }
  },
  {
    "id": "removal",
    "attempt": 2,
    "revision": "d4e3867497b74427128d54522cd3834428541e96",
    "digest": "efbb2f44c2a82e9e6c61a1ed65c5fcff50b8ed036c894b09cdf252c17000d5eb",
    "observed": "Cancel, failed deletion, retry, last-watch removal, empty-summary anchoring, unsent draft and focus return pass on desktop and phone. Closed focused chip expiry also returns focus to the composer.",
    "resolution": "Addressed peer review findings; previous attempts remain historical. See report for corrected coverage and retained visual evidence.",
    "evidence": [
      "apps/web/.pr-assets/watch-review/verification.json"
    ],
    "sha256": {
      "apps/web/.pr-assets/watch-review/verification.json": "b81a6ff278bc58e1330f675befc9f30e78a913069c74b9358c3a78ba489fa4d3",
      "apps/web/.pr-assets/watch-review/desktop-first/chat-subscriptions-panel-s-4da40-moval-preserve-the-composer-chromium/watch-desktop-remove-error.png": "22c3c1362c41a7b8e052b2ccee9b82fe4d99eec6611edc0460d970656ddc388c",
      "apps/web/.pr-assets/watch-review/phone/chat-mobile-subscriptions--c22e5-moval-preserve-the-composer-mobile-chrome/watch-phone-remove-error.png": "447db50a30270e7aa1d602655e6c68a9c92f032a20647e25401d16c07024a57e"
    },
    "verdict": "pass",
    "review": {
      "desktop/removal": {
        "capture": "apps/web/.pr-assets/watch-review/desktop-first/chat-subscriptions-panel-s-4da40-moval-preserve-the-composer-chromium/watch-desktop-remove-error.png",
        "simplicity_verdict": "pass",
        "simplicity": "Failed Stop watching preserves rows and the draft; the complete journey also verifies cancellation, removal and focus.",
        "visual_verdict": "pass",
        "visual": "Consistent Stop watching error copy is readable above retained watch rows."
      },
      "phone/removal": {
        "capture": "apps/web/.pr-assets/watch-review/phone/chat-mobile-subscriptions--c22e5-moval-preserve-the-composer-mobile-chrome/watch-phone-remove-error.png",
        "simplicity_verdict": "pass",
        "simplicity": "Failed Stop watching preserves rows and the draft; the complete journey also verifies cancellation, removal and focus.",
        "visual_verdict": "pass",
        "visual": "Consistent Stop watching error copy is readable above retained watch rows."
      }
    }
  },
  {
    "id": "recovery",
    "attempt": 2,
    "revision": "d4e3867497b74427128d54522cd3834428541e96",
    "digest": "efbb2f44c2a82e9e6c61a1ed65c5fcff50b8ed036c894b09cdf252c17000d5eb",
    "observed": "Actual desktop and phone chip tests cover initial read failure and retry, cached refresh without visible loader, cached failure with count in accessible name, known-zero failure hidden chip and an already-open retryable summary. HTTP initial errors are routed; cached status transitions are injected through the E2E store.",
    "resolution": "Addressed peer review findings; previous attempts remain historical. See report for corrected coverage and retained visual evidence.",
    "evidence": [
      "apps/web/.pr-assets/watch-review/verification.json"
    ],
    "sha256": {
      "apps/web/.pr-assets/watch-review/verification.json": "b81a6ff278bc58e1330f675befc9f30e78a913069c74b9358c3a78ba489fa4d3",
      "apps/web/.pr-assets/watch-implementation/phone-final/chat-mobile-subscriptions--ca576-ntained-and-returns-to-chat-mobile-chrome/subscriptions-phone-empty.png": "bd265001fe7d68c6a7323919fb6283fa111b7b9030eb9394ba2b8b75b6ea99f8",
      "apps/web/.pr-assets/watch-implementation/desktop-final/chat-subscriptions-panel-d-7c75c-ad-error-to-the-empty-state-chromium/subscriptions-desktop-empty.png": "0d15d892956bc76faba6a4c608730891b3fda30f7f1bad295a810f1cfd9e1c9e",
      "apps/web/.pr-assets/watch-review/phone-recovery/chat-mobile-subscription-w-0678c-ial-cached-and-empty-errors-mobile-chrome/watch-cached-error.png": "2ff9202a57bed92485e73a8e75f5046a99b5cb00214c6b0eaf014129b005652d",
      "apps/web/.pr-assets/watch-review/desktop-recovery/chat-subscription-watch-re-96f51-ial-cached-and-empty-errors-chromium/watch-cached-error.png": "63fba2d554f7460de76174072c3a592c3821fc992c77d908d4dad00cba6b3769"
    },
    "verdict": "pass",
    "review": {
      "desktop/error": {
        "capture": "apps/web/.pr-assets/watch-review/desktop-recovery/chat-subscription-watch-re-96f51-ial-cached-and-empty-errors-chromium/watch-cached-error.png",
        "simplicity_verdict": "pass",
        "simplicity": "Actual chip supports initial retry, cached error, stable refresh, session switches and known-zero hiding.",
        "visual_verdict": "pass",
        "visual": "Cached rows, count, error and Retry remain readable in the bounded summary."
      },
      "desktop/empty": {
        "capture": "apps/web/.pr-assets/watch-implementation/desktop-final/chat-subscriptions-panel-d-7c75c-ad-error-to-the-empty-state-chromium/subscriptions-desktop-empty.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retry restores the empty list; menu access remains available.",
        "visual_verdict": "pass",
        "visual": "Empty explanation and three tabs fit the panel."
      },
      "phone/error": {
        "capture": "apps/web/.pr-assets/watch-review/phone-recovery/chat-mobile-subscription-w-0678c-ial-cached-and-empty-errors-mobile-chrome/watch-cached-error.png",
        "simplicity_verdict": "pass",
        "simplicity": "Actual chip supports initial retry, cached error, stable refresh, session switches and known-zero hiding.",
        "visual_verdict": "pass",
        "visual": "Cached rows, count, error and Retry remain readable in the bounded summary."
      },
      "phone/empty": {
        "capture": "apps/web/.pr-assets/watch-implementation/phone-final/chat-mobile-subscriptions--ca576-ntained-and-returns-to-chat-mobile-chrome/subscriptions-phone-empty.png",
        "simplicity_verdict": "pass",
        "simplicity": "Empty state explains how watches are created; Back returns to chat.",
        "visual_verdict": "pass",
        "visual": "Tabs and message remain contained without horizontal scrolling."
      }
    }
  },
  {
    "id": "responsive-copy",
    "attempt": 2,
    "revision": "d4e3867497b74427128d54522cd3834428541e96",
    "digest": "efbb2f44c2a82e9e6c61a1ed65c5fcff50b8ed036c894b09cdf252c17000d5eb",
    "observed": "375px phone, 568x320 landscape, 767px fine pointer and 768px fine/coarse pointer summaries pass with long labels, translated copy and reachable final-row actions. All supported locales validate.",
    "resolution": "Addressed peer review findings; previous attempts remain historical. See report for corrected coverage and retained visual evidence.",
    "evidence": [
      "apps/web/.pr-assets/watch-review/verification.json"
    ],
    "sha256": {
      "apps/web/.pr-assets/watch-review/verification.json": "b81a6ff278bc58e1330f675befc9f30e78a913069c74b9358c3a78ba489fa4d3",
      "apps/web/.pr-assets/watch-implementation/desktop-final/chat-subscriptions-panel-w-27138-nt-at-responsive-boundaries-chromium/watch-fine-767.png": "263a84fa851991e517f81b04f6c5d1c82e5ad7c4a8cb8593ae75d933264caa14",
      "apps/web/.pr-assets/watch-review/phone/chat-mobile-subscriptions--89ee6-nt-at-responsive-boundaries-mobile-chrome/watch-touch-375.png": "aec4a8d01cf77f24bcabde7aa2dfe1d01498fd5e045a7b466471d7aa82a0909d",
      "apps/web/.pr-assets/watch-implementation/phone-final/chat-mobile-subscriptions--89ee6-nt-at-responsive-boundaries-mobile-chrome/watch-touch-768.png": "3a35d26edd1ba3b267357cedec37bbb377c952f32821a3ebc1d25cbd93c60027",
      "apps/web/.pr-assets/watch-review/desktop-first/chat-subscriptions-panel-w-27138-nt-at-responsive-boundaries-chromium/watch-fine-768.png": "8ee47db90f95e6cee3f1aaaf8d90813dde172dfa8ea5d45bca752cd2bd19670e"
    },
    "verdict": "pass",
    "review": {
      "desktop/long-labels": {
        "capture": "apps/web/.pr-assets/watch-review/desktop-first/chat-subscriptions-panel-w-27138-nt-at-responsive-boundaries-chromium/watch-fine-768.png",
        "simplicity_verdict": "pass",
        "simplicity": "Long target names wrap while final-row actions remain reachable.",
        "visual_verdict": "pass",
        "visual": "Fine-pointer popover stays bounded above the composer with pseudo-localized copy."
      },
      "phone/long-labels": {
        "capture": "apps/web/.pr-assets/watch-review/phone/chat-mobile-subscriptions--89ee6-nt-at-responsive-boundaries-mobile-chrome/watch-touch-375.png",
        "simplicity_verdict": "pass",
        "simplicity": "Long target names wrap and list scrolling reaches the last action.",
        "visual_verdict": "pass",
        "visual": "375px drawer retains readable mode labels and Stop watching controls."
      },
      "phone/narrow-fine-pointer": {
        "capture": "apps/web/.pr-assets/watch-implementation/desktop-final/chat-subscriptions-panel-w-27138-nt-at-responsive-boundaries-chromium/watch-fine-767.png",
        "simplicity_verdict": "pass",
        "simplicity": "Narrow fine-pointer layout uses the same summary drawer entry.",
        "visual_verdict": "pass",
        "visual": "767px drawer keeps header actions separate from the scrolling list."
      },
      "tablet/summary": {
        "capture": "apps/web/.pr-assets/watch-implementation/phone-final/chat-mobile-subscriptions--89ee6-nt-at-responsive-boundaries-mobile-chrome/watch-touch-768.png",
        "simplicity_verdict": "pass",
        "simplicity": "Coarse pointer retains drawer interaction at tablet width.",
        "visual_verdict": "pass",
        "visual": "Translated rows and header remain contained at 768px."
      }
    }
  },
  {
    "id": "live-journey",
    "attempt": 2,
    "revision": "d4e3867497b74427128d54522cd3834428541e96",
    "digest": "efbb2f44c2a82e9e6c61a1ed65c5fcff50b8ed036c894b09cdf252c17000d5eb",
    "observed": "Real backend mock-agent MCP subscriptions, chip summary, panel, exactly one persisted wake, reload and authorized removal pass on desktop and phone.",
    "resolution": "Addressed peer review findings; previous attempts remain historical. See report for corrected coverage and retained visual evidence.",
    "evidence": [
      "apps/web/.pr-assets/watch-review/verification.json"
    ],
    "sha256": {
      "apps/web/.pr-assets/watch-review/verification.json": "b81a6ff278bc58e1330f675befc9f30e78a913069c74b9358c3a78ba489fa4d3",
      "apps/web/.pr-assets/watch-implementation/phone-final/chat-mobile-agent-subscrip-0273a-rsisted-wake-and-removes-it-mobile-chrome/phone-live-summary.png": "715acee421d5e0d078e128294b0fc5d14e038465acb0dcb71b981f3024ea0c94",
      "apps/web/.pr-assets/watch-implementation/desktop-final/chat-agent-subscriptions-d-12adb-rsisted-wake-and-removes-it-chromium/desktop-live-summary.png": "aee0786a4b4074bd15f7b1efd5947ac004f1ccfbeac9f40684fbc11d2b60e80f"
    },
    "verdict": "pass",
    "review": {
      "desktop/live": {
        "capture": "apps/web/.pr-assets/watch-implementation/desktop-final/chat-agent-subscriptions-d-12adb-rsisted-wake-and-removes-it-chromium/desktop-live-summary.png",
        "simplicity_verdict": "pass",
        "simplicity": "Real MCP-created watch opens through the chip, persists through reload and can be removed.",
        "visual_verdict": "pass",
        "visual": "Target, observe mode and event labels are readable in the summary."
      },
      "phone/live": {
        "capture": "apps/web/.pr-assets/watch-implementation/phone-final/chat-mobile-agent-subscrip-0273a-rsisted-wake-and-removes-it-mobile-chrome/phone-live-summary.png",
        "simplicity_verdict": "pass",
        "simplicity": "Real MCP watch is reachable through the phone chip and full list.",
        "visual_verdict": "pass",
        "visual": "Touch drawer wraps the actual target label and retains controls."
      }
    }
  }
]
```
