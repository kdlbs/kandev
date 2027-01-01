---
status: current
system: ui
requirements:
  - REQ-UI-FIRST-RUN-DIALOG-001
  - REQ-UI-FIRST-RUN-DIALOG-002
---

# First-run dialog availability system design

## Purpose and boundaries

`PageClient` decides whether to present the first-run dialog. The UI responsive breakpoint defines phone availability; the dialog continues to own step navigation and agent-profile edits. The executor design owns its step's content.

## Requirement mapping

| Requirement                   | Design sections                                                                  |
| ----------------------------- | -------------------------------------------------------------------------------- |
| `REQ-UI-FIRST-RUN-DIALOG-001` | [Availability and state](#availability-and-state), [Verification](#verification) |
| `REQ-UI-FIRST-RUN-DIALOG-002` | [Reduced motion](#reduced-motion), [Verification](#verification)                   |

## Availability and state

Use the existing `useResponsiveBreakpoint()` hook and its `isMobile` result, which is true below 768 CSS pixels. `PageClient` presents `OnboardingDialog` only when the existing `ONBOARDING_COMPLETED` browser-local marker is absent and `isMobile` is false and the current URL has no nonempty `BOARD_GRAPH_FOCUS_PARAM`. Read the graph focus from the reactive search parameters on every render so same-page navigation updates visibility. Use the existing dialog open prop to preserve draft state. The breakpoint hook uses a synchronous external-store snapshot so initial phone rendering does not briefly show the dialog.

Phone suppression is a visibility rule, not a completion transition. Do not call `handleOnboardingComplete`, write the marker, or save agent-profile edits on a phone visit or a desktop-to-phone resize. If the viewport becomes large enough again while the marker is absent, the dialog can reopen. Existing Skip and Get Started completion paths remain unchanged on larger screens.

This preserves the current browser-local marker for the existing tour. The proposed contextual feature guides have a separate once-per-user, cross-install requirement and cannot reuse this marker as their durable state.

## Reduced motion

`OnboardingDialog` applies the browser's media preference to its instance of
`DialogContent`. Use the same reduced-motion scale override as the image
preview dialog for both opening and closing. The overlay and content may keep
their opacity fades. Scope the rule to onboarding and keep the shared dialog
primitive's defaults.

Enable progress-dot width and disclosure-chevron rotation transitions only
when the browser permits motion. The existing active-dot shape and color,
chevron orientation, and disclosure state remain visible with either preference.
Use CSS media variants so the first frame and live preference changes use the
same rules. The desktop and touch-tablet layouts share this behavior.

## Verification

- A `PageClient` component test covers phone and larger breakpoints with absent and present completion markers, plus resize transitions.
- Replace the two mobile Playwright expectations that currently open the dialog. Assert the normal page is usable, the dialog remains absent, and the completion marker stays absent through a phone visit. Resize to a larger viewport and assert that the dialog appears.
- Desktop Playwright coverage confirms the tour still opens when unfinished and remains hidden after Skip or completion.
- Chromium verifies the opening scale, dismissal, and step navigation. The
  existing mobile case verifies phone suppression and tablet availability under
  reduced motion.
