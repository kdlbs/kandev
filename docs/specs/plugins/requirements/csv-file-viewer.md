---
status: active
system: plugins
created: 2026-12-09
owners:
  - kandev
---

# CSV file viewer requirements

## Overview

The CSV viewer lets users inspect comma-separated values as a read-only table in
Kandev. The [file viewer contract](file-viewers.md) owns selection, file access,
and plugin lifecycle.

## Requirements

### REQ-PLUGINS-CSV-VIEWER-001: Read-only CSV preview

- **AC-PLUGINS-CSV-VIEWER-001.1:** After installation, users shall be able to
  select the CSV viewer from **Open with** for `.csv` files on desktop and
  phone. A fresh open shall use the text editor when the text read succeeds.
- **AC-PLUGINS-CSV-VIEWER-001.2:** The viewer shall show UTF-8 comma-separated
  records in source order. It shall preserve quoted commas, escaped quotes,
  multiline values, empty fields, and literal strings such as `00123`.
  It shall accept LF, CRLF, and an optional UTF-8 byte order mark.
- **AC-PLUGINS-CSV-VIEWER-001.3:** The first record shall supply column headings
  by default. Users shall be able to display it as data with numbered headings.
  Users shall be able to move one page at a time or jump to a page number.
  All cells in an accepted file shall be reachable by keyboard and touch.
- **AC-PLUGINS-CSV-VIEWER-001.4:** Empty files, header-only files, invalid UTF-8,
  malformed quoting, and files over a preview limit shall have clear messages.
  Short records shall show blank cells. Longer records shall retain extra values.
- **AC-PLUGINS-CSV-VIEWER-001.5:** The viewer shall render values as text.
  It shall process content locally and release preview work when closed or replaced.
  File access and recovery actions shall follow the existing host policy.
- **AC-PLUGINS-CSV-VIEWER-001.6:** An eligible installed viewer shall open
  CSV files above the text editor's 10 MiB limit through the host preview path.
  The viewer shall accept files through the host's range limit, subject to
  the format limits. Desktop, phone, and restored tabs shall use the same fallback.
- **AC-PLUGINS-CSV-VIEWER-001.7:** On desktop and phone, users shall see the
  first 25 data rows without waiting for the rest of a large file. When the
  header and first page fit in 64 KiB, opening shall request at most 64 KiB
  of CSV preview content. Idle previews shall fetch no further content.
- **AC-PLUGINS-CSV-VIEWER-001.8:** Users shall be able to jump ahead before
  the row count is known. The viewer shall show the current row range and
  add exact totals only after reaching the end. An unavailable page shall
  leave the user on the last valid displayed page with an explanation.
- **AC-PLUGINS-CSV-VIEWER-001.9:** Values shall survive read boundaries.
  Malformed or oversized records shall stop navigation when encountered,
  without showing an incomplete page. A changed or expired file shall require
  an explicit retry. Closing a view shall stop any pending jump.

## Out of scope

Editing, sorting, filtering, charts, alternate delimiters, and encoding
detection are outside the first version. Chat cards retain their CSV text preview.
