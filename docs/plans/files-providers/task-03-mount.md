---
id: "03-mount"
specification_version: 1
title: "Mount and recover Files views in both shells"
status: pending
wave: 3
depends_on: ["01-projection", "02-commands"]
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLUGINS-FILES-003
  - REQ-PLUGINS-FILES-004
acceptance_criteria:
  - AC-PLUGINS-FILES-003.1
  - AC-PLUGINS-FILES-003.2
  - AC-PLUGINS-FILES-003.3
  - AC-PLUGINS-FILES-004.2
system_design:
  - ../../specs/plugins/system-design/files-providers.md
---

# Task 03 — Mount and recover Files views in both shells

## Summary

Enable generation-bound mounting with a fixture and preserve the native no-choice path.

## In scope

Use existing registry staging, host picker and a bootstrap bypass before imports. Localize every new label in all locales. Exercise responsive access and fallback.

## Out of scope

Compiling official source into the application or changing plugin activation policy.

## Acceptance

  - Only explicit selection persists for that account and workspace. Guards precede mount.
  - Eligible prior load survives staging failure. Native recovery clears only Files choice and bypass executes zero plugin modules.

## ASCII UI preview

**UI-01 Desktop** Open Files in the saved panel. Keep the picker fixed above
the scrolling tree when choices exist. The menu shows provider attribution.

```text
Files              [View v] | Open diff
[Search] [+] [Collapse all] | dirty tab *
v api          +---------------------+
  v src        | Default             |
    main.go    | Official (Files)    |
               | Compact (Custom)    |
               +---------------------+
```

**UI-02 Phone and tablet** Use the current Files navigation and a touch
sheet over the browser. Pin the title, scroll choices, return focus on close.

```text
< Files          [View]
[Search]        [+] ...
v api / src
  main.go         [...]
+---------------------+
| View            [x] |
| Default             |
| Official (Files)    |
| Compact (Custom)    |
+---------------------+
```

**UI-03 Recovery** Both shells keep native rows usable below the host notice.

```text
View unavailable
[Retry] [Restore default]
v api
  main.go           [...]
```

