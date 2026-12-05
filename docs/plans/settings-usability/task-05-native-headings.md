---
id: 05-native-headings
title: Remove repeated native settings headings
status: done
wave: 5
depends_on: []
plan: plan.md
requirements:
  - REQ-UI-SETTINGS-COMPOSITION-001
  - REQ-UI-SETTINGS-COMPOSITION-004
acceptance_criteria:
  - AC-UI-SETTINGS-COMPOSITION-001.1
  - AC-UI-SETTINGS-COMPOSITION-001.2
  - AC-UI-SETTINGS-COMPOSITION-001.3
  - AC-UI-SETTINGS-COMPOSITION-001.4
  - AC-UI-SETTINGS-COMPOSITION-001.6
  - AC-UI-SETTINGS-COMPOSITION-004.2
  - AC-UI-SETTINGS-COMPOSITION-004.5
system_design:
  - ../../specs/ui/system-design/settings-composition.md
---

# Remove repeated native settings headings

## Scope

Give Appearance and Global Secrets one title and introduction. Remove duplicate Database, History compaction, and Backups headings and repeated help in Data & Logs. Give Users and API tokens one heading above their existing list. Reuse shared groups and rows with one inset. Keep existing settings discovery targets on the surviving headings or controls.

Own the affected Settings page and group callers in `general-settings.tsx`, `secrets-settings.tsx`, `system/data-logs-settings.tsx`, `system/database-stats-card.tsx`, `system/tool-payload-retention-card.tsx`, `system/backups-table.tsx`, `system/users-table.tsx`, and `account/api-tokens.tsx`. Keep workspace secret scope, table actions, destructive confirmations, values, and route save lifecycles. Keep large logs and resource tables usable at their existing widths.

## ASCII UI preview

UI-04 excerpt from the [combined preview](plan.md#ui-04--native-settings-headings).

```text
Appearance
  [Theme and display rows]
Settings Menu
  [Menu choices]

Data & Logs      [Database | Logs]
Database
  [Stats and maintenance actions]
History compaction
  [Schedule and status]
Backups
  [List and actions]
```

Phone content uses the current single scroll pane. Stack header actions beside or below their group as space permits. Backups and secret actions retain their labels and current permissions.

## Implementation acceptance

1. The affected titles and explanations appear once per owning section with one effective group inset. Ordinary controls stay in reach on desktop and phone.
2. Deep settings links, tab selection, and the current data and save actions work after removing wrappers. The browser check changes and reloads a theme setting.

## Verification

```bash
pnpm --dir apps install --frozen-lockfile
pnpm --dir apps --filter @kandev/web exec vitest run components/settings/general-settings.test.tsx components/settings/secrets-settings.test.ts components/settings/settings-target-surfaces.test.tsx components/settings/system/system-route-copy.test.ts
pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/settings/settings-composition.spec.ts tests/settings/settings-discovery.spec.ts
pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/settings/mobile-settings-composition.spec.ts tests/system/mobile-settings-header-tabs.spec.ts
```

## Results

- Native settings unit suites, including `components/settings/system/system-route-copy.test.ts`, lint, and typecheck passed.
- `tests/settings/settings-composition.spec.ts`, `tests/settings/settings-discovery.spec.ts`, `tests/settings/mobile-settings-composition.spec.ts`, and `tests/system/mobile-settings-header-tabs.spec.ts` passed.
- The full web unit suite passed except for the stale Data & Logs duplicate-heading assertions; those assertions were updated and the file now passes.
