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
system_design:
  - ../../specs/ui/system-design/phone-composer-actions.md
---

# Task 02: Discoverable phone composer actions

## Summary

Keep model, attachment, secondary actions and submission reachable without
horizontal scrolling. Reuse the model settings sheet and session state.

## In scope

Standard phone task and Quick Chat toolbars, localized labels, picker
handoff, accessibility and existing Playwright journeys.

## Out of scope

Reduced variants, tablet and desktop redesign, backend or permission changes.

## Acceptance

- The default row fits at 320px with a readable model name.
- Model and More open the corresponding controls and preserve drafts.
- Busy, plugin and plan actions remain reachable with no horizontal scrolling.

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
    "apps/web/e2e/tests/task/mobile-content-confirmations.spec.ts"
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
    }
  ]
}
```

## Verification

Record screenshots and bounds for initial, model and tools above.
Check the model trigger and visible edges before any locator action can
auto-scroll them. Update old inline mode and reset locators to follow
their new entry points. Compare 767px and 768px fine pointers. Check
Quick Chat without model options and desktop toolbar overflow separately.

```bash
cd apps/web
pnpm e2e:run --host --shards 1 --project mobile-chrome tests/chat/mobile-model-selector.spec.ts tests/chat/mobile-session-configuration-feedback.spec.ts tests/task/mobile-session-mode-mismatch.spec.ts tests/chat/mobile-reset-context-confirmation.spec.ts tests/chat/mobile-composer-attachment-scope.spec.ts tests/plugins/mobile-composer-actions.spec.ts tests/chat/mobile-quick-chat-entry.spec.ts
pnpm e2e:run --host --shards 1 --project chromium tests/chat/toolbar-overflow.spec.ts
```

## Files likely touched

See scenario inputs, particularly chat-input-toolbar-mobile.tsx,
model-config-selector.tsx and mode-selector.tsx. Include all supported
locale files for any new labels and record those paths in inputs.

## Dependencies

The phone composer uses existing native targets. It can start independently and finishes after 01-phone-actions to verify shared styling.

## Risks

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
  }
]
```
