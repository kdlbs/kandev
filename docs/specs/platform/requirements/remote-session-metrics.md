---
status: active
system: platform
created: 2026-12-17
owners:
  - kandev
---

# Remote session metrics

## Overview

Platform owns resource sampling across providers. Users diagnosing slow remote work need to distinguish the environment running their session from the [Kandev host](../../ui/requirements/app-status-bar.md).

## Requirements

### REQ-PLATFORM-REMOTE-METRICS-001: Identify the active remote environment

**Intent:** Show the load visible to the remote controller without confusing it with the agent process or the user's computer.

#### Acceptance criteria

- **AC-PLATFORM-REMOTE-METRICS-001.1:** With display and collection enabled, the status bar metrics item shall follow the selected task on desktop, tablet and phone. Host tasks and no selection show host metrics. Remote tasks show the selected session’s environment readings with a cloud prefix in both styles. Omit executor names and Details links in the metrics item. With collection enabled, the task cloud popover and phone sheet shall show the enabled remote CPU, memory and disk percentages alongside session facts, whether or not status bar metrics are displayed. Preserve enabled metric order, limits and accessible source and metric labels.
- **AC-PLATFORM-REMOTE-METRICS-001.2:** On switch, preparation, disconnect, stale or ambiguous matches and disabled remote collection, clear old readings immediately. For a known remote task keep the cloud with placeholders until valid data arrives. Never substitute host readings. Distinguish valid zero from unavailable and hide the whole status bar item when display is disabled.
- **AC-PLATFORM-REMOTE-METRICS-001.3:** After the environment header, both layouts shall show connection and recovery first, usage second and machine specifications last. The task cloud on desktop and phone shall identify the selected machine’s processor model and family, architecture, OS, visible logical CPU count and any tighter CPU quota. Show memory and root filesystem capacity with used amounts beside enabled percentages. Distinguish virtual CPUs from physical cores. Omit unavailable fields while preserving other values, connection information and actions. Never substitute the Kandev server’s specifications.
- **AC-PLATFORM-REMOTE-METRICS-001.4:** With collection disabled, the task cloud popover and phone sheet of a remote task shall say so and link to the collection setting instead of showing placeholder readings.

## Out of scope

Provider billing and changes to the order of status items. [Session resources](session-resources.md) owns attributed process collection, temporary diagnostic interest and trend views. These views do not change the compact item’s remote collection gate or add executor names to it.
