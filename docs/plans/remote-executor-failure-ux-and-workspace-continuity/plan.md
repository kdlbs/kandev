---
created: 2026-12-22
status: done
requirements:
  - REQ-EXECUTORS-SPRITE-RUNTIME-001
  - REQ-EXECUTORS-TASK-STATUS-001
  - REQ-EXECUTORS-OPENCODE-AUTH-001
  - REQ-PLATFORM-REMOTE-CONTINUITY-005
  - REQ-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-006
  - REQ-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-001
  - REQ-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-002
system_design:
  - ../../specs/executors/system-design/sprite-runtime.md
  - ../../specs/executors/system-design/task-status-indicators.md
  - ../../specs/executors/system-design/opencode-v2-credentials.md
  - ../../specs/platform/system-design/remote-executor-continuity.md
  - ../../specs/agents/system-design/session-recovery-failures.md
  - ../../specs/tasks/system-design/additional-session-workspace-reuse.md
legacy_specs: []
---

# Implementation Plan: Remote Executor Failure UX, Task Workspace Continuity, and OpenCode V2 Auth

## Overview

Fix five diagnosed regressions across remote executors (Sprites.dev and shared remote runtimes):

1. Raw ANSI escape codes (`[36m`, `[0m`) and 3x output duplication in `Environment setup failed` cards, plus silent stderr in `Makefile` `install-web` and opaque `exit status 137` messaging.
2. Stacked, contradictory failure UI on fresh pre-attachment failures (false-positive `"Saved messages haven't been checked"` banner with a stray `Resume` button, duplicate transcript `<RecoveryHistory>` row, and contradictory `"restore the workspace in read-only mode"` + `"Workspace restore is unavailable right now."` copy).
3. Disappearing topbar cloud icon (`ExecutorSettingsButton` on desktop, `RemoteCloudTooltip` on mobile) whenever a user switches agent tabs or starts a new agent profile on a remote task.
4. `Files` and `Changes` showing `"Workspace unavailable"` and triggering failed execution respawns when viewing a failed session tab even though a live sibling session owns the shared task environment.
5. Opaque `"destination OpenCode credential inspection failed"` (`Cause: unknown`) when starting OpenCode V2 (`@opencode/cli@2.6.6`) on Sprites with `agent:opencode-acp:files:0` enabled.

Implementation order: work orders `01` through `05` are independent vertical slices (sequential by default), followed by `06` which runs integrated desktop and phone Playwright verification over the combined UI fixes (`01`-`04`).

## Scope

### In scope

- Strip ANSI escape codes from prepare-step errors, top-level prepare failure summaries, and warning details on both backend and frontend, and eliminate 3x output duplication in `PrepareProgress`.
- Surface a safe diagnostic hint for `exit status 137` (`SIGKILL`) in Sprites prepare script errors and stop suppressing `pnpm install` stderr in `Makefile` `install-web`.
- Suppress the remote-continuity `"Saved messages haven't been checked"` banner and stray `Resume` button for all fresh pre-attachment failures (no execution/cursor ever created), while preserving it for genuine post-start interruptions.
- Suppress the redundant transcript `<RecoveryHistory>` row while `SessionRecoveryCard` actively owns that exact failure, and fix contradictory `workspace_restorable === false` and fresh-setup recovery copy across all shipped locales.
- Keep the topbar cloud disclosure mounted during session tab switches and new agent launches by falling back `remoteExecutorType` to the task's `primaryExecutorType`.
- Route read-only workspace operations (`Files`, `cumulative_diff`, `git.commits`, workspace file HTTP reads) to any live canonical sibling execution in the shared `TaskEnvironment` (existential live-sibling rule), and stop short-circuiting `Files`/`Changes` solely because the currently selected session tab is `FAILED`.
- Propagate the final destination session environment into `agentctl` OpenCode V2 credential inspection/import commands, harden stdout parsing against `npx` preamble/notices, preserve safe stage/exit diagnostics, classify credential bootstrap failures into actionable `BootstrapFailure` causes, and include `OPENCODE_API_KEY` in `providerEnvAliases["opencode-acp"]`.

