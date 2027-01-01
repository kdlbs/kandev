---
id: "04-default-kanban-overview"
title: "Default Kanban overview"
status: done
specification_version: 1
wave: 4
depends_on:
  - "03-picker-overview"
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKSPACE-OVERVIEW-COUNTS-001
acceptance_criteria:
  - AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.1
  - AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.2
  - AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.4
  - AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.6
system_design:
  - ../../specs/tasks/system-design/workspace-overview-counts.md
---

# Default Kanban overview

Status: done

Deliver AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.1, .2, .4 and .6.

1. Separate overview registration from the Integrated Control flag. Preserve the
   browser session guard and organization access checks. Scope the overview
   collection to Kanban and enforce that scope on its per-workspace detail read.
   Keep the shared running-task badge available for both workspace types.
2. Expose Kanban overview from the desktop and phone picker with two eligible
   boards. Preserve the URL, refresh, original task links and localized labels.
   Keep coordinator navigation and the Office activity projection under their
   existing flags.
3. Exercise an isolated instance with zero, one and two boards, one board plus
   one Office, and two boards plus one Office. Test direct navigation and switching
   organizations with a pending read. With Integrated Control off, confirm that
   the broader dashboard remains gated and the eligible overview opens. Verify
   both picker layouts, backend access, and public setup instructions.

