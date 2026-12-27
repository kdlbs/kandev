---
status: draft
system: costs
created: 2026-11-01
owners:
  - kandev
---

# Usage History Import Requirements

## Overview

People who already use Kandev have months of agent work in local transcripts.
This capability lets them bring that usage into [Retained Usage History](usage-history.md) from the Session Cost plugin settings, and shows how the import is progressing.
It also makes sure one session that cannot be measured safely never stops the others from being measured.
The costs system owns this contract because it owns which sessions may contribute retained usage. The plugin supplies the source reads and settings surface.

## Terminology

- **Existing session:** A session whose row was created before retained usage capture was available.
- **Eligible session:** A session the Host authorizes for source collection.
- **Ineligible session:** A session the Host reports as unknown or mixed, so its transcript totals could include work outside its scope.
- **All-time step:** The first import step, which saves undated lifetime totals.
- **Daily step:** The second import step, which saves usage for each source day.
- **Active day:** A source day inside at least one eligible session's known date range.

## Requirements

### REQ-COSTS-USAGE-IMPORT-001: Existing session eligibility

**Intent:** Existing sessions can be imported without weakening source safety.

#### Acceptance criteria

- **AC-COSTS-USAGE-IMPORT-001.1:** When an upgrade completes, an existing session with a recorded transcript ID and no unsafe evidence shall become eligible without user action.
- **AC-COSTS-USAGE-IMPORT-001.2:** When a session is forked, its transcript ID is used in another workspace or organization, or its task has a recorded transfer, the session shall stay ineligible.
- **AC-COSTS-USAGE-IMPORT-001.3:** When a session has no recorded transcript ID, the session shall stay ineligible.
- **AC-COSTS-USAGE-IMPORT-001.4:** When an existing session becomes eligible, its actor attribution shall stay unknown unless execution or turn evidence proves it.
- **AC-COSTS-USAGE-IMPORT-001.5:** When eligibility adoption is interrupted, it shall resume without duplicate evidence, and it shall not walk all sessions again after it has completed.
- **AC-COSTS-USAGE-IMPORT-001.6:** When a workspace or organization is being erased or has been erased, adoption shall not create evidence for it.
- **AC-COSTS-USAGE-IMPORT-001.7:** When a task is archived, its sessions shall follow the same eligibility rules as sessions of an unarchived task.

### REQ-COSTS-USAGE-IMPORT-002: Two-step import

**Intent:** Users get all-time totals early, then daily charts without counting usage twice.

#### Acceptance criteria

- **AC-COSTS-USAGE-IMPORT-002.1:** When a user starts an import, the all-time step shall publish lifetime results before applying daily results from the same authorized source snapshot.
- **AC-COSTS-USAGE-IMPORT-002.2:** When the all-time step completes, imported sessions shall contribute to all-time totals and stay outside dated charts until daily usage exists.
- **AC-COSTS-USAGE-IMPORT-002.3:** During the daily step, one uninterrupted run shall apply each active day once across matching sessions without rescanning the history for each date.
- **AC-COSTS-USAGE-IMPORT-002.4:** When both steps have saved usage for a session, its accepted usage shall contribute once to totals, and a partial daily result shall not reduce a fuller lifetime total.
- **AC-COSTS-USAGE-IMPORT-002.5:** When a completed import runs again over unchanged transcripts, retained totals shall not change and no observation revision shall increase.
- **AC-COSTS-USAGE-IMPORT-002.6:** When a source report contains rows for sessions outside the workspace's eligible sessions, those rows shall not be saved for that workspace.
- **AC-COSTS-USAGE-IMPORT-002.7:** A cold import shall have a bounded, cancellable source read independent of the interactive timeout. The user shall still be able to check progress and collect new usage during a backfill.
- **AC-COSTS-USAGE-IMPORT-002.8:** When statistics collection is disabled, starting an import shall be refused with guidance to enable it, and a running import shall stop with a resumable disabled status.

