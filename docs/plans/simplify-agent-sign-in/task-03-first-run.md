---
id: "03-first-run"
specification_version: 1
title: "Simplify the first-run agent step"
status: in_progress
wave: 2
depends_on:
  - "01-settings-groups"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-READINESS-OVERVIEW-001
  - REQ-AGENTS-READINESS-OVERVIEW-003
acceptance_criteria:
  - AC-AGENTS-READINESS-OVERVIEW-001.1
  - AC-AGENTS-READINESS-OVERVIEW-001.2
  - AC-AGENTS-READINESS-OVERVIEW-001.4
  - AC-AGENTS-READINESS-OVERVIEW-003.1
  - AC-AGENTS-READINESS-OVERVIEW-003.2
  - AC-AGENTS-READINESS-OVERVIEW-003.3
  - AC-AGENTS-READINESS-OVERVIEW-003.4
system_design:
  - ../../specs/agents/system-design/agent-readiness-overview.md
---

# Task 03: Simplify the first-run agent step

## Summary

First run shows Ready agents with their start model, then agents that need sign-in. Agents that are not installed move into a collapsed section.

## In scope

- Grouped keyed rows and the new title and description.
- Model label and existing setup fields for Ready agents only.
- Collapsed Install more agents section with a retained initiated row.
- Replace the No auth tooltip cases with the new behavior.

## Out of scope

- Model discovery, profile saves and later tour steps.
- A phone tour.

## Acceptance

- A signed-out agent has one Sign in button and no route to a failing model picker.
- Signing in reveals the model controls without losing another agent's unsaved edits.

## ASCII UI preview

```text
UI-03 first run, desktop and tablet
              Your agents
   You need one to start. Add more any time.
------------------------------------------------ scrolls
Ready
| (logo) Claude        Default (recommended) [v] |
Sign in to use
| (logo) Codex                         [Sign in] |
| (logo) Gemini                        [Sign in] |
> Install more agents
------------------------------------------------ fixed
                  =  .  .  .
[x Skip]                                [Next ->]
```

Phones do not show this tour. Their setup path is Settings. Covers
AC-AGENTS-READINESS-OVERVIEW-001.1, .2, .4 and 003.1 to .4.

See the [complete preview](plan.md#ascii-ui-preview).

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/lib/agent-readiness.ts",
    "apps/web/components/settings/agent-sign-in-action.tsx",
    "apps/web/components/onboarding/step-agents.tsx",
    "apps/web/components/onboarding/agent-setup-fields.tsx",
    "apps/web/components/onboarding-dialog.tsx",
    "apps/web/components/onboarding-dialog.test.tsx",
    "apps/web/e2e/tests/settings/onboarding-agent-setup.spec.ts",
    "apps/web/e2e/tests/settings/agent-setup-readiness.spec.ts",
    "apps/web/e2e/tests/settings/agent-setup-readiness-helpers.ts",
    "docs/public/use-kandev.md",
    "apps/web/src/locales/en/agents.json",
    "apps/web/src/locales/fr/agents.json",
    "apps/web/src/locales/ja/agents.json",
    "apps/web/src/locales/ko/agents.json",
    "apps/web/src/locales/pseudo/agents.json",
    "apps/web/src/locales/pt-pt/agents.json",
    "apps/web/src/locales/zh-cn/agents.json",
    "apps/web/src/locales/zh-hk/agents.json",
    "apps/web/src/locales/zh-tw/agents.json",
    "apps/web/src/locales/en/common.json",
    "apps/web/src/locales/fr/common.json",
    "apps/web/src/locales/ja/common.json",
    "apps/web/src/locales/ko/common.json",
    "apps/web/src/locales/pseudo/common.json",
    "apps/web/src/locales/pt-pt/common.json",
    "apps/web/src/locales/zh-cn/common.json",
    "apps/web/src/locales/zh-hk/common.json",
    "apps/web/src/locales/zh-tw/common.json"
  ],
  "scenarios": [
    {
      "id": "sign-in-keeps-draft",
      "ac": [
        "AC-AGENTS-READINESS-OVERVIEW-001.2",
        "AC-AGENTS-READINESS-OVERVIEW-001.4",
        "AC-AGENTS-READINESS-OVERVIEW-003.2",
        "AC-AGENTS-READINESS-OVERVIEW-003.3"
      ],
      "setup": "Mock is Ready with an unsaved model edit and Claude needs sign-in",
      "action": "Sign in to Claude, expand it, then choose Next",
      "expected": "Claude had no model controls before sign-in and has them after; Next saves the Mock edit",
      "check": "agent-setup-readiness.spec.ts",
      "risk": "high",
      "cadence": "early",
      "surfaces": [
        "desktop/first-run"
      ],
      "owner": "03-first-run"
    },
    {
      "id": "groups-and-install",
      "ac": [
        "AC-AGENTS-READINESS-OVERVIEW-001.1",
        "AC-AGENTS-READINESS-OVERVIEW-003.1",
        "AC-AGENTS-READINESS-OVERVIEW-003.4"
      ],
      "setup": "First with no installed agents, then with one installed and one installable",
      "action": "Open the step and start an installation",
      "expected": "The install section starts open only when none are installed, and the initiated row stays through its check",
      "check": "onboarding-agent-setup.spec.ts and agent-setup-readiness.spec.ts",
      "surfaces": [
        "desktop/first-run",
        "tablet/first-run"
      ],
      "owner": "03-first-run"
    }
  ]
}
```

## Verification

The highest risk is dropping unsaved model edits when agents refresh after
sign-in. `sign-in-keeps-draft` checks the saved profile through the API.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/onboarding-dialog.test.tsx components/onboarding/agent-setup-fields.test.tsx)
(cd apps/web && pnpm run typecheck && pnpm run i18n:check)
(cd apps/web && pnpm e2e:run --project agent-setup-readiness tests/settings/agent-setup-readiness.spec.ts)
(cd apps/web && pnpm e2e:run --project chromium --no-build tests/settings/onboarding-agent-setup.spec.ts)
node scripts/validate-public-docs.mjs
```

