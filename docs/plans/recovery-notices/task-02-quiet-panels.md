---
id: "02-quiet-panels"
specification_version: 1
title: "Quiet the dependent panels"
status: done
wave: 2
depends_on: ["01-compact-notice"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-RECOVERY-NOTICE-003
acceptance_criteria:
  - AC-AGENTS-RECOVERY-NOTICE-003.1
  - AC-AGENTS-RECOVERY-NOTICE-003.2
  - AC-AGENTS-RECOVERY-NOTICE-003.3
system_design:
  - ../../specs/agents/system-design/recovery-notices.md
---

# Task 02: Quiet the dependent panels

## Summary

Files, Changes and terminal panels show one muted sentence while a visible notice
owns the same failure. Independent workspace failures keep their own controls.

## In scope

- The owned branch of `WorkspaceUnavailable` and its content kind.
- Removal of the reveal link and callbacks that lose their last caller.
- `docs/public/sessions-and-review.md` text about View recovery.

## Out of scope

- Correlation rules, workspace restoration and Retry.

## Acceptance

- A dependent panel shows only its sentence and changes without a reload.
- An independent failure still shows its cause, details and Retry.

## ASCII UI preview

See the [full preview](plan.md#ascii-ui-preview) for the required structure and criteria.

```text
UI-08 (before): Files, Changes or terminal
  | ! Workspace unavailable                 |
  |   This session did not finish setting   |
  |   up its workspace.                     |
  |   View recovery                         |

UI-08 (after): desktop panel and phone tab
  | Files appear when the session resumes.  |   <- muted text only
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/task/task-launch-error-context.test.tsx",
    "apps/web/components/task/terminal-panel.test.tsx",
    "apps/web/components/task/terminal-panel.tsx",
    "apps/web/components/task/workspace-unavailable.tsx",
    "apps/web/components/task/workspace-unavailable.test.tsx",
    "apps/web/components/task/file-browser-load-state.tsx",
    "apps/web/components/task/file-browser-load-state.test.tsx",
    "apps/web/components/task/file-browser-content-area.tsx",
    "apps/web/components/task/task-changes-panel.tsx",
    "apps/web/components/task/changes-panel-body.tsx",
    "apps/web/components/task/shell-terminal.tsx",
    "apps/web/components/task/passthrough-terminal.tsx",
    "apps/web/components/task/task-launch-error-context.tsx",
    "apps/web/e2e/helpers/automatic-recovery-owner.ts",
    "apps/web/e2e/tests/session/completed-workspace-restoration.spec.ts",
    "apps/web/e2e/tests/session/mobile-workspace-unavailable-recovery.spec.ts",
    "apps/web/e2e/tests/session/session-error-recovery-ui.spec.ts",
    "apps/web/e2e/tests/session/mobile-session-error-recovery-ui.spec.ts",
    "docs/public/sessions-and-review.md",
    "apps/web/src/locales/en/chat.json",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/fr/chat.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/chat.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/chat.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pseudo/chat.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pt-pt/chat.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/chat.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-hk/chat.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/chat.json",
    "apps/web/src/locales/zh-tw/task.json"
  ],
  "scenarios": [
    {
      "id": "owned-panel",
      "ac": [
        "AC-AGENTS-RECOVERY-NOTICE-003.1",
        "AC-AGENTS-RECOVERY-NOTICE-003.3"
      ],
      "owner": "02-quiet-panels",
      "setup": "A failed session with a visible notice and correlated Files, Changes and terminal failures",
      "action": "Open each panel, then restore the workspace",
      "expected": "Each panel shows one muted sentence without link or alert, and then its content",
      "check": "session-error-recovery-ui.spec.ts and mobile-session-error-recovery-ui.spec.ts",
      "surfaces": [
        "desktop",
        "phone"
      ]
    },
    {
      "id": "independent-panel",
      "ac": [
        "AC-AGENTS-RECOVERY-NOTICE-003.2"
      ],
      "owner": "02-quiet-panels",
      "setup": "A workspace restore failure without a session owner",
      "action": "Open Files and choose Retry",
      "expected": "The cause, details and Retry remain and Retry runs once",
      "check": "completed-workspace-restoration.spec.ts and mobile-workspace-unavailable-recovery.spec.ts",
      "surfaces": [
        "desktop",
        "phone"
      ]
    }
  ]
}
```

## Verification

Run from the repository root. Write the failing tests first. Unset inherited
`KANDEV_FEATURES_*` variables before browser runs. Compare each capture with the
preview on both surfaces.

```bash
(cd apps && pnpm --filter @kandev/web exec vitest run components/task/workspace-unavailable.test.tsx components/task/file-browser-load-state.test.tsx)
(cd apps && pnpm --filter @kandev/web run typecheck)
(cd apps && pnpm --filter @kandev/web run lint)
(cd apps && pnpm --filter @kandev/web run i18n:check)
(cd apps && pnpm --filter @kandev/web run i18n:ratchet)
(cd apps/web && pnpm e2e:run tests/session/session-error-recovery-ui.spec.ts tests/session/completed-workspace-restoration.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/session/mobile-session-error-recovery-ui.spec.ts tests/session/mobile-workspace-unavailable-recovery.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- The files in the scenario inputs.
- Callers of `revealSessionRecovery`

## Dependencies

Task 01 provides the notice.

## Risks

- Hiding an independent failure would remove its only Retry. Keep the existing owner and visibility checks.

## Parallelism

`sequential`

## Inputs

- The listed criteria, their system design and this preview.
- `ProviderQuotaRecoveryBar` and `AutomaticHandoffRow` as shipped patterns.
- `apps/web/LOCALIZATION.md`, `apps/web/UI-COMPONENTS.md` and `/mobile-parity`.

## Results

```json
[
  {
    "id": "owned-panel",
    "attempt": 1,
    "revision": "139d5c9a5fdfd833879398ab167c4bbac05c8d08",
    "digest": "4667fef73ba315f903d710f76c9e704a938f1d18b7cc095dcf04d4a8ddbbe45b",
    "command": "cd apps/web && pnpm e2e:run --host <spec> (desktop), plus --project mobile-chrome <mobile spec> (phone)",
    "observed": "Owned panels showed one sentence and changed without reload.",
    "evidence": [
      "~/.cache/kdev-control/runs/recovery-notices/receipt-desktop.log",
      "~/.cache/kdev-control/runs/recovery-notices/receipt-mobile.log",
      "~/.cache/kdev-control/runs/recovery-notices/pr/stopped-desktop.png",
      "~/.cache/kdev-control/runs/recovery-notices/panel-phone.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/recovery-notices/receipt-desktop.log": "226ee8a52bdd43b51ccbbc87db6079fc35de8a5376fd3af1c11c02a6d52fc2d5",
      "~/.cache/kdev-control/runs/recovery-notices/receipt-mobile.log": "4c3b6dd5fd1d2085da04e8bf7a4cf327fb1582e5d20f81720c5016b4b9379e6d",
      "~/.cache/kdev-control/runs/recovery-notices/pr/stopped-desktop.png": "e53c45432b791763d3057a9959d983bd543948709850b466267572215bbfac40",
      "~/.cache/kdev-control/runs/recovery-notices/panel-phone.png": "1a3fa733fe85f6e911dc5f71a676ff6d97a002f72430f112835c2c72d0e550bc"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/recovery-notices/pr/stopped-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One muted sentence, no second alert.",
        "visual": "Centred muted text without icon or border."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/recovery-notices/panel-phone.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One muted sentence, no second alert.",
        "visual": "Centred muted text without icon or border."
      }
    }
  },
  {
    "id": "independent-panel",
    "attempt": 1,
    "revision": "139d5c9a5fdfd833879398ab167c4bbac05c8d08",
    "digest": "4667fef73ba315f903d710f76c9e704a938f1d18b7cc095dcf04d4a8ddbbe45b",
    "command": "cd apps/web && pnpm e2e:run --host <spec> (desktop), plus --project mobile-chrome <mobile spec> (phone)",
    "observed": "An independent restore failure kept its cause, details and Retry.",
    "evidence": [
      "~/.cache/kdev-control/runs/recovery-notices/receipt-desktop.log",
      "~/.cache/kdev-control/runs/recovery-notices/receipt-mobile.log",
      "~/.cache/kdev-control/runs/recovery-notices/pr/independent-panel-desktop.png",
      "~/.cache/kdev-control/runs/recovery-notices/pr/independent-panel-phone.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/recovery-notices/receipt-desktop.log": "226ee8a52bdd43b51ccbbc87db6079fc35de8a5376fd3af1c11c02a6d52fc2d5",
      "~/.cache/kdev-control/runs/recovery-notices/receipt-mobile.log": "4c3b6dd5fd1d2085da04e8bf7a4cf327fb1582e5d20f81720c5016b4b9379e6d",
      "~/.cache/kdev-control/runs/recovery-notices/pr/independent-panel-desktop.png": "db3c7e0adfcd90893d0d78d75b807d207b108a2ab1194fd9e11a386b3f2c1049",
      "~/.cache/kdev-control/runs/recovery-notices/pr/independent-panel-phone.png": "741043a5a20023140e344a68643c6b9eeb75fc3223eda54bdf6713e3816e94a0"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/recovery-notices/pr/independent-panel-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Cause, Retry and details stay.",
        "visual": "Unchanged compact alert."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/recovery-notices/pr/independent-panel-phone.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Cause, Retry and details stay.",
        "visual": "Unchanged compact alert."
      }
    }
  }
]
```
