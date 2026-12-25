---
id: "04-e2e-docs-and-promotion"
specification_version: 1
title: "E2E coverage, public docs, and spec promotion"
status: done
wave: 4
depends_on:
  - "03-step-settings-form"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-002
  - REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-003
  - REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006
acceptance_criteria:
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-002.1
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-003.1
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.1
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.5
system_design:
  - ../../specs/tasks/system-design/workflow-move-step-overrides.md
---

# Task 04: E2E coverage, public docs, and spec promotion

## Summary

Prove the user flow end to end on desktop and mobile, document the new options,
and promote the specs once the implementation matches them.

## Scope

- Desktop scenario in `workflow-step-settings-move.spec.ts`. Open a target's
  options, expand **Step settings**, choose a different profile and model, and
  submit. Through backend polling, assert that the task entered the step on the
  new profile's session, that the session's model is the override, and that
  the workflow step definition did not change.
- Mobile scenario in `mobile-workflow-step-settings-move.spec.ts`. Open the
  same options through the Drawer, set Start agent to Off, and submit. Assert
  that no turn starts and that there is no horizontal overflow.
- Update `docs/public/tasks-and-workflows.md` (one-time step settings) and
  `docs/public/websocket-api.md` (the `entry_options` fields). In
  `docs/public/agent-communication.md`, note that `move_task_kandev` rejects
  them.
- Once every work order is done and the code matches, set the requirements to
  `active`, the system design to `current`, the ADR to `accepted`, and the
  plan to `implemented`.

## Exclusions

- Re-running the earlier move-overrides browser suite beyond the touched specs.

## Implementation acceptance

1. Both scenarios pass with retries disabled, or the environment gate is
   recorded with evidence, and the work order stays `in_progress`.
