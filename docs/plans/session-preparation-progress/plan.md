---
created: 2026-12-23
status: active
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
recorder in `manager_launch.go` and keep it active through lifecycle handoff.
Stream bounded measurements and redacted clone diagnostics through the existing
prepare path. Start worktree creation after refresh and reuse checks. Give
unsupported on-demand filtering a bounded failure code and Standard-mode
recovery copy. Persist the terminal result before finishing the attempt marker;
only restore active stages while the attempt remains authoritative. Unmeasured
providers and older payloads retain text-only status.

## ASCII UI preview

UI-01: Task chat on first open, then transfer, failure or success. Illustrative
copy and values; one updating row and visible stage are required for 001.1-3.

```text
Before: [no preparation row during initial clone]
Desktop
  (...) Preparing environment
  (...) Cloning repository   42%  18 MiB   [Show details]
  (...) Creating worktree                  [Show details]
  (!)   Clone failed: check GitHub access
  (!)   This Git server does not support on-demand downloads.
        Set this repository to Standard and retry.
  (ok)  Environment prepared               [Show details]
Phone
  (...) Cloning repository
        42%  18 MiB
        [Show details]
  (...) Creating worktree
        [Show details]
  (!)   Clone failed:
        Check GitHub access
  (!)   On-demand downloads are unsupported.
        Set this repository to Standard and retry.
```

States replace one another, not a new feed. Task chat owns scrolling and safe
areas. Wrap metrics on phones; keep details keyboard and touch accessible.

## Tests

001.1-3: `TestSessionPreparationProgress` in `clone_test.go` and
`event_handlers_prepare_test.go`; reconnect ordering in
`session-environment-sync.test.ts`, retry ordering in
`executor-prepare.test.ts`, and stale-stage rendering in
`prepare-progress-stale-state.test.tsx`.

## E2E tests

001.1-3: `session-preparation.spec.ts` (chromium) and
`mobile-session-preparation.spec.ts` (mobile-chrome) exercise UI-01.

## Work orders

- [ ] [Task 01: Show launch progress](task-01-launch-progress.md)

## Verification results

Confirmed that enabling progress preserves on-demand filter rejection and
does not publish an incompatible checkout cache.

Passed focused Go, Vitest, typecheck, localization, desktop host and Docker
mobile browser journeys. The work order records fixtures, rendered evidence and recovery.
Review corrections keep repository observation live through lifecycle handoff,
start worktree progress after refresh/reuse checks, and provide filter-specific
recovery guidance. The final review fixup stores outcomes before finishing
attempt markers and suppresses stale running stages when the session is ready
or terminal; see the work order for current verification evidence.
The failed `9912c69c` PR check snapshot is historical; the fixup's remote CI
and review state will be determined from the pushed head. The implementation
handoff is blocked because this PR combines changes owned by the sibling plan
that are outside this package's declared inputs; no completion signal was sent.

## Risks

Late subscribers, chunked Git output, stale terminal events and leaking raw
stderr. Reproduce with a gated clone and deterministic failure, not sleeps.