### Out of scope

- Changing Sprites.dev VM sizing, swap, or organization-level Sprite generation selection.
- Migrating existing user-customized Sprites profile `prepare_script` rows automatically.
- Changing OpenCode Go subscription billing behavior or adding a new OAuth broker.
- Adding a task-wide filesystem write lock across concurrent sibling sessions.

## Confirmed root causes

1. **ANSI leaks & 3x duplication:** `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations.go:304,351` embeds raw unstripped `lastLines(outputBuf.String(), spriteOutputMaxLines)` in the returned error (`prepare script failed: %w\n%s`), which is copied into `step.Error` (`executor_sprites.go:552`) and wrapped into `prepareState.errorMessage` (`manager_execution.go:1216`). `apps/web/components/session/prepare-progress.tsx` strips ANSI on `step.output` (line 67) but omits `stripAnsi(...)` on `step.error` (line 108), `step.warningDetail` (line 88), and `prepareState.errorMessage` (line 648), and renders all three simultaneously.
2. **Pre-attachment continuity banner & contradictory copy:** `apps/backend/internal/orchestrator/remote_continuity_projection.go:580-599,663-672` projects `connection="stopped"`, `history_integrity="unverified"`, and `safe_action="resume"` for a brand-new `FAILED` session that never started an execution or delivery stream. `apps/web/components/task/chat/remote-continuity-view.ts:60-63,183` suppresses this banner only for `sprite_controller_*` upload failures (`sprite-controller-recovery.ts`), letting prepare-script and OpenCode bootstrap failures leak through. `action-message-recovery-history.tsx:43-90` still renders a `<RecoveryHistory>` row in chat when `SessionRecoveryCard` already owns the active failure. `session-bootstrap-recovery-model.ts:296` always emits `"Resume the session to try again, or restore the workspace in read-only mode to inspect files."`, and `session-recovery-model.ts:326-329` appends `"Workspace restore is unavailable right now."` directly beneath it when `workspace_restorable === false`.
3. **Disappearing topbar cloud icon:** `apps/web/components/task/task-page-inner.tsx:333` derives `remote` exclusively from per-session `resumption.sessionStatus`, which resets to `null` while switching tabs or starting a new profile. `task-page-inner-helpers.ts:103` passes that `null` as `remoteExecutorType` to `TaskTopBar` and `TaskLayout`, unmounting `ExecutorSettingsButton` (`task-top-bar.tsx:147`) and `RemoteCloudTooltip` (`session-mobile-top-bar.tsx:203`) despite `taskProps.primaryExecutorType` already being known.
4. **Session-scoped workspace failure on shared task environment:** While `git status` uses `resolveGitStatusSources` (`apps/backend/internal/backendapp/git_status_sources.go:22-74`) to read from any live canonical sibling session in the `TaskEnvironment`, `workspace_file_handlers.go`, `workspace_file_http_handlers.go`, and `git_handlers.go` (`wsCumulativeDiff`, `wsGitCommits`) call `GetOrEnsureExecution(ctx, req.SessionID)` on the failed session ID, attempting to recreate a Sprite execution and failing with `owner reclaim requires an authorized Resume attempt`. On the frontend, `file-browser-load-state.tsx:46-48` unconditionally returns `<WorkspaceUnavailable>` whenever `isSessionFailed` is true for the selected tab.
5. **Opaque OpenCode V2 credential inspection failure:** `apps/backend/internal/agentctl/server/process/opencode_credentials.go:233` invokes `npx --yes --prefer-offline ... @opencode/cli@<ver> debug paths db` and `auth export --standalone` with `spec.Env == nil` (dropping `m.cfg.AgentEnv` overrides required by `AC-EXECUTORS-OPENCODE-AUTH-001.10`) and fails strictly if stdout has extra npm lines or exits non-zero. `apps/backend/internal/agent/runtime/agentctl/opencode_credentials.go:29-31` discards the safe error detail from HTTP 500 and emits `"destination OpenCode credential inspection failed"`, which `launch_failure.go` fails to classify, surfacing `Cause: unknown / Reason: unclassified`.

