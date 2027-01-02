---
created: 2027-01-01
status: implemented
requirements:
  - REQ-UI-MOBILE-TASK-CHROME-002
  - REQ-UI-PHONE-COMPOSER-001
  - REQ-AGENTS-SHARED-IMAGE-INSPECTION-001
system_design:
  - ../../specs/ui/system-design/mobile-task-chrome.md
  - ../../specs/ui/system-design/phone-composer-actions.md
  - ../../specs/agents/system-design/shared-image-inspection.md
legacy_specs: []
---

# Implementation plan: Phone status, composer and image previews

## Overview and scope

Three small web corrections, delivered together in one work order:

- Phone task rows use the same yellow running spinner as desktop.
- The phone composer row has no mode control. Mode stays in Model settings, or
  in More when no model selector exists, and is omitted during startup.
- Rich output image cards keep their actions on one row without covering their
  text, and open images share Previous and Next within one output.

Tablet and desktop composers, backend contracts and file reads do not change.

## Work orders

- [Task 01: Phone status, composer and image previews](task-01-status-and-previews.md)
