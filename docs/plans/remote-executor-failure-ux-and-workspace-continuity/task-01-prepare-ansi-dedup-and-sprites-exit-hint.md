---
id: "01-prepare-ansi-dedup-and-sprites-exit-hint"
specification_version: 1
title: "Strip ANSI, deduplicate prepare failure output, and improve Sprites exit-137 diagnostics"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-SPRITE-RUNTIME-001
  - REQ-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-006
acceptance_criteria:
  - AC-EXECUTORS-SPRITE-RUNTIME-001.4
  - AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-006.13
  - AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-006.28
system_design:
  - ../../specs/executors/system-design/sprite-runtime.md
  - ../../specs/agents/system-design/session-recovery-failures.md
---

# Task 01: Strip ANSI, deduplicate prepare failure output, and improve Sprites exit-137 diagnostics

## Summary

Eliminate raw `[36m`/`[0m` ANSI sequences and 3x log duplication in `Environment setup failed` panels, surface a concise `SIGKILL` (possible OOM) hint when a Sprites prepare script exits with status 137, and stop hiding `pnpm install` stderr in `Makefile` `install-web`.

## In scope

- Strip ANSI sequences in `apps/web/components/session/prepare-progress.tsx` for `prepareState.errorMessage`, `step.error`, and `step.warningDetail`.
- Suppress the top-level `prepareState.errorMessage` `<pre>` in `PrepareProgressView` when a visible failed step already renders its `step.error`, avoiding redundant duplication inside the card.
- In `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations.go`, keep the returned prepare script error concise (without embedding the 20-line raw output tail already streamed into `step.Output`), sanitize ANSI if any text is included, and append a safe `SIGKILL` / possible OOM hint when exit status is 137.
- In `Makefile` `install-web`, remove `--silent 2>/dev/null` on `pnpm install` so progress and real errors stream into the prepare step output.

## Out of scope

- Pre-attachment continuity banner suppression or recovery card copy changes (`task-02`).
- Automatic migration of existing user-edited Sprites profile `prepare_script` snapshots.

## Acceptance

- A failed Sprites prepare script emitting ANSI color codes (`\x1b[36m...\x1b[0m`) renders zero raw escape tokens across `step.output`, `step.error`, `step.warningDetail`, and `prepareState.errorMessage`.
- `PrepareProgress` displays the prepare script log once (inside the failed step) and a single concise error line underneath, without repeating the same lines in a top `<pre>` box or inside `step.error`.
- When a Sprites prepare script exits with code `137`, the concise error identifies `exit status 137` and notes that the process was killed (`SIGKILL`, possible out-of-memory), without disclosing secrets or paths.

## ASCII UI preview

