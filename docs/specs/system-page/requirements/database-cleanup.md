---
status: active
system: system-page
created: 2026-12-17
owners:
  - kandev
---

# Database cleanup requirements

## Overview

System page owns the maintenance journey from storage inspection to disk recovery. As an administrator I want to remove old details while retaining the complete usage history for future reporting. [Costs](../../costs/requirements/usage-history.md) owns measurement semantics and read permissions.

On adoption this replaces the separate operator controls in [tool retention](tool-payload-retention.md) and [archived retention](archived-data-retention.md). Their eligibility and preservation rules continue under the selected scope.

## Terminology

Cleanup removes eligible detail. Shrink rebuilds the database file. Reusable pages remain allocated until reclaimed. A preview is an estimate for a specific selection and time.

## Requirements

### REQ-SYSTEM-PAGE-DATABASE-CLEANUP-001: Permanent usage preservation

**Intent:** Protect historical accounting even when collection is paused.

#### Acceptance criteria

- **AC-SYSTEM-PAGE-DATABASE-CLEANUP-001.1:** Cleanup shall preserve every recorded event, original session and turn attribution, provider, model, time, token breakdown, reported totals, cost, currency or unit, pricing inputs and completeness. Authorized all-time totals and daily, workspace, session and model breakdowns shall match the same source set exactly, without loss or double counting.
- **AC-SYSTEM-PAGE-DATABASE-CLEANUP-001.2:** The service shall skip protected or ambiguous data, preserve conversation text, attachments, task and session identities, summaries and accounting sources, and explain aggregate skip reasons without exposing content. Preserve sole or uncertain accounting evidence even inside removable output and unprojected delivery records.
- **AC-SYSTEM-PAGE-DATABASE-CLEANUP-001.3:** Tool-output cleanup shall remove structured results of recognized read-only GitHub tools under the selected scope and age, and keep the tool row, name, status and title. Results of GitHub write tools, Kandev tools and unrecognized tools shall stay intact. A result that carries usage or cost evidence shall stay intact.
- **AC-SYSTEM-PAGE-DATABASE-CLEANUP-001.4:** A schedule approved before GitHub result removal existed shall keep its original removal rules until an administrator saves the schedule again.

### REQ-SYSTEM-PAGE-DATABASE-CLEANUP-002: Storage and cleanup estimates

**Intent:** Locate the largest eligible categories without double counting.

#### Acceptance criteria

- **AC-SYSTEM-PAGE-DATABASE-CLEANUP-002.1:** Analysis shall leave source data untouched, count each eligible item once and distinguish allocated size, reusable pages, logical removal, external storage and unknown disk savings. Only eligible category totals may contribute to the selected estimate. When the user selects finished or archived work, the same scope shall govern tools and historical diffs, including tasks without tool messages. Wider inactive scope requires explicit selection.
- **AC-SYSTEM-PAGE-DATABASE-CLEANUP-002.2:** The service shall bound work, report partial coverage separately from zero, reject unauthorized access and forbid applying incomplete or unsupported results.
- **AC-SYSTEM-PAGE-DATABASE-CLEANUP-002.3:** A transient slow read during analysis shall allow automatic recovery within the same selection. The recovered estimate shall match an uninterrupted scan of the same data, including counts, skipped reasons and bytes. Previously checked work shall remain visible. Cancellation or persistent inability to advance shall end recovery within bounded work, leave review unavailable and preserve all source data.

### REQ-SYSTEM-PAGE-DATABASE-CLEANUP-003: One-time cleanup and disk reclamation

**Intent:** Run a single reviewed cleanup independently of recurrence.

#### Acceptance criteria

- **AC-SYSTEM-PAGE-DATABASE-CLEANUP-003.1:** One confirmation shall authorize at most one matching run. A failed or unverified requested backup, changed scope or stale preview shall block mutation. The run shall leave recurrence unchanged. No run may admit a newly eligible item or substitute for a reviewed item. Backup capacity shall include all associated Git archives. Reset and restore shall fence outstanding workers and invalidate old approvals before accepting new work.
- **AC-SYSTEM-PAGE-DATABASE-CLEANUP-003.2:** The service shall preserve committed progress, stop new batches, recheck free space and report cleanup and shrink independently with measured file sizes. Retrying shrink alone shall never repeat deletion.
- **AC-SYSTEM-PAGE-DATABASE-CLEANUP-003.3:** A requested backup shall include recoverable Git history from a surviving repository even when the local history directory has never existed. If staging or verification fails, the run shall stop before deletion and leave no partial backup or side file.
- **AC-SYSTEM-PAGE-DATABASE-CLEANUP-003.4:** A requested backup shall cover every retained turn regardless of repository size or turn count, storing content shared by turns of one repository once. A turn whose Git content was already missing before the backup shall not block it. The result shall state how many turns could not be included. Content that exists but cannot be copied or verified shall still block deletion.

