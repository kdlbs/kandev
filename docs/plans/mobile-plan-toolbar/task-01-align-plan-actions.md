---
id: "01-align-plan-actions"
specification_version: 1
title: "Align Plan actions on phones"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-PANEL-TOOLBARS-001
acceptance_criteria:
  - AC-UI-PANEL-TOOLBARS-001.8
system_design:
  - ../../specs/ui/system-design/panel-toolbars.md
---

# Task 01. Align Plan actions on phones

## Summary

Move the spare space after the Implement split button on phones.
Keep Download and History together at the trailing edge.

## In scope

Replace the empty split layout in `PlanPanelHeader` with `PanelHeaderBar`
and a single end-aligned, horizontally scrollable flex row. When Implement
is visible, use the phone width for the row and an automatic end margin on
a nonshrinking wrapper around `ImplementPlanButton` below `md`. Leave Download
and History directly in the row. Preserve normal gaps and keyboard order.

## Out of scope

Shared primitives, chat, plan dispatch, editor logic, labels and button sizes.

## Acceptance

1. On phones, the enabled and disabled split button starts at the padded
   leading edge. History ends at the opposite inset with Download beside it.
2. With no Implement button, the utilities remain together at the end.
3. Desktop retains its grouped actions. Constrained rows retain access to
   all controls without page overflow.

## ASCII UI preview