### REQ-COSTS-USAGE-IMPORT-003: Import progress

**Intent:** Users can tell what the import is doing, how far it has got, and what it could not import.

#### Acceptance criteria

- **AC-COSTS-USAGE-IMPORT-003.1:** While an import is active, the settings card shall show the current step and, during the daily step, completed and total active days and the source day in progress.
- **AC-COSTS-USAGE-IMPORT-003.2:** When the all-time step has finished, the settings card shall show counts of sessions found, imported, without a local transcript, and skipped as ineligible.
- **AC-COSTS-USAGE-IMPORT-003.3:** When at least three active days have completed in the current run, the settings card shall show an estimated time remaining. Before that, it shall show no estimate.
- **AC-COSTS-USAGE-IMPORT-003.4:** When a user leaves the settings page and returns, the card shall show the current status of the selected workspace's import, and the import shall not depend on the page staying open.
- **AC-COSTS-USAGE-IMPORT-003.5:** Desktop and phone layouts shall expose the same status, counts, and actions. The progress bar shall expose its current and maximum values to assistive technology.
- **AC-COSTS-USAGE-IMPORT-003.6:** When an import is queued, the card shall say it is waiting for another import and shall not reveal which workspace is ahead of it.
- **AC-COSTS-USAGE-IMPORT-003.7:** When sessions cannot be imported, the completed status shall keep them as labelled counts and shall not describe the import as covering all history.
- **AC-COSTS-USAGE-IMPORT-003.8:** After an unchanged repeat import, verified unchanged sessions shall be identified as already current or included in a clearly labelled successful count. Only proven source ineligibility shall be labelled unsafe. Missing transcripts, read failures and changed permissions shall remain distinct.
- **AC-COSTS-USAGE-IMPORT-003.9:** Before starting, the user shall see which authorized workspace is selected and how to enable disabled collection. The card shall show available workspace names, localized dates and useful recovery actions on phone and desktop. A conflict shall never appear as an unexplained HTTP code.

### REQ-COSTS-USAGE-IMPORT-004: Interruption and concurrency

**Intent:** A long import survives restarts and never interferes with another workspace.

#### Acceptance criteria

- **AC-COSTS-USAGE-IMPORT-004.1:** When the plugin restarts with an import running, queued, or preparing, and collection is enabled, the import shall resume from its last saved position without user action.
- **AC-COSTS-USAGE-IMPORT-004.2:** Only an explicit user cancellation shall produce the cancelled status. A plugin or Host shutdown shall not.
- **AC-COSTS-USAGE-IMPORT-004.3:** When a user starts an import while another workspace's import is active, the new import shall be queued in start order and the active import shall continue.
- **AC-COSTS-USAGE-IMPORT-004.4:** When the source read or the same daily step fails three times in a row, the import shall stop with a failed status, keep its position, and offer Resume, which continues from the failed step.
- **AC-COSTS-USAGE-IMPORT-004.5:** When the import worker stops for any reason other than process exit, the persisted status shall not stay running or preparing.
- **AC-COSTS-USAGE-IMPORT-004.6:** When access to the workspace is lost or the workspace is erased, the import checkpoint shall be discarded, and its progress shall not be shown.

### REQ-COSTS-USAGE-IMPORT-005: Per-session isolation

**Intent:** One ineligible session affects only itself.

#### Acceptance criteria