The [dashboard layout work order](task-05-actionable-kanban-overview.md) uses the eligible boards established here.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/app-sidebar/app-sidebar-workspace-picker.test.tsx",
    "apps/web/components/app-sidebar/app-sidebar-workspace-picker.tsx",
    "apps/web/components/workspaces/workspace-picker-content.tsx",
    "apps/web/e2e/tests/layout/workspace-picker-shortcut.spec.ts",
    "apps/web/lib/workspaces/workspace-type.test.ts",
    "apps/web/lib/workspaces/workspace-type.ts",
    "apps/web/src/spa-routes.integrated-control.test.ts",
    "apps/web/src/spa-routes.tsx"
  ],
  "scenarios": [
    {
      "id": "default-kanban-scope",
      "owner": "kandev",
      "setup": "Seed Kanban and Office workspaces and vary the Integrated Control flag and workspace access.",
      "action": "Use the picker and direct route on desktop and phone, then run the scoped-read route and stale-response tests.",
      "expected": "Two readable Kanban boards enable the picker entry. Office boards and former account responses stay out of Kanban overview.",
      "check": "(cd apps/backend && go test -trimpath ./internal/task/repository/sqlite ./internal/task/service ./internal/backendapp -run '^TestWorkspace(Overview|RunningTaskCounts)' -count=1) && (cd apps/web && pnpm exec vitest run components/app-sidebar/app-sidebar-workspace-picker.test.tsx components/integrated-control/workspace-overview.test.tsx components/integrated-control/workspace-recent-activity.test.tsx hooks/domains/coordinator/use-workspace-overview.test.tsx hooks/domains/coordinator/use-workspace-running-tasks.test.tsx hooks/domains/workspace/use-workspace-running-task-counts.test.tsx lib/api/domains/workspace-activity-api.test.ts src/spa-routes.integrated-control.test.ts) && (cd apps/web && pnpm e2e:run --host --no-build --project chromium e2e/tests/coordinator/integrated-control.spec.ts e2e/tests/layout/workspace-picker-shortcut.spec.ts -- --retries=0) && (cd apps/web && pnpm e2e:run --host --no-build --project mobile-chrome e2e/tests/coordinator/mobile-integrated-control.spec.ts -- --retries=0)",
      "ac": [
        "AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.1",
        "AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.2",
        "AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.4",
        "AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.6"
      ],
      "surfaces": [
        "desktop",
        "phone"
      ]
    }
  ]
}
```

## Verification

```bash
(cd apps/backend && go test -trimpath ./internal/task/repository/sqlite ./internal/task/service ./internal/backendapp -run '^TestWorkspace(Overview|RunningTaskCounts)' -count=1)
(cd apps/web && pnpm exec vitest run components/app-sidebar/app-sidebar-workspace-picker.test.tsx components/integrated-control/workspace-overview.test.tsx components/integrated-control/workspace-recent-activity.test.tsx hooks/domains/coordinator/use-workspace-overview.test.tsx hooks/domains/coordinator/use-workspace-running-tasks.test.tsx hooks/domains/workspace/use-workspace-running-task-counts.test.tsx lib/api/domains/workspace-activity-api.test.ts src/spa-routes.integrated-control.test.ts)
(cd apps/web && pnpm e2e:run --host --no-build --project chromium e2e/tests/coordinator/integrated-control.spec.ts e2e/tests/layout/workspace-picker-shortcut.spec.ts -- --retries=0)
(cd apps/web && pnpm e2e:run --host --no-build --project mobile-chrome e2e/tests/coordinator/mobile-integrated-control.spec.ts -- --retries=0)
```

## Results

```json
[
  {
    "id": "default-kanban-scope",
    "attempt": 1,
    "observed": "Two readable Kanban boards enable the picker entry. Office boards and former account responses stay out of Kanban overview.",
    "revision": "98505ddbfc91832ac2fce91e5bd41d2f8ec93619 with PR fixup working-tree changes captured in the input digest",
    "digest": "c22bbd8941952d3f39eff4b62b5f623e1002904f93c8bdac36903a40452602f3",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/kanban-overview-delivery/r2-overview-go.log",
      "/root/.cache/kdev-control/runs/kanban-overview-delivery/r2-web.log",
      "/root/.cache/kdev-control/runs/kanban-overview-delivery/r2-desktop.log",
      "/root/.cache/kdev-control/runs/kanban-overview-delivery/r2-phone.log"
    ],
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/kanban-overview-delivery/r2-desktop-picker.png",
        "simplicity": "Kanban overview is the first action in the open picker.",
        "visual": "The overview action and workspace rows have distinct spacing and readable labels.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/kanban-overview-delivery/r2-phone-picker.png",
        "simplicity": "The navigation sheet exposes the workspace picker and its overview action.",
        "visual": "The dropdown stays inside the phone viewport and its actions have room for touch.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/kanban-overview-delivery/r2-overview-go.log": "5a08e3a938f70b2a9c1b945837ba916d9e10d7fc7a54321ed7af60d92a219ea4",
      "/root/.cache/kdev-control/runs/kanban-overview-delivery/r2-web.log": "72d90cc77c87d7b4b25cb12815c42d67b62b25fc4740b207bd2e1f0f6935824e",
      "/root/.cache/kdev-control/runs/kanban-overview-delivery/r2-desktop.log": "e20e3aceac16d8f0c1bc896031a8faf49c1e8366cba6c7d4762c040b60475898",
      "/root/.cache/kdev-control/runs/kanban-overview-delivery/r2-phone.log": "bb91619ea541d71439c9961b8a66792c18cf6f8ea1a26b2e7752f45899131708",
      "/root/.cache/kdev-control/runs/kanban-overview-delivery/r2-desktop-picker.png": "e84378079501de0d64fc7781aa8011da60b2c6163bab11913ee8995e58656245",
      "/root/.cache/kdev-control/runs/kanban-overview-delivery/r2-phone-picker.png": "691bc13fc97ab99356c4e12bc30bfb6897e069e8815ddaff7083e3e1184bde0b"
    }
  }
]
```

- Overview count and per-workspace detail routes are registered in both Integrated Control flag states with the existing browser-session and organization access checks. Overview rows and counts include only Kanban workspaces using the empty native `office_workflow_id` default; Office workspaces stay in the shared running-task counts and return 404 from the Kanban detail read.
- The desktop and phone workspace picker offers Kanban overview with two readable Kanban workspaces independently of the Integrated Control flag. Office workspaces do not count toward the threshold, and the broader dashboard and coordinator navigation keep their flags. The `/control/workspace-overview` deep link resolves independently of the coordinator and Integrated Control gates and shows Kanban-specific minimum copy with fewer than two boards.
- Focused backend tests cover route readiness in both flag states, Office exclusion, Kanban-only detail reads, authorization, running counts keeping Office workspaces, and access errors. Component, hook, and route tests cover the picker threshold, minimum state, pending-read scope changes, and late response rejection. Desktop and phone browser scenarios cover the picker entry, Office exclusion, direct navigation, activity scope, and the gated dashboard.
- Public setup instructions in `docs/public/use-kandev.md` describe the default picker entry, Kanban-only threshold, quiet and partial states, running summary, and Office activity scope. Public documentation validation passed.
- The authorized planning handoff recorded in `plan.md#kanban-overview-delivery` supersedes the original Integrated Control gate and picker eligibility criteria (`AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.1` and `.6`). The broader Integrated Control dashboard keeps its flag.
- Verification: `go test -trimpath ./internal/task/repository/sqlite -run '^TestWorkspaceOverview' -count=1`; `go test -trimpath -race ./internal/task/service -run '^TestWorkspaceOverview' -count=1`; `go test -trimpath ./internal/backendapp -run '^TestWorkspace(Overview|RunningTaskCounts)' -count=1`; `go run ./cmd/sqlguard ./internal`; changed-file Go lint (`0 issues`); `bash scripts/lint-go-changed ...`. Web: `pnpm exec vitest run` on the 11 related suites (109 tests passed); `pnpm run lint`; `pnpm run typecheck`; `pnpm run i18n:check`; `pnpm run i18n:ratchet`. Managed browser runs: `CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --no-build --project chromium e2e/tests/coordinator/integrated-control.spec.ts -- --retries=0` (11 passed) and `CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --no-build --project mobile-chrome e2e/tests/coordinator/mobile-integrated-control.spec.ts -- --retries=0` (11 passed). Documentation: `python3 scripts/plan.py validate docs/plans/workspace-overview-counts`, `python3 scripts/list-docs.py validate`, `python3 scripts/lint-spec-files.py --all`, `node scripts/validate-public-docs.mjs`, `git diff --check`. The final review reran both SQLite and PostgreSQL 18.6 repository cases, workspace authorization service cases, and browser route checks successfully.
