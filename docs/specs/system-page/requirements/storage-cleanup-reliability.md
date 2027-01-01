---
status: active
system: system-page
created: 2026-12-31
owners:
  - kandev
---

# Reliable storage cleanup

## Overview

System page owns storage cleanup and what operators learn from it. A first
cleanup can today stop after one changed file, look like a failure after it
freed space, and print internal error text. The usual Go build cache must be
typed in by hand, and a stored setting can be reported as failed.

This revision builds on [Go cache reclamation](go-cache-reclamation.md),
[Go cache retention](go-cache-retention.md), [storage controls](storage-controls.md)
and [storage maintenance](storage-maintenance.md). Their ownership, permission
and deletion safety rules stay in force. See the
[design](../system-design/storage-cleanup-reliability.md) and
[plan](../../../plans/storage-cleanup-reliability/plan.md).

## Terminology

- **Detected cache:** The folder that Go already uses for builds under the
  account that runs Kandev.
- **Trigger:** The saved size above which Go cleanup starts.
- **Recently used file:** A build file used within the hour before the scan.

## Requirements

### REQ-SYSTEM-PAGE-CLEANUP-RELIABILITY-001: Detected Go cache

**Intent:** Operators manage the cache they already have without typing its path.

#### Acceptance criteria

- **AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-001.1:** While Go cache management is off, no external cache is adopted and no Kandev-managed cache exists, Storage shall show the detected cache path. Turning management on shall select that path in the unsaved draft.
- **AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-001.2:** Before saving, operators shall see the selected path, that older build files there are deleted permanently above the trigger, and that other Go tools on the machine share it. They shall be able to choose a separate Kandev cache instead. Turning management off again shall restore the saved selection.
- **AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-001.3:** Saving shall enable exactly the path that was shown, without typed confirmation. If that path is no longer the detected, usable cache, nothing shall be saved. The operator shall see why, and the draft shall remain.
- **AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-001.4:** Detection shall follow Go's own order: the process setting, Go's saved user setting, then the system default. A missing, disabled, linked or unsafe folder shall not be offered. The Kandev cache shall then be used as before.
- **AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-001.5:** Viewing settings, upgrading, presets, scheduling and agent tools shall never select the detected cache. Management shall stay off by default and existing selections shall not change. Any other external path shall keep its typed confirmation.

### REQ-SYSTEM-PAGE-CLEANUP-RELIABILITY-002: Cleanup that finishes

**Intent:** One confirmed cleanup does the work that is safe to do now.

#### Acceptance criteria

- **AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-002.1:** A file that changed or was used after the scan shall be kept and counted. Cleanup shall continue with the other planned files and shall never delete a file outside its plan.
- **AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-002.2:** A confirmed manual Go cleanup shall continue through bounded passes until it reaches its goal or only protected files remain. It shall stop on cancellation, a real error, a pass without progress, or five minutes.
- **AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-002.3:** A replaced folder, changed mount or changed cache root shall still stop the pass. Later deletion in the same cleanup requires a new scan that proves ownership, containment and the trigger again, with at most three new scans.
- **AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-002.4:** A changed Go cache policy, shutdown or cancellation shall stop work before the next pass. Other operations on the cache shall be able to run between passes. Scheduled cleanup shall keep its existing limits.
- **AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-002.5:** A cleanup that ends at or below the trigger shall succeed. Keeping recently used or changed files shall be reported as information and shall not make a cleanup fail.

### REQ-SYSTEM-PAGE-CLEANUP-RELIABILITY-003: Results in plain words

**Intent:** Operators know what happened and what to do next.

#### Acceptance criteria

- **AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-003.1:** Each finished cleanup shall state the space freed, whether more can be cleaned, and the main reason in plain words. Failed shall appear only when a real error occurred and nothing was removed.
- **AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-003.2:** When more can be cleaned, the review shall offer Continue, which starts one new cleanup of the Go cache only. History shall offer Continue, which opens the review with only the Go cache selected.
- **AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-003.3:** After a cleanup ends, the review shall show its result in place of the choices and the deletion warning. The review, latest outcome and History shall agree about the same cleanup, also after a reload.
- **AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-003.4:** Internal codes, raw messages, long paths and the policy used by the run shall appear only under Technical details, which shall start closed. An unrecognized problem shall have a general explanation there.
- **AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-003.5:** A scope without a fresh measurement shall say Not measured and shall explain that Analyze provides one. A scope that never has an estimate shall say No estimate. Neither shall block an otherwise permitted cleanup.

### REQ-SYSTEM-PAGE-CLEANUP-RELIABILITY-004: Dependable saving

**Intent:** A short database delay does not lose or misreport a choice.

#### Acceptance criteria

- **AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-004.1:** When Kandev reports that persistence is temporarily unavailable, saving storage settings or adopting a cache shall retry automatically for up to about 15 seconds. The draft shall remain and the page shall show that saving continues.
- **AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-004.2:** A change that the server stored shall be shown as saved, even when the following refresh fails.
- **AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-004.3:** If retries end without success, the page shall say that Kandev is busy and the changes are not saved, keep the draft and allow another attempt. Validation, permission and unclear failures shall not be repeated automatically.

### REQ-SYSTEM-PAGE-CLEANUP-RELIABILITY-005: Readable temporary folder results

**Intent:** Normal activity in a temporary folder does not look like a fault.

#### Acceptance criteria

- **AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-005.1:** A file that disappears during a scan shall be ignored. It shall not produce a warning, a skipped count or a partial result.
- **AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-005.2:** Links, sockets and other mounts that the scan leaves out by design shall not alone make a folder partial. Technical details shall state how many entries were left out.
- **AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-005.3:** Unreadable entries shall appear as one localized sentence per kind of problem with a count, such as folders that need permission. Example paths shall appear only under Technical details. An unreachable Docker service shall receive one localized explanation.
- **AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-005.4:** Sizes of temporary entries shall use readable units on desktop and phone.
- **AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-005.5:** Results from an older response shall remain readable. Their raw messages shall appear only under Technical details.

## Exclusions

No new default schedule, automatic adoption, hard disk quota, cleanup of
unowned temporary files, elevated permission or new cleanup provider. Database
delay itself belongs to the
[persistence health contract](../../platform/requirements/postgres-domain-store-parity.md).
