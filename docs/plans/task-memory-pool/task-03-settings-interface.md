---
id: "03-settings-interface"
specification_version: 1
title: "Add the settings interface"
status: done
wave: 3
depends_on:
  - 01-pool-and-join
  - 02-setting-and-wiring
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-TASK-MEMORY-001
  - REQ-EXECUTORS-TASK-MEMORY-002
  - REQ-EXECUTORS-TASK-MEMORY-003
  - REQ-EXECUTORS-TASK-MEMORY-004
  - REQ-EXECUTORS-TASK-MEMORY-005
acceptance_criteria:
  - AC-EXECUTORS-TASK-MEMORY-001.1
  - AC-EXECUTORS-TASK-MEMORY-001.3
  - AC-EXECUTORS-TASK-MEMORY-002.3
  - AC-EXECUTORS-TASK-MEMORY-003.1
  - AC-EXECUTORS-TASK-MEMORY-003.2
  - AC-EXECUTORS-TASK-MEMORY-003.5
  - AC-EXECUTORS-TASK-MEMORY-003.6
  - AC-EXECUTORS-TASK-MEMORY-004.2
  - AC-EXECUTORS-TASK-MEMORY-004.3
  - AC-EXECUTORS-TASK-MEMORY-004.5
  - AC-EXECUTORS-TASK-MEMORY-005.1
  - AC-EXECUTORS-TASK-MEMORY-005.2
  - AC-EXECUTORS-TASK-MEMORY-005.3
  - AC-EXECUTORS-TASK-MEMORY-005.4
  - AC-EXECUTORS-TASK-MEMORY-005.5
system_design:
  - ../../specs/executors/system-design/task-memory-pool.md
---

# Task 03: Add the settings interface

## Summary

Add the Task memory group to the Runtime tab on desktop and phone. Document the
setting, its reach on each executor and the lingering command.

## In scope

- The local and remote switches, slider, remote warning, information, state line, Pause and Resume, search entry and all locales.
- Desktop and phone browser tests and public documentation.

## Out of scope

- Changes to pool behavior or the settings contract.

## Acceptance

- The displayed state always comes from the server response, not the draft.
- A failed save keeps the draft, and retry succeeds.
- Members see the state but cannot change it.

## ASCII UI preview