### REQ-SYSTEM-PAGE-DATABASE-CLEANUP-004: Schedule continuity

**Intent:** Keep existing installations safe through migration.

#### Acceptance criteria

- **AC-SYSTEM-PAGE-DATABASE-CLEANUP-004.1:** Each prior approval shall retain its original scope and cadence until replaced. No duplicate or broader cleanup shall run. New schedules shall default off and changing a one-time draft shall leave them untouched. After adoption previous controls shall remain readable and refuse changes with a conflict directing administrators to the new settings.
- **AC-SYSTEM-PAGE-DATABASE-CLEANUP-004.2:** When every preserved rule is paused, the page shall show one line with their count and a review action. An active preserved rule shall show what it removes and its next check. The page shall never show an empty rule field.

### REQ-SYSTEM-PAGE-DATABASE-CLEANUP-005: Storage and analysis workspace

**Intent:** Give an administrator a single place to understand and preview cleanup.

#### Acceptance criteria

- **AC-SYSTEM-PAGE-DATABASE-CLEANUP-005.1:** The page shall show usable data progressively, preserve draft choices and distinguish unavailable data from zero. It shall show growth since comparable samples, separate recovery copies and expose backup management without automatically deleting copies. Members shall retain read access to sanitized status. Details shall hold source timestamps, WAL, reusable space, recovery copies and the size-warning setting, label logical-only measurements, retain existing database information and maintenance actions according to permissions, and support a local size warning across reloads. Users shall be able to choose task scope and custom ages separately.
- **AC-SYSTEM-PAGE-DATABASE-CLEANUP-005.2:** The page shall show one current result, clearly identify partial progress, reject late responses, disable review until fresh and explain empty, stale and error states with the next action. Both former settings links shall reach the new page.
- **AC-SYSTEM-PAGE-DATABASE-CLEANUP-005.3:** The workspace shall prioritize one current action and keep the selected scope visible through analysis. By default the page shall show only the database and backup sizes, one sentence of purpose, the period, one primary action, the latest outcome in one line and the automatic-cleanup state. Task scope, categories and custom ages shall sit behind one options control whose label shows when they differ from the defaults. Secondary controls shall stay reachable without pushing the current action below old receipts.
- **AC-SYSTEM-PAGE-DATABASE-CLEANUP-005.4:** The page shall omit categories that cannot be selected and never display internal reason codes. Categories that are optional but available shall look enabled.
- **AC-SYSTEM-PAGE-DATABASE-CLEANUP-005.5:** An administrator shall be able to dismiss a finished cleanup result. It shall stay hidden in that browser after a reload, and a different run shall show its own result. A running cleanup and a result that offers a shrink retry shall not be dismissible. Dismissal shall change no cleanup data.
- **AC-SYSTEM-PAGE-DATABASE-CLEANUP-005.6:** The page shall say that options changed only after the user edits them in the current visit.

### REQ-SYSTEM-PAGE-DATABASE-CLEANUP-006: Review, execution and recovery

**Intent:** Make irreversible choices and actual outcomes visible.

#### Acceptance criteria

- **AC-SYSTEM-PAGE-DATABASE-CLEANUP-006.1:** The interface shall disclose scope, permanent losses, protected usage, space needs and backup choice before confirmation. When backup and shrink are both selected, the space check shall subtract the backup from the space left for shrink and warn before the run starts. It shall reconnect to the running job, show phase-specific cancellation and report actual database and net disk changes separately.
- **AC-SYSTEM-PAGE-DATABASE-CLEANUP-006.2:** The page shall retain completed work and expose only safe retries, retire consumed estimates, require separate authorization for schedule changes and prevent unauthorized actions. Desktop and phone shall expose equivalent controls without clipping or obscured focus. The replacement shall preserve legacy navigation, backup access, maintenance confirmations and keyboard tab order across layouts.
- **AC-SYSTEM-PAGE-DATABASE-CLEANUP-006.3:** Review shall lead with the amount removed and what is kept, show one short line per backup and shrink choice, and reveal cutoffs, destination and restore consequences on request. A space problem, a wider scope or a skipped backup shall always be visible. The final action shall stay reachable. Progress shall identify the active phase. The result shall state the effect and cause in one sentence with at most one action, preserve partial counts and keep measurements in expandable details. Failed backup preparation before any cleanup shall explicitly say nothing was removed and must never imply a backup was saved from a disk increase alone.

## Out of scope

Building the statistics page, reconstructing never-recorded data, changing explicit workspace or organization erasure, automated backup deletion, deleting conversations or replacing the existing cost calculation.
