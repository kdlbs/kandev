---
id: "11-host-activation"
title: "Activate managed sandbox execution on the host"
status: complete
wave: 11
depends_on:
  - "10-launch-adapters"
plan: "plan.md"
requirements:
  - REQ-AGENTS-SANDBOX-002
  - REQ-AGENTS-SANDBOX-003
  - REQ-AGENTS-SANDBOX-008
  - REQ-AGENTS-SANDBOX-009
  - REQ-AGENTS-SANDBOX-012
acceptance_criteria:
  - AC-AGENTS-SANDBOX-002.4
  - AC-AGENTS-SANDBOX-003.2
  - AC-AGENTS-SANDBOX-008.4
  - AC-AGENTS-SANDBOX-009.3
  - AC-AGENTS-SANDBOX-012.4
system_design:
  - ../../specs/agents/system-design/sandbox-policies.md
---

# Activate managed sandbox execution on the host

## Scope

Register supported providers, policy and evidence routes, task guards, and
session observers when the host enables sandbox policy support. Store
read-safe launch snapshots and observations. Bind public events to the
attempt that owns the session. Preserve ordinary startup with policy support
disabled.

## Verification

Run the host factory, launch guard, attempt evidence, settings, and store
tests under the race detector. Include SQLite, private PostgreSQL, and the
pinned Nono package where the tests exercise production registration. Verify
that existing runtime profiles keep their disabled behavior.

The targeted race suite passed 1,259 tests and subtests from 16 packages.
It used SQLite, PostgreSQL, and the pinned Nono archive. The frontend flag
contract passed 10 tests. Sandbox policies are disabled by default on prod,
dev, and e2e. Changing the option requires a restart.