2. The public docs validator passes.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-5980.json",
    "apps/web/components/settings/workflow-session-config-rule-card.tsx",
    "apps/web/components/task/workflow-move-options.tsx",
    "apps/web/components/task/workflow-move-preview-footer.tsx",
    "apps/web/components/task/workflow-move-preview.tsx",
    "apps/web/components/task/workflow-move-step-settings-fields.tsx",
    "apps/web/components/task/workflow-move-step-settings-model.ts",
    "apps/web/components/task/workflow-move-step-settings.tsx",
    "apps/web/e2e/tests/workflow/mobile-workflow-step-move-overrides.spec.ts",
    "apps/web/e2e/tests/workflow/mobile-workflow-step-settings-move.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-step-move-overrides-helpers.ts",
    "apps/web/e2e/tests/workflow/workflow-step-settings-move-helpers.ts",
    "apps/web/e2e/tests/workflow/workflow-step-settings-move.spec.ts",
    "apps/web/lib/api/domains/workflow-move-preview-types.ts",
    "apps/web/lib/api/domains/workflow-move-session-overrides.ts",
    "docs/public/tasks-and-workflows.md"
  ],
  "scenarios": [
    {
      "id": "desktop-move",
      "ac": [
        "AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-002.1",
        "AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-003.1",
        "AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.1"
      ],
      "owner": "04-e2e-docs-and-promotion",
      "setup": "A task on a step with the seeded profile and a second Move QA profile",
      "action": "Open Move with options on desktop, choose the profile and Mock Smart, and move",
      "expected": "The session runs on Move QA with Mock Smart and the step definition is unchanged",
      "check": "Playwright chromium workflow-step-settings-move.spec.ts",
      "surfaces": ["desktop"]
    },
    {
      "id": "phone-move",
      "ac": [
        "AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.1",
        "AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.5"
      ],
      "owner": "04-e2e-docs-and-promotion",
      "setup": "The same task on a Pixel 5 viewport",
      "action": "Long-press next step, expand Step settings in the Drawer, and move with Start agent Off",
      "expected": "Controls are one column with 44-pixel targets and no horizontal overflow, and the agent stays idle",
      "check": "Playwright mobile-chrome mobile-workflow-step-settings-move.spec.ts",
      "surfaces": ["phone"]
    }
  ]
}
```

## Verification

Run from the repository root. Each scenario's log and capture are kept
in `~/.cache/kdev-control/runs/one-off-step-overrides/`.

```bash
(cd apps/web && pnpm run e2e:run --host -- --project=chromium --retries=0 tests/workflow/workflow-step-settings-move.spec.ts)
(cd apps/web && pnpm run e2e:run --host -- --project=mobile-chrome --retries=0 tests/workflow/mobile-workflow-step-settings-move.spec.ts)
node scripts/validate-public-docs.mjs
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
```

## Likely files

- `apps/web/e2e/tests/workflow/workflow-step-settings-move.spec.ts`
- `apps/web/e2e/tests/workflow/mobile-workflow-step-settings-move.spec.ts`
- `apps/web/e2e/tests/workflow/workflow-step-settings-move-helpers.ts`
- `docs/public/tasks-and-workflows.md`, `websocket-api.md`, and
  `agent-communication.md`
- The spec, ADR, and plan frontmatter

## Risks

- A second agent profile in E2E needs the mock agent seeded with two profiles.
  Reuse the existing workflow fixtures where possible.

## Results

```json
[
  {
    "id": "desktop-move",
    "attempt": 1,
    "revision": "d6156145114c plus uncommitted package conversion",
    "digest": "c76e894d5d0864bc60ec7a45112ecd41655e447ae8f8a08223c1076b682c521a",
    "observed": "The session runs on Move QA with Mock Smart and the step definition is unchanged. Every command exited 0: 1 Playwright tests passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/04-desktop-move.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/04-desktop-move.txt": "19990d4c27423e6236ef4739844135d04f3c433fc16d597a75167cf96c1ca1df",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/desktop-move.png": "f13d01cc476ec7cb63fd7eeb8ed9fab59d74dcb8a9369a05fcb424de52067aad"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/desktop-move.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Profile and model are the only changed controls and the count says 2 changed.",
        "visual": "Amber markers on both changed fields; the model menu was still open over the lower rows when captured, which is the picker's normal popover."
      }
    }
  },
  {
    "id": "phone-move",
    "attempt": 1,
    "revision": "d6156145114c plus uncommitted package conversion",
    "digest": "c76e894d5d0864bc60ec7a45112ecd41655e447ae8f8a08223c1076b682c521a",
    "observed": "Controls are one column with 44-pixel targets and no horizontal overflow, and the agent stays idle. Every command exited 0: 3 Playwright tests passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/04-phone-move.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/04-phone-move.txt": "93370cd6b0ede1126ad26e34a3680d1c636f3b7fd0bcb2d44cf0f3e471957772",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/drawer-phone.png": "21f5b1fc0ece6a8dcae7500141494c777a1aa93465375f3f15ead853d4bc1164"
    },
    "verdict": "pass",
    "review": {
      "phone": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/drawer-phone.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One column in the Drawer with Cancel and Move at the bottom.",
        "visual": "44-pixel targets, no horizontal overflow, readable copy, and a single changed marker."
      }
    }
  },
  {
    "id": "desktop-move",
    "attempt": 2,
    "revision": "29ddcc40ec7c",
    "digest": "4f9c0d16699be77cdd16b9e3cfb1f70b7a09ee5efb7eef425b76452236507f12",
    "observed": "The session runs on Move QA with Mock Smart and the step definition is unchanged. Every command exited 0: 1 Playwright tests passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/04-desktop-move-r3.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/04-desktop-move-r3.txt": "b5361faa53c645004286e2bf6a58eecf743f3fd5722b4534dee7f10792b4cb41",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/desktop-move.png": "f13d01cc476ec7cb63fd7eeb8ed9fab59d74dcb8a9369a05fcb424de52067aad"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/desktop-move.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Profile and model are the only changed controls and the count says 2 changed.",
        "visual": "Amber markers on both changed fields; the model menu was still open over the lower rows when captured, which is the picker's normal popover."
      }
    },
    "resolution": "The second review round changed shared move code: the atomic deferred-entry claim, routing for completing entries and prepared primaries, and the settled-submit gate. Every check of this scenario was rerun at 29ddcc40ec7c. The round changed no rendered layout, so the earlier reviewed capture still shows the current UI."
  },
  {
    "id": "phone-move",
    "attempt": 2,
    "revision": "29ddcc40ec7c",
    "digest": "4f9c0d16699be77cdd16b9e3cfb1f70b7a09ee5efb7eef425b76452236507f12",
    "observed": "Controls are one column with 44-pixel targets and no horizontal overflow, and the agent stays idle. Every command exited 0: 3 Playwright tests passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/04-phone-move-r3.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/04-phone-move-r3.txt": "4905472778272231787ce6be3a50c278ac4eceecd774e0302ca9d0d8ca072ca4",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/drawer-phone.png": "21f5b1fc0ece6a8dcae7500141494c777a1aa93465375f3f15ead853d4bc1164"
    },
    "verdict": "pass",
    "review": {
      "phone": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/drawer-phone.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One column in the Drawer with Cancel and Move at the bottom.",
        "visual": "44-pixel targets, no horizontal overflow, readable copy, and a single changed marker."
      }
    },
    "resolution": "The second review round changed shared move code: the atomic deferred-entry claim, routing for completing entries and prepared primaries, and the settled-submit gate. Every check of this scenario was rerun at 29ddcc40ec7c. The round changed no rendered layout, so the earlier reviewed capture still shows the current UI."
  },
  {
    "id": "desktop-move",
    "attempt": 3,
    "revision": "a326ba1b8d plus uncommitted work order 09 inputs",
    "digest": "5aac76e00139181d828216987f3094fe879d3a719888ae55322904ddb5f607d3",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun against the work order 09 changes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/04-desktop-move-r4.txt"
    ],
    "review": {
      "desktop": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/desktop-move.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Profile and model are the only changed controls and the count says 2 changed.",
        "visual": "Amber markers on both changed fields; the model menu was still open over the lower rows when captured, which is the picker's normal popover."
      }
    },
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/04-desktop-move-r4.txt": "cda6b03480b8451437faa131083dd70bcb50076c3e1ea520460d0476f26592a7",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/desktop-move.png": "f13d01cc476ec7cb63fd7eeb8ed9fab59d74dcb8a9369a05fcb424de52067aad"
    },
    "verdict": "pass",
    "resolution": "Work order 09 changed the linked requirements and system design and shared move inputs. Every check was rerun; the rendered layout these captures show did not change."
  },
  {
    "id": "phone-move",
    "attempt": 3,
    "revision": "a326ba1b8d plus uncommitted work order 09 inputs",
    "digest": "5aac76e00139181d828216987f3094fe879d3a719888ae55322904ddb5f607d3",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun against the work order 09 changes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/04-phone-move-r4.txt"
    ],
    "review": {
      "phone": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/drawer-phone.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One column in the Drawer with Cancel and Move at the bottom.",
        "visual": "44-pixel targets, no horizontal overflow, readable copy, and a single changed marker."
      }
    },
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/04-phone-move-r4.txt": "b2efee6ee9d9b39b85eb356e39455e12bc55cc03bd10ee9916b7c9dfbf5788f5",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/drawer-phone.png": "21f5b1fc0ece6a8dcae7500141494c777a1aa93465375f3f15ead853d4bc1164"
    },
    "verdict": "pass",
    "resolution": "Work order 09 changed the linked requirements and system design and shared move inputs. Every check was rerun; the rendered layout these captures show did not change."
  },
  {
    "id": "desktop-move",
    "attempt": 4,
    "revision": "ef7dccc936 plus the plan frontmatter fix",
    "digest": "bb0d243d3fc33b524b16b5518a53e4d67dccccb1a6c48350b0d07cd23ae9c48a",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after declaring the release highlight and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/04-desktop-move-fixup1.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/04-desktop-move-fixup1.txt": "7e38fda3133c71f62d4ba015092db54c354b3ebf7ca3fce0c6ba5354ab9839ba",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/desktop-move.png": "f13d01cc476ec7cb63fd7eeb8ed9fab59d74dcb8a9369a05fcb424de52067aad"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/desktop-move.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Profile and model are the only changed controls and the count says 2 changed.",
        "visual": "Amber markers on both changed fields; the model menu was still open over the lower rows when captured, which is the picker's normal popover."
      }
    },
    "resolution": "The release highlight .changelog/pr-5980.json became a declared input of this docs order. Every recorded check of this scenario was rerun on the current tree. No rendered UI changed, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "phone-move",
    "attempt": 4,
    "revision": "ef7dccc936 plus the plan frontmatter fix",
    "digest": "bb0d243d3fc33b524b16b5518a53e4d67dccccb1a6c48350b0d07cd23ae9c48a",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after declaring the release highlight and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/04-phone-move-fixup1.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/04-phone-move-fixup1.txt": "3621845355fb3997ef495e3dab13c680ec714ba51270c55365852e984593864d",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/drawer-phone.png": "21f5b1fc0ece6a8dcae7500141494c777a1aa93465375f3f15ead853d4bc1164"
    },
    "verdict": "pass",
    "review": {
      "phone": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/drawer-phone.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One column in the Drawer with Cancel and Move at the bottom.",
        "visual": "44-pixel targets, no horizontal overflow, readable copy, and a single changed marker."
      }
    },
    "resolution": "The release highlight .changelog/pr-5980.json became a declared input of this docs order. Every recorded check of this scenario was rerun on the current tree. No rendered UI changed, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "desktop-move",
    "attempt": 5,
    "revision": "169febb5f4 plus the PR review fixes",
    "digest": "69c5f37b09d0585ac2aeb7ccb83602c95e552398af8f98ba0ee44eda674f3ced",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after the PR review fixes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/04-desktop-move-fixup1-fixup2.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/04-desktop-move-fixup1-fixup2.txt": "ac0ee948985fed34ddeef63be2de07f7d2729db689d29d2ba7b3d5d470a57f29",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/desktop-move.png": "f13d01cc476ec7cb63fd7eeb8ed9fab59d74dcb8a9369a05fcb424de52067aad"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/desktop-move.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Profile and model are the only changed controls and the count says 2 changed.",
        "visual": "Amber markers on both changed fields; the model menu was still open over the lower rows when captured, which is the picker's normal popover."
      }
    },
    "resolution": "PR review fixes changed the system design and shared move inputs: an option-only change now also sends the predicted model and its other options, and Start agent's default keeps every other chosen setting. Every recorded check of this scenario was rerun on the fixed tree. The fixes changed values, not rendered layout, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "phone-move",
    "attempt": 5,
    "revision": "169febb5f4 plus the PR review fixes",
    "digest": "69c5f37b09d0585ac2aeb7ccb83602c95e552398af8f98ba0ee44eda674f3ced",
    "observed": "Same outcome as the previous attempt. Every recorded check of this scenario was rerun after the PR review fixes and passed.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/04-phone-move-fixup1-fixup2.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/04-phone-move-fixup1-fixup2.txt": "c1181534972d86cc2398c2ef3e802fb877214b2bcd5a783f207debc98b6ebd04",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/drawer-phone.png": "21f5b1fc0ece6a8dcae7500141494c777a1aa93465375f3f15ead853d4bc1164"
    },
    "verdict": "pass",
    "review": {
      "phone": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/drawer-phone.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One column in the Drawer with Cancel and Move at the bottom.",
        "visual": "44-pixel targets, no horizontal overflow, readable copy, and a single changed marker."
      }
    },
    "resolution": "PR review fixes changed the system design and shared move inputs: an option-only change now also sends the predicted model and its other options, and Start agent's default keeps every other chosen setting. Every recorded check of this scenario was rerun on the fixed tree. The fixes changed values, not rendered layout, so the earlier reviewed captures still show the current UI."
  },
  {
    "id": "desktop-move",
    "attempt": 6,
    "revision": "ce9ca82052",
    "digest": "ccf192b2e51b288e465e3e5d057a46023f67d36e1378ef1109f31f785502aca4",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/04-desktop-move-fixup5.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/04-desktop-move-fixup5.txt": "35bfe6e46f968da79eb24e330e2a90856d91ee3c9190ef212351f7e3b99f7d31",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/desktop-move.png": "f13d01cc476ec7cb63fd7eeb8ed9fab59d74dcb8a9369a05fcb424de52067aad"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/desktop-move.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Profile and model are the only changed controls and the count says 2 changed.",
        "visual": "Amber markers on both changed fields; the model menu was still open over the lower rows when captured, which is the picker's normal popover."
      }
    },
    "resolution": "Reran after the PR review fixes changed the linked specifications and inputs, including deferring the override profile executor check when no executor is selected."
  },
  {
    "id": "phone-move",
    "attempt": 6,
    "revision": "ce9ca82052",
    "digest": "ccf192b2e51b288e465e3e5d057a46023f67d36e1378ef1109f31f785502aca4",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/04-phone-move-fixup5.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/04-phone-move-fixup5.txt": "d3861b55e2080174b0bd25a7f350a4dff738ebdc0438f363fe395b86d28196ef",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/drawer-phone.png": "21f5b1fc0ece6a8dcae7500141494c777a1aa93465375f3f15ead853d4bc1164"
    },
    "verdict": "pass",
    "review": {
      "phone": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/drawer-phone.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One column in the Drawer with Cancel and Move at the bottom.",
        "visual": "44-pixel targets, no horizontal overflow, readable copy, and a single changed marker."
      }
    },
    "resolution": "Reran after the PR review fixes changed the linked specifications and inputs, including deferring the override profile executor check when no executor is selected."
  },
  {
    "id": "desktop-move",
    "attempt": 7,
    "revision": "49984bcabe",
    "digest": "bb7f5f3e6a5de3634e3ab612eac19e3d867d570fdef9206798e7febbde281950",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/04-desktop-move-fixup7.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/04-desktop-move-fixup7.txt": "5fc958d96e13e76796fe430c27cb7749fa81f4551bdd941d9cf18593f893aa2a",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/desktop-move.png": "f13d01cc476ec7cb63fd7eeb8ed9fab59d74dcb8a9369a05fcb424de52067aad"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/desktop-move.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Profile and model are the only changed controls and the count says 2 changed.",
        "visual": "Amber markers on both changed fields; the model menu was still open over the lower rows when captured, which is the picker's normal popover."
      }
    },
    "resolution": "Reran after merging main, which brought per-conversation session settings (#6037); the move overrides now resolve through its shared configuration resolver."
  },
  {
    "id": "phone-move",
    "attempt": 7,
    "revision": "49984bcabe",
    "digest": "bb7f5f3e6a5de3634e3ab612eac19e3d867d570fdef9206798e7febbde281950",
    "observed": "The scenario's recorded checks pass again at this revision with the same observed behavior as the previous attempt.",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/04-phone-move-fixup7.txt"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/04-phone-move-fixup7.txt": "f5a15cacf3334d6c858b5500094a030ed8e8ab1db6021e4c3cbe705f6c33325c",
      "/home/user/.cache/kdev-control/runs/one-off-step-overrides/drawer-phone.png": "21f5b1fc0ece6a8dcae7500141494c777a1aa93465375f3f15ead853d4bc1164"
    },
    "verdict": "pass",
    "review": {
      "phone": {
        "capture": "/home/user/.cache/kdev-control/runs/one-off-step-overrides/drawer-phone.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One column in the Drawer with Cancel and Move at the bottom.",
        "visual": "44-pixel targets, no horizontal overflow, readable copy, and a single changed marker."
      }
    },
    "resolution": "Reran after merging main, which brought per-conversation session settings (#6037); the move overrides now resolve through its shared configuration resolver."
  }
]
```