Relevant view `UI-01` from [plan.md](plan.md#ascii-ui-preview) (`AC-EXECUTORS-SPRITE-RUNTIME-001.4`, `AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-006.13`, `AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-006.28`):

```text
+--------------------------------------------------+
| [X] Environment setup failed . Sprites.dev       |
|                                    [Hide details]|
| [v] Validate / Create / Policy / Upload / Creds  |
| [X] Running prepare script 3m 12s [-]            |
|   | Cloning 'https://github.com/...'             |
|   | Installing backend dependencies...           |
|   | Downloading dependencies...                  |
|   | Installing web dependencies...               |
|   [prepare script failed: exit status 137        |
|    (killed by SIGKILL, possible OOM)]            |
+--------------------------------------------------+
```

Phone composition uses the same shared `PrepareProgress` component inside the full-height Chat scroll container with wrapping monospace text and zero horizontal overflow (`UI-02`).

## Scenarios

```json
{"version":1,"inputs":["Makefile","apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations.go","apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations_test.go","apps/web/components/session/prepare-progress.tsx","apps/web/components/session/prepare-progress.test.tsx"],"scenarios":[{"id":"sprites-prepare-exit-137-concise-error","ac":["AC-EXECUTORS-SPRITE-RUNTIME-001.4","AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-006.28"],"owner":"01-prepare-ansi-dedup-and-sprites-exit-hint","setup":"Sprites prepare script streams ANSI-colored stdout/stderr and exits with code 137","action":"runPrepareScript returns failure and executor records step error","expected":"error reports exit status 137 with safe SIGKILL/OOM hint, contains no raw ANSI sequences, and does not embed duplicate output tail lines","check":"Go unit test in executor_sprites_operations_test.go","surfaces":[]},{"id":"prepare-progress-ansi-and-dedup","ac":["AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-006.13","AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-006.28"],"owner":"01-prepare-ansi-dedup-and-sprites-exit-hint","setup":"failed prepare state with ANSI sequences in step.output, step.error, step.warningDetail, and prepareState.errorMessage","action":"render PrepareProgress expanded on desktop and phone widths","expected":"all rendered text is ANSI-free and top summary pre is omitted when the failed step already shows step.error; top summary pre still renders when no step carries step.error","check":"Vitest component test in prepare-progress.test.tsx","surfaces":["desktop/prepare-progress","phone/prepare-progress"]}]}
```

## Verification

- `sprites-prepare-exit-137-concise-error`: Go unit test proving `runPrepareScript` returns concise ANSI-free error with exit-137 hint and no duplicated output lines.
- `prepare-progress-ansi-and-dedup`: Vitest regression proving ANSI stripping across `step.output`, `step.error`, `step.warningDetail`, `prepareState.errorMessage`, and deduplication of the top summary box when a failed step already renders its error.

```bash
(cd apps/backend && go test ./internal/agent/runtime/lifecycle -run 'Test.*Sprites.*Prepare|Test.*PrepareScript') && \
(cd apps && pnpm --filter @kandev/web exec vitest run components/session/prepare-progress.test.tsx)
```

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations_test.go`
- `apps/web/components/session/prepare-progress.tsx`
- `apps/web/components/session/prepare-progress.test.tsx`
- `Makefile`

## Dependencies

None.

## Risks

- Other callers expecting prepare script output in error strings (e.g., unit tests asserting substring matches on `prepare script failed`) may need their assertions updated to check `step.Output` instead of duplicated error lines.

## Parallelism

`sequential`

## Inputs

- `docs/specs/executors/requirements/sprite-runtime.md` (`AC-EXECUTORS-SPRITE-RUNTIME-001.4`)
- `docs/specs/agents/requirements/session-recovery-failures.md` (`AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-006.13`, `.28`)
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations.go`
- `apps/web/components/session/prepare-progress.tsx`

## Results

Implemented.

- Added `internal/agent/runtime/lifecycle/prepare_output.go` with ANSI stripping and concise prepare-script error formatting; exit status `137` now reports `(killed by SIGKILL, possible OOM)` without appending the duplicated output tail. Sprites prepare errors use the shared formatter, and the wrapper preserves the error chain (`Unwrap`) so `context.Canceled`, `context.DeadlineExceeded`, and Sprite exit errors remain detectable.
- `Makefile` `install-web` no longer redirects `pnpm install` stderr to `/dev/null`.
- `PrepareProgress` strips ANSI from `step.output`, `step.error`, `step.warningDetail`, and `prepareState.errorMessage`, and suppresses the top failure summary `<pre>` when a visible failed step already renders its own error.
- Extended Go (`prepare_output_test.go` and Sprites prepare tests) and Vitest (`prepare-progress.test.tsx`) coverage.
- Task 06 integration also wired session hydration to backfill `prepareProgress` from the active session's full `prepare_result` metadata on cold load (`lib/state/hydration/hydrator.ts` + tests), so remote prepare failures render after navigation/reload.

Verification:

- `(cd apps/backend && go test ./internal/agent/runtime/lifecycle -run 'Test.*Prepare|Test.*Sprites' -count=1)` -> passed (32.2s).
- `(cd apps && pnpm --filter @kandev/web exec vitest run components/session/prepare-progress.test.tsx)` -> passed.
- `(cd apps/web && pnpm exec tsrs --noEmit --fast)` and touched-file `oxlint --deny-warnings` -> passed.
