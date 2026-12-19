---
id: "06-shared-source-picker"
specification_version: 1
title: "New Task source picker in Quick Chat"
status: done
wave: 3
depends_on: ["05-environment-chooser"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-QUICK-CHAT-SETUP-004
acceptance_criteria:
  - AC-TASKS-QUICK-CHAT-SETUP-004.1
  - AC-TASKS-QUICK-CHAT-SETUP-004.2
  - AC-TASKS-QUICK-CHAT-SETUP-004.3
  - AC-TASKS-QUICK-CHAT-SETUP-004.4
  - AC-TASKS-QUICK-CHAT-SETUP-004.5
system_design:
  - ../../specs/tasks/system-design/quick-chat-setup-environment.md
---

# Task 06: New Task source picker in Quick Chat

## Summary

Accept `workspace_sources` on the Quick Chat POST and replace the Quick Chat repository picker with New Task's Repositories/Folders/Sets menu and chips.

## In scope

- Server: parse `workspace_sources` (`parseHTTPWorkspaceSources`, no fresh branch), typed `quick_chat_creation_rejected` for all validation (incl. existing `validateRepositories`), convert `repositories`, pass to `CreateTask`; folder-aware `quickChatParamsForExisting` / `prepareExistingQuickChatProfile`.
- Web: `DesktopWorkspaceSourceMenu`/`WorkspaceSourceMenuContent` and mixed chips inside the composer; New Task helper text.
- Remember expanded sources (no set IDs) through 04's record; hide fresh-branch controls via prop.

## Out of scope

- Remote folder transfer.
- Configuration-chat sources.

## Acceptance

- Folders, sets, and remote repositories can be added on desktop and phone.
- Repository chats stay isolated unless Local is explicitly chosen; folder-only switches to Local visibly.
- Server rejects invalid sources without allocating.

## ASCII UI preview

UI-01/UI-02 chips and Add menu (AC-TASKS-QUICK-CHAT-SETUP-004.1, .5). See [plan](plan.md#ascii-ui-preview).

```text
| [web-app · main  x] [~/notes (folder)  x]  |
| [+] -> [Repositories | Folders | Sets]       |
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/task/handlers/quick_chat_creation.go",
    "apps/backend/internal/task/handlers/quick_chat_creation_identity_test.go",
    "apps/backend/internal/task/handlers/quick_chat_executor_profile.go",
    "apps/backend/internal/task/handlers/quick_chat_workspace_sources_test.go",
    "apps/backend/internal/task/handlers/task_http_handlers.go",
    "apps/web/components/quick-chat/quick-chat-creation.ts",
    "apps/web/components/quick-chat/quick-chat-setup.test.tsx",
    "apps/web/components/quick-chat/quick-chat-setup.tsx",
    "apps/web/components/quick-chat/use-quick-chat-creation.ts",
    "apps/web/components/quick-chat/use-quick-chat-source-selection.ts",
    "apps/web/components/quick-chat/use-quick-chat-sources.ts",
    "apps/web/components/task-create-dialog-mixed-repository-actions.ts",
    "apps/web/components/task-create-dialog-mixed-repository-chips-surfaces.tsx",
    "apps/web/components/task-create-dialog-mixed-repository-chips.test.tsx",
    "apps/web/components/task-create-dialog-mixed-repository-chips.tsx",
    "apps/web/components/task-create-dialog-mixed-repository-picker.ts",
    "apps/web/components/task-create-dialog-mixed-repository-types.ts",
    "apps/web/components/task-create-dialog-mobile-branch-hydrators.tsx",
    "apps/web/components/task-create-dialog-mobile-mixed-repository-surface.tsx",
    "apps/web/components/task-create-dialog-pill-surfaces.tsx",
    "apps/web/components/task-create-dialog-pill.test.tsx",
    "apps/web/components/task-create-dialog-remote-origin-inspection.ts",
    "apps/web/components/task-create-dialog-remote-repo-chip.mobile.test.tsx",
    "apps/web/components/task-create-dialog-remote-repo-chips.tsx",
    "apps/web/components/task-create-dialog-repository-picker-results.tsx",
    "apps/web/components/task-create-dialog-workspace-repo-chips.tsx",
    "apps/web/components/task-create-dialog-workspace-source-menu.tsx",
    "apps/web/components/task/chat/context-items/context-zone.test.tsx",
    "apps/web/components/task/chat/context-items/context-zone.tsx",
    "apps/web/components/task/mobile/mobile-picker-sheet.tsx",
    "apps/web/e2e/helpers/api-client.ts",
    "apps/web/e2e/tests/chat/mobile-quick-chat-opening-composer.spec.ts",
    "apps/web/e2e/tests/chat/mobile-quick-chat-sources.spec.ts",
    "apps/web/e2e/tests/chat/quick-chat-dirty-delete-helpers.ts",
    "apps/web/e2e/tests/chat/quick-chat-helpers.ts",
    "apps/web/e2e/tests/chat/quick-chat-sources-flow.ts",
    "apps/web/e2e/tests/chat/quick-chat-sources.spec.ts",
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
    "docs/decisions/2026-12-15-quick-chat-kubernetes-repositories.md",
    "docs/decisions/2026-12-16-quick-chat-task-sources-and-executors.md",
    "docs/public/use-kandev.md",
    "docs/specs/tasks/requirements/quick-chat-repository-context.md"
  ],
  "scenarios": [
    {
      "id": "folder-chat",
      "ac": [
        "AC-TASKS-QUICK-CHAT-SETUP-004.1",
        "AC-TASKS-QUICK-CHAT-SETUP-004.3"
      ],
      "setup": "host folder with a file",
      "action": "add folder, Send",
      "expected": "Local switch notice; agent lists the file",
      "check": "managed Playwright quick-chat-sources.spec.ts",
      "surfaces": [
        "desktop",
        "phone"
      ],
      "owner": "06-shared-source-picker"
    },
    {
      "id": "set-and-isolation",
      "ac": [
        "AC-TASKS-QUICK-CHAT-SETUP-004.2",
        "AC-TASKS-QUICK-CHAT-SETUP-004.3"
      ],
      "setup": "dirty checkout on branch feat; set with two repos",
      "action": "apply set, Send on Worktree",
      "expected": "both repos present; source checkout branch and dirty files unchanged",
      "check": "managed Playwright quick-chat-sources.spec.ts + git status readback",
      "surfaces": [
        "desktop"
      ],
      "owner": "06-shared-source-picker"
    },
    {
      "id": "mixed-shape-reject",
      "ac": [
        "AC-TASKS-QUICK-CHAT-SETUP-004.2"
      ],
      "setup": "POST with repositories and workspace_sources",
      "action": "submit",
      "expected": "400 with error_code quick_chat_creation_rejected, no task; browser keeps draft",
      "check": "go test ./internal/task/handlers -run QuickChatWorkspaceSources",
      "surfaces": [],
      "owner": "06-shared-source-picker"
    },
    {
      "id": "folder-retry",
      "ac": [
        "AC-TASKS-QUICK-CHAT-SETUP-004.2"
      ],
      "setup": "incomplete folder-only creation",
      "action": "same-token retry",
      "expected": "same task, folder kept, Local binding",
      "check": "go test ./internal/task/handlers -run QuickChatWorkspaceSourcesRetry",
      "surfaces": [],
      "owner": "06-shared-source-picker"
    },
    {
      "id": "config-hidden",
      "ac": [
        "AC-TASKS-QUICK-CHAT-SETUP-004.4",
        "AC-TASKS-QUICK-CHAT-SETUP-004.5"
      ],
      "setup": "config toggle on",
      "action": "render",
      "expected": "no chips, Add disabled; phone sheet 44px targets",
      "check": "vitest quick-chat-setup.test.tsx + Playwright phone",
      "surfaces": [
        "desktop",
        "phone"
      ],
      "owner": "06-shared-source-picker"
    },
    {
      "id": "mobile-source-focus-return",
      "ac": [
        "AC-TASKS-QUICK-CHAT-SETUP-004.5"
      ],
      "setup": "Quick Chat is open on a phone with its source picker available in the composer toolbar",
      "action": "open the source sheet, select a local repository, then reopen it with Enter and close it with Escape",
      "expected": "the sheet closes after selection, focus returns to the source trigger, and keyboard activation and dismissal remain available",
      "check": "managed Playwright mobile-quick-chat-opening-composer.spec.ts test 'opens the phone picker and delivers the opening prompt'",
      "surfaces": [
        "phone"
      ],
      "owner": "06-shared-source-picker"
    }
  ],
  "deleted": [
    "apps/web/components/quick-chat/quick-chat-repository-action.tsx",
    "apps/web/components/quick-chat/quick-chat-repository-action.test.tsx",
    "apps/web/components/quick-chat/quick-chat-mobile-repository-chip.tsx"
  ]
}
```

## Verification

Highest risk: a repository chat modifying the user's checkout. Read back `git status` and the branch of the source checkout after the chat. Each scenario above lists its AC, setup, action, expected effect and check.

```bash
(cd apps/backend && go test -trimpath ./internal/task/handlers -run 'QuickChat' -count=1)
(cd apps && pnpm --filter @kandev/web test -- --run components/quick-chat components/task-create-dialog)
(cd apps && pnpm --filter @kandev/web run i18n:check)
(cd apps/web && pnpm e2e:run --project chromium tests/chat/quick-chat-sources.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/chat/mobile-quick-chat-sources.spec.ts)
```

## Files likely touched

- `apps/backend/internal/task/handlers/task_http_handlers.go`
- `apps/backend/internal/task/handlers/quick_chat_creation.go`
- `apps/backend/internal/task/handlers/quick_chat_executor_profile.go`
- `apps/backend/internal/task/handlers/quick_chat_workspace_sources_test.go`
- `apps/web/lib/api/domains/workspace-api.ts`
- `apps/web/components/quick-chat/quick-chat-setup.tsx`
- `apps/web/components/quick-chat/quick-chat-setup.test.tsx`
- `apps/web/components/quick-chat/quick-chat-creation.ts`
- `apps/web/components/quick-chat/use-quick-chat-creation.ts`
- `apps/web/components/task-create-dialog-workspace-repo-chips.tsx`
- `apps/web/components/task-create-dialog-workspace-source-menu.tsx`
- `apps/web/components/task-create-dialog-mixed-repository-chips-surfaces.tsx`
- `apps/web/e2e/tests/chat/quick-chat-sources.spec.ts`
- `docs/public/use-kandev.md`
- `apps/web/src/locales/*`

## Dependencies

05-environment-chooser

## Risks

- The shared New Task components assume the task form's state; extract props, don't fork. The legacy `repositories` path must keep working for API callers.

## Parallelism

`sequential`

## Inputs

- [System design](../../specs/tasks/system-design/quick-chat-setup-environment.md)
- [Plan](plan.md)

## Results

```json
[
  {
    "id": "folder-chat",
    "attempt": 1,
    "revision": "b6c93146a811d76e7157ae0e07c6406d72e99001 (dirty workspace; current order digest identifies inputs)",
    "digest": "2a12a954cdb5c86a77219f9d2dd700061a0111e408a536703451e9109837fe95",
    "observed": "Managed desktop and phone Playwright flows passed without intercepting the launch. The prompt awaits the relative path `folder-source.txt` from the mock agent process working directory, then returns `folder file visible`; API readback confirms the Local executor profile. This is an agent-process accessibility probe, not a directory-listing operation.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/kandev-run.e2e.kOPQxc8I.log",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/kandev-run.e2e.Y8EmUbHp.log",
      "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat-sources-flow--folder-source-desktop.png",
      "docs/plans/quick-chat-setup-environment/evidence/phone/quick-chat-sources-flow--folder-source-phone.png",
      "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat--dirty-delete-desktop.png",
      "docs/plans/quick-chat-setup-environment/evidence/phone/mobile-quick-chat-repository--dirty-delete-mobile.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/kandev-run.e2e.Y8EmUbHp.log": "49b0e2d57842efd0d6553b8eaa2edc7cffc654ac62f20e9b1f45d0ea867c6de4",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/kandev-run.e2e.kOPQxc8I.log": "d2b446d18da9e9e752848db9b28fe0cb5e2ee231fac9f54c2cd2cbe6840cbd5f",
      "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat--dirty-delete-desktop.png": "be78156d90e98ff63b990eebf6324bb7e1ce36a09f8160716fa7e2f22442c75d",
      "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat-sources-flow--folder-chat-launched-desktop.png": "5dc969963ea172aabc5e0f59dac25da298c31eb8745ff3a138bd6a3f32674b4a",
      "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat-sources-flow--folder-source-desktop.png": "621728c3e93011cc34d25ab841d2f27a1d7e21195afecfa4edb1b8a125e083a7",
      "docs/plans/quick-chat-setup-environment/evidence/phone/mobile-quick-chat-repository--dirty-delete-mobile.png": "e737bc40c03b5f94d68c957457043d2dbea4cf92f74299616ec24e0d4fd69667",
      "docs/plans/quick-chat-setup-environment/evidence/phone/quick-chat-sources-flow--folder-chat-launched-phone.png": "28aba7e56edebdfa7fab34553f57244f02fa598f8918955539bd938212706a42",
      "docs/plans/quick-chat-setup-environment/evidence/phone/quick-chat-sources-flow--folder-source-phone.png": "0c1da6ecc2446e44f7f57d21a335bb93020c18e56dcf12be1897782eb685280c"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat-sources-flow--folder-chat-launched-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The selected folder and agent response proving access are visible in the transcript.",
        "visual_verdict": "pass",
        "visual": "The source and sentinel response are readable in the desktop conversation."
      },
      "phone": {
        "capture": "docs/plans/quick-chat-setup-environment/evidence/phone/quick-chat-sources-flow--folder-chat-launched-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone flow shows the folder source and agent response after relative-path access succeeds.",
        "visual_verdict": "pass",
        "visual": "The source chip, response, and composer remain usable on phone."
      }
    }
  },
  {
    "id": "set-and-isolation",
    "attempt": 1,
    "revision": "b6c93146a811d76e7157ae0e07c6406d72e99001 (dirty workspace; current order digest identifies inputs)",
    "digest": "2a12a954cdb5c86a77219f9d2dd700061a0111e408a536703451e9109837fe95",
    "observed": "The desktop repository-set E2E applied both sources, read their marker files from isolated Worktrees, and compared branch/dirty-file state before and after without changing source checkouts. The same desktop and phone source runs also passed remote-repository selection and phone set rendering; those captures are supplemental source-picker evidence.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/desktop-sources-final.log",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/kandev-run.e2e.kOPQxc8I.log",
      "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat-sources-flow--repository-set-desktop.png",
      "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat-sources-flow--remote-source-desktop.png",
      "docs/plans/quick-chat-setup-environment/evidence/phone/quick-chat-sources-flow--remote-source-phone.png",
      "docs/plans/quick-chat-setup-environment/evidence/phone/quick-chat-sources-flow--repository-set-phone.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/desktop-sources-final.log": "c5fdf24f8f2aa2291b83ac5afcef1f593e1a8db0b968dcc8c13f3f2ad6680097",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/kandev-run.e2e.kOPQxc8I.log": "d2b446d18da9e9e752848db9b28fe0cb5e2ee231fac9f54c2cd2cbe6840cbd5f",
      "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat-sources-flow--repository-set-desktop.png": "29fc1bfca6746004f8969c8f1cc59080a55684da53f3b940c88c0de0eb87952a",
      "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat-sources-flow--repository-set-isolation-desktop.png": "a6d68581b6379e4237cdcd5956328cd7bb5f49f1d7cb743842a4cee530146b03",
      "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat-sources-flow--remote-source-desktop.png": "7c85340cfcd8e10dd70893610866bdf4abc8eacadea02542cb0dafba9eb10bce",
      "docs/plans/quick-chat-setup-environment/evidence/phone/quick-chat-sources-flow--remote-source-phone.png": "db64df164b139e0d5783da4b488a82041b85650db97928b2f6a16f847776dc76",
      "docs/plans/quick-chat-setup-environment/evidence/phone/quick-chat-sources-flow--repository-set-phone.png": "72b36ae8276a09d53290cf0991b9a555b89ab1f4bfffc6e3243053aa77e1ce0e"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat-sources-flow--repository-set-isolation-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Both selected repositories are represented while the source checkout remains protected.",
        "visual_verdict": "pass",
        "visual": "The two source chips and Worktree state are readable; API/filesystem checks confirm isolation."
      }
    }
  },
  {
    "id": "mixed-shape-reject",
    "attempt": 1,
    "revision": "b6c93146a811d76e7157ae0e07c6406d72e99001 (dirty workspace; current order digest identifies inputs)",
    "digest": "2a12a954cdb5c86a77219f9d2dd700061a0111e408a536703451e9109837fe95",
    "observed": "Backend handler tests passed with a typed rejection for mixed `repositories` and `workspace_sources` payload shapes.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/wo05-quick-chat-handlers.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/wo05-quick-chat-handlers.log": "3b05efffc59d162beabacb16b264a4e6625fd3d54acac625c0066b6dcbc1ff18"
    },
    "verdict": "pass"
  },
  {
    "id": "folder-retry",
    "attempt": 1,
    "revision": "b6c93146a811d76e7157ae0e07c6406d72e99001 (dirty workspace; current order digest identifies inputs)",
    "digest": "2a12a954cdb5c86a77219f9d2dd700061a0111e408a536703451e9109837fe95",
    "observed": "Backend handler tests passed for same-creation-identity retries after folder-aware creation is incomplete.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/wo05-quick-chat-handlers.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/wo05-quick-chat-handlers.log": "3b05efffc59d162beabacb16b264a4e6625fd3d54acac625c0066b6dcbc1ff18"
    },
    "verdict": "pass"
  },
  {
    "id": "config-hidden",
    "attempt": 1,
    "revision": "b6c93146a811d76e7157ae0e07c6406d72e99001 (dirty workspace; current order digest identifies inputs)",
    "digest": "2a12a954cdb5c86a77219f9d2dd700061a0111e408a536703451e9109837fe95",
    "observed": "Desktop and phone configuration-mode flows passed with repository and folder source controls hidden.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261217/desktop-final-green-attempt-37/run.log",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261217/mobile-final-attempt-38/run.log",
      "docs/plans/quick-chat-setup-environment/evidence/configuration-source-hidden-phone.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261217/desktop-final-green-attempt-37/run.log": "49560a135a97b734d21ea3ffa880dc91d8539d4804b9bed6d24e05e11a94ba2e",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261217/mobile-final-attempt-38/run.log": "ce300d8ba0b429f991ab78f406fa705099851a9fa1298cf96d93502ab2d9624b",
      "docs/plans/quick-chat-setup-environment/evidence/configuration-source-hidden-phone.png": "a45e37033d82a03105613a84a20835613c165246fcd944476cef958639bf2c1b",
      "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat-opening-composer--configuration-source-hidden-desktop.png": "0507593082004c39013668146c2ba53d8ec146f7c2882fa05103231b8012368e",
      "docs/plans/quick-chat-setup-environment/evidence/phone/mobile-quick-chat-opening-composer--configuration-source-hidden-phone.png": "c1f9f48745d4fe145c06557d2c457883a84215ee1d5b7ea196567aaf98ea4aee"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat-opening-composer--configuration-source-hidden-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Configuration mode leaves the source controls hidden and keeps the prompt composer clear.",
        "visual_verdict": "pass",
        "visual": "The configuration composer and toolbar remain uncluttered."
      },
      "phone": {
        "capture": "docs/plans/quick-chat-setup-environment/evidence/phone/mobile-quick-chat-opening-composer--configuration-source-hidden-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Phone configuration mode hides source controls while keeping the prompt and primary action available.",
        "visual_verdict": "pass",
        "visual": "The phone composer remains clear and usable without horizontal overflow."
      }
    }
  },
  {
    "id": "mobile-source-focus-return",
    "attempt": 1,
    "revision": "b6c93146a811d76e7157ae0e07c6406d72e99001 (dirty workspace; current order digest identifies inputs)",
    "digest": "2a12a954cdb5c86a77219f9d2dd700061a0111e408a536703451e9109837fe95",
    "observed": "The phone source-picker focus-return E2E passed after selection; focus returned to the connected toolbar trigger and keyboard reopening/dismissal worked.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/phone-sources-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/phone-sources-final.log": "5f5999e3bd4231515b26c2dd24d32e712f9f39cda4f020761df07787de14ea77",
      "docs/plans/quick-chat-setup-environment/evidence/phone/mobile-quick-chat-opening-composer--source-picker-focus-return-phone.png": "57e6788270429ae571790e79c797e4f61642e1f91775e0cd51bd7346a4198a3d"
    },
    "verdict": "pass",
    "review": {
      "phone": {
        "capture": "docs/plans/quick-chat-setup-environment/evidence/phone/mobile-quick-chat-opening-composer--source-picker-focus-return-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "After the sheet closes, the source trigger remains the natural next control and can be reopened from the keyboard.",
        "visual_verdict": "pass",
        "visual": "The bottom sheet closes cleanly and the source trigger remains visible in the phone toolbar."
      }
    }
  }
]
```