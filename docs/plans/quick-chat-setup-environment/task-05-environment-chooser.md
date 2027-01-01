---
id: "05-environment-chooser"
specification_version: 1
title: "Environment chooser"
status: done
wave: 2
depends_on: ["02-auth-environment-label", "04-remembered-setup"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-QUICK-CHAT-SETUP-003
acceptance_criteria:
  - AC-TASKS-QUICK-CHAT-SETUP-003.1
  - AC-TASKS-QUICK-CHAT-SETUP-003.2
  - AC-TASKS-QUICK-CHAT-SETUP-003.3
  - AC-TASKS-QUICK-CHAT-SETUP-003.4
  - AC-TASKS-QUICK-CHAT-SETUP-003.5
  - AC-TASKS-QUICK-CHAT-SETUP-003.6
  - AC-TASKS-QUICK-CHAT-SETUP-003.7
system_design:
  - ../../specs/tasks/system-design/quick-chat-setup-environment.md
---

# Task 05: Environment chooser

## Summary

Add a toolbar environment control that offers New Task's executors/profiles, honor explicit pairs for every executor kind on the server, remove the destination row and warnings, and move the agent profile picker into the toolbar next to Send.

## In scope

- Server: relax `bindQuickChatProfile` (no repo requirement, all New Task executor kinds incl. plugins); validate pairs with New Task checks.
- Web: `EnvironmentAction` popover/sheet; per-setup explicit tracking (remembered Local -> Worktree on repo add); agent-switch block; profile-required state.
- Move `QuickChatAgentPicker` into the toolbar's right section before Send with a compact trigger matching the session `ModelSelector`; phone trigger truncates and opens the touch drawer.
- Environment label in `status-message.tsx` preparation entry; delete `quick-chat-destination.tsx`.

## Out of scope

- Source picker (06).
- Changing environments of existing chats.

## Acceptance

- Desktop and phone can choose Worktree, Local, Docker, and Kubernetes when available; disabled entries show reasons.
- An explicit choice binds the session and survives a lost response.
- No destination row, fallback warning, or agent field remains below the composer; the agent picker sits before Send on desktop and phone.

## ASCII UI preview

UI-01/UI-02 env menu and agent picker (AC-TASKS-QUICK-CHAT-SETUP-003.1–.2, .7). See [plan](plan.md#ascii-ui-preview).

```text
[+] [clip] [env: Worktree v] [gear]   [@ Copilot · Sonnet v] [Send]
+-------------------------------+
| * Worktree (isolated)         |
|   Local (uses your checkout)  |
|   Docker · default            |
+-------------------------------+
```

UI-06 (AC-TASKS-QUICK-CHAT-SETUP-003.4)

```text
[>_] Environment prepared · K8s · Dev                    Show details
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/task/handlers/quick_chat_executor_profile.go",
    "apps/backend/internal/task/handlers/quick_chat_kubernetes_test.go",
    "apps/backend/internal/task/handlers/task_http_handlers.go",
    "apps/backend/internal/task/handlers/task_http_quick_chat_executor_profile_test.go",
    "apps/web/components/quick-chat/quick-chat-agent-picker.tsx",
    "apps/web/components/quick-chat/quick-chat-environment-action.test.tsx",
    "apps/web/components/quick-chat/quick-chat-environment-action.tsx",
    "apps/web/components/quick-chat/quick-chat-environment-model.test.ts",
    "apps/web/components/quick-chat/quick-chat-environment-model.ts",
    "apps/web/components/quick-chat/quick-chat-setup-fields.tsx",
    "apps/web/components/quick-chat/quick-chat-setup-layout.tsx",
    "apps/web/components/quick-chat/quick-chat-setup-profile-validation.test.tsx",
    "apps/web/components/quick-chat/quick-chat-setup-test-support.tsx",
    "apps/web/components/quick-chat/quick-chat-setup-utils.ts",
    "apps/web/components/quick-chat/quick-chat-setup.tsx",
    "apps/web/components/quick-chat/use-quick-chat-agent-selection.ts",
    "apps/web/components/quick-chat/use-quick-chat-environment.ts",
    "apps/web/components/quick-chat/use-quick-chat-setup-environment.ts",
    "apps/web/components/session/prepare-progress-session-info.tsx",
    "apps/web/components/session/prepare-progress.test.tsx",
    "apps/web/components/session/prepare-progress.tsx",
    "apps/web/components/task-create-dialog-options.tsx",
    "apps/web/components/task-create-dialog-repo-base-branch.tsx",
    "apps/web/components/task-create-dialog-repository-branch-data.test.tsx",
    "apps/web/components/task-create-dialog-selectors.tsx",
    "apps/web/components/task-create-dialog-workspace-repo-chips.tsx",
    "apps/web/components/task/chat/messages/status-message.test.tsx",
    "apps/web/components/task/chat/messages/status-message.tsx",
    "apps/web/e2e/fixtures/docker-test-base.ts",
    "apps/web/e2e/helpers/http-git-server.test.ts",
    "apps/web/e2e/helpers/http-git-server.ts",
    "apps/web/e2e/tests/chat/mobile-quick-chat-plugin-executor.spec.ts",
    "apps/web/e2e/tests/chat/mobile-quick-chat-repository.spec.ts",
    "apps/web/e2e/tests/chat/quick-chat-environment-flow.ts",
    "apps/web/e2e/tests/chat/quick-chat-helpers.ts",
    "apps/web/e2e/tests/chat/quick-chat-plugin-executor.spec.ts",
    "apps/web/e2e/tests/chat/quick-chat.spec.ts",
    "apps/web/e2e/tests/docker/quick-chat-environment.spec.ts",
    "apps/web/lib/api/domains/workspace-api.ts",
    "apps/web/src/locales/en/chat.json",
    "apps/web/src/locales/fr/chat.json",
    "apps/web/src/locales/ja/chat.json",
    "apps/web/src/locales/ko/chat.json",
    "apps/web/src/locales/pseudo/chat.json",
    "apps/web/src/locales/pt-pt/chat.json",
    "apps/web/src/locales/zh-cn/chat.json",
    "apps/web/src/locales/zh-hk/chat.json",
    "apps/web/src/locales/zh-tw/chat.json",
    "docs/public/executors.md",
    "docs/public/use-kandev.md",
    "docs/specs/tasks/requirements/quick-chat-kubernetes-repositories.md",
    "docs/specs/tasks/system-design/quick-chat-kubernetes-repositories.md",
    "docs/specs/tasks/system-design/quick-chat-opening-composer.md"
  ],
  "scenarios": [
    {
      "id": "duplicate-environment-label",
      "ac": [
        "AC-TASKS-QUICK-CHAT-SETUP-003.2"
      ],
      "setup": "a phone environment option has the same executor and profile label",
      "action": "open the environment sheet",
      "expected": "the matching executor badge is hidden so the environment name appears once",
      "check": "Vitest quick-chat-environment-action.test.tsx",
      "surfaces": [],
      "owner": "05-environment-chooser"
    },
    {
      "id": "choose-docker",
      "ac": [
        "AC-TASKS-QUICK-CHAT-SETUP-003.2",
        "AC-TASKS-QUICK-CHAT-SETUP-003.3"
      ],
      "setup": "Docker executor available, repo selected",
      "action": "pick Docker · default, Send",
      "expected": "session executor_profile_id = Docker profile (API readback); repo cloned",
      "check": "managed Playwright quick-chat.spec.ts and quick-chat-environment.spec.ts on containers",
      "surfaces": [
        "desktop",
        "phone"
      ],
      "owner": "05-environment-chooser"
    },
    {
      "id": "disabled-reason",
      "ac": [
        "AC-TASKS-QUICK-CHAT-SETUP-003.2"
      ],
      "setup": "agent not configured on SSH",
      "action": "open chooser",
      "expected": "SSH disabled with reason",
      "check": "vitest quick-chat-environment-action.test.tsx",
      "surfaces": [
        "desktop",
        "phone"
      ],
      "owner": "05-environment-chooser"
    },
    {
      "id": "binding-retained",
      "ac": [
        "AC-TASKS-QUICK-CHAT-SETUP-003.4"
      ],
      "setup": "chat on K8s",
      "action": "change workspace default, resume",
      "expected": "still K8s; preparation entry shows K8s · Dev, not a UUID",
      "check": "go test ./internal/task/handlers -run QuickChat + vitest status-message.test.tsx",
      "surfaces": [
        "desktop"
      ],
      "owner": "05-environment-chooser"
    },
    {
      "id": "agent-switch-and-local",
      "ac": [
        "AC-TASKS-QUICK-CHAT-SETUP-003.3"
      ],
      "setup": "remembered Local, no sources",
      "action": "add a repo; then switch to an agent unsupported on the env",
      "expected": "switches to Worktree with notice; then Send blocked with compatible options, env unchanged",
      "check": "vitest quick-chat-environment-action.test.tsx",
      "surfaces": [
        "desktop",
        "phone"
      ],
      "owner": "05-environment-chooser"
    },
    {
      "id": "profile-required",
      "ac": [
        "AC-TASKS-QUICK-CHAT-SETUP-003.6"
      ],
      "setup": "default executor K8s with two profiles, no history",
      "action": "open setup",
      "expected": "chooser asks for profile; Send blocked",
      "check": "vitest quick-chat-environment-action.test.tsx",
      "surfaces": [
        "desktop"
      ],
      "owner": "05-environment-chooser"
    },
    {
      "id": "repo-free-plugin",
      "ac": [
        "AC-TASKS-QUICK-CHAT-SETUP-003.2"
      ],
      "setup": "no sources, plugin executor pair",
      "action": "POST",
      "expected": "bound to plugin profile",
      "check": "go test ./internal/task/handlers -run QuickChatExecutorPair",
      "surfaces": [],
      "owner": "05-environment-chooser"
    },
    {
      "id": "no-warning-rows",
      "ac": [
        "AC-TASKS-QUICK-CHAT-SETUP-003.5",
        "AC-TASKS-QUICK-CHAT-SETUP-003.1",
        "AC-TASKS-QUICK-CHAT-SETUP-003.7"
      ],
      "setup": "SSH default + repo",
      "action": "render setup, pick another agent profile from the toolbar, Send",
      "expected": "environment and agent controls in the toolbar, agent picker immediately before Send, Send visible on phone; no row below composer; session model selector occupies the same position after start",
      "check": "managed Playwright mobile-quick-chat-repository.spec.ts",
      "surfaces": [
        "desktop",
        "phone"
      ],
      "owner": "05-environment-chooser"
    }
  ],
  "deleted": [
    "apps/web/components/quick-chat/quick-chat-destination.tsx",
    "apps/web/components/quick-chat/quick-chat-destination.test.tsx",
    "apps/web/e2e/tests/chat/quick-chat-destination-flow.ts"
  ]
}
```

## Verification

Verify bindings by API readback; the label alone is not proof. Each scenario above lists its AC, setup, action, expected effect and check.

```bash
(cd apps/backend && go test -trimpath ./internal/task/handlers -run QuickChat -count=1)
(cd apps && pnpm --filter @kandev/web test -- --run components/quick-chat components/task/chat/messages/status-message)
(cd apps && pnpm --filter @kandev/web run i18n:check)
(cd apps/web && pnpm e2e:run --project chromium tests/chat/quick-chat.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/chat/mobile-quick-chat-repository.spec.ts)
(cd apps/web && KANDEV_E2E_CONTAINERS=1 pnpm e2e:run --project=containers tests/docker/quick-chat-environment.spec.ts)
```

## Files likely touched

- `apps/backend/internal/task/handlers/quick_chat_executor_profile.go`
- `apps/backend/internal/task/handlers/task_http_quick_chat_executor_profile_test.go`
- `apps/backend/internal/task/handlers/quick_chat_kubernetes_test.go`
- `apps/backend/internal/task/handlers/task_http_handlers.go`
- `apps/web/lib/api/domains/workspace-api.ts`
- `apps/web/components/task/chat/messages/status-message.tsx`
- `apps/web/components/task/chat/messages/status-message.test.tsx`
- `apps/web/components/quick-chat/quick-chat-environment-action.tsx`
- `apps/web/components/quick-chat/quick-chat-environment-action.test.tsx`
- `apps/web/components/quick-chat/quick-chat-setup.tsx`
- `apps/web/components/quick-chat/quick-chat-setup-fields.tsx`
- `apps/web/components/quick-chat/quick-chat-agent-picker.tsx`
- `apps/web/components/quick-chat/use-quick-chat-agent-selection.ts`
- `apps/web/components/task-create-dialog-selectors.tsx`
- `apps/web/e2e/tests/chat/quick-chat-environment-flow.ts`
- `apps/web/e2e/tests/chat/quick-chat.spec.ts`
- `apps/web/e2e/tests/chat/mobile-quick-chat-repository.spec.ts`
- `apps/web/e2e/tests/docker/quick-chat-environment.spec.ts`
- `docs/public/use-kandev.md`
- `docs/public/executors.md`
- `apps/web/src/locales/*`

## Dependencies

02-auth-environment-label, 04-remembered-setup

## Risks

- Executors other than Kubernetes are new for repository chats; record any executor kind without real evidence as a gap.

## Parallelism

`sequential`

## Inputs

- [System design](../../specs/tasks/system-design/quick-chat-setup-environment.md)
- [Plan](plan.md)

## Results

```json
[
  {
    "id": "choose-docker",
    "attempt": 1,
    "revision": "b6c93146a811d76e7157ae0e07c6406d72e99001 (dirty workspace; current order digest identifies inputs)",
    "digest": "82fe6ab04d56909d55044c14f6b9519d1963e709c4fa063e08cb2115d0cc91ef",
    "observed": "The containers project launched Quick Chat with the Docker profile, read the parent profile and container from the API, and verified the child launch. Phone chooser rendering was reviewed separately.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/docker-quick-chat-environment-rendered-bounds-playwright.log",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/docker-quick-chat-environment-rendered-bounds-final.log",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/kandev-run.e2e.S6GkJQ4P.log",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/kandev-run.e2e.8dScmNsN.log",
      "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat-environment-container--docker-launched-session.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/docker-quick-chat-environment-rendered-bounds-final.log": "18b76c4285fdc92946e1a0796732b7288f1cb116ba9d99348f3c8f0d1ed808f3",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/docker-quick-chat-environment-rendered-bounds-playwright.log": "a3e5c1d79f0f60cdae31868cb269227084c14819f5f2c3eecea81ad304213507",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/kandev-run.e2e.8dScmNsN.log": "15bd5fcea64085fe864eab0b3beba3a3e6f49e9e525a46cbc13241eae5f7aa40",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/kandev-run.e2e.S6GkJQ4P.log": "c09bea7d8fec14b58d5a3e468839bff24baf09219e9bdf0bfb7c7b3e41eb4221",
      "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat-environment-container--docker-launched-session.png": "4f5b84773778a59b512d374ffd7cf1d8bbab8374acfb7c3f76ef8de63d896e54",
      "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat-environment-container--docker-selected-setup.png": "eba42ead0605e18609b183991f5a874f334c71be5f77e393a55f391a04d57be9",
      "docs/plans/quick-chat-setup-environment/evidence/phone/quick-chat-environment-flow--environment-phone.png": "e05213f363dc9b2ed08b1133b0e98b89654d49fed9e6251e333b01d85997926d"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat-environment-container--docker-selected-setup.png",
        "simplicity_verdict": "pass",
        "simplicity": "Docker is selected beside the repository before Send, and the helper explains the resulting container.",
        "visual_verdict": "pass",
        "visual": "The selected profile and repository fit the desktop composer; Docker execution is independently verified by the containers E2E."
      },
      "phone": {
        "capture": "docs/plans/quick-chat-setup-environment/evidence/phone/quick-chat-environment-flow--environment-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone environment control exposes the Docker choice in its normal composer flow.",
        "visual_verdict": "pass",
        "visual": "The Docker profile label, helper text, and Send control remain visible at phone width."
      }
    }
  },
  {
    "id": "disabled-reason",
    "attempt": 1,
    "revision": "b6c93146a811d76e7157ae0e07c6406d72e99001 (dirty workspace; current order digest identifies inputs)",
    "digest": "82fe6ab04d56909d55044c14f6b9519d1963e709c4fa063e08cb2115d0cc91ef",
    "observed": "Desktop and phone chooser tests passed with the unavailable SSH reason visible and actionable choices clearly distinguished.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/kandev-run.e2e.S6GkJQ4P.log",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/kandev-run.e2e.8dScmNsN.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/kandev-run.e2e.8dScmNsN.log": "15bd5fcea64085fe864eab0b3beba3a3e6f49e9e525a46cbc13241eae5f7aa40",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/kandev-run.e2e.S6GkJQ4P.log": "c09bea7d8fec14b58d5a3e468839bff24baf09219e9bdf0bfb7c7b3e41eb4221",
      "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat-environment-flow--environment-disabled-reason-desktop.png": "3279348ba945d3b5cad0812d242680a29ed58907e7712952e685dbe5998014a5",
      "docs/plans/quick-chat-setup-environment/evidence/phone/quick-chat-environment-flow--environment-disabled-reason-phone.png": "586fcda01e28256c5f7ccad4ca49007a3ac8b2cd88ed4584eac8fd3d2536288c"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat-environment-flow--environment-disabled-reason-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The disabled SSH option explains why it cannot be selected, while usable environments remain available.",
        "visual_verdict": "pass",
        "visual": "The reason wraps within the chooser and does not cover other choices."
      },
      "phone": {
        "capture": "docs/plans/quick-chat-setup-environment/evidence/phone/quick-chat-environment-flow--environment-disabled-reason-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone sheet explains the disabled SSH option before the user chooses another executor.",
        "visual_verdict": "pass",
        "visual": "The disabled reason wraps in the sheet and the option rows remain usable."
      }
    }
  },
  {
    "id": "binding-retained",
    "attempt": 1,
    "revision": "b6c93146a811d76e7157ae0e07c6406d72e99001 (dirty workspace; current order digest identifies inputs)",
    "digest": "82fe6ab04d56909d55044c14f6b9519d1963e709c4fa063e08cb2115d0cc91ef",
    "observed": "Quick Chat profile-binding tests passed; the selected executor profile remains attached across workspace-default changes and resume. The launched session preparation entry shows a display label rather than a UUID.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/wo05-quick-chat-handlers.log",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/docker-quick-chat-environment-rendered-bounds-playwright.log",
      "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat-environment-flow--environment-desktop.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/docker-quick-chat-environment-rendered-bounds-playwright.log": "a3e5c1d79f0f60cdae31868cb269227084c14819f5f2c3eecea81ad304213507",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/wo05-quick-chat-handlers.log": "3b05efffc59d162beabacb16b264a4e6625fd3d54acac625c0066b6dcbc1ff18",
      "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat-environment-container--docker-launched-session.png": "4f5b84773778a59b512d374ffd7cf1d8bbab8374acfb7c3f76ef8de63d896e54",
      "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat-environment-flow--environment-desktop.png": "a01863b8bac02aad03dd081c881b777f927bc54b9b3d36af5afc2c52e84fcbdc"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat-environment-container--docker-launched-session.png",
        "simplicity_verdict": "pass",
        "simplicity": "The preparation entry presents the chosen environment name and profile as the user-facing value.",
        "visual_verdict": "pass",
        "visual": "The environment label is readable beside session status without exposing an identifier."
      }
    }
  },
  {
    "id": "agent-switch-and-local",
    "attempt": 1,
    "revision": "b6c93146a811d76e7157ae0e07c6406d72e99001 (dirty workspace; current order digest identifies inputs)",
    "digest": "82fe6ab04d56909d55044c14f6b9519d1963e709c4fa063e08cb2115d0cc91ef",
    "observed": "Environment model and Quick Chat browser tests passed: adding a repository switches remembered Local to Worktree, and an incompatible agent switch blocks Send without silently changing the selected executor.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261217/desktop-final-green-attempt-37/run.log",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261217/mobile-final-attempt-38/run.log",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/web-renderer-and-chooser-tests-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261217/desktop-final-green-attempt-37/run.log": "49560a135a97b734d21ea3ffa880dc91d8539d4804b9bed6d24e05e11a94ba2e",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261217/mobile-final-attempt-38/run.log": "ce300d8ba0b429f991ab78f406fa705099851a9fa1298cf96d93502ab2d9624b",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/web-renderer-and-chooser-tests-final.log": "7dcabaf6ce9794cae96c8942882a1acd66979692d1ab4cabe12ab9d9c7bb9af4",
      "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat--repository-help-desktop.png": "a25f1ce8586d04cc64ac6925b74ae772af9656326905f0e9b5ef1b54e4775d35",
      "docs/plans/quick-chat-setup-environment/evidence/phone/mobile-quick-chat-repository--repository-help-phone.png": "fc619e77129e431912e3adacfb0c9c15b8f1f9534ff116f54fa2b68ad714de4e"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat--repository-help-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The Local checkout impact is explained beside the selected environment before launch.",
        "visual_verdict": "pass",
        "visual": "The helper copy and environment controls remain clear in the desktop composer."
      },
      "phone": {
        "capture": "docs/plans/quick-chat-setup-environment/evidence/phone/mobile-quick-chat-repository--repository-help-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone flow keeps the environment change and Local checkout explanation visible.",
        "visual_verdict": "pass",
        "visual": "The explanation wraps without pushing the toolbar or Send out of reach."
      }
    }
  },
  {
    "id": "profile-required",
    "attempt": 1,
    "revision": "b6c93146a811d76e7157ae0e07c6406d72e99001 (dirty workspace; current order digest identifies inputs)",
    "digest": "82fe6ab04d56909d55044c14f6b9519d1963e709c4fa063e08cb2115d0cc91ef",
    "observed": "The desktop E2E test configured multiple profiles for the default executor and verified Send remains blocked until the user picks a profile.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/kandev-run.e2e.S6GkJQ4P.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/kandev-run.e2e.S6GkJQ4P.log": "c09bea7d8fec14b58d5a3e468839bff24baf09219e9bdf0bfb7c7b3e41eb4221",
      "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat-environment-flow--environment-profile-required-desktop.png": "5234887b6b2ad18f44171483698fe8877d544ffe2b975e48a49bc18a9f4c44f8"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat-environment-flow--environment-profile-required-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The missing-profile state says what to choose and keeps Send disabled.",
        "visual_verdict": "pass",
        "visual": "The profile menu and explanatory copy fit in the desktop setup view."
      }
    }
  },
  {
    "id": "repo-free-plugin",
    "attempt": 1,
    "revision": "b6c93146a811d76e7157ae0e07c6406d72e99001 (dirty workspace; current order digest identifies inputs)",
    "digest": "82fe6ab04d56909d55044c14f6b9519d1963e709c4fa063e08cb2115d0cc91ef",
    "observed": "Quick Chat handler and focused web tests passed for a plugin executor that requires no repository source.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/wo05-quick-chat-handlers.log",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/web-focused-vitest-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/web-focused-vitest-final.log": "3a8601f3b7e42b9f757d319a804ab6c6f597ae6be6bb9871e5dc6c50503cbe6f",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/wo05-quick-chat-handlers.log": "3b05efffc59d162beabacb16b264a4e6625fd3d54acac625c0066b6dcbc1ff18"
    },
    "verdict": "pass"
  },
  {
    "id": "no-warning-rows",
    "attempt": 1,
    "revision": "b6c93146a811d76e7157ae0e07c6406d72e99001 (dirty workspace; current order digest identifies inputs)",
    "digest": "82fe6ab04d56909d55044c14f6b9519d1963e709c4fa063e08cb2115d0cc91ef",
    "observed": "Desktop and phone composer tests passed with the agent picker in the toolbar and no redundant warning rows below the composer.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261217/desktop-final-green-attempt-37/run.log",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261217/mobile-final-attempt-38/run.log",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/web-focused-vitest-final.log",
      "docs/plans/quick-chat-setup-environment/evidence/toolbar-phone.png",
      "docs/plans/quick-chat-setup-environment/evidence/phone/mobile-quick-chat-repository--agent-profile-picker-phone.png",
      "docs/plans/quick-chat-setup-environment/evidence/phone/manifest.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261217/desktop-final-green-attempt-37/run.log": "49560a135a97b734d21ea3ffa880dc91d8539d4804b9bed6d24e05e11a94ba2e",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261217/mobile-final-attempt-38/run.log": "ce300d8ba0b429f991ab78f406fa705099851a9fa1298cf96d93502ab2d9624b",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/web-focused-vitest-final.log": "3a8601f3b7e42b9f757d319a804ab6c6f597ae6be6bb9871e5dc6c50503cbe6f",
      "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat-opening-composer--toolbar-desktop.png": "bd8088e7d25ee2862e5a47eb6a0e4214cfdd111e4fde2d0b4f0a555d0a165674",
      "docs/plans/quick-chat-setup-environment/evidence/phone/manifest.json": "b9859f229124de3f7897760f2cac74f871b6e9bb474e8929e20bb6d7967170b7",
      "docs/plans/quick-chat-setup-environment/evidence/phone/mobile-quick-chat-opening-composer--toolbar-phone.png": "1a63b251f99cd8dea7d76cd2c1d18443ffe64b382439281107913f35222f0092",
      "docs/plans/quick-chat-setup-environment/evidence/phone/mobile-quick-chat-repository--agent-profile-picker-phone.png": "ac864015298876c5de55ca240a14857a3bcd1d76acb9749f40930edcce2bbdb2",
      "docs/plans/quick-chat-setup-environment/evidence/toolbar-phone.png": "0fc1bea5736f2e09c8ea0ef963e2c5f6ac8547e25d06ab496074e61080ccd85f"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat-opening-composer--toolbar-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Environment, agent/model, and Send stay grouped in the composer toolbar without extra warning rows.",
        "visual_verdict": "pass",
        "visual": "Toolbar controls remain aligned and the composer remains uncluttered."
      },
      "phone": {
        "capture": "docs/plans/quick-chat-setup-environment/evidence/phone/mobile-quick-chat-opening-composer--toolbar-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone toolbar keeps the source, environment, agent, and primary action in the reachable lower control row.",
        "visual_verdict": "pass",
        "visual": "The compact toolbar stays visible and usable at phone width."
      }
    }
  },
  {
    "id": "duplicate-environment-label",
    "attempt": 1,
    "revision": "b6c93146a811d76e7157ae0e07c6406d72e99001 (dirty workspace; focused Vitest on 2026-12-19)",
    "observed": "Focused Vitest passed: the phone environment sheet renders the environment name once when the executor badge has the same label.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/review-r1/touched-vitest-post-format.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/review-r1/touched-vitest-post-format.log": "35f16e5203dd79a7c411798d30cd58f256da2e30ea2043e7dc15cc4bbb8f5817"
    },
    "verdict": "pass",
    "digest": "82fe6ab04d56909d55044c14f6b9519d1963e709c4fa063e08cb2115d0cc91ef"
  }
]
```


The phone sheet visual recheck for the duplicate-label polish is pending PR CI.