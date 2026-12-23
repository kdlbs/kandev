---
created: 2026-12-23
status: implemented
requirements:
  - REQ-TASKS-SESSION-PREPARATION-PROGRESS-001
system_design:
  - ../../specs/tasks/system-design/session-preparation-progress.md
legacy_specs: []
---
# Implementation Plan: Show preparation before checkout

## Overview

First-use repository materialization occupied about 50 seconds before lifecycle
preparation began. Extend the existing task row across that gap in one vertical
pass, independent of credential routing.

## Scope

### In scope

Early stage events, real clone measurements, replay, failure and retry on both layouts.

### Out of scope

Partial clones, time estimates, new retry controls and changing Git failure
policy. Publication is deferred to the assigned PR step.

## Technical approach

Start one attempt before `executor_resume.go` resolves repositories; reuse the
recorder in `manager_launch.go`. Stream only bounded measurements from
`repoclone/clone.go` through the existing prepare payload. Restore a safe
stage from session metadata without a migration. Render through `PrepareProgress`.
Unmeasured providers and older payloads retain text-only status.

## ASCII UI preview

UI-01: Task chat on first open, then transfer, failure or success. Illustrative
copy and values; one updating row and visible stage are required for 001.1-3.

```text
Before: [no preparation row during initial clone]
Desktop
  (...) Preparing environment
  (...) Cloning repository   42%  18 MiB   [Show details]
  (!)   Clone failed: check GitHub access
  (ok)  Environment prepared               [Show details]
Phone
  (...) Cloning repository
        42%  18 MiB
        [Show details]
  (!)   Clone failed:
        Check GitHub access
```

States replace one another, not a new feed. Task chat owns scrolling and safe
areas. Wrap metrics on phones; keep details keyboard and touch accessible.

## Tests

001.1-3: `TestSessionPreparationProgress` in `clone_test.go` and
`event_handlers_prepare_test.go`; stale ordering in `executor-prepare.test.ts`
and empty chat in `prepare-progress.test.tsx`.

## E2E tests

001.1-3: `session-preparation.spec.ts` (chromium) and
`mobile-session-preparation.spec.ts` (mobile-chrome) exercise UI-01.

## Work orders

- [x] [Task 01: Show launch progress](task-01-launch-progress.md)

## Verification results

Confirmed that enabling progress preserves on-demand filter rejection and
does not publish an incompatible checkout cache.

Passed focused Go, Vitest, typecheck, localization and both host browser
journeys. The work order records fixtures, rendered evidence and recovery.

## Risks

Late subscribers, chunked Git output, stale terminal events and leaking raw
stderr. Reproduce with a gated clone and deterministic failure, not sleeps.
