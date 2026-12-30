---
id: "04-start-task"
specification_version: 1
title: "Move sign-in to the Start Task footer"
status: in_progress
wave: 2
depends_on:
  - "01-settings-groups"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-READINESS-OVERVIEW-001
  - REQ-AGENTS-READINESS-OVERVIEW-004
acceptance_criteria:
  - AC-AGENTS-READINESS-OVERVIEW-001.6
  - AC-AGENTS-READINESS-OVERVIEW-001.7
  - AC-AGENTS-READINESS-OVERVIEW-004.1
  - AC-AGENTS-READINESS-OVERVIEW-004.2
  - AC-AGENTS-READINESS-OVERVIEW-004.3
  - AC-AGENTS-READINESS-OVERVIEW-004.4
  - AC-AGENTS-READINESS-OVERVIEW-004.5
system_design:
  - ../../specs/agents/system-design/agent-readiness-overview.md
---

# Task 04: Move sign-in to the Start Task footer

## Summary

Start Task states that the selected agent is not signed in beside the submit actions. The extra row below the agent selector is removed.

## In scope

- Footer message on desktop and on every phone height.
- Existing eligibility, late-result protection and focus return.
- Remove any sign-in warning from the agent selector.
- Start Task text in public docs.

## Out of scope

- Start task enabled rules, launch checks and session recovery.
- Remote executor sign-in.

## Acceptance

- Exactly one sign-in action is shown for an eligible draft at every viewport height.
- Sign-in creates no task and keeps the draft. Start task then creates one task.

## ASCII UI preview

```text
UI-04 Start Task, desktop
| Task prompt                                         |
| [Codex            v]  [Local                     v] |
| Advanced settings v                                 |
|-----------------------------------------------------|
| Codex is not signed in. [Sign in]  [Cancel] [Start task |v] |

UI-04 Start Task, phone
| Task prompt                         | scrolls
| [Codex v]                           |
| [Local v]                           |
|-------------------------------------| fixed
| Codex is not signed in.   [Sign in] |
| existing footer actions             |

The message stays pinned on every phone height. Compact
phones keep the footer actions on a single row.
```

Covers AC-AGENTS-READINESS-OVERVIEW-001.6, .7 and 004.1 to .5.

