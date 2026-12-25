---
created: 2026-12-21
status: implemented
requirements:
  - REQ-PLUGINS-PDF-VIEWER-001
  - REQ-PLUGINS-PDF-VIEWER-002
system_design:
  - ../../specs/plugins/system-design/pdf-viewer.md
legacy_specs: []
---

# Implementation plan for the PDF viewer

## Overview

Deliver a read-only PDF viewer in the dedicated `kdlbs/kandev-plugin-pdf`
repository. Prove that the worker can render and release a document first.
Build the reader on that result and verify the installed archive in Kandev.

## Scope

The [requirements](../../specs/plugins/requirements/pdf-viewer.md) and
[design](../../specs/plugins/system-design/pdf-viewer.md) cover local display,
navigation, zoom, selection and search in file panels and rich chat previews.
Keep editing, OCR, password entry, Ask agent, new host APIs and changes to
the existing STL fixture outside this package.

## Decisions

The user accepted the read-only first release. Use the existing viewer
contract for both entry points. Treat protected documents as unsupported
in this release. Keep search in memory and use native copy. These are design
choices. Apply the requested 4 GB systemd limit to heavy local commands.
On 2026-12-25 the owner authorized publication of the plugin repository
and pull requests for review. Keep both pull requests open. Defer merge,
release and catalog submission. Disable swap for heavy local commands.

## Technical approach

