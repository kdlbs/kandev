---
id: "03-async-setup-launch"
specification_version: 1
title: "Return setup runs before launch completes"
status: done
wave: 3
depends_on:
  - "02-sprites-destroy"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-ENVIRONMENT-SETUP-002
acceptance_criteria:
  - AC-EXECUTORS-ENVIRONMENT-SETUP-002.5
  - AC-EXECUTORS-ENVIRONMENT-SETUP-002.6
  - AC-EXECUTORS-ENVIRONMENT-SETUP-002.7
system_design:
  - ../../specs/executors/system-design/environment-setup.md
---

# Task 03: Return setup runs before launch completes

## Summary

Persist a starting run and return HTTP 201 before remote provisioning finishes.
Have the environment-setup service own and settle the launch worker so the UI
can show progress and a persisted launch failure.

## In scope

- Starting, active and failed run states with persisted launch errors.
- Service-owned launch workers and setup update events.
- Proposal authorization during the starting state, before session ID
  persistence, restricted to a session belonging to the exact setup task.
- Startup reconciliation for starting or active runs with no recorded session.
- Graceful shutdown cancellation and joining before persistence closes.
- HTTP handler coverage with a server write timeout shorter than a blocked
  launcher.
- Localized starting and launch-failure feedback on the profile surface.

## Out of scope

- A new general-purpose background job framework or durable queue.
- Automatic retry after a backend crash.
- Cleanup retry after a successfully saved setup; Task 04 owns that behavior.

## Acceptance

- `POST /environment-setup/runs` returns 201 after the run is durably in
  `starting`, without waiting for `LaunchSession`; the UI remains in Starting
  while the launcher exceeds the configured HTTP write timeout.
- Launch success moves the run to active with its session. Launch failure is
  persisted and shown after reload. Startup marks a no-session run failed and
  cleans only its recorded task before new setup requests are accepted.
- Graceful service shutdown cancels and joins its launch workers while stores
  remain available for final status and cleanup writes.
- The first proposal tool call is accepted while the run remains starting and
  has no recorded session ID; other task and session identities remain denied.

## ASCII UI preview

