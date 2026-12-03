---
id: "10-launch-adapters"
title: "Integrate sandboxed task and utility launches"
status: complete
wave: 10
depends_on:
  - "09-runtime"
plan: "plan.md"
requirements:
  - REQ-AGENTS-SANDBOX-003
  - REQ-AGENTS-SANDBOX-008
acceptance_criteria:
  - AC-AGENTS-SANDBOX-003.2
  - AC-AGENTS-SANDBOX-008.4
  - AC-AGENTS-SANDBOX-008.8
system_design:
  - ../../specs/agents/system-design/sandbox-policies.md
---

# Integrate sandboxed task and utility launches

## Scope

Carry lifecycle adapter changes for ACP and native launches, task-free
utilities, execution snapshots, and captured MCP configuration. Keep startup
registration and policy-configuration surfaces in subsequent layers.

## Verification

Run the sandbox start, recovery, reset, owner cleanup, MCP, wrapper, and
execution snapshot tests under the race detector. Preserve the current main
authentication, runtime rebind, and credential preparation paths.

The focused race run passed 288 tests and subtests across 16 package
invocations. Coverage includes ACP and native dispatch, sandbox recovery,
captured execution metadata, and compatibility with older MCP helpers.
