---
id: "01-toolbar"
specification_version: 1
title: "One phone action row"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-PHONE-COMPOSER-001
  - REQ-UI-PERSISTENT-STATUS-MOTION-003
acceptance_criteria:
  - AC-UI-PHONE-COMPOSER-001.3
  - AC-UI-PHONE-COMPOSER-001.5
  - AC-UI-PHONE-COMPOSER-001.10
  - AC-UI-PHONE-COMPOSER-001.1
  - AC-UI-PHONE-COMPOSER-001.2
  - AC-UI-PHONE-COMPOSER-001.4
  - AC-UI-PHONE-COMPOSER-001.9
  - AC-UI-PHONE-COMPOSER-001.11
  - AC-UI-PERSISTENT-STATUS-MOTION-003.1
system_design:
  - ../../specs/ui/system-design/phone-composer-actions.md
  - ../../specs/ui/system-design/persistent-status-motion.md
---

# Task 01. One phone action row

## Summary

Keep one editable line and a stable toolbar in task chat and Quick Chat.
Move installed tools into More while preserving the editing session.

## In scope

PhoneToolbar, PhoneComposerTools, compact model presentation, phone
glyphs and editor styling. Keep session selection, disabled states and
the existing plugin capability. Reuse the native tools sheet. Preserve
attachment, Plan and confirmation flows.

## Out of scope

Header placement, plugin APIs, new permissions and other composer variants.

## Acceptance

- Native controls fit without clipping in the narrow busy state.
- More retains active plugin state and targets only the current draft.
- The phone surface has visible focus and no glow. Other layouts keep their current behavior.

## ASCII UI preview

