---
created: 2026-12-31
status: done
requirements:
  - REQ-SYSTEM-PAGE-CLEANUP-RELIABILITY-001
  - REQ-SYSTEM-PAGE-CLEANUP-RELIABILITY-002
  - REQ-SYSTEM-PAGE-CLEANUP-RELIABILITY-003
  - REQ-SYSTEM-PAGE-CLEANUP-RELIABILITY-004
  - REQ-SYSTEM-PAGE-CLEANUP-RELIABILITY-005
system_design:
  - ../../specs/system-page/system-design/storage-cleanup-reliability.md
legacy_specs: []
---

# Implementation Plan: Reliable storage cleanup

## Overview

Make the first storage cleanup work without expert steps and explain its result.
The [requirements](../../specs/system-page/requirements/storage-cleanup-reliability.md) cover the detected Go cache, cleanup that finishes,
plain results, dependable saving and readable temporary folder results.

On December 31, 2026 a first cleanup stopped at 100,000 of 125,448 cache entries
and freed nothing. The next one freed 30.5 GB, then stopped at one changed file.
The review called it failed. A settings save was stored after 7.8 seconds, but
the read after it was rejected and the page reported an error.

## Scope

### In scope

- Go cache detection, cleanup passes, results, review, saving and temporary folder results.
- Desktop, phone, all supported locales and the public operations guide.

### Out of scope

- The persistence health policy, delivered as a separate change.
- The cause of slow database writes.
- New schedules, automatic adoption and cleanup of unowned files.
- Publication is deferred to the assigned PR step.

## Technical approach

**Cleanup.** A changed file is skipped, because the fixed plan can then only
delete less. A manual cleanup repeats the existing bounded pass and proves
ownership each time.

**Detected cache.** The server offers the path Go uses. Saving sends that exact
path back, and the server detects it again before storing it. See the
[ADR](../../decisions/2026-12-31-detected-go-cache-default.md).

**Results.** One summary serves the job, latest outcome and History.

**Saving.** Only the rejection that comes before the handler is repeated.

**Temporary folders.** The scan returns codes and counts beside the old warnings.

## UI mocks

The before views follow the current components and the reported screens. The approved mocks are kept locally in the task workspace and are not part of the
change.

- UI-01: Desktop Go cache rule, for 001.1 to 001.3.
- UI-02: Phone Go cache rule, for 001.1 to 001.3.
- UI-03: Desktop review after cleanup, for 003.1 to 003.3.
- UI-04: Phone review after cleanup, for 003.1 to 003.3.
- UI-05: Desktop disk usage, for 005.2 to 005.5.
- UI-06: Phone disk usage, for 005.2 to 005.5.
- UI-07: Saving on desktop and phone, for 004.1 to 004.3.
- UI-08: Review sizes and History, for 003.2, 003.4 and 003.5.

The phone uses the page for rules and the existing bottom drawer for the review.
Row order, visible notes and actions are required. Names, sizes and paths are illustrative.

## Tests

| Criterion | Evidence                                                               |
| --------- | ---------------------------------------------------------------------- |
| 001       | gocache, handler, settings and operations tests, rule component tests  |
| 002       | gocache tests with race detection, including the existing safety tests |
| 003       | run summary, history, review option and settings component tests       |
| 004       | storage hook tests with fake timers                                    |
| 005       | filescan and tempstore tests, overview component tests                 |

## E2E tests

| Criterion          | Test                                                                                                              |
| ------------------ | ----------------------------------------------------------------------------------------------------------------- |
| 001, 002, 003, 004 | `storage-maintenance.spec.ts` (`chromium`) and `mobile-storage-maintenance.spec.ts` (`mobile-chrome`)             |
| 005                | `storage-temporary-folders.spec.ts` (`chromium`) and `mobile-storage-temporary-folders.spec.ts` (`mobile-chrome`) |

## Work orders

- [x] [Task 01: Let one cleanup finish](task-01-finish-cleanup.md)
- [x] [Task 02: Use the detected Go cache](task-02-detected-go-cache.md)
- [x] [Task 03: Make temporary folder results readable](task-03-temporary-folder-results.md)
- [x] [Task 04: Save through a short database delay](task-04-dependable-saving.md)
- [x] [Task 05: Show results and the next step](task-05-plain-results.md)
- [x] [Task 06: Check the whole storage journey](task-06-storage-journeys.md)

Order: 01 and 03 can start first. Task 04 follows task 03; then 02, 05 and 06.

## Verification results

Review and QA checks pass on the final source: storage packages with race
detection, 411 focused web tests, typecheck, lint, i18n checks, and the storage
E2E specs on desktop (28) and phone (27).

## Risks

- The detected cache is shared with Go tools outside Kandev. The visible note and
  the separate Kandev cache are the protection.
- More cleanup per click means longer work. The five minute limit, cancellation
  and the gate between passes keep it bounded.
- Tasks 02 to 05 change the same locale files.

## Decisions

- 2027-01-01, Review and QA: Task 06 Results reached the size limit. Earlier
  attempts keep their ID, revision, digest, observation, evidence and verdict.
  Their per-screen capture notes moved to the private run file
  `review-qa/task-06-results-before-compaction.md`, SHA-256
  `3e026a2d171165ee6e95655d67fddcdc84e93a010a5c9319b41c65a07267b668`.
