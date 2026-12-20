---
id: "01-open-large-source-files"
title: "Open large source files in an eligible viewer"
specification_version: 1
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

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/hooks/use-file-rename-promotion.test.tsx",
    "apps/web/components/task/tablet-file-admission.test.tsx",
    "apps/web/lib/plugins/host.ts",
    "apps/web/lib/plugins/file-viewer-selection.ts",
    "apps/web/lib/plugins/file-viewer-selection.test.ts",
    "apps/web/components/task/file-browser-actions.ts",
    "apps/web/components/task/file-browser-actions.test.ts",
    "apps/web/components/task/task-center-panel-restoration.ts",
    "apps/web/components/task/task-center-panel-restoration.test.ts",
    "apps/web/hooks/file-editor-state.ts",
    "apps/web/hooks/use-file-editors.ts",
    "apps/web/hooks/use-file-editors.open-action.test.tsx",
    "apps/web/hooks/use-task-center-file-open.ts",
    "apps/web/e2e/tests/plugins/file-viewer-flow.ts",
    "apps/backend/cmd/plugin-fixture/fixture-package/manifest.yaml",
    "docs/public/plugins.md"
  ],
  "scenarios": [
    {
      "owner": "01-open-large-source-files",
      "id": "restore",
      "ac": [
        "AC-PLUGINS-CSV-VIEWER-001.1",
        "AC-PLUGINS-CSV-VIEWER-001.5",
        "AC-PLUGINS-CSV-VIEWER-001.6"
      ],
      "surfaces": [],
      "setup": "Start with a saved CSV and a delayed viewer. Keep an older read pending during a session switch.",
      "action": "Fail the text read before plugin startup completes. Return to the first session and edit the new buffer. Finish the older read.",
      "expected": "Restore the matching preview. Preserve newer edits after either success or failure. Do not start a preview for a cancelled open.",
      "check": "Run the focused web tests and the desktop and phone file viewer tests."
    }
  ]
}
```

## Verification

Run both checks from the repository root.

```sh
(cd apps && pnpm --filter @kandev/web test hooks/use-file-rename-promotion.test.tsx lib/plugins/file-viewer-selection.test.ts components/task/file-browser-actions.test.ts components/task/task-center-panel-restoration.test.ts hooks/use-file-editors.open-action.test.tsx components/task/tablet-file-admission.test.tsx)
node scripts/validate-public-docs.mjs
```

Extend existing suites for successful CSV text reads, eligible fallback,
missing viewers, restored tabs, and cancelled opens. Task 02 runs the installed
archive with a CSV above 10 MiB in desktop and mobile Chromium. It verifies
that both use the fallback and can jump to a later page.

## Risk

The host fallback must preserve the identity of the selected session and
repository. A failed text read does not grant permission to read preview bytes.

## Initial verification

The CSV fallback regression failed before the host change. The four targeted
suites passed after the change, with 28 passing tests. The public documentation
validator passed.

## Results

```json
[
  {
    "id": "restore",
    "attempt": 1,
    "revision": "b59314c23997e4f3a07c7f46ce9ffb3084d19f4e",
    "digest": "47a36c172cc94ebd2ba25be609ef70f4191a5a4943a06dbd1f78defeddbae449",
    "observed": "The delayed viewer and three obsolete read cases failed before the fix. All 113 web tests passed after it. The restored preview waits for its viewer. Old reads preserve new edits, including a reopened file in the same session. Renaming a file cancels the pending open without an error message.",
    "evidence": [
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/red.txt",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/web2.txt",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/lint2.txt",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/legacy2.txt",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/docs.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/red.txt": "e51415dfb138eb71101f49be99f92a9e1a10eabb840b3bcda0a975fafdf9e9db",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/web2.txt": "a248ec1fbed516d37220704d0c4c9ee0284fe8f9ca241df3cc33734675390c49",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/lint2.txt": "382f3e6cee770e8dd99f2681ec7a89dacc2933d5ae61b6d84ccba915cfa457a2",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/legacy2.txt": "7c72cb0631cd3d1cfd343203c02a4562b02dec149bcd26aedd0a4e9f8f5f38b3",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/docs.txt": "4a51a570c5af548da1718480f230f5eb034b0e80b1eaacf90fae754477a745e8"
    },
    "verdict": "pass"
  },
  {
    "id": "restore",
    "attempt": 2,
    "revision": "891ea85295710dd0baa68b8e58bb420762d4c131",
    "digest": "b34b06429f89a2a777b70bf12518d42b6a29939578ef095f163c6e8d8ccac1c1",
    "observed": "The rename test expected an obsolete read to write after unmount. It now checks that the original placeholder remains unchanged. A current read survives a metadata update to the same editor. All 121 web tests passed after it. The restored preview waits for its viewer. Old reads preserve new edits, including a reopened file in the same session. Renaming a file cancels the pending open without an error message.",
    "evidence": [
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/rename-red.txt",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/rename-red2.txt",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/web3.txt",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/lint3.txt",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/legacy3.txt",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/docs.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/rename-red.txt": "729b9145ddaf23b1f26405b2b788fc73dc99df8145149f1150b8fc42634c7b96",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/rename-red2.txt": "3afcc821ef185de66766e07be6fa746f1eaa778a17249fa040998bdc7cebacf9",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/web3.txt": "70ad71a9190dad897bb5adf4925a5b715be76f1ca04da63668a47dd5f4d36cb8",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/lint3.txt": "382f3e6cee770e8dd99f2681ec7a89dacc2933d5ae61b6d84ccba915cfa457a2",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/legacy3.txt": "9a0fc6224878eb23ff887d413621a94024a249c67be887199c611d58f796da6d",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/docs.txt": "4a51a570c5af548da1718480f230f5eb034b0e80b1eaacf90fae754477a745e8"
    },
    "verdict": "pass",
    "resolution": "Verified the editor instance and clean placeholder before publishing a read. Repeated the affected host and installed viewer tests."
  }
]
```
