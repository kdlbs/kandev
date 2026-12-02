---
id: "03-settings-card"
title: "Settings card"
status: done
wave: 3
depends_on:
  - "01-shared-policy-and-cleanup-snapshots"
  - "02-message-metadata-target"
plan: "plan.md"
requirements:
  - REQ-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-004
acceptance_criteria:
  - AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-004.1
  - AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-004.2
  - AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-004.3
  - AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-004.4
system_design:
  - ../../specs/system-page/system-design/archived-data-retention.md
---

# Task 03: Settings card

## Summary

Add the History retention card to Data & Logs with one switch and window per
target, and move the retention status lifecycle into a hook shared with history
compaction.

## In scope

- `components/settings/system/archived-data-retention-*.tsx` and
  `retention-shared.tsx` (skip reasons and dates shared with history compaction).
- `hooks/domains/system/use-retention-policy.ts` (generic lifecycle),
  `use-tool-payload-retention.ts` (now a wrapper), `use-archived-data-retention*.ts`,
  and `backup-preparation-correlation.ts` (accepts any retention status).
- Types, API client, settings discovery entry, locale entries in every catalog.
- The revision-fenced endpoint that cancels backup preparation while preserving
  saved target switches.
- `docs/public/operations.md` History retention section.

## Out of scope

Retention scanning, reduction, and storage behavior.

## Verification

```sh
(cd apps/web && pnpm run typecheck)
(cd apps/web && npx vitest run hooks/domains/system components/settings/system/system-route-copy.test.ts components/settings/system/tool-payload-retention-card.test.tsx)
(cd apps/web && node scripts/check-i18n-keys.mjs)
python3 scripts/lint-spec-files.py --all
```
