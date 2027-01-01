---
id: "01-compact-notice"
specification_version: 1
title: "Show one compact recovery notice"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-RECOVERY-NOTICE-001
  - REQ-AGENTS-RECOVERY-NOTICE-002
acceptance_criteria:
  - AC-AGENTS-RECOVERY-NOTICE-001.1
  - AC-AGENTS-RECOVERY-NOTICE-001.2
  - AC-AGENTS-RECOVERY-NOTICE-001.3
  - AC-AGENTS-RECOVERY-NOTICE-001.4
  - AC-AGENTS-RECOVERY-NOTICE-001.5
  - AC-AGENTS-RECOVERY-NOTICE-001.6
  - AC-AGENTS-RECOVERY-NOTICE-002.1
  - AC-AGENTS-RECOVERY-NOTICE-002.2
system_design:
  - ../../specs/agents/system-design/recovery-notices.md
---

# Task 01: Show one compact recovery notice

## Summary

Extract the shipped usage-limit bar into a shared notice and use it for every
`SessionRecoveryCard`. A stopped agent and a waiting dynamic route each show one
short message with one main action.

## In scope

- `RecoveryNotice`, the placement function and the generalized attempt outcome.
- `SessionRecoveryCard`, the usage-limit bar and `DynamicRouteRecovery` on that notice.
- A shared E2E helper that opens the notice menu.
- The route composition paragraph in the dynamic profile design.
- Removal of the unused `session-recovery-card-content.tsx`.

## Out of scope

- Final wording for sign-in, storage, runtime and relocation (Task 03).
- Dependent panels (Task 02) and failed turns (Task 04).

## Acceptance

- A stopped agent and a pending route each show exactly one notice, with every eligible action reachable.
- Pending and failed attempts keep the same notice, focus and draft.
- The usage-limit specs pass without changed expectations.

## ASCII UI preview

