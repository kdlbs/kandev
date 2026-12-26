---
created: 2026-12-23
status: implemented
requirements:
  - REQ-EXECUTORS-ENVIRONMENT-SETUP-002
  - REQ-EXECUTORS-ENVIRONMENT-SETUP-003
  - REQ-EXECUTORS-ENVIRONMENT-SETUP-004
  - REQ-EXECUTORS-ENVIRONMENT-SETUP-006
  - REQ-EXECUTORS-SPRITE-RUNTIME-001
  - REQ-EXECUTORS-SPRITE-RESOURCES-001
  - REQ-TASKS-COMPLETION-003
  - REQ-TASKS-SESSION-STOP-SETTLEMENT-001
system_design:
  - ../../specs/executors/system-design/environment-setup.md
  - ../../specs/executors/system-design/sprite-runtime.md
  - ../../specs/executors/system-design/sprite-resources.md
  - ../../specs/tasks/system-design/task-completion.md
  - ../../specs/tasks/system-design/session-stop-settlement.md
legacy_specs: []
---

# Fix Plan: Remote environment setup review findings

## Overview

Fix the findings from review rounds 4 and 5. Restore Files access for completed
tasks with retained workspaces, make Sprites destruction use the sandbox's
credential identity, return setup-start requests before remote launch finishes,
surface and retry post-save cleanup failures, and make stop behavior idempotent
and accurately worded. Round 5 adds recovery for cleanup timeouts, failed/cancelled
runs, unavailable recorded secrets and authorization of terminal run details.
Work orders are sequential so resource deletion and run-lifecycle changes receive
focused regression evidence before integrated desktop and phone checks.

## Evidence and requirement conformance

The read-only source trace confirmed these causes:

- Files derives `environmentEnded` from terminal session states and checks it
  before a loaded tree. The task-completion design says terminal state alone
  does not release a workspace.
- Sprite teardown prefers an executor-local token cache, including an empty
  execution ID. Task reset overwrites launch metadata with the profile's current
  token, while the launch-time secret reference disappears when a non-resumable
  session's `executors_running` row is deleted. A profile fallback can return a
  wrong-account 404, and the provider not-found helper accepts unrelated error
  text.
- Setup start persists a run but waits for `LaunchSession`; the HTTP server's
  default write timeout is 30 seconds. Save previously marked the run finished
  before reset, so that transient state could be mistaken for successful
  release. Cancel cancels launch work before recording cancellation.
- Session state-transition errors always say `complete session`, including
  cancellation.

The pre-fix regressions are the existing desktop and mobile completed-workspace
restoration journeys, the file-browser load-state unit case, the Sprites destroy
and task-reset fake-server tests, setup-run service and panel tests, and
`executor_interaction_test.go`. Add focused cases for the two-profile empty-ID
token collision, 401 then corrected-token retry, a slow launcher exceeding the
HTTP write timeout, cleanup retry after save, and cancellation racing launch
failure.

F1 uses `AC-TASKS-COMPLETION-003.1` and `.5` plus
`AC-EXECUTORS-ENVIRONMENT-SETUP-002.8` for the setup-specific release signal.
The task-completion requirement document is still marked draft; this repair
does not promote its unrelated completion contracts. F2 and F3 add narrow
active Sprite runtime criteria. F4, F5 and F6 add setup-run lifecycle criteria.
F7 adds a session-stop error contract.

## Scope

### In scope

- Files panel access and actions while a retained workspace is ready, restoring,
  or has a recoverable restoration failure, and the ended state for a released
  setup sandbox.
- Resource-bound Sprites destroy tokens, empty execution IDs, failed-token
  eviction, and narrow already-absent classification.
- Persisted asynchronous setup launch, shutdown and startup recovery, cleanup
  failure persistence and retry, and cancellation races.
- State-specific session transition error text.
- Public executor documentation for Sprites reset and setup sandbox cleanup.
- Desktop and phone regression journeys.

### Out of scope

- Live Sprites, SSH, Kubernetes, or PostgreSQL conformance. Sprites token tests
  use an in-process fake provider server; persistence coverage is local SQLite.
- New provider snapshot or image support, enabling the setup feature flag,
  changes to local or worktree executors, or new task/session states outside the
  setup-run record.
- Publication is deferred to the assigned PR step.

## Technical approach

1. Make the Files ended state depend on the exact setup run's successful
   environment release rather than terminal session status. Mark the run
   finished only after cleanup succeeds or its error is persisted. Keep a
   loaded tree visible, enable mutations only for a ready workspace, and
   preserve restoration failure and retry feedback.