## Technical approach

- **Boundary 1 (Prepare progress & Sprites diagnostics):** Add a shared backend ANSI-strip helper in `internal/agent/runtime/lifecycle` for prepare output/errors, keep `runPrepareScript` error messages concise (exit status + optional `SIGKILL` / possible OOM hint for 137) instead of appending the 20-line output tail already carried on `step.Output`, and strip ANSI on `step.error`, `step.warningDetail`, and `prepareState.errorMessage` in `prepare-progress.tsx`. Suppress the top summary `<pre>` in `PrepareProgressView` when at least one visible failed step already displays its own `step.error`. In `Makefile`, run `pnpm install` without `2>/dev/null` so real progress/errors stream to the prepare log.
- **Boundary 2 (Pre-attachment recovery & copy deduplication):**
  - Backend: In `remote_continuity_projection.go`, when a session is `FAILED` with no `running` row, no `AgentExecutionID`, no delivery cursor, no delivery recovery evidence, and no history-gap records, do not project `history_integrity="unverified"` / `safe_action="resume"` as if saved messages existed.
  - Frontend: Generalize `setupFailedBeforeAttachment` in `remote-continuity-view.ts` to cover any fresh `FAILED` session without an execution/delivery stream or priority recovery evidence. In `action-message-recovery-history.tsx`, return `null` when `activeOwner` is true so `SessionRecoveryCard` is the sole active surface (`AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-006.1`). In `session-bootstrap-recovery-model.ts` and `session-recovery-model.ts`, branch summary copy cleanly on `workspace_restorable === false` and fresh pre-attachment bootstrap failures (no prior workspace/conversation), updating all 9 locale bundles (`en`, `fr`, `ja`, `ko`, `pseudo`, `pt-pt`, `zh-cn`, `zh-hk`, `zh-tw`).
- **Boundary 3 (Task-level cloud disclosure continuity):** In `task-page-inner-helpers.ts`, fall back `remoteExecutorType` to `taskProps.primaryExecutorType` when `resumption.sessionStatus?.executor_type` is null/loading, preserving `ExecutorSettingsButton` on desktop and `RemoteCloudTooltip` on mobile (`session-mobile-top-bar.tsx`) without unmounting or losing last-known state while the newly selected session loads.
- **Boundary 4 (Existential task-environment workspace read resolver):**
  - Quantifier: Read-only workspace availability for a `TaskEnvironment` is **existential** (*at least one* canonical sibling session in the same `TaskEnvironment` has a live execution), never universal (*selected session must be healthy*).
  - Backend: Extract/reuse the canonical sibling-session ordering from `git_status_sources.go` into a read-only workspace execution resolver used by `workspace_file_handlers.go`, `workspace_file_http_handlers.go`, `wsCumulativeDiff`, and `wsGitCommits` before falling back to `GetOrEnsureExecution` (and never invoking `CreateExecution` for a terminal `FAILED` session when a live canonical sibling already serves that workspace).
  - Frontend: In `file-browser-load-state.tsx` (and `changes-panel-body.tsx` / `task-changes-panel.tsx`), check `if (tree)` / task-environment workspace availability before returning `<WorkspaceUnavailable>` for `isSessionFailed`; only show `<WorkspaceUnavailable>` when no live task workspace can serve the panel.
- **Boundary 5 (OpenCode V2 credential inspection & diagnostics):**
  - Pass `m.cfg.AgentEnv` (filtered with `m.cfg.StripEnv` as ACP uses) into `runOpenCodeCredentialReadCommand` and `ImportOpenCodeCredentials` in `agentctl/server/process/opencode_credentials.go`.
  - Parse the last non-empty absolute path line for `debug paths db` and the JSON array payload for `auth export --standalone` safely (still failing closed on malformed/truncated/non-zero output), add `--loglevel=error` / `npm_config_update_notifier=false` to suppress npm stdout noise, and log safe stage + exit code + npm diagnostic code (zero credential bytes).
  - Preserve safe allowlisted error categories from `handleOpenCodeCredentialStatus` through `client.OpenCodeCredentialStatus` into a typed `BootstrapFailure` (`opencode_credential_inspection_failed` / `opencode_credential_store_unresolved`) so the recovery card explains the actual failure instead of `Cause: unknown`.
  - Add `"OPENCODE_API_KEY"` to `providerEnvAliases["opencode-acp"]` in `apps/backend/internal/agent/remoteauth/provider_env.go`.

