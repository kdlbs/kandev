---
status: current
system: plugins
requirements:
  - REQ-PLUGINS-CSV-VIEWER-001
---

# CSV file viewer system design

## Boundary

The [requirements](../requirements/csv-file-viewer.md) define the plugin's
behavior. The [file viewer design](file-viewers.md) owns the shared contract.
The [plugin repository](https://github.com/kdlbs/kandev-plugin-csv-viewer) uses the ID
`kandev-plugin-csv-viewer`. The plugin provides one native UI contribution
and the minimal managed Go executable.

| Acceptance criterion | Design |
| --- | --- |
| AC-PLUGINS-CSV-VIEWER-001.1 | Registration and compatibility |
| AC-PLUGINS-CSV-VIEWER-001.2 | Parsing |
| AC-PLUGINS-CSV-VIEWER-001.3 | Presentation |
| AC-PLUGINS-CSV-VIEWER-001.4 | Parsing and presentation |
| AC-PLUGINS-CSV-VIEWER-001.5 | Preview lifecycle |
| AC-PLUGINS-CSV-VIEWER-001.6 | Registration and compatibility, parsing |

## Registration and compatibility

Declare `ui.file_viewers` with ID `csv` and extension `csv`. Match that ID in
`registry.registerFileViewer`. Use manifest API v2 with empty capabilities.
Use `host.React`, host controls, theme tokens, and scoped plugin translations.
The executable uses `pluginsdk.UnimplementedPlugin` for operations beyond
its startup and health duties.

`file-viewer-selection.ts` treats CSV as a source extension.
`FileViewerOptions` already exposes eligible viewers from the text editor.
The host owns selection and preserves unsaved edits when the user returns to
text. Rich output follows the existing source-extension rule for CSV.

The editor transport rejects files above 10 MiB. Add a shared fallback
predicate in `file-viewer-selection.ts`. After a failed text read, open the
existing metadata-only preview state if an eligible viewer matches. Keep
existing discovery fallbacks, current-operation checks, and error handling
for files without an eligible viewer. Apply the predicate to file open and
restoration paths. The preview path rechecks eligibility and applies the
existing permission policy. Keep the text transport and chat card rules.

Kandev 0.103.0 introduced viewer registration. The public Go and npm SDKs
are pinned to version 0.4.0. Both declare 0.103.0 as their host floor.
Verify registration against the pinned host source and installed archive.
Before a public release, verify the installed archive on the first supported
Kandev release that includes the large-file fallback.

## Parsing

Use the host's 64 MiB source limit. Validate UTF-8 in chunks with a fatal
decoder and allow an initial byte order mark. Scan bytes using strict CSV
record boundaries. Quoted newlines stay inside a record. One terminal line
break does not add a record. Interior blank records remain visible.

The worker retains the source bytes and a byte offset for every 25th logical
record. Use 32-bit offsets in fixed-size chunks. The worst case is about
10.3 MiB of index entries for a 64 MiB file with one byte per record.
Record the total row count and maximum column count during the scan.
Decode the first record for headers. Decode only the requested page's cells.
Start at the preceding indexed offset when header mode shifts the page by
one record. Use the same CSV rules for indexing and extraction.

Reject records longer than 64 KiB or wider than 100 columns during indexing.
These limits also apply to the header. Each page contains at most 25 rows
and 2,500 cells, with at most 1.6 MiB of source record data. Keep arrays sized
to the fields present. Render missing cells as blank. Do not retain decoded
rows from other pages. Report a limit or parse error before displaying a table.

## Presentation

Use a semantic table with column headers, 25 data rows per page, and Previous
and Next controls. Add a page number field and a Go button for direct access.
Validate the requested page against the displayed page count. Generate numbered names for blank headers or columns beyond
the header record. Preserve duplicate names and column order. Show the visible
row range and total row count. The first-row setting resets pagination and
applies only to the current preview.

Follow the full-height `MobileFileViewerPanel` for phone navigation and the
workbench file tab for desktop. Keep the table in the current file surface.
The host owns viewport height and safe-area clearance. The table owns scrolling
inside that space. Allow horizontal scrolling inside the table on both sizes
to preserve column alignment. Keep page controls outside the scroll area.
On phones, stack the header setting above the table and place page controls
below it. Wrap the page number field and Go button to a separate line when
needed. Use touch targets of at least 44 px. Check a narrow fine-pointer
viewport as well as a touch device.

Use a sticky header and theme separators to distinguish rows and columns.
Wrap long and multiline cells. Give the scroll area a visible keyboard focus
indicator. Use the host's control density and avoid decorative motion. Use
`overscroll-behavior: contain` in the table region. Announce loading and page
changes politely. Provide distinct empty, header-only, invalid CSV, encoding,
limit, and generic preview failure states. Keep the host's Open as text action
available.

## Preview lifecycle

Use only the host-provided `FileViewerProps.readBytes(signal)`. Check
`file.sizeBytes` before the plugin calls that API and check the returned length
before parsing. The host can admit and buffer bytes before mounting the
component. The worker keeps one source buffer for the preview.

Transfer the buffer to a bundled worker. Allow up to 10 seconds for an index
or page request. Stop the worker on timeout, close, generation change, or
unmount. Use an `AbortController` to cancel the read. Ignore responses from
old generations and superseded page requests. Retain one decoded page and
its navigation state in the component. Render cells as text nodes. The
plugin makes no separate file, network, or storage requests. Its diagnostics
contain error codes and limits only.
