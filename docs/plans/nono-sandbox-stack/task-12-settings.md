---
id: "12-settings"
title: "Expose sandbox and command-wrapper settings"
status: complete
wave: 12
depends_on:
  - "11-host-activation"
plan: "plan.md"
requirements:
  - REQ-AGENTS-SANDBOX-006
  - REQ-AGENTS-SANDBOX-007
acceptance_criteria:
  - AC-AGENTS-SANDBOX-006.1
  - AC-AGENTS-SANDBOX-007.1
  - AC-AGENTS-SANDBOX-007.2
  - AC-AGENTS-SANDBOX-007.3
  - AC-AGENTS-SANDBOX-007.6
system_design:
  - ../../specs/agents/system-design/sandbox-policies.md
---

# Expose sandbox and command-wrapper settings

## Scope

Retain the existing command prefix in the agent profile's Execution section.
Show a safe preview. Give operators provider and policy settings for executors,
agent defaults, workflow steps, and tasks. Preview inheritance and eligible
choices. Apply the same rules in both layouts.

## Phone flow

Use the normal full-page settings route with a single scroll owner. Keep the
wrapper and sandbox policy in the Execution section. Use the existing task
dialog and workflow step editor for explicit policy choices. Those surfaces
share selection and validation logic with desktop. Their existing phone
controls provide 44px touch targets.

## Verification

Run the profile configuration, discovery, executor, workflow, and task
scenarios on desktop Chromium and mobile Chrome. Build the production web
bundle and start a fresh test backend. Capture both viewports from the scoped
test fixtures.

Type checking, localization, and 46 focused frontend tests passed.
Playwright passed seven desktop and eleven phone cases. The phone test
waits for the dialog animation before measuring the 44px control. Captures
show the agent Execution and executor policy settings on both viewports.