### Mobile Design Contract

- **Desktop outcome and mobile entry point:** Desktop shows `PrepareProgress` and `SessionRecoveryCard` in the Chat dock pane, `ExecutorSettingsButton` in `TaskTopBar`, and `Files`/`Changes` in dock panels. Phone shows `PrepareProgress` and `SessionRecoveryCard` in the full-height Chat surface, `RemoteCloudTooltip` (backed by `useTouchDrawer` bottom `Drawer`) in `SessionMobileTopBar`, and `Files`/`Changes` via the existing mobile view switcher (`SessionMobileLayout`).
- **Nearest shipped mobile exemplars:** `apps/web/components/task/mobile/session-mobile-top-bar.tsx` (topbar cloud drawer trigger), `apps/web/components/task/chat/session-recovery-card.tsx` (shared desktop/phone composer replacement card), `apps/web/components/session/prepare-progress.tsx` (shared prepare step panel).
- **Presentation & scroll ownership:** Content/state/visibility fixes inside existing shipped surfaces (no new drawers or modals). Recovery card buttons keep 28px height on desktop and >=44px touch targets stacked on phones (`max-md:min-h-11`), single recovery scroll owner, zero horizontal document overflow.
- **Mobile E2E proof:** Verified in `task-06` using `mobile-chrome` Playwright project (`apps/web/e2e/tests/task/mobile-launch-failure-recovery.spec.ts` / extended cases).

## ASCII UI preview

### UI-01: Fresh Sprites prepare failure — Before vs After (Desktop)

Entry point: Task chat panel after fresh Sprites prepare script exits 137.

Before (current defective state):

```text
+----------------------------------------------------------------------+
| [X] Environment setup failed . Sprites.dev . Sprites   [Hide details]|
| +------------------------------------------------------------------+ |
| | failed to create execution: prepare script failed: exit status   | |
| | 137 ... [36mInstalling backend dependencies... [0m               | |
| +------------------------------------------------------------------+ |
| [v] Validate / Create / Policy / Upload / Credentials                |
| [X] Running prepare script 3m 12s [-]                                |
|     | Cloning ... Installing backend ... Installing web ...          |
|     prepare script failed: exit status 137                           |
|     [36mInstalling backend dependencies... [0m (repeated 3rd time)   |
+----------------------------------------------------------------------+
Resume the session to try again, or restore the workspace... (duplicate)
+----------------------------------------------------------------------+
| [!] Saved messages haven't been checked...       [Details] [Resume]  |
+----------------------------------------------------------------------+
+----------------------------------------------------------------------+
| [!] The agent could not start                                        |
| Resume the session to try again, or restore the workspace...         |
| Workspace restore is unavailable right now. (contradiction)          |
| [+ Start fresh session]                                              |
| Starting fresh uses the same workspace without previous context...   |
| [v] Technical details                                                |
+----------------------------------------------------------------------+
```

After (proposed desktop composition — Chat pane scrolls; recovery card docked at bottom):

