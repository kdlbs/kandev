---
id: "02-plugin-shortcut-editor"
title: "Plugin shortcut editor placement"
status: completed
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-PLUGINS-PLUGIN-SHORTCUT-SETTINGS-001
acceptance_criteria:
  - AC-PLUGINS-PLUGIN-SHORTCUT-SETTINGS-001.3
  - AC-PLUGINS-PLUGIN-SHORTCUT-SETTINGS-001.5
  - AC-PLUGINS-PLUGIN-SHORTCUT-SETTINGS-001.6
  - AC-PLUGINS-PLUGIN-SHORTCUT-SETTINGS-001.8
system_design:
  - "../../specs/plugins/system-design/plugin-shortcut-settings.md"
---

# Task 02: Plugin shortcut editor placement

Part of [plan.md](plan.md).

## Acceptance

- Recording, clearing or resetting a plugin shortcut changes a route-local draft
  and saves through the shared Settings action (AC ...001.3).
- Conflict warnings compare effective bindings and name the other action
  (AC ...001.5).
- A plugin with no declared keybindings renders no empty shortcut card, and a
  disabled plugin keeps its shortcuts visible (AC ...001.6).
- A plugin can place the host's editor for a declared binding beside its own
  options. The placed row keeps the draft, save and deep-link behavior and does
  not also appear in the card (AC ...001.8).

Not claimed in this change: AC ...001.1, ...001.2, ...001.4 and ...001.7. The
phone path in ...001.7 is covered by the plugin repository's browser test, not
by a test in this repository.

## Verification

```bash
cd apps/web && pnpm exec vitest run components/settings/plugins/plugin-shortcuts-card.test.tsx components/settings/plugins/use-shortcut-editor-targets.test.tsx
```

## Results

- Result pending the run recorded in the change log.

## Files likely touched

- `apps/web/components/settings/plugins/plugin-shortcuts-card.tsx`
- `apps/web/components/settings/plugins/use-shortcut-editor-targets.ts`
- `apps/web/components/settings/plugins/plugin-detail.tsx`
- `apps/web/lib/plugins/types.ts`
