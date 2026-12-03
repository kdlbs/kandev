---
id: "01-cooperative-shutdown-event"
title: "Deliver cooperative shutdown to console-less children"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-DESKTOP-DESKTOP-TAURI-APP-001
acceptance_criteria:
  - AC-DESKTOP-DESKTOP-TAURI-APP-001.18
system_design:
  - ../../specs/desktop/system-design/windows-cooperative-shutdown.md
---

# Task 01: Deliver cooperative shutdown to console-less children

## Summary

Let the desktop shell and the launcher request a normal stop from a
console-less Windows child, so the backend runs its ordered teardown instead of
being force-killed after `taskkill /T` fails. The launcher also tracks each
managed Windows child tree until cleanup confirms that all descendants have
exited.

## In scope

- `internal/common/winproc` adds `ListenForShutdown` (all platforms) and the
  Windows-only `RequestShutdown` over a per-PID named event.
- The launcher's signal handler and the backend's startup signal controller
  register the listener beside their existing OS signals and release it on
  teardown.
- The launcher's Windows `terminateManagedProcess` and the shell's Windows
  `request_graceful_child_shutdown` set the event first and keep their existing
  `taskkill /T` request when it is unavailable.
- The launcher starts each managed Windows child suspended, assigns it to a
  kill-on-close Job Object, then resumes it. It terminates and waits for any
  remaining job members after the root exits.

## Out of scope

Grace deadlines, second-signal handling, Unix and macOS signaling, the
development `make` wrapper's cooperative event path, and taskkill output
localization.

## Acceptance

1. A console-less child running the launcher signal handler exits cleanly after
   the launcher's graceful stop request, without forced cleanup.
2. The backend startup signal controller treats the request as its first signal
   and cancels startup; a request after a console signal does not force exit;
   when the request comes first, the OS signal from the same Ctrl+C does not
   force exit but a further one does; after release, a request fails so callers
   fall back.
3. The shell's `terminate_child_with_timeout` stops a console-less child that
   registered the event with a clean exit.
4. A managed Windows child belongs to a Job Object before it can start. After
   its root exits, the launcher waits for the job to become empty and reports a
   failure if it cannot confirm cleanup.

## Verification

- `TestSupervisorShutdownAdmission` covers both process-start/shutdown orders.
- `TestFinishGracefulShutdownReportsDescendantCleanup` covers an empty tree, a
  terminated descendant, and a tree-status failure.
- `TestWindowsManagedProcessTreeCleanupWaitsForDescendantsAfterRootExit`
  covers a live descendant after its root exits.

## Results

- Passed: `cd apps/backend && go test -trimpath -run '^(TestSupervisorShutdownAdmission|TestFinishGracefulShutdownReportsDescendantCleanup|TestManagedProcessKillSignalsOnlyRootBeforeForceKill|TestManagedProcessKillTargetsBackendPIDFile)$' ./internal/launcher`.
- The Windows native test remains for CI. The local `GOOS=windows` cross-build
  stops in the untouched SQLite repository package because its CGO-disabled
  build does not define `sqlite3.Error` or `sqlite3.ErrConstraintUnique`; this
  environment has no MinGW compiler.

## Files likely touched

- `apps/backend/internal/common/winproc/shutdown_windows.go` (new)
- `apps/backend/internal/common/winproc/shutdown_name.go` (new)
- `apps/backend/internal/common/winproc/shutdown_pairing.go` (new)
- `.github/workflows/backend-tests.yml`
- `apps/backend/internal/common/winproc/shutdown_other.go` (new)
- `apps/backend/internal/common/winproc/lifecycle_windows.go`
- `apps/backend/internal/launcher/managed_start_windows.go` (new)
- `apps/backend/internal/launcher/process.go`
- `apps/backend/internal/launcher/process_admission_test.go` (new)
- `apps/backend/internal/launcher/process_tree_test.go` (new)
- `apps/backend/internal/launcher/process_group_windows.go`
- `apps/backend/internal/launcher/process_group_windows_test.go`
- `apps/backend/internal/backendapp/startup.go`
- `apps/backend/internal/backendapp/startup_shutdown_windows_test.go` (new)
- `apps/desktop/src-tauri/src/backend.rs`
- `apps/desktop/src-tauri/src/windows_shutdown.rs` (new)
- `docs/specs/desktop/requirements/desktop-tauri-app.md`
- `docs/specs/desktop/system-design/desktop-tauri-app.md`
- `docs/specs/desktop/system-design/windows-cooperative-shutdown.md` (new)

## Dependencies

None.

## Inputs

- [Owning requirement](../../specs/desktop/requirements/desktop-tauri-app.md)
- [Owning design](../../specs/desktop/system-design/windows-cooperative-shutdown.md)
- [Plan](plan.md)

## Risks

A sender that creates the event, a repeated request that forces exit, or a
listener that is never released would each break the existing fallback.

## Parallelism

`sequential`