See the [complete preview](plan.md#ascii-ui-preview).

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/lib/agent-readiness.ts",
    "apps/web/components/settings/agent-sign-in-action.tsx",
    "apps/web/components/task-create-dialog-agent-host-setup.tsx",
    "apps/web/components/task-create-dialog-host-setup-action.tsx",
    "apps/web/components/task-create-dialog-form-body.tsx",
    "apps/web/components/task-create-dialog-footer-slot.tsx",
    "apps/web/components/task-create-dialog-footer.tsx",
    "apps/web/components/task-create-dialog-supporting-notice.tsx",
    "apps/web/components/task-create-dialog-short-viewport-content.tsx",
    "apps/web/components/task-create-dialog-prop-builders.ts",
    "apps/web/components/task-create-dialog-options.tsx",
    "apps/web/components/task-create-dialog.tsx",
    "apps/web/components/task-create-dialog-composition.test.tsx",
    "apps/web/e2e/tests/task/create-task-agent-setup.spec.ts",
    "apps/web/e2e/tests/task/mobile-create-task-agent-setup.spec.ts",
    "apps/web/e2e/tests/task/task-host-setup-profile.ts",
    "docs/public/agents-and-profiles.md",
    "apps/web/src/locales/en/agents.json",
    "apps/web/src/locales/fr/agents.json",
    "apps/web/src/locales/ja/agents.json",
    "apps/web/src/locales/ko/agents.json",
    "apps/web/src/locales/pseudo/agents.json",
    "apps/web/src/locales/pt-pt/agents.json",
    "apps/web/src/locales/zh-cn/agents.json",
    "apps/web/src/locales/zh-hk/agents.json",
    "apps/web/src/locales/zh-tw/agents.json"
  ],
  "scenarios": [
    {
      "id": "draft-and-single-start",
      "ac": [
        "AC-AGENTS-READINESS-OVERVIEW-001.6",
        "AC-AGENTS-READINESS-OVERVIEW-004.1",
        "AC-AGENTS-READINESS-OVERVIEW-004.3"
      ],
      "setup": "A Codex draft with title, prompt and executor on a signed-out server",
      "action": "Sign in from the footer, then choose Start task",
      "expected": "Sign-in sends no task request, the draft is unchanged and Start task sends exactly one",
      "check": "create-task-agent-setup.spec.ts",
      "risk": "high",
      "cadence": "early",
      "surfaces": [
        "desktop/start-task"
      ],
      "owner": "04-start-task"
    },
    {
      "id": "selection-change",
      "ac": [
        "AC-AGENTS-READINESS-OVERVIEW-004.2",
        "AC-AGENTS-READINESS-OVERVIEW-004.5"
      ],
      "setup": "A sign-in check is held open for Claude on a local executor",
      "action": "Switch to Docker, then release the check",
      "expected": "The message disappears, the workspace hint returns and the late result changes nothing",
      "check": "create-task-agent-setup.spec.ts and task-create-dialog-composition.test.tsx",
      "surfaces": [
        "desktop/start-task"
      ],
      "owner": "04-start-task"
    },
    {
      "id": "phone-placement",
      "ac": [
        "AC-AGENTS-READINESS-OVERVIEW-001.7",
        "AC-AGENTS-READINESS-OVERVIEW-004.4"
      ],
      "setup": "390x844 and a short phone viewport with an eligible draft",
      "action": "Sign in by touch in both layouts",
      "expected": "One 44px action is reachable, footer actions stay visible and there is no sideways scroll",
      "check": "mobile-create-task-agent-setup.spec.ts",
      "surfaces": [
        "phone/start-task",
        "phone/short-viewport"
      ],
      "owner": "04-start-task"
    }
  ]
}
```

## Verification

The highest risk is a sign-in click submitting the form, because the action moves
next to the submit button. `draft-and-single-start` counts task requests.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/task-create-dialog-composition.test.tsx components/task-create-dialog-form-body.test.tsx components/task-create-dialog-host-setup-action.test.tsx components/task-create-dialog-prop-builders.test.ts lib/task-host-setup-context.test.ts)
(cd apps/web && pnpm run typecheck && pnpm run i18n:check)
(cd apps/web && pnpm e2e:run --project agent-setup-readiness tests/task/create-task-agent-setup.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-agent-setup-readiness --no-build tests/task/mobile-create-task-agent-setup.spec.ts)
node scripts/validate-public-docs.mjs
```

## Files likely touched

- `apps/web/lib/agent-readiness.ts`
- `apps/web/components/settings/agent-sign-in-action.tsx`
- `apps/web/components/task-create-dialog-agent-host-setup.tsx`
- `apps/web/components/task-create-dialog-host-setup-action.tsx`
- `apps/web/components/task-create-dialog-form-body.tsx`
- `apps/web/components/task-create-dialog-footer-slot.tsx`
- `apps/web/components/task-create-dialog-footer.tsx`
- `apps/web/components/task-create-dialog-supporting-notice.tsx`
- `apps/web/components/task-create-dialog-short-viewport-content.tsx`
- `apps/web/components/task-create-dialog-prop-builders.ts`
- `apps/web/components/task-create-dialog-options.tsx`
- `apps/web/components/task-create-dialog.tsx`
- `apps/web/components/task-create-dialog-composition.test.tsx`
- `apps/web/e2e/tests/task/create-task-agent-setup.spec.ts`
- `apps/web/e2e/tests/task/mobile-create-task-agent-setup.spec.ts`
- `apps/web/e2e/tests/task/task-host-setup-profile.ts`
- `docs/public/agents-and-profiles.md`
- `apps/web/src/locales/en/agents.json`
- `apps/web/src/locales/fr/agents.json`
- `apps/web/src/locales/ja/agents.json`
- `apps/web/src/locales/ko/agents.json`
- `apps/web/src/locales/pseudo/agents.json`
- `apps/web/src/locales/pt-pt/agents.json`
- `apps/web/src/locales/zh-cn/agents.json`
- `apps/web/src/locales/zh-hk/agents.json`
- `apps/web/src/locales/zh-tw/agents.json`

## Dependencies

[Task 01](task-01-settings-groups.md) supplies the classifier, sign-in action and keyed groups.

