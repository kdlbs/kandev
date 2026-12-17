---
id: "01-inventory"
specification_version: 1
title: "Limit the panel to task configuration"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-TASK-ENV-MANAGER-008
acceptance_criteria:
  - AC-WORKSPACES-TASK-ENV-MANAGER-008.1
  - AC-WORKSPACES-TASK-ENV-MANAGER-008.2
  - AC-WORKSPACES-TASK-ENV-MANAGER-008.3
  - AC-WORKSPACES-TASK-ENV-MANAGER-008.4
system_design:
  - ../../specs/workspaces/system-design/task-environment-focus.md
---

# Task 01: Limit the panel to task configuration

## Summary

Remove the file-specific vertical slice and restore the original reset lifecycle. Keep a working inventory and Settings links throughout the change.

## In scope

Compare with a238eeaed126. Remove only PR-added env file discovery, promotion, agentctl clients and routes, WebSocket actions, files filters and related fixtures. Restore pre-PR reset, terminal, resume and authorization behavior by hunk, retaining unrelated repository and launch wiring. Keep the existing Files editor. Filter the inventory by session sources, show authorized labels, and remove bulk secret CRUD and reveal from this panel. Retain the create form for the binding flow. Replace obsolete E2E expectations, locale entries, public file guidance and changelog claims.

## Out of scope

New secret scopes, reload controls and changes to general file access.

## Acceptance

- Only the new session's bindings and selected profiles remain, with masked sources and no unrelated secret.
- Distinct empty, unavailable and missing states, no unauthorized names, intact groups and successful recovery.
- Both additional journeys (no-files and navigation) pass on the listed surfaces.

## ASCII UI preview