From the [full preview](plan.md#ascii-ui-preview). Covers AC-EXECUTORS-TASK-MEMORY-002.3,
003.1, 003.2, 003.5, 003.6, 004.2, 004.3, 004.5 and 005.1 to 005.5.

```text
UI-01 Desktop: Settings > Preferences > Task behavior > Runtime

 Limit memory for tasks on this computer (i)                 [on ]
 Tasks share this limit. Kandev keeps the rest free.
 [===============================O//////////]
 16.5 GB for tasks                             5.5 GB kept free
 [Automatic] [Active] 3 processes stopped         [ Pause limit ]
 -----------------------------------------------------------------
 Limit memory for remote tasks                               [off]
 SSH hosts get an automatic limit based on their own memory.

 Remote draft:  (!) Running sessions keep their current limit.
                    This change applies to new sessions.
 Custom draft:  [Custom] Use automatic [Active at 16.5 GB]
 Local off:     no slider or status; the remote switch stays
 macOS/Windows: local switch off and disabled with [Linux only];
                the remote switch stays enabled

UI-02 Phone: same page

 Limit memory for tasks on this
 computer (i)                     [on ]
 Tasks share this limit. ...
 [====================O///////]
 16.5 GB for tasks     5.5 GB kept free
 [Automatic] [Active] 3 processes stopped
 [            Pause limit             ]
 --------------------------------------
 Limit memory for remote tasks    [off]
 SSH hosts get an automatic limit...
 (!) warning below, as on desktop

UI-03 State line in both layouts

 Paused       No limit until you resume or Kandev restarts  [ Resume ]
 Restart      Starts after Kandev restarts
 Inherited    Set by the Kandev that runs this one
 Unavailable  Linux must keep your user services running. Run:
              sudo loginctl enable-linger <user>            [ Copy ]

UI-04 Information: tooltip on desktop, bottom drawer on phone

 On this computer
   All tasks share this memory. One task can use all of it when the
   others need little.
   At the limit, Linux stops a task process, usually the largest.
   Kandev keeps running.
   Pause the limit for a benchmark or another large job.
 Remote tasks
   Remote tasks have their own switch.
   SSH (Linux): each host gets an automatic limit based on its own
   memory. The size and Pause above do not apply.
   Docker, Kubernetes, Sprites and plugins: keep their own limits.
   Windows hosts: no limit.
   Changes apply to new sessions. Running sessions keep their current
   limit.
```

Match the approved mocks named in the [plan](plan.md#ascii-ui-preview).

## Scenarios

```json
{
 "version": 1,
 "inputs": [
  "apps/web/components/settings/system/task-memory-settings.tsx",
  "apps/web/components/settings/system/use-task-memory-settings.ts",
  "apps/web/components/settings/system/task-memory-settings.test.tsx",
  "apps/web/components/settings/task-behavior-settings.tsx",
  "apps/web/lib/api/domains/task-memory-api.ts",
  "apps/web/lib/types/system.ts",
  "apps/web/lib/settings-discovery/catalog/preferences.ts",
  "apps/web/src/locales/en/system.json",
  "apps/web/src/locales/fr/system.json",
  "apps/web/src/locales/ja/system.json",
  "apps/web/src/locales/ko/system.json",
  "apps/web/src/locales/pseudo/system.json",
  "apps/web/src/locales/pt-pt/system.json",
  "apps/web/src/locales/zh-cn/system.json",
  "apps/web/src/locales/zh-hk/system.json",
  "apps/web/src/locales/zh-tw/system.json",
  "apps/web/e2e/helpers/task-memory-settings.ts",
  "apps/web/e2e/tests/system/task-memory-settings.spec.ts",
  "apps/web/e2e/tests/system/mobile-task-memory-settings.spec.ts",
  "docs/public/configuration.md",
  "docs/public/executors.md",
  "docs/decisions/2026-12-30-shared-task-memory-pool.md",
  "docs/specs/executors/README.md",
  "apps/backend/internal/common/taskmemory/limit.go",
  "apps/backend/internal/common/taskmemory/limit_test.go",
  "apps/backend/internal/common/taskmemory/join.go",
  "apps/backend/internal/common/taskmemory/join_test.go",
  "apps/backend/internal/common/taskmemory/pool_linux.go",
  "apps/backend/internal/common/taskmemory/pool_other.go",
  "apps/backend/internal/common/taskmemory/pool_linux_integration_test.go",
  "apps/backend/internal/common/config/agentctl.go",
  "apps/backend/internal/common/config/catalog_test.go",
  "apps/backend/cmd/agentctl/main.go",
  "apps/backend/internal/agentctl/server/process/provider_start.go",
  "apps/backend/internal/agentctl/server/process/runner.go",
  "apps/backend/internal/agentctl/server/process/vscode.go",
  "apps/backend/internal/agentctl/server/process/interactive_lifecycle.go",
  "apps/backend/internal/agentctl/server/process/manager.go",
  "apps/backend/internal/agentctl/server/process/manager_stderr_exit_test.go",
  "apps/backend/internal/agentctl/server/acp/terminal.go",
  "apps/backend/internal/system/taskmemory/types.go",
  "apps/backend/internal/system/taskmemory/store.go",
  "apps/backend/internal/system/taskmemory/service.go",
  "apps/backend/internal/system/taskmemory/service_test.go",
  "apps/backend/internal/system/taskmemory/handler.go",
  "apps/backend/internal/system/taskmemory/handler_test.go",
  "apps/backend/internal/system/system.go",
  "apps/backend/internal/system/system_authz_test.go",
  "apps/backend/internal/backendapp/main.go",
  "apps/backend/internal/backendapp/agentctl.go",
  "apps/backend/internal/backendapp/agents.go",
  "apps/backend/internal/agent/runtime/lifecycle/agentctl_startup.go",
  "apps/backend/internal/agent/runtime/lifecycle/agentctl_startup_test.go",
  "apps/backend/internal/agent/runtime/lifecycle/manager_launch.go",
  "apps/backend/internal/agentctl/server/process/interactive_runner.go",
  "apps/backend/internal/agentctl/server/process/interactive_lifecycle_test.go",
  "apps/web/components/settings/task-behavior-settings.test.tsx",
  "apps/web/components/settings/task-behavior-tabs.ts",
  "apps/web/components/settings/task-behavior-tabs.test.ts",
  "apps/web/lib/api/domains/settings-api.ts",
  "apps/web/lib/types/system-task-memory.ts",
  "apps/web/src/locales/_verbatim.json",
  "apps/backend/internal/agentctl/server/process/process_signal_unix.go",
  "apps/backend/internal/agentctl/server/process/process_signal_windows.go",
  "apps/backend/internal/agentctl/server/shell/session.go",
  "apps/backend/internal/agentctl/server/utility/acp_command.go",
  "apps/backend/internal/agentctl/server/utility/acp_executor.go",
  "apps/backend/internal/agentctl/server/utility/codex_app_server.go",
  "apps/backend/internal/agentctl/server/utility/managed_runtime_preparation.go",
  "apps/backend/internal/agentctl/server/utility/runtime_observation.go",
  "apps/backend/internal/agent/runtime/lifecycle/manager.go",
  "apps/backend/internal/agent/runtime/lifecycle/manager_execution.go",
  "apps/backend/internal/backendapp/types.go",
  "apps/backend/internal/backendapp/task_memory_startup_test.go"
 ],
 "scenarios": [
  {
   "id": "manage-task-memory",
   "ac": [
    "AC-EXECUTORS-TASK-MEMORY-001.1",
    "AC-EXECUTORS-TASK-MEMORY-001.3",
    "AC-EXECUTORS-TASK-MEMORY-005.1",
    "AC-EXECUTORS-TASK-MEMORY-005.2",
    "AC-EXECUTORS-TASK-MEMORY-005.3",
    "AC-EXECUTORS-TASK-MEMORY-005.4"
   ],
   "owner": "03-settings-interface",
   "setup": "Browser-test backend with the setting off",
   "action": "Turn on, see Automatic, move the slider to a Custom size, fail one save, retry, reload, use automatic",
   "expected": "Slider appears only when on; draft and active sizes stay distinct; draft survives the failure; the saved value returns after reload; controls are reachable and not clipped",
   "check": "Managed Playwright with UI review",
   "surfaces": [
    "desktop/settings",
    "phone/settings"
   ],
   "cadence": "integrated"
  },
  {
   "id": "task-memory-states",
   "ac": [
    "AC-EXECUTORS-TASK-MEMORY-002.3",
    "AC-EXECUTORS-TASK-MEMORY-003.1",
    "AC-EXECUTORS-TASK-MEMORY-003.2",
    "AC-EXECUTORS-TASK-MEMORY-003.5",
    "AC-EXECUTORS-TASK-MEMORY-004.2",
    "AC-EXECUTORS-TASK-MEMORY-004.3",
    "AC-EXECUTORS-TASK-MEMORY-005.2"
   ],
   "owner": "03-settings-interface",
   "setup": "Routed responses for active, paused, restart, inherited, unavailable and lingering off",
   "action": "Open the page; pause and resume from active",
   "expected": "Each state shows its text and action; pause sends only paused; the command can be copied",
   "check": "Managed Playwright with UI review",
   "surfaces": [
    "desktop/states",
    "phone/states"
   ]
  },
  {
   "id": "task-memory-information",
   "ac": [
    "AC-EXECUTORS-TASK-MEMORY-005.5"
   ],
   "owner": "03-settings-interface",
   "setup": "Limit on",
   "action": "Hover and focus the icon on desktop; tap it and close the drawer on phone",
   "expected": "Local and remote explanations are readable, not clipped, and dismissible",
   "check": "Managed Playwright with UI review",
   "surfaces": [
    "desktop/information",
    "phone/information"
   ]
  },
  {
   "id": "remote-switch",
   "ac": [
    "AC-EXECUTORS-TASK-MEMORY-001.1",
    "AC-EXECUTORS-TASK-MEMORY-004.5",
    "AC-EXECUTORS-TASK-MEMORY-003.6"
   ],
   "owner": "03-settings-interface",
   "setup": "Local limit off, then a routed unsupported-platform response; remote off",
   "action": "Turn the remote switch on, read the warning, save, reload",
   "expected": "Warning appears before saving and clears after it; remote stays on after reload; local stays unchanged; on the unsupported platform the local switch is disabled with a Linux only label and remote still works",
   "check": "Managed Playwright with UI review",
   "surfaces": [
    "desktop/remote",
    "phone/remote"
   ]
  }
 ]
}
```

## Verification

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run components/settings/system/task-memory-settings.test.tsx components/settings/task-behavior-settings.test.tsx)
(cd apps/web && pnpm run typecheck && pnpm run i18n:check)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --project chromium tests/system/task-memory-settings.spec.ts)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --project mobile-chrome tests/system/mobile-task-memory-settings.spec.ts)
python3 scripts/list-docs.py validate
```

## Files likely touched

- `apps/web/components/settings/system/task-memory-settings.tsx`
- `apps/web/components/settings/system/use-task-memory-settings.ts`
- `apps/web/components/settings/system/task-memory-settings.test.tsx`
- `apps/web/components/settings/task-behavior-settings.tsx`
- `apps/web/lib/api/domains/task-memory-api.ts`
- `apps/web/lib/types/system.ts`
- `apps/web/lib/settings-discovery/catalog/preferences.ts`
- `apps/web/src/locales/en/system.json`
- `apps/web/src/locales/fr/system.json`
- `apps/web/src/locales/ja/system.json`
- `apps/web/src/locales/ko/system.json`
- `apps/web/src/locales/pseudo/system.json`
- `apps/web/src/locales/pt-pt/system.json`
- `apps/web/src/locales/zh-cn/system.json`
- `apps/web/src/locales/zh-hk/system.json`
- `apps/web/src/locales/zh-tw/system.json`
- `apps/web/e2e/helpers/task-memory-settings.ts`
- `apps/web/e2e/tests/system/task-memory-settings.spec.ts`
- `apps/web/e2e/tests/system/mobile-task-memory-settings.spec.ts`
- `docs/public/configuration.md`
- `docs/public/executors.md`
- `docs/decisions/2026-12-30-shared-task-memory-pool.md`
- `docs/specs/executors/README.md`
- `apps/web/components/settings/task-behavior-settings.test.tsx`
- `apps/web/components/settings/task-behavior-tabs.ts`
- `apps/web/components/settings/task-behavior-tabs.test.ts`
- `apps/web/lib/api/domains/settings-api.ts`
- `apps/web/lib/types/system-task-memory.ts`
- `apps/web/src/locales/_verbatim.json`
- `apps/backend/internal/agentctl/server/process/process_signal_unix.go`
- `apps/backend/internal/agentctl/server/process/process_signal_windows.go`
- `apps/backend/internal/agentctl/server/shell/session.go`
- `apps/backend/internal/agentctl/server/utility/acp_command.go`
- `apps/backend/internal/agentctl/server/utility/acp_executor.go`
- `apps/backend/internal/agentctl/server/utility/codex_app_server.go`
- `apps/backend/internal/agentctl/server/utility/managed_runtime_preparation.go`
- `apps/backend/internal/agentctl/server/utility/runtime_observation.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_execution.go`
- `apps/backend/internal/backendapp/types.go`
- `apps/backend/internal/backendapp/task_memory_startup_test.go`

## Dependencies

- 01-pool-and-join
- 02-setting-and-wiring

## Risks

- Browser tests cannot show a real active pool. Task 01 proves enforcement.

## Parallelism

`sequential`

## Inputs

- [Settings surface](../../specs/executors/system-design/task-memory-pool.md#settings-surface).
- `apps/web/components/settings/system/session-capacity-settings.tsx`:
  `SessionCapacitySettings`, the row, load, error and save patterns.
- `apps/packages/ui/src/slider.tsx`: `Slider`;
  `apps/web/components/settings/settings-info.tsx`: `SettingsInfo`.
- `apps/web/e2e/tests/system/mobile-session-capacity-settings.spec.ts` and
  `apps/web/e2e/helpers/settings-composition.ts`: `openTaskBehaviorRuntime`.

## Results

```json
[
 {
  "id": "manage-task-memory",
  "attempt": 1,
  "revision": "c367d2b82e235712d30934c26b44f0914fb58980+dirty",
  "digest": "f002594e1cd75454281d66b86cbd747725fd069e6751844bee5243388846aa4f",
  "command": "pnpm e2e:run --host --reuse-build with CAPTURE_PR_ASSETS=1, projects chromium and mobile-chrome",
  "observed": "Automatic, Custom, a failed save, retry and reload worked on both layouts, and the draft survived the failure.",
  "evidence": [
   "~/.cache/kdev-control/runs/task-memory-pool/e2e-desktop.log",
   "~/.cache/kdev-control/runs/task-memory-pool/e2e-phone.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/task-memory-pool/e2e-desktop.log": "cfdd22b0d3ab6e1b240349cbce98d275fba3574345bf7167dc761b398bd21d0f",
   "~/.cache/kdev-control/runs/task-memory-pool/e2e-phone.log": "de292012f432a87ff38cc765d5584f5cac4463204e19e85bfcada285d250fb2c",
   "~/.cache/kdev-control/runs/task-memory-pool/desktop-draft.png": "6160b45113b1ad29e8b9430b76b1ad1c177104c7513cc2acabb19f1cd082e53b",
   "~/.cache/kdev-control/runs/task-memory-pool/mobile-draft.png": "53a1cb1e145e30f50a67c47369184f9d65f70e7beed048080710c28c9a97978e"
  },
  "verdict": "pass",
  "review": {
   "desktop/settings": {
    "capture": "~/.cache/kdev-control/runs/task-memory-pool/desktop-draft.png",
    "simplicity_verdict": "pass",
    "simplicity": "One switch reveals the slider, and one link restores Automatic",
    "visual_verdict": "pass",
    "visual": "The slider and sizes lead; text and save bar are not clipped"
   },
   "phone/settings": {
    "capture": "~/.cache/kdev-control/runs/task-memory-pool/mobile-draft.png",
    "simplicity_verdict": "pass",
    "simplicity": "Switches stay beside their labels, so the group needs little scrolling",
    "visual_verdict": "pass",
    "visual": "Sizes, warning and save bar are readable without overlap"
   }
  }
 },
 {
  "id": "task-memory-states",
  "attempt": 1,
  "revision": "c367d2b82e235712d30934c26b44f0914fb58980+dirty",
  "digest": "f002594e1cd75454281d66b86cbd747725fd069e6751844bee5243388846aa4f",
  "command": "pnpm e2e:run --host --reuse-build with CAPTURE_PR_ASSETS=1, projects chromium and mobile-chrome",
  "observed": "Each routed state showed its text and action; pause sent only paused, and the lingering command was copied.",
  "evidence": [
   "~/.cache/kdev-control/runs/task-memory-pool/e2e-desktop.log",
   "~/.cache/kdev-control/runs/task-memory-pool/e2e-phone.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/task-memory-pool/e2e-desktop.log": "cfdd22b0d3ab6e1b240349cbce98d275fba3574345bf7167dc761b398bd21d0f",
   "~/.cache/kdev-control/runs/task-memory-pool/e2e-phone.log": "de292012f432a87ff38cc765d5584f5cac4463204e19e85bfcada285d250fb2c",
   "~/.cache/kdev-control/runs/task-memory-pool/desktop-paused.png": "96c09310e9d9ef862814376f4e644ab81e79fd22faddccf303e1705e48dc2480",
   "~/.cache/kdev-control/runs/task-memory-pool/mobile-linger.png": "ff7d308de895dd064bc55d858b65316aede8ec81b625d0f20ad00bf52bec6bcb"
  },
  "verdict": "pass",
  "review": {
   "desktop/states": {
    "capture": "~/.cache/kdev-control/runs/task-memory-pool/desktop-paused.png",
    "simplicity_verdict": "pass",
    "simplicity": "One button resumes, and the text says when the pause ends",
    "visual_verdict": "pass",
    "visual": "The state badge is distinct, and the text matches neighboring rows"
   },
   "phone/states": {
    "capture": "~/.cache/kdev-control/runs/task-memory-pool/mobile-linger.png",
    "simplicity_verdict": "pass",
    "simplicity": "The command and its copy button are together",
    "visual_verdict": "pass",
    "visual": "The command fits the width, and the button is full width"
   }
  }
 },
 {
  "id": "task-memory-information",
  "attempt": 1,
  "revision": "c367d2b82e235712d30934c26b44f0914fb58980+dirty",
  "digest": "f002594e1cd75454281d66b86cbd747725fd069e6751844bee5243388846aa4f",
  "command": "pnpm e2e:run --host --reuse-build with CAPTURE_PR_ASSETS=1, projects chromium and mobile-chrome",
  "observed": "Hover, focus and tap opened the explanation, and it was dismissible. On a 568 by 320 phone the last line scrolled into view with Close visible.",
  "evidence": [
   "~/.cache/kdev-control/runs/task-memory-pool/e2e-desktop.log",
   "~/.cache/kdev-control/runs/task-memory-pool/e2e-phone.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/task-memory-pool/e2e-desktop.log": "cfdd22b0d3ab6e1b240349cbce98d275fba3574345bf7167dc761b398bd21d0f",
   "~/.cache/kdev-control/runs/task-memory-pool/e2e-phone.log": "de292012f432a87ff38cc765d5584f5cac4463204e19e85bfcada285d250fb2c",
   "~/.cache/kdev-control/runs/task-memory-pool/desktop-info.png": "1535e034fc503bba9eef96ee4a1b6c689fd5ee0f670ff6283fd675132b8e2c46",
   "~/.cache/kdev-control/runs/task-memory-pool/mobile-info.png": "35ff35756c36794b789300557884d43b3553b75ad5b292ff406e7acc7a09007c"
  },
  "verdict": "pass",
  "review": {
   "desktop/information": {
    "capture": "~/.cache/kdev-control/runs/task-memory-pool/desktop-info.png",
    "simplicity_verdict": "pass",
    "simplicity": "Local and remote parts are separate and easy to scan",
    "visual_verdict": "pass",
    "visual": "Bold lead words separate the executors; nothing is clipped"
   },
   "phone/information": {
    "capture": "~/.cache/kdev-control/runs/task-memory-pool/mobile-info.png",
    "simplicity_verdict": "pass",
    "simplicity": "One Close button ends the explanation",
    "visual_verdict": "pass",
    "visual": "Headings and spacing separate the two parts"
   }
  }
 },
 {
  "id": "remote-switch",
  "attempt": 1,
  "revision": "c367d2b82e235712d30934c26b44f0914fb58980+dirty",
  "digest": "f002594e1cd75454281d66b86cbd747725fd069e6751844bee5243388846aa4f",
  "command": "pnpm e2e:run --host --reuse-build with CAPTURE_PR_ASSETS=1, projects chromium and mobile-chrome",
  "observed": "The warning appeared before saving and cleared after it. Remote persisted while the local value stayed unchanged, also with local marked Linux only.",
  "evidence": [
   "~/.cache/kdev-control/runs/task-memory-pool/e2e-desktop.log",
   "~/.cache/kdev-control/runs/task-memory-pool/e2e-phone.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/task-memory-pool/e2e-desktop.log": "cfdd22b0d3ab6e1b240349cbce98d275fba3574345bf7167dc761b398bd21d0f",
   "~/.cache/kdev-control/runs/task-memory-pool/e2e-phone.log": "de292012f432a87ff38cc765d5584f5cac4463204e19e85bfcada285d250fb2c",
   "~/.cache/kdev-control/runs/task-memory-pool/desktop-draft.png": "6160b45113b1ad29e8b9430b76b1ad1c177104c7513cc2acabb19f1cd082e53b",
   "~/.cache/kdev-control/runs/task-memory-pool/mobile-draft.png": "53a1cb1e145e30f50a67c47369184f9d65f70e7beed048080710c28c9a97978e"
  },
  "verdict": "pass",
  "review": {
   "desktop/remote": {
    "capture": "~/.cache/kdev-control/runs/task-memory-pool/desktop-draft.png",
    "simplicity_verdict": "pass",
    "simplicity": "The warning is directly below the changed switch",
    "visual_verdict": "pass",
    "visual": "Dark text on an amber surface is readable and separate from errors"
   },
   "phone/remote": {
    "capture": "~/.cache/kdev-control/runs/task-memory-pool/mobile-draft.png",
    "simplicity_verdict": "pass",
    "simplicity": "The warning is visible before Save",
    "visual_verdict": "pass",
    "visual": "The warning wraps to two lines without clipping"
   }
  }
 },
 {
  "id": "manage-task-memory",
  "attempt": 2,
  "revision": "c367d2b82e235712d30934c26b44f0914fb58980+dirty",
  "digest": "1d91c984d2aa1fac20b93b46eab6ba8974d65020a00f85b15e4429e8ab679d75",
  "command": "pnpm e2e:run --host --reuse-build with CAPTURE_PR_ASSETS=1, projects chromium and mobile-chrome",
  "observed": "Automatic, Custom, a failed save, retry and reload worked on both layouts, and the draft survived the failure.",
  "evidence": [
   "~/.cache/kdev-control/runs/task-memory-pool-2/e2e-desktop.log",
   "~/.cache/kdev-control/runs/task-memory-pool-2/e2e-phone.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/task-memory-pool-2/e2e-desktop.log": "9762d393547fb582a343f17903f379e53101630e2f0863560f5a7757fd59739a",
   "~/.cache/kdev-control/runs/task-memory-pool-2/e2e-phone.log": "0da719af52349c738ec6fa34face543d45f7dfcf3f77622f02a296192a8a8e99",
   "~/.cache/kdev-control/runs/task-memory-pool-2/desktop-draft.png": "6160b45113b1ad29e8b9430b76b1ad1c177104c7513cc2acabb19f1cd082e53b",
   "~/.cache/kdev-control/runs/task-memory-pool-2/mobile-draft.png": "53a1cb1e145e30f50a67c47369184f9d65f70e7beed048080710c28c9a97978e"
  },
  "verdict": "pass",
  "resolution": "Repeated on the final plan text after a test name and the verification summary changed; the product code is unchanged.",
  "review": {
   "desktop/settings": {
    "capture": "~/.cache/kdev-control/runs/task-memory-pool-2/desktop-draft.png",
    "simplicity_verdict": "pass",
    "simplicity": "One switch reveals the slider, and one link restores Automatic",
    "visual_verdict": "pass",
    "visual": "The slider and sizes lead; text and save bar are not clipped"
   },
   "phone/settings": {
    "capture": "~/.cache/kdev-control/runs/task-memory-pool-2/mobile-draft.png",
    "simplicity_verdict": "pass",
    "simplicity": "Switches stay beside their labels, so the group needs little scrolling",
    "visual_verdict": "pass",
    "visual": "Sizes, warning and save bar are readable without overlap"
   }
  }
 },
 {
  "id": "task-memory-states",
  "attempt": 2,
  "revision": "c367d2b82e235712d30934c26b44f0914fb58980+dirty",
  "digest": "1d91c984d2aa1fac20b93b46eab6ba8974d65020a00f85b15e4429e8ab679d75",
  "command": "pnpm e2e:run --host --reuse-build with CAPTURE_PR_ASSETS=1, projects chromium and mobile-chrome",
  "observed": "Each routed state showed its text and action; pause sent only paused, and the lingering command was copied.",
  "evidence": [
   "~/.cache/kdev-control/runs/task-memory-pool-2/e2e-desktop.log",
   "~/.cache/kdev-control/runs/task-memory-pool-2/e2e-phone.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/task-memory-pool-2/e2e-desktop.log": "9762d393547fb582a343f17903f379e53101630e2f0863560f5a7757fd59739a",
   "~/.cache/kdev-control/runs/task-memory-pool-2/e2e-phone.log": "0da719af52349c738ec6fa34face543d45f7dfcf3f77622f02a296192a8a8e99",
   "~/.cache/kdev-control/runs/task-memory-pool-2/desktop-paused.png": "96c09310e9d9ef862814376f4e644ab81e79fd22faddccf303e1705e48dc2480",
   "~/.cache/kdev-control/runs/task-memory-pool-2/mobile-linger.png": "ff7d308de895dd064bc55d858b65316aede8ec81b625d0f20ad00bf52bec6bcb"
  },
  "verdict": "pass",
  "resolution": "Repeated on the final plan text after a test name and the verification summary changed; the product code is unchanged.",
  "review": {
   "desktop/states": {
    "capture": "~/.cache/kdev-control/runs/task-memory-pool-2/desktop-paused.png",
    "simplicity_verdict": "pass",
    "simplicity": "One button resumes, and the text says when the pause ends",
    "visual_verdict": "pass",
    "visual": "The state badge is distinct, and the text matches neighboring rows"
   },
   "phone/states": {
    "capture": "~/.cache/kdev-control/runs/task-memory-pool-2/mobile-linger.png",
    "simplicity_verdict": "pass",
    "simplicity": "The command and its copy button are together",
    "visual_verdict": "pass",
    "visual": "The command fits the width, and the button is full width"
   }
  }
 },
 {
  "id": "task-memory-information",
  "attempt": 2,
  "revision": "c367d2b82e235712d30934c26b44f0914fb58980+dirty",
  "digest": "1d91c984d2aa1fac20b93b46eab6ba8974d65020a00f85b15e4429e8ab679d75",
  "command": "pnpm e2e:run --host --reuse-build with CAPTURE_PR_ASSETS=1, projects chromium and mobile-chrome",
  "observed": "Hover, focus and tap opened the explanation, and it was dismissible. On a 568 by 320 phone the last line scrolled into view with Close visible.",
  "evidence": [
   "~/.cache/kdev-control/runs/task-memory-pool-2/e2e-desktop.log",
   "~/.cache/kdev-control/runs/task-memory-pool-2/e2e-phone.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/task-memory-pool-2/e2e-desktop.log": "9762d393547fb582a343f17903f379e53101630e2f0863560f5a7757fd59739a",
   "~/.cache/kdev-control/runs/task-memory-pool-2/e2e-phone.log": "0da719af52349c738ec6fa34face543d45f7dfcf3f77622f02a296192a8a8e99",
   "~/.cache/kdev-control/runs/task-memory-pool-2/desktop-info.png": "1535e034fc503bba9eef96ee4a1b6c689fd5ee0f670ff6283fd675132b8e2c46",
   "~/.cache/kdev-control/runs/task-memory-pool-2/mobile-info.png": "35ff35756c36794b789300557884d43b3553b75ad5b292ff406e7acc7a09007c"
  },
  "verdict": "pass",
  "resolution": "Repeated on the final plan text after a test name and the verification summary changed; the product code is unchanged.",
  "review": {
   "desktop/information": {
    "capture": "~/.cache/kdev-control/runs/task-memory-pool-2/desktop-info.png",
    "simplicity_verdict": "pass",
    "simplicity": "Local and remote parts are separate and easy to scan",
    "visual_verdict": "pass",
    "visual": "Bold lead words separate the executors; nothing is clipped"
   },
   "phone/information": {
    "capture": "~/.cache/kdev-control/runs/task-memory-pool-2/mobile-info.png",
    "simplicity_verdict": "pass",
    "simplicity": "One Close button ends the explanation",
    "visual_verdict": "pass",
    "visual": "Headings and spacing separate the two parts"
   }
  }
 },
 {
  "id": "remote-switch",
  "attempt": 2,
  "revision": "c367d2b82e235712d30934c26b44f0914fb58980+dirty",
  "digest": "1d91c984d2aa1fac20b93b46eab6ba8974d65020a00f85b15e4429e8ab679d75",
  "command": "pnpm e2e:run --host --reuse-build with CAPTURE_PR_ASSETS=1, projects chromium and mobile-chrome",
  "observed": "The warning appeared before saving and cleared after it. Remote persisted while the local value stayed unchanged, also with local marked Linux only.",
  "evidence": [
   "~/.cache/kdev-control/runs/task-memory-pool-2/e2e-desktop.log",
   "~/.cache/kdev-control/runs/task-memory-pool-2/e2e-phone.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/task-memory-pool-2/e2e-desktop.log": "9762d393547fb582a343f17903f379e53101630e2f0863560f5a7757fd59739a",
   "~/.cache/kdev-control/runs/task-memory-pool-2/e2e-phone.log": "0da719af52349c738ec6fa34face543d45f7dfcf3f77622f02a296192a8a8e99",
   "~/.cache/kdev-control/runs/task-memory-pool-2/desktop-draft.png": "6160b45113b1ad29e8b9430b76b1ad1c177104c7513cc2acabb19f1cd082e53b",
   "~/.cache/kdev-control/runs/task-memory-pool-2/mobile-draft.png": "53a1cb1e145e30f50a67c47369184f9d65f70e7beed048080710c28c9a97978e"
  },
  "verdict": "pass",
  "resolution": "Repeated on the final plan text after a test name and the verification summary changed; the product code is unchanged.",
  "review": {
   "desktop/remote": {
    "capture": "~/.cache/kdev-control/runs/task-memory-pool-2/desktop-draft.png",
    "simplicity_verdict": "pass",
    "simplicity": "The warning is directly below the changed switch",
    "visual_verdict": "pass",
    "visual": "Dark text on an amber surface is readable and separate from errors"
   },
   "phone/remote": {
    "capture": "~/.cache/kdev-control/runs/task-memory-pool-2/mobile-draft.png",
    "simplicity_verdict": "pass",
    "simplicity": "The warning is visible before Save",
    "visual_verdict": "pass",
    "visual": "The warning wraps to two lines without clipping"
   }
  }
 },
 {
  "id": "manage-task-memory",
  "attempt": 3,
  "revision": "c367d2b82e235712d30934c26b44f0914fb58980+dirty",
  "digest": "e5510527b5f56cb11507750cf1cc65c0b56aca2844e805e6dabfceff28d7417b",
  "command": "pnpm e2e:run --host --reuse-build with CAPTURE_PR_ASSETS=1, projects chromium and mobile-chrome",
  "observed": "Automatic, Custom, a failed save, retry and reload worked on both layouts, and the draft survived the failure.",
  "evidence": [
   "~/.cache/kdev-control/runs/task-memory-pool-3/e2e-desktop.log",
   "~/.cache/kdev-control/runs/task-memory-pool-3/e2e-phone.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/task-memory-pool-3/e2e-desktop.log": "1361f383cb67276f7cb0d5b71decbb779ce6a2d0cd06466d9ad1e1ec8bacbede",
   "~/.cache/kdev-control/runs/task-memory-pool-3/e2e-phone.log": "b8c91e88659df886fac675090830158270cca59c0f8cce3144554ae430e00566",
   "~/.cache/kdev-control/runs/task-memory-pool-3/desktop-draft.png": "58b1531c22b317d89a63b4b9d7d9509ec5968276799ae4723afd5014c3a3b782",
   "~/.cache/kdev-control/runs/task-memory-pool-3/mobile-draft.png": "53a1cb1e145e30f50a67c47369184f9d65f70e7beed048080710c28c9a97978e"
  },
  "verdict": "pass",
  "resolution": "Repeated after two documents were declared as inputs and the mock references changed; the product code is unchanged.",
  "review": {
   "desktop/settings": {
    "capture": "~/.cache/kdev-control/runs/task-memory-pool-3/desktop-draft.png",
    "simplicity_verdict": "pass",
    "simplicity": "One switch reveals the slider, and one link restores Automatic",
    "visual_verdict": "pass",
    "visual": "The slider and sizes lead; text and save bar are not clipped"
   },
   "phone/settings": {
    "capture": "~/.cache/kdev-control/runs/task-memory-pool-3/mobile-draft.png",
    "simplicity_verdict": "pass",
    "simplicity": "Switches stay beside their labels, so the group needs little scrolling",
    "visual_verdict": "pass",
    "visual": "Sizes, warning and save bar are readable without overlap"
   }
  }
 },
 {
  "id": "task-memory-states",
  "attempt": 3,
  "revision": "c367d2b82e235712d30934c26b44f0914fb58980+dirty",
  "digest": "e5510527b5f56cb11507750cf1cc65c0b56aca2844e805e6dabfceff28d7417b",
  "command": "pnpm e2e:run --host --reuse-build with CAPTURE_PR_ASSETS=1, projects chromium and mobile-chrome",
  "observed": "Each routed state showed its text and action; pause sent only paused, and the lingering command was copied.",
  "evidence": [
   "~/.cache/kdev-control/runs/task-memory-pool-3/e2e-desktop.log",
   "~/.cache/kdev-control/runs/task-memory-pool-3/e2e-phone.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/task-memory-pool-3/e2e-desktop.log": "1361f383cb67276f7cb0d5b71decbb779ce6a2d0cd06466d9ad1e1ec8bacbede",
   "~/.cache/kdev-control/runs/task-memory-pool-3/e2e-phone.log": "b8c91e88659df886fac675090830158270cca59c0f8cce3144554ae430e00566",
   "~/.cache/kdev-control/runs/task-memory-pool-3/desktop-paused.png": "96c09310e9d9ef862814376f4e644ab81e79fd22faddccf303e1705e48dc2480",
   "~/.cache/kdev-control/runs/task-memory-pool-3/mobile-linger.png": "ff7d308de895dd064bc55d858b65316aede8ec81b625d0f20ad00bf52bec6bcb"
  },
  "verdict": "pass",
  "resolution": "Repeated after two documents were declared as inputs and the mock references changed; the product code is unchanged.",
  "review": {
   "desktop/states": {
    "capture": "~/.cache/kdev-control/runs/task-memory-pool-3/desktop-paused.png",
    "simplicity_verdict": "pass",
    "simplicity": "One button resumes, and the text says when the pause ends",
    "visual_verdict": "pass",
    "visual": "The state badge is distinct, and the text matches neighboring rows"
   },
   "phone/states": {
    "capture": "~/.cache/kdev-control/runs/task-memory-pool-3/mobile-linger.png",
    "simplicity_verdict": "pass",
    "simplicity": "The command and its copy button are together",
    "visual_verdict": "pass",
    "visual": "The command fits the width, and the button is full width"
   }
  }
 },
 {
  "id": "task-memory-information",
  "attempt": 3,
  "revision": "c367d2b82e235712d30934c26b44f0914fb58980+dirty",
  "digest": "e5510527b5f56cb11507750cf1cc65c0b56aca2844e805e6dabfceff28d7417b",
  "command": "pnpm e2e:run --host --reuse-build with CAPTURE_PR_ASSETS=1, projects chromium and mobile-chrome",
  "observed": "Hover, focus and tap opened the explanation, and it was dismissible. On a 568 by 320 phone the last line scrolled into view with Close visible.",
  "evidence": [
   "~/.cache/kdev-control/runs/task-memory-pool-3/e2e-desktop.log",
   "~/.cache/kdev-control/runs/task-memory-pool-3/e2e-phone.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/task-memory-pool-3/e2e-desktop.log": "1361f383cb67276f7cb0d5b71decbb779ce6a2d0cd06466d9ad1e1ec8bacbede",
   "~/.cache/kdev-control/runs/task-memory-pool-3/e2e-phone.log": "b8c91e88659df886fac675090830158270cca59c0f8cce3144554ae430e00566",
   "~/.cache/kdev-control/runs/task-memory-pool-3/desktop-info.png": "699133aa4434a042df5ba3ced8f583349aec684fdaa54b2f89141cc19d8a03b1",
   "~/.cache/kdev-control/runs/task-memory-pool-3/mobile-info.png": "35ff35756c36794b789300557884d43b3553b75ad5b292ff406e7acc7a09007c"
  },
  "verdict": "pass",
  "resolution": "Repeated after two documents were declared as inputs and the mock references changed; the product code is unchanged.",
  "review": {
   "desktop/information": {
    "capture": "~/.cache/kdev-control/runs/task-memory-pool-3/desktop-info.png",
    "simplicity_verdict": "pass",
    "simplicity": "Local and remote parts are separate and easy to scan",
    "visual_verdict": "pass",
    "visual": "Bold lead words separate the executors; nothing is clipped"
   },
   "phone/information": {
    "capture": "~/.cache/kdev-control/runs/task-memory-pool-3/mobile-info.png",
    "simplicity_verdict": "pass",
    "simplicity": "One Close button ends the explanation",
    "visual_verdict": "pass",
    "visual": "Headings and spacing separate the two parts"
   }
  }
 },
 {
  "id": "remote-switch",
  "attempt": 3,
  "revision": "c367d2b82e235712d30934c26b44f0914fb58980+dirty",
  "digest": "e5510527b5f56cb11507750cf1cc65c0b56aca2844e805e6dabfceff28d7417b",
  "command": "pnpm e2e:run --host --reuse-build with CAPTURE_PR_ASSETS=1, projects chromium and mobile-chrome",
  "observed": "The warning appeared before saving and cleared after it. Remote persisted while the local value stayed unchanged, also with local marked Linux only.",
  "evidence": [
   "~/.cache/kdev-control/runs/task-memory-pool-3/e2e-desktop.log",
   "~/.cache/kdev-control/runs/task-memory-pool-3/e2e-phone.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/task-memory-pool-3/e2e-desktop.log": "1361f383cb67276f7cb0d5b71decbb779ce6a2d0cd06466d9ad1e1ec8bacbede",
   "~/.cache/kdev-control/runs/task-memory-pool-3/e2e-phone.log": "b8c91e88659df886fac675090830158270cca59c0f8cce3144554ae430e00566",
   "~/.cache/kdev-control/runs/task-memory-pool-3/desktop-draft.png": "58b1531c22b317d89a63b4b9d7d9509ec5968276799ae4723afd5014c3a3b782",
   "~/.cache/kdev-control/runs/task-memory-pool-3/mobile-draft.png": "53a1cb1e145e30f50a67c47369184f9d65f70e7beed048080710c28c9a97978e"
  },
  "verdict": "pass",
  "resolution": "Repeated after two documents were declared as inputs and the mock references changed; the product code is unchanged.",
  "review": {
   "desktop/remote": {
    "capture": "~/.cache/kdev-control/runs/task-memory-pool-3/desktop-draft.png",
    "simplicity_verdict": "pass",
    "simplicity": "The warning is directly below the changed switch",
    "visual_verdict": "pass",
    "visual": "Dark text on an amber surface is readable and separate from errors"
   },
   "phone/remote": {
    "capture": "~/.cache/kdev-control/runs/task-memory-pool-3/mobile-draft.png",
    "simplicity_verdict": "pass",
    "simplicity": "The warning is visible before Save",
    "visual_verdict": "pass",
    "visual": "The warning wraps to two lines without clipping"
   }
  }
 }
]
```