Start from the [template](https://github.com/kdlbs/kandev-plugin-template).
The target repository was unavailable at planning time. Recheck it first.
Use its task worktree if it exists. Otherwise prepare a separate local sibling
from the template. Keep production files out of this host repository.
Read the plugin's own instructions. Preserve template package verification,
audits and release checks. Record template revision and dependency pins.

Follow the [STL implementation](https://github.com/kdlbs/kandev-plugin-stl)
for manifest identity, worker delivery and package testing. Use the template
file viewer recipe for cancellation cases. Keep server code passive. A single
`pdf` registration consumes `readBytes`. No shared services or database changes.

Use one reader state for both layouts. Follow `MobileFileViewerPanel` for direct
navigation and the phone workbench's full-height content area. A bottom bar
keeps frequent actions available without covering the document. The plugin
fills its parent and confines pan and scroll to the pages. Reserve safe-area
space and keep Find above the keyboard. Use the compact layout in narrow cards.
A wider desktop panel shows fit and zoom actions directly.

## ASCII UI preview

### UI-01 Reading a report

Desktop file tab or wide chat card. The toolbar stays above the pages.

```text
[<] [ 3 ] / 12 [>]   [-] 120% [+] [Fit width] [Fit page]   [Find]
------------------------------------------------------------------
                 |  3   Stress analysis        |
                 |  Maximum load ...           |
                 +-----------------------------+
                 |  4   Test results           |
```

Phone Files opens the selected document directly. Narrow chat keeps its
own frame. The compact bar stays below the pages. Zoom replaces that bar.

```text
|  3   Stress analysis       |
|  Maximum load ...          |
+----------------------------+
|  4   Test results          |
------------------------------
[<] [3] / 12 [>] [Zoom] [Find]

[-] 120% [+] [Width] [Page] [x]
```

Required for AC-PLUGINS-PDF-VIEWER-001.1 and AC-PLUGINS-PDF-VIEWER-002.1,
002.2 and 002.5. Verify in `read-report` and `controls`. Only the pages
scroll. Keep the primary page actions and both fit modes within reach.
Disable Previous on page one and Next on the last page. For an invalid
jump show the valid range beside the field and preserve position.

### UI-02 Find in a document

Find opens a row on desktop and replaces the compact bar on phones.
Allow the status to occupy its own line at narrow widths.

```text
Desktop   [load____________]  2 of 5   [Previous] [Next] [Close]

Phone     [load______] [<] [>] [x]
          2 of 5

Status    Searching... | No matches | No searchable text
          Search incomplete
```

Required for AC-PLUGINS-PDF-VIEWER-002.3 through 002.5. Check `find-text`
and `controls`. Highlight the active result in the document. Disable result
navigation when there are no matches. Close restores focus to Find.

### UI-03 Opening and recovery

File or chat, all widths. Keep the host frame and its exit available.
Show one applicable message in the document area.

```text
Opening PDF...
This PDF is damaged.
This PDF requires a password.
The PDF viewer is unavailable. Reopen the file to retry.
The PDF took too long to open. Reopen the file to retry.
This PDF exceeds the preview limit.
```

Required for AC-PLUGINS-PDF-VIEWER-001.1 through 001.4. Check `read-report`
and `recover`. The host supplies consent, busy and denial states.
Spacing, sample data, icons and wording are illustrative. Localize the
controls and messages. Give each icon an accessible name.

## Tests

Use these test names in the plugin. All AC suffixes use `AC-PLUGINS-PDF-VIEWER-`.

| Criteria | Test file and case | Observable proof |
| --- | --- | --- |
| 001.1, 001.2 | `tests/document.test.js` / local document | First-page pixels, original buffer intact, no document requests |
| 001.3 | `tests/document.test.js` / bounded failures | Typed outcomes, deadline and allocation ledger |
| 001.4 | `tests/document.test.js` / dispose during rendering | Late completion ignored, all jobs released |
| 002.1, 002.2 | `tests/reader.test.js` / page and zoom anchor | Mixed page dimensions, invalid jumps and limits |
| 002.3, 002.4 | `tests/search.test.js` / text ranges | Split runs, wrapping, stale query, partial and empty results |
| 002.5 | `tests/reader.test.js` / translated controls | Catalog parity and label resolution |

## E2E tests

The plugin's `scripts/test-host.mjs` generates temporary `pdf.spec.ts`
and `mobile-pdf.spec.ts` from `e2e/pdf-viewer.mjs` in a unique host E2E
directory. Use the managed `chromium` and `mobile-chrome` projects sequentially.
Reuse the host test fixture and installation steps. The existing
`fileViewerFlow` hardcodes STL paths and reserves PDF for discovery.
Keep the PDF cases independent. Remove temporary specs in a finally block.

- `read-report` covers 001.1, 001.2, 002.1 and 002.2.
- `recover` covers 001.1 through 001.4.
- `find-text` covers 001.4, 002.3 and 002.4.
- `controls` covers 002.1, 002.2 and 002.5.

## Work orders

- [x] [Task 01: Bound local PDF rendering](task-01-render.md)
- [x] [Task 02: Deliver the installed reader](task-02-reader.md)

## Verification results

The [PDF viewer](https://github.com/kdlbs/kandev-plugin-pdf) candidate is
`3f7bd7bbd90c11cc09ae8d10b3232d0b82f7b15c` on host `53e9dccbfb`.
The plugin uses SDK 0.4.0, manifest API 2 and PDF.js 6.5.438. It requires
Kandev 0.103.0. No production host files changed.

Publication checks used systemd with `MemoryMax=4G` and `MemorySwapMax=0`.
The default web build exceeded that limit. The final browser tests used a fresh build of the same
host sources with minification and compressed-size reporting disabled. Both
managed browser projects passed against the installed Linux x64 package.
The phone, tablet, two-touch pinch and reduced keyboard viewport were emulated.
The light and dark captures show the same page content. The narrowest tablet
chat card wraps its 44 px controls onto three rows. Files gives more reading space.

The renderer, navigation, localization, search, dependency, packaging and
minimum-host checks passed. The Linux x64 package has SHA-256
`daa270801b842f2673e5d8f35963109e18e5c681a317d06cdcebe84b50cca8d4`.
The five-platform package has SHA-256
`e13de2573652f14491d13a2b50a60a32086c082bc4b56e5394f5294a90876df7`.
Only Linux x64 was run. The browser memory budget accounts for estimated
allocations. It does not impose a hard limit on process memory.

One host limitation remains. On an earlier web build, a direct disable API
request left an open preview visible. The supported Settings flow passed twice
on each final browser project. Revoking file access also closed the preview.
The plugin has no API to invalidate a browser session from another client.

Keep the local proof in `.tmp/pdf-viewer/`. Check both input lists with
`sha256sum -c` from the plugin root before reuse. The repository includes
the tests and build files. Owner review, merge and release remain pending.

### Completion checks

The documentation correction repeated Task 02 with the same host sources
and the committed plugin. The commands built the web app, backend and
fixtures inside the 4 GiB scope with swap disabled. Both managed browser
projects passed with the new host archive. The archived results retain
the earlier package digests.

| Command or check | Result |
| --- | --- |
| `python3 scripts/list-docs.py validate` | Passed catalog validation. |
| `python3 scripts/lint-spec-files.test.py` | All 36 tests passed. |
| `python3 scripts/lint-spec-files.py --all` | All specifications passed. |
| `python3 scripts/list-docs.py specs --system plugins --format paths` | Found the PDF requirements and system design. |
| `git diff --check -- docs/plans/pdf-viewer` | No whitespace errors. |
| `git diff --check origin/main -- docs/specs docs/decisions docs/plans/pdf-viewer` | No whitespace errors across the proposed changes. |
| `git status --short -- docs/plans/pdf-viewer` | Only the plan and Task 02 changed for the correction. No untracked orders. |
| `validateCoverage` from `.github/scripts/pr-docs.cjs` | The five documentation paths were exempt. Adding a file viewer path in memory returned covered with both orders. |
| Requirement and design cross-check | Both orders reference existing requirements and the plan's design. All nine criteria and relative file links resolved. |
| `python3 scripts/plan.py handoff docs/plans/pdf-viewer --phase implement --base origin/main --check-format --summary` | Returned `action=complete`. |

## Risks

- The template's SDK baseline alone does not establish viewer support.
  Verify the feature against the target host and SDK before public release.
- Large images can exhaust memory even in small PDFs. Measure the library's
  image and canvas allocations before accepting the resource limits.
- A late worker result could replace a new page or expose old text. Hold
  the first job open while switching files to test this failure.
