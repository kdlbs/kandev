---
id: "07-shortcuts"
specification_version: 1
title: "Route native and plugin shortcuts"
status: done
wave: 5
depends_on: ["06-manager"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-RESOURCES-004
acceptance_criteria:
  - AC-PLATFORM-RESOURCES-004.2
system_design:
  - ../../specs/platform/system-design/session-resources.md
---

# Task 07: Route native and plugin shortcuts

## Summary

Open one manager per effective binding. Keep explicit remaps intact.

## In scope

Register a configurable Mod+Shift+Escape default in constants and overrides. Respect the existing native reservation in use-plugin-shortcuts and expose conflicts in shortcut settings. Test the legacy plugin ID without requiring plugin installation.

## Out of scope

Removing, reconfiguring or disabling plugins.

## Acceptance

- Core wins collisions once, released combo available to plugin, no override mutation.

## ASCII UI preview

[Combined preview](plan.md#ascii-ui-preview)

### UI-04 Shortcut settings

```text
Task Manager       Mod+Shift+Escape    [Change]
Plugin shortcut    Conflict            [Change]
```

Show effective bindings using existing settings controls. Wrap labels and actions on narrow screens.

AC-PLATFORM-RESOURCES-004.2 — bindings.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/hooks/use-plugin-shortcuts.ts",
    "apps/web/hooks/use-plugin-shortcuts.test.ts",
    "apps/web/hooks/use-keyboard-shortcut.ts",
    "apps/web/lib/keyboard/constants.ts",
    "apps/web/lib/keyboard/shortcut-overrides.ts",
    "apps/web/lib/keyboard/shortcut-overrides.test.ts",
    "apps/web/lib/keyboard/shortcut-conflicts.ts",
    "apps/web/components/system-metrics/task-manager.tsx",
    "apps/web/src/locales/en/settings.json",
    "apps/web/src/locales/fr/settings.json",
    "apps/web/src/locales/ja/settings.json",
    "apps/web/src/locales/ko/settings.json",
    "apps/web/src/locales/pseudo/settings.json",
    "apps/web/src/locales/pt-pt/settings.json",
    "apps/web/src/locales/zh-cn/settings.json",
    "apps/web/src/locales/zh-hk/settings.json",
    "apps/web/src/locales/zh-tw/settings.json"
  ],
  "scenarios": [
    {
      "id": "bindings",
      "ac": ["AC-PLATFORM-RESOURCES-004.2"],
      "setup": "Plugin absent, default conflict, distinct remaps and disabled native binding",
      "action": "Dispatch effective combinations and inspect shortcut settings",
      "expected": "Core wins collisions once, released combo available to plugin, no override mutation",
      "check": "use-plugin-shortcuts.test.ts manager dispatch and shortcut-overrides.test.ts remapped manager, UI-04",
      "surfaces": ["desktop/conflict", "desktop/remapped"],
      "owner": "07-shortcuts"
    }
  ]
}
```

## Verification

A reserved key may be swallowed or dispatch twice. Test actual capture and bubble routing. Use each setup and action above. Record baseline, actual observations, exact command and private proof per scenario. Capture named surfaces at plan viewport sizes. Compare focus, overflow, legibility and interaction simplicity against the plan previews.

```bash
(cd apps/web && pnpm exec vitest run hooks/use-plugin-shortcuts.test.ts lib/keyboard/shortcut-overrides.test.ts)
```

## Files likely touched

- `apps/web/hooks/use-plugin-shortcuts.ts`
- `apps/web/hooks/use-plugin-shortcuts.test.ts`
- `apps/web/hooks/use-keyboard-shortcut.ts`
- `apps/web/lib/keyboard/constants.ts`
- `apps/web/lib/keyboard/shortcut-overrides.ts`
- `apps/web/lib/keyboard/shortcut-overrides.test.ts`
- `apps/web/lib/keyboard/shortcut-conflicts.ts`
- `apps/web/components/system-metrics/task-manager.tsx`

## Dependencies

06-manager

## Risks

A reserved key may be swallowed or dispatch twice. Test actual capture and bubble routing.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/platform/requirements/session-resources.md), [design](../../specs/platform/system-design/session-resources.md) and [sampling decision](../../decisions/2026-12-29-session-resource-interest.md). The scenario inputs include planned files and shared dependencies. Reconcile all paths before proof.

## Results

2026-12-30: Registered `TASK_MANAGER` as a configurable shortcut defaulting to Mod+Shift+Escape in the shared constants and overrides map, added the localized shortcut label in all locales, and dispatched it in the capture-phase app shortcut layer before the plugin dispatcher. Effective core reservations include the resolved native binding, so a colliding plugin action does not fire, native opens once, stored overrides are untouched, moving or clearing the native binding frees the old combination for the plugin and distinct remaps remain available. Existing shortcut settings rows and conflict warnings show the effective binding and plugin conflict without new controls.

Verified:
- `pnpm exec vitest run lib/keyboard/shortcut-overrides.test.ts hooks/use-plugin-shortcuts.test.ts components/settings/keyboard-shortcuts-card.test.tsx` passed (61 tests).
- `pnpm typecheck` and `pnpm i18n:check` passed from `apps/web`; changed-file Oxlint passed.

Not yet verified: no Playwright coverage was run for recording, collision warnings or shortcut settings on phone; those are owned by order 08.
