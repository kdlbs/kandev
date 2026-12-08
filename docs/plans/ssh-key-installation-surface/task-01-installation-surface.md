---
id: "01-installation-surface"
title: "Open key installation in a focused Settings surface"
status: done
wave: 1
depends_on: []
plan: plan.md
requirements:
  - REQ-EXECUTORS-SSH-CONNECTIONS-004
acceptance_criteria:
  - AC-EXECUTORS-SSH-CONNECTIONS-004.15
  - AC-EXECUTORS-SSH-CONNECTIONS-004.16
  - AC-EXECUTORS-SSH-CONNECTIONS-004.19
system_design:
  - ../../specs/executors/system-design/ssh-connection-management-ui.md
---

# Key installation surface

Use the choice screen shown in the [plan](plan.md). Adapt EnrollmentPanel and EnrollmentMethods around the existing enrollment state and request handlers. Reuse the shared desktop dialog and mobile drawer pattern from agent-runtime-update-surface.tsx. Keep identity selection inside the surface with one focus trap. Preserve manual copy, distinct outcome recovery and the existing credential cleanup rules.

Start with failing desktop and phone Playwright journeys. Run a setup check, open installation, select each method, and return. Assert that focus stays inside the open surface and returns to Install public key on close. Verify the prior setup report and page scroll. Opening, choosing and reviewing must send zero installation requests. Confirm sends exactly one. Cover Escape, phone keyboard clearance, long translated labels, reduced motion, pending dismissal and changes to the underlying route. Update the existing tests for the method cards and breakpoint. Capture screenshots of each step. Run the affected suites and builds in the 8 GB systemd scope. Update public instructions and localize all changed copy.

## Verification

The desktop dialog and phone sheet passed browser coverage for selection, manual copy, credential cleanup, review, pending and uncertain outcomes, localized labels, and focus return. The isolated lab preserved a previous local check on close. Desktop and phone screenshots were reviewed.
