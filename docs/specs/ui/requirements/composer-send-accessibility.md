---
status: active
system: ui
created: 2026-12-03
owners:
  - web
---

# Composer Send Accessibility Requirements

The UI system owns the shared mobile composer control. Task and session
systems own prompt admission and delivery.

## Requirements

### REQ-UI-COMPOSER-SEND-A11Y-001: Identify mobile composer submission

People who use assistive technology must be able to identify the icon-only
Send button when entering a draft in a mobile task conversation.

#### Acceptance criteria

- **AC-UI-COMPOSER-SEND-A11Y-001.1:** When the mobile composer enables its
  native submit button, the accessible name shall identify its action as
  “Send,” “Queue message,” or “Request plan changes.” Each name shall be
  localized and available without a tooltip.
- **AC-UI-COMPOSER-SEND-A11Y-001.2:** Activating the named button shall
  submit the draft through the existing handler and retain composer focus
  after submission.

## Related

- [Composer Send accessibility design](../system-design/composer-send-accessibility.md)
- [Control sizing](control-sizing.md)
- [Implementation plan](../../../plans/mobile-send-accessible-name/plan.md)