```text
Topbar: kandev > hello  [Cloud (green/red)]       (Analysis 2/7)   ...
+--------------------------------------------------+-------------------+
| Tabs: [6.1 Terra Medium] [+]                     | Files          [x]|
|--------------------------------------------------|-------------------|
| +----------------------------------------------+ | (i) Workspace     |
| | [X] Environment setup failed . Sprites       | |     unavailable   |
| |                                [Hide details]| | This session did  |
| | [v] Validate / Create / Policy / Upload /    | | not finish        |
| |     Credentials                              | | setting up.       |
| | [X] Running prepare script 3m 12s [-]        | | View recovery     |
| |   | Cloning 'https://github.com/...'         | |                   |
| |   | Installing backend dependencies...       | |                   |
| |   | Downloading dependencies...              | |                   |
| |   | Installing web dependencies...           | |                   |
| |   [prepare script failed: exit status 137    | |                   |
| |    (killed by SIGKILL, possible OOM)]        | |                   |
| +----------------------------------------------+ |                   |
|                                                  |                   |
| (no duplicate transcript row, no false banner)   |                   |
|                                                  |                   |
| +----------------------------------------------+ |                   |
| | [!] The agent could not start                | |                   |
| | Environment setup failed before the agent    | |                   |
| | started. Retry setup to provision a new      | |                   |
| | sandbox.                                     | |                   |
| |----------------------------------------------| |                   |
| | [ Retry setup ]                              | |                   |
| | [v] Technical details                        | |                   |
| +----------------------------------------------+ |                   |
+--------------------------------------------------+-------------------+
```

### UI-02: Fresh Sprites prepare failure — Phone composition (<768px)

Entry point: Full-height mobile task view (`SessionMobileLayout`), Chat tab active.

```text
+------------------------------------------+
| [<] hello       [Cloud (44px)]  [More]   |  <- fixed mobile topbar
| [6.1 Terra Medium v]  [Chat | Files | ..]|  <- compact view switcher
+------------------------------------------+
| +--------------------------------------+ |  <- single vertical scroll
| | [X] Environment setup failed .       | |     owner for transcript
| |     Sprites           [Hide details] | |
| | [v] 5 completed steps                | |
| | [X] Running prepare script 3m 12s    | |
| |   | Cloning ...                      | |
| |   | Installing web dependencies...   | |
| |   [prepare script failed: exit 137   | |
| |    (killed by SIGKILL, possible OOM)]| |
| +--------------------------------------+ |
|                                          |
| (no duplicate row, no false banner)      |
+------------------------------------------+
| +--------------------------------------+ |  <- bottom recovery card
| | [!] The agent could not start        | |     with safe-area padding
| | Environment setup failed before the  | |
| | agent started. Retry setup to        | |
| | provision a new sandbox.             | |
| | [        Retry setup (44px+)       ] | |
| | [v] Technical details (44px+)        | |
| +--------------------------------------+ |
+------------------------------------------+
```

### UI-03: Post-start remote failure — `workspace_restorable: false` (Desktop & Phone)

Entry point: Active recovery card after a session that already ran disconnects/fails when read-only workspace restore is unavailable.

```text
+----------------------------------------------------------------------+
| [!] Saved messages haven't been checked...       [Details] [Resume]  |
+----------------------------------------------------------------------+
+----------------------------------------------------------------------+
| [!] The agent stopped unexpectedly                                   |
| Resume the session to try again.                                     |
| Workspace restore is unavailable right now.                          |
|----------------------------------------------------------------------|
| [ Resume session ]  [ + Start fresh session ]  (stacked 44px phone)  |
| Starting fresh uses the same workspace without previous context.     |
| [v] Technical details                                                |
+----------------------------------------------------------------------+
```

### UI-04: Mixed-state shared task workspace — Failed sibling selected (Desktop)

Entry point: Task with live session 1 (`6 Luna`) and failed session 2 (`DS 4.1 Flash Max`) selected.

```text
Topbar: kandev > Discuss work  [Cloud (green)]     (Analysis 2/7)   ...
+--------------------------------------------------+-------------------+
| Tabs: [1 6 Luna] [2 DS 4.1 Flash Max *] [+]      | Files | Changes   |
|--------------------------------------------------|-------------------|
| [>] Environment prepared . Sprites  [Show]       | > apps/           |
|                                                  | > docs/           |
| (no duplicate transcript row, no false banner)   |   Makefile        |
|                                                  |   README.md       |
| +----------------------------------------------+ |                   |
| | [!] The agent could not start                | | (served live from |
| | OpenCode credential inspection failed on the | |  sibling session  |
| | remote sandbox...                            | |  in shared task   |
| |----------------------------------------------| |  environment)     |
| | [ Retry setup ]                              | |                   |
| | [v] Technical details                        | |                   |
| +----------------------------------------------+ |                   |
+--------------------------------------------------+-------------------+
```