- **AC-COSTS-USAGE-IMPORT-005.1:** When background collection includes an ineligible session, it shall skip that session and collect the eligible sessions in the same pass.
- **AC-COSTS-USAGE-IMPORT-005.2:** When a skipped session later becomes eligible while still active, a later collection pass shall collect it.
- **AC-COSTS-USAGE-IMPORT-005.3:** When an import includes an ineligible session, it shall count that session as skipped and continue, and it shall not ask the user to upgrade Kandev.
- **AC-COSTS-USAGE-IMPORT-005.4:** When a user opens cost details for an eligible existing session with collection disabled, the composer shall show live cost as it did before retained usage.
- **AC-COSTS-USAGE-IMPORT-005.5:** When a user opens cost details for an ineligible session, the composer shall state that its cost cannot be attributed safely, and it shall not ask the user to upgrade Kandev.
- **AC-COSTS-USAGE-IMPORT-005.6:** When a Host read fails transiently during collection, that pass shall stop without losing saved work, and the next pass shall retry.
- **AC-COSTS-USAGE-IMPORT-005.7:** Compatibility guidance in the import settings card shall name both prerequisites for retained usage: a compatible Kandev version and the Usage history toggle. The composer shall show this guidance only if its Host also lacks live cost support.
- **AC-COSTS-USAGE-IMPORT-005.8:** With Usage history off, users shall see live estimated cost and token totals for an eligible local session and be able to refresh them from the desktop and phone composer. This applies with Collect statistics on or off.
- **AC-COSTS-USAGE-IMPORT-005.9:** With Usage history off, only an authenticated viewer of the current session shall receive live cost for a transcript attributable to that session. A forked or transferred session, or a transcript with known cross-scope use or erasure, shall show the existing safe-attribution state.
- **AC-COSTS-USAGE-IMPORT-005.10:** With Usage history off, live cost shall leave saved usage intact. Saved usage, background collection, and historical import shall remain unavailable, including when a previously enabled collector or interrupted import exists.

### REQ-COSTS-USAGE-IMPORT-006: Collection without backfill

**Intent:** Users can start saving current usage without reading months of unrelated history.

#### Acceptance criteria

- **AC-COSTS-USAGE-IMPORT-006.1:** With both prerequisites enabled, collection shall include new and already active eligible sessions without requiring an import. Previously closed sessions shall stay outside automatic collection. An open session may contribute its lifetime total, with daily coverage starting on its first collected source day.
- **AC-COSTS-USAGE-IMPORT-006.2:** At the default five-minute interval, automatic collection shall read usage only for new or changed eligible sources. Idle and waiting sessions shall resume on activity. Completion shall trigger a prompt final read and a delayed retry for late usage.
- **AC-COSTS-USAGE-IMPORT-006.3:** Disabling collection shall stop scheduled reads and writes. Enabling it again or upgrading shall preserve accepted totals and prior coverage without silently importing closed sessions from a gap.
- **AC-COSTS-USAGE-IMPORT-006.4:** An explicit import shall obtain lifetime and daily aggregates in one source pass over the selected eligible history. A later import shall fill missing coverage without duplicating live usage or replacing newer totals with stale results.
- **AC-COSTS-USAGE-IMPORT-006.5:** Every 24 hours collection shall check the most recent seven source dates within authorized coverage. Every seven days it shall also check previously imported history. With no import, no historical sweep shall run. Unchanged checks shall avoid transcript parsing and observation revisions.
- **AC-COSTS-USAGE-IMPORT-006.6:** Reconciliation shall recover missed changes after restart and retry missing or unreadable sources without treating them as zero usage. It shall respect erasure and revoked access. Only an explicit user action may request a full rebuild.
- **AC-COSTS-USAGE-IMPORT-006.7:** Desktop and phone settings shall distinguish the collection start, imported coverage and last successful synchronization and reconciliation. Users shall be able to import later and reconcile existing coverage on demand without extending it. Missing or partial coverage shall remain visible.

## Out of scope

- Reading transcripts from remote SSH or container executors.
- Reconstructing usage for tasks or sessions deleted before the upgrade, or for transcripts that no longer exist.
- A single action that imports every workspace.
- Showing a session-count preview before the user starts an import.
- Assigning historical usage to a user without execution or turn evidence.

## Implementation Plans

- [Imported usage reporting and incremental collection](../../../plans/usage-import-reporting/plan.md)

- [Usage History Import package](../../../plans/usage-history-import/plan.md)
- [Live Session Cost with Usage History off](../../../plans/session-cost-live-without-history/plan.md)
- [System design](../system-design/usage-history-import.md)