See the [combined preview](plan.md#ascii-ui-preview).

### UI-01. Task chat and Quick Chat

Phone before, running with extensions (reported screenshot)

```text
[Queue instructions...                    ]
-------------------------------------------
               [context] [mic] [wave] [..]
[clip] [* 6.3 Astra / High v]  [...] [pause]
```

Phone after, keyboard open or closed

```text
Idle
+----------------------------------------+
| Write a message...                     |
| [+] [* 6.3 Astra / High v] [o] [...] [^] |
+----------------------------------------+
Running, empty
| Queue instructions...                  |
| [+] [* 6.3 Astra / High v] [o] [...] [#] |
Running, draft at 320px
| Check the tests                        |
| [+] [* Astra v] [(...)] [#] [^]        |
Cancelling
| [+] [* Astra v] [o] [...] [busy]       |
More actions                   [Close]
| Plan mode                              |
| [Voice] [Plugin actions]               |
| Session context                        |
| Connections and other available tools  |
| Reset context                          |

Desktop unchanged
[Editor                                      ]
[Attach] [Model] [Mode] [Tools] [o] [Plugins] [Send]
```

The square (#) stops the turn. The arrow (^) sends or queues a draft.
Disable Send when empty. The ring (o) opens context details. If space
is tight, keep the provider (*) and show the ring around More. In that
case More includes context usage. Omit the ring when no data exists.
Keep the shown order, one row at standard size and one rounded editor
surface. The editor scrolls above the row. More
has a fixed header and one scrolling body. The text, spacing and example
plugin names are illustrative. Use localized names and actual model data.
See .1 to .5 and .9 to .11 in REQ-UI-PHONE-COMPOSER-001.
Check the row, turn, plugin and motion scenarios.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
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
    "apps/web/e2e/tests/plugins/composer-actions.spec.ts",
    "apps/web/app/globals.css",
    "apps/web/hooks/use-responsive-breakpoint.ts",
    "apps/web/e2e/fixtures/test-base.ts",
    "apps/web/e2e/pages/session-page.ts",
    "apps/web/e2e/playwright.config.ts"
  ],
  "scenarios": [
    {
      "id": "plugin",
      "ac": [
        "AC-UI-PHONE-COMPOSER-001.3",
        "AC-UI-PHONE-COMPOSER-001.5",
        "AC-UI-PHONE-COMPOSER-001.10"
      ],
      "owner": "01-toolbar",
      "setup": "Install the fixture in task chat and Quick Chat. Place the caret between two words.",
      "action": "Open More, insert text, start a stateful action, dismiss, change keyboard state and reopen. Stop the action. Switch sessions.",
      "expected": "Insertion uses the saved caret. Reopening retains one active instance. Stop works once. The new session receives no stale edit. Submit reaches the intended transcript.",
      "check": "mobile-composer-actions, mobile-plugin-action-ux and mobile-plugin-action-motion. Capture the open sheet, live action after reopening and transcript. Verify the fixture state and focus return.",
      "surfaces": [
        "phone/tools",
        "phone/reopened",
        "phone/quick-chat",
        "phone/session-switch"
      ],
      "cadence": "early",
      "risk": "high"
    },
    {
      "id": "row",
      "ac": [
        "AC-UI-PHONE-COMPOSER-001.1",
        "AC-UI-PHONE-COMPOSER-001.2",
        "AC-UI-PHONE-COMPOSER-001.4",
        "AC-UI-PHONE-COMPOSER-001.5",
        "AC-UI-PHONE-COMPOSER-001.9"
      ],
      "owner": "01-toolbar",
      "setup": "Use 320, 360 and 390px with long names, pending then measured context, and a narrow fine pointer. Include 767 and 768px.",
      "action": "Attach a file, inspect model and context, dismiss and resize with a draft. Repeat with larger type.",
      "expected": "One row at default size. Full settings, attachment and draft survive. Enlarged text reflows. No horizontal overflow.",
      "check": "mobile-model-selector, mobile-context-window-source, mobile-composer-webkit, mobile-quick-chat-entry and mobile-composer-attachment-scope. Record bounding boxes, edge taps, model text and screenshots before scrolling.",
      "surfaces": [
        "phone/idle",
        "phone/context",
        "phone/model",
        "phone/large-type",
        "phone/fine-pointer",
        "tablet/toolbar"
      ]
    },
    {
      "id": "turn",
      "ac": [
        "AC-UI-PHONE-COMPOSER-001.4",
        "AC-UI-PHONE-COMPOSER-001.9",
        "AC-UI-PHONE-COMPOSER-001.11"
      ],
      "owner": "01-toolbar",
      "setup": "Hold a cancellable mock turn at 320px with context usage present.",
      "action": "Type a draft, inspect context in More, tap Queue, inspect the queue, then stop a held turn. Exercise pending cancellation and retry on failure.",
      "expected": "Stop and Queue fit together. The provider and model remain visible. More exposes context details if the ring shares its target. One draft enters the queue without cancelling. Stop targets the active turn. Pending disables repeated cancellation. Failure restores the control.",
      "check": "mobile-queue-admission-busy and mobile-cancel-turn-availability plus toolbar Vitest. Capture empty and populated busy rows, pending state, queue readback and settled transcript.",
      "surfaces": [
        "phone/running",
        "phone/queue",
        "phone/cancelling",
        "phone/retry"
      ]
    },
    {
      "id": "motion",
      "ac": [
        "AC-UI-PHONE-COMPOSER-001.11",
        "AC-UI-PERSISTENT-STATUS-MOTION-003.1"
      ],
      "owner": "01-toolbar",
      "setup": "Open task chat at phone and wider widths with normal and reduced motion.",
      "action": "Focus the editor, start and settle a turn. Inspect the same controls on desktop.",
      "expected": "Phone has one rounded surface, clear focus, plus and stop glyphs and no glow target. Desktop retains its pulse. Activity remains identifiable.",
      "check": "mobile-persistent-animation-motion, persistent-animation-motion and toolbar-overflow. Compare computed radius, divider, focus, busy and settled screenshots with UI-01. Check desktop plugin actions.",
      "surfaces": [
        "phone/focus",
        "phone/reduced-motion",
        "desktop/running",
        "desktop/settled"
      ]
    }
  ]
}
```

## Verification

The drawer can destroy local plugin state. Run the plugin scenario first.
Use the fixture's pressed state across dismissal and its busy Stop action.
This proves host continuity. It does not certify third-party microphone hardware.
Measure 36px faces and 44px targets before taps, including centers and
edges next to Queue. Keep the 48px editable area and user resize preference.
Check actual content width before truncating model details.
Update expectComposerFits to check the separate context control or the
More path. Check its position and hit target with measured usage.
Compare the original and new toolbar heights at the same width, font,
draft and saved editor height. Record the actual transcript space gained.
The saved 110px minimum can absorb part of the removed row.
Check that a failed upload still shows recovery and prevents submission.
Update the phone plugin instructions in docs/public/plugins.md and
docs/public/plugins-authoring.md when implementing the new location.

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
systemd-run --user --scope --quiet -p MemoryMax=8G -- pnpm --dir apps/web exec vitest run components/task/chat/chat-input-toolbar.test.tsx components/task/chat/chat-input-toolbar-composer.test.tsx components/task/chat/chat-input-toolbar-attachments.test.tsx components/task/chat/chat-input-body.test.tsx components/task/chat/chat-input-body-classes.test.ts components/task/chat/token-usage-display.test.tsx
systemd-run --user --scope --quiet -p MemoryMax=8G -- pnpm --dir apps/web run typecheck
systemd-run --user --scope --quiet -p MemoryMax=8G -- pnpm --dir apps/web exec oxlint -c oxlint.config.mjs --deny-warnings components/task/chat/chat-input-toolbar-mobile.tsx components/task/chat/chat-input-toolbar-primitives.tsx components/task/chat/phone-composer-tools.tsx components/task/chat/token-usage-display.tsx components/task/chat/chat-input-body.tsx components/task/chat/chat-input-body-classes.ts components/task/model-selector.tsx components/model-config-selector.tsx components/task/chat/chat-input-toolbar.test.tsx components/task/chat/chat-input-toolbar-composer.test.tsx components/task/chat/chat-input-toolbar-attachments.test.tsx components/task/chat/chat-input-body.test.tsx components/task/chat/chat-input-body-classes.test.ts components/task/chat/token-usage-display.test.tsx
systemd-run --user --scope --quiet -p MemoryMax=8G -- pnpm --dir apps/web exec playwright install chromium webkit
systemd-run --user --scope --quiet -p MemoryMax=8G -- scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --reuse-build --shards 1 --project mobile-chrome tests/chat/mobile-model-selector.spec.ts tests/chat/mobile-composer-webkit.spec.ts tests/chat/mobile-context-window-source.spec.ts tests/chat/mobile-quick-chat-entry.spec.ts tests/chat/mobile-composer-attachment-scope.spec.ts tests/chat/mobile-queue-admission-busy.spec.ts tests/chat/mobile-cancel-turn-availability.spec.ts tests/chat/mobile-persistent-animation-motion.spec.ts tests/plugins/mobile-composer-actions.spec.ts tests/plugins/mobile-plugin-action-ux.spec.ts tests/plugins/mobile-plugin-action-motion.spec.ts
systemd-run --user --scope --quiet -p MemoryMax=8G -- scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --reuse-build --shards 1 --project chromium tests/chat/toolbar-overflow.spec.ts tests/chat/persistent-animation-motion.spec.ts tests/plugins/plugin-action-motion.spec.ts tests/plugins/composer-actions.spec.ts
systemd-run --user --scope --quiet -p MemoryMax=8G -- node scripts/validate-public-docs.mjs
git diff --check
```