2. Persist the launch-time Sprites token secret reference as the internal
   `sprites_token_secret_id` task-environment field, which outlives session
   running rows; never persist a literal token or expose the reference through
   `TaskEnvironment.ToAPI`. Include it in environment create/update/finalize,
   schema creation and migration/table rebuild. Resolve that resource-bound
   metadata first, then matching running-row metadata, and use the current
   profile only as fallback. Resolve supplied token metadata before consulting
   the cache, cache only non-empty execution identities, and evict tokens on
   every failed destroy.
   A typed provider 404 or exact `sprite not found` proves absence only when
   destroy used resource-bound metadata. The same response from profile fallback
   is ambiguous and keeps the task environment row with a cleanup error.
3. Persist a `starting` run before returning 201. The environment-setup service
   owns launch workers and records `active` or `failed`, publishes read-model
   updates, joins workers at shutdown, and fails plus cleans up a starting or
   active run that has no recorded session during startup recovery.
4. Persist `cleanup_error` on the finished run when setup-task reset fails. A
   single Retry action on the profile and Saved panel retries the same task
   environment. Cancellation conditionally records `cancelled` before it
   cancels launch work; late launch failure cannot overwrite the status, and a
   missing task during cancellation is already stopped.
5. Select transition error wording from the requested final session state.

## ASCII UI preview

### UI-01: Files panel after completed-workspace restoration

Entry: open Files on a completed task after its runtime stopped. The same
workspace is ready on desktop and selected in the phone Files view.

```text
Desktop, retained workspace ready
+ Task -----------------------------------------------------+
| Files  Chat  Git                                          |
| + Repository tree ------------+ | File contents           |
| | src/                        | | retained source text    |
| | package.json                | |                         |
| +-----------------------------+ |                         |
+-----------------------------------------------------------+

Phone, retained workspace ready
+ Task: Completed +
| [Chat] [Files] [Git] |
| Repository tree      |
| src/                 |
| package.json         |
|                      |
+----------------------+
```

The required behavior is that a terminal session state never covers a loaded
tree or blocks its file actions while the workspace is ready. Names and spacing
are illustrative. Applicable criteria: `AC-TASKS-COMPLETION-003.1`, `.5`, `.8`,
and `.9`.

### UI-02: Setup run starting

Entry: start agent-assisted setup while remote provisioning takes longer than
the HTTP server write timeout.

```text
Desktop, profile section
+ Environment setup ---------------------- [Starting...] ---+
| Preparing the setup task. This can take a few minutes.     |
+------------------------------------------------------------+

Phone, profile section
+ Environment setup +
| [Starting...]     |
| Preparing setup.  |
| Progress follows  |
| this status.      |
+-------------------+
```

The required behavior is an observable starting state after the request returns,
with no request-time failure. Copy is illustrative and localized. Applicable
criterion: `AC-EXECUTORS-ENVIRONMENT-SETUP-002.7`.

### UI-03: Saved setup with cleanup failure

Entry: setup activation succeeded, but releasing its sandbox failed.

```text
Desktop, profile section and task Saved panel
| Saved                                                   |
| Could not remove the setup environment.                    |
| [Retry removal]                                         |

Phone, profile section or task Saved panel
| Saved                |
| Could not remove the setup environment. |
| [Retry removal]      |
```

The required behavior is one short error line and one retry button on both
surfaces. Applicable criterion: `AC-EXECUTORS-ENVIRONMENT-SETUP-002.8`.

## Tests

| Requirement | Regression evidence |
| --- | --- |
| `AC-TASKS-COMPLETION-003.1`, `.5`, `.8`, `.9`; `AC-EXECUTORS-ENVIRONMENT-SETUP-002.8` | Files load-state Vitest, setup cleanup ordering test, completed-workspace desktop and phone E2Es, and the setup agent journey |
| `AC-EXECUTORS-SPRITE-RUNTIME-001.6`, `.7` | `TestTaskEnvironmentSpritesTokenSecretReferencePersists`, `TestTaskEnvironmentsAgentExecutionIDMigrationPreservesSpritesTokenSecretID`, `TestTaskEnvironmentToAPIExcludesSpritesTokenSecretID`, `TestResetTaskEnvironmentUsesEnvironmentSpritesTokenSecretWithoutRunningRow`, and `TestResetTaskEnvironmentKeepsRowOnProfileFallbackNotFoundWithoutRunningRow`, with F2 retry/cache cases in `executor_sprites_destroy_test.go` |
| `AC-EXECUTORS-ENVIRONMENT-SETUP-002.6`, `.7` | A starting-run proposal authorization test plus a blocked/slow launcher service test and an HTTP handler test with a shorter server write timeout; settings start-dialog and setup-panel tests |
| `AC-EXECUTORS-ENVIRONMENT-SETUP-002.8`, `.9` | SQLite run persistence, cleanup retry, and channel-coordinated cancellation/launch tests; profile and Saved panel Vitest |
| `AC-EXECUTORS-ENVIRONMENT-SETUP-002.10`, `AC-EXECUTORS-ENVIRONMENT-SETUP-003.5` | Store writes after timed-out release, terminal cleanup retry and workspace-filtered run visibility tests |
| `AC-EXECUTORS-ENVIRONMENT-SETUP-004.4`, `AC-EXECUTORS-ENVIRONMENT-SETUP-006.5` | Race tests for owner-scoped check workers and shutdown; readiness tests for selected executor; profile and task proposal retry tests |
| `AC-TASKS-SESSION-STOP-SETTLEMENT-001.4` | `executor_interaction_test.go` for cancelled and completed target states |

