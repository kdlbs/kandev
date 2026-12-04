---
id: "02-provider"
title: "Admit and dispatch optional sandbox providers"
status: done
wave: 2
depends_on:
  - "01-sdk"
plan: "plan.md"
requirements:
  - REQ-PLUGINS-SANDBOX-001
  - REQ-PLUGINS-SANDBOX-002
acceptance_criteria:
  - AC-PLUGINS-SANDBOX-001.1
  - AC-PLUGINS-SANDBOX-001.3
  - AC-PLUGINS-SANDBOX-001.4
  - AC-PLUGINS-SANDBOX-002.1
system_design:
  - ../../specs/plugins/system-design/sandbox-provider-v2.md
---

# Host provider dispatch

## Scope

Carry the manifest, dispatch, artifact validation, and plugin-lifecycle code
from the combined draft. Exercise the same handlers with differently named
fixtures. Managed launches, provider activation, and real runtime acceptance
belong to subsequent layers.

## Verification

Run the plugin, sandbox artifact, fixture, and generic launch wrapper tests.
Check the wire majors, cancellation, installation identity, and malformed
payload rejection. Run the normal commit checks.
