---
created: 2026-12-28
status: implemented
requirements:
  - REQ-INTEGRATIONS-GITHUB-AUTHENTICATION-001
system_design:
  - ../../specs/integrations/system-design/github-cli-session-bus.md
legacy_specs: []
---

# Implementation plan: Keep the inherited session bus under task overrides

## Overview

agentctl exports an explicit session bus address at startup so that agent processes cannot autolaunch a D-Bus daemon. Task and profile environment can still replace that address. Review of pull request [#6398](https://github.com/kdlbs/kandev/pull/6398) found two defects: an empty or `autolaunch:` override reached child processes, and a startup-equality check discarded a concrete override that happened to match the startup address.

This package removes unset overrides where child environments are composed, and removes the equality check.

## Confirmed cause

Child environments are composed from the process environment plus per-instance, shell, process, and terminal overrides. An override whose `DBUS_SESSION_BUS_ADDRESS` value is empty or `autolaunch:` replaced the inherited explicit address, so `gh` in that child could autolaunch a bus again.

Separately, managed GitHub CLI rediscovery treated the startup-supplied address as an inherited default. A concrete task override equal to that address was therefore replaced by a later discovery result.

## Scope

In scope:

- Remove unset bus selections at the agent, shell, process-merge, and terminal composition points.
- Restore the original explicit-address selector and remove the startup-equality rediscovery.
- Tests for the helper and for each composition point.
- Design and service-guide notes on override and restart behavior.

Out of scope:

- Late legacy-bus discovery for the shim-run `gh`. The design documents this limitation.
- Terminating orphan daemons that existed before the fix.
- Changing the criterion 001.27 text. It already requires that concrete explicit addresses take precedence.

## Work order

- [01 Normalize unset session bus overrides](task-01-normalize-session-bus-overrides.md)

## Verification

The work order records the exact commands and their outcomes.
