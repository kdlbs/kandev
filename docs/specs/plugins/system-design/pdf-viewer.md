---
status: current
system: plugins
requirements:
  - REQ-PLUGINS-PDF-VIEWER-001
  - REQ-PLUGINS-PDF-VIEWER-002
---

# PDF viewer system design

## Purpose and boundaries

The official `kandev-plugin-pdf` package owns PDF interpretation and presentation.
The [host](file-viewers.md) owns provider selection, the external-file prompt,
one active preview reservation per browser page and cancellation. The plugin
uses the [native viewer contract](../../../public/plugins-authoring.md#file-viewer-plugins).
No host model, event, file service or SDK change is required.

## Requirement mapping

| Requirement | Design sections |
| --- | --- |
| REQ-PLUGINS-PDF-VIEWER-001 | [Package](#package), [Preview lifetime](#preview-lifetime), [Resource limits and failure](#resource-limits-and-failure) |
| REQ-PLUGINS-PDF-VIEWER-002 | [Reader](#reader), [Text and search](#text-and-search) |

## Package

Use the [official template](https://github.com/kdlbs/kandev-plugin-template)
in a dedicated repository. Keep the supervised Go executable with
`pluginsdk.UnimplementedPlugin`, manifest API 2 and empty capabilities.
Remove sample webhooks and actions. Declare `ui.file_viewers` with local ID
`pdf`, title `PDF viewer` and extensions `[pdf]`. Register that ID once per
initialization with `registry.registerFileViewer({ id, Component })`.
Guard unsupported hosts before registration. Keep the template SDK check.
Verify the actual SDK and compatible host release before publishing.

Bundle a pinned `pdfjs-dist` library and matching module worker. Stage the worker
and required maps, fonts, decoder resources, styles and notices under package
paths. Resolve assets against the installed plugin's static UI route. Verify
the package loader serves every necessary path and MIME type. Supply a real
worker explicitly. Fail closed if it cannot start. Use the
[PDF.js display API](https://mozilla.github.io/pdf.js/api/draft/api.js.html)
with byte data. Render canvas and text only. Omit scripting, interactive
annotations, XFA, embedded files, external actions and document-supplied URLs.
No third-party asset requests or document uploads. Native plugins run as
trusted code. A worker separates parsing from user input and provides no
security isolation.

## Preview lifetime

Both `PluginFilePreview` and its rich chat mount supply the same
`FileViewerProps`. Read once per mounted `file.generation` with
`readBytes(signal)`. Check length against `file.sizeBytes` before allocating.
A host render can recreate the callback without changing the generation.
Avoid restarting on that identity change. Pass a private byte copy to
`getDocument` so worker transfer cannot detach the host buffer on remount.
Keep the loading task, worker, render jobs and search state local to the mount.

Invalidate the generation before aborting reads. Cancel renders, disconnect
observers, release text layers and canvases, destroy the loading task and
terminate the worker, including on partial startup. Make cleanup repeatable.
Check generation and job identity after each asynchronous operation. Discard
stale completions before any DOM or state update. Do not retain bytes, page
positions, queries, extracted text or highlights in host or plugin storage.

## Resource limits and failure

Inherit the 64 MiB source ceiling and 30 second transfer deadline. Apply a
10 second deadline to document parsing and each subsequent page job. Run
one page job at a time. Give visible pages priority over background search.
Keep page geometry in lightweight placeholders. Bound the number of placeholders
before creating them. Estimate unvisited heights from page one and correct the
scroll anchor as actual dimensions arrive. Render only intersecting pages
and at most one adjacent page on each side.

Stay within the host's 256 MiB accounted budget. Reserve both source buffers,
parser workspace, decoded images, page metadata, text, search ranges, RGBA
canvas pixels and estimated graphics copies before use. Validate finite
dimensions and pixel products including device scale. Limit image decoding
and canvas dimensions using the pinned library's supported controls. Evict
distant pages before allocation. Reject excess work explicitly. Avoid silent
image omission. Measure the library's allocations with image-heavy and long
fixtures before accepting these bounds. Engine and driver overhead remain
outside the estimate. A deadline alone cannot bound memory.

Map invalid content, password requirements, worker failure, timeouts and
resource exhaustion to localized, actionable status messages. Give a clear
close and reopen instruction for transient failures. Keep host recovery
controls intact. Retain only bounded diagnostic codes. Suppress raw parser
messages, paths and content. Do not retry automatically.

## Reader

Use host React, UI controls and theme tokens. Register all supported locale
catalogs with `registry.registerTranslations`. Read labels and status messages
with `host.i18n.useTranslation()`. Use named button groups, labelled fields,
visible focus and a live status region. Keep disabled states visible and
remove nonessential movement. Let the host own Back and file actions.

Maintain one 1-based page index, zoom mode and anchor for all layouts.
The most visible page is current. Prefer the earlier page on ties.
A valid jump moves to the page start. Apply fit modes to the current page
on container resize. Use the same viewport transform for canvas, selectable
text and highlights. Preserve the anchor during zoom. Scope pinch to the
page area. Keep one-finger scrolling and native text selection available.

Use `host.useResponsiveBreakpoint()` and measured container width. Place
desktop controls above the document. Use the existing full-height
`MobileFileViewerPanel` for sustained reading. Keep a compact page bar below
the document on phones and in narrow chat cards. Replace the bar in place
for Find or Zoom. Reserve room for the keyboard and safe area. Reuse the
same document state. Escape or Close returns focus. Preserve the height
of the host chat card. Only the document scrolls inside the preview.
Contain pan and overscroll. Leave chat scrolling available outside the page.

Use 28px desktop controls. Below 768px center 36px button faces in 44px
targets. Coarse pointers also require 44px targets. Keep touch fields at
least 16px in font size. Use visible controls for every gesture.

## Text and search

Use the PDF.js text layer and native selection for copy. Search one page
at a time in extraction order. Match case-folded literal text across adjacent
text runs on the same page. Map normalized offsets back to source ranges.
Keep only bounded match locations. Recreate highlights when a page remounts.
Reveal the active range and distinguish it by shape as well as color.

Cancel obsolete queries using a query revision within the preview generation.
Show progress until all pages finish. Distinguish zero hits from zero
extractable text. If extraction fails or exceeds its budget, state that search
is incomplete and keep rendered pages usable. Never present a partial total
as final. Clear ranges on dismissal. Do not intercept global browser shortcuts.

## Related decisions

- [Contribution lifetime](../../../decisions/2026-08-04-plugin-contribution-lifecycle-authority.md)
- [Localization](../../../decisions/2026-08-12-plugin-localization-contract.md)
- [SDK compatibility](../../../decisions/2026-10-09-published-plugin-sdk.md)
