---
id: "02-composer"
specification_version: 1
title: "Discoverable phone composer actions"
status: done
wave: 1
depends_on: []
finishes_after: ["01-phone-actions"]
plan: "plan.md"
requirements:
  - REQ-UI-PHONE-COMPOSER-001
acceptance_criteria:
  - AC-UI-PHONE-COMPOSER-001.1
  - AC-UI-PHONE-COMPOSER-001.2
  - AC-UI-PHONE-COMPOSER-001.3
  - AC-UI-PHONE-COMPOSER-001.4
  - AC-UI-PHONE-COMPOSER-001.5
  - AC-UI-PHONE-COMPOSER-001.6
  - AC-UI-PHONE-COMPOSER-001.7
system_design:
  - ../../specs/ui/system-design/phone-composer-actions.md
---

# Task 02: Discoverable phone composer actions

## Summary

Keep model, attachment, secondary actions and submission reachable without
horizontal scrolling. Reuse the model settings sheet and session state.

## In scope

Standard phone task and Quick Chat toolbars, localized labels, picker
handoff, compact context chips, plan actions and existing Playwright journeys.

## Out of scope

Reduced variants, tablet and desktop redesign, backend or permission changes.

## Acceptance

- The default row fits at 320px with a readable model name.
- Model and More open the corresponding controls and preserve drafts.
- Compact chips and Implement share space without overlap or sideways scrolling. Preserve busy and plugin actions.

## ASCII UI preview

