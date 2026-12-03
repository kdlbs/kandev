---
id: "13-execution-review"
title: "Expose session evidence and operator decisions"
status: complete
wave: 13
depends_on:
  - "12-settings"
plan: "plan.md"
requirements:
  - REQ-AGENTS-SANDBOX-006
  - REQ-AGENTS-SANDBOX-008
  - REQ-AGENTS-SANDBOX-009
  - REQ-AGENTS-SANDBOX-010
acceptance_criteria:
  - AC-AGENTS-SANDBOX-006.2
  - AC-AGENTS-SANDBOX-008.3
  - AC-AGENTS-SANDBOX-008.4
  - AC-AGENTS-SANDBOX-008.6
  - AC-AGENTS-SANDBOX-009.4
system_design:
  - ../../specs/agents/system-design/sandbox-policies.md
---

# Expose session evidence and operator decisions

## Scope

Show each session's captured wrapper and policy. Show runtime, launch, process
and audit evidence with separate status and time. Let an authorized operator
review an eligible filesystem approval, review a restart, inspect denials,
publish a policy revision, or verify retained audit data.

## Phone flow

Use the task top bar and the session picker to reach the same details and
actions as the desktop dock tab. The pending approval and execution status
use 44px touch targets inside the compact header. Present detailed review in a
focused surface with its own scroll region. Both layouts share domain hooks,
attempt identity, and authorization.

## Verification

Run the desktop, phone, and narrow fine-pointer checks. Test session
isolation, stale evidence, responsive approval, denied learning, and audit
verification. Capture synthetic evidence from both viewports.

Type checking, 64 focused frontend cases, eight desktop Playwright cases,
and eight phone cases passed. The phone approval test measures the 44px
target after the dialog animation. Both layouts tested actual session UI
against the controlled evidence and decision fixtures.
