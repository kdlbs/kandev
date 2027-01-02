---
created: 2027-01-02
status: implemented
requirements:
  - REQ-AGENTS-OPENCODE-CREDIT-001
system_design:
  - ../../specs/agents/system-design/opencode-credit-classification.md
legacy_specs: []
---

# OpenCode Go weekly quota

## Overview

The captured prompt returns `agent_runtime_error`. Removing only `OpenCode Go`
returns `quota_limited`. Restore period detection for the branded message.

## Scope

[Agent classification](../../specs/agents/requirements/opencode-credit-classification.md)
owns this backend change. Routing policy, UI, accounting and live prompts stay unchanged.

## Technical approach

Extend the OpenCode period rule with one optional product prefix. Keep the
existing cadence list, rule identity, structured precedence and reset handling.

## Tests

AC-AGENTS-OPENCODE-CREDIT-001.10 uses the captured prompt and controls at
the classifier boundary. No new UI or viewport behavior is specified.

## Work orders

- [x] [Task 01 – Recognize branded period notices](task-01-period.md)

## Risks

A loose prefix could turn generic internal errors into quota suspensions.
Require the complete diagnostic at the start of a line.

## Verification results

Both weekly prompt cases failed before the change and passed afterward.
The full routingerr package passed.
