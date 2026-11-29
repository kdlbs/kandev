---
status: complete
created: 2026-11-27
requirements:
  - REQ-AGENTS-AUTH-HINT-001
system_design:
  - ../../specs/agents/system-design/onboarding-auth-tooltip.md
---
# Onboarding authentication tooltip

One [work order](task-01-tooltip.md) delivers the [requirement](../../specs/agents/requirements/onboarding-auth-tooltip.md) using the [design](../../specs/agents/system-design/onboarding-auth-tooltip.md). Verify the row with pointer, keyboard, and touch input. The main interaction risk is interfering with row expansion.

## ASCII UI preview

UI-01, onboarding Agents step, missing authentication

    [Agent name       (lock) No auth   v]
                         Authentication required

Hover or keyboard focus shows the message. On a touch viewport where the tour is available, tapping the row shows it in the expanded content. A supplied error replaces the example text.