Structure and host recovery are required. Labels, icons and spacing illustrate
localized UI Kit controls. No picker in the ordinary native-only path.
UI-01/02 cover AC-PLUGINS-FILES-003.1 and AC-PLUGINS-FILES-004.2.
UI-03 covers AC-PLUGINS-FILES-003.2. Check focus and retained context
under AC-PLUGINS-FILES-003.3 in the integrated run.
See the [combined preview](plan.md#ascii-ui-preview).
## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/packages/plugin-sdk/src/index.ts",
    "apps/web/lib/ws/workspace-files.ts",
    "apps/backend/internal/agent/handlers/workspace_file_handlers.go",
    "apps/web/components/task/files-controller.ts",
    "apps/web/components/task/file-browser-tree-reader.ts",
    "apps/web/components/task/file-browser-data.ts",
    "apps/web/components/task/file-browser-search.ts",
    "apps/web/components/task/file-browser-tree-cache.ts",
    "apps/backend/internal/agent/handlers/files_commands.go",
    "apps/backend/internal/plugins/approval_service.go",
    "apps/backend/internal/agentctl/server/process/workspace_files.go",
    "apps/web/components/task/files-intents.ts",
    "apps/web/components/task/file-browser-actions.ts",
    "apps/web/components/task/file-browser-move.ts",
    "apps/web/hooks/use-file-operations.ts",
    "apps/web/lib/plugins/host.ts",
    "apps/web/lib/plugins/registry.ts",
    "apps/web/lib/plugins/host-lifecycle.test.ts",
    "apps/web/lib/plugins/registry-files-views.test.ts",
    "apps/web/components/task/files-panel.tsx",
    "apps/web/components/task/task-files-panel.tsx",
    "apps/web/components/task/file-browser.tsx",
    "apps/web/components/task/files-view-choice.tsx",
    "apps/web/e2e/tests/task/files-provider-choice.spec.ts",
    "apps/web/e2e/tests/task/mobile-files-provider-choice.spec.ts"
  ],
  "scenarios": [
    {
      "id": "choice",
      "ac": [
        "AC-PLUGINS-FILES-003.1",
        "AC-PLUGINS-FILES-004.2"
      ],
      "owner": "03-mount",
      "setup": "Two approved owners with equal labels, second workspace and account",
      "action": "Install, enable, preview, cancel, select and reload. Switch accounts and open archived and sessionless tasks.",
      "expected": "Only explicit selection persists for that account and workspace. Guards precede mount.",
      "check": "files-provider-choice specs compare saved layout, chooser order, touch activation and mount counts.",
      "surfaces": [
        "desktop/menu",
        "tablet/sheet",
        "phone/sheet",
        "phone/landscape",
        "desktop/archive",
        "phone/no-session"
      ]
    },
    {
      "id": "recovery",
      "ac": [
        "AC-PLUGINS-FILES-003.2",
        "AC-PLUGINS-FILES-003.3"
      ],
      "owner": "03-mount",
      "setup": "Selected fixture with duplicate registration, invalid schema and failing module variants",
      "action": "Stage invalid update then crash renderer, retry, remove and restart with import bypass",
      "expected": "Eligible prior load survives staging failure. Native recovery clears only Files choice and bypass executes zero plugin modules.",
      "check": "host-lifecycle.test.ts and choice specs check generation, import sentinel, fallback focus and storage after reload.",
      "surfaces": [
        "desktop/fallback",
        "phone/fallback",
        "tablet/fallback",
        "desktop/safe-start",
        "phone/safe-start"
      ]
    }
  ]
}
```

## Verification

A failed renderer can take its reset button down with it. Force a throw and inspect focus outside the boundary. At 568x320 overflow the sheet, touch the last choice and resize while open. Repeat by keyboard.

```bash
set -e
(cd apps/web && pnpm exec vitest run lib/plugins/host-lifecycle.test.ts lib/plugins/registry-files-views.test.ts && pnpm run typecheck)
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/task/files-provider-choice.spec.ts
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/task/mobile-files-provider-choice.spec.ts
```

Retain commands, exact input revisions, assertions and observed outcomes
with hashes under the private run directory. Reconcile inputs with actual
files before evidence capture. Inspect every declared surface using the [UI review](../../../.agents/skills/qa/references/ui-review.md). Record separate simplicity and visual quality verdicts and capture focus and touch behavior.

## Files likely touched

  - `apps/packages/plugin-sdk/src/index.ts`
  - `apps/web/lib/ws/workspace-files.ts`
  - `apps/backend/internal/agent/handlers/workspace_file_handlers.go`
  - `apps/web/components/task/files-controller.ts`
  - `apps/web/components/task/file-browser-tree-reader.ts`
  - `apps/web/components/task/file-browser-data.ts`
  - `apps/web/components/task/file-browser-search.ts`
  - `apps/web/components/task/file-browser-tree-cache.ts`
  - `apps/backend/internal/agent/handlers/files_commands.go`
  - `apps/backend/internal/plugins/approval_service.go`
  - `apps/backend/internal/agentctl/server/process/workspace_files.go`
  - `apps/web/components/task/files-intents.ts`
  - `apps/web/components/task/file-browser-actions.ts`
  - `apps/web/components/task/file-browser-move.ts`
  - `apps/web/hooks/use-file-operations.ts`
  - `apps/web/lib/plugins/host.ts`
  - `apps/web/lib/plugins/registry.ts`
  - `apps/web/lib/plugins/host-lifecycle.test.ts`
  - `apps/web/lib/plugins/registry-files-views.test.ts`
  - `apps/web/components/task/files-panel.tsx`
  - `apps/web/components/task/task-files-panel.tsx`
  - `apps/web/components/task/file-browser.tsx`
  - `apps/web/components/task/files-view-choice.tsx`
  - `apps/web/e2e/tests/task/files-provider-choice.spec.ts`
  - `apps/web/e2e/tests/task/mobile-files-provider-choice.spec.ts`

## Dependencies

01-projection, 02-commands. Apply the [entry gates](plan.md#decisions).

## Risks

A failed renderer can take its reset button down with it.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/plugins/requirements/files-providers.md),
[design](../../specs/plugins/system-design/files-providers.md) and scenario inputs above.

## Results

Pending.
