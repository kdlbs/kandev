---
id: "03-cause-notices"
specification_version: 1
title: "Give each cause a clear notice"
status: done
wave: 2
depends_on: ["01-compact-notice"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-RECOVERY-NOTICE-002
acceptance_criteria:
  - AC-AGENTS-RECOVERY-NOTICE-002.3
  - AC-AGENTS-RECOVERY-NOTICE-002.4
  - AC-AGENTS-RECOVERY-NOTICE-002.5
  - AC-AGENTS-RECOVERY-NOTICE-002.6
  - AC-AGENTS-RECOVERY-NOTICE-002.7
system_design:
  - ../../specs/agents/system-design/recovery-notices.md
---

# Task 03: Give each cause a clear notice

## Summary

Sign-in, storage, runtime and relocation failures get a plain title, one short
reason and the action that fits. Every remaining cause keeps its explanation in
the same notice.

## In scope

- Placement, title and reason for the four causes.
- Login methods, settings link, relocation progress and confirmation inside the notice.
- Regression checks for the remaining causes.
- Public guide text about recovery cards and visible buttons.

## Out of scope

- Login, cleanup, npm and relocation behavior.
- The storage advisory and startup recovery bar.

## Acceptance

- Each cause shows its approved title, reason and main action on desktop and phone.
- Multi-method, unknown-provider, remote-storage and live-relocation variants stay usable.

## ASCII UI preview

See the [full preview](plan.md#ascii-ui-preview) for the required structure and criteria.

```text
UI-03 (after): sign-in needed
  +------------------------------------------------------------------+
  | k Sign in to Cursor                      [Restart session] ...   |
  |   Run this command on Worktree, then restart the session.        |
  |   | cursor-agent login                                 Copy |    |
  +------------------------------------------------------------------+

UI-04 (after): disk full
  +------------------------------------------------------------------+
  | ! Not enough disk space      [Open storage settings] [Resume] ...|
  |   1.0 KB free, 2.0 KB needed. Free some space, then resume.      |
  +------------------------------------------------------------------+

UI-05 (after): runtime not installed
  +------------------------------------------------------------------+
  | ! npm blocked this runtime version             [Retry runtime] ..|
  |   Wait until it is old enough, or select an older version.       |
  +------------------------------------------------------------------+

UI-06 (after): files must move first
  +------------------------------------------------------------------+
  | ! Move your files to resume             [Move files and resume]..|
  |   They are safe in an older copy of the repository.              |
  +------------------------------------------------------------------+

UI-03 to UI-06 (after): phone, same order for every state
  +----------------------------------------+
  | ! Not enough disk space                |
  |   1.0 KB free, 2.0 KB needed. Free     |
  |   some space, then resume.             |
  | [ Open storage settings ] [ Resume ] ..|
  +----------------------------------------+
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/task/chat/session-recovery-model-helpers.ts",
    "apps/web/components/task/chat/recovery-notice-actions.ts",
    "apps/web/components/task/chat/recovery-notice-actions.test.ts",
    "apps/web/components/task/chat/session-recovery-card.tsx",
    "apps/web/components/task/chat/session-recovery-model.ts",
    "apps/web/components/task/chat/session-storage-recovery.ts",
    "apps/web/components/task/chat/session-recovery-storage-copy.test.ts",
    "apps/web/components/task/chat/managed-runtime-startup-copy.ts",
    "apps/web/components/task/chat/managed-runtime-startup-recovery.test.tsx",
    "apps/web/components/task/chat/session-recovery-card-authentication.test.tsx",
    "apps/web/components/task/chat/session-recovery-card-workspace-recovery.test.tsx",
    "apps/web/components/task/chat/pruned-delivery-recovery.test.tsx",
    "apps/web/components/task/chat/messages/action-message-details.tsx",
    "apps/web/components/task/chat/messages/auth-methods-panel.tsx",
    "apps/web/components/task/workspace-recovery-progress.tsx",
    "apps/web/e2e/helpers/recovery-notice.ts",
    "apps/web/e2e/helpers/delivery-storage-diagnostics-ui.ts",
    "apps/web/e2e/helpers/session-resume-recovery.ts",
    "apps/web/e2e/tests/session/session-authentication-recovery.spec.ts",
    "apps/web/e2e/tests/session/mobile-session-authentication-recovery.spec.ts",
    "apps/web/e2e/tests/session/delivery-storage-diagnostics.spec.ts",
    "apps/web/e2e/tests/session/mobile-delivery-storage-diagnostics.spec.ts",
    "apps/web/e2e/tests/session/managed-runtime-npm-recovery.spec.ts",
    "apps/web/e2e/tests/session/mobile-managed-runtime-npm-recovery.spec.ts",
    "apps/web/e2e/tests/session/session-resume-recovery.spec.ts",
    "apps/web/e2e/tests/session/mobile-session-resume-recovery.spec.ts",
    "docs/public/sessions-and-review.md",
    "docs/public/agents-and-profiles.md",
    "docs/public/executors.md",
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
      "id": "sign-in",
      "ac": [
        "AC-AGENTS-RECOVERY-NOTICE-002.3"
      ],
      "owner": "03-cause-notices",
      "setup": "An ACP agent that rejects startup until its fixture login",
      "action": "Copy the command, log in and choose the main action",
      "expected": "The notice names the provider and environment, the command stays visible, and the session starts once",
      "check": "session-authentication-recovery.spec.ts and mobile-session-authentication-recovery.spec.ts",
      "surfaces": [
        "desktop",
        "phone"
      ]
    },
    {
      "id": "disk-full",
      "ac": [
        "AC-AGENTS-RECOVERY-NOTICE-002.4"
      ],
      "owner": "03-cause-notices",
      "setup": "A local low-disk failure with known measurements",
      "action": "Open storage settings, return and reload",
      "expected": "The cause and measurements stay visible, settings open, and Resume is the second action",
      "check": "delivery-storage-diagnostics.spec.ts and mobile-delivery-storage-diagnostics.spec.ts",
      "surfaces": [
        "desktop",
        "phone"
      ]
    },
    {
      "id": "runtime-blocked",
      "ac": [
        "AC-AGENTS-RECOVERY-NOTICE-002.5"
      ],
      "owner": "03-cause-notices",
      "setup": "npm resolution and release-age policy failures",
      "action": "Read the details and choose Retry runtime",
      "expected": "One visible action sends the runtime retry, and settings guidance is in details",
      "check": "managed-runtime-npm-recovery.spec.ts and mobile-managed-runtime-npm-recovery.spec.ts",
      "surfaces": [
        "desktop",
        "phone"
      ]
    },
    {
      "id": "move-files",
      "ac": [
        "AC-AGENTS-RECOVERY-NOTICE-002.6",
        "AC-AGENTS-RECOVERY-NOTICE-002.7"
      ],
      "owner": "03-cause-notices",
      "setup": "A dirty worktree from an older clone, and a session with a lost branch",
      "action": "Cancel and then confirm the move; separately continue on a new branch",
      "expected": "Cancel changes nothing, confirm shows progress and resumes the same conversation, and branch loss keeps its explanation and action",
      "check": "session-resume-recovery.spec.ts and mobile-session-resume-recovery.spec.ts",
      "surfaces": [
        "desktop",
        "phone"
      ]
    },
    {
      "id": "cause-variants",
      "ac": [
        "AC-AGENTS-RECOVERY-NOTICE-002.3",
        "AC-AGENTS-RECOVERY-NOTICE-002.4",
        "AC-AGENTS-RECOVERY-NOTICE-002.5",
        "AC-AGENTS-RECOVERY-NOTICE-002.7"
      ],
      "owner": "03-cause-notices",
      "setup": "Multiple login methods, unknown provider, remote storage, damaged delivery record and refused recovery",
      "action": "Render each notice",
      "expected": "Accurate fallback text, no unsupported action and no lost guidance",
      "check": "The component tests listed in Verification",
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
(cd apps && pnpm --filter @kandev/web exec vitest run components/task/chat/recovery-notice-actions.test.ts components/task/chat/session-recovery-card-authentication.test.tsx components/task/chat/session-recovery-storage-copy.test.ts components/task/chat/managed-runtime-startup-recovery.test.tsx components/task/chat/session-recovery-card-workspace-recovery.test.tsx components/task/chat/pruned-delivery-recovery.test.tsx)
(cd apps && pnpm --filter @kandev/web run typecheck)
(cd apps && pnpm --filter @kandev/web run lint)
(cd apps && pnpm --filter @kandev/web run i18n:check)
(cd apps && pnpm --filter @kandev/web run i18n:ratchet)
(cd apps/web && pnpm e2e:run tests/session/session-authentication-recovery.spec.ts tests/session/delivery-storage-diagnostics.spec.ts tests/session/managed-runtime-npm-recovery.spec.ts tests/session/session-resume-recovery.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/session/mobile-session-authentication-recovery.spec.ts tests/session/mobile-delivery-storage-diagnostics.spec.ts tests/session/mobile-managed-runtime-npm-recovery.spec.ts tests/session/mobile-session-resume-recovery.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- The files in the scenario inputs.
- Other specs that assert the old titles

## Dependencies

Task 01 provides the notice.

## Risks

- Storage copy covers seven causes and three locations. Shorten it without claiming low space for limits or inode exhaustion.
- `ActionMessageDetails` also renders transcript history. Do not change that use.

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
    "id": "sign-in",
    "attempt": 1,
    "revision": "139d5c9a5fdfd833879398ab167c4bbac05c8d08",
    "digest": "ebbef2ee95d714fd6a34fcba9a11c4e96aa0bce24f18d9c68dfd97f83636201c",
    "command": "cd apps/web && pnpm e2e:run --host <spec> (desktop), plus --project mobile-chrome <mobile spec> (phone)",
    "observed": "One title, one command row with Copy and one main action.",
    "evidence": [
      "~/.cache/kdev-control/runs/recovery-notices/receipt-desktop.log",
      "~/.cache/kdev-control/runs/recovery-notices/receipt-mobile.log",
      "~/.cache/kdev-control/runs/recovery-notices/pr/sign-in-desktop.png",
      "~/.cache/kdev-control/runs/recovery-notices/pr/sign-in-phone.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/recovery-notices/receipt-desktop.log": "226ee8a52bdd43b51ccbbc87db6079fc35de8a5376fd3af1c11c02a6d52fc2d5",
      "~/.cache/kdev-control/runs/recovery-notices/receipt-mobile.log": "4c3b6dd5fd1d2085da04e8bf7a4cf327fb1582e5d20f81720c5016b4b9379e6d",
      "~/.cache/kdev-control/runs/recovery-notices/pr/sign-in-desktop.png": "3dbe49d106a2ea41b94327c9a10dd2b10f1bb27023fc6f1e700f47df2005ae4a",
      "~/.cache/kdev-control/runs/recovery-notices/pr/sign-in-phone.png": "a57ce8ddcfac625439090d148a3ecf5bd1eec30e35ec5b5f2d5856fd92d980c6"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/recovery-notices/pr/sign-in-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One command row replaces the method panel. The fresh-start consequence stays readable.",
        "visual": "Neutral bar with an amber key icon."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/recovery-notices/pr/sign-in-phone.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One command row replaces the method panel. The fresh-start consequence stays readable.",
        "visual": "Neutral bar with an amber key icon."
      }
    }
  },
  {
    "id": "disk-full",
    "attempt": 1,
    "revision": "139d5c9a5fdfd833879398ab167c4bbac05c8d08",
    "digest": "ebbef2ee95d714fd6a34fcba9a11c4e96aa0bce24f18d9c68dfd97f83636201c",
    "command": "cd apps/web && pnpm e2e:run --host <spec> (desktop), plus --project mobile-chrome <mobile spec> (phone)",
    "observed": "Measurements shown, storage settings first and Resume second.",
    "evidence": [
      "~/.cache/kdev-control/runs/recovery-notices/receipt-desktop.log",
      "~/.cache/kdev-control/runs/recovery-notices/receipt-mobile.log",
      "~/.cache/kdev-control/runs/recovery-notices/pr/disk-full-desktop.png",
      "~/.cache/kdev-control/runs/recovery-notices/pr/disk-full-phone.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/recovery-notices/receipt-desktop.log": "226ee8a52bdd43b51ccbbc87db6079fc35de8a5376fd3af1c11c02a6d52fc2d5",
      "~/.cache/kdev-control/runs/recovery-notices/receipt-mobile.log": "4c3b6dd5fd1d2085da04e8bf7a4cf327fb1582e5d20f81720c5016b4b9379e6d",
      "~/.cache/kdev-control/runs/recovery-notices/pr/disk-full-desktop.png": "e4a59d89675e1509b78d46cd5ff35425905552a17b1f5e319da14c4a37a2aad7",
      "~/.cache/kdev-control/runs/recovery-notices/pr/disk-full-phone.png": "0859edcd34ea7af8d65c84684e5413eca1d92b5465fd578bdd8884d22eb232c6"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/recovery-notices/pr/disk-full-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One sentence and two actions.",
        "visual": "Actions share one row on phone."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/recovery-notices/pr/disk-full-phone.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One sentence and two actions.",
        "visual": "Actions share one row on phone."
      }
    }
  },
  {
    "id": "runtime-blocked",
    "attempt": 1,
    "revision": "139d5c9a5fdfd833879398ab167c4bbac05c8d08",
    "digest": "ebbef2ee95d714fd6a34fcba9a11c4e96aa0bce24f18d9c68dfd97f83636201c",
    "command": "cd apps/web && pnpm e2e:run --host <spec> (desktop), plus --project mobile-chrome <mobile spec> (phone)",
    "observed": "One Retry runtime action and settings guidance in details.",
    "evidence": [
      "~/.cache/kdev-control/runs/recovery-notices/receipt-desktop.log",
      "~/.cache/kdev-control/runs/recovery-notices/receipt-mobile.log",
      "~/.cache/kdev-control/runs/recovery-notices/pr/runtime-desktop.png",
      "~/.cache/kdev-control/runs/recovery-notices/pr/runtime-phone.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/recovery-notices/receipt-desktop.log": "226ee8a52bdd43b51ccbbc87db6079fc35de8a5376fd3af1c11c02a6d52fc2d5",
      "~/.cache/kdev-control/runs/recovery-notices/receipt-mobile.log": "4c3b6dd5fd1d2085da04e8bf7a4cf327fb1582e5d20f81720c5016b4b9379e6d",
      "~/.cache/kdev-control/runs/recovery-notices/pr/runtime-desktop.png": "8bf58cd74af9ce7e4039692e8e0034845a24d6795e1cddb00db15f413821eec3",
      "~/.cache/kdev-control/runs/recovery-notices/pr/runtime-phone.png": "f5b35d218e21d7b1dda600e6d625ac2b9b474846569c8b001d234bdabf70a762"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/recovery-notices/pr/runtime-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One sentence and one action.",
        "visual": "Same bar shape as the other causes."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/recovery-notices/pr/runtime-phone.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One sentence and one action.",
        "visual": "Same bar shape as the other causes."
      }
    }
  },
  {
    "id": "move-files",
    "attempt": 1,
    "revision": "139d5c9a5fdfd833879398ab167c4bbac05c8d08",
    "digest": "ebbef2ee95d714fd6a34fcba9a11c4e96aa0bce24f18d9c68dfd97f83636201c",
    "command": "cd apps/web && pnpm e2e:run --host <spec> (desktop), plus --project mobile-chrome <mobile spec> (phone)",
    "observed": "Move files and resume kept its confirmation and progress.",
    "evidence": [
      "~/.cache/kdev-control/runs/recovery-notices/receipt-desktop.log",
      "~/.cache/kdev-control/runs/recovery-notices/receipt-mobile.log",
      "~/.cache/kdev-control/runs/recovery-notices/relocation-desktop.png",
      "~/.cache/kdev-control/runs/recovery-notices/pr/relocation-phone.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/recovery-notices/receipt-desktop.log": "226ee8a52bdd43b51ccbbc87db6079fc35de8a5376fd3af1c11c02a6d52fc2d5",
      "~/.cache/kdev-control/runs/recovery-notices/receipt-mobile.log": "4c3b6dd5fd1d2085da04e8bf7a4cf327fb1582e5d20f81720c5016b4b9379e6d",
      "~/.cache/kdev-control/runs/recovery-notices/relocation-desktop.png": "02aecd346d5a23480e875b67afff53447c091b51b49ff509de6b4daef8301ae5",
      "~/.cache/kdev-control/runs/recovery-notices/pr/relocation-phone.png": "ade38e92a4088380c3b62eb5befa3ee8dc03e8d1273eec6a4967ef561240f833"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/recovery-notices/relocation-desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "States that files are safe and offers one action.",
        "visual": "Same bar shape as the other causes."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/recovery-notices/pr/relocation-phone.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "States that files are safe and offers one action.",
        "visual": "Same bar shape as the other causes."
      }
    }
  },
  {
    "id": "cause-variants",
    "attempt": 1,
    "revision": "139d5c9a5fdfd833879398ab167c4bbac05c8d08",
    "digest": "ebbef2ee95d714fd6a34fcba9a11c4e96aa0bce24f18d9c68dfd97f83636201c",
    "command": "cd apps/web && npx vitest run components/task",
    "observed": "Variant component tests passed.",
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