[Full preview](plan.md#ascii-ui-preview) for AC-UI-PANEL-TOOLBARS-001.8.
The header stays fixed above the editor. Only grouping and alignment matter.

```text
UI-01 Views > Plan, before |            [Implement|v] [Download] [History]|
UI-01 phone, after         |[Implement|v]             [Download] [History]|
UI-01 empty unsent draft   |                          [Download] [History]|
UI-02 desktop Plan panel   |                        [Implement|v] [Download] [History]|
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".github/scripts/e2e-tests-workflow-contract_test.py",
    "apps/web/e2e/scripts/kubernetes-pins.test.ts",
    "apps/web/components/task/task-plan-panel-header.tsx",
    "apps/web/components/task/task-plan-panel-header.test.tsx",
    "apps/web/components/task/task-plan-panel.tsx",
    "apps/web/components/task/task-plan-implement.ts",
    "apps/web/components/task/chat/implement-plan-button.tsx",
    "apps/web/components/task/panel-primitives.tsx",
    "apps/web/components/task/plan-download-button.tsx",
    "apps/web/components/task/task-plan-revisions.tsx",
    "apps/web/components/task/mobile/session-mobile-layout.tsx",
    "apps/web/e2e/fixtures/test-base.ts",
    "apps/web/e2e/helpers/mobile-task-views.ts",
    "apps/web/e2e/helpers/seed-session-messages.ts",
    "apps/web/e2e/pages/session-page.ts",
    "apps/web/e2e/tests/task/mobile-plan-toolbar-implement.spec.ts",
    "apps/web/e2e/tests/task/plan-toolbar-implement.spec.ts",
    "apps/web/e2e/tests/task/plan-download-helpers.ts",
    "apps/web/e2e/tests/task/mobile-plan-download.spec.ts",
    "apps/web/e2e/tests/task/plan-download.spec.ts"
  ],
  "scenarios": [
    {
      "id": "plan-action-alignment",
      "ac": ["AC-UI-PANEL-TOOLBARS-001.8"],
      "owner": "01-align-plan-actions",
      "setup": "Open a seeded Plan on phone and desktop with the existing Playwright fixtures.",
      "action": "Check the edges, clear and restore an unsent draft, tap Implement, reload and inspect the disabled control. Exercise narrow panel scrolling.",
      "expected": "The phone split button stays at the start. Utilities remain at the end. Desktop keeps the group together and all actions remain reachable.",
      "check": "Run the managed browser commands below. Inspect the bounds, interaction results and captures for UI-01 and UI-02.",
      "surfaces": ["phone/enabled", "phone/empty", "phone/disabled", "phone/fine-pointer", "desktop/enabled", "desktop/narrow"],
      "risk": "lightweight",
      "cadence": "focused"
    }
  ]
}
```

## Verification

For AC-UI-PANEL-TOOLBARS-001.8, extend the existing phone test before the
component edit. Run the first browser command and retain the failing leading
inset assertion. The full phone run repeats it after the change. Use the existing download helper
for the fine-pointer and desktop checks.

1. Compare the split frame and History bounds with the header's computed
   inline padding within 1 CSS pixel. Check adjacent utility gaps and
   nonoverlapping targets of at least 44px on phones. Test Pixel 5, 320,
   360, 390 and 767px. Include a fine pointer at 375px and desktop at 768px.
2. Clear the unsent draft and check the trailing group. Restore the text.
   Check menu dismissal, tap Implement and verify the saved marker after reload.
   Remeasure the disabled frame. Its tooltip wrapper can displace the button
   even when the enabled state passes.
3. Check desktop grouping against the normal row gap. Retain the 180px panel
   keyboard and touch checks. Use Tab and Shift+Tab to check that each
   focused control is fully visible. Confirm no document overflow. Inspect captures
   against UI-01 and UI-02. Record simplicity and visual quality separately.

Run from the repository root. Install dependencies once per fresh worktree.
Use the managed runner for fresh builds. After each browser run, inspect
the screenshots in `apps/web/.pr-assets/` and save them before the next
run clears that directory. The disabled state is in the phone test's
`direct.png` under `apps/web/e2e/test-results/`.

```bash
(cd apps && pnpm install --frozen-lockfile)
# Run before the component change.
scripts/run-quiet e2e --summary -- bash -c 'cd apps/web && pnpm e2e:run --project mobile-chrome tests/task/mobile-plan-toolbar-implement.spec.ts -- --grep "marks the plan implemented"'
# Run after the component change.
(cd apps/web && pnpm exec vitest run components/task/task-plan-panel-header.test.tsx)
(cd apps/web && pnpm exec oxlint -c oxlint.config.mjs --deny-warnings components/task/task-plan-panel-header.tsx e2e/tests/task/{mobile-plan-toolbar-implement.spec,plan-download-helpers,plan-download.spec}.ts)
scripts/run-quiet e2e --summary -- bash -c 'cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --project mobile-chrome tests/task/mobile-plan-toolbar-implement.spec.ts tests/task/mobile-plan-download.spec.ts'
scripts/run-quiet e2e --summary -- bash -c 'cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --project chromium tests/task/plan-toolbar-implement.spec.ts tests/task/plan-download.spec.ts'
git diff --check
```

### CI follow-up

The backend build now runs through a timing wrapper. Check the version
received by the build in the workflow test. The Kubernetes tests still
check the tool and image versions. This correction changes only tests.

```bash
python3 .github/scripts/e2e-tests-workflow-contract_test.py
(cd apps/web && pnpm exec vitest run e2e/scripts/kubernetes-pins.test.ts --retry=0)
```

## Files likely touched

- `apps/web/components/task/task-plan-panel-header.tsx`
- `apps/web/e2e/tests/task/mobile-plan-toolbar-implement.spec.ts`
- `apps/web/e2e/tests/task/plan-download-helpers.ts`
- `apps/web/e2e/tests/task/plan-download.spec.ts`

## Dependencies

None.

## Risks

Do not move Download into a separate wrapper. Its parent owns scrolling
in the existing desktop and coarse-pointer tests.

## Parallelism

`sequential`

## Inputs

- [Toolbar requirement](../../specs/ui/requirements/panel-toolbars.md)
- [Plan action alignment](../../specs/ui/system-design/panel-toolbars.md#plan-action-alignment)
- [Download and narrow panel access](../../specs/ui/system-design/task-plan-download.md#responsive-presentation)

## Results

```json
[
  {
    "id": "plan-action-alignment",
    "attempt": 1,
    "revision": "c3b72fdf3729d2e56e8b7367b60ffa31220ae113 plus unstaged changes",
    "digest": "915518b916c5e8755df16671ca73ea06111aeb40dacdb68d86a513a2448a1f6c",
    "observed": "Before the component change, the focused mobile test measured a 112.046875px deviation from the leading inset. The limit was 1px. Two earlier probes timed out before the test because the backend inherited the host bind address. The loopback run used the same fresh build with --host --no-build.",
    "evidence": [
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/kandev-run.e2e.nLcI6bBy.log",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/before.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/kandev-run.e2e.nLcI6bBy.log": "13f76c5795b1c86d4c05663e485a173dbac82a788dc46b55bcd2e7c37a2c0e08",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/before.png": "c6dd27c9a2506ec752f0f643c4ecc69c206802e1167bb2109e6a636dd67c5ad6"
    },
    "verdict": "fail"
  },
  {
    "id": "plan-action-alignment",
    "attempt": 2,
    "revision": "c3b72fdf3729d2e56e8b7367b60ffa31220ae113 plus unstaged changes",
    "digest": "141d492218496798b95630df007f66c517e8a0196f632e6dbe7279804dada5b9",
    "observed": "The rebuilt mobile run ended with SIGTERM after four passing tests, including the alignment regression. No assertion failed before the interruption.",
    "evidence": [
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/kandev-run.e2e.N3uKGrWE.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/kandev-run.e2e.N3uKGrWE.log": "7298b5725fba89d4c2c2ac77b4b6f9badb3ddf30f9dde5d25de819a426eb5de1"
    },
    "verdict": "blocked",
    "resolution": "The phone row now gives the split button an automatic end margin. The first mobile run passed all 7 tests. Shared geometry assertions were then consolidated and captures made opt-in."
  },
  {
    "id": "plan-action-alignment",
    "attempt": 3,
    "revision": "c3b72fdf3729d2e56e8b7367b60ffa31220ae113 plus unstaged changes",
    "digest": "141d492218496798b95630df007f66c517e8a0196f632e6dbe7279804dada5b9",
    "observed": "The commands in Verification passed with the isolated backend on loopback. All 11 header tests and both sets of 7 browser tests passed. The phone inset deviation was within 1px. Desktop retained its grouped controls.",
    "evidence": [
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/unit.log",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/lint-final.log",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/desktop.log",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/mobile.log",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/kandev-run.e2e.YzWdnCrK.log",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/kandev-run.e2e.ZueZdEla.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/unit.log": "42e52c781ab63b55d53f19eea375370447e607bb3566ec02d226a415563ded9c",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/lint-final.log": "382f3e6cee770e8dd99f2681ec7a89dacc2933d5ae61b6d84ccba915cfa457a2",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/desktop.log": "90c6ece9bc13272034ed3d8c814a4f30dfe0ab904a5e4d9c1ab9ed8abbf0e481",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/mobile.log": "d52e451c1ac018d4016054369e1e40e065e7d95b1ae40dc9c03920519015a150",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/kandev-run.e2e.YzWdnCrK.log": "6758b6d09d412073fc2da0a015ec7981eeb74fb568eae8b88264edd06147b1ee",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/kandev-run.e2e.ZueZdEla.log": "c4f06bb5a9de0e607cd90d7e208a4557c696276f7eb1b4c80678af883a0bbd4b",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/desktop.png": "860066aa0131d3a9af9c9d2c696394ce53b45aacb7bdac961b048da449bcca4d",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/narrow.png": "b62dc68d8b036415b3920038e4da3ef1b09379d7ec0b239dc43eb8ee7398ab78",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/fine.png": "0d295ef3afab5a2ce0715b1059542a3372d4286a4bdd8962ae4f18e6f71a413b",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/enabled.png": "be86eca613eb818a5008780444dbc28c2d68f9a4d9f3dbf8db8770305ce4c00c",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/empty.png": "e84cbb8cc22a15aa1e4fd2cd0cdef79a1fd9a4ed222ba22227e0cd34c8a50961",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/disabled.png": "a00cc6934d541ac825ccde642f91ed6b3e4184ae2e72c9d8452a59fdb1df683d"
    },
    "verdict": "pass",
    "resolution": "Stopped the interrupted fixture and reran all seven phone cases on a fresh isolated fixture with --host --no-build. The build and tested inputs were unchanged.",
    "proof_environment": "local_simulated",
    "simulated_provider": true,
    "review": {
      "desktop/enabled": {
        "capture": "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "At 1280px, the three existing actions stay together and Download works directly.",
        "visual_verdict": "pass",
        "visual": "The split frame stays beside the utility icons at the right edge of the fixed header."
      },
      "desktop/narrow": {
        "capture": "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/narrow.png",
        "simplicity_verdict": "pass",
        "simplicity": "Tab brings each action into the 180px panel. Escape returns focus to the menu trigger.",
        "visual_verdict": "pass",
        "visual": "The row scrolls inside the panel. History has a visible focus outline at the end, with part of Implement scrolled out of view."
      },
      "phone/fine-pointer": {
        "capture": "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/fine.png",
        "simplicity_verdict": "pass",
        "simplicity": "At 375px, the same controls remain visible without opening another menu.",
        "visual_verdict": "pass",
        "visual": "The split frame aligns with the leading inset while the utility pair sits at the opposite edge."
      },
      "phone/enabled": {
        "capture": "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/enabled.png",
        "simplicity_verdict": "pass",
        "simplicity": "At 390px, the primary action and menu are directly accessible. Escape returns focus to the trigger.",
        "visual_verdict": "pass",
        "visual": "The split frame starts at the left inset. The gap separates it from Download and History without wrapping."
      },
      "phone/empty": {
        "capture": "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/empty.png",
        "simplicity_verdict": "pass",
        "simplicity": "Clearing the draft hides Implement. Undo restores it in the same row.",
        "visual_verdict": "pass",
        "visual": "At 390px, disabled Download and active History keep their positions. The editor stays below the fixed toolbar."
      },
      "phone/disabled": {
        "capture": "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/disabled.png",
        "simplicity_verdict": "pass",
        "simplicity": "Implementation starts once. The action stays disabled on reload.",
        "visual_verdict": "pass",
        "visual": "At 390px the disabled frame keeps the same left inset as the enabled frame. The right icons remain distinct."
      }
    }
  },
  {
    "id": "plan-action-alignment",
    "attempt": 4,
    "revision": "55379976a621a7829b7cd118cb607107b72d7a84 plus the verification instructions",
    "digest": "6665cd24daeaf534edfec79b29502da865530a50fd5e70379f1d271a29cc6ac4",
    "observed": "Both projects passed all seven tests with CAPTURE_PR_ASSETS=1 set inside the shell commands. The mobile and desktop runs produced the expected images. The 11 header tests, lint and formatting checks passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/fix/local.log",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/fix/mobile-chrome.log",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/kandev-run.e2e.q7Fhteem.log",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/fix/chromium.log",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/kandev-run.e2e.1j0DItM3.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/fix/local.log": "201f4a76b73d063d77f2ccb770d88b4467a961ffcd860a6ba2b76e123ad7cda7",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/fix/mobile-chrome.log": "0b59ec9c37b075905942123b9ac96adac2cae628dbca3bcf252a6b565db33c2d",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/kandev-run.e2e.q7Fhteem.log": "64d2b763eee819d1fa2163971286891a26a348f42f3e3a28a556c56c8ec45320",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/fix/chromium.log": "93a911de3023781a3c663061539f33d3bf9b79f52f46f8a2af05899aeae447d4",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/kandev-run.e2e.1j0DItM3.log": "89ac64ab9ad9ac3fc4204ceaea5402a4d3daef769d56c9d4c416400458a708bc",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/fix/chromium/plan-download--plan-download-desktop.png": "9826fbd76c98aae7eb017422c236167bc0609c990ed68ef32fc6894e497dd750",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/fix/chromium/plan-download--plan-download-narrow.png": "33f2efc039539c02a77b514e4362f15794528f47ea87487b32bce6307c5e81c6",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/fix/chromium/plan-download--plan-fine-pointer-phone.png": "0d295ef3afab5a2ce0715b1059542a3372d4286a4bdd8962ae4f18e6f71a413b",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/fix/mobile-chrome/mobile-plan-toolbar-implement--plan-enabled.png": "be86eca613eb818a5008780444dbc28c2d68f9a4d9f3dbf8db8770305ce4c00c",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/fix/mobile-chrome/mobile-plan-toolbar-implement--plan-empty.png": "e84cbb8cc22a15aa1e4fd2cd0cdef79a1fd9a4ed222ba22227e0cd34c8a50961",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/fix/disabled.png": "a00cc6934d541ac825ccde642f91ed6b3e4184ae2e72c9d8452a59fdb1df683d"
    },
    "verdict": "pass",
    "resolution": "Added the missing capture flag and documented where to save each state. Reran the commands with --host --no-build on the unchanged local build.",
    "proof_environment": "local_simulated",
    "simulated_provider": true,
    "review": {
      "desktop/enabled": {
        "capture": "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/fix/chromium/plan-download--plan-download-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "At 1280px, the three existing actions stay together and Download works directly.",
        "visual_verdict": "pass",
        "visual": "The split frame stays beside the utility icons at the right edge of the fixed header."
      },
      "desktop/narrow": {
        "capture": "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/fix/chromium/plan-download--plan-download-narrow.png",
        "simplicity_verdict": "pass",
        "simplicity": "Tab brings each action into the 180px panel. Escape returns focus to the menu trigger.",
        "visual_verdict": "pass",
        "visual": "The row scrolls inside the panel. History has a visible focus outline at the end, with part of Implement scrolled out of view."
      },
      "phone/fine-pointer": {
        "capture": "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/fix/chromium/plan-download--plan-fine-pointer-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "At 375px, the same controls remain visible without opening another menu.",
        "visual_verdict": "pass",
        "visual": "The split frame aligns with the leading inset while the utility pair sits at the opposite edge."
      },
      "phone/enabled": {
        "capture": "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/fix/mobile-chrome/mobile-plan-toolbar-implement--plan-enabled.png",
        "simplicity_verdict": "pass",
        "simplicity": "At 390px, the primary action and menu are directly accessible. Escape returns focus to the trigger.",
        "visual_verdict": "pass",
        "visual": "The split frame starts at the left inset. The gap separates it from Download and History without wrapping."
      },
      "phone/empty": {
        "capture": "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/fix/mobile-chrome/mobile-plan-toolbar-implement--plan-empty.png",
        "simplicity_verdict": "pass",
        "simplicity": "Clearing the draft hides Implement. Undo restores it in the same row.",
        "visual_verdict": "pass",
        "visual": "At 390px, disabled Download and active History keep their positions. The editor stays below the fixed toolbar."
      },
      "phone/disabled": {
        "capture": "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/fix/disabled.png",
        "simplicity_verdict": "pass",
        "simplicity": "Implementation starts once. The action stays disabled on reload.",
        "visual_verdict": "pass",
        "visual": "At 390px the disabled frame keeps the same left inset as the enabled frame. The right icons remain distinct."
      }
    }
  },
  {
    "id": "plan-action-alignment",
    "attempt": 5,
    "revision": "a8fce01e6587dc81dd09bdbea0366df230e87819 with reverse tab coverage",
    "digest": "a96c51f1927a564476b802947162ed816bdca910636f29dcbfe52cffa03479fa",
    "observed": "CI left History partly outside the 180px panel on Tab. Locally, Shift+Tab left only 71% of Implement visible.",
    "evidence": [
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/kandev-run.e2e.DifuKU00.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/kandev-run.e2e.DifuKU00.log": "ad4ed8406bb0ab43158693c3cb776c0fc1b9b8da403cd45813c6d6196d7d6c32"
    },
    "verdict": "fail",
    "resolution": "Extended the existing narrow-panel case to check both tab directions after CI exposed a partial focus target."
  },
  {
    "id": "plan-action-alignment",
    "attempt": 6,
    "revision": "a8fce01e6587dc81dd09bdbea0366df230e87819 plus the focus fix",
    "digest": "9b3f5a14bbc60404d049cec876d019706ea8564940784b68012a158160a17bec",
    "observed": "All 14 browser tests passed. Each focused control was fully visible with Tab and Shift+Tab at 180px. The 11 header tests, lint and formatting checks passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/ci/local.log",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/ci/mobile-chrome.log",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/kandev-run.e2e.OjtC4jgj.log",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/ci/chromium.log",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/kandev-run.e2e.mjBfRf3R.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/ci/local.log": "a3033e21febd65317826069fcc012878c38577de5bedc744b95bfb03ad707cad",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/ci/mobile-chrome.log": "7cfb5572f6d091cf9c1ee1cc488cff50131424dc42b56acccad34a421dfe9e47",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/kandev-run.e2e.OjtC4jgj.log": "163ac57df633681996743cba783e95ccc80017838db0b3f08469c8d0093132f6",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/ci/chromium.log": "0990e6b908d9d0b6737349309ef390b8f2bd72e3b070b4a7d9ef4699bf1e8fd6",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/kandev-run.e2e.mjBfRf3R.log": "2e3674b035834672c9c5ee948924dad6e2834c7201ef28eca8b27a23c990da05",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/ci/chromium/plan-download--plan-download-desktop.png": "6328131b4dcb02938f95ac188cac0402a00cda1e214d6814c5fa8030e73fb959",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/ci/chromium/plan-download--plan-download-narrow.png": "33f2efc039539c02a77b514e4362f15794528f47ea87487b32bce6307c5e81c6",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/ci/chromium/plan-download--plan-fine-pointer-phone.png": "0d295ef3afab5a2ce0715b1059542a3372d4286a4bdd8962ae4f18e6f71a413b",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/ci/mobile-chrome/mobile-plan-toolbar-implement--plan-enabled.png": "be86eca613eb818a5008780444dbc28c2d68f9a4d9f3dbf8db8770305ce4c00c",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/ci/mobile-chrome/mobile-plan-toolbar-implement--plan-empty.png": "e84cbb8cc22a15aa1e4fd2cd0cdef79a1fd9a4ed222ba22227e0cd34c8a50961",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/ci/disabled.png": "a00cc6934d541ac825ccde642f91ed6b3e4184ae2e72c9d8452a59fdb1df683d"
    },
    "verdict": "pass",
    "resolution": "Scrolled focused actions into view in the overflowing row. Rebuilt the web app and reran both projects.",
    "proof_environment": "local_simulated",
    "simulated_provider": true,
    "review": {
      "desktop/enabled": {
        "capture": "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/ci/chromium/plan-download--plan-download-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "At 1280px, the three existing actions stay together and Download works directly.",
        "visual_verdict": "pass",
        "visual": "The split frame stays beside the utility icons at the right edge of the fixed header."
      },
      "desktop/narrow": {
        "capture": "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/ci/chromium/plan-download--plan-download-narrow.png",
        "simplicity_verdict": "pass",
        "simplicity": "Tab and Shift+Tab bring the full target into view. Enter opens History and Escape restores focus.",
        "visual_verdict": "pass",
        "visual": "The row scrolls inside the panel. History has a visible focus outline at the end, with part of Implement scrolled out of view."
      },
      "phone/fine-pointer": {
        "capture": "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/ci/chromium/plan-download--plan-fine-pointer-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "At 375px, the same controls remain visible without opening another menu.",
        "visual_verdict": "pass",
        "visual": "The split frame aligns with the leading inset while the utility pair sits at the opposite edge."
      },
      "phone/enabled": {
        "capture": "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/ci/mobile-chrome/mobile-plan-toolbar-implement--plan-enabled.png",
        "simplicity_verdict": "pass",
        "simplicity": "At 390px, the primary action and menu are directly accessible. Escape returns focus to the trigger.",
        "visual_verdict": "pass",
        "visual": "The split frame starts at the left inset. The gap separates it from Download and History without wrapping."
      },
      "phone/empty": {
        "capture": "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/ci/mobile-chrome/mobile-plan-toolbar-implement--plan-empty.png",
        "simplicity_verdict": "pass",
        "simplicity": "Clearing the draft hides Implement. Undo restores it in the same row.",
        "visual_verdict": "pass",
        "visual": "At 390px, disabled Download and active History keep their positions. The editor stays below the fixed toolbar."
      },
      "phone/disabled": {
        "capture": "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/ci/disabled.png",
        "simplicity_verdict": "pass",
        "simplicity": "Implementation starts once. The action stays disabled on reload.",
        "visual_verdict": "pass",
        "visual": "At 390px the disabled frame keeps the same left inset as the enabled frame. The right icons remain distinct."
      }
    }
  },
  {
    "id": "plan-action-alignment",
    "attempt": 7,
    "revision": "50bed2046ee369f6ad36eb3145ae773722d89a0c with the CI test correction",
    "digest": "978e70d1f2b8347f98185a2cb60b2888cbe2f9048996aff15702db3aebe884d7",
    "observed": "All 14 browser tests, 11 header tests, Kubernetes pin tests and workflow contract tests passed on the updated base. The build test rejected an invalid version in an isolated copy.",
    "evidence": [
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/pins/local.log",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/pins/negative.log",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/pins/pins-red.log",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/pins/mobile-chrome.log",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/kandev-run.e2e.5BwnN2yV.log",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/pins/chromium.log",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/kandev-run.e2e.5hcZaZIQ.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/pins/local.log": "09a90e88369f06e501e06ba1c3c966931950898896bea365039a4b7936aa3157",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/pins/negative.log": "49414cf9b31669c6f0f08df278ca20a98e8ba99bdbb2c451f5620922fa92a0cc",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/pins/pins-red.log": "41d19d7e0a380055446bb65a48977cab8bf6ac5c27b1639e4d3c93a76a8f0f87",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/pins/mobile-chrome.log": "cc753261865979d73e1f4d07ae1b2f6b9ec45122e339e47415c5ebc9c7ce1b52",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/kandev-run.e2e.5BwnN2yV.log": "b03656645fa25c49c53ed9f47d433cb009812480b8ab0dcebc8a7fc19d84bdc0",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/pins/chromium.log": "f0a68b1cd77b364b02130c029df91c28561e4ecf968e0a34f84ac76b3531f994",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/kandev-run.e2e.5hcZaZIQ.log": "71eb5acf3ef3e7e0a56b458c5e6db461812325a18e3493279e2e8b8f0eccea22",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/pins/chromium/plan-download--plan-download-desktop.png": "2d689afc8b7b93e12be46f8b988414bc05b9a245056a1d59666269b2f0fdcd39",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/pins/chromium/plan-download--plan-download-narrow.png": "7d1888160496b86c84b186fd4f93837614e4a1089580c23394f16b7434ac4c7b",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/pins/chromium/plan-download--plan-fine-pointer-phone.png": "0d295ef3afab5a2ce0715b1059542a3372d4286a4bdd8962ae4f18e6f71a413b",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/pins/mobile-chrome/mobile-plan-toolbar-implement--plan-enabled.png": "be86eca613eb818a5008780444dbc28c2d68f9a4d9f3dbf8db8770305ce4c00c",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/pins/mobile-chrome/mobile-plan-toolbar-implement--plan-empty.png": "e84cbb8cc22a15aa1e4fd2cd0cdef79a1fd9a4ed222ba22227e0cd34c8a50961",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/pins/disabled.png": "a00cc6934d541ac825ccde642f91ed6b3e4184ae2e72c9d8452a59fdb1df683d"
    },
    "verdict": "pass",
    "resolution": "After the build command changed on main, checked the version received by the backend build instead of matching the shell command text. Rebuilt stale test fixtures before rerunning the browser checks.",
    "proof_environment": "local_simulated",
    "simulated_provider": true,
    "review": {
      "desktop/enabled": {
        "capture": "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/pins/chromium/plan-download--plan-download-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "At 1280px, the three existing actions stay together and Download works directly.",
        "visual_verdict": "pass",
        "visual": "The split frame stays beside the utility icons at the right edge of the fixed header."
      },
      "desktop/narrow": {
        "capture": "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/pins/chromium/plan-download--plan-download-narrow.png",
        "simplicity_verdict": "pass",
        "simplicity": "Tab and Shift+Tab bring the full target into view. Enter opens History and Escape restores focus.",
        "visual_verdict": "pass",
        "visual": "The row scrolls inside the panel. History has a visible focus outline at the end, with part of Implement scrolled out of view."
      },
      "phone/fine-pointer": {
        "capture": "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/pins/chromium/plan-download--plan-fine-pointer-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "At 375px, the same controls remain visible without opening another menu.",
        "visual_verdict": "pass",
        "visual": "The split frame aligns with the leading inset while the utility pair sits at the opposite edge."
      },
      "phone/enabled": {
        "capture": "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/pins/mobile-chrome/mobile-plan-toolbar-implement--plan-enabled.png",
        "simplicity_verdict": "pass",
        "simplicity": "At 390px, the primary action and menu are directly accessible. Escape returns focus to the trigger.",
        "visual_verdict": "pass",
        "visual": "The split frame starts at the left inset. The gap separates it from Download and History without wrapping."
      },
      "phone/empty": {
        "capture": "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/pins/mobile-chrome/mobile-plan-toolbar-implement--plan-empty.png",
        "simplicity_verdict": "pass",
        "simplicity": "Clearing the draft hides Implement. Undo restores it in the same row.",
        "visual_verdict": "pass",
        "visual": "At 390px, disabled Download and active History keep their positions. The editor stays below the fixed toolbar."
      },
      "phone/disabled": {
        "capture": "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/pins/disabled.png",
        "simplicity_verdict": "pass",
        "simplicity": "Implementation starts once. The action stays disabled on reload.",
        "visual_verdict": "pass",
        "visual": "At 390px the disabled frame keeps the same left inset as the enabled frame. The right icons remain distinct."
      }
    }
  },
  {
    "id": "plan-action-alignment",
    "attempt": 8,
    "revision": "001c19094483ba6d825861bf6609b3c903ba1850 with the focused action geometry test",
    "digest": "d26f2387804b97bb1d93388e729e8dcb0ad06bf72c75ef8e3a43883169ed9982",
    "observed": "At a split button width of 122.359375px, Chromium reproduced the CI visibility ratio of 0.987165. The row check passed with 0.359375px rounding and failed with 1.359375px clipping. All 14 browser tests, 11 header tests, 8 pin tests and 28 workflow tests passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/shard9/local.log",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/kandev-run.e2e.L8pmwllB.log",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/kandev-run.e2e.JuSlQcnP.log",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/kandev-run.e2e.hlmff8Yo.log",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/shard9/mobile-chrome.log",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/kandev-run.e2e.9D5qGhkL.log",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/shard9/chromium.log",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/kandev-run.e2e.XUlRNvrT.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/shard9/local.log": "b20e999ffacfdd7f798b82436c6bff5005ae87dc09629b438065a2ebc947ba73",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/kandev-run.e2e.L8pmwllB.log": "7afecae095391dce0d3aeeb2625735270feafa726cb459dbb1920c42728fc7f5",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/kandev-run.e2e.JuSlQcnP.log": "d06608d3c20c107fd2b6d25ec354b0e7ff2c48305154c4ca53f6c167eecff686",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/kandev-run.e2e.hlmff8Yo.log": "b82787f482f157a50e7f485e6d55bfe625b1b2e107ab5d8b74e8ce4fdb0884d1",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/shard9/mobile-chrome.log": "a0dca0e52e95b21afe0a0f51c1474a19b3b16f4c472a23d14e56057778dd7b9a",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/kandev-run.e2e.9D5qGhkL.log": "4f5d5399dfb1b5bfd6495bfc0b86afeabfb3abf90cc498525f0fa468ce473ba9",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/shard9/chromium.log": "6c1a258f55f21292ec707d2af9996274e4a27776ed3682bba66353cfcbdd5103",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/kandev-run.e2e.XUlRNvrT.log": "85e97826d6b6c111171f695ef80e4f163f07ea63bef51ac87282deb87f43d74f",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/shard9/chromium/plan-download--plan-download-desktop.png": "4015616ae672436ead73686166e46580729dc999102d28a6a372a4133aba4065",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/shard9/chromium/plan-download--plan-download-narrow.png": "7d1888160496b86c84b186fd4f93837614e4a1089580c23394f16b7434ac4c7b",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/shard9/chromium/plan-download--plan-fine-pointer-phone.png": "0d295ef3afab5a2ce0715b1059542a3372d4286a4bdd8962ae4f18e6f71a413b",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/shard9/mobile-chrome/mobile-plan-toolbar-implement--plan-enabled.png": "be86eca613eb818a5008780444dbc28c2d68f9a4d9f3dbf8db8770305ce4c00c",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/shard9/mobile-chrome/mobile-plan-toolbar-implement--plan-empty.png": "e84cbb8cc22a15aa1e4fd2cd0cdef79a1fd9a4ed222ba22227e0cd34c8a50961",
      "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/shard9/disabled.png": "a00cc6934d541ac825ccde642f91ed6b3e4184ae2e72c9d8452a59fdb1df683d"
    },
    "verdict": "pass",
    "resolution": "Check each focused action against the scrollable row in both directions. Allow half a CSS pixel for scroll rounding. Check that the full row is in view and each button receives hits at its center.",
    "proof_environment": "local_simulated",
    "simulated_provider": true,
    "review": {
      "desktop/enabled": {
        "capture": "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/shard9/chromium/plan-download--plan-download-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "At 1280px, the three existing actions stay together and Download works directly.",
        "visual_verdict": "pass",
        "visual": "The split frame stays beside the utility icons at the right edge of the fixed header."
      },
      "desktop/narrow": {
        "capture": "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/shard9/chromium/plan-download--plan-download-narrow.png",
        "simplicity_verdict": "pass",
        "simplicity": "Tab and Shift+Tab bring the full target into view. Enter opens History and Escape restores focus.",
        "visual_verdict": "pass",
        "visual": "The row scrolls inside the panel. History has a visible focus outline at the end, with part of Implement scrolled out of view."
      },
      "phone/fine-pointer": {
        "capture": "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/shard9/chromium/plan-download--plan-fine-pointer-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "At 375px, the same controls remain visible without opening another menu.",
        "visual_verdict": "pass",
        "visual": "The split frame aligns with the leading inset while the utility pair sits at the opposite edge."
      },
      "phone/enabled": {
        "capture": "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/shard9/mobile-chrome/mobile-plan-toolbar-implement--plan-enabled.png",
        "simplicity_verdict": "pass",
        "simplicity": "At 390px, the primary action and menu are directly accessible. Escape returns focus to the trigger.",
        "visual_verdict": "pass",
        "visual": "The split frame starts at the left inset. The gap separates it from Download and History without wrapping."
      },
      "phone/empty": {
        "capture": "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/shard9/mobile-chrome/mobile-plan-toolbar-implement--plan-empty.png",
        "simplicity_verdict": "pass",
        "simplicity": "Clearing the draft hides Implement. Undo restores it in the same row.",
        "visual_verdict": "pass",
        "visual": "At 390px, disabled Download and active History keep their positions. The editor stays below the fixed toolbar."
      },
      "phone/disabled": {
        "capture": "~/.cache/kdev-control/runs/mobile-plan-4c2b030c/shard9/disabled.png",
        "simplicity_verdict": "pass",
        "simplicity": "Implementation starts once. The action stays disabled on reload.",
        "visual_verdict": "pass",
        "visual": "At 390px the disabled frame keeps the same left inset as the enabled frame. The right icons remain distinct."
      }
    }
  }
]
```
