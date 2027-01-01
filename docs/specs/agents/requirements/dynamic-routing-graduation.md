---
status: draft
system: agents
created: 2026-09-25
owners:
  - kandev
---

# Dynamic Routing Graduation Requirements

## Overview

The Agents system owns dynamic profiles and candidate selection. This
requirement graduates the existing [dynamic routing](dynamic-agent-routing.md)
contract after its [base implementation plan](../../../plans/dynamic-agent-routing/plan.md)
is complete. It does not change the provider error policy.

## Requirements

### REQ-AGENTS-DYNAMIC-ROUTING-GRADUATION-001: Default-on routing with an installation opt-out

**Intent:** Users can configure and select dynamic profiles on a normal
installation, and an existing logical dynamic session retains its recovery
behavior after an upgrade.

#### Acceptance criteria

- **AC-AGENTS-DYNAMIC-ROUTING-GRADUATION-001.1:** On fresh installs and upgrades, production, development and E2E shall enable routing after restart when no explicit override exists. The shipped default was flipped by explicit user decision ahead of the remaining graduation gates, which stay open until their evidence is recorded.
- **AC-AGENTS-DYNAMIC-ROUTING-GRADUATION-001.2:** Administrators shall retain Dynamic agent routing in Feature Toggles. Explicit `KANDEV_FEATURES_DYNAMIC_AGENT_ROUTING` values shall lock the control and override saved choices. Saved false shall survive upgrades. Reset without an environment lock shall restore the profile after restart. Disabling shall stop dynamic admission and fixed circuit charging and preserve saved profiles for re-enabling.
- **AC-AGENTS-DYNAMIC-ROUTING-GRADUATION-001.3:** Enabling dynamic routing shall
  not convert or select a dynamic profile for an existing concrete-profile
  binding. Only an explicitly selected dynamic profile may route among
  candidates; its durable route and recovery state shall survive restart.
- **AC-AGENTS-DYNAMIC-ROUTING-GRADUATION-001.4:** An ambiguous or post-result
  provider failure shall not start another provider. A persisted waiting route
  shall expose its existing recovery action, and an invalid candidate shall
  fail closed without changing the logical profile binding.
- **AC-AGENTS-DYNAMIC-ROUTING-GRADUATION-001.5:** Desktop and phone users shall
  be able to create or edit a dynamic profile, select it for supported task and
  utility flows, and inspect an actionable routed failure through their
  existing respective surfaces.
- **AC-AGENTS-DYNAMIC-ROUTING-GRADUATION-001.6:** On a fixed-only installation, enabling routing shall preserve the chosen provider while respecting shared resource suspensions. Users shall be able to identify a wait, recover when eligible and opt out after restart. An unrelated resource shall remain available. Upgrades shall disclose the effect before the default changes.
- **AC-AGENTS-DYNAMIC-ROUTING-GRADUATION-001.7:** On desktop and phone, authorized settings users shall be able to release a held concrete profile after remediation without logs or a developer console. Other users shall see whom to contact. A timed wait shall permit a one-turn attempt. A persisted account hold shall survive restart and reject such bypasses.

## Out of scope

- Automatically migrating concrete profiles; legacy Office routing is migrated by the Office handoff.
- Adding provider cost or subscription telemetry as a candidate selector.
