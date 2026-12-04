---
created: 2026-11-30
status: in_progress
requirements:
  - REQ-DESKTOP-FILE-DROP-001
system_design:
  - ../../specs/desktop/system-design/file-drop.md
legacy_specs: []
---

# Implementation Plan: Desktop File Drop

## Overview

Dropping a file from Finder onto the task chat or task creation composer does
nothing in the macOS desktop app. The same drop attaches the file in a browser.
Tauri's default native drag-drop handler consumes the drop before WKWebView
dispatches HTML5 events. Kandev never reads the native events. When the handler
is disabled, macOS WebKit can treat a file drop outside a valid target as a
navigation to that local file, so the main window also cancels `file:` URLs.

One work order disables the handler, rejects local file navigation, and records
desktop checks.

## Scope

In scope: the main window drop handler setting, a navigation guard for local
file URLs, a smoke-test assertion, and native drop checks.

Out of scope: composer drop handling, new drop targets, attachment limits, and
native file-path access.

## Technical approach

Follow the [file drop design](../../specs/desktop/system-design/file-drop.md).
Set `dragDropEnabled: false` on the `main` window in `tauri.conf.json`. The
existing `WebviewWindowBuilder::from_config` call already applies that key.
Use its navigation callback to reject `file:` URLs. Composer behavior,
capabilities, and web code do not change.

## Tests

| Criteria | Evidence |
| --- | --- |
| .3 | Smoke-test assertion on the main window configuration |
| .1, .2 | Packaged desktop app: Finder drop onto both composers attaches the file |
| .4 | Existing composer tests; paste and picker unchanged in the packaged app |
| .5 | Packaged macOS app: a file dropped outside a composer does not navigate away from Kandev |

All criteria refer to AC-DESKTOP-FILE-DROP-001.

## Work orders

- [ ] [Task 01: Deliver file drops to the WebView](task-01-deliver-file-drops.md)

## Risks

- Low. No Kandev code reads Tauri drag-drop events, so nothing loses input.
- macOS and Windows behavior needs native checks; Linux runs do not prove WKWebView behavior.
