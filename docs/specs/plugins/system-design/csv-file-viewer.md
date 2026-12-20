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
| AC-PLUGINS-CSV-VIEWER-001.7 | Parsing, preview lifecycle |
| AC-PLUGINS-CSV-VIEWER-001.8 | Presentation, parsing |
| AC-PLUGINS-CSV-VIEWER-001.9 | Parsing, preview lifecycle |

## Registration and compatibility

Declare ID `csv`, extension `csv` and `read_mode: range` in `ui.file_viewers`.
Match that ID and mode in `registry.registerFileViewer`. Follow the
[host range contract](file-viewers.md#on-demand-ranges). Use manifest API v2 with empty capabilities.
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

The original whole-file plugin uses SDK 0.4.0. Its host floor does not
establish range support. Build development packages with the updated host
packager. Before release, pin a published frontend SDK with the range contract
and verify the actual minimum host release. Preserve the release guard until
then. Do not retry with a whole-file read when range support is missing.

## Parsing

The worker requests byte ranges through the mounted component. Start with
up to 64 KiB. Stop at 25 complete data records plus the optional header or
the end of the file. Keep unused bytes from that window for the next page.
Do not start a background scan. For a distant jump, use windows of at most
256 KiB and stop once the requested page is complete. A first jump may
read every record up to that page. Do not guess positions from line lengths.

Carry a partial record across windows, including a possible CR or opening
half of an escaped quote. Handle UTF-8 characters split across reads by
decoding complete fields with fatal validation. Validate skipped records too.
Strip a byte order mark only at byte zero. Keep the existing quoting, LF,
CRLF, blank record and terminal line break rules. Reject more than 100
columns or 64 KiB per logical record, including the header, excluding its
line terminator. Bound the partial record before appending. Report bad
records when the scan reaches them. Unrequested suffixes do not delay
valid pages. Never publish part of a failed page.

Index logical records independently of header mode. Keep the first record,
the furthest contiguous record boundary, and sparse pairs of record number
and byte offset. Save a boundary after at least 64 KiB of new records since
the last checkpoint. Two 32-bit integers per checkpoint fit in 132 KiB
even at 1 GiB. Never append duplicates on backward scans. Resume at the
nearest preceding boundary, including the current page boundaries for
sequential moves. Preserve progress on backtracking. The worker keeps one
read window, bounded parser state, headers and the requested page. Discard
skipped cells. Do not retain decoded pages for history.

## Presentation

Keep the semantic table, header toggle, Previous, Next and page number
field with Go. Show the visible row range without totals until the scan
reaches the exact file size. A terminator at the end adds no record.
Enable Next only when data remains. Once known, retain the exact record
count, show row and page totals and disable Next on the final page.
Recompute page boundaries and totals when the user changes header mode.
Reset to page one. Generate numbered names for blank headers or new columns.
Use the widest record seen so far and pad short rows with blank cells.

Accept positive integer jumps before totals are known. Bound the input using
safe arithmetic and the file size. An out-of-range jump at EOF updates totals
and reports an inline error without replacing the displayed page. Announce
long jumps politely, retain the last complete page and leave close and back
available. Avoid repeated submissions during a jump. Restore focus without
moving it into the table. Use localized strings and existing host controls.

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

Bind one worker to `file.generation`. Bridge requests through the supplied
`readRange` callback. Transfer the returned window to the worker. Check
generation and request ID on both sides, including before starting another
read. Serialize reads and ignore stale results. Apply the 10-second worker
watchdog to parsing work, excluding host I/O. Use the host deadline for
each transfer. On close or replacement abort the pending read, terminate
the worker and clear the table, index and references. No independent file
requests, network connections or persistent cache are needed.

Display distinct errors for malformed CSV, invalid encoding and record
limits. On access, transfer or revision failure defer to host recovery.
A retry begins with a fresh generation and no saved index. Never retry
automatically or mix revisions. Diagnostics contain codes and limits only.
