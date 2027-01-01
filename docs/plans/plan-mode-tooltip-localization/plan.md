---
created: 2026-12-08
status: done
requirements:
  - REQ-PLATFORM-I18N-001
system_design:
  - ../../specs/platform/system-design/i18n.md
legacy_specs: []
---

# Plan: Localize the Composer Plan Toggle Tooltips

Issue [#5788](https://github.com/kdlbs/kandev/issues/5788) reports that the
composer's plan toggle shows English help in the Portuguese interface. Route
both tooltip variants through the existing task catalog and pass in the
configured shortcut. The plan mode and layout behavior stay the same.

This work applies the existing [i18n requirement](../../specs/platform/requirements/i18n.md)
and [system design](../../specs/platform/system-design/i18n.md). It adds no
locale or setting.

## ASCII UI preview

UI-01: Hover the existing plan toggle in the desktop task composer.

~~~text
Before (Portuguese selected): [Plan toggle] -> English tooltip (Shift+Tab)
After  (Portuguese selected): [Plan toggle] -> Portuguese tooltip (Shift+Tab)
~~~

The two tooltip variants describe plan mode and plan layout, respectively.
The mobile toolbar shares the component and keeps its existing touch controls.
This preview corresponds to AC-PLATFORM-I18N-001.1 and the Chromium hover
checks in the work order.

## Work orders

- [x] [Task 01: Localize the plan toggle tooltips](task-01-localize-plan-toggle-tooltips.md)

## Verification

Run the catalog checks and verify both capability states in Chromium. The
shortcut interpolation and the different meaning of each tooltip are the
main regression risks. The work order records supported evidence and the
limit of the local end-to-end run.
