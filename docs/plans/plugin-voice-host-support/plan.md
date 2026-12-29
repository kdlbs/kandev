---
created: 2026-12-29
status: completed
requirements:
  - REQ-PLUGINS-COMPOSER-DRAFT-COMMANDS-001
  - REQ-PLUGINS-PLUGIN-SHORTCUT-SETTINGS-001
  - REQ-UI-CONTROL-SIZING-001
system_design:
  - ../../specs/plugins/system-design/composer-draft-commands.md
  - ../../specs/plugins/system-design/plugin-shortcut-settings.md
  - ../../specs/ui/system-design/control-sizing.md
---

# Implementation Plan: Plugin Host Support for Voice Dictation

## Overview

The voice plugin (kdlbs/kandev-plugin-voice) needs three things from the host:
composer draft commands for new line, undo and clear; a shortcut editor that a
plugin can place inside its own settings section; and a smaller painted face for
shared controls on phones. Each change is a separate work package below. Each
package records the acceptance criteria it claims and the checks run for them.

## Work packages

- [Task 01: composer draft commands](task-01-composer-draft-commands.md)
- [Task 02: plugin shortcut editor placement](task-02-plugin-shortcut-editor.md)
- [Task 03: phone control face](task-03-phone-control-face.md)

## Exclusions

- Other shared controls that set their own 44px size on phones are a separate
  follow-up. They touch many screens.
- Acceptance criteria without a matching test in this change are not claimed in
  the work orders.