See the [combined plan](plan.md#task-chat-and-quick-chat).

### Task chat and Quick Chat

```text
Desktop unchanged
[Existing toolbar and model options]       [Send]

Phone before, partial strip
[Plan] [MCP] [Default] [Mo...       [Send]

Phone proposed
[Write a message                         ]
[Attach] [Mock Fast v]     [...]     [Send]

Model settings             More actions
Mock Fast (selected)       Plan mode
Mock Smart                 Session context
Reasoning     Medium       MCP connections
Mode          Default      Enhance prompt
                           Reset context

Running with extra controls
[Usage] [Plugin actions]
[Attach] [Mock Fast v]     [...]     [Stop]
```

For AC-UI-PHONE-COMPOSER-001.1 through .5 the main controls stay visible
below the editor. Bracketed text names icon functions. The two sheets
open separately and scroll vertically. Additional actions are conditional.
Keep the mode and provider labels supplied by the session.

### UI-03: Task chat with attachments and plan mode

```text
Phone today                     Phone proposed
[ Plan            x ]           [Plan  x]       [Implement][v]
[Continue working... ]          [Continue working...          ]
        [Implement][v]          [+] [Mock Slow v]  [...] [Send]
[+] [Model v] [...] [Send]

Phone file draft                Phone with no Plan chip
[@ changes... pin x]            [Continue working...          ]
[Write a message   ]            [+] [Mock Slow v]  [...] [Send]
[+] [Model v] [...] [Send]      More > Implement
                                     > Implement in fresh agent

Desktop unchanged
[Context chips]
[Editor]
[Existing toolbar ...] [Implement][v] [Send]
```

For AC-UI-PHONE-COMPOSER-001.6 and .7, the Plan chip and eligible action
share a fixed line above the editor. Extra chips scroll vertically below
that line. Keep one visible compact surface per chip. Spacing and labels
are illustrative. Pending uploads disable both implementation paths.
A failed upload retains its preview and retry. Verify with the chips and
plan-actions scenarios before and after the change.

See the [combined preview](plan.md#ui-03-task-chat-with-attachments-and-plan-mode).

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/task/chat/chat-input-toolbar-mobile.tsx",
    "apps/web/components/task/chat/chat-input-toolbar.tsx",
    "apps/web/components/task/chat/chat-input-toolbar-primitives.tsx",
    "apps/web/components/task/chat/chat-input-plugin-actions.tsx",
    "apps/web/components/task/model-selector.tsx",
    "apps/web/components/task/mode-selector.tsx",
    "apps/web/components/model-config-selector.tsx",
    "apps/web/components/task/mobile/mobile-picker-sheet.tsx",
    "apps/web/e2e/tests/chat/mobile-model-selector.spec.ts",
    "apps/web/e2e/tests/chat/mobile-session-configuration-feedback.spec.ts",
    "apps/web/e2e/tests/task/mobile-session-mode-mismatch.spec.ts",
    "apps/web/e2e/tests/chat/mobile-reset-context-confirmation.spec.ts",
    "apps/web/e2e/tests/chat/mobile-composer-attachment-scope.spec.ts",
    "apps/web/e2e/tests/plugins/mobile-composer-actions.spec.ts",
    "apps/web/e2e/tests/chat/mobile-quick-chat-entry.spec.ts",
    "apps/web/e2e/tests/chat/toolbar-overflow.spec.ts",
    "apps/web/components/task/chat/phone-composer-tools.tsx",
    "docs/specs/ui/requirements/phone-composer-actions.md",
    "docs/specs/ui/system-design/phone-composer-actions.md",
    "apps/web/app/globals.css",
    "apps/web/components/task/chat/chat-input-toolbar-attachments.test.tsx",
    "apps/web/components/task/chat/chat-input-toolbar.test.tsx",
    "apps/web/components/task/chat/context-popover.tsx",
    "apps/web/components/task/chat/mcp-explorer/mcp-server-explorer.tsx",
    "apps/web/components/task/chat/reset-context-button.tsx",
    "apps/web/e2e/helpers/builtin-mcp-management.ts",
    "apps/web/e2e/helpers/builtin-mcp-save-feedback.ts",
    "apps/web/e2e/helpers/mcp-composer.ts",
    "apps/web/e2e/helpers/mcp-neutral-evidence.ts",
    "apps/web/e2e/helpers/mcp-pending-changes.ts",
    "apps/web/e2e/helpers/mcp-session-exclusions.ts",
    "apps/web/e2e/helpers/mcp-status-clarity.ts",
    "apps/web/e2e/helpers/session-resume-settings-recovery.ts",
    "apps/web/e2e/tests/auth/mcp-shared-secrets-helpers.ts",
    "apps/web/e2e/tests/chat/mobile-mcp-status.spec.ts",
    "apps/web/e2e/tests/chat/reset-context-confirmation-helpers.ts",
    "apps/web/e2e/tests/task/mobile-task-mcp-selection.spec.ts",
    "apps/web/components/task/chat/chat-input-body.tsx",
    "apps/web/e2e/helpers/control-sizing.ts",
    "apps/web/e2e/pages/session-page.ts",
    "apps/web/e2e/tests/task/mobile-content-confirmations.spec.ts",
    "apps/web/components/task/chat/chat-input-container.tsx",
    "apps/web/components/task/chat/implement-plan-button.tsx",
    "apps/web/components/task/chat/context-items/context-zone.tsx",
    "apps/web/components/task/chat/context-items/context-chip.tsx",
    "apps/web/components/task/chat/context-items/context-chip.test.tsx",
    "apps/web/components/task/chat/context-items/plan-item.tsx",
    "apps/web/components/task/chat/context-items/file-attachment-item.tsx",
    "apps/web/components/task/chat/context-items/image-item.tsx",
    "apps/web/e2e/tests/task/mobile-plan-toolbar-implement.spec.ts",
    "apps/web/e2e/tests/chat/implement-plan-fresh.spec.ts",
    "apps/web/e2e/tests/chat/composer-attachment-scope-helpers.ts",
    "apps/web/components/task/chat/phone-composer-context.css",
    "apps/web/components/task/chat/phone-composer-context.tsx",
    "apps/web/components/task/chat/implement-plan-button.test.tsx",
    "apps/web/e2e/tests/task/mobile-file-tree-chat-context.spec.ts"
  ],
  "scenarios": [
    {
      "id": "initial",
      "ac": [
        "AC-UI-PHONE-COMPOSER-001.1",
        "AC-UI-PHONE-COMPOSER-001.4"
      ],
      "owner": "02-composer",
      "setup": "Seed task and Quick Chat at 320, 360 and 390px",
      "action": "Measure before tapping. Attach a file and send. Repeat with a long model and enlarged type",
      "expected": "All targets contained, no strip scroll, one attachment sent once",
      "check": "mobile-model-selector and mobile-composer-attachment-scope bounds and submission",
      "surfaces": [
        "phone"
      ]
    },
    {
      "id": "model",
      "ac": [
        "AC-UI-PHONE-COMPOSER-001.2",
        "AC-UI-PHONE-COMPOSER-001.5"
      ],
      "owner": "02-composer",
      "setup": "Open a draft at 390x420 with a mode mismatch",
      "action": "Switch models, inspect reasoning and mode, retry failure and switch sessions",
      "expected": "Correct provider and mode, draft, focus and transcript retained, no stale write",
      "check": "mobile-session-mode-mismatch and mobile-session-configuration-feedback",
      "surfaces": [
        "phone"
      ]
    },
    {
      "id": "tools",
      "ac": [
        "AC-UI-PHONE-COMPOSER-001.3",
        "AC-UI-PHONE-COMPOSER-001.4",
        "AC-UI-PHONE-COMPOSER-001.5"
      ],
      "owner": "02-composer",
      "setup": "Open More with context and plan actions eligible",
      "action": "Check named actions, cancel reset, then activate a plugin and submit while monitoring busy state",
      "expected": "Reset stays uncommitted, focus returns, plugin inserts once, Send or Stop remains reachable",
      "check": "mobile-reset-context-confirmation and mobile-composer-actions",
      "surfaces": [
        "phone"
      ]
    },
    {
      "id": "chips",
      "ac": [
        "AC-UI-PHONE-COMPOSER-001.6"
      ],
      "owner": "02-composer",
      "setup": "Seed a long pinned file, image and unsent draft at 320, 360 and 390px. Repeat in Quick Chat.",
      "action": "Preview, unpin, retry a failed upload and remove each item. Repeat at 200% text and 768px.",
      "expected": "28px chip face, 44px row plus divider at standard scale. Distinct targets affect only their item. Draft survives and the empty row disappears.",
      "check": "Extend mobile-composer-attachment-scope. Capture chip bounds, painted height and edge taps before scrolling. Check desktop hover and tablet drawer.",
      "surfaces": [
        "phone",
        "tablet",
        "desktop"
      ]
    },
    {
      "id": "plan-actions",
      "ac": [
        "AC-UI-PHONE-COMPOSER-001.7"
      ],
      "owner": "02-composer",
      "setup": "Seed an idle task with a plan and open the chat composer at the same phone widths. Include another file.",
      "action": "Open and cancel the caret. Run current and fresh actions on separate tasks. Repeat without Plan context, with enlarged text, a pending upload and a busy agent.",
      "expected": "No isolated action row or overlap. Exactly one intended session starts work. Removing context and sending feedback never implement. Busy and upload gates hold in More too.",
      "check": "Extend mobile-plan-toolbar-implement in Chat view. Compare vertical centers and editor bounds, inspect target session and persisted marker after reload. Repeat desktop implement-plan-fresh and inspect tablet controls.",
      "surfaces": [
        "phone",
        "tablet",
        "desktop"
      ]
    }
  ]
}
```

## Verification

Record screenshots and bounds for all five scenarios. Compare UI-03 against the original phone captures. Check the editor at 390 by 420px with the keyboard open.
Check the model trigger and visible edges before any locator action can
auto-scroll them. Update old inline mode and reset locators to follow
their new entry points. Compare 767px and 768px fine pointers. Check
Quick Chat without model options and desktop toolbar overflow separately.

```bash
cd apps/web
pnpm exec vitest run components/task/chat/context-items/context-chip.test.tsx components/task/chat/chat-input-toolbar.test.tsx
pnpm run typecheck
pnpm e2e:run --host --shards 1 --project mobile-chrome tests/task/mobile-plan-toolbar-implement.spec.ts
pnpm e2e:run --host --shards 1 --project mobile-chrome tests/chat/mobile-model-selector.spec.ts tests/chat/mobile-session-configuration-feedback.spec.ts tests/task/mobile-session-mode-mismatch.spec.ts tests/chat/mobile-reset-context-confirmation.spec.ts tests/chat/mobile-composer-attachment-scope.spec.ts tests/plugins/mobile-composer-actions.spec.ts tests/chat/mobile-quick-chat-entry.spec.ts
pnpm e2e:run --host --shards 1 --project chromium tests/chat/toolbar-overflow.spec.ts tests/chat/implement-plan-fresh.spec.ts
```

## Files likely touched

See scenario inputs, particularly chat-input-toolbar-mobile.tsx,
model-config-selector.tsx and mode-selector.tsx. Include all supported
locale files for any new labels and record those paths in inputs.

## Dependencies

The phone composer uses existing native targets. It can start independently and finishes after 01-phone-actions to verify shared styling.

## Risks

Adjacent hit areas can accidentally launch implementation. Verify taps on both
sides of each boundary with a draft and confirm the session stays unchanged.

A mode subview can obscure a permission mismatch or lose focus. Exercise
requested and effective values and confirm dismissal before sending.
Do not remount the draft, plugin slot or editor to change presentation.

## Parallelism

Sequential.

## Inputs

Use the linked design and the existing model, attachment and plugin tests.

## Results

```json
[
  {
    "id": "initial",
    "attempt": 1,
    "revision": "5d5d9dd752ca8ab07897aee44d6ac50215288cc9",
    "digest": "76e9d481a1679d472904c71b3d5c038937d8b6417f38689d86ce907c2b01ba7a",
    "observed": "The scrolling toolbar lacked More.",
    "evidence": [
      "~/.cache/kdev-control/runs/mobile-action-density/mob-red2.log"
    ],
    "verdict": "fail"
  },
  {
    "id": "initial",
    "attempt": 2,
    "revision": "5d5d9dd752ca8ab07897aee44d6ac50215288cc9",
    "digest": "76e9d481a1679d472904c71b3d5c038937d8b6417f38689d86ce907c2b01ba7a",
    "resolution": "The visible model and More replace hidden scrolling.",
    "observed": "At a 20px root font the extra toolbar row overlapped the editor.",
    "evidence": [
      "~/.cache/kdev-control/runs/mobile-action-density/overlap.png"
    ],
    "verdict": "fail"
  },
  {
    "id": "initial",
    "attempt": 3,
    "revision": "5d5d9dd752ca8ab07897aee44d6ac50215288cc9",
    "digest": "76e9d481a1679d472904c71b3d5c038937d8b6417f38689d86ce907c2b01ba7a",
    "resolution": "Reserve space for the actual toolbar height and a minimum typing area. Verified 60px for the editor.",
    "observed": "At 320px the 278px row contains three 44px icons and a 134px model trigger. Attachment retry and submission succeeded.",
    "evidence": [
      "~/.cache/kdev-control/runs/mobile-action-density/mob-run3.log",
      "~/.cache/kdev-control/runs/mobile-action-density/cap4.log",
      "~/.cache/kdev-control/runs/mobile-action-density/mob-run2.log",
      "~/.cache/kdev-control/runs/mobile-action-density/finalmob.log",
      "~/.cache/kdev-control/runs/mobile-action-density/after-density-large-model.png"
    ],
    "verdict": "pass",
    "review": {
      "phone": {
        "capture": "~/.cache/kdev-control/runs/mobile-action-density/after-density-composer320.png",
        "simplicity_verdict": "pass",
        "simplicity": "The visible model and More replace hidden scrolling.",
        "visual_verdict": "pass",
        "visual": "The model label fits alongside Attach and Send."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/mobile-action-density/mob-run3.log": "a336e6dac2f0b89a2758fd3e5cf5f150985e12c016539ec73da25c1765515db9",
      "~/.cache/kdev-control/runs/mobile-action-density/cap4.log": "1159e82de1b19e9db81b13704230c5092da62f8837ddb416279c50289725bf6c",
      "~/.cache/kdev-control/runs/mobile-action-density/mob-run2.log": "f98c901465e576c9c44e5d9a63d9ebed14ed4a1abd8b3b8f51dc53fb1b0ddb6a",
      "~/.cache/kdev-control/runs/mobile-action-density/finalmob.log": "beb02a98aeec617cc378202db88d7960e412507eef85e9df5d66e3529b2d089f",
      "~/.cache/kdev-control/runs/mobile-action-density/after-density-large-model.png": "39f4c089ce581b834ddec6e7d56d881ee4f68861c88b55a19b3623b41fad02a6",
      "~/.cache/kdev-control/runs/mobile-action-density/after-density-composer320.png": "b8468f94b0ca0788fd7af3f84fc48fa28a67a6b245dfe02d850d736acdad497a"
    }
  },
  {
    "id": "model",
    "attempt": 1,
    "revision": "5d5d9dd752ca8ab07897aee44d6ac50215288cc9",
    "digest": "76e9d481a1679d472904c71b3d5c038937d8b6417f38689d86ce907c2b01ba7a",
    "observed": "Model changes, mode mismatch, touch selection and reading position passed including a 390 by 420 viewport.",
    "evidence": [
      "~/.cache/kdev-control/runs/mobile-action-density/mob-run2.log",
      "~/.cache/kdev-control/runs/mobile-action-density/mob-run3.log",
      "~/.cache/kdev-control/runs/mobile-action-density/desk3.log"
    ],
    "verdict": "pass",
    "review": {
      "phone": {
        "capture": "~/.cache/kdev-control/runs/mobile-action-density/after-density-model.png",
        "simplicity_verdict": "pass",
        "simplicity": "The mode expands within model settings.",
        "visual_verdict": "pass",
        "visual": "Mode, selected model and effort are distinct."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/mobile-action-density/mob-run2.log": "f98c901465e576c9c44e5d9a63d9ebed14ed4a1abd8b3b8f51dc53fb1b0ddb6a",
      "~/.cache/kdev-control/runs/mobile-action-density/mob-run3.log": "a336e6dac2f0b89a2758fd3e5cf5f150985e12c016539ec73da25c1765515db9",
      "~/.cache/kdev-control/runs/mobile-action-density/desk3.log": "73f2afd3c56edf071bfc2aa75f65b684ba27600aa5bb8e07385e513ae719e885",
      "~/.cache/kdev-control/runs/mobile-action-density/after-density-model.png": "725267bb880720a31c40334377785e1c4e2ba66cd82603fc535b7d340e969335"
    }
  },
  {
    "id": "tools",
    "attempt": 1,
    "revision": "5d5d9dd752ca8ab07897aee44d6ac50215288cc9",
    "digest": "76e9d481a1679d472904c71b3d5c038937d8b6417f38689d86ce907c2b01ba7a",
    "observed": "The reset fixture expected an inline command.",
    "evidence": [
      "~/.cache/kdev-control/runs/mobile-action-density/mob-run2.log"
    ],
    "verdict": "fail"
  },
  {
    "id": "tools",
    "attempt": 2,
    "revision": "5d5d9dd752ca8ab07897aee44d6ac50215288cc9",
    "digest": "76e9d481a1679d472904c71b3d5c038937d8b6417f38689d86ce907c2b01ba7a",
    "resolution": "Open More before invoking Reset and check focus on return.",
    "observed": "Verified reset cancellation and confirmation, MCP customization, plugin insertion, sending and busy controls.",
    "evidence": [
      "~/.cache/kdev-control/runs/mobile-action-density/mob-run3.log",
      "~/.cache/kdev-control/runs/mobile-action-density/mob-run2.log",
      "~/.cache/kdev-control/runs/mobile-action-density/unit6",
      "~/.cache/kdev-control/runs/mobile-action-density/finalmob.log"
    ],
    "verdict": "pass",
    "review": {
      "phone": {
        "capture": "~/.cache/kdev-control/runs/mobile-action-density/after-density-tools.png",
        "simplicity_verdict": "pass",
        "simplicity": "The sheet names the secondary actions.",
        "visual_verdict": "pass",
        "visual": "The reset command is separate from other actions."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/mobile-action-density/mob-run3.log": "a336e6dac2f0b89a2758fd3e5cf5f150985e12c016539ec73da25c1765515db9",
      "~/.cache/kdev-control/runs/mobile-action-density/mob-run2.log": "f98c901465e576c9c44e5d9a63d9ebed14ed4a1abd8b3b8f51dc53fb1b0ddb6a",
      "~/.cache/kdev-control/runs/mobile-action-density/unit6": "3b0eb64178d78223289e6247fe187c2a1e7fa2de9e624488c6612e1884c8a146",
      "~/.cache/kdev-control/runs/mobile-action-density/finalmob.log": "beb02a98aeec617cc378202db88d7960e412507eef85e9df5d66e3529b2d089f",
      "~/.cache/kdev-control/runs/mobile-action-density/after-density-tools.png": "43363ebd598e39672d496c2809df869bcd0e5d2265d22a66bd176bd03cc99e74"
    }
  },
  {
    "id": "initial",
    "attempt": 4,
    "revision": "a5cafd11b7a826c6df6bbc563fffd791bafa129a",
    "digest": "67bcec4cf5d323b2249dd65984d0a31bf958c70c7975fef3567886001f8c94f2",
    "verdict": "pass",
    "resolution": "Preserve the compact trigger and enlarge the context indicator target.",
    "observed": "Verified a single row through 767px and the context control at 44px or larger.",
    "evidence": [
      "~/.cache/kdev-control/runs/mobile-action-density/review-mfextra.log",
      "~/.cache/kdev-control/runs/mobile-action-density/review-mfrerun.log",
      "~/.cache/kdev-control/runs/mobile-action-density/review-mfcap.log"
    ],
    "review": {
      "phone": {
        "capture": "~/.cache/kdev-control/runs/mobile-action-density/review-after-density-composer320.png",
        "simplicity_verdict": "pass",
        "simplicity": "The visible model and More replace hidden scrolling.",
        "visual_verdict": "pass",
        "visual": "The model label fits alongside Attach and Send."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/mobile-action-density/review-mfextra.log": "71b670b2d3b6626864755aead38299ae856b073f11fc2585b625ac4ad96ada18",
      "~/.cache/kdev-control/runs/mobile-action-density/review-mfrerun.log": "7aefea59fb55f1679f360793fc941708852993d80d26035ea2ee85a1be6c9a73",
      "~/.cache/kdev-control/runs/mobile-action-density/review-mfcap.log": "49e428d54b3f6bfe3c97704985cb83dd5578a4da1805cec45938a9e7d0e4aab8",
      "~/.cache/kdev-control/runs/mobile-action-density/review-after-density-composer320.png": "b8468f94b0ca0788fd7af3f84fc48fa28a67a6b245dfe02d850d736acdad497a"
    }
  },
  {
    "id": "model",
    "attempt": 2,
    "revision": "a5cafd11b7a826c6df6bbc563fffd791bafa129a",
    "digest": "67bcec4cf5d323b2249dd65984d0a31bf958c70c7975fef3567886001f8c94f2",
    "verdict": "pass",
    "resolution": "Retain mode request identity when the sheet closes.",
    "observed": "The newer mode feedback survived a delayed failure after reopening.",
    "evidence": [
      "~/.cache/kdev-control/runs/mobile-action-density/review-mfextra.log"
    ],
    "review": {
      "phone": {
        "capture": "~/.cache/kdev-control/runs/mobile-action-density/review-after-density-model.png",
        "simplicity_verdict": "pass",
        "simplicity": "The mode expands within model settings.",
        "visual_verdict": "pass",
        "visual": "Mode, selected model and effort are distinct."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/mobile-action-density/review-mfextra.log": "71b670b2d3b6626864755aead38299ae856b073f11fc2585b625ac4ad96ada18",
      "~/.cache/kdev-control/runs/mobile-action-density/review-after-density-model.png": "725267bb880720a31c40334377785e1c4e2ba66cd82603fc535b7d340e969335"
    }
  },
  {
    "id": "tools",
    "attempt": 3,
    "revision": "a5cafd11b7a826c6df6bbc563fffd791bafa129a",
    "digest": "67bcec4cf5d323b2249dd65984d0a31bf958c70c7975fef3567886001f8c94f2",
    "verdict": "pass",
    "resolution": "Keep reset state above the sheet contents and support mouse input at narrow widths.",
    "observed": "Reset stayed disabled while pending and narrow desktop MCP interactions passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/mobile-action-density/review-mfrerun.log",
      "~/.cache/kdev-control/runs/mobile-action-density/review-mfdesk.log",
      "~/.cache/kdev-control/runs/mobile-action-density/review-mfunit2"
    ],
    "review": {
      "phone": {
        "capture": "~/.cache/kdev-control/runs/mobile-action-density/review-after-density-tools.png",
        "simplicity_verdict": "pass",
        "simplicity": "The sheet names the secondary actions.",
        "visual_verdict": "pass",
        "visual": "The reset command is separate from other actions."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/mobile-action-density/review-mfrerun.log": "7aefea59fb55f1679f360793fc941708852993d80d26035ea2ee85a1be6c9a73",
      "~/.cache/kdev-control/runs/mobile-action-density/review-mfdesk.log": "ce7a29a40a3a838d54319c578e3908eeda464b5a5505e0fa9a56e6828ce960f1",
      "~/.cache/kdev-control/runs/mobile-action-density/review-mfunit2": "8288e5b4b2676cbeabe9ac8a7a060e53593d1aba600c149189c7e3e5d530308c",
      "~/.cache/kdev-control/runs/mobile-action-density/review-after-density-tools.png": "43363ebd598e39672d496c2809df869bcd0e5d2265d22a66bd176bd03cc99e74"
    }
  },
  {
    "id": "chips",
    "attempt": 1,
    "revision": "8894ed18939a during regression testing",
    "digest": "3894871833c88bbae529d6a08ad62812b908387b449e3b946aa974c1c3abf7a4",
    "verdict": "fail",
    "observed": "The image occupied a 66px row.",
    "evidence": [
      "~/.cache/kdev-control/runs/mobile-action-density/cptestred",
      "~/.cache/kdev-control/runs/mobile-action-density/cpredchip.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/mobile-action-density/cptestred": "c2abf2df8e3e0b60f436cea269a2715c1f4013fe52898ec596bdb30b581e2876",
      "~/.cache/kdev-control/runs/mobile-action-density/cpredchip.png": "b0cc673a4cf759b587d2a4762190d7e53384f566fac71948afc78bcdfafe2d81"
    }
  },
  {
    "id": "plan-actions",
    "attempt": 1,
    "revision": "8894ed18939a during regression testing",
    "digest": "3894871833c88bbae529d6a08ad62812b908387b449e3b946aa974c1c3abf7a4",
    "verdict": "fail",
    "observed": "Implement was 103px below the Plan label.",
    "evidence": [
      "~/.cache/kdev-control/runs/mobile-action-density/cptestred",
      "~/.cache/kdev-control/runs/mobile-action-density/cpredplan.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/mobile-action-density/cptestred": "c2abf2df8e3e0b60f436cea269a2715c1f4013fe52898ec596bdb30b581e2876",
      "~/.cache/kdev-control/runs/mobile-action-density/cpredplan.png": "670d10ba7db8f2daa52c1d87c0e863b068412a6d0a9a17ffd3d2a341e720b7f1"
    }
  },
  {
    "id": "plan-actions",
    "attempt": 2,
    "revision": "8894ed18939a during regression testing",
    "digest": "3894871833c88bbae529d6a08ad62812b908387b449e3b946aa974c1c3abf7a4",
    "verdict": "fail",
    "observed": "Tapping inside the primary action near the caret opened the menu.",
    "evidence": [
      "~/.cache/kdev-control/runs/mobile-action-density/cptestcurrent",
      "~/.cache/kdev-control/runs/mobile-action-density/cptestdebug"
    ],
    "resolution": "Moved the action beside Plan and tested the boundary between the two targets.",
    "sha256": {
      "~/.cache/kdev-control/runs/mobile-action-density/cptestcurrent": "4bc456a760e9bd84adb9d6ee0539fca6501e4970a63a3e5a88e4a5655b5044ab",
      "~/.cache/kdev-control/runs/mobile-action-density/cptestdebug": "05b96eb42bd20a5e14ea3c10ddf130ac5435d4a299e60e17551b4be312b634b4"
    }
  },
  {
    "id": "initial",
    "attempt": 5,
    "revision": "8894ed18939a with phone composer changes",
    "digest": "3894871833c88bbae529d6a08ad62812b908387b449e3b946aa974c1c3abf7a4",
    "verdict": "pass",
    "observed": "Attachment retry and submission succeeded. The Quick Chat draft survived removal.",
    "evidence": [
      "~/.cache/kdev-control/runs/mobile-action-density/cpmoblog",
      "~/.cache/kdev-control/runs/mobile-action-density/cpunitlog",
      "~/.cache/kdev-control/runs/mobile-action-density/cpprobelog"
    ],
    "resolution": "Check the toolbar with a long attachment.",
    "review": {
      "phone": {
        "capture": "~/.cache/kdev-control/runs/mobile-action-density/cpquick.png",
        "simplicity_verdict": "pass",
        "simplicity": "Attach and Send remain directly available.",
        "visual_verdict": "pass",
        "visual": "The long name ends before the remove control."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/mobile-action-density/cpmoblog": "7a35b4e969107602cd01c67e5969cd36f2b1f856a05b223171fea06fdef11f70",
      "~/.cache/kdev-control/runs/mobile-action-density/cpunitlog": "275f98249b45bc3820493038e6e2442f77825f1e6655e10829b2a3eacb1c950f",
      "~/.cache/kdev-control/runs/mobile-action-density/cpprobelog": "50e0b918520108e4ec7855bfee4ae91f507f3cc27afd306852c38769d7b7b8cd",
      "~/.cache/kdev-control/runs/mobile-action-density/cpquick.png": "a016c5efcdd0c0ea2fd829ed89599e61f5458f56079c32b4652fc9a9efae1f29"
    }
  },
  {
    "id": "model",
    "attempt": 3,
    "revision": "8894ed18939a with phone composer changes",
    "digest": "3894871833c88bbae529d6a08ad62812b908387b449e3b946aa974c1c3abf7a4",
    "verdict": "pass",
    "observed": "Model selection and session feedback passed with the updated composer.",
    "evidence": [
      "~/.cache/kdev-control/runs/mobile-action-density/cpmoblog",
      "~/.cache/kdev-control/runs/mobile-action-density/cpunitlog"
    ],
    "resolution": "Recheck settings and session mode changes.",
    "review": {
      "phone": {
        "capture": "~/.cache/kdev-control/runs/mobile-action-density/cpmodel.png",
        "simplicity_verdict": "pass",
        "simplicity": "Mode and effort stay within model settings.",
        "visual_verdict": "pass",
        "visual": "The selected model has a distinct outline and checkmark."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/mobile-action-density/cpmoblog": "7a35b4e969107602cd01c67e5969cd36f2b1f856a05b223171fea06fdef11f70",
      "~/.cache/kdev-control/runs/mobile-action-density/cpunitlog": "275f98249b45bc3820493038e6e2442f77825f1e6655e10829b2a3eacb1c950f",
      "~/.cache/kdev-control/runs/mobile-action-density/cpmodel.png": "d2816195a96ba7f75fdf23e38b929dcf47506dff5aba684aa9340ec448f63196"
    }
  },
  {
    "id": "tools",
    "attempt": 4,
    "revision": "8894ed18939a with phone composer changes",
    "digest": "3894871833c88bbae529d6a08ad62812b908387b449e3b946aa974c1c3abf7a4",
    "verdict": "pass",
    "observed": "Verified reset confirmation and plugin actions.",
    "evidence": [
      "~/.cache/kdev-control/runs/mobile-action-density/cpmoblog",
      "~/.cache/kdev-control/runs/mobile-action-density/cpunitlog"
    ],
    "resolution": "Recheck secondary commands alongside the implementation fallback.",
    "review": {
      "phone": {
        "capture": "~/.cache/kdev-control/runs/mobile-action-density/cpmore.png",
        "simplicity_verdict": "pass",
        "simplicity": "Actions have visible names.",
        "visual_verdict": "pass",
        "visual": "The sheet separates each command into a row."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/mobile-action-density/cpmoblog": "7a35b4e969107602cd01c67e5969cd36f2b1f856a05b223171fea06fdef11f70",
      "~/.cache/kdev-control/runs/mobile-action-density/cpunitlog": "275f98249b45bc3820493038e6e2442f77825f1e6655e10829b2a3eacb1c950f",
      "~/.cache/kdev-control/runs/mobile-action-density/cpmore.png": "0dd38d031395c1b80fcfe678fa44340d7f86cfbaf785784acba0349d5ae9acac"
    }
  },
  {
    "id": "chips",
    "attempt": 2,
    "revision": "8894ed18939a with phone composer changes",
    "digest": "3894871833c88bbae529d6a08ad62812b908387b449e3b946aa974c1c3abf7a4",
    "verdict": "pass",
    "observed": "The row measured 44px. Checked preview, unpin, removal and draft retention, plus image retry.",
    "evidence": [
      "~/.cache/kdev-control/runs/mobile-action-density/cpmoblog",
      "~/.cache/kdev-control/runs/mobile-action-density/cpunitlog",
      "~/.cache/kdev-control/runs/mobile-action-density/cpdesklog",
      "~/.cache/kdev-control/runs/mobile-action-density/cpprobelog",
      "~/.cache/kdev-control/runs/mobile-action-density/cpdeskprobelog",
      "~/.cache/kdev-control/runs/mobile-action-density/cpfile360.png",
      "~/.cache/kdev-control/runs/mobile-action-density/cpfile390.png",
      "~/.cache/kdev-control/runs/mobile-action-density/cplargechip.png"
    ],
    "resolution": "Inset the painted chip by 8px above and below each target.",
    "review": {
      "phone": {
        "capture": "~/.cache/kdev-control/runs/mobile-action-density/cpfile320.png",
        "simplicity_verdict": "pass",
        "simplicity": "Preview, unpin and remove have separate targets.",
        "visual_verdict": "pass",
        "visual": "The single line leaves room for the draft."
      },
      "tablet": {
        "capture": "~/.cache/kdev-control/runs/mobile-action-density/cptabletchip.png",
        "simplicity_verdict": "pass",
        "simplicity": "Touch opens the file preview.",
        "visual_verdict": "pass",
        "visual": "The drawer keeps the file name readable."
      },
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/mobile-action-density/cpdesktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Hover reveals file details.",
        "visual_verdict": "pass",
        "visual": "The compact desktop chip remains above the draft."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/mobile-action-density/cpmoblog": "7a35b4e969107602cd01c67e5969cd36f2b1f856a05b223171fea06fdef11f70",
      "~/.cache/kdev-control/runs/mobile-action-density/cpunitlog": "275f98249b45bc3820493038e6e2442f77825f1e6655e10829b2a3eacb1c950f",
      "~/.cache/kdev-control/runs/mobile-action-density/cpdesklog": "9c74c3fd5b27cbd8c05e8b9e734ffb6095831e0bd4e66200736ac41ae89276b7",
      "~/.cache/kdev-control/runs/mobile-action-density/cpprobelog": "50e0b918520108e4ec7855bfee4ae91f507f3cc27afd306852c38769d7b7b8cd",
      "~/.cache/kdev-control/runs/mobile-action-density/cpdeskprobelog": "fb4cea42cc00c33e983543171c12d9389fcc01ac3867f291033cf8a1ea052e7e",
      "~/.cache/kdev-control/runs/mobile-action-density/cpfile360.png": "31e532de1747adf2d8e416c8cc7f67c154914b09353ed613088df5b34081646d",
      "~/.cache/kdev-control/runs/mobile-action-density/cpfile390.png": "b08bd4f4e3af597058635c54a4179d3fd28e7d3458305febb0a854366d97540a",
      "~/.cache/kdev-control/runs/mobile-action-density/cplargechip.png": "42faaebb63bd1b3927b1b7a81d51a8c3529cb46c11473060907c27e40c88a3d1",
      "~/.cache/kdev-control/runs/mobile-action-density/cpfile320.png": "cab3d2226bc2888d8e2653b12cdc3cab0dfb631cf9a881adf2b5d21f15e3dec6",
      "~/.cache/kdev-control/runs/mobile-action-density/cptabletchip.png": "20b7d2f8482633db63f10d563f3b0df592888adb3e2ffd21ea2928d2a72c5d52",
      "~/.cache/kdev-control/runs/mobile-action-density/cpdesktop.png": "ca4c60857e55d7727f8407587052bd79cdaacd2f2d5bdab95a0221e71ca63e02"
    }
  },
  {
    "id": "plan-actions",
    "attempt": 3,
    "revision": "8894ed18939a with phone composer changes",
    "digest": "3894871833c88bbae529d6a08ad62812b908387b449e3b946aa974c1c3abf7a4",
    "verdict": "pass",
    "observed": "Plan and Implement shared a 44px line at 320, 360 and 390px. Verified the persisted session for both paths and upload gating.",
    "evidence": [
      "~/.cache/kdev-control/runs/mobile-action-density/cpmoblog",
      "~/.cache/kdev-control/runs/mobile-action-density/cpunitlog",
      "~/.cache/kdev-control/runs/mobile-action-density/cpdesklog",
      "~/.cache/kdev-control/runs/mobile-action-density/cpprobelog",
      "~/.cache/kdev-control/runs/mobile-action-density/cpdeskprobelog",
      "~/.cache/kdev-control/runs/mobile-action-density/cptestthree",
      "~/.cache/kdev-control/runs/mobile-action-density/cptablet900.png",
      "~/.cache/kdev-control/runs/mobile-action-density/cpplan.png"
    ],
    "resolution": "Separate the targets by 8px and use More when space runs out or Plan is removed.",
    "review": {
      "phone": {
        "capture": "~/.cache/kdev-control/runs/mobile-action-density/cpdarkplan.png",
        "simplicity_verdict": "pass",
        "simplicity": "The primary command sits beside its context.",
        "visual_verdict": "pass",
        "visual": "The caret has its own divider and the editor sits above one toolbar."
      },
      "tablet": {
        "capture": "~/.cache/kdev-control/runs/mobile-action-density/cptablet768.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing split action remains accessible.",
        "visual_verdict": "pass",
        "visual": "Tablet controls retain their original arrangement."
      },
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/mobile-action-density/cpdesktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The desktop toolbar retains both paths.",
        "visual_verdict": "pass",
        "visual": "The split action remains beside the other controls."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/mobile-action-density/cpmoblog": "7a35b4e969107602cd01c67e5969cd36f2b1f856a05b223171fea06fdef11f70",
      "~/.cache/kdev-control/runs/mobile-action-density/cpunitlog": "275f98249b45bc3820493038e6e2442f77825f1e6655e10829b2a3eacb1c950f",
      "~/.cache/kdev-control/runs/mobile-action-density/cpdesklog": "9c74c3fd5b27cbd8c05e8b9e734ffb6095831e0bd4e66200736ac41ae89276b7",
      "~/.cache/kdev-control/runs/mobile-action-density/cpprobelog": "50e0b918520108e4ec7855bfee4ae91f507f3cc27afd306852c38769d7b7b8cd",
      "~/.cache/kdev-control/runs/mobile-action-density/cpdeskprobelog": "fb4cea42cc00c33e983543171c12d9389fcc01ac3867f291033cf8a1ea052e7e",
      "~/.cache/kdev-control/runs/mobile-action-density/cptestthree": "b9d71aa52946200973b236c97382a2721bac1abf7d727fa861b6e7696abd1fca",
      "~/.cache/kdev-control/runs/mobile-action-density/cptablet900.png": "310d1212f637eac040b6cbeadd984bbca80667ae3939b08d714004c3a5aecc6a",
      "~/.cache/kdev-control/runs/mobile-action-density/cpplan.png": "363749a08433c972acd55a4c653612a4b9f4c3738490b4858749b3d6b8d88417",
      "~/.cache/kdev-control/runs/mobile-action-density/cpdarkplan.png": "5f1095f2f0f2bc27b0b6603ad96320d033bc7989a161db04541272ae4650a5f0",
      "~/.cache/kdev-control/runs/mobile-action-density/cptablet768.png": "00a7345dee6379c59963c264dbb726737b9cba5db7c469ab86e1e7e3be8064c2",
      "~/.cache/kdev-control/runs/mobile-action-density/cpdesktop.png": "ca4c60857e55d7727f8407587052bd79cdaacd2f2d5bdab95a0221e71ca63e02"
    }
  }
]
```
