---
created: 2026-12-09
status: implemented
requirements:
  - REQ-PLUGINS-CSV-VIEWER-001
system_design:
  - ../../specs/plugins/system-design/csv-file-viewer.md
legacy_specs: []
---

# Implementation plan for the CSV file viewer

## Overview

Deliver an installable development package that adds a CSV table to Kandev's
existing file viewer menu. The [requirements](../../specs/plugins/requirements/csv-file-viewer.md)
and [system design](../../specs/plugins/system-design/csv-file-viewer.md)
define the first version.

## Delivery order

- [x] [Task 01 – Open large source files in an eligible viewer](task-01-open-large-source-files.md)
- [x] [Task 02 – Build and verify the CSV viewer package](task-02-build-csv-viewer.md)

First enable the host fallback for files above the editor limit. Then build
the paginated viewer in the dedicated plugin repository. Verify the installed
package with the updated host in disposable desktop and phone browser sessions.

## Repository and scope

The [CSV viewer repository](https://github.com/kdlbs/kandev-plugin-csv-viewer)
uses template revision `972ead935dd97b2150844eea28a83cd0e19f7ae0`.
The plugin ID is `kandev-plugin-csv-viewer`. Marketplace submission is
outside the scope of this plan.

The plugin repository owns the implementation, README, repeatable package
checks, and smoke test. Use Kandev source revision
`4eb25bceff1b278c8dfe5a728c7b1b8778bdaa1f` for the development packaging
and smoke test, with the Task 01 change applied. The host change covers file
opening and restoration after a failed editor read. Use the existing
permissions. Keep chat CSV cards on their current text path.

## ASCII UI preview

### UI-01 CSV table

Open a CSV in Files and select **Open with → CSV viewer**. The host owns the
filename and **Open as text** action. Example values and spacing are illustrative.

```text
Desktop file panel
+-----------------------------------------------------+
| orders.csv                             Open as text |
| [x] First row is header                             |
| Item         | Quantity | Unit price               |
| Paper clips  |       24 |       1.50               |
| Binder       |        2 |       3.25               |
|                                                     |
| Rows 1-25 of 82   Page [1] of 4 [Go] [Previous][Next]|
+-----------------------------------------------------+

Phone file panel
+----------------------------+
| < Files    orders.csv      |
| [Open as text]             |
| [x] First row is header    |
| Item         | Quantity    | ...
| Paper clips  |       24    |
| Binder       |        2    |
| Rows 1-25 of 82            |
| Page [1] of 4  [Go]        |
| [Previous]          [Next] |
+----------------------------+
```

The table scrolls within the file panel. On a phone, swipe across the table to
see columns past the edge. The setting and page controls stay outside the scroll
area. The phone stacks the row range above the controls. Both layouts keep the
same row data, labels, and actions.

### UI-02 Preview status

The status replaces the table body. The host header and **Open as text** stay
available. The empty and error states use the same structure on both sizes.

```text
| orders.csv              [Open as text] |
| A record exceeds the 64 KiB limit.    |
```

Loading, empty, header-only, invalid CSV, invalid UTF-8, and limit states have
separate messages. A header-only file leaves the header setting available.

### UI-03 Large CSV fallback

Open a CSV above 10 MiB in Files. When the editor read fails, the host loads
the eligible viewer through its preview path. The file panel remains the
scroll boundary on desktop and phone. The existing permission prompt appears
if Kandev requires consent.

```text
| large.csv                           Open as text |
| Loading CSV preview                              |
| On success, the panel shows the UI-01 CSV table  |
```

## Verification and release gate

The work order lists the exact build and smoke commands. Verify the archive
inventory and checksums, then prove selection, keyboard and touch access, and
recovery from an invalid file. Use the installed package in desktop and mobile
Chromium. Record the build and smoke results in the work order.

The development archive uses the published Go and npm SDKs at version 0.4.0.
The public release requires a smoke test on the first compatible release
that includes the host fallback.
