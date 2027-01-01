---
created: 2026-12-03
status: implemented
requirements:
  - REQ-UI-FIRST-RUN-DIALOG-002
system_design:
  - ../../specs/ui/system-design/first-run-dialog-availability.md
legacy_specs: []
---

# First-run onboarding reduced motion

## Overview

A new user with reduced motion enabled still sees the AI Agents dialog scale
on entry. In isolated Chromium on `7e6535d61ed7`, a fresh browser context with
`prefers-reduced-motion: reduce` sampled the dialog at 98.16% of its final
size and 63.21% opacity. The authored animation lasts 100 ms. The same rules
are present on GitHub main at `f145d350fb849a85e4cbc2f38b145e191b6af141`.

To reproduce, start a clean browser context at desktop width. Enable reduced
motion before navigating to Home. Record the AI Agents dialog's opening
animation frames. The scale changes while the panel is visible. The same
change on exit follows from the paired unconditional zoom-out rule.

## Scope

- Honor the system preference for first-run dialog scale, progress-dot resize,
  and the agent disclosure chevron. Preserve the existing static cues.
- Preserve the existing first-run flow, phone suppression, and larger-screen
  draft behavior. The same motion rules apply on touch tablets.
- Other dialogs, Office workspace setup, loading status indicators, profile
  configuration, dialog sizing, completion storage, and release behavior are
  outside this repair.

## Technical approach

The shared `DialogContent` applies unconditional `zoom-in-95` and `zoom-out-95`
keyframes. `OnboardingDialog` supplies no reduced-motion override. Use the
scoped neutral-scale classes from `image-preview-dialog.tsx` in the onboarding
instance. Keep the existing opacity fade and avoid changing the shared dialog.
Apply motion-safe transition classes to the progress-dot width and chevron
rotation. Browser media queries apply before the first painted frame and to
an already-open tour after a preference change.

[Requirements](../../specs/ui/requirements/first-run-dialog-availability.md)
and [system design](../../specs/ui/system-design/first-run-dialog-availability.md)
own the tour presentation. The existing agent setup package owns the agent
fields. This package has one independent work order and no schema or API changes.

## ASCII UI preview

UI-01. First-run Home visit on desktop or touch tablet with reduced motion.

```text
          +----------------------------+
          |          AI Agents         |  fixed header
          | [Agent row            v]   |
          | [Agent settings]           |  scrollable body when needed
          |         === o o o          |  active shape updates directly
          | [Skip]              [Next] |  fixed footer
          +----------------------------+
          Open and close use opacity only.
```

The prior dialog scaled between 95% and 100%. The proposed panel stays at
100% and the chevron switches orientation directly (AC-UI-FIRST-RUN-DIALOG-002.1,
AC-UI-FIRST-RUN-DIALOG-002.2). Spacing is illustrative. The existing internal
scroll region, height boundary, touch targets, and controls retain their roles.

UI-02. First-run phone Home below 768 CSS pixels.

```text
          +----------------------------+
          | Home / task overview       |
          | Task list                  |
          |                      [+]   |
          +----------------------------+
```

Phone Home retains its own navigation and scroll surface. An eligible user
can visit at 768px or wider to open the existing tour. Phone visits do not
consume the completion marker (AC-UI-FIRST-RUN-DIALOG-001.1 and .001.2).

## Tests

Browser evidence is required because the defect depends on CSS animation frames
and the actual media query. A component markup or class-name assertion cannot
verify whether the panel moves.

## E2E tests

- `apps/web/e2e/tests/settings/onboarding-agent-setup.spec.ts` in Chromium.
  Run `respects motion preferences in the first-run tour` with and without
  reduced motion. Check the computed entry and exit animation styles, the
  progress-dot and disclosure transition styles, and dismissal. Capture the
  reduced-motion desktop tour.
- `apps/web/e2e/tests/office/mobile-onboarding-dialog.spec.ts` in mobile Chromium.
  Verify the existing phone-to-tablet availability case under reduced motion.
  Capture a fresh screenshot of the tour at 768px coarse-pointer tablet width.
  The changed surface is structurally absent on phones.

## Work orders

- [x] [Task 01. Respect reduced motion in onboarding](task-01-respect-reduced-motion.md)

## Verification results

The computed entry and exit scales were `0.95` on the base build under reduced
motion. The fixed build passed both desktop Chromium motion cases three times
each and passed the Pixel 5 phone-to-tablet case in browser emulation. Physical
tablet and phone validation was unavailable. Specification catalog validation
and lint passed.
See the [work order](task-01-respect-reduced-motion.md#results) for the commands.

## Risks

- An override with weaker CSS specificity could leave zoom active. Verify the
  opening effect in Chromium and use the same scoped override for the paired
  exit keyframes.
- PR #5576 edits onboarding files for agent setup and sign-in. Check the latest
  main and reconcile class-level overlap before publication.
