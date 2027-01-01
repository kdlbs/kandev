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
and [delivery plan](../../../plans/go-build-capacity/plan.md) cover both layouts. See the [cleanup feedback follow-up](../../../plans/storage-cleanup-feedback/plan.md).

## Requirements

### REQ-SYSTEM-PAGE-STORAGE-CONTROLS-001: Storage at a glance

#### Acceptance criteria

- **AC-SYSTEM-PAGE-STORAGE-CONTROLS-001.1:** On Settings > System > Storage, operators shall see Analyze and Review cleanup, main and distinct temporary volume usage and free space, latest cleanup outcome with History, and automatic cleanup status before detailed controls. At 1440 by 900 the reference state shall fit all six collapsed rule summaries. At 390 by 844 the same state shall show both volumes, last outcome and scheduling controls in the first viewport.
- **AC-SYSTEM-PAGE-STORAGE-CONTROLS-001.2:** Users shall reach full analysis through All disk usage, see partial, stale, unavailable and loading states independently and distinguish no prior run, incomplete progress and real failures. An analysis shall never delete data or replace the last cleanup outcome. History, quarantine recovery, Office retention when available and existing direct links shall remain usable.
- **AC-SYSTEM-PAGE-STORAGE-CONTROLS-001.3:** After a successful Go-only run with measured zero removal, including a run confirmed with an unknown estimate, the latest outcome shall state that the Go cache freed 0 GB. The outcome, History and All disk usage shall show the same factual comparison for the same run when a complete, unchanged measurement at or below its original trigger is available. Omit unsupported comparisons. Never infer why a pass stopped, hide a failure or present Go bytes as a mixed-run total.

### REQ-SYSTEM-PAGE-STORAGE-CONTROLS-002: Automatic cleanup and resource rules

#### Acceptance criteria

- **AC-SYSTEM-PAGE-STORAGE-CONTROLS-002.1:** Users shall see one scheduling switch and Conservative, Balanced, Aggressive and Custom choices with a plain-language schedule summary. Presets shall change only timing and retention drafts. Save shall survive reload, Reset shall restore saved values and unmatched schedules shall open as Custom. Merely viewing settings or selecting a preset shall never grant cleanup permissions or start a run.
- **AC-SYSTEM-PAGE-STORAGE-CONTROLS-002.2:** Users shall expand individual Go build cache, task workspace, Docker, workspace dependency, temporary file and quarantine summaries. Preserve all existing controls, help, consent and recovery paths. The Go row shall distinguish usage, trigger and retention goal, explain permanent deletion and active-build risk, and reveal external cache adoption under Advanced options.
- **AC-SYSTEM-PAGE-STORAGE-CONTROLS-002.3:** Both layouts shall support keyboard and touch, localized labels, visible focus, announced disclosure state and changing values without losing a draft. Invalid changes shall identify the field, reveal its section and prevent saving. Phone controls shall have at least 44 CSS pixel touch targets without horizontal page scrolling.
- **AC-SYSTEM-PAGE-STORAGE-CONTROLS-002.4:** Each expanded rule shall visibly inset its controls behind a subtle leading border on desktop and phone. Headers shall stay aligned and collapsing shall remove the inset without losing unsaved values. Each switch shall show one aligned track in both states. Keep the Go risk warning beside its setting. Long cache paths and localized rule summaries shall wrap without clipping at 320 CSS pixels. Show short numeric controls beside their labels when space permits. Invalid thresholds shall replace the derived goal with the validation message until corrected. Keep folder names available on demand before dependency cleanup.

### REQ-SYSTEM-PAGE-STORAGE-CONTROLS-003: Review before manual cleanup

#### Acceptance criteria

- **AC-SYSTEM-PAGE-STORAGE-CONTROLS-003.1:** Global and resource cleanup actions shall open a review with selectable scopes, estimates or the reason none exists, and a distinction between permanent removal and quarantine. Pending policy edits shall require Save or Reset first. Closing, cancelling, clearing the selection or lacking authority shall never start cleanup.
- **AC-SYSTEM-PAGE-STORAGE-CONTROLS-003.2:** Clean selected shall submit only the confirmed resources once. Busy, permission, failure and partial outcomes shall preserve scope and explain recovery. Force shall require separate existing authorization. Users shall verify completion in History and refreshed usage. Desktop shall use a dialog and phone a bottom drawer with reachable actions and focus return.
- **AC-SYSTEM-PAGE-STORAGE-CONTROLS-003.3:** Global review and the Go rule shall keep a fresh owned cache at or below its saved trigger disabled and label it Within limit with eligible size and trigger. Above it, preserve the estimate and confirmation. Stale or incomplete estimates shall remain selectable as Not measured subject to existing permissions and confirmation; unsupported scopes shall be labeled No estimate. Fresh ownership denial shall block selection. Reconcile editable selections after each overview refresh, removing scopes that became unavailable and disabling submission when none remain. Recheck latest options before regular and forced dispatch; a fresh denial shall invalidate any prior busy approval. Never submit a disabled scope.

## Exclusions

No new cleanup provider, new ownership, new permission, host change, byte
guarantee, automatic adoption or change to scheduled admission. The draft
[storage cleanup reliability](storage-cleanup-reliability.md) lets a save select
the detected Go cache. Separate
quarantine restore, delete and force-clear confirmations retain their boundaries.