See [UI-02 in the plan](plan.md#ui-02-setup-run-starting).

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

Applicable criterion: `AC-EXECUTORS-ENVIRONMENT-SETUP-002.7`. Keep copy
localized and state driven by the server snapshot.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/backendapp/environment_setup.go","apps/backend/internal/backendapp/helpers.go","apps/backend/internal/backendapp/main.go","apps/backend/internal/backendapp/shutdown_test.go","apps/backend/internal/environmentsetup/handlers.go","apps/backend/internal/environmentsetup/handlers_test.go","apps/backend/internal/environmentsetup/launch.go","apps/backend/internal/environmentsetup/proposal_starting_test.go","apps/backend/internal/environmentsetup/proposals.go","apps/backend/internal/environmentsetup/recovery.go","apps/backend/internal/environmentsetup/runs.go","apps/backend/internal/environmentsetup/runs_async_test.go","apps/backend/internal/environmentsetup/service.go","apps/backend/internal/environmentsetup/service_test.go","apps/backend/internal/task/models/environment_setup.go","apps/backend/internal/task/repository/sqlite/base_migrations.go","apps/backend/internal/task/repository/sqlite/base_schema.go","apps/backend/internal/task/repository/sqlite/environment_setup.go","apps/backend/internal/task/repository/sqlite/environment_setup_test.go","apps/web/components/settings/environment-setup/environment-setup-section-parts.tsx","apps/web/components/settings/environment-setup/environment-setup-section.test.tsx","apps/web/components/settings/environment-setup/environment-setup-section.tsx","apps/web/components/settings/environment-setup/start-setup-dialog.test.tsx","apps/web/components/settings/environment-setup/start-setup-dialog.tsx","apps/web/components/settings/environment-setup/use-environment-setup.ts","apps/web/components/task/environment-setup/setup-panel.test.tsx","apps/web/components/task/environment-setup/setup-panel.tsx","apps/web/lib/api/domains/environment-setup-api.ts","apps/web/lib/state/slices/environment-setup/environment-setup-slice.ts","apps/web/lib/ws/handlers/executor-profiles.ts","apps/web/src/locales/en/executors.json","apps/web/src/locales/fr/executors.json","apps/web/src/locales/ja/executors.json","apps/web/src/locales/ko/executors.json","apps/web/src/locales/pseudo/executors.json","apps/web/src/locales/pt-pt/executors.json","apps/web/src/locales/zh-cn/executors.json","apps/web/src/locales/zh-hk/executors.json","apps/web/src/locales/zh-tw/executors.json","docs/decisions/2026-12-23-decouple-setup-run-launch.md","docs/specs/executors/requirements/environment-setup.md","docs/specs/executors/system-design/environment-setup.md"],"scenarios":[{"id":"setup-starting-run","ac":["AC-EXECUTORS-ENVIRONMENT-SETUP-002.5","AC-EXECUTORS-ENVIRONMENT-SETUP-002.6","AC-EXECUTORS-ENVIRONMENT-SETUP-002.7"],"owner":"03-async-setup-launch","risk":"high","cadence":"early","setup":"Use a launcher blocked beyond a test HTTP server's short write timeout; also seed a no-session run for startup recovery.","action":"Start setup, wait beyond the write timeout, observe the read model, then release the launcher; also verify the setup agent can submit during starting before the session ID is persisted. Separately start recovery and graceful shutdown with a pending launch.","expected":"The request returns 201 while UI shows Starting; the exact task session can submit the first proposal during starting; success/failure persists; shutdown settles workers; startup fails and cleans a no-session run before accepting new requests.","check":"Run the service, repository, HTTP handler, startup recovery, shutdown and profile/task panel tests.","surfaces":["desktop","phone"]}]}
```

## Verification

- `AC-EXECUTORS-ENVIRONMENT-SETUP-002.5`, `.6`, `.7`: a launcher held longer than the HTTP write timeout still returns a Starting run; the first setup proposal is authorized from the exact task session before the session ID is persisted; launch success, persisted failure, startup cleanup and shutdown settlement are independently observable.

```bash
(cd apps/backend && go test -trimpath -race ./internal/environmentsetup ./internal/task/repository/sqlite ./internal/backendapp -run '^(TestEnvironmentSetupLaunchSurvivesRequestCancellationAfterRunCreation|TestEnvironmentSetupRunLaunchFailurePersistsForReload|TestEnvironmentSetupRunStartupRecoveryFailsAndCleansStartingRun|TestEnvironmentSetupRunShutdownCancelsAndJoinsLauncher|TestEnvironmentSetupStartRunHandlerReturnsCreatedBeforeSlowLaunch|TestEnvironmentSetupStartingRunCanSubmitProposalBeforeSessionIsRecorded|TestEnvironmentSetupStartingRunIsAvailableForItsLaunchSession|TestRunGracefulShutdownJoinsSetupLaunchesBeforeDatabaseCleanup)$' -count=1)
(cd apps/web && pnpm exec vitest run components/settings/environment-setup/start-setup-dialog.test.tsx components/settings/environment-setup/environment-setup-section.test.tsx components/task/environment-setup/setup-panel.test.tsx)
```

## Files likely touched

- `apps/backend/internal/task/models/environment_setup.go`
- `apps/backend/internal/task/repository/sqlite/environment_setup.go`
- `apps/backend/internal/task/repository/sqlite/base_schema.go`
- `apps/backend/internal/environmentsetup/runs.go`
- `apps/backend/internal/environmentsetup/recovery.go`
- `apps/backend/internal/environmentsetup/handlers.go`
- `apps/backend/internal/backendapp/environment_setup.go`
- `apps/backend/internal/backendapp/main.go`
- `apps/backend/internal/backendapp/helpers.go`
- Setup profile and task UI, API and WebSocket projection under `apps/web/`

## Dependencies

Task 02.

## Risks

- Run-state and error-column changes must remain replay safe across supported repository dialects. This workspace has no local PostgreSQL DSN.
- Startup must settle an interrupted task by its exact stored task ID; it must not search for an environment by name.

## Parallelism

`sequential`

## Inputs

- `docs/specs/executors/requirements/environment-setup.md`, `AC-EXECUTORS-ENVIRONMENT-SETUP-002.5` and `.7`.
- `docs/specs/executors/system-design/environment-setup.md`, Setup run, persistence and failure recovery.
- `docs/decisions/2026-12-23-decouple-setup-run-launch.md`.
- Run service, handlers, backend lifecycle composition, SQLite repository and existing profile/task UI tests.

## Results

- The targeted race suite passed for the setup service, SQLite repository and
  backend app. It verifies early HTTP 201 while launch is blocked, proposal
  acceptance before session persistence, durable launch failure, startup
  cleanup and shutdown joining.
- The starting dialog, profile section and Saved panel Vitest suites passed:
  22 tests across 3 files.

```json
[
  {
    "id": "setup-starting-run",
    "attempt": 1,
    "revision": "9a08c8c6cb0a371fbc999072ef6e9e227af297dc-dirty",
    "digest": "a23d074bfa1add84bbd74f485ba61592bb7c2a1c3f6f99be65ad7c84bf864907",
    "observed": "The backend race suite passed in environmentsetup, SQLite and backendapp. The three setup UI Vitest files passed all 22 tests. The handler test keeps the launcher blocked beyond a short HTTP write timeout and receives the persisted starting run before launch settles. The browser journey passed and captured the persisted starting state on desktop and phone.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/task03-backend-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/task03-web-vitest.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/task03-starting-e2e-capture-final.log",
      "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets/environment-setup-agent-journey--setup-run-starting.png",
      "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets/environment-setup-agent-journey--setup-run-starting-phone.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/task03-backend-race.log": "821eda63b1f1123b333107be490131d7dd8eebada7a0938f138310993c8734b7",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/task03-starting-e2e-capture-final.log": "5d7a9c084b310ab9f6843bef5c1e30bf8b5a14b54bdc293fca37fb1d471c6929",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/task03-web-vitest.log": "50e079a8f78f8754d49f13d6cbddc594932ccdd7afa0e699c5e82087784e78c1",
      "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets/environment-setup-agent-journey--setup-run-starting-phone.png": "f5b14f806b3107a550b96c1bb956dc0c96eac35612d56581f650b170546c3bda",
      "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets/environment-setup-agent-journey--setup-run-starting.png": "14536e3574b77a6080aef82db9d245c4bb23ea98e231c77d90860547b66997dd"
    },
    "review": {
      "desktop": {
        "capture": "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets/environment-setup-agent-journey--setup-run-starting.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The run state appears within the existing Environment setup card without adding controls.",
        "visual": "The Agent is starting status and both task actions remain readable in the desktop card."
      },
      "phone": {
        "capture": "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets/environment-setup-agent-journey--setup-run-starting-phone.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The same persisted status uses the existing phone card and action row.",
        "visual": "Agent is starting and both actions fit the phone card without clipping."
      }
    }
  },
  {
    "id": "setup-starting-run",
    "attempt": 2,
    "resolution": "The later short cleanup copy changed shared setup UI and locale inputs. Re-ran all three setup UI files and the fresh desktop browser journey, then refreshed the starting-state captures.",
    "revision": "9a08c8c6cb0a371fbc999072ef6e9e227af297dc-dirty",
    "digest": "cd16e756b0f35055e5d302a989c2e82f98842028bb05b5d84b106410055ce6ae",
    "observed": "The setup backend race suite and all 22 tests across the three UI files passed. The desktop browser journey passed all four cases, including the slow-launch Starting status and cleanup failure path; desktop and phone captures show the Starting status and both task actions in the existing setup card.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/task03-backend-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/task03-web-final.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/task06-desktop-e2e-final.log",
      "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets/environment-setup-agent-journey--setup-run-starting.png",
      "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets/environment-setup-agent-journey--setup-run-starting-phone.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/task03-backend-race.log": "821eda63b1f1123b333107be490131d7dd8eebada7a0938f138310993c8734b7",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/task03-web-final.log": "faf33874691d3b2f6b1f61564c16c032faad9bf73896f891c33e10bab29a25ac",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/task06-desktop-e2e-final.log": "3513e624d58b786ab2b2cf1cd85ceb86bcd8d92bf2abf5dbbe763ee9115e17a4",
      "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets/environment-setup-agent-journey--setup-run-starting-phone.png": "f5b14f806b3107a550b96c1bb956dc0c96eac35612d56581f650b170546c3bda",
      "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets/environment-setup-agent-journey--setup-run-starting.png": "14536e3574b77a6080aef82db9d245c4bb23ea98e231c77d90860547b66997dd"
    },
    "review": {
      "desktop": {
        "capture": "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets/environment-setup-agent-journey--setup-run-starting.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The persisted run status stays within the existing Environment setup card.",
        "visual": "The Starting label and two task actions remain readable on desktop."
      },
      "phone": {
        "capture": "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets/environment-setup-agent-journey--setup-run-starting-phone.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The phone uses the same compact setup card and action row.",
        "visual": "The Starting label and both actions fit the phone card without clipping."
      }
    }
  },
  {
    "id": "setup-starting-run",
    "attempt": 3,
    "revision": "9a08c8c6cb0a371fbc999072ef6e9e227af297dc-dirty",
    "digest": "3232a637dcc4c5c1db55144851dd862933fb22d21e42a6123c4094d42198a74f",
    "observed": "The delayed launch handler returned the persisted starting run; launch failure and startup recovery regressions passed. The affected desktop and mobile setup journeys passed, and the focused profile/task UI suites passed 29 tests.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/round5-backend-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/round5-web-vitest.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/round5-desktop-e2e.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/round5-mobile-e2e.log",
      "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets/environment-setup-agent-journey--setup-run-starting.png",
      "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets/environment-setup-agent-journey--setup-run-starting-phone.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/round5-backend-race.log": "d87256271e7a9765dddb12d44ba4a412647e687961c71aba012d01b58e13c21e",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/round5-desktop-e2e.log": "ca482757f80ab9c3138fef16434102f3f4f68e88050a8a8106dcce36613434d6",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/round5-mobile-e2e.log": "739628e5247689fba6d104cf2bad6b53533e6c8ce8626f074e228a5c657dcc5c",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/round5-web-vitest.log": "6992d45eb94d75914dcefd00a54a1f5b107cde179c51e87893db8dba49e88c9d",
      "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets/environment-setup-agent-journey--setup-run-starting-phone.png": "f5b14f806b3107a550b96c1bb956dc0c96eac35612d56581f650b170546c3bda",
      "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets/environment-setup-agent-journey--setup-run-starting.png": "14536e3574b77a6080aef82db9d245c4bb23ea98e231c77d90860547b66997dd"
    },
    "resolution": "Rechecked the slow-launch response, failure persistence and setup journeys against the current candidate.",
    "review": {
      "desktop": {
        "capture": "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets/environment-setup-agent-journey--setup-run-starting.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Starting feedback stays inside the existing setup card.",
        "visual": "The status and task actions remain readable on desktop."
      },
      "phone": {
        "capture": "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets/environment-setup-agent-journey--setup-run-starting-phone.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The compact phone setup card keeps the status with its task actions.",
        "visual": "The status and actions fit without clipping on phone."
      }
    }
  },
  {
    "id": "setup-starting-run",
    "attempt": 4,
    "revision": "36e6aafec314607f698a66ed86e0ced053790135-dirty",
    "digest": "02d235f5a8cefdc56a723ff51dc48b0e9bca4ca3c039fcafe9ad96049b71c7df",
    "observed": "Environment setup, handler and UI tests passed; the persisted starting state remained visible while launch was pending.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/desktop-e2e.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/mobile-e2e.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/setup-mcp-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/task03-backend-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/task03-web-vitest.log",
      "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets/environment-setup-agent-journey-shows-the-persisted-starting-state-while-the-setup-launcher-is-pending--setup-run-starting-phone.png",
      "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets/environment-setup-agent-journey-shows-the-persisted-starting-state-while-the-setup-launcher-is-pending--setup-run-starting.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/desktop-e2e.log": "1b5fd2d0895ca8c6a000d87d88445ee8cc1eb03ca335e3f3669840cdb32d74f3",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/mobile-e2e.log": "6f028d5527b430a00be9e40d059b5954acdc3aad90c79794a9448933521fc20c",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md": "ba34a0622806a34e058889c31f7119dc4bb0169354a1f2c2c324b431d3a00b54",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/setup-mcp-race.log": "3c43a2adc68f0fdf5955aa29207cfec52f08ee6681af890a744db7a4acddf0eb",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md": "d271ee7203c8dc288424cbe1c40d0d7619c4e087240bbce015cbbd5e8e0a034f",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/task03-backend-race.log": "821eda63b1f1123b333107be490131d7dd8eebada7a0938f138310993c8734b7",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/task03-web-vitest.log": "50e079a8f78f8754d49f13d6cbddc594932ccdd7afa0e699c5e82087784e78c1",
      "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets/environment-setup-agent-journey-shows-the-persisted-starting-state-while-the-setup-launcher-is-pending--setup-run-starting-phone.png": "54396716fb6ae6b72973b03d419d6303483c4c4023ab7d95b30a5783de4f3faf",
      "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets/environment-setup-agent-journey-shows-the-persisted-starting-state-while-the-setup-launcher-is-pending--setup-run-starting.png": "5703db781d9f42f093622e4b7cf5cfe3874ab852ef7f67a4b78ff37191cbde36"
    },
    "resolution": "Refreshed against the final post-merge review-fix tree and validated with current package and browser checks.",
    "review": {
      "desktop": {
        "capture": "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets/environment-setup-agent-journey-shows-the-persisted-starting-state-while-the-setup-launcher-is-pending--setup-run-starting.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The desktop flow keeps the setup state and its primary action in the existing panel structure.",
        "visual": "The desktop capture keeps the setup status, controls and content readable at the tested viewport."
      },
      "phone": {
        "capture": "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets/environment-setup-agent-journey-shows-the-persisted-starting-state-while-the-setup-launcher-is-pending--setup-run-starting-phone.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The phone flow keeps the setup state and its primary action in the existing panel structure.",
        "visual": "The phone capture keeps the setup status, controls and content readable at the tested viewport."
      }
    }
  },
  {
    "id": "setup-starting-run",
    "attempt": 5,
    "revision": "c04518769ecdb00226c3f710435930a68259e453-dirty",
    "digest": "c8f9634a20ce2c73275d971a9151847f7c039fe0f435fbff5bc261bedca64e02",
    "observed": "Prior scenario-specific checks and captures remain valid for this behavior. The final environment-setup race suite and changed Go lint passed; current setup UI tests, fast type-check, lint and Prettier passed where relevant.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/desktop-e2e.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/mobile-e2e.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/setup-mcp-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/task03-backend-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/task03-web-vitest.log",
      "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets/environment-setup-agent-journey-shows-the-persisted-starting-state-while-the-setup-launcher-is-pending--setup-run-starting-phone.png",
      "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets/environment-setup-agent-journey-shows-the-persisted-starting-state-while-the-setup-launcher-is-pending--setup-run-starting.png",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/environmentsetup-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/go-changed-lint.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/desktop-e2e.log": "1b5fd2d0895ca8c6a000d87d88445ee8cc1eb03ca335e3f3669840cdb32d74f3",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/mobile-e2e.log": "6f028d5527b430a00be9e40d059b5954acdc3aad90c79794a9448933521fc20c",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md": "ba34a0622806a34e058889c31f7119dc4bb0169354a1f2c2c324b431d3a00b54",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/setup-mcp-race.log": "3c43a2adc68f0fdf5955aa29207cfec52f08ee6681af890a744db7a4acddf0eb",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md": "d271ee7203c8dc288424cbe1c40d0d7619c4e087240bbce015cbbd5e8e0a034f",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/task03-backend-race.log": "821eda63b1f1123b333107be490131d7dd8eebada7a0938f138310993c8734b7",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/task03-web-vitest.log": "50e079a8f78f8754d49f13d6cbddc594932ccdd7afa0e699c5e82087784e78c1",
      "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets/environment-setup-agent-journey-shows-the-persisted-starting-state-while-the-setup-launcher-is-pending--setup-run-starting-phone.png": "54396716fb6ae6b72973b03d419d6303483c4c4023ab7d95b30a5783de4f3faf",
      "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets/environment-setup-agent-journey-shows-the-persisted-starting-state-while-the-setup-launcher-is-pending--setup-run-starting.png": "5703db781d9f42f093622e4b7cf5cfe3874ab852ef7f67a4b78ff37191cbde36",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/environmentsetup-race.log": "aa599b9ff49afa9abc53f4d880efd707fd0c5f93bce322b7f6c3ac370906bb17",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/go-changed-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "resolution": "Refreshed against the current package inputs. Preserved prior focused evidence and captures; added current regression checks for any affected setup worker or UI behavior.",
    "review": {
      "desktop": {
        "capture": "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets/environment-setup-agent-journey-shows-the-persisted-starting-state-while-the-setup-launcher-is-pending--setup-run-starting.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The desktop flow keeps the setup state and its primary action in the existing panel structure.",
        "visual": "The desktop capture keeps the setup status, controls and content readable at the tested viewport."
      },
      "phone": {
        "capture": "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets/environment-setup-agent-journey-shows-the-persisted-starting-state-while-the-setup-launcher-is-pending--setup-run-starting-phone.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The phone flow keeps the setup state and its primary action in the existing panel structure.",
        "visual": "The phone capture keeps the setup status, controls and content readable at the tested viewport."
      }
    }
  },
  {
    "id": "setup-starting-run",
    "attempt": 6,
    "revision": "3ca3fd8c77a6a95feac3e32fa6744a3ad6daa558-dirty",
    "digest": "1321888ebb0ebc8edeec71a019cf1fd277ab30bedb565db388d2d7ab1343c79b",
    "observed": "Prior scenario-specific checks and captures remain valid for this behavior. The final environment-setup race suite and changed Go lint passed; current setup UI tests, fast type-check, lint and Prettier passed where relevant.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/desktop-e2e.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/mobile-e2e.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/integrated-desktop-final.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/integrated-mobile-final.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/stopped-check-vitest-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/desktop-e2e.log": "1b5fd2d0895ca8c6a000d87d88445ee8cc1eb03ca335e3f3669840cdb32d74f3",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/mobile-e2e.log": "6f028d5527b430a00be9e40d059b5954acdc3aad90c79794a9448933521fc20c",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/integrated-desktop-final.log": "ddf0e867faeaac68891c1da21526e7fd5bbcf2a3cfa8fa6540bec17f39e89c1b",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/integrated-mobile-final.log": "29f62538d83c683d15e1a3b604ecca08b0fc76e157786ee80d7d742030fe8912",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/stopped-check-vitest-final.log": "a6da110ccf01d7fdf21c26f46f5e6b48c3dd707a147e2313104d19bcc4ab9244",
      "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets-history/run.tU3oAr86/assets/environment-setup-agent-journey-shows-the-persisted-starting-state-while-the-setup-launcher-is-pending--setup-run-starting.png": "316bd39c7a0519eb9b74b4db63e2207dfd076026396e06f9fa92c17b1dd0649a",
      "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets-history/run.tU3oAr86/assets/environment-setup-agent-journey-shows-the-persisted-starting-state-while-the-setup-launcher-is-pending--setup-run-starting-phone.png": "05e180de2047c474cff31a417534f5eb6514fc0b537617315e58550650861170"
    },
    "resolution": "Revalidated the passing implementation evidence against the final package inputs; focused or integrated checks were rerun for changed UI behavior.",
    "review": {
      "desktop": {
        "capture": "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets-history/run.tU3oAr86/assets/environment-setup-agent-journey-shows-the-persisted-starting-state-while-the-setup-launcher-is-pending--setup-run-starting.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The desktop flow keeps the setup state and its primary action in the existing panel structure.",
        "visual": "The desktop capture keeps the setup status, controls and content readable at the tested viewport."
      },
      "phone": {
        "capture": "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets-history/run.tU3oAr86/assets/environment-setup-agent-journey-shows-the-persisted-starting-state-while-the-setup-launcher-is-pending--setup-run-starting-phone.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The phone flow keeps the setup state and its primary action in the existing panel structure.",
        "visual": "The phone capture keeps the setup status, controls and content readable at the tested viewport."
      }
    }
  },
  {
    "id": "setup-starting-run",
    "attempt": 7,
    "revision": "58a45fe3249d6a3df7b7c9753f8a83db4fd8705d",
    "digest": "66d62d51819ab178312a6ee578b589452bc133393255ff64fbd647223a628ff1",
    "observed": "The setup service, SQLite and backend app race tests passed; the setup dialog, profile section and Saved panel passed 30 tests. Desktop and phone browser runs passed 5 and 3 tests, including the persisted Starting state and workspace restoration.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/final-plan-refresh/task03-backend-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/final-plan-refresh/task03-web-vitest.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/final-plan-refresh/desktop-e2e.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/final-plan-refresh/mobile-e2e.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/final-plan-refresh/task03-backend-race.log": "9a1d48083768903437e3a6883c223cae7d99690ffe471bba49a344492c363c6b",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/final-plan-refresh/task03-web-vitest.log": "0fefe9292bf3508e0528973295b2483dad08dfe7be487b5bebf7edab76fdf136",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/final-plan-refresh/desktop-e2e.log": "f58405075174dc4251aa4aa5e89788d42179e11e530e48324e59204b2412a846",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/final-plan-refresh/mobile-e2e.log": "c704e73f55c2d63f1b87a2da1fa2fa1417e04a99047929b01f44f852c3658c5c",
      "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets-history/run.5dHvhSSv/assets/environment-setup-agent-journey-shows-the-persisted-starting-state-while-the-setup-launcher-is-pending--setup-run-starting.png": "316bd39c7a0519eb9b74b4db63e2207dfd076026396e06f9fa92c17b1dd0649a",
      "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets-history/run.5dHvhSSv/assets/environment-setup-agent-journey-shows-the-persisted-starting-state-while-the-setup-launcher-is-pending--setup-run-starting-phone.png": "cb7922a3751e9dc563d027a602ae28e198a31d6369391f02fe21111ccf6ddb85"
    },
    "resolution": "Reran launch, UI and desktop/phone journey checks after rebasing onto main; inspected current Starting captures at both viewports.",
    "review": {
      "desktop": {
        "capture": "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets-history/run.5dHvhSSv/assets/environment-setup-agent-journey-shows-the-persisted-starting-state-while-the-setup-launcher-is-pending--setup-run-starting.png",
        "simplicity_verdict": "pass",
        "simplicity": "The starting run appears in the existing setup card with Open setup task and Stop setup controls visible.",
        "visual_verdict": "pass",
        "visual": "The progress row, starting status and actions stay aligned and readable."
      },
      "phone": {
        "capture": "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets-history/run.5dHvhSSv/assets/environment-setup-agent-journey-shows-the-persisted-starting-state-while-the-setup-launcher-is-pending--setup-run-starting-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same starting state and its two task actions remain within the existing phone card.",
        "visual_verdict": "pass",
        "visual": "The progress row, status and controls fit without clipping."
      }
    }
  },
  {
    "id": "setup-starting-run",
    "attempt": 8,
    "revision": "58a45fe3249d6a3df7b7c9753f8a83db4fd8705d",
    "digest": "86b1a8b17294021a8e5472f2044e8b98c0d77ec9454d678ec908a1d0d0ea8cba",
    "observed": "Setup service, SQLite and backend-app race tests passed; the setup dialog, profile section and Saved panel passed 30 tests. Desktop Chromium passed 5 and mobile-chrome passed 3 setup/workspace tests, including the persisted Starting state.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/final-plan-refresh/task03-backend-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/final-plan-refresh/task03-web-vitest.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/final-plan-refresh/desktop-e2e.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/final-plan-refresh/mobile-e2e.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/final-plan-refresh/task03-backend-race.log": "9a1d48083768903437e3a6883c223cae7d99690ffe471bba49a344492c363c6b",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/final-plan-refresh/task03-web-vitest.log": "0fefe9292bf3508e0528973295b2483dad08dfe7be487b5bebf7edab76fdf136",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/final-plan-refresh/desktop-e2e.log": "f58405075174dc4251aa4aa5e89788d42179e11e530e48324e59204b2412a846",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/final-plan-refresh/mobile-e2e.log": "c704e73f55c2d63f1b87a2da1fa2fa1417e04a99047929b01f44f852c3658c5c",
      "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets-history/run.5dHvhSSv/assets/environment-setup-agent-journey-shows-the-persisted-starting-state-while-the-setup-launcher-is-pending--setup-run-starting.png": "316bd39c7a0519eb9b74b4db63e2207dfd076026396e06f9fa92c17b1dd0649a",
      "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets-history/run.5dHvhSSv/assets/environment-setup-agent-journey-shows-the-persisted-starting-state-while-the-setup-launcher-is-pending--setup-run-starting-phone.png": "cb7922a3751e9dc563d027a602ae28e198a31d6369391f02fe21111ccf6ddb85"
    },
    "resolution": "Rebound the launch and visible Starting-state proof to the finalized package inputs; inspected the current desktop and phone captures.",
    "review": {
      "desktop": {
        "capture": "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets-history/run.5dHvhSSv/assets/environment-setup-agent-journey-shows-the-persisted-starting-state-while-the-setup-launcher-is-pending--setup-run-starting.png",
        "simplicity_verdict": "pass",
        "simplicity": "The starting run appears with its task actions in the existing setup card.",
        "visual_verdict": "pass",
        "visual": "The status and actions remain aligned and readable."
      },
      "phone": {
        "capture": "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets-history/run.5dHvhSSv/assets/environment-setup-agent-journey-shows-the-persisted-starting-state-while-the-setup-launcher-is-pending--setup-run-starting-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The starting run and its actions remain in the phone card.",
        "visual_verdict": "pass",
        "visual": "Status and controls fit without clipping."
      }
    }
  }
]
```