## Files likely touched

Under `apps/web/components/`:

- `task/chat/chat-input-toolbar-mobile.tsx`
- `task/chat/chat-input-toolbar-primitives.tsx`
- `task/chat/phone-composer-tools.tsx`
- `task/chat/token-usage-display.tsx`
- `task/chat/chat-input-body.tsx`
- `task/chat/chat-input-body-classes.ts`
- `task/model-selector.tsx`
- `model-config-selector.tsx`

Use the matching tests, helpers and shared styles listed in Scenarios.
Update inputs for any new files before recording evidence.

## Dependencies

None. Order 02 owns the combined keyboard check.

## Risks

Losing plugin state can prevent the user from stopping an active recording.

## Parallelism

`sequential`

## Inputs

Use the linked designs, matching requirements and scenario inputs above.
Retain existing gates, localized labels and session identity checks.

## Results

```json
[
  {
    "id": "plugin",
    "attempt": 1,
    "revision": "c3b72fdf3729d2e56e8b7367b60ffa31220ae113",
    "digest": "0624426852b63422fbbf31c9cd50aeff20df8ff26c13258700499620df5a0b1a",
    "observed": "After reopening More, the selected plugin retained its pressed state and accepted Stop. The fixture inserted DICTATED between head and tail, returned focus to the editor on request and sent the draft. The new session opened with fresh controls. Quick Chat targeted its own session.",
    "evidence": [
      "~/.cache/kdev-control/runs/phone-0654e414/mobile.log",
      "~/.cache/kdev-control/runs/phone-0654e414/quick.log",
      "~/.cache/kdev-control/runs/phone-0654e414/desktop.log",
      "~/.cache/kdev-control/runs/phone-0654e414/mobile-composer-actions--transcript.png",
      "~/.cache/kdev-control/runs/phone-0654e414/check1.txt",
      "~/.cache/kdev-control/runs/phone-0654e414/picker.md",
      "~/.cache/kdev-control/runs/phone-0654e414/quick.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/phone-0654e414/mobile.log": "ad90a8e57a317f0ca12f25c03549cd9196e146db0ddcdbac792055493ae89714",
      "~/.cache/kdev-control/runs/phone-0654e414/quick.log": "3101b656a70e788dea51e62b62211c536a08f11cebad9bf91cf27f64d36b344a",
      "~/.cache/kdev-control/runs/phone-0654e414/desktop.log": "b993ee07f3f91a5795b05973147c40ae16da7a8ba0d1669125e8336498dd8694",
      "~/.cache/kdev-control/runs/phone-0654e414/mobile-composer-actions--transcript.png": "c35e0401f084911620f95058665aa4dd2d664e5908914c77b1e2b0bfa904a103",
      "~/.cache/kdev-control/runs/phone-0654e414/check1.txt": "18f6868e021c694b520e53b80c4e7bb7a4bc93e1dec2cf89040f39e0536a383f",
      "~/.cache/kdev-control/runs/phone-0654e414/picker.md": "67d5871d284cac9a33aa4836b1f0880eae55d1cb24680514632a6888787281b3",
      "~/.cache/kdev-control/runs/phone-0654e414/quick.md": "10be0c6443c2c2f20a92c1c0dc64f3a5b7bb92e78f381d06d438099fce30a3f8",
      "~/.cache/kdev-control/runs/phone-0654e414/mobile-plugin-action-ux--tools.png": "76bcc8aac3e50125a025c206db78b111d6e1bc7038747fbfe4e1a4f4628e9d14",
      "~/.cache/kdev-control/runs/phone-0654e414/mobile-plugin-action-ux--reopened.png": "91bf76fb6877bc88df024971dc2c10a9f051b2be0e0d8b05dbf1a0f7aa0eb736",
      "~/.cache/kdev-control/runs/phone-0654e414/mobile-composer-actions--quick-chat.png": "6de6b0cd6111be8251d506b44260fe103fd1031ba97fd7722f0cc47ce2dd6e76",
      "~/.cache/kdev-control/runs/phone-0654e414/mobile-composer-actions--session-switch.png": "75250835f0c374d15c09070bad6e9da168392663313e4a898be2e40f04e82acd"
    },
    "verdict": "pass",
    "review": {
      "phone/tools": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414/mobile-plugin-action-ux--tools.png",
        "simplicity_verdict": "pass",
        "simplicity": "More groups plugin commands with the native tools.",
        "visual_verdict": "pass",
        "visual": "The close control and all fixture actions fit inside the sheet."
      },
      "phone/reopened": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414/mobile-plugin-action-ux--reopened.png",
        "simplicity_verdict": "pass",
        "simplicity": "The busy action is still available after dismissal.",
        "visual_verdict": "pass",
        "visual": "The pressed action has a shaded face and Stop remains visible."
      },
      "phone/quick-chat": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414/mobile-composer-actions--quick-chat.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same sheet is available in an active Quick Chat.",
        "visual_verdict": "pass",
        "visual": "Plan is omitted and the remaining commands stay aligned."
      },
      "phone/session-switch": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414/mobile-composer-actions--session-switch.png",
        "simplicity_verdict": "pass",
        "simplicity": "The new session has its own actions.",
        "visual_verdict": "pass",
        "visual": "The old pressed state is cleared and the native labels remain visible."
      }
    }
  },
  {
    "id": "row",
    "attempt": 1,
    "revision": "c3b72fdf3729d2e56e8b7367b60ffa31220ae113",
    "digest": "0624426852b63422fbbf31c9cd50aeff20df8ff26c13258700499620df5a0b1a",
    "observed": "At 393px the toolbar went from 91 to 46 CSS pixels. The 48px typing minimum and 110px saved height left 29px more room for the transcript. The 320, 360, 390 and 767px controls fit in one row. WebKit, attachment retry and the tablet boundary were checked separately.",
    "evidence": [
      "~/.cache/kdev-control/runs/phone-0654e414/before.png",
      "~/.cache/kdev-control/runs/phone-0654e414/mobile.log",
      "~/.cache/kdev-control/runs/phone-0654e414/desktop.log",
      "~/.cache/kdev-control/runs/phone-0654e414/check1.txt",
      "~/.cache/kdev-control/runs/phone-0654e414/quick.log",
      "~/.cache/kdev-control/runs/phone-0654e414/compact.png",
      "~/.cache/kdev-control/runs/phone-0654e414/covered-close.png",
      "~/.cache/kdev-control/runs/phone-0654e414/large-initial.png",
      "~/.cache/kdev-control/runs/phone-0654e414/mobile-initial.log",
      "~/.cache/kdev-control/runs/phone-0654e414/interrupted.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/phone-0654e414/before.png": "233299e0ff881bfaf94b4442acbfec0702251dc0db24a0a09befdfbeeb8e8ea2",
      "~/.cache/kdev-control/runs/phone-0654e414/mobile.log": "ad90a8e57a317f0ca12f25c03549cd9196e146db0ddcdbac792055493ae89714",
      "~/.cache/kdev-control/runs/phone-0654e414/desktop.log": "b993ee07f3f91a5795b05973147c40ae16da7a8ba0d1669125e8336498dd8694",
      "~/.cache/kdev-control/runs/phone-0654e414/check1.txt": "18f6868e021c694b520e53b80c4e7bb7a4bc93e1dec2cf89040f39e0536a383f",
      "~/.cache/kdev-control/runs/phone-0654e414/quick.log": "3101b656a70e788dea51e62b62211c536a08f11cebad9bf91cf27f64d36b344a",
      "~/.cache/kdev-control/runs/phone-0654e414/compact.png": "726e440114875f4c37ff9635254ffb86a8e61ec08d25a6fc854e6d7c3982fc46",
      "~/.cache/kdev-control/runs/phone-0654e414/covered-close.png": "4555134828fd66bf20546f41584f33a19a662452b4d417ab136a094b2e44e084",
      "~/.cache/kdev-control/runs/phone-0654e414/large-initial.png": "ee3ba03e8f79665abffb5790ee3f20af4f87556904cc1b42aeaf80abd6588d43",
      "~/.cache/kdev-control/runs/phone-0654e414/mobile-initial.log": "71ec500745eb34157acd4de31729b2e61f19107cc1fe8e07d9acf6383408e81d",
      "~/.cache/kdev-control/runs/phone-0654e414/interrupted.log": "a4d0a9d44fa9d0f5f434d55ec30db3fe24aa2f0533ebfc85503f1bc10eebda45",
      "~/.cache/kdev-control/runs/phone-0654e414/mobile-model-selector--phone-320.png": "407c8786d4fd7511c405c6a0b42e5fc8038b21b005f1f3b84df31e412e190062",
      "~/.cache/kdev-control/runs/phone-0654e414/mobile-context-window-source--context-in-more.png": "a7c7cf3a077e7d35cb1e4b7ba9edd91bfb30d8cbfacb002e62aedf446f00e8eb",
      "~/.cache/kdev-control/runs/phone-0654e414/mobile-model-selector--mobile-model-selector.png": "cb771cc08a00b59cb924a01da0d056b438fb06bc73619d65a6b145f0fd469a2c",
      "~/.cache/kdev-control/runs/phone-0654e414/mobile-context-window-source--large-text.png": "ce21d06be97e04a33013ce1e8d81aa368255035194d8eb0cf32c9c73d4dc96f3",
      "~/.cache/kdev-control/runs/phone-0654e414/toolbar-overflow--fine-pointer.png": "9e032756eef07b48b251b600b8ad46f845a230caa5dd488c9a7d245d6f65e0a7",
      "~/.cache/kdev-control/runs/phone-0654e414/mobile-model-selector--tablet.png": "32c5fe10ee55ce23a06de7222c7e1b8e7728f96e1fd098118d097bda3973f713"
    },
    "verdict": "pass",
    "review": {
      "phone/idle": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414/mobile-model-selector--phone-320.png",
        "simplicity_verdict": "pass",
        "simplicity": "One tap opens the selected model.",
        "visual_verdict": "pass",
        "visual": "The provider and name fit between Attach and More."
      },
      "phone/context": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414/mobile-context-window-source--context-in-more.png",
        "simplicity_verdict": "pass",
        "simplicity": "Tap the context label to read the values in place.",
        "visual_verdict": "pass",
        "visual": "The details stay below the header and leave Close exposed."
      },
      "phone/model": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414/mobile-model-selector--mobile-model-selector.png",
        "simplicity_verdict": "pass",
        "simplicity": "The model and effort are in one picker.",
        "visual_verdict": "pass",
        "visual": "The selection, alternatives and effort label remain distinct."
      },
      "phone/large-type": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414/mobile-context-window-source--large-text.png",
        "simplicity_verdict": "pass",
        "simplicity": "Larger type can wrap without reducing the targets.",
        "visual_verdict": "pass",
        "visual": "At 320px the model and context stay above More and Stop with no clipping."
      },
      "phone/fine-pointer": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414/toolbar-overflow--fine-pointer.png",
        "simplicity_verdict": "pass",
        "simplicity": "Clicking More opens the same tools with a mouse.",
        "visual_verdict": "pass",
        "visual": "The regular phone controls fit the narrow window."
      },
      "tablet/toolbar": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414/mobile-model-selector--tablet.png",
        "simplicity_verdict": "pass",
        "simplicity": "The tablet retains its existing compact controls.",
        "visual_verdict": "pass",
        "visual": "At the boundary the panel keeps its previous scrolling toolbar and divider."
      }
    }
  },
  {
    "id": "turn",
    "attempt": 1,
    "revision": "c3b72fdf3729d2e56e8b7367b60ffa31220ae113",
    "digest": "0624426852b63422fbbf31c9cd50aeff20df8ff26c13258700499620df5a0b1a",
    "observed": "The 320px Queue edge tap queued one message. Stop remained available. A pending stop disabled additional taps. The rejected stop became available again.",
    "evidence": [
      "~/.cache/kdev-control/runs/phone-0654e414/mobile.log",
      "~/.cache/kdev-control/runs/phone-0654e414/check1.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/phone-0654e414/mobile.log": "ad90a8e57a317f0ca12f25c03549cd9196e146db0ddcdbac792055493ae89714",
      "~/.cache/kdev-control/runs/phone-0654e414/check1.txt": "18f6868e021c694b520e53b80c4e7bb7a4bc93e1dec2cf89040f39e0536a383f",
      "~/.cache/kdev-control/runs/phone-0654e414/mobile-context-window-source--usage.png": "e8f14cb70f42229685a7b301435d92d404a510b61da2ac2ffa27f98b29cefe30",
      "~/.cache/kdev-control/runs/phone-0654e414/mobile-context-window-source--queue.png": "8f0fb1fdf799ddde9438a6a88b15cf71ae3e3e3baf627bb3771176a492e77cac",
      "~/.cache/kdev-control/runs/phone-0654e414/mobile-cancel-turn-availability--cancelling.png": "aede5ca5af3c7993494ded108040c73cc9648d59ba18d249d0faf6d1b81d8ed1",
      "~/.cache/kdev-control/runs/phone-0654e414/mobile-cancel-turn-availability--retry.png": "a845b1fb4bbff0be3fde94b67910eb1b47051a79c8915982b82a2010c7b8afa2"
    },
    "verdict": "pass",
    "review": {
      "phone/running": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414/mobile-context-window-source--usage.png",
        "simplicity_verdict": "pass",
        "simplicity": "Context opens directly when space permits.",
        "visual_verdict": "pass",
        "visual": "The ring and red Stop face are separate."
      },
      "phone/queue": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414/mobile-context-window-source--queue.png",
        "simplicity_verdict": "pass",
        "simplicity": "Stop and Queue are independent targets.",
        "visual_verdict": "pass",
        "visual": "The ring surrounds More and the provider stays visible."
      },
      "phone/cancelling": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414/mobile-cancel-turn-availability--cancelling.png",
        "simplicity_verdict": "pass",
        "simplicity": "Stop blocks repeated cancellation.",
        "visual_verdict": "pass",
        "visual": "The spinner occupies the same button."
      },
      "phone/retry": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414/mobile-cancel-turn-availability--retry.png",
        "simplicity_verdict": "pass",
        "simplicity": "A second tap can stop the turn after a failed request.",
        "visual_verdict": "pass",
        "visual": "The red square returns in its usual position."
      }
    }
  },
  {
    "id": "motion",
    "attempt": 1,
    "revision": "c3b72fdf3729d2e56e8b7367b60ffa31220ae113",
    "digest": "0624426852b63422fbbf31c9cd50aeff20df8ff26c13258700499620df5a0b1a",
    "observed": "A focused phone composer has a 16px radius, no divider and no glow node. The transcript still reports activity. Desktop pulse starts and settles.",
    "evidence": [
      "~/.cache/kdev-control/runs/phone-0654e414/mobile.log",
      "~/.cache/kdev-control/runs/phone-0654e414/desktop.log",
      "~/.cache/kdev-control/runs/phone-0654e414/check1.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/phone-0654e414/mobile.log": "ad90a8e57a317f0ca12f25c03549cd9196e146db0ddcdbac792055493ae89714",
      "~/.cache/kdev-control/runs/phone-0654e414/desktop.log": "b993ee07f3f91a5795b05973147c40ae16da7a8ba0d1669125e8336498dd8694",
      "~/.cache/kdev-control/runs/phone-0654e414/check1.txt": "18f6868e021c694b520e53b80c4e7bb7a4bc93e1dec2cf89040f39e0536a383f",
      "~/.cache/kdev-control/runs/phone-0654e414/mobile-persistent-animation-motion--focus.png": "d6e5589cd578671ddcc1f01c66ec9826fa9cb7a098ced8ccea2f4bfb78cf231a",
      "~/.cache/kdev-control/runs/phone-0654e414/mobile-persistent-animation-motion--composer-reduced-motion.png": "592dbc67d50322c340a8dced8c893050962b1a3525df7957c5a6814f36560f9c",
      "~/.cache/kdev-control/runs/phone-0654e414/persistent-animation-motion--running.png": "defb4e33e933739d78431232d4fdb170ee3f6785c0dc6d7ed774336c028a8248",
      "~/.cache/kdev-control/runs/phone-0654e414/persistent-animation-motion--settled.png": "1c955c3c3286dac4222194dd23b06d8d8ba20d4f239a725c7ec1428a20604f19"
    },
    "verdict": "pass",
    "review": {
      "phone/focus": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414/mobile-persistent-animation-motion--focus.png",
        "simplicity_verdict": "pass",
        "simplicity": "The active editor has one focus boundary.",
        "visual_verdict": "pass",
        "visual": "The rounded outline groups the field and toolbar."
      },
      "phone/reduced-motion": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414/mobile-persistent-animation-motion--composer-reduced-motion.png",
        "simplicity_verdict": "pass",
        "simplicity": "Running status stays readable without movement.",
        "visual_verdict": "pass",
        "visual": "The square Stop face stands out against the plain background."
      },
      "desktop/running": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414/persistent-animation-motion--running.png",
        "simplicity_verdict": "pass",
        "simplicity": "The desktop keeps inline tools.",
        "visual_verdict": "pass",
        "visual": "The existing active border and glow remain visible."
      },
      "desktop/settled": {
        "capture": "~/.cache/kdev-control/runs/phone-0654e414/persistent-animation-motion--settled.png",
        "simplicity_verdict": "pass",
        "simplicity": "Send returns after the reply.",
        "visual_verdict": "pass",
        "visual": "The idle outline replaces the glow."
      }
    }
  }
]
```