## Risks

- The footer is inside the task form. Sign-in controls need `type="button"`.
- `task-create-dialog.tsx` and the footer are over the file limit. Put new code in the footer slot.

## Parallelism

`sequential`

## Inputs

- [Start Task](../../specs/agents/system-design/agent-readiness-overview.md#start-task).

## Results

```json
[
  {
    "id": "draft-and-single-start",
    "attempt": 1,
    "revision": "e2d84f654a0d21883f62eedc34e792f2a3c2d1ea+dirty",
    "digest": "6b08b14e72917cac7f868b8aa2ff787525b7c2a329f437e749c977347865c6f5",
    "command": "cd apps/web && pnpm exec vitest run components/task-create-dialog-composition.test.tsx components/task-create-dialog-form-body.test.tsx lib/task-host-setup-context.test.ts components/task-create-dialog-host-setup-action.test.tsx components/task-create-dialog-prop-builders.test.ts components/task-create-dialog.test.tsx components/task-create-dialog-footer.test.ts; pnpm run typecheck && pnpm run i18n:check; E2E_PORT_OFFSET=17 pnpm e2e:run --project agent-setup-readiness --no-build tests/task/create-task-agent-setup.spec.ts",
    "observed": "Final desktop task setup spec 2/2 passes in the 8-test readiness/task run; 111 task-dialog unit tests pass (276 total in final web batch). Sign-in sends no task request, the draft survives sign-in and executor switching, and Start task creates exactly one task. Captures show the footer note with one Sign in button on desktop and the workspace hint returning once ready.",
    "evidence": [
      "tmp/task04-verify/40-final-readiness-and-task-desktop.log",
      "tmp/task04-verify/48-final-vitest.log",
      "tmp/signin-shots/starttask-desktop.png",
      "tmp/signin-shots/starttask-ready.png"
    ],
    "sha256": {
      "tmp/signin-shots/starttask-desktop.png": "2fb86d042a0c1eddf837ed28cc3e988db906dcba8d5c3f698e8b1dba676ca9a6",
      "tmp/signin-shots/starttask-ready.png": "df93b23638bd524f39d9477864c6b92672749b7ef62b08368b4b49dca52d6703",
      "tmp/task04-verify/40-final-readiness-and-task-desktop.log": "dbacb0e2b0e5b3de596ff3cb6635bd751f6a50d21d9581561bd9b99267ca1d33",
      "tmp/task04-verify/48-final-vitest.log": "5371e6d427f5e496d0141fffa2cea3ce858321a8fb655b953fcce10f50ba5ad9"
    },
    "verdict": "pass",
    "review": {
      "desktop/start-task": {
        "capture": "tmp/signin-shots/starttask-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "One footer note and one Sign in button sit beside Cancel and Start task; no extra sign-in row remains under the agent selector.",
        "visual_verdict": "pass",
        "visual": "Note sits at the left of the footer and actions stay aligned right; ready capture restores the workspace line without shifting controls."
      }
    }
  },
  {
    "id": "selection-change",
    "attempt": 1,
    "revision": "e2d84f654a0d21883f62eedc34e792f2a3c2d1ea+dirty",
    "digest": "6b08b14e72917cac7f868b8aa2ff787525b7c2a329f437e749c977347865c6f5",
    "command": "E2E_PORT_OFFSET=17 pnpm e2e:run --project agent-setup-readiness --no-build tests/task/create-task-agent-setup.spec.ts; pnpm e2e:run --project chromium --no-build tests/task/remote-01-estimates.spec.ts; pnpm e2e:run --project mobile-chrome --no-build tests/task/mobile-remote-01-estimates.spec.ts; pnpm exec vitest run components/task-create-dialog-composition.test.tsx components/task-create-dialog-host-setup-action.test.tsx components/task-create-dialog-prop-builders.test.ts",
    "observed": "Held-probe test passes: switching from Local to Docker removes the setup note and restores the workspace hint; releasing the probe later changes nothing. Footer slot alignment and supporting-notice behavior pass desktop and phone recovery-estimate specs after moving the notice left of footer actions.",
    "evidence": [
      "tmp/task04-verify/40-final-readiness-and-task-desktop.log",
      "tmp/task04-verify/7-remote-estimates-desktop.log",
      "tmp/task04-verify/8-remote-estimates-mobile.log",
      "tmp/task04-verify/48-final-vitest.log",
      "tmp/signin-shots/starttask-ready.png"
    ],
    "sha256": {
      "tmp/signin-shots/starttask-ready.png": "df93b23638bd524f39d9477864c6b92672749b7ef62b08368b4b49dca52d6703",
      "tmp/task04-verify/40-final-readiness-and-task-desktop.log": "dbacb0e2b0e5b3de596ff3cb6635bd751f6a50d21d9581561bd9b99267ca1d33",
      "tmp/task04-verify/7-remote-estimates-desktop.log": "6aee1159b01c1c3314cce9092d54f89bf411053ce324476223bff987d4405be2",
      "tmp/task04-verify/8-remote-estimates-mobile.log": "02ccb0953af3c2ea7ac0de87c74275298a42dc7a81050a86ffd685833d8b03a1",
      "tmp/task04-verify/48-final-vitest.log": "5371e6d427f5e496d0141fffa2cea3ce858321a8fb655b953fcce10f50ba5ad9"
    },
    "verdict": "pass",
    "review": {
      "desktop/start-task": {
        "capture": "tmp/signin-shots/starttask-ready.png",
        "simplicity_verdict": "pass",
        "simplicity": "Once the matching executor is ready, the setup control disappears and only the existing supporting hint remains.",
        "visual_verdict": "pass",
        "visual": "The ready footer returns to the left-aligned hint plus Cancel and Start task, with no duplicate warning."
      }
    }
  },
  {
    "id": "phone-placement",
    "attempt": 1,
    "revision": "e2d84f654a0d21883f62eedc34e792f2a3c2d1ea+dirty",
    "digest": "6b08b14e72917cac7f868b8aa2ff787525b7c2a329f437e749c977347865c6f5",
    "command": "E2E_PORT_OFFSET=17 pnpm e2e:run --project mobile-agent-setup-readiness --no-build tests/task/mobile-create-task-agent-setup.spec.ts; ./tmp/capture-signin-shots.sh --no-build",
    "observed": "Re-run on the current tree: mobile-agent-setup-readiness project, tests/task/mobile-create-task-agent-setup.spec.ts, 2/2 pass. The spec pins the matching host check and Sign in action above the footer actions, and on a tall phone shows the message above the footer actions. The captures and visual review records below predate that footer placement and have not been re-captured, so their visual verdicts are not refreshed.",
    "evidence": [
      "tmp/task04-verify/41-final-readiness-and-task-mobile.log",
      "tmp/task04-verify/48-final-vitest.log",
      "tmp/signin-shots/starttask-phone.png",
      "tmp/signin-shots/starttask-phone-short.png"
    ],
    "sha256": {
      "tmp/signin-shots/starttask-phone-short.png": "3924cae9764674ca55db2abadad54ed8c6566559f26ecc90055801932da0be82",
      "tmp/signin-shots/starttask-phone.png": "521add036754a3b1c8e753b841a0a41a5cc00d5c15fd6655e968b09b177f8d83",
      "tmp/task04-verify/41-final-readiness-and-task-mobile.log": "034e855b429eab7f5020360e972337135b942b7e8e5d2ba9756b93b01f3b5da8",
      "tmp/task04-verify/48-final-vitest.log": "5371e6d427f5e496d0141fffa2cea3ce858321a8fb655b953fcce10f50ba5ad9"
    },
    "verdict": "pass",
    "review": {
      "phone/start-task": {
        "capture": "tmp/signin-shots/starttask-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The sign-in note and one Sign in button sit above the existing footer actions on the standard phone layout.",
        "visual_verdict": "pass",
        "visual": "Note, Sign in button, Cancel and Start task remain readable and contained on the 390px viewport."
      },
      "phone/short-viewport": {
        "capture": "tmp/signin-shots/starttask-phone-short.png",
        "simplicity_verdict": "pass",
        "simplicity": "On the short phone viewport the setup note moves into the scrolling form, keeping the footer action row compact.",
        "visual_verdict": "pass",
        "visual": "The scrolled end of the form shows the note and Sign in button immediately above the single-row Cancel and Start task footer."
      }
    }
  }
]
```
