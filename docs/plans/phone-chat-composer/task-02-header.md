---
id: "02-header"
specification_version: 1
title: "Phone session actions and keyboard clearance"
status: done
wave: 2
depends_on: ["01-toolbar"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-PHONE-COMPOSER-001
  - REQ-UI-MOBILE-TASK-LAYOUT-001
  - REQ-COSTS-CONVERSATION-USAGE-003
acceptance_criteria:
  - AC-UI-PHONE-COMPOSER-001.12
  - AC-COSTS-CONVERSATION-USAGE-003.3
  - AC-COSTS-CONVERSATION-USAGE-003.5
  - AC-COSTS-CONVERSATION-USAGE-003.4
  - AC-UI-PHONE-COMPOSER-001.8
  - AC-UI-PHONE-COMPOSER-001.9
  - AC-UI-MOBILE-TASK-LAYOUT-001.2
system_design:
  - ../../specs/ui/system-design/phone-composer-actions.md
  - ../../specs/ui/system-design/mobile-task-layout.md
  - ../../specs/costs/system-design/conversation-usage.md
---

# Task 02. Phone session actions and keyboard clearance

## Summary

Move Usage and Share into the task header menu in managed phone chat.
Check the new row and session actions together with the keyboard open.

## In scope

SessionMobileTopBar, AppNavSheet task actions, ChatStatusBar visibility,
Usage and Share disclosure ownership, focus return and keyboard clearance.
Keep the existing workflow action and transcript controls.

## Out of scope

Billing arithmetic, access policy, public link publication and archived layout changes.

## Acceptance

- The header menu opens one eligible disclosure for the active session.
- The old row keeps status and scroll actions. Desktop and archived placements remain intact.
- The keyboard leaves the latest response, draft and primary actions reachable.

## ASCII UI preview

See the [combined preview](plan.md#ascii-ui-preview).

### UI-02. Managed task chat

```text
Phone before
[Status] [Threads] [Scroll] [Usage] [Share]
[Editor and toolbars]

Phone after
[Task title]                [Views] [Menu]
| Transcript                             |
[Status]              [Threads] [Scroll]
[Editor and one action row]

Menu > Task actions
[Usage] -> [Usage details | pending | unavailable]
[Share] -> [Share preview] [Close]

Desktop unchanged
[Status] [Threads] [Scroll] [Usage] [Share] [Next step]
[Editor and desktop toolbar]
```

Keep the header and editor outside the scrolling transcript. Show eligible
workflow actions before phone status. The header menu owns both relocated
entries. The next surface replaces the menu. Omit ineligible entries.
Archived Usage stays in the read-only banner. Controls and transitions
are required. Labels and spacing are illustrative. Check header, recovery
and keyboard scenarios for REQ-UI-PHONE-COMPOSER-001 .8 and .12 and
REQ-COSTS-CONVERSATION-USAGE-003 .3 to .5.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/task/mobile/phone-chat-session.ts",
    "apps/web/components/task/mobile/phone-task-navigation.tsx",
    "apps/web/components/task/share/share-dialog.tsx",
    "apps/web/components/task/mobile/session-mobile-layout.tsx",
    "docs/public/sessions-and-review.md",
    "apps/web/components/task/mobile/session-mobile-top-bar.tsx",
    "apps/web/components/task/task-chat-panel.tsx",
    "apps/web/components/task/chat/chat-status-bar.tsx",
    "apps/web/components/task/chat/conversation-usage-display.tsx",
    "apps/web/components/task/share/share-button.tsx",
    "apps/web/components/task/chat/transcript-nav-group.tsx",
    "apps/web/components/navigation/app-nav-sheet.tsx",
    "apps/web/components/task/chat/chat-input-area-docked-layout.ts",
    "apps/web/components/task/chat/chat-input-area-docked-layout.test.ts",
    "apps/web/e2e/tests/chat/conversation-usage-helpers.ts",
    "apps/web/e2e/tests/chat/share-markdown-flow.ts",
    "apps/web/e2e/tests/chat/composer-focus-after-send-helpers.ts",
    "apps/web/e2e/tests/chat/reading-stability-helpers.ts",
    "apps/web/e2e/tests/workflow/composer-action-layout-helpers.ts",
    "apps/web/components/task/mobile/session-mobile-top-bar.test.tsx",
    "apps/web/components/task/chat/chat-status-bar.test.tsx",
    "apps/web/components/task/chat/conversation-usage-display.test.tsx",
    "apps/web/e2e/tests/chat/mobile-chat-status-bar.spec.ts",
    "apps/web/e2e/tests/chat/mobile-conversation-usage.spec.ts",
    "apps/web/e2e/tests/chat/mobile-live-usage-recovery.spec.ts",
    "apps/web/e2e/tests/chat/mobile-live-usage-recovery-real.spec.ts",
    "apps/web/e2e/tests/chat/mobile-share-markdown.spec.ts",
    "apps/web/e2e/tests/chat/mobile-auto-scroll-toggle.spec.ts",
    "apps/web/e2e/tests/chat/mobile-composer-focus-after-send.spec.ts",
    "apps/web/e2e/tests/chat/conversation-usage.spec.ts",
    "apps/web/e2e/tests/chat/share-markdown.spec.ts",
    "apps/web/e2e/tests/chat/auto-scroll-toggle.spec.ts",
    "apps/web/app/globals.css",
    "apps/web/hooks/use-responsive-breakpoint.ts",
    "apps/web/e2e/fixtures/test-base.ts",
    "apps/web/e2e/pages/session-page.ts",
    "apps/web/e2e/playwright.config.ts",
    "apps/web/components/task/chat/chat-input-toolbar-mobile.tsx",
    "apps/web/components/task/chat/chat-input-toolbar-primitives.tsx",
    "apps/web/components/task/chat/phone-composer-tools.tsx",
    "apps/web/components/task/chat/chat-input-body.tsx",
    "apps/web/components/task/chat/chat-input-container.tsx",
    "apps/web/components/task/chat/chat-input-body-classes.ts",
    "apps/web/components/task/model-selector.tsx",
    "apps/web/components/model-config-selector.tsx",
    "apps/web/components/task/chat/chat-input-toolbar.tsx",
    "apps/web/components/task/chat/chat-input-plugin-actions.tsx",
    "apps/web/components/task/chat/token-usage-display.tsx",
    "apps/web/hooks/domains/session/use-session-context-window.ts",
    "apps/web/hooks/use-resizable-input.ts",
    "apps/web/components/task/chat/phone-composer-context.tsx",
    "apps/web/components/model-config-sheet.tsx",
    "apps/web/components/task/mobile/mobile-picker-sheet.tsx",
    "apps/web/components/plugins/plugin-slot.tsx",
    "apps/web/e2e/tests/chat/context-window-source-helpers.ts",
    "apps/web/e2e/tests/chat/ordered-context-window-fixture.ts",
    "apps/web/e2e/tests/chat/queue-admission-busy.helpers.ts",
    "apps/web/e2e/tests/chat/reduced-motion-helpers.ts",
    "apps/web/e2e/tests/plugins/plugin-action-motion-helpers.ts",
    "apps/web/e2e/helpers/plugin-fixture.ts",
    "apps/web/e2e/fixtures/plugins/prompt-history-plugin/bundle.js",
    "docs/public/plugins.md",
    "docs/public/plugins-authoring.md",
    "apps/web/e2e/tests/chat/quick-chat-helpers.ts",
    "apps/web/components/task/chat/chat-input-toolbar.test.tsx",
    "apps/web/components/task/chat/chat-input-toolbar-composer.test.tsx",
    "apps/web/components/task/chat/chat-input-toolbar-attachments.test.tsx",
    "apps/web/components/task/chat/chat-input-body.test.tsx",
    "apps/web/components/task/chat/chat-input-body-classes.test.ts",
    "apps/web/components/task/chat/token-usage-display.test.tsx",
    "apps/web/e2e/tests/chat/mobile-model-selector.spec.ts",
    "apps/web/e2e/tests/chat/mobile-composer-webkit.spec.ts",
    "apps/web/e2e/tests/chat/mobile-context-window-source.spec.ts",
    "apps/web/e2e/tests/chat/mobile-quick-chat-entry.spec.ts",
    "apps/web/e2e/tests/chat/mobile-composer-attachment-scope.spec.ts",
    "apps/web/e2e/tests/chat/mobile-queue-admission-busy.spec.ts",
    "apps/web/e2e/tests/chat/mobile-cancel-turn-availability.spec.ts",
    "apps/web/e2e/tests/chat/mobile-persistent-animation-motion.spec.ts",
    "apps/web/e2e/tests/plugins/mobile-composer-actions.spec.ts",
    "apps/web/e2e/tests/plugins/mobile-plugin-action-ux.spec.ts",
    "apps/web/e2e/tests/plugins/mobile-plugin-action-motion.spec.ts",
    "apps/web/e2e/tests/chat/toolbar-overflow.spec.ts",
    "apps/web/e2e/tests/chat/persistent-animation-motion.spec.ts",
    "apps/web/e2e/tests/plugins/plugin-action-motion.spec.ts",
    "apps/web/e2e/tests/plugins/composer-actions.spec.ts"
  ],
  "scenarios": [
    {
      "id": "header",
      "ac": [
        "AC-UI-PHONE-COMPOSER-001.12",
        "AC-COSTS-CONVERSATION-USAGE-003.3",
        "AC-COSTS-CONVERSATION-USAGE-003.5"
      ],
      "owner": "02-header",
      "setup": "Open managed task chat with known turn costs, a shareable session and a draft. Include compact and regular headers, desktop and archived chat.",
      "action": "Open Usage from the menu, dismiss and open Share without publishing. Close it and use the scroll controls. Check the archived banner and wide status row.",
      "expected": "Each action has one accessible entry. Usage shows the seeded turn and totals. One sheet owns scrolling. Closing restores focus. Status, workflow, navigation and draft remain intact.",
      "check": "mobile-chat-status-bar, mobile-conversation-usage, mobile-share-markdown and mobile-auto-scroll-toggle plus their desktop journeys. Capture trigger counts, 44px targets, focus, menu and disclosures.",
      "surfaces": [
        "phone/menu",
        "phone/usage",
        "phone/share",
        "phone/archived",
        "desktop/status"
      ]
    },
    {
      "id": "recovery",
      "ac": [
        "AC-UI-PHONE-COMPOSER-001.12",
        "AC-COSTS-CONVERSATION-USAGE-003.4",
        "AC-COSTS-CONVERSATION-USAGE-003.5"
      ],
      "owner": "02-header",
      "setup": "Use an empty session, a failed usage read and two sessions with different totals. Hold the first response.",
      "action": "Check ineligible Share, open Usage during loading, fail the read and recover. Switch to the second session before releasing a late response.",
      "expected": "No stale total or share target appears. Known values survive a read error. An empty result reserves no space. The second session shows its own totals.",
      "check": "Extend mobile-conversation-usage and conversation-usage-display.test.tsx. Capture loading, error and recovered totals. Verify the header hides Share for CREATED and STARTING.",
      "surfaces": [
        "phone/unavailable",
        "phone/pending",
        "phone/error",
        "phone/recovered"
      ]
    },
    {
      "id": "keyboard",
      "ac": [
        "AC-UI-PHONE-COMPOSER-001.8",
        "AC-UI-PHONE-COMPOSER-001.9",
        "AC-UI-PHONE-COMPOSER-001.12",
        "AC-UI-MOBILE-TASK-LAYOUT-001.2"
      ],
      "owner": "02-header",
      "setup": "Use the combined layout with context data, a long response and a draft at 393px. Simulate an overlay keyboard, panning and a resized viewport.",
      "action": "Open and close Usage via the header. Focus the draft, resize, send twice and dismiss the keyboard. Repeat while reading an older message.",
      "expected": "No secondary toolbar appears. The latest response and the editable line remain visible when following the end. Older reading position survives. Each send produces one message.",
      "check": "mobile-composer-focus-after-send and composer-focus-after-send-helpers. Compare visible viewport bounds, focus, scroll position, draft text and transcript readback before and after each change.",
      "surfaces": [
        "phone/keyboard",
        "phone/panned",
        "phone/resized",
        "phone/restored"
      ],
      "cadence": "integrated"
    }
  ]
}
```

## Verification

A late usage response can show another session's totals. Hold it across
a session change and check the visible amount and task identity. Preserve
the keyboard helper's geometry checks. Replace its old secondary row
expectation and status-bar Usage locator with the new interaction.
Inspect one scroll owner and safe-area clearance for each disclosure.
Exercise both sides of 768px and a narrow fine pointer.
Update the phone context and Share instructions in
docs/public/sessions-and-review.md with the verified navigation paths.

Extend the named cases in the scenario checks. Inspect every listed
surface against the preview and the [UI review](../../../.agents/skills/qa/references/ui-review.md).
Retain screenshots, measured bounds, test logs and actual outcomes per
scenario. Check taps before Playwright scrolls a locator into view.
Use the local mock agent. A skipped browser check needs a rerun.

Run from the repository root. Install dependencies once per fresh checkout.
Use the requested 8 GB systemd limit. Raise it to 10 GB only if a required
command cannot complete at 8 GB due to memory pressure.

```bash
systemd-run --user --scope --quiet -p MemoryMax=8G -- pnpm --dir apps install --frozen-lockfile
systemd-run --user --scope --quiet -p MemoryMax=8G -- pnpm --dir apps/web exec vitest run components/task/chat/chat-input-area-docked-layout.test.ts components/task/mobile/session-mobile-top-bar.test.tsx components/task/chat/chat-status-bar.test.tsx components/task/chat/conversation-usage-display.test.tsx
systemd-run --user --scope --quiet -p MemoryMax=8G -- pnpm --dir apps/web run typecheck
systemd-run --user --scope --quiet -p MemoryMax=8G -- pnpm --dir apps/web exec oxlint -c oxlint.config.mjs --deny-warnings components/task/mobile/session-mobile-layout.tsx components/task/mobile/session-mobile-top-bar.tsx components/task/task-chat-panel.tsx components/task/chat/chat-status-bar.tsx components/task/chat/conversation-usage-display.tsx components/task/share/share-button.tsx components/task/mobile/session-mobile-top-bar.test.tsx components/task/chat/chat-status-bar.test.tsx components/task/chat/conversation-usage-display.test.tsx
systemd-run --user --scope --quiet -p MemoryMax=8G -- pnpm --dir apps/web exec playwright install chromium
systemd-run --user --scope --quiet -p MemoryMax=8G -- scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --reuse-build --shards 1 --project mobile-chrome tests/chat/mobile-chat-status-bar.spec.ts tests/chat/mobile-conversation-usage.spec.ts tests/chat/mobile-live-usage-recovery.spec.ts tests/chat/mobile-live-usage-recovery-real.spec.ts tests/chat/mobile-share-markdown.spec.ts tests/chat/mobile-auto-scroll-toggle.spec.ts tests/chat/mobile-composer-focus-after-send.spec.ts
systemd-run --user --scope --quiet -p MemoryMax=8G -- scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --reuse-build --shards 1 --project chromium tests/chat/conversation-usage.spec.ts tests/chat/share-markdown.spec.ts tests/chat/auto-scroll-toggle.spec.ts
systemd-run --user --scope --quiet -p MemoryMax=8G -- node scripts/validate-public-docs.mjs
git diff --check
```

## Files likely touched

Under `apps/web/components/`:

- `task/mobile/session-mobile-layout.tsx`
- `task/mobile/session-mobile-top-bar.tsx`
- `task/task-chat-panel.tsx`
- `task/chat/chat-status-bar.tsx`
- `task/chat/conversation-usage-display.tsx`
- `task/share/share-button.tsx`

Use the matching tests, helpers and shared styles listed in Scenarios.
Update inputs for any new files before recording evidence.

## Dependencies

Start after 01-toolbar. The keyboard scenario measures the completed row.

## Risks

A late usage response can show another session's totals. Opening two
modal surfaces can also trap focus behind the active drawer.

## Parallelism

`sequential`

## Inputs

Use the linked designs, matching requirements and scenario inputs above.
Retain existing gates, localized labels and session identity checks.

## Results

```json
[
  {
    "id": "header",
    "attempt": 1,
    "revision": "c3b72fdf3729d2e56e8b7367b60ffa31220ae113",
    "digest": "18b02566904cdfe84b03290a26bf16cb63ca08763c5947042ab8c716cf5df1f8",
    "observed": "The status control test originally found the old Usage button. Managed phone chat now has one Usage and one Share entry under Task actions, including compact headers. The 44px targets open separate surfaces. Close and Escape returned focus to the header button and left the draft intact. No share was published. Archived Usage stayed in its banner. The desktop controls stayed inline. Scroll, workflow, narrow mouse and coarse tablet checks passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/phone-0654e414/red2.txt",
      "~/.cache/kdev-control/runs/phone-0654e414/check2.txt",
      "~/.cache/kdev-control/runs/phone-0654e414/types2.txt",
      "~/.cache/kdev-control/runs/phone-0654e414/mobile2.log",
      "~/.cache/kdev-control/runs/phone-0654e414/mobile2b.log",
      "~/.cache/kdev-control/runs/phone-0654e414/desk2.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/phone-0654e414/red2.txt": "3571c902d52711b92bac0e45e7dbb0fb5aa7966dc6b438e83bf1fa71835ce063",
      "~/.cache/kdev-control/runs/phone-0654e414/check2.txt": "e25c8a4508ab715c94acc56af45bbdab214d12a6159f24bbc5eb31e4fee2b435",
      "~/.cache/kdev-control/runs/phone-0654e414/types2.txt": "7e00b66c0eff3649dd7e10e1ba34a647cd2c90fc3b3975eaa0db2822641ef09c",
      "~/.cache/kdev-control/runs/phone-0654e414/mobile2.log": "b894dbab858b5c61be9c91f71593c4e053d8fb722edf73964de3cb0a47779808",
      "~/.cache/kdev-control/runs/phone-0654e414/mobile2b.log": "985d29acdd9267aa95d74b0e8e5b8d7297d1acf7522d929cc50a2fef7223f843",
      "~/.cache/kdev-control/runs/phone-0654e414/desk2.log": "23badab5ef458cb9211f2cfb92d12bf7ae9cc05802afe9072847fb314766dba5",
      "~/.cache/kdev-control/runs/phone-0654e414/mobile-conversation-usage--task-menu.png": "29e3ea4fe9310216817466558ac9b915e6e235048261e9ced2209e000f5fbc63",
      "~/.cache/kdev-control/runs/phone-0654e414/mobile-conversation-usage--mobile-conversation-usage.png": "19f1fac93482c0171f33da51625a2e8f796b19077c57af0645adddb0d163bc65",
      "~/.cache/kdev-control/runs/phone-0654e414/mobile-conversation-usage--share-preview.png": "7015a8345a71e2ada2fc65fb42675fde49a8c5c027dedfa6f1e93b32836a1309",
      "~/.cache/kdev-control/runs/phone-0654e414/mobile-conversation-usage--archived.png": "d276ccb062966b9671f68eb14f60ef5bd842d757c0c979342539f65c56818231",
      "~/.cache/kdev-control/runs/phone-0654e414/conversation-usage--conversation-usage-desktop.png": "16e24e3bca06aacf7d74b02e796d2e4f441969a3ec200fcac050bbe5ceff748d"
    },
    "verdict": "pass",
    "review": {
      "phone/menu": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414/mobile-conversation-usage--task-menu.png",
        "simplicity_verdict": "pass",
        "simplicity": "Usage and Share have short labels together under Task actions.",
        "visual_verdict": "pass",
        "visual": "Both rows align with the heading and remain distinct from the Tasks section."
      },
      "phone/usage": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414/mobile-conversation-usage--mobile-conversation-usage.png",
        "simplicity_verdict": "pass",
        "simplicity": "One drawer groups turn and session data with a single scroll area.",
        "visual_verdict": "pass",
        "visual": "The 1,200 total and cost align at the right. The close button stays clear of the figures."
      },
      "phone/share": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414/mobile-conversation-usage--share-preview.png",
        "simplicity_verdict": "pass",
        "simplicity": "The preview replaces the menu and requires an explicit publish action.",
        "visual_verdict": "pass",
        "visual": "The warning and message preview fit the width. Cancel remains visible above the bottom inset."
      },
      "phone/archived": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414/mobile-conversation-usage--archived.png",
        "simplicity_verdict": "pass",
        "simplicity": "The read-only footer keeps a single Usage control.",
        "visual_verdict": "pass",
        "visual": "The icon fits alongside the archive notice and the transcript stays unobstructed."
      },
      "desktop/status": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414/conversation-usage--conversation-usage-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The desktop status bar still provides direct access to usage.",
        "visual_verdict": "pass",
        "visual": "The existing control group fits above the input without a second action row."
      }
    }
  },
  {
    "id": "recovery",
    "attempt": 1,
    "revision": "c3b72fdf3729d2e56e8b7367b60ffa31220ae113",
    "digest": "18b02566904cdfe84b03290a26bf16cb63ca08763c5947042ab8c716cf5df1f8",
    "observed": "The original session-switch fixture timed out awaiting a response. The revised test waits for the first session, seeds a distinct second session and checks its active ID. The first session's delayed 1,200 did not replace 2,400. Empty sessions omitted Usage. CREATED and STARTING omitted Share. An initial read failure also displayed a pending message. The drawer now offers Retry alone and recovers in place. Known totals remain visible after refresh errors.",
    "evidence": [
      "~/.cache/kdev-control/runs/phone-0654e414/red-unavailable.txt",
      "~/.cache/kdev-control/runs/phone-0654e414/late-first.md",
      "~/.cache/kdev-control/runs/phone-0654e414/check2.txt",
      "~/.cache/kdev-control/runs/phone-0654e414/mobile2b.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/phone-0654e414/red-unavailable.txt": "730ce4b2972cab686fa3b82294c6be775b9b014b243ca5ff1e40ba4f2b6e64bb",
      "~/.cache/kdev-control/runs/phone-0654e414/late-first.md": "8872f3eedbf950cdf3b677247c98b27b384b317654d2912ef5cde349a3c7c5e1",
      "~/.cache/kdev-control/runs/phone-0654e414/check2.txt": "e25c8a4508ab715c94acc56af45bbdab214d12a6159f24bbc5eb31e4fee2b435",
      "~/.cache/kdev-control/runs/phone-0654e414/mobile2b.log": "985d29acdd9267aa95d74b0e8e5b8d7297d1acf7522d929cc50a2fef7223f843",
      "~/.cache/kdev-control/runs/phone-0654e414/mobile-conversation-usage--unavailable.png": "8b558ac9d3d58aea269679b49e5f498f08b416acb15a000a54b401838e414fcf",
      "~/.cache/kdev-control/runs/phone-0654e414/mobile-conversation-usage--pending.png": "687cc077bbfbd7bf9b7d54b55beb66992525b5777593e82aca1eb0fa784e0c25",
      "~/.cache/kdev-control/runs/phone-0654e414/mobile-conversation-usage--error.png": "d10455bef181ae1ee82236cee6a0357bee0cbfea87b35b7e4cb5784d9ef63ffd",
      "~/.cache/kdev-control/runs/phone-0654e414/mobile-conversation-usage--recovered.png": "dd215a456a239adc28a58943a7e8737df89b5ea0a908a0a0eac3a6c0aceff093"
    },
    "verdict": "pass",
    "review": {
      "phone/unavailable": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414/mobile-conversation-usage--unavailable.png",
        "simplicity_verdict": "pass",
        "simplicity": "Only the eligible Share action is listed.",
        "visual_verdict": "pass",
        "visual": "No blank row separates the task actions from navigation."
      },
      "phone/pending": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414/mobile-conversation-usage--pending.png",
        "simplicity_verdict": "pass",
        "simplicity": "One pending message explains the wait without duplicate totals.",
        "visual_verdict": "pass",
        "visual": "The short sheet keeps its title and close controls visible."
      },
      "phone/error": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414/mobile-conversation-usage--error.png",
        "simplicity_verdict": "pass",
        "simplicity": "The error offers one Retry action and no pending total.",
        "visual_verdict": "pass",
        "visual": "The button sits clear of the error text within the drawer."
      },
      "phone/recovered": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414/mobile-conversation-usage--recovered.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retry restores the turn in the same drawer.",
        "visual_verdict": "pass",
        "visual": "The 1,200 total and estimated cost appear above the response breakdown."
      }
    }
  },
  {
    "id": "keyboard",
    "attempt": 1,
    "revision": "c3b72fdf3729d2e56e8b7367b60ffa31220ae113",
    "digest": "18b02566904cdfe84b03290a26bf16cb63ca08763c5947042ab8c716cf5df1f8",
    "observed": "The first run clipped a four-line response when the visible height was 375px. Reducing the docked reservation from 190 to 166px restored 96px of transcript height there. At 393px wide a three-line reply now fits fully at 350px high. The previous test required overflow there. The test now requires full visibility at 350px and checks overflow at 340px. At 360 and 393px widths the repeated geometry checks kept one action row, at least 48px of editable height and the 44px Send target in view. Overlay, resize, pan, dismissal, two sends, deliberate scroll and return to the latest response passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/phone-0654e414/keyboard-first.md",
      "~/.cache/kdev-control/runs/phone-0654e414/red-layout.txt",
      "~/.cache/kdev-control/runs/phone-0654e414/check2.txt",
      "~/.cache/kdev-control/runs/phone-0654e414/mobile2.log",
      "~/.cache/kdev-control/runs/phone-0654e414/mobile2b.log",
      "~/.cache/kdev-control/runs/phone-0654e414/keyboard-second.md",
      "~/.cache/kdev-control/runs/phone-0654e414/keyboard2.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/phone-0654e414/keyboard-first.md": "464200e2cab4383822c457e9cacd90ce4de84aea9069147b2b24f55b3ff54424",
      "~/.cache/kdev-control/runs/phone-0654e414/red-layout.txt": "2f5876ec727a35ab04ae31ce6a7a7afbe5aaef531c007328100be3e0e34cfbad",
      "~/.cache/kdev-control/runs/phone-0654e414/check2.txt": "e25c8a4508ab715c94acc56af45bbdab214d12a6159f24bbc5eb31e4fee2b435",
      "~/.cache/kdev-control/runs/phone-0654e414/mobile2.log": "b894dbab858b5c61be9c91f71593c4e053d8fb722edf73964de3cb0a47779808",
      "~/.cache/kdev-control/runs/phone-0654e414/mobile2b.log": "985d29acdd9267aa95d74b0e8e5b8d7297d1acf7522d929cc50a2fef7223f843",
      "~/.cache/kdev-control/runs/phone-0654e414/keyboard-second.md": "54c5db79309cb3e7cff0670f254b5fb9f5faf00886e47465fc12f9919ae03f15",
      "~/.cache/kdev-control/runs/phone-0654e414/keyboard2.log": "86a266c88b1469b2089032cfe2caba163d1696ebd5f500dbc24f5cf0cb7bd91d",
      "~/.cache/kdev-control/runs/phone-0654e414/mobile-composer-focus-after-send--mobile-composer-keyboard-overlay.png": "f7336fa2a289ec4e0cef3ccd90db2b8ae58be89511f4ef6b2953b191204039a0",
      "~/.cache/kdev-control/runs/phone-0654e414/mobile-composer-focus-after-send--mobile-composer-keyboard-panned.png": "a94da9f3eae36360cddcbc180e9f3c666979b533d777f31869b65abc08272d1c",
      "~/.cache/kdev-control/runs/phone-0654e414/mobile-composer-focus-after-send--mobile-composer-keyboard-resized.png": "8a04fcdb0ff53eff3639a7d642e25fce541ea16f99f315b3b1ded221186cc01a",
      "~/.cache/kdev-control/runs/phone-0654e414/mobile-composer-focus-after-send--mobile-composer-dismissed-response.png": "860f6dc405ee20d7567b43364a915fdcfa4534523277d3c39b0786f6de37397e"
    },
    "verdict": "pass",
    "review": {
      "phone/keyboard": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414/mobile-composer-focus-after-send--mobile-composer-keyboard-overlay.png",
        "simplicity_verdict": "pass",
        "simplicity": "A single toolbar keeps the draft and Send together.",
        "visual_verdict": "pass",
        "visual": "The response fits above the input. The draft scrolls to the fifth line and Send clears the overlay."
      },
      "phone/panned": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414/mobile-composer-focus-after-send--mobile-composer-keyboard-panned.png",
        "simplicity_verdict": "pass",
        "simplicity": "The editor stays usable while the viewport shifts.",
        "visual_verdict": "pass",
        "visual": "The top reservation keeps the visible reply and the draft separate."
      },
      "phone/resized": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414/mobile-composer-focus-after-send--mobile-composer-keyboard-resized.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same model and actions stay available after resize.",
        "visual_verdict": "pass",
        "visual": "The row remains aligned with no clipping at the lower edge."
      },
      "phone/restored": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414/mobile-composer-focus-after-send--mobile-composer-dismissed-response.png",
        "simplicity_verdict": "pass",
        "simplicity": "Closing the keyboard restores transcript space.",
        "visual_verdict": "pass",
        "visual": "The final response and input remain distinct without an extra toolbar."
      }
    }
  },
  {
    "id": "header",
    "attempt": 2,
    "resolution": "Restored the shared paperclip and verified the rebased composer with the MCP progress indicator and the updated Usage tests.",
    "revision": "a8c1e95768e84a992cf48a631f8d7b0c4a25bd04",
    "digest": "a5e6cd0387e1c6aabf7e415c2961ace22e3cdbd01956f67295bc01c16c3aa880",
    "observed": "The phone header opens Usage and Share. Each closes back to its trigger without publishing a share or losing the draft. The archive banner and the desktop toolbar retain their own controls.",
    "evidence": [
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip/clip-mobile3.log",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip/clip-unit.txt",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip/clip-desktop.log",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip/clip-partial.log",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip/clip-partial2.log",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip/clip-types.txt",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip/clip-lint.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip/clip-mobile3.log": "6433b6d090e7f4bed6ea9648d6c892cc34df254c22a99b07999c1dfc8d5f8464",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip/clip-unit.txt": "262f29ad5cb8c6a67138bbd4fc606cd89cd5d6c95ec3bc6262fa2970fbd920f2",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip/clip-desktop.log": "06d2f3f0ffb33aacfe0ffb36ee709364eccfba790ec48d9d04030ff07b82c25c",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip/clip-partial.log": "170b177b491ae4169fe03c0b3a3539e0e0a474afca578eb8284c6bc38be39b72",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip/clip-partial2.log": "9a71765692239a4bdb5b3eff1bbd9182a961ab7ef63f335ca03be6aba07e46fb",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip/clip-types.txt": "f88e4f6423e781dcee564fe5c5c91b84b6dc4f22a2bf37e4b41711ba8155cf24",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip/clip-lint.txt": "0fb793e3201ce48bcf0f44171426f08fe6a7e56f7e72a9e5f8d11bd566e18a05",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip/mobile-conversation-usage--task-menu.png": "29e3ea4fe9310216817466558ac9b915e6e235048261e9ced2209e000f5fbc63",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip/mobile-conversation-usage--mobile-conversation-usage.png": "19f1fac93482c0171f33da51625a2e8f796b19077c57af0645adddb0d163bc65",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip/mobile-conversation-usage--share-preview.png": "976ce839d0e9a7d22ba14650a5bafb7865d0666ab3be2abfac456596e67a22d3",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip/mobile-conversation-usage--archived.png": "d276ccb062966b9671f68eb14f60ef5bd842d757c0c979342539f65c56818231",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip/conversation-usage--conversation-usage-desktop.png": "725b8d1e3e7f6dfd071b4ac54cc9dba59db137cd7d8158656eebb2cd296dcd22"
    },
    "verdict": "pass",
    "review": {
      "phone/menu": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414-paperclip/mobile-conversation-usage--task-menu.png",
        "simplicity_verdict": "pass",
        "simplicity": "Usage and Share have short labels together under Task actions.",
        "visual_verdict": "pass",
        "visual": "Both rows align with the heading and remain distinct from the Tasks section."
      },
      "phone/usage": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414-paperclip/mobile-conversation-usage--mobile-conversation-usage.png",
        "simplicity_verdict": "pass",
        "simplicity": "One drawer groups turn and session data with a single scroll area.",
        "visual_verdict": "pass",
        "visual": "The 1,200 total and cost align at the right. The close button stays clear of the figures."
      },
      "phone/share": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414-paperclip/mobile-conversation-usage--share-preview.png",
        "simplicity_verdict": "pass",
        "simplicity": "The preview replaces the menu and requires an explicit publish action.",
        "visual_verdict": "pass",
        "visual": "The warning and message preview fit the width. Cancel remains visible above the bottom inset."
      },
      "phone/archived": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414-paperclip/mobile-conversation-usage--archived.png",
        "simplicity_verdict": "pass",
        "simplicity": "The read-only footer keeps a single Usage control.",
        "visual_verdict": "pass",
        "visual": "The icon fits alongside the archive notice and the transcript stays unobstructed."
      },
      "desktop/status": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414-paperclip/conversation-usage--conversation-usage-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The desktop status bar still provides direct access to usage.",
        "visual_verdict": "pass",
        "visual": "The existing control group fits above the input without a second action row."
      }
    }
  },
  {
    "id": "recovery",
    "attempt": 2,
    "resolution": "Restored the shared paperclip and verified the rebased composer with the MCP progress indicator and the updated Usage tests.",
    "revision": "a8c1e95768e84a992cf48a631f8d7b0c4a25bd04",
    "digest": "a5e6cd0387e1c6aabf7e415c2961ace22e3cdbd01956f67295bc01c16c3aa880",
    "observed": "Usage opened from the phone header before and after reload. Live totals survived the reload. Pending, partial pricing, error, retry, unavailable and session switch checks passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip/clip-mobile3.log",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip/clip-unit.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip/clip-mobile3.log": "6433b6d090e7f4bed6ea9648d6c892cc34df254c22a99b07999c1dfc8d5f8464",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip/clip-unit.txt": "262f29ad5cb8c6a67138bbd4fc606cd89cd5d6c95ec3bc6262fa2970fbd920f2",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip/mobile-conversation-usage--unavailable.png": "8b558ac9d3d58aea269679b49e5f498f08b416acb15a000a54b401838e414fcf",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip/mobile-conversation-usage--pending.png": "687cc077bbfbd7bf9b7d54b55beb66992525b5777593e82aca1eb0fa784e0c25",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip/mobile-conversation-usage--error.png": "d10455bef181ae1ee82236cee6a0357bee0cbfea87b35b7e4cb5784d9ef63ffd",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip/mobile-conversation-usage--recovered.png": "dd215a456a239adc28a58943a7e8737df89b5ea0a908a0a0eac3a6c0aceff093"
    },
    "verdict": "pass",
    "review": {
      "phone/unavailable": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414-paperclip/mobile-conversation-usage--unavailable.png",
        "simplicity_verdict": "pass",
        "simplicity": "Only the eligible Share action is listed.",
        "visual_verdict": "pass",
        "visual": "No blank row separates the task actions from navigation."
      },
      "phone/pending": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414-paperclip/mobile-conversation-usage--pending.png",
        "simplicity_verdict": "pass",
        "simplicity": "One pending message explains the wait without duplicate totals.",
        "visual_verdict": "pass",
        "visual": "The short sheet keeps its title and close controls visible."
      },
      "phone/error": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414-paperclip/mobile-conversation-usage--error.png",
        "simplicity_verdict": "pass",
        "simplicity": "The error offers one Retry action and no pending total.",
        "visual_verdict": "pass",
        "visual": "The button sits clear of the error text within the drawer."
      },
      "phone/recovered": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414-paperclip/mobile-conversation-usage--recovered.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retry restores the turn in the same drawer.",
        "visual_verdict": "pass",
        "visual": "The 1,200 total and estimated cost appear above the response breakdown."
      }
    }
  },
  {
    "id": "keyboard",
    "attempt": 2,
    "resolution": "Restored the shared paperclip and verified the rebased composer with the MCP progress indicator and the updated Usage tests.",
    "revision": "a8c1e95768e84a992cf48a631f8d7b0c4a25bd04",
    "digest": "a5e6cd0387e1c6aabf7e415c2961ace22e3cdbd01956f67295bc01c16c3aa880",
    "observed": "Overlay, resize, pan and dismissal kept the draft and controls visible. At 393px wide a three-line reply fits at 350px of visible height. The short viewport case checks overflow at 340px. Scroll and send checks passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip/clip-mobile3.log",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip/clip-unit.txt",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip/clip-desktop.log",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip/clip-partial.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip/clip-mobile3.log": "6433b6d090e7f4bed6ea9648d6c892cc34df254c22a99b07999c1dfc8d5f8464",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip/clip-unit.txt": "262f29ad5cb8c6a67138bbd4fc606cd89cd5d6c95ec3bc6262fa2970fbd920f2",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip/clip-desktop.log": "06d2f3f0ffb33aacfe0ffb36ee709364eccfba790ec48d9d04030ff07b82c25c",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip/clip-partial.log": "170b177b491ae4169fe03c0b3a3539e0e0a474afca578eb8284c6bc38be39b72",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip/mobile-composer-focus-after-send--mobile-composer-keyboard-overlay.png": "f24ef1b3fd3e2090b460d404bce8455c450db18a7947e3ab208a5f29c8769a4e",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip/mobile-composer-focus-after-send--mobile-composer-keyboard-panned.png": "9d4d1ad1e9c15f508dc32527030e988b3d64134b9eb9cc79c0bbf98505afc450",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip/mobile-composer-focus-after-send--mobile-composer-keyboard-resized.png": "b6cb0a139f7b5a353c15e4028f0ba7ee0189a30ce574618fe808bc76e4ff6719",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip/mobile-composer-focus-after-send--mobile-composer-dismissed-response.png": "e63a40697dbb422438beb260feb69e8eb13c3e826a2b1429c24205f0b10aeaa6"
    },
    "verdict": "pass",
    "review": {
      "phone/keyboard": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414-paperclip/mobile-composer-focus-after-send--mobile-composer-keyboard-overlay.png",
        "simplicity_verdict": "pass",
        "simplicity": "A single toolbar keeps the draft and Send together.",
        "visual_verdict": "pass",
        "visual": "The response fits above the input. The draft scrolls to the fifth line and Send clears the overlay."
      },
      "phone/panned": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414-paperclip/mobile-composer-focus-after-send--mobile-composer-keyboard-panned.png",
        "simplicity_verdict": "pass",
        "simplicity": "The editor stays usable while the viewport shifts.",
        "visual_verdict": "pass",
        "visual": "The top reservation keeps the visible reply and the draft separate."
      },
      "phone/resized": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414-paperclip/mobile-composer-focus-after-send--mobile-composer-keyboard-resized.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same model and actions stay available after resize.",
        "visual_verdict": "pass",
        "visual": "The row remains aligned with no clipping at the lower edge."
      },
      "phone/restored": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414-paperclip/mobile-composer-focus-after-send--mobile-composer-dismissed-response.png",
        "simplicity_verdict": "pass",
        "simplicity": "Closing the keyboard restores transcript space.",
        "visual_verdict": "pass",
        "visual": "The final response and input remain distinct without an extra toolbar."
      }
    }
  },
  {
    "id": "header",
    "attempt": 3,
    "resolution": "Checked the focus guard, pointer cursor and Queue hit target. Included docked layout and both live Usage recovery suites in verification.",
    "revision": "f046232cc77f883b96150c86a8d9bb0b5240187c",
    "digest": "9ac04714886eef72a0713c58d9bfa206466850921ba43160b4f8e90ff761c101",
    "observed": "The phone header opens Usage and Share. Each closes back to its trigger without publishing a share or losing the draft. The archive and desktop retained their controls. Waiting for the PR chip and the settled row before tapping switched auto-scroll off.",
    "evidence": [
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/review-unit.txt",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/review-header.log",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/review-desktop.log",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/review-ci.log",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/final-types.txt",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/final-lint.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/review-unit.txt": "587cd7580b8b2e75fbe0b35c8ebeb5266f2bb199f51c09368b23747c2257ccae",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/review-header.log": "064945e67431f08499de44b0dafcd3b5533717aee2936cb552cb69c9b3fa5144",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/review-desktop.log": "001317fcb1af3cf333b4e1f7dfdc93bf44ca534807f2f5f8256034026cd91ba5",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/review-ci.log": "0f4ccab576f730864733bceaa667c2c0415a46278a9178c9c560539f792f2678",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/final-types.txt": "aac39e1e78a3dafae7a1908f94392ea84d04b55e259990ffbc0cdc3bdd36a21e",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/final-lint.txt": "f76bbb55444cafaaf3657d08c4fa89760371d5f416d0b54a782904b6d35d534a",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/mobile-conversation-usage--task-menu.png": "29e3ea4fe9310216817466558ac9b915e6e235048261e9ced2209e000f5fbc63",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/mobile-conversation-usage--mobile-conversation-usage.png": "19f1fac93482c0171f33da51625a2e8f796b19077c57af0645adddb0d163bc65",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/mobile-conversation-usage--share-preview.png": "976ce839d0e9a7d22ba14650a5bafb7865d0666ab3be2abfac456596e67a22d3",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/mobile-conversation-usage--archived.png": "d276ccb062966b9671f68eb14f60ef5bd842d757c0c979342539f65c56818231",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/conversation-usage--conversation-usage-desktop.png": "2b6d6eb775e6a365b72b3e3848018f0866b6a1c69bfa10b370cf0f9282324708"
    },
    "verdict": "pass",
    "review": {
      "phone/menu": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/mobile-conversation-usage--task-menu.png",
        "simplicity_verdict": "pass",
        "simplicity": "Usage and Share have short labels together under Task actions.",
        "visual_verdict": "pass",
        "visual": "Both rows align with the heading and remain distinct from the Tasks section."
      },
      "phone/usage": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/mobile-conversation-usage--mobile-conversation-usage.png",
        "simplicity_verdict": "pass",
        "simplicity": "One drawer groups turn and session data with a single scroll area.",
        "visual_verdict": "pass",
        "visual": "The 1,200 total and cost align at the right. The close button stays clear of the figures."
      },
      "phone/share": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/mobile-conversation-usage--share-preview.png",
        "simplicity_verdict": "pass",
        "simplicity": "The preview replaces the menu and requires an explicit publish action.",
        "visual_verdict": "pass",
        "visual": "The warning and message preview fit the width. Cancel remains visible above the bottom inset."
      },
      "phone/archived": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/mobile-conversation-usage--archived.png",
        "simplicity_verdict": "pass",
        "simplicity": "The read-only footer keeps a single Usage control.",
        "visual_verdict": "pass",
        "visual": "The icon fits alongside the archive notice and the transcript stays unobstructed."
      },
      "desktop/status": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/conversation-usage--conversation-usage-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The desktop status bar still provides direct access to usage.",
        "visual_verdict": "pass",
        "visual": "The existing control group fits above the input without a second action row."
      }
    }
  },
  {
    "id": "recovery",
    "attempt": 3,
    "resolution": "Checked the focus guard, pointer cursor and Queue hit target. Included docked layout and both live Usage recovery suites in verification.",
    "revision": "f046232cc77f883b96150c86a8d9bb0b5240187c",
    "digest": "9ac04714886eef72a0713c58d9bfa206466850921ba43160b4f8e90ff761c101",
    "observed": "Usage opened from the phone header before and after reload. Live totals survived the reload. Pending, partial pricing, error, retry, unavailable and session switch checks passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/review-unit.txt",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/review-header.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/review-unit.txt": "587cd7580b8b2e75fbe0b35c8ebeb5266f2bb199f51c09368b23747c2257ccae",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/review-header.log": "064945e67431f08499de44b0dafcd3b5533717aee2936cb552cb69c9b3fa5144",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/mobile-conversation-usage--unavailable.png": "8b558ac9d3d58aea269679b49e5f498f08b416acb15a000a54b401838e414fcf",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/mobile-conversation-usage--pending.png": "687cc077bbfbd7bf9b7d54b55beb66992525b5777593e82aca1eb0fa784e0c25",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/mobile-conversation-usage--error.png": "d10455bef181ae1ee82236cee6a0357bee0cbfea87b35b7e4cb5784d9ef63ffd",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/mobile-conversation-usage--recovered.png": "dd215a456a239adc28a58943a7e8737df89b5ea0a908a0a0eac3a6c0aceff093"
    },
    "verdict": "pass",
    "review": {
      "phone/unavailable": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/mobile-conversation-usage--unavailable.png",
        "simplicity_verdict": "pass",
        "simplicity": "Only the eligible Share action is listed.",
        "visual_verdict": "pass",
        "visual": "No blank row separates the task actions from navigation."
      },
      "phone/pending": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/mobile-conversation-usage--pending.png",
        "simplicity_verdict": "pass",
        "simplicity": "One pending message explains the wait without duplicate totals.",
        "visual_verdict": "pass",
        "visual": "The short sheet keeps its title and close controls visible."
      },
      "phone/error": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/mobile-conversation-usage--error.png",
        "simplicity_verdict": "pass",
        "simplicity": "The error offers one Retry action and no pending total.",
        "visual_verdict": "pass",
        "visual": "The button sits clear of the error text within the drawer."
      },
      "phone/recovered": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/mobile-conversation-usage--recovered.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retry restores the turn in the same drawer.",
        "visual_verdict": "pass",
        "visual": "The 1,200 total and estimated cost appear above the response breakdown."
      }
    }
  },
  {
    "id": "keyboard",
    "attempt": 3,
    "resolution": "Checked the focus guard, pointer cursor and Queue hit target. Included docked layout and both live Usage recovery suites in verification.",
    "revision": "f046232cc77f883b96150c86a8d9bb0b5240187c",
    "digest": "9ac04714886eef72a0713c58d9bfa206466850921ba43160b4f8e90ff761c101",
    "observed": "Overlay, resize, pan and dismissal kept the draft and controls visible. With explicit line breaks at 360px and 393px widths, the reply fits at 350px of visible height. The short viewport case checks overflow at 340px. Scroll and send checks passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/review-unit.txt",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/review-header.log",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/review-desktop.log",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/review-ci.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/review-unit.txt": "587cd7580b8b2e75fbe0b35c8ebeb5266f2bb199f51c09368b23747c2257ccae",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/review-header.log": "064945e67431f08499de44b0dafcd3b5533717aee2936cb552cb69c9b3fa5144",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/review-desktop.log": "001317fcb1af3cf333b4e1f7dfdc93bf44ca534807f2f5f8256034026cd91ba5",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/review-ci.log": "0f4ccab576f730864733bceaa667c2c0415a46278a9178c9c560539f792f2678",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/mobile-composer-focus-after-send--mobile-composer-keyboard-overlay.png": "f4ed346514c96171a8dfbac117fbb3fba0f6728b4566f9cd20b6c62272ba03ea",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/mobile-composer-focus-after-send--mobile-composer-keyboard-panned.png": "94ecf15a31ff124f0a6c446c7a3878308e23662abf497d55841075f4559430d1",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/mobile-composer-focus-after-send--mobile-composer-keyboard-resized.png": "3113475d8edb0be6373101f619a70400db38ed9300ebf0ce009470276a0bdab6",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/mobile-composer-focus-after-send--mobile-composer-dismissed-response.png": "fdc1add8afc00d74170f7cadfd91be5b8476d9079b8368273f2ccbe4ec8880fb"
    },
    "verdict": "pass",
    "review": {
      "phone/keyboard": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/mobile-composer-focus-after-send--mobile-composer-keyboard-overlay.png",
        "simplicity_verdict": "pass",
        "simplicity": "A single toolbar keeps the draft and Send together.",
        "visual_verdict": "pass",
        "visual": "The response fits above the input. The draft scrolls to the fifth line and Send clears the overlay."
      },
      "phone/panned": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/mobile-composer-focus-after-send--mobile-composer-keyboard-panned.png",
        "simplicity_verdict": "pass",
        "simplicity": "The editor stays usable while the viewport shifts.",
        "visual_verdict": "pass",
        "visual": "The top reservation keeps the visible reply and the draft separate."
      },
      "phone/resized": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/mobile-composer-focus-after-send--mobile-composer-keyboard-resized.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same model and actions stay available after resize.",
        "visual_verdict": "pass",
        "visual": "The row remains aligned with no clipping at the lower edge."
      },
      "phone/restored": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/mobile-composer-focus-after-send--mobile-composer-dismissed-response.png",
        "simplicity_verdict": "pass",
        "simplicity": "Closing the keyboard restores transcript space.",
        "visual_verdict": "pass",
        "visual": "The final response and input remain distinct without an extra toolbar."
      }
    }
  },
  {
    "id": "header",
    "attempt": 4,
    "resolution": "Only the plugin test changed. Reused the verified browser captures from attempt 3 and reran the focused web checks.",
    "revision": "4834766212a94feddcc5c4aa83333cea1ecafdee",
    "digest": "73ccbe35c26749cb9158a4a3ae3c5082bd475894aac8e38bc85c7bd388622f83",
    "observed": "The phone header opens Usage and Share. Each closes back to its trigger without publishing a share or losing the draft. The archive and desktop retained their controls. Waiting for the PR chip and the settled row before tapping switched auto-scroll off.",
    "evidence": [
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review-hit/hit-checks.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review-hit/hit-checks.txt": "2169fadddd665c8f563a001430731e5292c4f10b9769ad4412bfe56251efd869",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/mobile-conversation-usage--task-menu.png": "29e3ea4fe9310216817466558ac9b915e6e235048261e9ced2209e000f5fbc63",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/mobile-conversation-usage--mobile-conversation-usage.png": "19f1fac93482c0171f33da51625a2e8f796b19077c57af0645adddb0d163bc65",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/mobile-conversation-usage--share-preview.png": "976ce839d0e9a7d22ba14650a5bafb7865d0666ab3be2abfac456596e67a22d3",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/mobile-conversation-usage--archived.png": "d276ccb062966b9671f68eb14f60ef5bd842d757c0c979342539f65c56818231",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/conversation-usage--conversation-usage-desktop.png": "2b6d6eb775e6a365b72b3e3848018f0866b6a1c69bfa10b370cf0f9282324708"
    },
    "verdict": "pass",
    "review": {
      "phone/menu": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/mobile-conversation-usage--task-menu.png",
        "simplicity_verdict": "pass",
        "simplicity": "Usage and Share have short labels together under Task actions.",
        "visual_verdict": "pass",
        "visual": "Both rows align with the heading and remain distinct from the Tasks section."
      },
      "phone/usage": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/mobile-conversation-usage--mobile-conversation-usage.png",
        "simplicity_verdict": "pass",
        "simplicity": "One drawer groups turn and session data with a single scroll area.",
        "visual_verdict": "pass",
        "visual": "The 1,200 total and cost align at the right. The close button stays clear of the figures."
      },
      "phone/share": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/mobile-conversation-usage--share-preview.png",
        "simplicity_verdict": "pass",
        "simplicity": "The preview replaces the menu and requires an explicit publish action.",
        "visual_verdict": "pass",
        "visual": "The warning and message preview fit the width. Cancel remains visible above the bottom inset."
      },
      "phone/archived": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/mobile-conversation-usage--archived.png",
        "simplicity_verdict": "pass",
        "simplicity": "The read-only footer keeps a single Usage control.",
        "visual_verdict": "pass",
        "visual": "The icon fits alongside the archive notice and the transcript stays unobstructed."
      },
      "desktop/status": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/conversation-usage--conversation-usage-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The desktop status bar still provides direct access to usage.",
        "visual_verdict": "pass",
        "visual": "The existing control group fits above the input without a second action row."
      }
    }
  },
  {
    "id": "recovery",
    "attempt": 4,
    "resolution": "Only the plugin test changed. Reused the verified browser captures from attempt 3 and reran the focused web checks.",
    "revision": "4834766212a94feddcc5c4aa83333cea1ecafdee",
    "digest": "73ccbe35c26749cb9158a4a3ae3c5082bd475894aac8e38bc85c7bd388622f83",
    "observed": "Usage opened from the phone header before and after reload. Live totals survived the reload. Pending, partial pricing, error, retry, unavailable and session switch checks passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review-hit/hit-checks.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review-hit/hit-checks.txt": "2169fadddd665c8f563a001430731e5292c4f10b9769ad4412bfe56251efd869",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/mobile-conversation-usage--unavailable.png": "8b558ac9d3d58aea269679b49e5f498f08b416acb15a000a54b401838e414fcf",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/mobile-conversation-usage--pending.png": "687cc077bbfbd7bf9b7d54b55beb66992525b5777593e82aca1eb0fa784e0c25",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/mobile-conversation-usage--error.png": "d10455bef181ae1ee82236cee6a0357bee0cbfea87b35b7e4cb5784d9ef63ffd",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/mobile-conversation-usage--recovered.png": "dd215a456a239adc28a58943a7e8737df89b5ea0a908a0a0eac3a6c0aceff093"
    },
    "verdict": "pass",
    "review": {
      "phone/unavailable": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/mobile-conversation-usage--unavailable.png",
        "simplicity_verdict": "pass",
        "simplicity": "Only the eligible Share action is listed.",
        "visual_verdict": "pass",
        "visual": "No blank row separates the task actions from navigation."
      },
      "phone/pending": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/mobile-conversation-usage--pending.png",
        "simplicity_verdict": "pass",
        "simplicity": "One pending message explains the wait without duplicate totals.",
        "visual_verdict": "pass",
        "visual": "The short sheet keeps its title and close controls visible."
      },
      "phone/error": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/mobile-conversation-usage--error.png",
        "simplicity_verdict": "pass",
        "simplicity": "The error offers one Retry action and no pending total.",
        "visual_verdict": "pass",
        "visual": "The button sits clear of the error text within the drawer."
      },
      "phone/recovered": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/mobile-conversation-usage--recovered.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retry restores the turn in the same drawer.",
        "visual_verdict": "pass",
        "visual": "The 1,200 total and estimated cost appear above the response breakdown."
      }
    }
  },
  {
    "id": "keyboard",
    "attempt": 4,
    "resolution": "Only the plugin test changed. Reused the verified browser captures from attempt 3 and reran the focused web checks.",
    "revision": "4834766212a94feddcc5c4aa83333cea1ecafdee",
    "digest": "73ccbe35c26749cb9158a4a3ae3c5082bd475894aac8e38bc85c7bd388622f83",
    "observed": "Overlay, resize, pan and dismissal kept the draft and controls visible. With explicit line breaks at 360px and 393px widths, the reply fits at 350px of visible height. The short viewport case checks overflow at 340px. Scroll and send checks passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review-hit/hit-checks.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review-hit/hit-checks.txt": "2169fadddd665c8f563a001430731e5292c4f10b9769ad4412bfe56251efd869",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/mobile-composer-focus-after-send--mobile-composer-keyboard-overlay.png": "f4ed346514c96171a8dfbac117fbb3fba0f6728b4566f9cd20b6c62272ba03ea",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/mobile-composer-focus-after-send--mobile-composer-keyboard-panned.png": "94ecf15a31ff124f0a6c446c7a3878308e23662abf497d55841075f4559430d1",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/mobile-composer-focus-after-send--mobile-composer-keyboard-resized.png": "3113475d8edb0be6373101f619a70400db38ed9300ebf0ce009470276a0bdab6",
      "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/mobile-composer-focus-after-send--mobile-composer-dismissed-response.png": "fdc1add8afc00d74170f7cadfd91be5b8476d9079b8368273f2ccbe4ec8880fb"
    },
    "verdict": "pass",
    "review": {
      "phone/keyboard": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/mobile-composer-focus-after-send--mobile-composer-keyboard-overlay.png",
        "simplicity_verdict": "pass",
        "simplicity": "A single toolbar keeps the draft and Send together.",
        "visual_verdict": "pass",
        "visual": "The response fits above the input. The draft scrolls to the fifth line and Send clears the overlay."
      },
      "phone/panned": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/mobile-composer-focus-after-send--mobile-composer-keyboard-panned.png",
        "simplicity_verdict": "pass",
        "simplicity": "The editor stays usable while the viewport shifts.",
        "visual_verdict": "pass",
        "visual": "The top reservation keeps the visible reply and the draft separate."
      },
      "phone/resized": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/mobile-composer-focus-after-send--mobile-composer-keyboard-resized.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same model and actions stay available after resize.",
        "visual_verdict": "pass",
        "visual": "The row remains aligned with no clipping at the lower edge."
      },
      "phone/restored": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414-paperclip-review/mobile-composer-focus-after-send--mobile-composer-dismissed-response.png",
        "simplicity_verdict": "pass",
        "simplicity": "Closing the keyboard restores transcript space.",
        "visual_verdict": "pass",
        "visual": "The final response and input remain distinct without an extra toolbar."
      }
    }
  }
]
```
