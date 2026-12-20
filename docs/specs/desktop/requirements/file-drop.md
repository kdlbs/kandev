---
status: active
system: desktop
created: 2026-11-30
owners:
  - kandev
---

# Desktop File Drop Requirements

## Overview

The shared web interface accepts files dropped from the operating system onto
its composers. The installed desktop app must deliver those drops to the web
interface instead of consuming them in the native shell. Each composer keeps
owning which files it accepts and how it uploads them.

## Requirements

### REQ-DESKTOP-FILE-DROP-001: Drop operating-system files onto a composer

**Intent:** A desktop user can drag a file from the operating system onto a
composer and attach it, as in the browser.

#### Acceptance criteria

- **AC-DESKTOP-FILE-DROP-001.1:** When a user drops an operating-system file
  onto a task chat composer in the desktop app, the system shall attach it with
  the same result as in the browser.
- **AC-DESKTOP-FILE-DROP-001.2:** When a user drops an operating-system file
  onto the task creation composer in the desktop app, the system shall attach
  it with the same result as in the browser.
- **AC-DESKTOP-FILE-DROP-001.3:** The desktop shell shall not consume
  operating-system file drops on the main window before the web interface
  receives them.
- **AC-DESKTOP-FILE-DROP-001.4:** Paste, the attachment picker, and browser or
  phone drops shall keep their existing behavior.
- **AC-DESKTOP-FILE-DROP-001.5:** The desktop shell shall cancel navigation to
  URLs with the `file:` scheme.

## Out of scope

- New drop targets or changes to which files a composer accepts.
- Native path-based file access from the web interface.

## System design

[File drop](../system-design/file-drop.md).