See the [full preview](plan.md#ascii-ui-preview) for the required structure and criteria.

```text
UI-01 (before): stopped agent, desktop
  +------------------------------------------------------------------+
  | ! Session recovery failed                     (amber header)     |
  |   The connection was interrupted.                                |
  |------------------------------------------------------------------|
  | [Resume session] [Start fresh session]                           |
  | v Technical details                                              |
  +------------------------------------------------------------------+

UI-01 (after): desktop
  +------------------------------------------------------------------+
  | ! The agent stopped             [Resume] [Use another agent] ... |
  |   The connection was interrupted.                                |
  +------------------------------------------------------------------+
  ... opens: Start fresh session, Technical details

UI-01 (after): phone
  +----------------------------------------+
  | ! The agent stopped                    |
  |   The connection was interrupted.      |
  | [ Resume ] [ Use another agent ]  ...  |
  +----------------------------------------+

UI-02 (before): dynamic route, two surfaces
  | ! This route needs a recovery action.                            |
  |   Error class / code / tries    [Retry now] [Skip now] [Stop]    |
  | ! Session recovery failed ... second card below                  |

UI-02 (after): one notice, same phone layout as UI-01
  +------------------------------------------------------------------+
  | ! The agent couldn't continue        [Try next agent] [Retry] ...|
  |   The provider returned an unknown error.                        |
  +------------------------------------------------------------------+
  ... opens: Stop, Cancel wait (waiting only), other eligible
             actions, Technical details (class, code, tries)
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/packages/ui/src/dropdown-menu.tsx",
    "apps/web/components/task/chat/automatic-recovery-presentation.test.tsx",
    "apps/web/components/task/chat/composer-status-notices.tsx",
    "apps/web/components/task/chat/recovery-authentication-guidance.tsx",
    "apps/web/components/task/chat/recovery-handoff.tsx",
    "apps/web/components/task/chat/recovery-notice.test-helpers.ts",
    "apps/web/components/task/chat/session-recovery-card-details.test.tsx",
    "apps/web/components/task/chat/session-recovery-card-header.ts",
    "apps/web/components/task/chat/session-recovery-card-history.test.tsx",
    "apps/web/components/task/chat/session-recovery-card-process-exit.test.tsx",
    "apps/web/components/task/chat/session-recovery-model.test.ts",
    "apps/web/components/task/chat/session-recovery-notice.tsx",
    "apps/web/components/task/chat/startup-recovery-bar.tsx",
    "apps/web/components/task/environment-setup/setup-recovery-action.tsx",
    "apps/web/components/task/recovery-actions.tsx",
    "apps/web/e2e/helpers/fresh-start-submission-recovery.ts",
    "apps/web/e2e/helpers/history-continuation-recovery.ts",
    "apps/web/e2e/helpers/session-resume-settings-recovery.ts",
    "apps/web/e2e/helpers/transient-turn-runtime-continuity.ts",
    "apps/web/e2e/pages/session-page.ts",
    "apps/web/e2e/tests/chat/setup-recovery.spec.ts",
    "apps/web/e2e/tests/kanban/preview-recovery-plan.spec.ts",
    "apps/web/e2e/tests/kubernetes/kubernetes-executor.spec.ts",
    "apps/web/e2e/tests/pr/pr-watcher-dockview-layout.spec.ts",
    "apps/web/e2e/tests/session/agent-startup-process-diagnostics.spec.ts",
    "apps/web/e2e/tests/session/agent-survival-restart.spec.ts",
    "apps/web/e2e/tests/session/copilot-plugin-startup-failure.spec.ts",
    "apps/web/e2e/tests/session/durable-stream-recovery.spec.ts",
    "apps/web/e2e/tests/session/managed-runtime-startup-retry.spec.ts",
    "apps/web/e2e/tests/session/mobile-agent-startup-process-diagnostics.spec.ts",
    "apps/web/e2e/tests/session/mobile-agent-survival-restart.spec.ts",
    "apps/web/e2e/tests/session/mobile-copilot-plugin-startup-failure.spec.ts",
    "apps/web/e2e/tests/session/mobile-managed-runtime-startup-retry.spec.ts",
    "apps/web/e2e/tests/session/mobile-multi-repo-session-resume-recovery.spec.ts",
    "apps/web/e2e/tests/session/mobile-provider-interruption-continuation.spec.ts",
    "apps/web/e2e/tests/session/mobile-provider-remediation-link.spec.ts",
    "apps/web/e2e/tests/session/mobile-session-open-inspection-contention.spec.ts",
    "apps/web/e2e/tests/session/mobile-session-tab-restart.spec.ts",
    "apps/web/e2e/tests/session/mobile-transient-turn-runtime-continuity.spec.ts",
    "apps/web/e2e/tests/session/multi-repo-session-resume-recovery.spec.ts",
    "apps/web/e2e/tests/session/new-session-acceptance-helpers.ts",
    "apps/web/e2e/tests/session/new-session-deleted-profile.spec.ts",
    "apps/web/e2e/tests/session/new-session-dialog.spec.ts",
    "apps/web/e2e/tests/session/provider-interruption-continuation.spec.ts",
    "apps/web/e2e/tests/session/provider-remediation-link.spec.ts",
    "apps/web/e2e/tests/session/read-only-resume-helpers.ts",
    "apps/web/e2e/tests/session/session-open-inspection-contention.spec.ts",
    "apps/web/e2e/tests/session/session-recovery.spec.ts",
    "apps/web/e2e/tests/session/session-tab-restart.spec.ts",
    "apps/web/e2e/tests/session/setup-script-progress.spec.ts",
    "apps/web/e2e/tests/session/transient-retry-transport-lost.spec.ts",
    "apps/web/e2e/tests/settings/environment-setup-launch.spec.ts",
    "apps/web/e2e/tests/settings/mobile-environment-setup-launch.spec.ts",
    "apps/web/e2e/tests/task/file-tree-sorting.spec.ts",
    "apps/web/e2e/tests/task/launch-failure-recovery.spec.ts",
    "apps/web/e2e/tests/task/mobile-launch-failure-recovery.spec.ts",
    "apps/web/e2e/tests/task/plan-mode-followup.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-agent-start-continuity.ts",
    "docs/decisions/2026-09-20-active-session-recovery-owner.md",
    "docs/specs/agents/requirements/session-recovery-failures.md",
    "docs/specs/agents/system-design/dynamic-profile-route-recovery.md",
    "docs/specs/agents/system-design/session-authentication-recovery.md",
    "docs/specs/agents/system-design/session-recovery-failures.md",
    "docs/specs/agents/system-design/session-recovery-guidance.md",
    "docs/specs/platform/requirements/delivery-storage-diagnostics.md",
    "docs/specs/platform/system-design/delivery-storage-diagnostics.md",
    "docs/specs/tasks/system-design/managed-clone-relocation-experience.md",
    "apps/web/components/task/chat/recovery-notice.tsx",
    "apps/web/components/task/chat/recovery-notice-actions.ts",
    "apps/web/components/task/chat/recovery-notice-actions.test.ts",
    "apps/web/components/task/chat/use-dynamic-route-actions.ts",
    "apps/web/components/task/chat/session-recovery-card.tsx",
    "apps/web/components/task/chat/session-recovery-card.test.tsx",
    "apps/web/components/task/chat/session-recovery-model.ts",
    "apps/web/components/task/chat/session-recovery-choice.ts",
    "apps/web/components/task/chat/provider-quota-recovery-bar.tsx",
    "apps/web/components/task/chat/provider-quota-outcome.ts",
    "apps/web/components/task/chat/provider-quota-outcome.test.ts",
    "apps/web/components/task/chat/dynamic-route-recovery.tsx",
    "apps/web/components/task/chat/dynamic-route-recovery.test.tsx",
    "apps/web/components/task/chat/session-recovery-color.test.tsx",
    "apps/web/components/task/preview-plan-recovery.tsx",
    "apps/web/components/task/preview-plan-recovery.test.tsx",
    "apps/web/lib/dynamic-route-recovery.ts",
    "apps/web/e2e/helpers/recovery-notice.ts",
    "apps/web/e2e/helpers/session-error-recovery-ui.ts",
    "apps/web/e2e/helpers/dynamic-unclassified-fallback.ts",
    "apps/web/e2e/tests/session/session-error-recovery-ui.spec.ts",
    "apps/web/e2e/tests/session/mobile-session-error-recovery-ui.spec.ts",
    "apps/web/e2e/tests/session/dynamic-unclassified-fallback.spec.ts",
    "apps/web/e2e/tests/session/mobile-dynamic-unclassified-fallback.spec.ts",
    "apps/web/e2e/tests/session/provider-quota-recovery.spec.ts",
    "apps/web/e2e/tests/session/mobile-provider-quota-recovery.spec.ts",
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
  "deleted": [
    "apps/web/components/task/chat/session-recovery-card-content.tsx"
  ],
  "scenarios": [
    {
      "id": "route-single-notice",
      "ac": [
        "AC-AGENTS-RECOVERY-NOTICE-002.2",
        "AC-AGENTS-RECOVERY-NOTICE-001.2"
      ],
      "owner": "01-compact-notice",
      "setup": "A dynamic route in action_required with a session failure",
      "action": "Open the menu and details, reload, then choose Retry and later Try next agent",
      "expected": "One notice stays mounted, each action sends its existing request once, and the next agent starts",
      "check": "dynamic-unclassified-fallback.spec.ts and mobile-dynamic-unclassified-fallback.spec.ts",
      "surfaces": [
        "desktop",
        "phone"
      ],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "stopped-notice",
      "ac": [
        "AC-AGENTS-RECOVERY-NOTICE-001.1",
        "AC-AGENTS-RECOVERY-NOTICE-001.2",
        "AC-AGENTS-RECOVERY-NOTICE-001.5",
        "AC-AGENTS-RECOVERY-NOTICE-001.6",
        "AC-AGENTS-RECOVERY-NOTICE-002.1"
      ],
      "owner": "01-compact-notice",
      "setup": "Seeded interrupted and generic failures with a saved draft and long names",
      "action": "Open the menu with touch and keyboard, read and copy details, reload, then resume",
      "expected": "One neutral notice, no lost action, focus returns, no overflow, 44px targets, and the draft returns with the composer",
      "check": "session-error-recovery-ui.spec.ts and mobile-session-error-recovery-ui.spec.ts",
      "surfaces": [
        "desktop",
        "phone"
      ]
    },
    {
      "id": "failed-attempt",
      "ac": [
        "AC-AGENTS-RECOVERY-NOTICE-001.4"
      ],
      "owner": "01-compact-notice",
      "setup": "A stopped session whose Resume request is held and then rejected",
      "action": "Choose Resume, then choose it again",
      "expected": "Actions stay disabled while pending; the same notice then shows the new failure without red text and keeps the first cause in details",
      "check": "session-error-recovery-ui.spec.ts and mobile-session-error-recovery-ui.spec.ts",
      "surfaces": [
        "desktop",
        "phone"
      ]
    },
    {
      "id": "placement",
      "ac": [
        "AC-AGENTS-RECOVERY-NOTICE-001.2",
        "AC-AGENTS-RECOVERY-NOTICE-001.3",
        "AC-AGENTS-RECOVERY-NOTICE-002.1",
        "AC-AGENTS-RECOVERY-NOTICE-002.2"
      ],
      "owner": "01-compact-notice",
      "setup": "Each cause with every eligible action set, blocked and missing-profile cases",
      "action": "Compute the visible and menu actions",
      "expected": "At most two visible actions, no lost or invented action, and disclosures kept",
      "check": "recovery-notice-actions.test.ts",
      "surfaces": []
    }
  ]
}
```

## Verification

Run from the repository root. Write the failing tests first. Unset inherited
`KANDEV_FEATURES_*` variables before browser runs. Compare each capture with the
preview on both surfaces.

```bash
(cd apps && pnpm --filter @kandev/web exec vitest run components/task/chat/recovery-notice-actions.test.ts components/task/chat/session-recovery-card.test.tsx components/task/chat/dynamic-route-recovery.test.tsx components/task/chat/provider-quota-outcome.test.ts components/task/chat/session-recovery-color.test.tsx components/task/preview-plan-recovery.test.tsx)
(cd apps && pnpm --filter @kandev/web run typecheck)
(cd apps && pnpm --filter @kandev/web run lint)
(cd apps && pnpm --filter @kandev/web run i18n:check)
(cd apps && pnpm --filter @kandev/web run i18n:ratchet)
(cd apps/web && pnpm e2e:run tests/session/session-error-recovery-ui.spec.ts tests/session/dynamic-unclassified-fallback.spec.ts tests/session/provider-quota-recovery.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/session/mobile-session-error-recovery-ui.spec.ts tests/session/mobile-dynamic-unclassified-fallback.spec.ts tests/session/mobile-provider-quota-recovery.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- The files in the scenario inputs.
- `docs/specs/agents/system-design/dynamic-profile-route-recovery.md`
- Other specs that click menu actions

## Dependencies

None. It starts from the merged usage-limit bar.

## Risks

- `session-recovery-card.tsx` has 599 of 600 allowed lines. The extraction must shrink it.
- Other specs open actions that move into the menu. Update them with the shared helper.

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
    "id": "route-single-notice",
    "attempt": 1,
    "revision": "139d5c9a5fdfd833879398ab167c4bbac05c8d08",
    "digest": "9b380cdc891649f9a4ef90cadae7874e361e70219c235147fccbc14096cd5c64",
    "command": "cd apps/web && pnpm e2e:run --host <spec> (desktop), plus --project mobile-chrome <mobile spec> (phone)",
    "observed": "One notice stayed mounted, each action sent its request once and the next agent started.",
    "evidence": [
      "~/.cache/kdev-control/runs/recovery-notices/receipt-desktop.log",
      "~/.cache/kdev-control/runs/recovery-notices/receipt-mobile.log",
      "~/.cache/kdev-control/runs/recovery-notices/pr/route-desktop.png",
      "~/.cache/kdev-control/runs/recovery-notices/pr/route-phone.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/recovery-notices/receipt-desktop.log": "226ee8a52bdd43b51ccbbc87db6079fc35de8a5376fd3af1c11c02a6d52fc2d5",
      "~/.cache/kdev-control/runs/recovery-notices/receipt-mobile.log": "4c3b6dd5fd1d2085da04e8bf7a4cf327fb1582e5d20f81720c5016b4b9379e6d",
      "~/.cache/kdev-control/runs/recovery-notices/pr/route-desktop.png": "97021626e2636882dab21054b77235c3f13ad78ee610f7368290b1b215724946",
      "~/.cache/kdev-control/runs/recovery-notices/pr/route-phone.png": "923719cbfeb3c5852cae97948b7310daceaa5ac923398db8f5e4409351e3572a"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/recovery-notices/pr/route-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One title, one reason, Try next agent and Retry; the rest is in the menu.",
        "visual": "One neutral bar. Phone shows the text above one action row."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/recovery-notices/pr/route-phone.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One title, one reason, Try next agent and Retry; the rest is in the menu.",
        "visual": "One neutral bar. Phone shows the text above one action row."
      }
    }
  },
  {
    "id": "stopped-notice",
    "attempt": 1,
    "revision": "139d5c9a5fdfd833879398ab167c4bbac05c8d08",
    "digest": "9b380cdc891649f9a4ef90cadae7874e361e70219c235147fccbc14096cd5c64",
    "command": "cd apps/web && pnpm e2e:run --host <spec> (desktop), plus --project mobile-chrome <mobile spec> (phone)",
    "observed": "Menu reachable by touch and keyboard, details readable, focus returned and the draft survived resume.",
    "evidence": [
      "~/.cache/kdev-control/runs/recovery-notices/receipt-desktop.log",
      "~/.cache/kdev-control/runs/recovery-notices/receipt-mobile.log",
      "~/.cache/kdev-control/runs/recovery-notices/pr/stopped-desktop.png",
      "~/.cache/kdev-control/runs/recovery-notices/pr/stopped-phone.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/recovery-notices/receipt-desktop.log": "226ee8a52bdd43b51ccbbc87db6079fc35de8a5376fd3af1c11c02a6d52fc2d5",
      "~/.cache/kdev-control/runs/recovery-notices/receipt-mobile.log": "4c3b6dd5fd1d2085da04e8bf7a4cf327fb1582e5d20f81720c5016b4b9379e6d",
      "~/.cache/kdev-control/runs/recovery-notices/pr/stopped-desktop.png": "e53c45432b791763d3057a9959d983bd543948709850b466267572215bbfac40",
      "~/.cache/kdev-control/runs/recovery-notices/pr/stopped-phone.png": "370de865047581b675424c387d03172b4596459fac2391a6e03ed7cc012d15ee"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/recovery-notices/pr/stopped-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Resume, Use another agent and one menu.",
        "visual": "Slim neutral bar with an amber icon only."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/recovery-notices/pr/stopped-phone.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Resume, Use another agent and one menu.",
        "visual": "Slim neutral bar with an amber icon only."
      }
    }
  },
  {
    "id": "failed-attempt",
    "attempt": 1,
    "revision": "139d5c9a5fdfd833879398ab167c4bbac05c8d08",
    "digest": "9b380cdc891649f9a4ef90cadae7874e361e70219c235147fccbc14096cd5c64",
    "command": "cd apps/web && pnpm e2e:run --host <spec> (desktop), plus --project mobile-chrome <mobile spec> (phone)",
    "observed": "Actions were disabled while pending; the same notice then named the failure and kept the first cause in details.",
    "evidence": [
      "~/.cache/kdev-control/runs/recovery-notices/receipt-desktop.log",
      "~/.cache/kdev-control/runs/recovery-notices/receipt-mobile.log",
      "~/.cache/kdev-control/runs/recovery-notices/pr/failed-attempt-desktop.png",
      "~/.cache/kdev-control/runs/recovery-notices/pr/failed-attempt-phone.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/recovery-notices/receipt-desktop.log": "226ee8a52bdd43b51ccbbc87db6079fc35de8a5376fd3af1c11c02a6d52fc2d5",
      "~/.cache/kdev-control/runs/recovery-notices/receipt-mobile.log": "4c3b6dd5fd1d2085da04e8bf7a4cf327fb1582e5d20f81720c5016b4b9379e6d",
      "~/.cache/kdev-control/runs/recovery-notices/pr/failed-attempt-desktop.png": "c215d708bd9e144b615b9afa602367a4a715046273ce0ddb037e40c94bd52b67",
      "~/.cache/kdev-control/runs/recovery-notices/pr/failed-attempt-phone.png": "1dad887f1b5a2ddeeaa06718694febc9de5abb646db08591464c9fa630bb9052"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/recovery-notices/pr/failed-attempt-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The same bar with a new title and reason.",
        "visual": "No red text and no size jump."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/recovery-notices/pr/failed-attempt-phone.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The same bar with a new title and reason.",
        "visual": "No red text and no size jump."
      }
    }
  },
  {
    "id": "placement",
    "attempt": 1,
    "revision": "139d5c9a5fdfd833879398ab167c4bbac05c8d08",
    "digest": "9b380cdc891649f9a4ef90cadae7874e361e70219c235147fccbc14096cd5c64",
    "command": "cd apps/web && npx vitest run components/task",
    "observed": "Placement tests kept every eligible action with at most two visible.",
    "evidence": [
      "~/.cache/kdev-control/runs/recovery-notices/receipt-vitest.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/recovery-notices/receipt-vitest.log": "3ecbaffae03f17e9c728b2906ae44ccf606c379ed5ce012d7b900b474c774152"
    },
    "verdict": "pass"
  }
]
```
