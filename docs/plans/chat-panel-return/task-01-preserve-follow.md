---
id: "01-preserve-follow"
specification_version: 1
title: Preserve follow across panel return
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-UI-TRANSCRIPT-AUTO-SCROLL-001
system_design:
  - ../../specs/ui/system-design/transcript-auto-scroll.md
acceptance_criteria:
  - AC-UI-TRANSCRIPT-AUTO-SCROLL-001.5
  - AC-UI-TRANSCRIPT-AUTO-SCROLL-001.9
  - AC-UI-TRANSCRIPT-AUTO-SCROLL-001.10
  - AC-UI-TRANSCRIPT-AUTO-SCROLL-001.20
---

# Task 01: Preserve follow across panel return

## Summary

Keep bottom follow through both restoration and lazy activity reload.
First make each named regression in the [plan](plan.md#tests) fail independently.

## In scope

1. Pass a Dockview host flag from `TaskChatPanel` through the native list.
   Disable generic restore only there, with the default unchanged elsewhere.
   In `useCatchUpOnVisible` own both bottom and saved-offset placement.
   Release competing portal retries. Follow the [visibility design](../../specs/ui/system-design/transcript-auto-scroll.md#persistent-panel-visibility-lifecycle)
   for deferred measurement, bounded correction and cleanup. Gate geometry
   reconciliation and pagination while pending. Cancel on fresh outer scroll
   input, including a scrollbar grab. Never copy #6403's 100px test rule.
2. Keep immediate inspection. Arm a single reveal on explicit group
   expansion for that view and owner. Consume it once in `MemberList`
   against its own toggle. Keep subagent headers anchored. Invalidate on close, view loss,
   owner change, reader movement or navigation. Preserve target acknowledgement.
3. Exercise both paths together with the existing job and projected activity
   fixtures. Verify the projection and actual member reload before accepting
   a passing result.

## Out of scope

No new timers, persisted state, global scroll policy, backend or layout changes.

## Acceptance

- Followers see latest before paint. Readers recover valid offsets. Neither triggers pagination from transient geometry.
- Only a fresh expansion authorizes a delayed activity reveal. Subsequent
  output remains visible after a passive reload.
- Reader input, disabled follow and higher-priority placement always win.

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

See the [combined preview](plan.md#ascii-ui-preview).

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/task/chat/message-list-native-scroll.ts",
    "apps/web/components/task/chat/message-list-native.test.tsx",
    "apps/web/components/task/chat/transcript-auto-scroll.ts",
    "apps/web/components/task/chat/chat-scroll-motion.ts",
    "apps/web/components/task/chat/use-chat-scroll-motion.ts",
    "apps/web/components/task/chat/messages/activity-disclosure.tsx",
    "apps/web/components/task/chat/messages/turn-group-message.tsx",
    "apps/web/components/task/chat/timeline-inspection.tsx",
    "apps/web/components/task/chat/timeline-inspection.test.tsx",
    "apps/web/e2e/tests/chat/panel-return.ts",
    "apps/web/e2e/tests/chat/reading-stability-helpers.ts",
    "apps/web/e2e/pages/session-page.ts",
    "apps/web/e2e/helpers/api-client.ts",
    "apps/web/hooks/domains/session/use-session-timeline.ts",
    "apps/web/e2e/fixtures/test-base.ts",
    "apps/web/e2e/helpers/causal-waits.ts",
    "apps/web/e2e/tests/chat/auto-scroll-toggle.spec.ts",
    "apps/web/e2e/tests/chat/mobile-auto-scroll-toggle.spec.ts",
    "apps/web/e2e/tests/task/background-work-viewer.spec.ts",
    "apps/web/e2e/tests/chat/conversation-first-cases.ts",
    "apps/web/e2e/playwright.config.ts",
    "apps/packages/ui/src/pannel-session.tsx",
    "apps/web/components/task/session-panel-content.test.tsx",
    "apps/web/components/task/task-chat-panel.tsx",
    "apps/web/components/task/chat/message-list-shared.tsx",
    "apps/web/components/task/chat/message-list-native.tsx",
    "apps/web/components/task/chat/messages/tool-subagent-message.tsx",
    "apps/web/lib/layout/panel-portal-host.tsx",
    "apps/web/hooks/use-panel-active.ts"
  ],
  "scenarios": [
    {
      "id": "activation",
      "ac": [
        "AC-UI-TRANSCRIPT-AUTO-SCROLL-001.9",
        "AC-UI-TRANSCRIPT-AUTO-SCROLL-001.10",
        "AC-UI-TRANSCRIPT-AUTO-SCROLL-001.20"
      ],
      "owner": "01-preserve-follow",
      "setup": "Clamp a 400px viewport at 1000 of 1400, then hide it",
      "action": "Grow to 2000, reset top to zero, show, dispatch scroll and flush frames",
      "expected": "Top is 1600 before frames and after restore. A disabled or paused reader gets no automatic bottom write.",
      "check": "Native harness, repeat with a 30px upward wheel before hide and between frames, placed and reader-suppressed unread dividers, lock, navigation, layout restore, initial placement and session swap. Check no stale write. Repeat starting disconnected or at zero height for several frames. First positive resize must place before another frame. Cancel before resize and during a scrollbar drag. Verify no stale write or early pagination. Repeat after a late correction and a pause without movement. Check a disabled wheel across initial placement completion.",
      "surfaces": [],
      "cadence": "focused"
    },
    {
      "id": "panel-order",
      "ac": [
        "AC-UI-TRANSCRIPT-AUTO-SCROLL-001.9",
        "AC-UI-TRANSCRIPT-AUTO-SCROLL-001.10",
        "AC-UI-TRANSCRIPT-AUTO-SCROLL-001.20"
      ],
      "owner": "01-preserve-follow",
      "setup": "Mount the native coordinator with real SessionPanelContent and controlled observers and frame queues. Save 1000, hide at zero size, grow to 2000, reset to zero.",
      "action": "Show at height 400, dispatch early scroll while hidden to observer, run first frame before resize delivery, then drain second frame and all later callbacks. Reverse resize and first frame order too.",
      "expected": "Follower stays at 1600 on every measurable paint even without further content growth. Paused offset 970 and disabled offset 1000 restore after reset. Generic control still restores its own offset.",
      "check": "Record all writes and frame-end positions. Use per-observer callbacks, batch frames by scheduling turn, and verify default panel controls, opt-out cleanup and user cancellation.",
      "surfaces": [],
      "cadence": "focused"
    },
    {
      "id": "disclosure",
      "ac": [
        "AC-UI-TRANSCRIPT-AUTO-SCROLL-001.5"
      ],
      "owner": "01-preserve-follow",
      "setup": "Projected activity containing a lazy subagent, independent member pages and inspection spy",
      "action": "Open and resolve both, drop the timeline, replace view, resolve both again, then explicitly close and reopen each",
      "expected": "Each explicit expansion gets one click inspection. Only a group gets a delayed reveal. A tall standalone subagent keeps its header visible. Both passive reloads together add zero.",
      "check": "Timeline harness, repeat hiding before first resolution, changing owner and navigating to a target. Assert no stale inspection and retain target acknowledgement. Check independent anchors, same owner ID across kinds, and collapse or return to latest before resolution.",
      "surfaces": [],
      "cadence": "focused"
    },
    {
      "id": "return",
      "ac": [
        "AC-UI-TRANSCRIPT-AUTO-SCROLL-001.5",
        "AC-UI-TRANSCRIPT-AUTO-SCROLL-001.9",
        "AC-UI-TRANSCRIPT-AUTO-SCROLL-001.10",
        "AC-UI-TRANSCRIPT-AUTO-SCROLL-001.20"
      ],
      "owner": "01-preserve-follow",
      "setup": "Desktop 1440x900, more than 50 messages, timeline_v1 and a running job. Start pinned.",
      "action": "Open the chip into a new tab, stream job and chat output, return, append three replies. Repeat with expanded tail group and delayed members. Keep the projected subagent and group open together and verify both member reads. See Decisions for the nested harness.",
      "expected": "Followers see latest on first measurable paint and after settlement. Disabled and paused readers recover reachable saved offsets on stable content. Neither path fetches older rows from a transient zero.",
      "check": "Run desktop procedure below with collapsed and expanded controls, including delayed member delivery. Exercise hide before delivery in the nested disclosure harness. Save frame samples, network observations and captures.",
      "surfaces": [
        "desktop/return",
        "desktop/reloaded",
        "desktop/reading",
        "desktop/resumed",
        "desktop/nested"
      ],
      "cadence": "focused"
    },
    {
      "id": "touch",
      "ac": [
        "AC-UI-TRANSCRIPT-AUTO-SCROLL-001.5",
        "AC-UI-TRANSCRIPT-AUTO-SCROLL-001.20"
      ],
      "owner": "01-preserve-follow",
      "setup": "Phone 390x844 with projected activity and follow enabled",
      "action": "Tap group, scroll toward earlier messages, append, tap Jump to latest, append again",
      "expected": "Reading holds, then latest stays visible above composer",
      "check": "Mobile procedure below. Capture reading and resumed positions.",
      "surfaces": [
        "phone/reading",
        "phone/resumed"
      ],
      "cadence": "focused"
    }
  ]
}
```

## Verification

Run the focused Vitest command before and after the fixes. Install missing
dependencies first. Run the new desktop cases before production edits and after both fixes.
Record each Chromium baseline as reproduced or green with frame evidence.
If green, the failing native, panel and disclosure tests guard regression
and Firefox supplies browser reproduction. Report any missing reproduction.
Run suites sequentially.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/task/session-panel-content.test.tsx components/task/chat/message-list-native.test.tsx components/task/chat/timeline-inspection.test.tsx)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm e2e:run --host --reuse-build --shards 1 --project chromium tests/chat/auto-scroll-toggle.spec.ts)
(cd apps/web && pnpm e2e:run --host --reuse-build --shards 1 --project mobile-chrome tests/chat/mobile-auto-scroll-toggle.spec.ts)
```

For return, arm WS and member-read waits and sample every animation frame
before clicking Chat. Track visible row IDs, bottom gap and older requests
through member delivery and all three appends. Require at most 1 CSS px
gap at first measurable return with motion off and after each settled
append. Record both reloads and the nested state. Repeat off and paused
30px above bottom with stable rows above the viewport. Compare saved top
and visible line before hide and after restore, including a forced zero
reset while hidden. With no valid saved offset, assert no forced bottom
write and record that the original line cannot be recovered. Verify neither path loads older history before placement. Restore
a genuine top reader separately and confirm pagination still works.
Re-enable if needed, jump to latest and verify subsequent output.

Manually launch the Firefox replay before and after the fix. The managed
config has no Firefox project. In a temporary local copy of the desktop
case inside the same spec, use the managed `backend`, `testPage` (fixture
reset), `apiClient` and `seedData`. Import `firefox` from `@playwright/test`
and `setupPage` from `../../fixtures/test-base`. Launch with
`await firefox.launch()`, create a page via
`await browser.newPage({ baseURL: backend.frontendUrl, viewport: { width: 1440, height: 900 } })`,
call `await setupPage(page, backend)` and run the same journey and probe
on that page. Close the browser in finally. Use the Chromium project as
fixture host only. Record the Firefox version, trace and screenshots
separately. Remove the temporary case before final managed runs.

```bash
(cd apps/web && pnpm exec playwright install firefox)
(cd apps/web && pnpm e2e:run --host --reuse-build --shards 1 --project chromium tests/chat/auto-scroll-toggle.spec.ts)
```

For touch, extend the mobile suite with the stated interaction and compare
row coordinates before and after output. Inspect both layouts for clipping,
focus, usable controls and composer clearance. Retain private traces and
captures for each surface. A final screenshot alone can miss the initial flash.

## Files likely touched

Edit `apps/packages/ui/src/pannel-session.tsx` and
`apps/web/components/task/task-chat-panel.tsx`. Extend
`apps/web/components/task/session-panel-content.test.tsx`.
Under `apps/web/components/task/chat/` edit `message-list-shared.tsx`,
`message-list-native.tsx`, `message-list-native-scroll.ts`,
`messages/activity-disclosure.tsx`, `timeline-inspection.tsx`, `message-list-native.test.tsx`
and `timeline-inspection.test.tsx`. Extend the two named auto-scroll browser suites with shared setup and frame sampling in `apps/web/e2e/tests/chat/panel-return.ts`.
Other scenario inputs are dependencies and fixture examples.

## Dependencies and risks

No predecessor. Requires local web dependencies, managed E2E runtime and
Firefox. A delayed member response can mask a failed activation or pause
a reader who has since returned to latest. Check both timing orders.

## Results

```json
[
  {
    "id": "activation",
    "attempt": 1,
    "revision": "01e62e077864591da2f951bd23843af723a06aa5 + working tree",
    "digest": "681b8235e6edf75e27c50d34864910dd4b7350ba10c1a621ef896c89552a518f",
    "observed": "Follow reaches 1600 on first measurable layout and survives placeholder growth. Reader input and competing navigation cancel pending writes. The focused run passed 189 tests across three files.",
    "evidence": [
      "~/.cache/kdev-control/runs/return/final-units",
      "~/.cache/kdev-control/runs/return/red3",
      "~/.cache/kdev-control/runs/return/red-layout",
      "~/.cache/kdev-control/runs/return/red-owner",
      "~/.cache/kdev-control/runs/return/type-final"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/return/final-units": "6c1ad55a09b4aea40d0cceddf886c4d574cffdbe99ec67640568dcb5739d6fe6",
      "~/.cache/kdev-control/runs/return/red3": "ddb2ef41d04bf84acd00d6168c84ff2ad443bb23098caba8eb03673613dbe39e",
      "~/.cache/kdev-control/runs/return/red-layout": "af925b92ee11c4147491a072154f42751b4ac4351e7768840852bcb98438dd60",
      "~/.cache/kdev-control/runs/return/red-owner": "11b5eb6c1f03cbd69d8b301f82ffb2966fd264ab100b68d49b44f722dc6e3754",
      "~/.cache/kdev-control/runs/return/type-final": "1339d53054079e887604c3874dd0496e4dd9639c19060df2765379ae63a6fce3"
    }
  },
  {
    "id": "panel-order",
    "attempt": 1,
    "revision": "01e62e077864591da2f951bd23843af723a06aa5 + working tree",
    "digest": "681b8235e6edf75e27c50d34864910dd4b7350ba10c1a621ef896c89552a518f",
    "observed": "Controlled observer and frame delivery with SessionPanelContent preserves the bottom and restores a 30px reader gap at 970. Default panel restoration remains available.",
    "evidence": [
      "~/.cache/kdev-control/runs/return/final-units",
      "~/.cache/kdev-control/runs/return/red3"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/return/final-units": "6c1ad55a09b4aea40d0cceddf886c4d574cffdbe99ec67640568dcb5739d6fe6",
      "~/.cache/kdev-control/runs/return/red3": "ddb2ef41d04bf84acd00d6168c84ff2ad443bb23098caba8eb03673613dbe39e"
    }
  },
  {
    "id": "disclosure",
    "attempt": 1,
    "revision": "01e62e077864591da2f951bd23843af723a06aa5 + working tree",
    "digest": "681b8235e6edf75e27c50d34864910dd4b7350ba10c1a621ef896c89552a518f",
    "observed": "Explicit opens reveal once per kind and owner. Nested activity and child lists retain their open state with no additional inspection after reload. Closing and reopening allows a fresh request.",
    "evidence": [
      "~/.cache/kdev-control/runs/return/final-units",
      "~/.cache/kdev-control/runs/return/red3",
      "~/.cache/kdev-control/runs/return/green1"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/return/final-units": "6c1ad55a09b4aea40d0cceddf886c4d574cffdbe99ec67640568dcb5739d6fe6",
      "~/.cache/kdev-control/runs/return/red3": "ddb2ef41d04bf84acd00d6168c84ff2ad443bb23098caba8eb03673613dbe39e",
      "~/.cache/kdev-control/runs/return/green1": "3d68335f21d7a66503fa6c85e38acb0cc87464f1e1aae640f9f6fa54835aa488"
    }
  },
  {
    "id": "return",
    "attempt": 1,
    "revision": "01e62e077864591da2f951bd23843af723a06aa5 + working tree",
    "digest": "681b8235e6edf75e27c50d34864910dd4b7350ba10c1a621ef896c89552a518f",
    "observed": "15 Chromium tests and two Firefox replays passed. First and final measured gaps were 0px for both return cases in both browsers. No activation requested older history. Deliberate scrolling to the top did.",
    "evidence": [
      "~/.cache/kdev-control/runs/return/desktop",
      "~/.cache/kdev-control/runs/return/firefox",
      "~/.cache/kdev-control/runs/return/baseline",
      "~/.cache/kdev-control/runs/return/green-browser1",
      "~/.cache/kdev-control/runs/return/desktop-proof/chat-auto-scroll-toggle-panel-return-with-expanded-activity-chromium/activation.json",
      "~/.cache/kdev-control/runs/return/desktop-proof/chat-auto-scroll-toggle-panel-return-with-hidden-output-chromium/activation.json",
      "~/.cache/kdev-control/runs/return/firefox-proof/chat-auto-scroll-toggle-Firefox-panel-return-false-chromium/activation.json",
      "~/.cache/kdev-control/runs/return/firefox-proof/chat-auto-scroll-toggle-Firefox-panel-return-true-chromium/activation.json",
      "~/.cache/kdev-control/runs/return/firefox-proof/chat-auto-scroll-toggle-Firefox-panel-return-false-chromium/firefox.zip",
      "~/.cache/kdev-control/runs/return/firefox-proof/chat-auto-scroll-toggle-Firefox-panel-return-true-chromium/firefox.zip",
      "~/.cache/kdev-control/runs/return/tmp/kandev-run.e2e.guoXrG9M.log"
    ],
    "verdict": "pass",
    "review": {
      "desktop/return": {
        "capture": "~/.cache/kdev-control/runs/return/desktop-proof/chat-auto-scroll-toggle-panel-return-with-hidden-output-chromium/return.png",
        "simplicity_verdict": "pass",
        "simplicity": "Selecting Agent reveals missed output directly.",
        "visual_verdict": "pass",
        "visual": "The missed message fits above the composer with the tab selected."
      },
      "desktop/nested": {
        "capture": "~/.cache/kdev-control/runs/return/desktop-proof/chat-auto-scroll-toggle-panel-return-with-expanded-activity-chromium/nested.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reviewer and the tool group expand independently.",
        "visual_verdict": "pass",
        "visual": "Review complete and all six indented tool calls are legible above the toolbar."
      },
      "desktop/reloaded": {
        "capture": "~/.cache/kdev-control/runs/return/desktop-proof/chat-auto-scroll-toggle-panel-return-with-expanded-activity-chromium/reloaded.png",
        "simplicity_verdict": "pass",
        "simplicity": "Both disclosures remain open without a second click.",
        "visual_verdict": "pass",
        "visual": "The same rows remain aligned and the composer stays clear."
      },
      "desktop/reading": {
        "capture": "~/.cache/kdev-control/runs/return/desktop-proof/chat-auto-scroll-toggle-panel-return-with-hidden-output-chromium/reading.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reading stays on earlier messages as output arrives.",
        "visual_verdict": "pass",
        "visual": "Review note 60 and New reply 3 remain visible with navigation controls accessible."
      },
      "desktop/resumed": {
        "capture": "~/.cache/kdev-control/runs/return/desktop-proof/chat-auto-scroll-toggle-panel-return-with-hidden-output-chromium/resumed.png",
        "simplicity_verdict": "pass",
        "simplicity": "One recovery action brings later replies into view.",
        "visual_verdict": "pass",
        "visual": "The latest Later true line clears the composer and the follow control is visible."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/return/desktop": "90a4e9116fda7c3eb0df98c4eaa1c3567620c57c0f19db7acb58f418994b0876",
      "~/.cache/kdev-control/runs/return/firefox": "dd36d660bc6f98d3e343ea3616c79019e8e51737a565c6d1e6a571885b178db0",
      "~/.cache/kdev-control/runs/return/baseline": "842a5d39425537ce17d4d8791872951019aad199ea89ce2f01fac959c12f9dad",
      "~/.cache/kdev-control/runs/return/green-browser1": "ead67263bcfc19edb3a3f25a28c3d54ce5d8aa2988d9788a21ba4a3de46ab705",
      "~/.cache/kdev-control/runs/return/desktop-proof/chat-auto-scroll-toggle-panel-return-with-expanded-activity-chromium/activation.json": "3aa31bbe7dfd8450719137be0ac036cf4bccb37b4e6cf2ce2e091774de5934e5",
      "~/.cache/kdev-control/runs/return/desktop-proof/chat-auto-scroll-toggle-panel-return-with-hidden-output-chromium/activation.json": "daf908f2390cbb05d7dc34093137e7a22f2613228533e48988369f19f22f11f7",
      "~/.cache/kdev-control/runs/return/firefox-proof/chat-auto-scroll-toggle-Firefox-panel-return-false-chromium/activation.json": "62ca639323fb06f1f29668c179f2a1335c7684131c9935a222fb28c35aef5ea2",
      "~/.cache/kdev-control/runs/return/firefox-proof/chat-auto-scroll-toggle-Firefox-panel-return-true-chromium/activation.json": "4b1c95e3b9e1c4e26747f433771f026f85d8f2e2be923dee248c3249c7d041fe",
      "~/.cache/kdev-control/runs/return/firefox-proof/chat-auto-scroll-toggle-Firefox-panel-return-false-chromium/firefox.zip": "dcf21e01bd46e91cf6688ca7d6d058f732063dcf1fc43d9ee2e9cab54937dd67",
      "~/.cache/kdev-control/runs/return/firefox-proof/chat-auto-scroll-toggle-Firefox-panel-return-true-chromium/firefox.zip": "2132ce7cb490c5498410a44fec31a375b22d93ccb9a09c90c21c6b342e97c439",
      "~/.cache/kdev-control/runs/return/tmp/kandev-run.e2e.guoXrG9M.log": "651faa329bd0ea684c0d5cb8f0220ff1893337a7450ab3b838d3158ea06726b7",
      "~/.cache/kdev-control/runs/return/desktop-proof/chat-auto-scroll-toggle-panel-return-with-hidden-output-chromium/return.png": "b87f04e25b8bf3c0ad40e87c6466ed90453df04dbb1e869de0f4bbb765cd7293",
      "~/.cache/kdev-control/runs/return/desktop-proof/chat-auto-scroll-toggle-panel-return-with-expanded-activity-chromium/nested.png": "6b28e6452ce435b048e097cc0891866b8437ef61ec338fb3670e59266f87e6cd",
      "~/.cache/kdev-control/runs/return/desktop-proof/chat-auto-scroll-toggle-panel-return-with-expanded-activity-chromium/reloaded.png": "b699a43e9059c40fe04467dc271cd907b2b2940bf40157c5a22225d03828c5ce",
      "~/.cache/kdev-control/runs/return/desktop-proof/chat-auto-scroll-toggle-panel-return-with-hidden-output-chromium/reading.png": "dea661de0537987844fd79d137220a4b6d4c2260e502a7e5bc0947c688bef295",
      "~/.cache/kdev-control/runs/return/desktop-proof/chat-auto-scroll-toggle-panel-return-with-hidden-output-chromium/resumed.png": "7be2a019e0de27d9381f2897ebc899275a95e09ddb1832461c5d2c3233670415"
    }
  },
  {
    "id": "touch",
    "attempt": 1,
    "revision": "01e62e077864591da2f951bd23843af723a06aa5 + working tree",
    "digest": "681b8235e6edf75e27c50d34864910dd4b7350ba10c1a621ef896c89552a518f",
    "observed": "All 14 mobile Chrome tests passed. A touch drag held the reading offset across output. Jump to latest restored follow for the next append.",
    "evidence": [
      "~/.cache/kdev-control/runs/return/mobile"
    ],
    "verdict": "pass",
    "review": {
      "phone/reading": {
        "capture": "~/.cache/kdev-control/runs/return/mobile-proof/chat-mobile-auto-scroll-toggle-panel-return-touch-recovery-mobile-chrome/reading.png",
        "simplicity_verdict": "pass",
        "simplicity": "Upward touch holds earlier notes and leaves the jump control accessible.",
        "visual_verdict": "pass",
        "visual": "Notes 60 through 65 are readable above the separate composer."
      },
      "phone/resumed": {
        "capture": "~/.cache/kdev-control/runs/return/mobile-proof/chat-mobile-auto-scroll-toggle-panel-return-touch-recovery-mobile-chrome/resumed.png",
        "simplicity_verdict": "pass",
        "simplicity": "One tap resumes automatic following.",
        "visual_verdict": "pass",
        "visual": "All six tool calls and Output after resume fit above the toolbar with no overlap."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/return/mobile": "b46aa233882fb26a177786f80ce54a58ed3717561566fc40a00d062bc1b7b18b",
      "~/.cache/kdev-control/runs/return/mobile-proof/chat-mobile-auto-scroll-toggle-panel-return-touch-recovery-mobile-chrome/reading.png": "bc1c7cdcf64a4c8f67c633764c54ce1ed074198b2206e240bcb18cb957b47d25",
      "~/.cache/kdev-control/runs/return/mobile-proof/chat-mobile-auto-scroll-toggle-panel-return-touch-recovery-mobile-chrome/resumed.png": "c17e75ec51753a5400448d06856054aa7d5de0c2bad10030db73fb75a53add6c"
    }
  },
  {
    "id": "activation",
    "attempt": 2,
    "resolution": "Corrected review findings and reran the scenario on the revised inputs",
    "revision": "01e62e077864591da2f951bd23843af723a06aa5 + working tree",
    "digest": "6b61ed943392d89cbbaca840068c8f648feeb400a83d7082abf795cf7d23c292",
    "observed": "Follow reaches 1600 on first measurable layout and survives placeholder growth. Claimed unread returns reach 1600 or 970 and a placed divider wins at 320. Disabled wheel input survives listener replacement. The focused run passed 194 tests across three files.",
    "evidence": [
      "~/.cache/kdev-control/runs/return-review/final-units",
      "~/.cache/kdev-control/runs/return-review/red5",
      "~/.cache/kdev-control/runs/return-review/type-final"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/return-review/final-units": "d0c444a8566801b23521c2ce4881774032e7f1fa0c60e0a44c83d1a00c186051",
      "~/.cache/kdev-control/runs/return-review/red5": "a92538a8ce5a6a7a82e7ac909cc406616bdfd0015b9d68ebe01c8e43306fa08e",
      "~/.cache/kdev-control/runs/return-review/type-final": "1339d53054079e887604c3874dd0496e4dd9639c19060df2765379ae63a6fce3"
    }
  },
  {
    "id": "panel-order",
    "attempt": 2,
    "resolution": "Corrected review findings and reran the scenario on the revised inputs",
    "revision": "01e62e077864591da2f951bd23843af723a06aa5 + working tree",
    "digest": "6b61ed943392d89cbbaca840068c8f648feeb400a83d7082abf795cf7d23c292",
    "observed": "Controlled observer and frame delivery with SessionPanelContent preserves the bottom and restores a 30px reader gap at 970. The second return after late growth and a pause without movement preserves 1700. Default panel restoration remains available.",
    "evidence": [
      "~/.cache/kdev-control/runs/return-review/final-units",
      "~/.cache/kdev-control/runs/return-review/red5"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/return-review/final-units": "d0c444a8566801b23521c2ce4881774032e7f1fa0c60e0a44c83d1a00c186051",
      "~/.cache/kdev-control/runs/return-review/red5": "a92538a8ce5a6a7a82e7ac909cc406616bdfd0015b9d68ebe01c8e43306fa08e"
    }
  },
  {
    "id": "disclosure",
    "attempt": 2,
    "resolution": "Corrected review findings and reran the scenario on the revised inputs",
    "revision": "01e62e077864591da2f951bd23843af723a06aa5 + working tree",
    "digest": "6b61ed943392d89cbbaca840068c8f648feeb400a83d7082abf795cf7d23c292",
    "observed": "Only explicit group opens get a delayed reveal. A 1200px subagent in a 400px viewport requests click anchoring only. Nested activity and child lists retain their open state with no additional inspection after reload. Group reopening allows a fresh request, cancelled by a wheel or hide.",
    "evidence": [
      "~/.cache/kdev-control/runs/return-review/final-units",
      "~/.cache/kdev-control/runs/return-review/red5"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/return-review/final-units": "d0c444a8566801b23521c2ce4881774032e7f1fa0c60e0a44c83d1a00c186051",
      "~/.cache/kdev-control/runs/return-review/red5": "a92538a8ce5a6a7a82e7ac909cc406616bdfd0015b9d68ebe01c8e43306fa08e"
    }
  },
  {
    "id": "return",
    "attempt": 2,
    "resolution": "Corrected review findings and reran the scenario on the revised inputs",
    "revision": "01e62e077864591da2f951bd23843af723a06aa5 + working tree",
    "digest": "6b61ed943392d89cbbaca840068c8f648feeb400a83d7082abf795cf7d23c292",
    "observed": "15 Chromium tests and two Firefox replays passed. First and final measured gaps were 0px for both return cases in both browsers. No activation requested older history. Deliberate scrolling to the top did.",
    "evidence": [
      "~/.cache/kdev-control/runs/return-review/desktop",
      "~/.cache/kdev-control/runs/return-review/firefox",
      "~/.cache/kdev-control/runs/return-review/desktop-proof/chat-auto-scroll-toggle-panel-return-with-expanded-activity-chromium/activation.json",
      "~/.cache/kdev-control/runs/return-review/desktop-proof/chat-auto-scroll-toggle-panel-return-with-hidden-output-chromium/activation.json",
      "~/.cache/kdev-control/runs/return-review/firefox-proof/chat-auto-scroll-toggle-Firefox-panel-return-false-chromium/activation.json",
      "~/.cache/kdev-control/runs/return-review/firefox-proof/chat-auto-scroll-toggle-Firefox-panel-return-true-chromium/activation.json",
      "~/.cache/kdev-control/runs/return-review/firefox-proof/chat-auto-scroll-toggle-Firefox-panel-return-false-chromium/firefox.zip",
      "~/.cache/kdev-control/runs/return-review/firefox-proof/chat-auto-scroll-toggle-Firefox-panel-return-true-chromium/firefox.zip",
      "~/.cache/kdev-control/runs/return-review/tmp/kandev-run.e2e.z95Qzzvq.log"
    ],
    "verdict": "pass",
    "review": {
      "desktop/return": {
        "capture": "~/.cache/kdev-control/runs/return-review/desktop-proof/chat-auto-scroll-toggle-panel-return-with-hidden-output-chromium/return.png",
        "simplicity_verdict": "pass",
        "simplicity": "Selecting Agent reveals missed output directly.",
        "visual_verdict": "pass",
        "visual": "The missed message fits above the composer with the tab selected."
      },
      "desktop/nested": {
        "capture": "~/.cache/kdev-control/runs/return-review/desktop-proof/chat-auto-scroll-toggle-panel-return-with-expanded-activity-chromium/nested.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reviewer and the tool group expand independently.",
        "visual_verdict": "pass",
        "visual": "Review complete and all six indented tool calls are legible above the toolbar."
      },
      "desktop/reloaded": {
        "capture": "~/.cache/kdev-control/runs/return-review/desktop-proof/chat-auto-scroll-toggle-panel-return-with-expanded-activity-chromium/reloaded.png",
        "simplicity_verdict": "pass",
        "simplicity": "Both disclosures remain open without a second click.",
        "visual_verdict": "pass",
        "visual": "The same rows remain aligned and the composer stays clear."
      },
      "desktop/reading": {
        "capture": "~/.cache/kdev-control/runs/return-review/desktop-proof/chat-auto-scroll-toggle-panel-return-with-hidden-output-chromium/reading.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reading stays on earlier messages as output arrives.",
        "visual_verdict": "pass",
        "visual": "Review note 60 and New reply 3 remain visible with navigation controls accessible."
      },
      "desktop/resumed": {
        "capture": "~/.cache/kdev-control/runs/return-review/desktop-proof/chat-auto-scroll-toggle-panel-return-with-hidden-output-chromium/resumed.png",
        "simplicity_verdict": "pass",
        "simplicity": "One recovery action brings later replies into view.",
        "visual_verdict": "pass",
        "visual": "The latest Later true line clears the composer and the follow control is visible."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/return-review/desktop": "a7c881ca2f0b32ce807b3830d90cff756f814f104c0f46e9797aeac8e96c03ef",
      "~/.cache/kdev-control/runs/return-review/firefox": "c4292695967abb59b720ff76cabc755a3b282907a4ce18f58b109eebd5037fe9",
      "~/.cache/kdev-control/runs/return-review/desktop-proof/chat-auto-scroll-toggle-panel-return-with-expanded-activity-chromium/activation.json": "8a2acfd3317135a0e0ff90ccbce2dc27fa66436304665b0d8a1c79dfbffd8a19",
      "~/.cache/kdev-control/runs/return-review/desktop-proof/chat-auto-scroll-toggle-panel-return-with-hidden-output-chromium/activation.json": "bea607c9e4e85d08fa3f4798a61e9eb026e0d3fe713bb76019530106980e26fa",
      "~/.cache/kdev-control/runs/return-review/firefox-proof/chat-auto-scroll-toggle-Firefox-panel-return-false-chromium/activation.json": "ac574b020cea314a783f673186da162c4abd11ab9a81fd77e9d27a0d18a6531b",
      "~/.cache/kdev-control/runs/return-review/firefox-proof/chat-auto-scroll-toggle-Firefox-panel-return-true-chromium/activation.json": "621c0bd2d062c198f9d603fcf75267c86b5d4f350edc385e9bd88fbc39eed7d7",
      "~/.cache/kdev-control/runs/return-review/firefox-proof/chat-auto-scroll-toggle-Firefox-panel-return-false-chromium/firefox.zip": "e2c673c59c6af91d1a1583ad64c7b1495f6804576947172ccd644153d0bddd8c",
      "~/.cache/kdev-control/runs/return-review/firefox-proof/chat-auto-scroll-toggle-Firefox-panel-return-true-chromium/firefox.zip": "69d1467c65a18c5042aa58fafe5e07f1be1637d13951805794c2fdde29f89d77",
      "~/.cache/kdev-control/runs/return-review/tmp/kandev-run.e2e.z95Qzzvq.log": "e881727dbfc3a0c5f8c59b46aeb8915dac86cf0caeaa1b6792a4a03fc8134d62",
      "~/.cache/kdev-control/runs/return-review/desktop-proof/chat-auto-scroll-toggle-panel-return-with-hidden-output-chromium/return.png": "b87f04e25b8bf3c0ad40e87c6466ed90453df04dbb1e869de0f4bbb765cd7293",
      "~/.cache/kdev-control/runs/return-review/desktop-proof/chat-auto-scroll-toggle-panel-return-with-expanded-activity-chromium/nested.png": "6b28e6452ce435b048e097cc0891866b8437ef61ec338fb3670e59266f87e6cd",
      "~/.cache/kdev-control/runs/return-review/desktop-proof/chat-auto-scroll-toggle-panel-return-with-expanded-activity-chromium/reloaded.png": "b699a43e9059c40fe04467dc271cd907b2b2940bf40157c5a22225d03828c5ce",
      "~/.cache/kdev-control/runs/return-review/desktop-proof/chat-auto-scroll-toggle-panel-return-with-hidden-output-chromium/reading.png": "6da0d6fa53d5a1cb597c3c45f643aa57d48b8aba4ee89b49e2ca1964fdfd07f6",
      "~/.cache/kdev-control/runs/return-review/desktop-proof/chat-auto-scroll-toggle-panel-return-with-hidden-output-chromium/resumed.png": "7be2a019e0de27d9381f2897ebc899275a95e09ddb1832461c5d2c3233670415"
    }
  },
  {
    "id": "touch",
    "attempt": 2,
    "resolution": "Corrected review findings and reran the scenario on the revised inputs",
    "revision": "01e62e077864591da2f951bd23843af723a06aa5 + working tree",
    "digest": "6b61ed943392d89cbbaca840068c8f648feeb400a83d7082abf795cf7d23c292",
    "observed": "All 14 mobile Chrome tests passed. A touch drag held the reading offset across output. Jump to latest restored follow for the next append.",
    "evidence": [
      "~/.cache/kdev-control/runs/return-review/mobile"
    ],
    "verdict": "pass",
    "review": {
      "phone/reading": {
        "capture": "~/.cache/kdev-control/runs/return-review/mobile-proof/chat-mobile-auto-scroll-toggle-panel-return-touch-recovery-mobile-chrome/reading.png",
        "simplicity_verdict": "pass",
        "simplicity": "Upward touch holds earlier notes and leaves the jump control accessible.",
        "visual_verdict": "pass",
        "visual": "Notes 60 through 65 are readable above the separate composer."
      },
      "phone/resumed": {
        "capture": "~/.cache/kdev-control/runs/return-review/mobile-proof/chat-mobile-auto-scroll-toggle-panel-return-touch-recovery-mobile-chrome/resumed.png",
        "simplicity_verdict": "pass",
        "simplicity": "One tap resumes automatic following.",
        "visual_verdict": "pass",
        "visual": "All six tool calls and Output after resume fit above the toolbar with no overlap."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/return-review/mobile": "74284b29c5455b574bbdfe386bbac21ba96aed5d1bc1788d06bf13038228223b",
      "~/.cache/kdev-control/runs/return-review/mobile-proof/chat-mobile-auto-scroll-toggle-panel-return-touch-recovery-mobile-chrome/reading.png": "08ab3e6bb17a78dcaa1ed547cb190f06c707d0d994907c029e56f222facdb640",
      "~/.cache/kdev-control/runs/return-review/mobile-proof/chat-mobile-auto-scroll-toggle-panel-return-touch-recovery-mobile-chrome/resumed.png": "c17e75ec51753a5400448d06856054aa7d5de0c2bad10030db73fb75a53add6c"
    }
  }
]
```