## Files likely touched

- `apps/web/lib/agent-readiness.ts`
- `apps/web/components/settings/agent-sign-in-action.tsx`
- `apps/web/components/onboarding/step-agents.tsx`
- `apps/web/components/onboarding/agent-setup-fields.tsx`
- `apps/web/components/onboarding-dialog.tsx`
- `apps/web/components/onboarding-dialog.test.tsx`
- `apps/web/e2e/tests/settings/onboarding-agent-setup.spec.ts`
- `apps/web/e2e/tests/settings/agent-setup-readiness.spec.ts`
- `apps/web/e2e/tests/settings/agent-setup-readiness-helpers.ts`
- `docs/public/use-kandev.md`
- `apps/web/src/locales/en/agents.json`
- `apps/web/src/locales/fr/agents.json`
- `apps/web/src/locales/ja/agents.json`
- `apps/web/src/locales/ko/agents.json`
- `apps/web/src/locales/pseudo/agents.json`
- `apps/web/src/locales/pt-pt/agents.json`
- `apps/web/src/locales/zh-cn/agents.json`
- `apps/web/src/locales/zh-hk/agents.json`
- `apps/web/src/locales/zh-tw/agents.json`
- `apps/web/src/locales/en/common.json`
- `apps/web/src/locales/fr/common.json`
- `apps/web/src/locales/ja/common.json`
- `apps/web/src/locales/ko/common.json`
- `apps/web/src/locales/pseudo/common.json`
- `apps/web/src/locales/pt-pt/common.json`
- `apps/web/src/locales/zh-cn/common.json`
- `apps/web/src/locales/zh-hk/common.json`
- `apps/web/src/locales/zh-tw/common.json`

## Dependencies

[Task 01](task-01-settings-groups.md) supplies the classifier, sign-in action and keyed groups.

## Risks

- The step refreshes agents after sign-in. Keep drafts keyed by profile identity.

## Parallelism

`sequential`

## Inputs

