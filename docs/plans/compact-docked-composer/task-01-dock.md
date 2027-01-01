---
id: "01-dock"
specification_version: 1
title: "Bound the docked composer"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
acceptance_criteria:
  - AC-UI-MOBILE-TASK-LAYOUT-001.5
requirements:
  - REQ-UI-MOBILE-TASK-LAYOUT-001
system_design:
  - ../../specs/ui/system-design/mobile-task-layout.md
---

# Task 01: Bound the docked composer

## Summary

Remove the forced maximum height and replace the docked zero flex basis with a shrinkable default. Reuse the default from useResizableInput. Keep the focused answer visible when the question region shrinks.

## In scope

Phone task Chat sizing and regression coverage for question and ordinary drafts.

## Out of scope

Other composers, persistence and message handling.

## Acceptance

AC-UI-MOBILE-TASK-LAYOUT-001.5 requires a compact empty input, usable question controls and draft recovery.

## ASCII UI preview

UI-01. Phone task Chat with a pending question and open keyboard (AC-UI-MOBILE-TASK-LAYOUT-001.5). The question scrolls above the fixed controls. Spacing is illustrative.

```text
Before                     After
[Question clipped]         [Question and options]
[Status / navigation]      [                   ]
[Queue instructions ]      [Custom answer  Send]
[                   ]      [Status / navigation]
[                   ]      [Queue instructions ]
[Attach Model More Stop]   [Attach Model More Stop]
[Keyboard           ]      [Keyboard           ]
```

Desktop retains its resizable editor. In ordinary phone chat the transcript receives the extra space and Send remains available for a draft.

See the [full preview](plan.md#ascii-ui-preview).

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/task/chat/chat-input-area-docked-layout.ts",
    "apps/web/components/task/chat/chat-input-area-docked-layout.test.ts",
    "apps/web/components/task/chat/chat-input-body-classes.ts",
    "apps/web/components/task/chat/chat-input-body-classes.test.ts",
    "apps/web/components/task/chat/clarification-overlay-parts.tsx",
    "apps/web/components/task/chat/clarification-panel-section.tsx",
    "apps/web/components/task/task-chat-panel.tsx",
    "apps/web/hooks/use-resizable-clarification-overlay.ts",
    "apps/web/hooks/use-resizable-input.ts",
    "apps/web/e2e/tests/chat/mobile-clarification.spec.ts",
    "apps/web/e2e/tests/chat/mobile-copilot-interrupted-tool-notice.spec.ts",
    "apps/web/e2e/tests/task/claude-monitor-lifecycle.helpers.ts",
    "apps/web/e2e/tests/chat/mobile-composer-focus-after-send.spec.ts"
  ],
  "scenarios": [
    {
      "id": "question",
      "ac": [
        "AC-UI-MOBILE-TASK-LAYOUT-001.5"
      ],
      "owner": "01-dock",
      "setup": "320x640 to 432x848 phones with a pending question and 60 messages",
      "action": "Focus the answer, simulate keyboard heights leaving 330, 350, 415 and 470px visible, dismiss, reopen and submit",
      "expected": "Answer and Send are unobstructed. Empty queue shell stays at its default height within 2px and the question gains space.",
      "check": "mobile-chrome apps/web/e2e/tests/chat/mobile-clarification.spec.ts bounding boxes, focus, draft and screenshots",
      "surfaces": [
        "phone"
      ]
    },
    {
      "id": "draft",
      "ac": [
        "AC-UI-MOBILE-TASK-LAYOUT-001.5"
      ],
      "owner": "01-dock",
      "setup": "390x844 phone in ordinary task Chat",
      "action": "Focus a short draft, open and pan keyboard, type several lines, dismiss and reopen",
      "expected": "Short input stays compact, caret and Send remain visible while editing, draft survives and usual size returns on dismissal.",
      "check": "mobile-chrome apps/web/e2e/tests/chat/mobile-composer-focus-after-send.spec.ts bounding boxes, focus, draft and screenshots",
      "surfaces": [
        "phone"
      ]
    }
  ]
}
```

## Verification

Run the ceiling regression before and after the edit. For both .5 scenarios record viewport bounds and screenshots after settling. Check that the answer and toolbar receive taps. Run the browser batch once on stable inputs. Leave broad suites to CI.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps && pnpm --filter @kandev/web exec vitest run components/task/chat/chat-input-area-docked-layout.test.ts components/task/chat/chat-input-body-classes.test.ts components/task/chat/clarification-custom-input.test.tsx components/task/chat/clarification-panel-section.test.tsx)
CAPTURE_PR_ASSETS=1 GOMAXPROCS=2 scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --reuse-build --shards 1 --project mobile-chrome tests/chat/mobile-clarification.spec.ts tests/chat/mobile-composer-focus-after-send.spec.ts
python3 scripts/verification_format.py apps/web/components/task/chat/chat-input-area-docked-layout.ts apps/web/components/task/chat/chat-input-area-docked-layout.test.ts apps/web/components/task/chat/chat-input-body-classes.ts apps/web/components/task/chat/chat-input-body-classes.test.ts apps/web/components/task/chat/clarification-overlay-parts.tsx apps/web/hooks/use-resizable-input.ts apps/web/e2e/tests/chat/mobile-clarification.spec.ts apps/web/e2e/tests/chat/mobile-composer-focus-after-send.spec.ts
(cd apps/web && pnpm exec oxlint components/task/chat/{chat-input-area-docked-layout.test.ts,chat-input-area-docked-layout.ts,chat-input-body-classes.test.ts,chat-input-body-classes.ts,clarification-overlay-parts.tsx} e2e/tests/chat/mobile-{clarification,composer-focus-after-send}.spec.ts hooks/use-resizable-input.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/web/components/task/chat/chat-input-area-docked-layout.ts`
- `apps/web/components/task/chat/chat-input-area-docked-layout.test.ts`
- `apps/web/components/task/chat/chat-input-body-classes.ts`
- `apps/web/components/task/chat/chat-input-body-classes.test.ts`
- `apps/web/components/task/chat/clarification-overlay-parts.tsx`
- `apps/web/hooks/use-resizable-input.ts`
- `apps/web/e2e/tests/chat/mobile-clarification.spec.ts`
- `apps/web/e2e/tests/chat/mobile-composer-focus-after-send.spec.ts`

