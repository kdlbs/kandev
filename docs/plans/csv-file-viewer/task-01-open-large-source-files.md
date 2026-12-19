---
id: "01-open-large-source-files"
title: "Open large source files in an eligible viewer"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-PLUGINS-CSV-VIEWER-001
acceptance_criteria:
  - AC-PLUGINS-CSV-VIEWER-001.1
  - AC-PLUGINS-CSV-VIEWER-001.5
  - AC-PLUGINS-CSV-VIEWER-001.6
system_design:
  - ../../specs/plugins/system-design/csv-file-viewer.md
---

# Open large source files in an eligible viewer

## Summary

Open the existing plugin preview when a text read fails and an eligible viewer
matches. The host can then preview CSV files above the editor's 10 MiB limit.

## Scope

Add a shared fallback predicate in `apps/web/lib/plugins/file-viewer-selection.ts`.
Use it at the text-read fallback in these files:

- `apps/web/components/task/file-browser-actions.ts`
- `apps/web/components/task/task-center-panel-restoration.ts`
- `apps/web/hooks/file-editor-state.ts`
- `apps/web/hooks/use-file-editors.ts`
- `apps/web/hooks/use-task-center-file-open.ts`

Reuse the metadata-only preview state. Preserve the current request, session,
rename, and cancellation guards when opening a fallback. Keep discovery for
unsupported formats. Update the file viewer section in `docs/public/plugins.md`
with the large-file fallback. Add CSV to the test plugin's supported extensions
in `apps/backend/cmd/plugin-fixture/fixture-package/manifest.yaml`. Verify
the fallback in `apps/web/e2e/tests/plugins/file-viewer-flow.ts` on desktop
and phone.

## Exclusions

Text byte limits, preview transport, external-file policy, chat cards, and CSV
parsing stay outside this work order.

## Acceptance

1. A successful CSV text read follows the existing editor path even when a
   viewer matches. A failed text read can open the installed viewer.
2. Desktop, phone, and restored file tabs use the same fallback. A missing
   eligible viewer retains the existing error or discovery flow.
3. Preview admission still checks the selected repository and file permissions.
   Cancelled opens do not create a preview tab.

## ASCII UI preview

### UI-03 Large CSV fallback

See [the full preview](plan.md#ui-03-large-csv-fallback). The existing file
surface opens the preview. If permission is required, the existing host
prompt appears in that surface before the CSV table.

```text
| large.csv                         Open as text |
| Existing host preview loads the file           |
```

## Verification

Run the focused tests from `apps/` and the documentation check from repo root.

```sh
pnpm --filter @kandev/web test lib/plugins/file-viewer-selection.test.ts components/task/file-browser-actions.test.ts components/task/task-center-panel-restoration.test.ts hooks/use-file-editors.open-action.test.tsx
node scripts/validate-public-docs.mjs
```

Extend existing suites for successful CSV text reads, eligible fallback,
missing viewers, restored tabs, and cancelled opens. Task 02 runs the installed
archive with a CSV above 10 MiB in desktop and mobile Chromium. It verifies
that both use the fallback and can jump to a later page.

## Risk

The host fallback must preserve the identity of the selected session and
repository. A failed text read does not grant permission to read preview bytes.

## Results

The CSV fallback regression failed before the host change. The four targeted
suites passed after the change, with 28 passing tests. The public documentation
validator passed.
