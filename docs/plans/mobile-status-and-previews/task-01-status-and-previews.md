---
id: "01-status-and-previews"
title: "Phone status, composer and image previews"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-UI-MOBILE-TASK-CHROME-002
  - REQ-UI-PHONE-COMPOSER-001
  - REQ-AGENTS-SHARED-IMAGE-INSPECTION-001
acceptance_criteria:
  - AC-UI-MOBILE-TASK-CHROME-002.6
  - AC-UI-PHONE-COMPOSER-001.2
  - AC-AGENTS-SHARED-IMAGE-INSPECTION-001.7
  - AC-AGENTS-SHARED-IMAGE-INSPECTION-001.8
system_design:
  - ../../specs/ui/system-design/mobile-task-chrome.md
  - ../../specs/ui/system-design/phone-composer-actions.md
  - ../../specs/agents/system-design/shared-image-inspection.md
---

# Task 01: Phone status, composer and image previews

## Summary

Correct the phone running spinner and composer row, and make side-by-side image
cards readable and browsable.

## In scope

- Task row state icons.
- Phone composer toolbar, More sheet and Model settings mode placement.
- Rich output file card header and image gallery.

## Out of scope

- Tablet and desktop composers.
- Navigation across separate rich outputs.

## Acceptance

- A running phone task row shows a yellow spinner.
- The phone composer row never shows a mode control, and mode stays reachable
  from one sheet once the session is ready.
- Image card actions share one row, and an opened image steps through the other
  open previews of the same output.

## Verification

- `pnpm exec vitest run components/task`
- `pnpm e2e:run --project mobile-chrome tests/chat/mobile-rich-output.spec.ts tests/chat/mobile-session-configuration-feedback.spec.ts tests/task/mobile-task-status-summary.spec.ts tests/task/mobile-complex-selectors.spec.ts tests/task/mobile-session-mode-mismatch.spec.ts`
- `pnpm e2e:run --project chromium tests/chat/rich-output.spec.ts`

## Results

The browser journeys above passed with the mock agent and an emulated phone.
One run of `mobile rich output stays contained and opens the native file viewer`
failed on a section position comparison. A full rerun and five repeats passed.
No physical device or tablet was used.
