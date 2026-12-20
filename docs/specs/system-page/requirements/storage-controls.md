---
status: draft
system: system-page
created: 2026-12-18
owners:
  - kandev
---

# Host storage controls

## Overview

System page owns disk health, maintenance policy and manual cleanup. Operators
need to understand disk pressure, configure routine maintenance and inspect
the effects of one cleanup without navigating every expert setting.

This proposed revision replaces the always-expanded presentation of
[maintenance](storage-maintenance.md) criterion AC-SYSTEM-PAGE-STORAGE-MAINTENANCE-001.6
and the immediate manual action. Preserve its help, safety and enablement rules,
[Go cleanup](go-cache-reclamation.md), [retention](go-cache-retention.md) and
[temporary capacity](temporary-storage-pressure.md). The [design](../system-design/storage-controls.md)
and [delivery plan](../../../plans/go-build-capacity/plan.md) cover both layouts.

## Requirements

### REQ-SYSTEM-PAGE-STORAGE-CONTROLS-001: Storage at a glance

#### Acceptance criteria

- **AC-SYSTEM-PAGE-STORAGE-CONTROLS-001.1:** On Settings > System > Storage, operators shall see Analyze and Review cleanup, main and distinct temporary volume usage and free space, latest cleanup outcome with History, and automatic cleanup status before detailed controls. At 1440 by 900 the reference state shall fit all six collapsed rule summaries. At 390 by 844 the same state shall show both volumes, last outcome and scheduling controls in the first viewport.
- **AC-SYSTEM-PAGE-STORAGE-CONTROLS-001.2:** Users shall reach full analysis through All disk usage, see partial, stale, unavailable and loading states independently and distinguish no prior run, incomplete progress and real failures. An analysis shall never delete data or replace the last cleanup outcome. History, quarantine recovery, Office retention when available and existing direct links shall remain usable.

### REQ-SYSTEM-PAGE-STORAGE-CONTROLS-002: Automatic cleanup and resource rules

#### Acceptance criteria

- **AC-SYSTEM-PAGE-STORAGE-CONTROLS-002.1:** Users shall see one scheduling switch and Conservative, Balanced, Aggressive and Custom choices with a plain-language schedule summary. Presets shall change only timing and retention drafts. Save shall survive reload, Reset shall restore saved values and unmatched schedules shall open as Custom. Merely viewing settings or selecting a preset shall never grant cleanup permissions or start a run.
- **AC-SYSTEM-PAGE-STORAGE-CONTROLS-002.2:** Users shall expand individual Go build cache, task workspace, Docker, workspace dependency, temporary file and quarantine summaries. Preserve all existing controls, help, consent and recovery paths. The Go row shall distinguish usage, trigger and retention goal, explain permanent deletion and active-build risk, and reveal external cache adoption under Advanced options.
- **AC-SYSTEM-PAGE-STORAGE-CONTROLS-002.3:** Both layouts shall support keyboard and touch, localized labels, visible focus, announced disclosure state and changing values without losing a draft. Invalid changes shall identify the field, reveal its section and prevent saving. Phone controls shall have at least 44 CSS pixel touch targets without horizontal page scrolling.

### REQ-SYSTEM-PAGE-STORAGE-CONTROLS-003: Review before manual cleanup

#### Acceptance criteria

- **AC-SYSTEM-PAGE-STORAGE-CONTROLS-003.1:** Global and resource cleanup actions shall open a review with selectable scopes, estimates or Unknown and a distinction between permanent removal and quarantine. Pending policy edits shall require Save or Reset first. Closing, cancelling, clearing the selection or lacking authority shall never start cleanup.
- **AC-SYSTEM-PAGE-STORAGE-CONTROLS-003.2:** Clean selected shall submit only the confirmed resources once. Busy, permission, failure and partial outcomes shall preserve scope and explain recovery. Force shall require separate existing authorization. Users shall verify completion in History and refreshed usage. Desktop shall use a dialog and phone a bottom drawer with reachable actions and focus return.

## Exclusions

No new cleanup provider, new ownership, new permission, host change, byte
guarantee, automatic adoption or change to scheduled admission. Separate
quarantine restore, delete and force-clear confirmations retain their boundaries.