## Dependencies

None.

## Risks

A flex child with a zero basis could collapse when the parent loses its fixed height. Check the caret and toolbar after panning and scrolling long drafts. A stale spacer could still clip the question even with a smaller editor.

## Parallelism

sequential

## Inputs

[Mobile task layout](../../specs/ui/requirements/mobile-task-layout.md) and [task chat design](../../specs/ui/system-design/mobile-task-layout.md#task-chat-2-5). Reuse the existing visual viewport helper and clarification fixture.

## Results

The first unit run returned a fixed 320px height. The first mobile run showed the focused answer below the scroller and a previously oversized response fitting at 340px. That run terminated before the last cases. Added focused row scrolling and moved the oversized fixture check to 330px, requiring full visibility at 340px. Reran the Verification block with simulated visual viewports. The runner stopped after ten passes (exit 143). The remaining nine passed using the same inputs and a grep filter on the remaining titles. Frozen install, 68 unit tests, 19 mobile Chrome tests, changed-file lint, formatting, specification validation and diff checks passed.

PR #6079 follow-up checked enlarged controls with a 20px root font and focus on a partly clipped answer row while the keyboard was already open. The dock uses its default height as a minimum, and the answer row is revealed on focus as well as resize. All 68 focused unit tests and the four affected mobile Chrome cases passed. The mobile browser rerun used the Verification command with `--grep 'submits the multiline answer|Mobile composer focus after send'`. Changed-file lint and formatting, catalog validation, specification lint, and the diff check passed.

Short-viewport QA on PR #6079 exposed a 2px question panel at 360 × 800 and a 0px panel at 320 × 640. With the keyboard open the panel can now reclaim space from the transcript. A 60-message chat passed at 320, 360, 390 and 432px widths with 330, 350, 415 and 470px visible respectively. The answer, Send, and queue input stayed reachable. A wrapped answer scrolls to the end when the caret is there. The first focused rerun stopped after four passes. The final run covered the four phone sizes plus the existing multiline, counter, sizing and panning cases and the new wrapped answer case. Run the mobile Chrome command above with `--grep 'wrapped answer tappable|submits the multiline answer|keyboard panning and recovery|keeps the over-limit|expands within the phone'` for the permanent cases. Add `hooks/use-resizable-clarification-overlay.test.ts` to the unit command for 91 passing tests. Changed-file lint, formatting, catalog, spec and diff checks passed.

The localization hook flagged the inline CSS expression. Moved the identical value into a named style constant and repeated the focused unit and browser runs.

Extracted the docked reservation choice to meet the task panel complexity limit. Repeated the 91 unit tests and nine mobile browser cases on the resulting code.

PR #6079 CI follow-up covers the Monitor summary drawer and Copilot restart prompt. Both mobile tests passed three consecutive runs with retries disabled. The full-chat viewport checks and focused unit tests also passed.

```json
[
  {
    "id": "question",
    "attempt": 1,
    "revision": "9cc105459b63c0ecf3288429de47ed8bd81bd8fc (working tree)",
    "digest": "3baf5cde2670201beda4814d891f014120b5715247cde936bbe6d7e20bee757f",
    "observed": "At 470 and 550 CSS pixels the empty editor shell stayed at 110px. The focused answer was unobstructed and Send submitted both lines.",
    "evidence": [
      "/root/.cache/kdev-control/runs/compact-dock/suite.log",
      "/root/.cache/kdev-control/runs/compact-dock/dockgreen2",
      "/root/.cache/kdev-control/runs/compact-dock/mobile-clarification--mobile-question-compact-dock-550.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/compact-dock/mobile-clarification--mobile-question-compact-dock-470.png": "948dc2df1a72a0621c68411e5a96cc01174dfcd6559c2a2fabdbd858893e6deb",
      "/root/.cache/kdev-control/runs/compact-dock/suite.log": "ceb87787e206498eace0a02e38fd3613112f2140b76a03ef91dcc1cb80f6ab9e",
      "/root/.cache/kdev-control/runs/compact-dock/dockgreen2": "14ecab3eefdbff812fa8fd2095657046a657086c3acf23d24a0ba2dbd8656278",
      "/root/.cache/kdev-control/runs/compact-dock/mobile-clarification--mobile-question-compact-dock-550.png": "6f59c8bf013651ffa85b1f9e8be67653159dc7dd90fbd4233dce5b5efdd98b6b"
    },
    "verdict": "pass",
    "review": {
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/compact-dock/mobile-clarification--mobile-question-compact-dock-470.png",
        "simplicity_verdict": "pass",
        "simplicity": "The user can type and send directly without manually scrolling back to the answer.",
        "visual_verdict": "pass",
        "visual": "The answer row clears the status controls and the compact queue input. More options fit when the keyboard takes less space."
      }
    }
  },
  {
    "id": "draft",
    "attempt": 1,
    "revision": "9cc105459b63c0ecf3288429de47ed8bd81bd8fc (working tree)",
    "digest": "3baf5cde2670201beda4814d891f014120b5715247cde936bbe6d7e20bee757f",
    "observed": "The short draft kept the default shell height. The five-line draft scrolled internally. Panning and dismissal retained focus and text.",
    "evidence": [
      "/root/.cache/kdev-control/runs/compact-dock/suite.log",
      "/root/.cache/kdev-control/runs/compact-dock/dockgreen2",
      "/root/.cache/kdev-control/runs/compact-dock/mobile-composer-focus-after-send--mobile-draft-dismissed.png",
      "/root/.cache/kdev-control/runs/compact-dock/mobile-composer-focus-after-send--mobile-composer-keyboard-overlay.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/compact-dock/mobile-composer-focus-after-send--mobile-composer-keyboard-panned.png": "71646d286389b6ff1d08954c987e12ac9f5a5338a61ee6e565e1d7c9aa562c8b",
      "/root/.cache/kdev-control/runs/compact-dock/suite.log": "ceb87787e206498eace0a02e38fd3613112f2140b76a03ef91dcc1cb80f6ab9e",
      "/root/.cache/kdev-control/runs/compact-dock/dockgreen2": "14ecab3eefdbff812fa8fd2095657046a657086c3acf23d24a0ba2dbd8656278",
      "/root/.cache/kdev-control/runs/compact-dock/mobile-composer-focus-after-send--mobile-draft-dismissed.png": "f05d99fc285084795eb405515e715509dbed216ec678faed670baaa6a1858f35",
      "/root/.cache/kdev-control/runs/compact-dock/mobile-composer-focus-after-send--mobile-composer-keyboard-overlay.png": "2baf00ce5d61655d2f4b1aedee8caa1ba36ed5c03b9c5851792da21c83c2ed53"
    },
    "verdict": "pass",
    "review": {
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/compact-dock/mobile-composer-focus-after-send--mobile-composer-keyboard-panned.png",
        "simplicity_verdict": "pass",
        "simplicity": "Existing Send and model controls stay in the same row without extra steps.",
        "visual_verdict": "pass",
        "visual": "The draft and toolbar fit above the simulated keyboard. Dismissing it restores space to the transcript."
      }
    }
  },
  {
    "id": "question",
    "attempt": 2,
    "resolution": "Reran affected browser journeys after the review fixes.",
    "revision": "fc7925e3d939ba065a90c57ef85bccfeb0b69bc3 (working tree)",
    "digest": "008562b824c63239c24d4df0c1ab63313d06b8e7f72911653ad682efbefbad73",
    "observed": "The answer and Send stayed visible at both keyboard heights. Tapping the partially clipped answer row revealed it, and the multiline answer submitted.",
    "evidence": [
      "/root/.cache/kdev-control/runs/compact-dock/fixup/suite.log",
      "/root/.cache/kdev-control/runs/compact-dock/fixup/unit.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/compact-dock/fixup/mobile-clarification--mobile-question-compact-dock-470.png": "948dc2df1a72a0621c68411e5a96cc01174dfcd6559c2a2fabdbd858893e6deb",
      "/root/.cache/kdev-control/runs/compact-dock/fixup/suite.log": "3322b29707609067f11c8c74a5bd6005166288a23257daf6301dfb685e504246",
      "/root/.cache/kdev-control/runs/compact-dock/fixup/unit.log": "a0944e01be48591761fe3f530ea12fac59199d98f1da9eaf41abdcc70d693cc9"
    },
    "verdict": "pass",
    "review": {
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/compact-dock/fixup/mobile-clarification--mobile-question-compact-dock-470.png",
        "simplicity_verdict": "pass",
        "simplicity": "The user can type and send directly without manually scrolling back to the answer.",
        "visual_verdict": "pass",
        "visual": "The answer row clears the status controls and the compact queue input. More options fit when the keyboard takes less space."
      }
    }
  },
  {
    "id": "draft",
    "attempt": 2,
    "resolution": "Reran affected browser journeys after the review fixes.",
    "revision": "fc7925e3d939ba065a90c57ef85bccfeb0b69bc3 (working tree)",
    "digest": "008562b824c63239c24d4df0c1ab63313d06b8e7f72911653ad682efbefbad73",
    "observed": "The dock remained compact at default text size, fit the editor and toolbar at 20px root text, and preserved the draft through panning and dismissal.",
    "evidence": [
      "/root/.cache/kdev-control/runs/compact-dock/fixup/suite.log",
      "/root/.cache/kdev-control/runs/compact-dock/fixup/unit.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/compact-dock/fixup/mobile-composer-focus-after-send--mobile-composer-keyboard-panned.png": "399b3cf86b6f5e24444e72896b5f2c0fcd6e6ac00e656a23af98dce1f8b8157f",
      "/root/.cache/kdev-control/runs/compact-dock/fixup/suite.log": "3322b29707609067f11c8c74a5bd6005166288a23257daf6301dfb685e504246",
      "/root/.cache/kdev-control/runs/compact-dock/fixup/unit.log": "a0944e01be48591761fe3f530ea12fac59199d98f1da9eaf41abdcc70d693cc9"
    },
    "verdict": "pass",
    "review": {
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/compact-dock/fixup/mobile-composer-focus-after-send--mobile-composer-keyboard-panned.png",
        "simplicity_verdict": "pass",
        "simplicity": "Existing Send and model controls stay in the same row without extra steps.",
        "visual_verdict": "pass",
        "visual": "The draft and toolbar fit above the simulated keyboard. Dismissing it restores space to the transcript."
      }
    }
  },
  {
    "id": "question",
    "attempt": 3,
    "resolution": "Verified the adaptive transcript reservation and scrolling answer field.",
    "revision": "51e89e35b65daa087505b39655f25837d24b18e6 (working tree)",
    "digest": "003fe26077fe375063aea0eca6089d94ca07732247c2832b96d74a6da6dee0b0",
    "observed": "At 330px and 350px visible height the panel retained 48px. The answer and Send were reachable after dismissal and reopening, and submission succeeded.",
    "evidence": [
      "/root/.cache/kdev-control/runs/compact-dock/short-final/suite.log",
      "/root/.cache/kdev-control/runs/compact-dock/short-final/unit.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/compact-dock/short-final/320-open.png": "0795b8dc1e314e0ad855ff6c0e84c84ee9014935d092a9a8279893b092e529b4",
      "/root/.cache/kdev-control/runs/compact-dock/short-final/suite.log": "05a97ba77017e897e39fc6df8036903d4e7e9df5cc27b538c0c7a548dc96f191",
      "/root/.cache/kdev-control/runs/compact-dock/short-final/unit.log": "2be37ababc1a09a37a703b2ffc78afcb2d280640418c1076634cc624a382ef26"
    },
    "verdict": "pass",
    "review": {
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/compact-dock/short-final/320-open.png",
        "simplicity_verdict": "pass",
        "simplicity": "The user can type and send directly without manually scrolling back to the answer.",
        "visual_verdict": "pass",
        "visual": "The answer row clears the status controls and the compact queue input. More options fit when the keyboard takes less space."
      }
    }
  },
  {
    "id": "draft",
    "attempt": 3,
    "resolution": "Verified the adaptive transcript reservation and scrolling answer field.",
    "revision": "51e89e35b65daa087505b39655f25837d24b18e6 (working tree)",
    "digest": "003fe26077fe375063aea0eca6089d94ca07732247c2832b96d74a6da6dee0b0",
    "observed": "The dock remained compact at default text size, fit the editor and toolbar at 20px root text, and preserved the draft through panning and dismissal.",
    "evidence": [
      "/root/.cache/kdev-control/runs/compact-dock/short-final/suite.log",
      "/root/.cache/kdev-control/runs/compact-dock/short-final/unit.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/compact-dock/short-final/360-draft.png": "e4dad1717b4b2664d74de02ad700c20bd563524905e8a21150b88907ebce6be3",
      "/root/.cache/kdev-control/runs/compact-dock/short-final/suite.log": "05a97ba77017e897e39fc6df8036903d4e7e9df5cc27b538c0c7a548dc96f191",
      "/root/.cache/kdev-control/runs/compact-dock/short-final/unit.log": "2be37ababc1a09a37a703b2ffc78afcb2d280640418c1076634cc624a382ef26"
    },
    "verdict": "pass",
    "review": {
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/compact-dock/short-final/360-draft.png",
        "simplicity_verdict": "pass",
        "simplicity": "Existing Send and model controls stay in the same row without extra steps.",
        "visual_verdict": "pass",
        "visual": "The draft and toolbar fit above the simulated keyboard. Dismissing it restores space to the transcript."
      }
    }
  },
  {
    "id": "question",
    "attempt": 4,
    "resolution": "Rechecked the named CSS constant after the localization hook flagged the inline style.",
    "revision": "51e89e35b65daa087505b39655f25837d24b18e6 (working tree)",
    "digest": "9078f4072156a6ddec9d1c258ef08d194e4b72da65260ee79f95ca6d91044fa0",
    "observed": "At 330px and 350px visible height the panel retained 48px. The answer and Send were reachable after dismissal and reopening, and submission succeeded.",
    "evidence": [
      "/root/.cache/kdev-control/runs/compact-dock/short-push/suite.log",
      "/root/.cache/kdev-control/runs/compact-dock/short-push/unit.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/compact-dock/short-push/320-open.png": "8993d6de80cd265de032209f538e208d7cfc1c68246427b8fa15c016f8e2c75d",
      "/root/.cache/kdev-control/runs/compact-dock/short-push/suite.log": "1249233408e21de166ea7c8384b0df635c2604f6b9696efad995e96133f6e588",
      "/root/.cache/kdev-control/runs/compact-dock/short-push/unit.log": "50cbd1128ea1bae3db5d4606332822d3aa8b2da14e6cb1d30a401c711fed40a6"
    },
    "verdict": "pass",
    "review": {
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/compact-dock/short-push/320-open.png",
        "simplicity_verdict": "pass",
        "simplicity": "The user can type and send directly without manually scrolling back to the answer.",
        "visual_verdict": "pass",
        "visual": "The answer row clears the status controls and the compact queue input. More options fit when the keyboard takes less space."
      }
    }
  },
  {
    "id": "draft",
    "attempt": 4,
    "resolution": "Rechecked the named CSS constant after the localization hook flagged the inline style.",
    "revision": "51e89e35b65daa087505b39655f25837d24b18e6 (working tree)",
    "digest": "9078f4072156a6ddec9d1c258ef08d194e4b72da65260ee79f95ca6d91044fa0",
    "observed": "The dock remained compact at default text size, fit the editor and toolbar at 20px root text, and preserved the draft through panning and dismissal.",
    "evidence": [
      "/root/.cache/kdev-control/runs/compact-dock/short-push/suite.log",
      "/root/.cache/kdev-control/runs/compact-dock/short-push/unit.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/compact-dock/short-push/360-draft.png": "e4dad1717b4b2664d74de02ad700c20bd563524905e8a21150b88907ebce6be3",
      "/root/.cache/kdev-control/runs/compact-dock/short-push/suite.log": "1249233408e21de166ea7c8384b0df635c2604f6b9696efad995e96133f6e588",
      "/root/.cache/kdev-control/runs/compact-dock/short-push/unit.log": "50cbd1128ea1bae3db5d4606332822d3aa8b2da14e6cb1d30a401c711fed40a6"
    },
    "verdict": "pass",
    "review": {
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/compact-dock/short-push/360-draft.png",
        "simplicity_verdict": "pass",
        "simplicity": "Existing Send and model controls stay in the same row without extra steps.",
        "visual_verdict": "pass",
        "visual": "The draft and toolbar fit above the simulated keyboard. Dismissing it restores space to the transcript."
      }
    }
  },
  {
    "id": "question",
    "attempt": 5,
    "resolution": "Rechecked the extracted transcript reservation helper.",
    "revision": "51e89e35b65daa087505b39655f25837d24b18e6 (working tree)",
    "digest": "41ae073bed36cfdd513bcd015ed5ddb494e63953a1de142bd9fa81d828b63eba",
    "observed": "At 330px and 350px visible height the panel retained 48px. The answer and Send were reachable after dismissal and reopening, and submission succeeded.",
    "evidence": [
      "/root/.cache/kdev-control/runs/compact-dock/short-extracted/suite.log",
      "/root/.cache/kdev-control/runs/compact-dock/short-extracted/unit.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/compact-dock/short-extracted/320-open.png": "8993d6de80cd265de032209f538e208d7cfc1c68246427b8fa15c016f8e2c75d",
      "/root/.cache/kdev-control/runs/compact-dock/short-extracted/suite.log": "ca93ea39f866fd78e09a11cc34de38e86c1748f345c36f33efe8398ca744e47b",
      "/root/.cache/kdev-control/runs/compact-dock/short-extracted/unit.log": "e46d1410c8e42aef927113dce927352215341948affd46ad25db6e80891b5886"
    },
    "verdict": "pass",
    "review": {
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/compact-dock/short-extracted/320-open.png",
        "simplicity_verdict": "pass",
        "simplicity": "The user can type and send directly without manually scrolling back to the answer.",
        "visual_verdict": "pass",
        "visual": "The answer row clears the status controls and the compact queue input. More options fit when the keyboard takes less space."
      }
    }
  },
  {
    "id": "draft",
    "attempt": 5,
    "resolution": "Rechecked the extracted transcript reservation helper.",
    "revision": "51e89e35b65daa087505b39655f25837d24b18e6 (working tree)",
    "digest": "41ae073bed36cfdd513bcd015ed5ddb494e63953a1de142bd9fa81d828b63eba",
    "observed": "The dock remained compact at default text size, fit the editor and toolbar at 20px root text, and preserved the draft through panning and dismissal.",
    "evidence": [
      "/root/.cache/kdev-control/runs/compact-dock/short-extracted/suite.log",
      "/root/.cache/kdev-control/runs/compact-dock/short-extracted/unit.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/compact-dock/short-extracted/360-draft.png": "e4dad1717b4b2664d74de02ad700c20bd563524905e8a21150b88907ebce6be3",
      "/root/.cache/kdev-control/runs/compact-dock/short-extracted/suite.log": "ca93ea39f866fd78e09a11cc34de38e86c1748f345c36f33efe8398ca744e47b",
      "/root/.cache/kdev-control/runs/compact-dock/short-extracted/unit.log": "e46d1410c8e42aef927113dce927352215341948affd46ad25db6e80891b5886"
    },
    "verdict": "pass",
    "review": {
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/compact-dock/short-extracted/360-draft.png",
        "simplicity_verdict": "pass",
        "simplicity": "Existing Send and model controls stay in the same row without extra steps.",
        "visual_verdict": "pass",
        "visual": "The draft and toolbar fit above the simulated keyboard. Dismissing it restores space to the transcript."
      }
    }
  },
  {
    "id": "question",
    "attempt": 6,
    "resolution": "Rechecked the composer after stabilizing the mobile CI tests.",
    "revision": "9741ad1e962be7659ca0226119536a3ca58c4b2e (working tree)",
    "digest": "eb5867baf33f80adee35d7f1f3f7a668ed742c2b95a63c654a7a8ffa23e4ccbb",
    "observed": "At 330px and 350px visible height the panel retained 48px. The answer and Send were reachable after dismissal and reopening, and submission succeeded.",
    "evidence": [
      "/root/.cache/kdev-control/runs/compact-dock/ci-repair/suite.log",
      "/root/.cache/kdev-control/runs/compact-dock/ci-repair/unit.log",
      "/root/.cache/kdev-control/runs/compact-dock/ci-repair/ci.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/compact-dock/ci-repair/320-open.png": "8993d6de80cd265de032209f538e208d7cfc1c68246427b8fa15c016f8e2c75d",
      "/root/.cache/kdev-control/runs/compact-dock/ci-repair/suite.log": "3667a557c0341b25f221cbccca38ddc4369bb7b855342c31dd32c5f4023ccd57",
      "/root/.cache/kdev-control/runs/compact-dock/ci-repair/unit.log": "1582f1c8ebd37791fd5960138071f6f2d645399121a44fca34bb1957bfd206b5",
      "/root/.cache/kdev-control/runs/compact-dock/ci-repair/ci.log": "c909d23d709e431eec07f4bbfe0e419a3467da41aea6d5b534cbc54322cd3089"
    },
    "verdict": "pass",
    "review": {
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/compact-dock/ci-repair/320-open.png",
        "simplicity_verdict": "pass",
        "simplicity": "The user can type and send directly without manually scrolling back to the answer.",
        "visual_verdict": "pass",
        "visual": "The answer row clears the status controls and the compact queue input. More options fit when the keyboard takes less space."
      }
    }
  },
  {
    "id": "draft",
    "attempt": 6,
    "resolution": "Rechecked the composer after stabilizing the mobile CI tests.",
    "revision": "9741ad1e962be7659ca0226119536a3ca58c4b2e (working tree)",
    "digest": "eb5867baf33f80adee35d7f1f3f7a668ed742c2b95a63c654a7a8ffa23e4ccbb",
    "observed": "The dock remained compact at default text size, fit the editor and toolbar at 20px root text, and preserved the draft through panning and dismissal.",
    "evidence": [
      "/root/.cache/kdev-control/runs/compact-dock/ci-repair/suite.log",
      "/root/.cache/kdev-control/runs/compact-dock/ci-repair/unit.log",
      "/root/.cache/kdev-control/runs/compact-dock/ci-repair/ci.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/compact-dock/ci-repair/360-draft.png": "e4dad1717b4b2664d74de02ad700c20bd563524905e8a21150b88907ebce6be3",
      "/root/.cache/kdev-control/runs/compact-dock/ci-repair/suite.log": "3667a557c0341b25f221cbccca38ddc4369bb7b855342c31dd32c5f4023ccd57",
      "/root/.cache/kdev-control/runs/compact-dock/ci-repair/unit.log": "1582f1c8ebd37791fd5960138071f6f2d645399121a44fca34bb1957bfd206b5",
      "/root/.cache/kdev-control/runs/compact-dock/ci-repair/ci.log": "c909d23d709e431eec07f4bbfe0e419a3467da41aea6d5b534cbc54322cd3089"
    },
    "verdict": "pass",
    "review": {
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/compact-dock/ci-repair/360-draft.png",
        "simplicity_verdict": "pass",
        "simplicity": "Existing Send and model controls stay in the same row without extra steps.",
        "visual_verdict": "pass",
        "visual": "The draft and toolbar fit above the simulated keyboard. Dismissing it restores space to the transcript."
      }
    }
  }
]
```