Structural requirements vs illustrative details:
- **Required:** ANSI-free text everywhere; no redundant top summary `<pre>` when a failed step already renders its error; no `<RecoveryHistory>` row while `SessionRecoveryCard` owns the active failure; no `"Saved messages haven't been checked"` banner on unstarted sessions; no contradictory `"restore the workspace"` + `"Workspace restore is unavailable"` copy; topbar cloud icon stays mounted across session switches/starts; `Files`/`Changes` stay live when at least one sibling session in the `TaskEnvironment` is live; >=44px phone touch targets and zero horizontal overflow.
- **Illustrative:** Exact button wording/spacing follows existing i18n tokens and `@kandev/ui` button primitives.
- **AC mapping:** `AC-EXECUTORS-SPRITE-RUNTIME-001.4`, `AC-PLATFORM-REMOTE-CONTINUITY-005.5`, `AC-PLATFORM-REMOTE-CONTINUITY-005.7`, `AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-006.1/.11/.12/.13/.17/.28/.34`, `AC-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-001.5`, `AC-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-002.2`, `AC-EXECUTORS-OPENCODE-AUTH-001.3/.10`.

## Tests

- `AC-EXECUTORS-SPRITE-RUNTIME-001.4` / `AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-006.13,.28`: `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations_test.go` and `apps/web/components/session/prepare-progress.test.tsx`.
- `AC-PLATFORM-REMOTE-CONTINUITY-005.7` / `AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-006.1,.11,.12,.17,.28,.34`: `apps/backend/internal/orchestrator/remote_continuity_preparation_test.go`, `apps/web/components/task/chat/remote-continuity-summary.test.tsx`, `apps/web/components/task/chat/messages/action-message.test.tsx`, `apps/web/components/task/chat/session-recovery-model.test.ts`, `apps/web/components/task/chat/session-bootstrap-recovery-model.test.ts`.
- `AC-PLATFORM-REMOTE-CONTINUITY-005.5` / `AC-EXECUTORS-TASK-STATUS-001.3`: `apps/web/components/task/task-top-bar.test.tsx`, `apps/web/components/task/mobile/session-mobile-top-bar.test.tsx`, and `apps/web/components/task/task-page-inner-helpers.test.ts`.
- `AC-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-001.5` / `AC-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-002.2`: `apps/backend/internal/agent/handlers/git_handlers_test.go`, `apps/backend/internal/agent/handlers/workspace_file_handlers_test.go`, `apps/web/components/task/file-browser-load-state.test.tsx`.
- `AC-EXECUTORS-OPENCODE-AUTH-001.1,.3,.7,.9,.10`: `apps/backend/internal/agentctl/server/process/opencode_credentials_test.go`, `apps/backend/internal/agentctl/server/api/opencode_credentials_test.go`, `apps/backend/internal/agent/runtime/agentctl/opencode_credentials_test.go`, `apps/backend/internal/agent/runtime/lifecycle/opencode_credentials_test.go`, `apps/backend/internal/agent/remoteauth/admission_auth_mode_test.go`.

## E2E tests

- Desktop setup & failure recovery: `apps/web/e2e/tests/chat/setup-recovery.spec.ts` (`chromium` project) covering `AC-EXECUTORS-SPRITE-RUNTIME-001.4`, `AC-PLATFORM-REMOTE-CONTINUITY-005.5`, `AC-PLATFORM-REMOTE-CONTINUITY-005.7`, `AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-006.1,.17,.28`.
- Mobile launch failure recovery & touch geometry: `apps/web/e2e/tests/task/mobile-launch-failure-recovery.spec.ts` (`mobile-chrome` project) covering `AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-006.34`, `AC-PLATFORM-REMOTE-CONTINUITY-005.5`, `AC-PLATFORM-REMOTE-CONTINUITY-005.7`.

