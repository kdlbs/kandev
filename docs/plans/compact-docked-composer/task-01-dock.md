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
    "apps/web/hooks/use-resizable-input.ts",
    "apps/web/e2e/tests/chat/mobile-clarification.spec.ts",
    "apps/web/e2e/tests/chat/mobile-composer-focus-after-send.spec.ts"
  ],
  "scenarios": [
    {
      "id": "question",
      "ac": [
        "AC-UI-MOBILE-TASK-LAYOUT-001.5"
      ],
      "owner": "01-dock",
      "setup": "432x848 phone with pending clarification and default height",
      "action": "Focus custom answer and simulate visible heights 470 and 550",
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
  }
]
```