[Full preview](plan.md#ascii-ui-preview)

### UI-01: Limit the panel to task configuration

```text
Desktop dock                         Phone / Views > Environment
Environment             [Add binding] < Environment       [+]
Repository / billing                  Repository / billing
STRIPE_KEY   Stripe    ****           STRIPE_KEY   ****
Agent profile          [Settings]     Agent       [Settings]
Unavailable                   [Retry] Unavailable   [Retry]
```

AC-WORKSPACES-TASK-ENV-MANAGER-008.1 through AC-WORKSPACES-TASK-ENV-MANAGER-008.4. Dock or Views. Replace the former file and store sections with scoped rows. Retry replaces only the failed group.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-5943.json",
    "apps/backend/internal/agent/handlers/task_environment_handlers.go",
    "apps/backend/internal/agentctl/server/api/server.go",
    "apps/backend/internal/agentctl/server/api/workspace_root_files_test.go",
    "apps/backend/internal/events/types.go",
    "apps/backend/internal/gateway/websocket/session_notifications.go",
    "apps/backend/internal/gateway/websocket/session_notifications_test.go",
    "apps/backend/internal/orchestrator/executor/executor_resume.go",
    "apps/backend/internal/orchestrator/executor/executor_resume_workspace_binding_test.go",
    "apps/backend/internal/task/repository/sqlite/session_launch_environment.go",
    "apps/backend/internal/task/repository/sqlite/session_launch_environment_test.go",
    "apps/backend/internal/task/service/executor_ownership.go",
    "apps/backend/internal/task/service/service_task_environments.go",
    "apps/backend/internal/task/service/service_task_environments_session_test.go",
    "apps/backend/pkg/websocket/actions.go",
    "apps/web/components/task/dockview-add-panel-items.tsx",
    "apps/web/components/task/dockview-panel-content.tsx",
    "apps/web/components/task/dockview-shared.tsx",
    "apps/web/components/task/environment/environment-apply-notice.tsx",
    "apps/web/components/task/environment/environment-binding-group.tsx",
    "apps/web/components/task/environment/environment-editor-surface.tsx",
    "apps/web/components/task/environment/environment-editors.tsx",
    "apps/web/components/task/environment/environment-filter.test.ts",
    "apps/web/components/task/environment/environment-filter.ts",
    "apps/web/components/task/environment/environment-group.tsx",
    "apps/web/components/task/environment/environment-live-refresh.test.ts",
    "apps/web/components/task/environment/environment-live-refresh.ts",
    "apps/web/components/task/environment/environment-panel.test.tsx",
    "apps/web/components/task/environment/environment-panel.tsx",
    "apps/web/components/task/environment/environment-pending.test.ts",
    "apps/web/components/task/environment/environment-pending.ts",
    "apps/web/components/task/environment/environment-profile-group.tsx",
    "apps/web/components/task/environment/environment-profiles.ts",
    "apps/web/components/task/environment/environment-remote.test.ts",
    "apps/web/components/task/environment/environment-remote.ts",
    "apps/web/components/task/environment/environment-row-actions.tsx",
    "apps/web/components/task/environment/environment-row.tsx",
    "apps/web/components/task/environment/environment-sources-model.test.ts",
    "apps/web/components/task/environment/environment-sources-model.ts",
    "apps/web/components/task/environment/environment-toolbar.tsx",
    "apps/web/components/task/environment/environment-view-context.ts",
    "apps/web/components/task/environment/repository-binding-editor.tsx",
    "apps/web/components/task/environment/use-binding-editor.ts",
    "apps/web/components/task/environment/use-task-environment-sources.ts",
    "apps/web/components/task/environment/use-workspace-secret-editor.ts",
    "apps/web/components/task/environment/workspace-secret-editor.tsx",
    "apps/web/components/task/file-browser-data.ts",
    "apps/web/components/task/file-browser-responsive.test.tsx",
    "apps/web/components/task/file-browser.tsx",
    "apps/web/components/task/mobile/mobile-task-view-switcher.tsx",
    "apps/web/components/task/mobile/mobile-terminal-pane.tsx",
    "apps/web/components/task/mobile/plugin-panel-picker.tsx",
    "apps/web/components/task/mobile/session-mobile-layout.tsx",
    "apps/web/components/task/terminal-panel.test.tsx",
    "apps/web/components/task/terminal-panel.tsx",
    "apps/web/e2e/helpers/mobile-task-views.ts",
    "apps/web/e2e/tests/task/mobile-task-environment-panel.spec.ts",
    "apps/web/e2e/tests/task/task-environment-panel-helpers.ts",
    "apps/web/e2e/tests/task/task-environment-panel.spec.ts",
    "apps/web/eslint.i18n.options.mjs",
    "apps/web/lib/state/app-state-types.ts",
    "apps/web/lib/state/default-state.ts",
    "apps/web/lib/state/slices/session-runtime/session-runtime-slice.ts",
    "apps/web/lib/state/slices/session-runtime/types.ts",
    "apps/web/lib/state/slices/session/session-environment-sync.ts",
    "apps/web/lib/state/slices/session/session-slice.ts",
    "apps/web/lib/state/slices/session/types.ts",
    "apps/web/lib/state/slices/ui/environment-apply-actions.test.ts",
    "apps/web/lib/state/slices/ui/environment-apply-actions.ts",
    "apps/web/lib/state/slices/ui/types.ts",
    "apps/web/lib/state/slices/ui/ui-slice.ts",
    "apps/web/lib/types/session-events.ts",
    "apps/web/lib/types/task-environment.ts",
    "apps/web/lib/ws/handlers/repositories.ts",
    "apps/web/lib/ws/router.ts",
    "apps/web/lib/ws/task-environment.test.ts",
    "apps/web/lib/ws/task-environment.ts",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/fr/_verbatim.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/task.json",
    "docs/plans/task-environment-manager/plan.md",
    "docs/plans/task-environment-panel-clarity/plan.md",
    "docs/plans/task-environment-panel-followups/plan.md",
    "docs/public/executors.md",
    "docs/public/git-operations.md",
    "docs/specs/workspaces/requirements/task-environment-manager.md",
    "docs/specs/workspaces/system-design/task-environment-manager.md"
  ],
  "scenarios": [
    {
      "id": "inventory",
      "ac": [
        "AC-WORKSPACES-TASK-ENV-MANAGER-008.1"
      ],
      "owner": "01-inventory",
      "setup": "Two workspaces, multiple repositories, an unrelated secret and a delayed profile read",
      "action": "Open Environment and switch sessions before the read completes",
      "expected": "Only the new session's bindings and selected profiles remain, with masked sources and no unrelated secret",
      "check": "environment-sources-model.test.ts / scopes inventory to attached sources and both Playwright projects / inventory",
      "surfaces": [
        "desktop/inventory",
        "phone/inventory"
      ]
    },
    {
      "id": "visibility",
      "ac": [
        "AC-WORKSPACES-TASK-ENV-MANAGER-008.2"
      ],
      "owner": "01-inventory",
      "setup": "Empty, missing, denied and failed metadata responses",
      "action": "Open each and retry the failed response",
      "expected": "Distinct empty, unavailable and missing states, no unauthorized names, intact groups and successful recovery",
      "check": "environment-sources-model.test.ts / separates failed metadata from missing references and both Playwright projects / visibility",
      "surfaces": [
        "desktop/retry",
        "phone/retry"
      ]
    },
    {
      "id": "no-files",
      "ac": [
        "AC-WORKSPACES-TASK-ENV-MANAGER-008.3"
      ],
      "owner": "01-inventory",
      "setup": "Repository contains a sentinel .env, capture WS traffic and inspect route registration",
      "action": "Open panel, filter and change sessions, then open Files",
      "expected": "No env file actions, requests or editors remain, sentinel untouched and generic Files still available",
      "check": "task-environment-panel.spec.ts / opens without file access plus route search and both Playwright projects / no-files",
      "surfaces": [
        "desktop/no-files",
        "phone/no-files"
      ]
    },
    {
      "id": "navigation",
      "ac": [
        "AC-WORKSPACES-TASK-ENV-MANAGER-008.4"
      ],
      "owner": "01-inventory",
      "setup": "Narrow viewport, long key and keyboard navigation",
      "action": "Open editor via dock or Views, resize, scroll and cancel",
      "expected": "Single scroll region, reachable actions and focus restored to trigger",
      "check": "mobile-task-environment-panel.spec.ts / navigates the editor and both Playwright projects / navigation",
      "surfaces": [
        "desktop/keyboard",
        "phone/drawer",
        "phone/resized"
      ]
    }
  ],
  "deleted": [
    "apps/backend/internal/agent/handlers/task_environment_env_files.go",
    "apps/backend/internal/agent/handlers/task_environment_env_files_test.go",
    "apps/backend/internal/agent/runtime/agentctl/client_env_files.go",
    "apps/backend/internal/agent/runtime/agentctl/client_env_files_test.go",
    "apps/backend/internal/agentctl/envfile/envfile.go",
    "apps/backend/internal/agentctl/envfile/envfile_test.go",
    "apps/backend/internal/agentctl/envfile/parse.go",
    "apps/backend/internal/agentctl/envfile/rename_test.go",
    "apps/backend/internal/agentctl/server/api/workspace_env_files.go",
    "apps/backend/internal/agentctl/server/api/workspace_env_files_test.go",
    "apps/backend/internal/agentctl/server/process/workspace_env_files.go",
    "apps/backend/internal/agentctl/server/process/workspace_env_files_git_test.go",
    "apps/backend/internal/agentctl/server/process/workspace_env_files_safety_test.go",
    "apps/backend/internal/agentctl/server/process/workspace_env_files_test.go",
    "apps/backend/internal/agentctl/types/env_files.go",
    "apps/backend/internal/orchestrator/executor/executor_resume_detached_env_test.go",
    "apps/backend/internal/task/repository/sqlite/session_environment_detach.go",
    "apps/backend/internal/task/service/service_task_environment_launch_record_test.go",
    "apps/backend/internal/task/service/service_task_environment_reset_event_test.go",
    "apps/backend/internal/task/service/service_task_environment_reset_prompt_test.go",
    "apps/backend/internal/task/service/service_task_environments_reset_order_test.go",
    "apps/backend/internal/task/service/session_environment_reset_event.go",
    "apps/web/components/task/environment-reset-notice.tsx",
    "apps/web/components/task/environment/env-file-entry-editor.tsx",
    "apps/web/components/task/environment/env-file-ops.test.ts",
    "apps/web/components/task/environment/env-file-ops.ts",
    "apps/web/components/task/environment/environment-env-file-group.tsx",
    "apps/web/components/task/environment/environment-secret-groups.tsx",
    "apps/web/components/task/environment/promote-env-entry-dialog.tsx",
    "apps/web/components/task/environment/promote-env-entry.test.ts",
    "apps/web/components/task/environment/promote-env-entry.ts",
    "apps/web/components/task/environment/use-env-file-editor.ts",
    "apps/web/components/task/environment/use-promote-env-entry.ts",
    "apps/web/lib/state/slices/session-runtime/environment-reset.test.ts",
    "apps/web/lib/state/slices/session-runtime/environment-reset.ts",
    "apps/web/lib/ws/handlers/session-environment-reset.test.ts",
    "apps/web/lib/ws/handlers/session-environment-reset.ts"
  ]
}
```

## Verification

Run from the repository root. Add or adapt the named tests using the existing panel fixtures. For each scenario above, run its action after the stated setup and capture the expected effect on each listed surface. Save masked screenshots, assertion output and sanitized request or event counts. Include the UI review, keyboard behavior and failure recovery. Record revision, paths, hashes and verdict per scenario. Never retain credential payloads. Update inputs if file ownership changes.

- AC-WORKSPACES-TASK-ENV-MANAGER-008.1 (inventory). Two workspaces, multiple repositories, an unrelated secret and a delayed profile read. Open Environment and switch sessions before the read completes. Only the new session's bindings and selected profiles remain, with masked sources and no unrelated secret. Check with environment-sources-model.test.ts / scopes inventory to attached sources and both Playwright projects / inventory.
- AC-WORKSPACES-TASK-ENV-MANAGER-008.2 (visibility). Empty, missing, denied and failed metadata responses. Open each and retry the failed response. Distinct empty, unavailable and missing states, no unauthorized names, intact groups and successful recovery. Check with environment-sources-model.test.ts / separates failed metadata from missing references and both Playwright projects / visibility.
- AC-WORKSPACES-TASK-ENV-MANAGER-008.3 (no-files). Repository contains a sentinel .env, capture WS traffic and inspect route registration. Open panel, filter and change sessions, then open Files. No env file actions, requests or editors remain, sentinel untouched and generic Files still available. Check with task-environment-panel.spec.ts / opens without file access plus route search and both Playwright projects / no-files.
- AC-WORKSPACES-TASK-ENV-MANAGER-008.4 (navigation). Narrow viewport, long key and keyboard navigation. Open editor via dock or Views, resize, scroll and cancel. Single scroll region, reachable actions and focus restored to trigger. Check with mobile-task-environment-panel.spec.ts / navigates the editor and both Playwright projects / navigation.

```bash
set -e
make -C apps/backend test
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/task/environment lib/ws/task-environment.test.ts)
(cd apps/web && pnpm run typecheck && pnpm run i18n:check)
(cd apps/web && pnpm e2e:run --project chromium tests/task/task-environment-panel.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/task/mobile-task-environment-panel.spec.ts)
if git grep -nE 'workspace[.]env_files[.]|/workspace/env-files|PromoteEnvEntry' -- apps/backend apps/web; then exit 1; else test "$?" = 1; fi
git diff --check
```

## Files likely touched

See the scenario input inventory and deletion list. For files shared with other features, remove only the PR-specific hunks. Start with `.changelog/pr-5943.json` and `apps/web/components/task/environment/use-task-environment-sources.ts`.

## Dependencies

None

## Risks

A session switch during a delayed lookup could display another workspace's secret metadata.

## Parallelism

sequential

Within this order the following slices are parallel-safe after confirming disjoint ownership: backend implementation and Go tests, web implementation with unit tests and locales, and Playwright fixtures with documentation. No shared generated contracts, package configuration or lockfile changes. Keep orders sequential.

## Inputs

[Requirements](../../specs/workspaces/requirements/task-environment-focus.md) and [design](../../specs/workspaces/system-design/task-environment-focus.md), section Inventory. Extend task-environment-panel-helpers.ts and the existing desktop and mobile specs.

## Results

Working tree based on 9dc0bb220854. The frontend test first observed the unwanted file list action. The agentctl route test reproduced registration of both dedicated routes. The existing generic file routes remain. After removal, both focused checks passed. The first full Go run exceeded the ten-minute SQLite timeout and hit shared cache misses. The bounded retry passed with `GOMAXPROCS=4 make -C apps/backend test GOFLAGS='-p=3 -timeout=30m'`. The initial browser run also exposed a render loop on opening the panel. An inline empty object changed on every render and triggered a new load. The fix uses stable initial state. The missing-metadata fixture now starts from a valid binding because the API correctly refuses unknown secret IDs.

The prepared multi-repository fixture exposed a path-dependent inventory. A component test reproduced missing rows and passed after projecting attachment IDs. The browser also exposed stale counts and lost focus. Keying by binding content and returning focus on close resolved those issues. The phone test previously waited for an attribute on an unmounted drawer. A mounted check allows the touch path to proceed. The no-file check uses one materialized phone task. The inventory journey covers switching tasks. The keyboard-height check uses a resized viewport, not a physical soft keyboard.

The frozen install, targeted Vitest (9 files, 51 tests), typecheck, translation validation, route search and whitespace check passed. The two Playwright projects use the commands in Verification. Private captures and checked outcomes follow.

The final build passed 85 focused web tests, type checking, translations, lint and formatting. The full Go suite and changed Go package lint passed. Desktop run 45 and emulated phone run 46 passed all twelve scenarios each. See the manifest for the final commands.

```json
[
  {
    "id": "inventory",
    "observed": "The inventory follows the active task session through the delayed profile lookup and workspace switch. Only attached repository bindings and the selected agent and executor profile rows remain visible, and secret values are masked.",
    "evidence": [
      "~/.cache/kdev-control/runs/k5943/13-desktop-final/desktop-inventory-previous-session-loading.png",
      "~/.cache/kdev-control/runs/k5943/13-desktop-final/desktop-inventory.png",
      "~/.cache/kdev-control/runs/k5943/13-desktop-final/environment-journeys.ndjson",
      "~/.cache/kdev-control/runs/k5943/13-desktop-final/run.log",
      "~/.cache/kdev-control/runs/k5943/25-mobile-final/phone-inventory-previous-session-loading.png",
      "~/.cache/kdev-control/runs/k5943/25-mobile-final/phone-inventory.png",
      "~/.cache/kdev-control/runs/k5943/25-mobile-final/environment-journeys.ndjson",
      "~/.cache/kdev-control/runs/k5943/25-mobile-final/run-summary.log"
    ],
    "review": {
      "desktop/inventory": {
        "capture": "~/.cache/kdev-control/runs/k5943/13-desktop-final/desktop-inventory.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The panel shows the sources selected for the active session and keeps values masked without unrelated secret or profile rows.",
        "visual": "Repository and profile groups are distinguishable, row labels and status markers are readable, and the loading transition settles to the target inventory."
      },
      "phone/inventory": {
        "capture": "~/.cache/kdev-control/runs/k5943/25-mobile-final/phone-inventory.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The same active-session source list is available on the phone with masked values and no extra controls.",
        "visual": "The narrow layout keeps group kinds, binding keys, and masked values readable with no horizontal overflow."
      }
    },
    "attempt": 1,
    "revision": "9dc0bb220854dec6497b223d649949a49c7b226f + working tree 7b0ff657d0ff",
    "digest": "7b0ff657d0ff4a1da426497e2ed28d1a9cb99399197c48a1a8a7ab00fbd26f1b",
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/k5943/13-desktop-final/desktop-inventory-previous-session-loading.png": "8d441a53b4cac9a16d7733e3a52cc600617c901676f06fc272a457fd92ee31d3",
      "~/.cache/kdev-control/runs/k5943/13-desktop-final/desktop-inventory.png": "3b630a9597709f3b1ce64e48b327dbada51e06dd2eb267db901a84de283dbc8b",
      "~/.cache/kdev-control/runs/k5943/13-desktop-final/environment-journeys.ndjson": "f5b50af8c5d4269d309ec080da2a976ecb3b4991355ffaa7e00175ce2d5ab561",
      "~/.cache/kdev-control/runs/k5943/13-desktop-final/run.log": "3841446d2f7c66c28b7b994ff30c7eca11d53a1aa7fb8417eed0a193d13e473d",
      "~/.cache/kdev-control/runs/k5943/25-mobile-final/phone-inventory-previous-session-loading.png": "4a5f11a4f40ca34af0cd7a0d596bf4abb89bcbcb32d249d14bdafb356f09820b",
      "~/.cache/kdev-control/runs/k5943/25-mobile-final/phone-inventory.png": "5cdb2425d1dbfe8764c780cf07f0095dc18fcde6ee02e0f26b51da0125cbeb8e",
      "~/.cache/kdev-control/runs/k5943/25-mobile-final/environment-journeys.ndjson": "70d8cc30b7b55192dd66ca91f7628ca70fb31e1b68ab5d7c0777a1bfb31d13e2",
      "~/.cache/kdev-control/runs/k5943/25-mobile-final/run-summary.log": "041d4b2e809d496fd5be0fbdce4bedf0b5a8521ecca1402f76dd508a2592c6ec"
    }
  },
  {
    "id": "visibility",
    "observed": "Empty sources, missing secret references, denied metadata, and temporarily unavailable metadata appear as separate states. Retrying the executor profile recovers its name while the other states remain intact.",
    "evidence": [
      "~/.cache/kdev-control/runs/k5943/13-desktop-final/desktop-retry-unavailable.png",
      "~/.cache/kdev-control/runs/k5943/13-desktop-final/desktop-retry.png",
      "~/.cache/kdev-control/runs/k5943/13-desktop-final/environment-journeys.ndjson",
      "~/.cache/kdev-control/runs/k5943/13-desktop-final/run.log",
      "~/.cache/kdev-control/runs/k5943/25-mobile-final/phone-retry-unavailable.png",
      "~/.cache/kdev-control/runs/k5943/25-mobile-final/phone-retry.png",
      "~/.cache/kdev-control/runs/k5943/25-mobile-final/environment-journeys.ndjson",
      "~/.cache/kdev-control/runs/k5943/25-mobile-final/run-summary.log"
    ],
    "review": {
      "desktop/retry": {
        "capture": "~/.cache/kdev-control/runs/k5943/13-desktop-final/desktop-retry.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Unavailable sources have an inline retry action; missing and denied states explain what is unavailable without exposing response payloads or secret values.",
        "visual": "Error, empty, and recovered states are visually distinct and remain aligned with their source group headers."
      },
      "phone/retry": {
        "capture": "~/.cache/kdev-control/runs/k5943/25-mobile-final/phone-retry.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Touch retry is available beside the unavailable profile, while missing and denied sources retain their separate states.",
        "visual": "Status text and retry controls remain legible in the narrow panel; source group boundaries are clear."
      }
    },
    "attempt": 1,
    "revision": "9dc0bb220854dec6497b223d649949a49c7b226f + working tree 7b0ff657d0ff",
    "digest": "7b0ff657d0ff4a1da426497e2ed28d1a9cb99399197c48a1a8a7ab00fbd26f1b",
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/k5943/13-desktop-final/desktop-retry-unavailable.png": "fbd2ee5f7aa7078f0d8e3ab9462dd8125d647b8a293ad49c740d277bd2bf7b5f",
      "~/.cache/kdev-control/runs/k5943/13-desktop-final/desktop-retry.png": "c07284a91e64d0268ee1fab2a71a943fd3326b525c9f3ee7ee6e33dfb00818fa",
      "~/.cache/kdev-control/runs/k5943/13-desktop-final/environment-journeys.ndjson": "f5b50af8c5d4269d309ec080da2a976ecb3b4991355ffaa7e00175ce2d5ab561",
      "~/.cache/kdev-control/runs/k5943/13-desktop-final/run.log": "3841446d2f7c66c28b7b994ff30c7eca11d53a1aa7fb8417eed0a193d13e473d",
      "~/.cache/kdev-control/runs/k5943/25-mobile-final/phone-retry-unavailable.png": "6c06768b04a277dba7f80bc572463e517675d5eada3bc9e1ff71ec2c6b274485",
      "~/.cache/kdev-control/runs/k5943/25-mobile-final/phone-retry.png": "5caf9aee9e5e5cf9d44aee68f171f8adad0d1e2f0e5a8ebee9a8b5362d17df95",
      "~/.cache/kdev-control/runs/k5943/25-mobile-final/environment-journeys.ndjson": "70d8cc30b7b55192dd66ca91f7628ca70fb31e1b68ab5d7c0777a1bfb31d13e2",
      "~/.cache/kdev-control/runs/k5943/25-mobile-final/run-summary.log": "041d4b2e809d496fd5be0fbdce4bedf0b5a8521ecca1402f76dd508a2592c6ec"
    }
  },
  {
    "id": "no-files",
    "observed": "The Environment panel has no file or store sections or file controls. The journey opens the generic Files view, makes no environment-file request or action, and leaves the sentinel .env file unchanged.",
    "evidence": [
      "~/.cache/kdev-control/runs/k5943/13-desktop-final/desktop-no-files-initial.png",
      "~/.cache/kdev-control/runs/k5943/13-desktop-final/desktop-no-files.png",
      "~/.cache/kdev-control/runs/k5943/13-desktop-final/environment-journeys.ndjson",
      "~/.cache/kdev-control/runs/k5943/13-desktop-final/run.log",
      "~/.cache/kdev-control/runs/k5943/25-mobile-final/phone-no-files-initial.png",
      "~/.cache/kdev-control/runs/k5943/25-mobile-final/phone-no-files.png",
      "~/.cache/kdev-control/runs/k5943/25-mobile-final/environment-journeys.ndjson",
      "~/.cache/kdev-control/runs/k5943/25-mobile-final/run-summary.log"
    ],
    "review": {
      "desktop/no-files": {
        "capture": "~/.cache/kdev-control/runs/k5943/13-desktop-final/desktop-no-files.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The panel stays focused on launch sources; browsing files remains in the generic Files view.",
        "visual": "The launch-source groups remain clear with file-specific sections and controls absent."
      },
      "phone/no-files": {
        "capture": "~/.cache/kdev-control/runs/k5943/25-mobile-final/phone-no-files.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The phone uses the same focused inventory and routes workspace browsing through the generic Files view.",
        "visual": "The source list and current pending notice fit the phone layout, with no file-specific controls or horizontal overflow."
      }
    },
    "attempt": 1,
    "revision": "9dc0bb220854dec6497b223d649949a49c7b226f + working tree 7b0ff657d0ff",
    "digest": "7b0ff657d0ff4a1da426497e2ed28d1a9cb99399197c48a1a8a7ab00fbd26f1b",
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/k5943/13-desktop-final/desktop-no-files-initial.png": "3c321d19681b41a62f55832c45c1dc389db0ab86813e8ff56a1534ceff622f4b",
      "~/.cache/kdev-control/runs/k5943/13-desktop-final/desktop-no-files.png": "44b868a829041075b932f467ec58da68c17b2ca6864976517f96c881ba6193e3",
      "~/.cache/kdev-control/runs/k5943/13-desktop-final/environment-journeys.ndjson": "f5b50af8c5d4269d309ec080da2a976ecb3b4991355ffaa7e00175ce2d5ab561",
      "~/.cache/kdev-control/runs/k5943/13-desktop-final/run.log": "3841446d2f7c66c28b7b994ff30c7eca11d53a1aa7fb8417eed0a193d13e473d",
      "~/.cache/kdev-control/runs/k5943/25-mobile-final/phone-no-files-initial.png": "a12a719ecdc8a55739fd1eb39c526f8dbd6446050b7974433cc68e04a2ea0e5b",
      "~/.cache/kdev-control/runs/k5943/25-mobile-final/phone-no-files.png": "a12a719ecdc8a55739fd1eb39c526f8dbd6446050b7974433cc68e04a2ea0e5b",
      "~/.cache/kdev-control/runs/k5943/25-mobile-final/environment-journeys.ndjson": "70d8cc30b7b55192dd66ca91f7628ca70fb31e1b68ab5d7c0777a1bfb31d13e2",
      "~/.cache/kdev-control/runs/k5943/25-mobile-final/run-summary.log": "041d4b2e809d496fd5be0fbdce4bedf0b5a8521ecca1402f76dd508a2592c6ec"
    }
  },
  {
    "id": "navigation",
    "observed": "Long inventories scroll inside the Environment panel. Desktop keyboard focus stays in the binding editor and returns to its opener on cancel; on mobile, the binding drawer remains usable after viewport resize and cancel restores focus.",
    "evidence": [
      "~/.cache/kdev-control/runs/k5943/13-desktop-final/desktop-keyboard-initial.png",
      "~/.cache/kdev-control/runs/k5943/13-desktop-final/desktop-keyboard-editor-open.png",
      "~/.cache/kdev-control/runs/k5943/13-desktop-final/desktop-keyboard.png",
      "~/.cache/kdev-control/runs/k5943/13-desktop-final/environment-journeys.ndjson",
      "~/.cache/kdev-control/runs/k5943/13-desktop-final/run.log",
      "~/.cache/kdev-control/runs/k5943/25-mobile-final/phone-drawer-editor-open.png",
      "~/.cache/kdev-control/runs/k5943/25-mobile-final/phone-drawer.png",
      "~/.cache/kdev-control/runs/k5943/25-mobile-final/phone-resized.png",
      "~/.cache/kdev-control/runs/k5943/25-mobile-final/environment-journeys.ndjson",
      "~/.cache/kdev-control/runs/k5943/25-mobile-final/run-summary.log"
    ],
    "review": {
      "desktop/keyboard": {
        "capture": "~/.cache/kdev-control/runs/k5943/13-desktop-final/desktop-keyboard.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The panel has one internal scrolling region, and the editor keeps keyboard navigation within its controls before returning focus to the opener.",
        "visual": "The dialog presents the key field and actions clearly; the long inventory can be scrolled without obscuring the editor."
      },
      "phone/drawer": {
        "capture": "~/.cache/kdev-control/runs/k5943/25-mobile-final/phone-drawer.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The Add binding drawer keeps its key, secret selection, and cancel/save actions together in one touch surface.",
        "visual": "The drawer's hierarchy is clear and the long key remains within its input; both actions are visible."
      },
      "phone/resized": {
        "capture": "~/.cache/kdev-control/runs/k5943/25-mobile-final/phone-resized.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The resized drawer remains usable without adding a separate keyboard-specific flow.",
        "visual": "At the smaller viewport, the focused field and cancel/save actions remain inside the visible drawer."
      }
    },
    "attempt": 1,
    "revision": "9dc0bb220854dec6497b223d649949a49c7b226f + working tree 7b0ff657d0ff",
    "digest": "7b0ff657d0ff4a1da426497e2ed28d1a9cb99399197c48a1a8a7ab00fbd26f1b",
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/k5943/13-desktop-final/desktop-keyboard-initial.png": "35b8a16f05116645b6e37357600f52b10ccf1000fe2a657a58e163ba6444d48e",
      "~/.cache/kdev-control/runs/k5943/13-desktop-final/desktop-keyboard-editor-open.png": "b34781c1c1feafddb1c3deaf6ac8a9fae0ee1306609c206f9d14a777923a09ed",
      "~/.cache/kdev-control/runs/k5943/13-desktop-final/desktop-keyboard.png": "4d387d54c30983e3e9cf10221131c46bb5fe114e44b742f30979bc16a95d1427",
      "~/.cache/kdev-control/runs/k5943/13-desktop-final/environment-journeys.ndjson": "f5b50af8c5d4269d309ec080da2a976ecb3b4991355ffaa7e00175ce2d5ab561",
      "~/.cache/kdev-control/runs/k5943/13-desktop-final/run.log": "3841446d2f7c66c28b7b994ff30c7eca11d53a1aa7fb8417eed0a193d13e473d",
      "~/.cache/kdev-control/runs/k5943/25-mobile-final/phone-drawer-editor-open.png": "92b608efb0aeabe023b2ef9ad319866a0ccd378efc4e09b7c26379f5f7ede498",
      "~/.cache/kdev-control/runs/k5943/25-mobile-final/phone-drawer.png": "9b5bfe24e5e8d110d6f52a5866388fe8a29bbb12464f6666aaf9ad29978a84b2",
      "~/.cache/kdev-control/runs/k5943/25-mobile-final/phone-resized.png": "9b488ac4765278fdb255bb35dd6198509a85912a7c443441edbab9206aff2b22",
      "~/.cache/kdev-control/runs/k5943/25-mobile-final/environment-journeys.ndjson": "70d8cc30b7b55192dd66ca91f7628ca70fb31e1b68ab5d7c0777a1bfb31d13e2",
      "~/.cache/kdev-control/runs/k5943/25-mobile-final/run-summary.log": "041d4b2e809d496fd5be0fbdce4bedf0b5a8521ecca1402f76dd508a2592c6ec"
    }
  },
  {
    "id": "inventory",
    "observed": "The inventory follows the active session through a delayed profile lookup and workspace switch. Only attached repository bindings and the selected agent and executor profile rows remain visible; secret values stay masked.",
    "evidence": [
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/desktop-inventory-previous-session-loading.png",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/desktop-inventory.png",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/environment-journeys.ndjson",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/runner-summary.json",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-inventory-previous-session-loading.png",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-inventory.png",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/environment-journeys.ndjson",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/runner-summary.json"
    ],
    "review": {
      "desktop/inventory": {
        "capture": "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/desktop-inventory.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The panel shows the sources selected for the active session, with values masked and no unrelated secret or profile rows.",
        "visual": "Repository and profile groups are distinct, row labels and selection markers are readable, and the old lookup does not replace the target inventory."
      },
      "phone/inventory": {
        "capture": "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-inventory.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The active-session source list remains available on the phone without extra controls or unmasked values.",
        "visual": "The narrow layout keeps group kinds, binding keys, and masked values readable without horizontal overflow."
      }
    },
    "attempt": 2,
    "revision": "9dc0bb220854dec6497b223d649949a49c7b226f + working tree c2f8ec00466b",
    "digest": "c2f8ec00466ba4ce763b9109434faa00dc17915c93e6efefdd829a7b2a0535c6",
    "verdict": "pass",
    "resolution": "Rechecked the inventory after binding controls, preview and disclosure changes. Both projects passed all eight scenarios on the rebuilt application.",
    "sha256": {
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/desktop-inventory-previous-session-loading.png": "2b77de3a986330cca362a199f6e52e0d339809c400d9dc18f5417b9c08867a46",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/desktop-inventory.png": "00c8f7ba91c4939b6cfd0d8acecdc864864c85cb067ea894ed95fcb365a1b82a",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/environment-journeys.ndjson": "583a9e0070a362755db88afc3bf1f6cfcc2f357859b8da15e774c6b591cc6021",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/runner-summary.json": "a687f2e1cc2ee4e546c3865bd91658197de239972d3e60af2bc12a098877f25a",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-inventory-previous-session-loading.png": "1b616416c4e10721cf0862ea6b784723b8f701d9c268d9cd7dbc3fac838eb97b",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-inventory.png": "fcc6ff12aa552511092a4d34a5fa47161848b01d4a0dfc6b579e3474e4123a50",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/environment-journeys.ndjson": "15572744726f4e96dce5af01e4989f17103fec8c640b63d660fa5f394222bc1d",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/runner-summary.json": "e049920b0e93ff35aa27cbb7039939eb4e0d66db83ea4486f042509541898af2"
    }
  },
  {
    "id": "visibility",
    "observed": "Empty bindings, a missing secret reference, denied profile metadata, and temporarily unavailable metadata remain distinct. Retrying the executor source recovers its name while the other states stay intact.",
    "evidence": [
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/desktop-retry-unavailable.png",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/desktop-retry.png",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/environment-journeys.ndjson",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/runner-summary.json",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-retry-unavailable.png",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-retry.png",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/environment-journeys.ndjson",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/runner-summary.json"
    ],
    "review": {
      "desktop/retry": {
        "capture": "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/desktop-retry.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Unavailable metadata has an inline retry; missing and denied states explain the limit without exposing response text or secret values.",
        "visual": "Error, empty, and recovered states stay visually distinct and aligned with their source groups."
      },
      "phone/retry": {
        "capture": "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-retry.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Touch retry is beside the unavailable profile while missing and denied states retain separate explanations.",
        "visual": "Status text and retry controls remain legible on the narrow panel; source group boundaries are clear."
      }
    },
    "attempt": 2,
    "revision": "9dc0bb220854dec6497b223d649949a49c7b226f + working tree c2f8ec00466b",
    "digest": "c2f8ec00466ba4ce763b9109434faa00dc17915c93e6efefdd829a7b2a0535c6",
    "verdict": "pass",
    "resolution": "Rechecked the inventory after binding controls, preview and disclosure changes. Both projects passed all eight scenarios on the rebuilt application.",
    "sha256": {
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/desktop-retry-unavailable.png": "2949ac39653c1992c4297f472cb34991c1d9d925a47c6e55861d9a0fe750dcbd",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/desktop-retry.png": "d44e0f92505f6a48c2ebf795a482c08975f8f22ec4cd143a8fe5f7b96901c4e5",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/environment-journeys.ndjson": "583a9e0070a362755db88afc3bf1f6cfcc2f357859b8da15e774c6b591cc6021",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/runner-summary.json": "a687f2e1cc2ee4e546c3865bd91658197de239972d3e60af2bc12a098877f25a",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-retry-unavailable.png": "f24f9bb4df861960095db6e08a3cef66d8389b40f6e646b845d085e0c6bebaa2",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-retry.png": "f1e1441b96129b3da53454d98a9603376964c6120b2fc085fe843798cd4d3236",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/environment-journeys.ndjson": "15572744726f4e96dce5af01e4989f17103fec8c640b63d660fa5f394222bc1d",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/runner-summary.json": "e049920b0e93ff35aa27cbb7039939eb4e0d66db83ea4486f042509541898af2"
    }
  },
  {
    "id": "no-files",
    "observed": "The Environment panel has no file or store sections or file controls. The journey opens generic Files, makes no environment-file request or action, and leaves the sentinel .env file unchanged.",
    "evidence": [
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/desktop-no-files-initial.png",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/desktop-no-files.png",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/environment-journeys.ndjson",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/runner-summary.json",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-no-files-initial.png",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-no-files.png",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/environment-journeys.ndjson",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/runner-summary.json"
    ],
    "review": {
      "desktop/no-files": {
        "capture": "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/desktop-no-files.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The panel stays focused on launch sources; workspace browsing remains in generic Files.",
        "visual": "Source groups remain clear with file-specific sections and controls absent."
      },
      "phone/no-files": {
        "capture": "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-no-files.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The phone keeps the focused inventory and routes browsing through generic Files.",
        "visual": "The pending notice, source list, and file view remain readable without file-specific controls or horizontal overflow."
      }
    },
    "attempt": 2,
    "revision": "9dc0bb220854dec6497b223d649949a49c7b226f + working tree c2f8ec00466b",
    "digest": "c2f8ec00466ba4ce763b9109434faa00dc17915c93e6efefdd829a7b2a0535c6",
    "verdict": "pass",
    "resolution": "Rechecked the inventory after binding controls, preview and disclosure changes. Both projects passed all eight scenarios on the rebuilt application.",
    "sha256": {
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/desktop-no-files-initial.png": "db01a1876d835687b905638cf587063a9c4a0b5ff50dcc15f5459101f5a4ccf3",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/desktop-no-files.png": "b1f52fa188f9d83a0a0abdd875737fd6953a21bacf03c8f2fd00b7a982ef6df7",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/environment-journeys.ndjson": "583a9e0070a362755db88afc3bf1f6cfcc2f357859b8da15e774c6b591cc6021",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/runner-summary.json": "a687f2e1cc2ee4e546c3865bd91658197de239972d3e60af2bc12a098877f25a",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-no-files-initial.png": "a9fb8308921a9181951c029b539d060b96fc6aaa20b8ff085b8d60dc54eb491d",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-no-files.png": "a9fb8308921a9181951c029b539d060b96fc6aaa20b8ff085b8d60dc54eb491d",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/environment-journeys.ndjson": "15572744726f4e96dce5af01e4989f17103fec8c640b63d660fa5f394222bc1d",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/runner-summary.json": "e049920b0e93ff35aa27cbb7039939eb4e0d66db83ea4486f042509541898af2"
    }
  },
  {
    "id": "navigation",
    "observed": "The long inventory scrolls inside the Environment panel. Desktop keyboard navigation stays in the binding editor and cancel returns focus to its opener; on mobile, the drawer remains usable after a simulated viewport resize and cancel restores focus.",
    "evidence": [
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/desktop-keyboard-initial.png",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/desktop-keyboard-editor-open.png",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/desktop-keyboard.png",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/environment-journeys.ndjson",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/runner-summary.json",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-drawer-editor-open.png",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-drawer.png",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-resized.png",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/environment-journeys.ndjson",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/runner-summary.json"
    ],
    "review": {
      "desktop/keyboard": {
        "capture": "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/desktop-keyboard.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The panel has one internal scrolling region; the editor keeps keyboard navigation inside its controls and returns focus to the opener on cancel.",
        "visual": "The dialog presents the key field and actions clearly; the long inventory scrolls without obscuring the editor."
      },
      "phone/drawer": {
        "capture": "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-drawer.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The Add binding drawer keeps its key, secret selection, and cancel/save actions in one touch surface.",
        "visual": "The drawer hierarchy is clear and the long key and actions remain visible at the standard phone viewport."
      },
      "phone/resized": {
        "capture": "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-resized.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The focused editor remains usable at a simulated keyboard-height viewport without adding another step.",
        "visual": "The field and actions remain inside the 320 x 420 CSS-pixel viewport and the save target is hit-testable. The host browser does not render a physical OS keyboard, so this result only covers the simulated resized viewport."
      }
    },
    "attempt": 2,
    "revision": "9dc0bb220854dec6497b223d649949a49c7b226f + working tree c2f8ec00466b",
    "digest": "c2f8ec00466ba4ce763b9109434faa00dc17915c93e6efefdd829a7b2a0535c6",
    "verdict": "pass",
    "resolution": "Rechecked the inventory after binding controls, preview and disclosure changes. Both projects passed all eight scenarios on the rebuilt application.",
    "sha256": {
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/desktop-keyboard-initial.png": "8e6cb0e86aa56774b1ecc6390d939bce00518077d28146f890b39f244e85fb58",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/desktop-keyboard-editor-open.png": "6ead36333ff0407c311279bbc075fb9479e4834fd81a60c5e15e1d33a6db8611",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/desktop-keyboard.png": "99a27d4df14dac28e79d9a6ba549c6a2d29da3470a504a975fcb73d7464330b1",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/environment-journeys.ndjson": "583a9e0070a362755db88afc3bf1f6cfcc2f357859b8da15e774c6b591cc6021",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/runner-summary.json": "a687f2e1cc2ee4e546c3865bd91658197de239972d3e60af2bc12a098877f25a",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-drawer-editor-open.png": "102704bfa6e59f46d0958fbe702619364f717f6d23ec166c509f4611494becb0",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-drawer.png": "dcc95f8de69a089270a7d1928e5babf56aaa96a41a81d3583381d80f40cbf372",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-resized.png": "1b538523b88258b64fc2924f7e455450010080f85f4b707530274ccc8735c639",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/environment-journeys.ndjson": "15572744726f4e96dce5af01e4989f17103fec8c640b63d660fa5f394222bc1d",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/runner-summary.json": "e049920b0e93ff35aa27cbb7039939eb4e0d66db83ea4486f042509541898af2"
    }
  },
  {
    "id": "inventory",
    "observed": "The inventory follows the active session through a delayed profile lookup and workspace switch. Only attached repository bindings and the selected agent and executor profile rows remain visible; secret values stay masked.",
    "evidence": [
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-inventory-previous-session-loading.png",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-inventory.png",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/environment-journeys.ndjson",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/runner-summary.json",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-inventory-previous-session-loading.png",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-inventory.png",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/environment-journeys.ndjson",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/runner-summary.json"
    ],
    "review": {
      "desktop/inventory": {
        "capture": "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-inventory.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The panel shows the sources selected for the active session, with values masked and no unrelated secret or profile rows.",
        "visual": "Repository and profile groups are distinct, row labels and selection markers are readable, and the old lookup does not replace the target inventory."
      },
      "phone/inventory": {
        "capture": "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-inventory.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The active-session source list remains available on the phone without extra controls or unmasked values.",
        "visual": "The narrow layout keeps group kinds, binding keys, and masked values readable without horizontal overflow."
      }
    },
    "attempt": 3,
    "revision": "9dc0bb220854dec6497b223d649949a49c7b226f + working tree 4ffd28dd8969",
    "digest": "4ffd28dd89696720f2a6845cc1a2c8b0ad280454fa691b97ce5166e96a54443c",
    "verdict": "pass",
    "resolution": "Repeated all scenarios after the session freshness and binding review fixes on the final host build.",
    "sha256": {
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-inventory-previous-session-loading.png": "47378deee88ca33cfdc29f2db708581a3b184ea8ce192a72450d21fcb990cfe7",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-inventory.png": "b79b77348e52fbcda86efb4e105cdb3da2f4a4102c420196b27d7e88d1a16f76",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/environment-journeys.ndjson": "70238332351357592e6c539404a95f5f1391115dffa158e93c8baf352ef61aed",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/runner-summary.json": "aab64b8c42afdfd347f3d583825a71feea3a9a6d696daf24c2740f7179566b28",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-inventory-previous-session-loading.png": "a0ed94158c63ac251256c2d630bc6026a25ba1a6e9fcebed0975967eca127713",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-inventory.png": "06e9d5e99ae9f46723245ad41e67119287ba248860e8a5aff6737fc94698574f",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/environment-journeys.ndjson": "c3d8e88fb9e158a38e820eeb24b5461e6a69000e9c3cd5282175d2e2aade780c",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/runner-summary.json": "cebf1019ed023aa71918f67779b125f11d201d7537b56a45a92c2e9ed608c76b"
    }
  },
  {
    "id": "visibility",
    "observed": "Empty bindings, a missing secret reference, denied profile metadata, and temporarily unavailable metadata remain distinct. Retrying the executor source recovers its name while the other states stay intact.",
    "evidence": [
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-retry-unavailable.png",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-retry.png",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/environment-journeys.ndjson",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/runner-summary.json",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-retry-unavailable.png",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-retry.png",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/environment-journeys.ndjson",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/runner-summary.json"
    ],
    "review": {
      "desktop/retry": {
        "capture": "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-retry.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Unavailable metadata has an inline retry; missing and denied states explain the limit without exposing response text or secret values.",
        "visual": "Error, empty, and recovered states stay visually distinct and aligned with their source groups."
      },
      "phone/retry": {
        "capture": "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-retry.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Touch retry is beside the unavailable profile while missing and denied states retain separate explanations.",
        "visual": "Status text and retry controls remain legible on the narrow panel; source group boundaries are clear."
      }
    },
    "attempt": 3,
    "revision": "9dc0bb220854dec6497b223d649949a49c7b226f + working tree 4ffd28dd8969",
    "digest": "4ffd28dd89696720f2a6845cc1a2c8b0ad280454fa691b97ce5166e96a54443c",
    "verdict": "pass",
    "resolution": "Repeated all scenarios after the session freshness and binding review fixes on the final host build.",
    "sha256": {
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-retry-unavailable.png": "9661ae27961802153b7741455ad8306e204806fdc4813bc4f07f978994bb0abf",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-retry.png": "0c0568db982beeec2fdc75f5f604887063ad82b1fa626e833a1592f402826b46",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/environment-journeys.ndjson": "70238332351357592e6c539404a95f5f1391115dffa158e93c8baf352ef61aed",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/runner-summary.json": "aab64b8c42afdfd347f3d583825a71feea3a9a6d696daf24c2740f7179566b28",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-retry-unavailable.png": "a144ac1896fbe386aa1468c262012fd8acfaebaa7b9ba8accc9be48df7e58f33",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-retry.png": "7b11785428e64d703ff8ff7935e647a34fab2034ca62d5acd4e8f117a8b3278d",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/environment-journeys.ndjson": "c3d8e88fb9e158a38e820eeb24b5461e6a69000e9c3cd5282175d2e2aade780c",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/runner-summary.json": "cebf1019ed023aa71918f67779b125f11d201d7537b56a45a92c2e9ed608c76b"
    }
  },
  {
    "id": "no-files",
    "observed": "The Environment panel has no file or store sections or file controls. The journey opens generic Files, makes no environment-file request or action, and leaves the sentinel .env file unchanged.",
    "evidence": [
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-no-files-initial.png",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-no-files.png",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/environment-journeys.ndjson",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/runner-summary.json",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-no-files-initial.png",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-no-files.png",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/environment-journeys.ndjson",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/runner-summary.json"
    ],
    "review": {
      "desktop/no-files": {
        "capture": "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-no-files.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The panel stays focused on launch sources; workspace browsing remains in generic Files.",
        "visual": "Source groups remain clear with file-specific sections and controls absent."
      },
      "phone/no-files": {
        "capture": "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-no-files.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The phone keeps the focused inventory and routes browsing through generic Files.",
        "visual": "The pending notice, source list, and file view remain readable without file-specific controls or horizontal overflow."
      }
    },
    "attempt": 3,
    "revision": "9dc0bb220854dec6497b223d649949a49c7b226f + working tree 4ffd28dd8969",
    "digest": "4ffd28dd89696720f2a6845cc1a2c8b0ad280454fa691b97ce5166e96a54443c",
    "verdict": "pass",
    "resolution": "Repeated all scenarios after the session freshness and binding review fixes on the final host build.",
    "sha256": {
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-no-files-initial.png": "7ac2aa063e7b7711d92e507a1b9f08765813190087eb5c5348bfef34d65b448a",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-no-files.png": "0e7800dcae548b29013402b20950990fbd1bdf5f6f8c46d98d30292aaacfec52",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/environment-journeys.ndjson": "70238332351357592e6c539404a95f5f1391115dffa158e93c8baf352ef61aed",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/runner-summary.json": "aab64b8c42afdfd347f3d583825a71feea3a9a6d696daf24c2740f7179566b28",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-no-files-initial.png": "8d3286cf204eeb6b559b3d73437cdf0f8eece376be697a4b6801ff29872fde65",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-no-files.png": "8d3286cf204eeb6b559b3d73437cdf0f8eece376be697a4b6801ff29872fde65",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/environment-journeys.ndjson": "c3d8e88fb9e158a38e820eeb24b5461e6a69000e9c3cd5282175d2e2aade780c",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/runner-summary.json": "cebf1019ed023aa71918f67779b125f11d201d7537b56a45a92c2e9ed608c76b"
    }
  },
  {
    "id": "navigation",
    "observed": "The long inventory scrolls inside the Environment panel. Desktop keyboard navigation stays in the binding editor and cancel returns focus to its opener; on mobile, the drawer remains usable after a simulated viewport resize and cancel restores focus.",
    "evidence": [
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-keyboard-initial.png",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-keyboard-editor-open.png",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-keyboard.png",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/environment-journeys.ndjson",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/runner-summary.json",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-drawer-editor-open.png",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-drawer.png",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-resized.png",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/environment-journeys.ndjson",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/runner-summary.json"
    ],
    "review": {
      "desktop/keyboard": {
        "capture": "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-keyboard.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The panel has one internal scrolling region; the editor keeps keyboard navigation inside its controls and returns focus to the opener on cancel.",
        "visual": "The dialog presents the key field and actions clearly; the long inventory scrolls without obscuring the editor."
      },
      "phone/drawer": {
        "capture": "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-drawer.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The Add binding drawer keeps its key, secret selection, and cancel/save actions in one touch surface.",
        "visual": "The drawer hierarchy is clear and the long key and actions remain visible at the standard phone viewport."
      },
      "phone/resized": {
        "capture": "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-resized.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The focused editor remains usable at a simulated keyboard-height viewport without adding another step.",
        "visual": "The field and actions remain inside the 320 x 420 CSS-pixel viewport and the save target is hit-testable. The host browser does not render a physical OS keyboard, so this result only covers the simulated resized viewport."
      }
    },
    "attempt": 3,
    "revision": "9dc0bb220854dec6497b223d649949a49c7b226f + working tree 4ffd28dd8969",
    "digest": "4ffd28dd89696720f2a6845cc1a2c8b0ad280454fa691b97ce5166e96a54443c",
    "verdict": "pass",
    "resolution": "Repeated all scenarios after the session freshness and binding review fixes on the final host build.",
    "sha256": {
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-keyboard-initial.png": "6a4b0beda671cf5c65323be04090dc79a73227ad7a246a3ca6929665c9bea366",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-keyboard-editor-open.png": "8c8e7bdc92d9d1ef5e9146d628361dd8354cbbcf1a99083c6791cc503ec6ad96",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-keyboard.png": "fc550ce8e3786961c60cd107d43b4b8fb95eb1cb9475b9eb4c7c727073f29e88",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/environment-journeys.ndjson": "70238332351357592e6c539404a95f5f1391115dffa158e93c8baf352ef61aed",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/runner-summary.json": "aab64b8c42afdfd347f3d583825a71feea3a9a6d696daf24c2740f7179566b28",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-drawer-editor-open.png": "b845ead3df648cc5520eddac1202182ee26561843e370a2d75e6229e7b6bcc6b",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-drawer.png": "10e7f17de92f637638254e7eca494c0d17ba16bcee616ce4891d0e083b86f446",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-resized.png": "2adc0fa0961d249718120928687618b83938c3f5f511b04ff34540f46932d299",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/environment-journeys.ndjson": "c3d8e88fb9e158a38e820eeb24b5461e6a69000e9c3cd5282175d2e2aade780c",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/runner-summary.json": "cebf1019ed023aa71918f67779b125f11d201d7537b56a45a92c2e9ed608c76b"
    }
  }
]
```
