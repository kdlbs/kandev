---
status: draft
system: agents
created: 2026-12-23
owners:
  - kandev
---

# Antigravity CLI End-Turn Error Requirements

## Overview

The agy CLI reports some provider failures, such as an exhausted quota, as
plain assistant text followed by `end_turn`. Without other evidence the turn
looks successful, no provider error reaches routing, and a dynamic profile
does not advance. This extends
[AC-AGENTS-ANTIGRAVITY-ACP-013.2](antigravity-acp-agent.md) to local CLI ACP.

## Terminology

- **CLI store:** the agy CLI's native conversation store under
  `~/.gemini/antigravity-cli`.
- **Terminal error step:** a native error step with no later step in the same
  turn.

## Requirements

### REQ-AGENTS-ANTIGRAVITY-CLI-OUTCOME-001: Read CLI error steps behind end_turn

**Intent:** A CLI turn that failed at the provider must fail in Kandev, with
the normalized provider diagnostic, so existing routing and recovery apply.

#### Acceptance criteria

- **AC-AGENTS-ANTIGRAVITY-CLI-OUTCOME-001.1:** A CLI turn that ends with
  `end_turn` shall fail when the CLI store records a new terminal error step.
  The failure shall carry the error classified by the existing Antigravity
  rules, with native provenance, and shall emit no completion.
- **AC-AGENTS-ANTIGRAVITY-CLI-OUTCOME-001.2:** An error step followed by a
  later step in the same turn, or recorded before the turn, shall not establish
  failure.
- **AC-AGENTS-ANTIGRAVITY-CLI-OUTCOME-001.3:** An absent or unverifiable CLI
  store shall keep the ACP outcome and shall not withhold success.
- **AC-AGENTS-ANTIGRAVITY-CLI-OUTCOME-001.4:** The CLI error record's status
  line, `reason` and `quotaResetDelay` shall be read as provider evidence.
  An existing Go harness line keeps priority. Assistant prose shall not
  establish failure.
- **AC-AGENTS-ANTIGRAVITY-CLI-OUTCOME-001.5:** The CLI usage warning alone
  shall not block fallback when the same turn has a matching terminal quota
  error. Other output and tool effects shall keep the existing fallback guards.

## Out of scope

- Standalone outcome rules, including how refusals are classified.
- Routing policy, circuits and candidate order.

## Implementation plans

- [Antigravity CLI errors behind end_turn](../../../plans/antigravity-cli-end-turn-errors/plan.md).
