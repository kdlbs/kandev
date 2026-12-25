---
status: active
system: plugins
created: 2026-12-21
owners:
  - kandev
---

# PDF viewer requirements

## Overview

A user can inspect a report or drawing in a file tab or a chat preview without
leaving the task. The plugin system owns this read-only PDF capability.
The [file viewer contract](file-viewers.md) owns selection, file permissions,
limits, discovery and the lifetime of each preview.

The user needs a compatible host and an enabled PDF viewer. A searchable page
has extractable text. A scanned image alone supplies no searchable text.

## Requirements

### REQ-PLUGINS-PDF-VIEWER-001: Local document preview

- **AC-PLUGINS-PDF-VIEWER-001.1:** When the installed PDF viewer is the only
  eligible viewer, opening an authorized PDF shall show loading progress or
  status, then the first page and page count. This applies to file tabs and
  expanded chat previews on desktop and phone. An external file shall remain
  unread until the host grants access.
- **AC-PLUGINS-PDF-VIEWER-001.2:** The viewer shall leave the source unchanged,
  render locally and keep document actions, forms and links inert. It shall
  neither contact destinations specified in the PDF nor retain document data
  after disposal in logs or persistent storage.
- **AC-PLUGINS-PDF-VIEWER-001.3:** A corrupt document, a password request, an
  unavailable renderer, a timeout and an exceeded resource limit shall each give
  a distinct explanation. The user shall be able to close the preview and open
  another file. No failure shall trigger an automatic retry or a password prompt.
- **AC-PLUGINS-PDF-VIEWER-001.4:** Closing, collapsing, hiding, replacing or
  disabling a preview shall release its resources. A new preview shall show
  only the selected revision. Late pages and search results from the previous
  preview shall never appear.

### REQ-PLUGINS-PDF-VIEWER-002: Reading and navigation

- **AC-PLUGINS-PDF-VIEWER-002.1:** The user shall be able to scroll continuously,
  move one page in either direction and enter a page number. The current page
  and total shall stay visible. Disable unavailable directions. Invalid input
  shall preserve the reading position and indicate the valid range.
- **AC-PLUGINS-PDF-VIEWER-002.2:** Start at fit width. Users shall be able to
  fit the whole page, return to fit width, zoom in or out and pan enlarged
  pages. A phone pinch shall zoom around the touched location. Resizing or
  changing zoom shall keep the current page in view.
- **AC-PLUGINS-PDF-VIEWER-002.3:** Users shall be able to select and copy
  extractable text after scrolling or zooming. A case-insensitive literal
  search shall find text across the document. Show the active match, its index
  and the total. Previous and next shall cycle through matches in reading order.
  Clearing or replacing a query shall remove obsolete highlights.
- **AC-PLUGINS-PDF-VIEWER-002.4:** Search shall distinguish an unfinished search,
  no matches, unavailable text and an incomplete search. Image-only pages
  shall remain readable. A search failure shall leave page navigation usable.
- **AC-PLUGINS-PDF-VIEWER-002.5:** All commands shall have keyboard and touch
  access, localized names and visible focus. Closing Find or Zoom shall restore
  focus to its trigger. Phone and narrow chat controls shall remain reachable
  without scrolling the host sideways. Touch targets shall measure at least
  44 by 44 CSS pixels. Gestures outside the preview shall retain host behavior.

## Out of scope

Editing, signatures, annotation tools, form entry, password entry, OCR, document
comparison, automatic agent access and sending a selection to an agent are excluded.
The viewer does not add a renderer for arbitrary URLs or chat attachments.
