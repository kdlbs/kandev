---
id: "09-runtime"
title: "Coordinate managed sandbox runtime and scoped connectivity"
status: done
wave: 9
depends_on:
  - "08-audit"
plan: "plan.md"
requirements:
  - REQ-AGENTS-SANDBOX-003
  - REQ-AGENTS-SANDBOX-005
  - REQ-AGENTS-SANDBOX-009
  - REQ-AGENTS-SANDBOX-012
acceptance_criteria:
  - AC-AGENTS-SANDBOX-003.2
  - AC-AGENTS-SANDBOX-005.2
  - AC-AGENTS-SANDBOX-009.1
  - AC-AGENTS-SANDBOX-012.1
system_design:
  - ../../specs/agents/system-design/sandbox-policies.md
---

# Coordinate managed sandbox runtime and scoped connectivity

## Scope

Carry runtime preparation, callback and relay binding, ownership checks,
evidence collection, cleanup, and report worker integration. Keep startup
wiring and UI in subsequent host layers.

## Verification

Run the runtime race suite with the pinned Nono package. Check permitted and
denied work, authenticated filesystem decisions, exact Kandev MCP route
selection, restart preparation, cancellation, and artifact cleanup. A
package-level test does not replace authenticated managed-agent acceptance.

## Results

The runtime and relay race suites passed with the pinned Nono 0.82.0 archive.
They exercised private callback decisions, scoped MCP, both permitted and
denied work, restart preparation, and cleanup. Production startup wiring
and managed Pi acceptance remain separate checks.