## Work orders

- [x] [Task 01: Strip ANSI, deduplicate prepare failure output, and improve Sprites exit-137 diagnostics](task-01-prepare-ansi-dedup-and-sprites-exit-hint.md)
- [x] [Task 02: Suppress false pre-attachment warnings, duplicate history rows, and contradictory recovery copy](task-02-pre-attachment-failure-ux-and-recovery-copy.md)
- [x] [Task 03: Preserve topbar cloud disclosure across session switches and new agent starts](task-03-topbar-cloud-disclosure-continuity.md)
- [x] [Task 04: Share task-environment workspace reads across live and failed sibling sessions](task-04-task-environment-workspace-reads.md)
- [x] [Task 05: Fix OpenCode V2 destination credential inspection and failure classification](task-05-opencode-v2-credential-inspection.md)
- [x] [Task 06: Run integrated desktop and phone failure UX and workspace continuity E2E verification](task-06-integrated-failure-ux-and-workspace-e2e.md)

## Verification results

All six work orders implemented and verified. Task 06 exposed two additional integration gaps that were fixed in the completed slices: frontend session hydration now backfills `prepareProgress` from the active session's full `prepare_result` metadata on cold boot, and failed-session read-only workspace resolution excludes the failed session's own stale in-memory execution so only live canonical siblings can serve reads.

- Backend targeted suites passed: `internal/agent/runtime/lifecycle` (`Test.*Prepare|Test.*Sprites`), `internal/agent/handlers`, `internal/task/handlers`, `internal/backendapp`, `internal/orchestrator` (`TestRemoteContinuity`), `internal/agentctl/server/process`, `internal/agentctl/server/api`, `internal/agent/runtime/agentctl`, `internal/agent/remoteauth`, and `internal/orchestrator/executor`.
- Frontend targeted Vitest passed: 11 files / 225 tests across prepare progress, recovery models/cards, continuity summary, action-message history, topbar/mobile cloud disclosure, and file-browser load state; `hydrator.test.ts` 41 tests passed. `pnpm exec oxlint --deny-warnings` on all touched web files, `pnpm exec tsrs --noEmit --fast`, and locale parity checks passed.
- Rebuilt backend/runtime/E2E fixtures (`make -C apps/backend build-dev`, `build-e2e-delivery-fixture`, `build-e2e-send-now-fixture`, `e2e-plugin-package`) and production web assets (`make build-web`), then ran Playwright with the managed config:
  - `pnpm exec playwright test --config e2e/playwright.config.ts --workers=1 --project=chromium e2e/tests/chat/setup-recovery.spec.ts` -> 6 passed.
  - `pnpm exec playwright test --config e2e/playwright.config.ts --workers=1 --project=mobile-chrome e2e/tests/task/mobile-launch-failure-recovery.spec.ts` -> 4 passed.
  - Regression suites updated for the single active recovery surface: `launch-failure-recovery.spec.ts` (chromium, 4 passed), `session-error-recovery-ui.spec.ts` (chromium), and `mobile-session-error-recovery-ui.spec.ts` (mobile-chrome, 10 passed).

## Risks

- Changing `remote_continuity_projection.go` must not suppress genuine post-start disconnects where a session already had a live execution or delivery cursor (`AC-PLATFORM-REMOTE-CONTINUITY-005.7`).
- Routing workspace reads through a live sibling execution must enforce exact `TaskEnvironmentID` and canonical workspace path matching (`git_status_sources.go` invariants) so a session never reads a foreign or non-canonical workspace.
- Hardening OpenCode V2 credential inspection must preserve fail-closed behavior on genuinely corrupted stores and must never emit credential values or raw CLI payloads in logs or HTTP responses (`AC-EXECUTORS-OPENCODE-AUTH-001.3,.7`).
- Removing duplicate `<RecoveryHistory>` rows must only hide the row owned by the active `SessionRecoveryCard`; historical/resolved failures must remain visible in the transcript (`AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-006.8,.29`).