- [First run](../../specs/agents/system-design/agent-readiness-overview.md#first-run).
- [First-run setup design](../../specs/agents/system-design/first-run-agent-setup.md).

## Results

```json
[
  {
    "id": "sign-in-keeps-draft",
    "attempt": 1,
    "revision": "e2d84f654a0d21883f62eedc34e792f2a3c2d1ea+dirty",
    "digest": "176141e34337ce7e0dc3867f0d8c484180645a84eb4d424d9dba8fd36c5fe17e",
    "command": "cd apps/web && pnpm exec vitest run components/onboarding-dialog.test.tsx components/onboarding/agent-setup-fields.test.tsx; pnpm run typecheck && pnpm run i18n:check; E2E_PORT_OFFSET=17 pnpm e2e:run --project agent-setup-readiness --no-build tests/settings/agent-setup-readiness.spec.ts",
    "observed": "Desktop readiness 6/6 passes on final code, including keeps an unsaved model edit through first-run sign-in: Claude moves from Sign in to use to Ready, the unsaved Mock model edit survives Next and is saved once. Final onboarding 11/11 passes. Capture shows the expanded Ready row with model selector and CLI passthrough.",
    "evidence": [
      "tmp/task04-verify/40-final-readiness-and-task-desktop.log",
      "tmp/task04-verify/42-final-onboarding.log",
      "tmp/task04-verify/48-final-vitest.log",
      "tmp/signin-shots/firstrun-expanded.png"
    ],
    "sha256": {
      "tmp/signin-shots/firstrun-expanded.png": "fdd52c5a0e2d8a6b2d07542e36528de758835469d03a36049c27b80b825a8e81",
      "tmp/task04-verify/40-final-readiness-and-task-desktop.log": "dbacb0e2b0e5b3de596ff3cb6635bd751f6a50d21d9581561bd9b99267ca1d33",
      "tmp/task04-verify/42-final-onboarding.log": "05bbc2decba5437ef2fe0e822cb42c28f6f5fd331fb753707c0849c4982fbd87",
      "tmp/task04-verify/48-final-vitest.log": "5371e6d427f5e496d0141fffa2cea3ce858321a8fb655b953fcce10f50ba5ad9"
    },
    "verdict": "pass",
    "review": {
      "desktop/first-run": {
        "capture": "tmp/signin-shots/firstrun-expanded.png",
        "simplicity_verdict": "pass",
        "simplicity": "Ready Claude expands in place to model and passthrough controls; signed-out rows show only Sign in.",
        "visual_verdict": "pass",
        "visual": "Expanded fields stay inside the Ready card with readable labels, model summary and collapse chevron."
      }
    }
  },
  {
    "id": "groups-and-install",
    "attempt": 1,
    "revision": "e2d84f654a0d21883f62eedc34e792f2a3c2d1ea+dirty",
    "digest": "176141e34337ce7e0dc3867f0d8c484180645a84eb4d424d9dba8fd36c5fe17e",
    "command": "E2E_PORT_OFFSET=17 pnpm e2e:run --project chromium --no-build tests/settings/onboarding-agent-setup.spec.ts; pnpm e2e:run --project agent-setup-readiness --no-build tests/settings/agent-setup-readiness.spec.ts; ./tmp/capture-signin-shots.sh --no-build",
    "observed": "Onboarding 11/11 passes including first-run with no installed agents and tall/short catalog bounds; readiness tests cover the initiated install row through its check. Captures show the grouped first-run step at desktop and tablet, the expanded Ready row, and the open install section with no agents installed.",
    "evidence": [
      "tmp/task04-verify/42-final-onboarding.log",
      "tmp/task04-verify/40-final-readiness-and-task-desktop.log",
      "tmp/task04-verify/48-final-vitest.log",
      "tmp/signin-shots/firstrun-desktop.png",
      "tmp/signin-shots/firstrun-tablet.png",
      "tmp/signin-shots/firstrun-none-installed.png"
    ],
    "sha256": {
      "tmp/signin-shots/firstrun-desktop.png": "73b0a5864b13f0f65c1fe668f23d66dcc645dfafb1d773b412c4e52816f2e69a",
      "tmp/signin-shots/firstrun-none-installed.png": "75177bfadf294283c63d13feb67bdc0455bd81463a9bdd733794bc799df51933",
      "tmp/signin-shots/firstrun-tablet.png": "ab1d7b3b71b6ada0623151055136f564029234f677c31590ff9b8e488fef59e2",
      "tmp/task04-verify/40-final-readiness-and-task-desktop.log": "dbacb0e2b0e5b3de596ff3cb6635bd751f6a50d21d9581561bd9b99267ca1d33",
      "tmp/task04-verify/42-final-onboarding.log": "05bbc2decba5437ef2fe0e822cb42c28f6f5fd331fb753707c0849c4982fbd87",
      "tmp/task04-verify/48-final-vitest.log": "5371e6d427f5e496d0141fffa2cea3ce858321a8fb655b953fcce10f50ba5ad9"
    },
    "verdict": "pass",
    "review": {
      "desktop/first-run": {
        "capture": "tmp/signin-shots/firstrun-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Ready shows one agent with its model label; sign-in rows show one button; Install more agents stays collapsed when an agent is installed.",
        "visual_verdict": "pass",
        "visual": "Groups, logos, model label and footer actions match the first-run mock hierarchy; the no-installed capture opens the install section with install cards."
      },
      "tablet/first-run": {
        "capture": "tmp/signin-shots/firstrun-tablet.png",
        "simplicity_verdict": "pass",
        "simplicity": "The grouped step and collapsed install section remain in the same order at the 768px+ tablet width.",
        "visual_verdict": "pass",
        "visual": "The 900px capture keeps the dialog centered and fully contained with readable rows and fixed footer."
      }
    }
  }
]
```