## E2E tests

- Desktop Chromium: completed workspace restoration and the setup agent journey
  in `completed-workspace-restoration.spec.ts` and
  `environment-setup-agent-journey.spec.ts`.
- Phone `mobile-chrome`: completed workspace restoration and the setup journey
  in `mobile-completed-workspace-restoration.spec.ts` and
  `mobile-environment-setup-journey.spec.ts`.
- The desktop setup-agent journey covers the proposal, save and reload flow.
  The slow-launch HTTP timeout and Starting state, including authorization for
  the first proposal before the session ID is recorded, are covered by service,
  handler and repository tests. Injected post-save cleanup failure and retry are
  covered by service and profile/task UI tests. These checks use mocks and local
  SQLite, not live provider services.

## Work orders

- [x] [Task 01: Preserve Files access for completed workspaces](task-01-files-panel.md)
- [x] [Task 02: Bind Sprites destroy credentials to the resource](task-02-sprites-destroy.md)
- [x] [Task 03: Return setup runs before launch completes](task-03-async-setup-launch.md)
- [x] [Task 04: Persist and retry setup cleanup failures](task-04-setup-cleanup-retry.md)
- [x] [Task 05: Name the requested session state in errors](task-05-session-error-wording.md)
- [x] [Task 06: Recheck journeys and public guidance](task-06-integrated-regression.md)
- [x] [Task 07: Fall back after an unavailable Sprites token secret](task-07-sprites-token-fallback.md)
- [x] [Task 08: Preserve setup cleanup recovery across timeouts and terminal runs](task-08-setup-cleanup-recovery.md)
- [x] [Task 09: Authorize terminal run details by workspace](task-09-run-visibility-authorization.md)
- [x] [Task 10: Recheck round five changes and follow-up review fixes](task-10-round-five-integrated-regression.md)
- [x] [Task 11: Keep the running setup task easy to find](task-11-findable-setup-task.md)
- [x] [Task 12: Simplify the setup screens and keep failed setup tasks](task-12-simpler-setup-screens.md)

## Verification results

After rebasing onto `main`, backend race regressions passed for Sprites
lifecycle/task reset, setup launch and cleanup recovery, and session wording.
Changed-file Go lint finished with 0 issues, and the mock-agent immediate ACP error test passed 20 runs. Web verification passed the fast
type-check, lint, i18n checks and changed-file Prettier; 175 Files panel tests
and 42 setup/cleanup UI tests passed. Desktop Chromium passed 5 restoration and
setup journey tests, and mobile-chrome passed 3. The dedicated Docker clean-check
spec was not rerun after the rebase. Public docs validation passed 63 tests and
62 pages, the docs catalog and all specification files validated, and
PostgreSQL 16 storage tests passed. Sprites destroy behavior is covered against
a fake HTTP server; no live Sprites, SSH or Kubernetes environment was tested.

Task 12 passed the setup lifecycle, Sprites resource, chat recovery and setup
UI unit tests, changed-file Go lint, and 14 desktop and 9 phone setup journeys.
Sprites behavior is covered with a fake provider only.

## Risks

- Sprites tests exercise token selection and provider responses only through a
  fake HTTP server. The wrong-account 404 scenario and retained-row assertion
  are simulated. A live Sprites account is still needed before treating
  provider account, billing and destroy behavior as externally verified.
- Run-state and error-column changes passed schema replay and persistence
  checks on SQLite and PostgreSQL 16.
- The task-completion requirement document remains draft; do not promote its
  wider contract as part of this focused Files correction.
