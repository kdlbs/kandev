---
id: "08-setup-cleanup-recovery"
specification_version: 1
title: "Preserve setup cleanup recovery across timeouts and terminal runs"
status: done
wave: 8
depends_on:
  - "07-sprites-token-fallback"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-ENVIRONMENT-SETUP-002
acceptance_criteria:
  - AC-EXECUTORS-ENVIRONMENT-SETUP-002.8
  - AC-EXECUTORS-ENVIRONMENT-SETUP-002.9
  - AC-EXECUTORS-ENVIRONMENT-SETUP-002.10
system_design:
  - ../../specs/executors/system-design/environment-setup.md
---

# Task 08: Preserve setup cleanup recovery across timeouts and terminal runs

## Summary

Give setup session completion and environment release separate budgets, then
persist errors using a fresh bounded context. Record failed task deletion for
cancelled and failed runs, and use one retry endpoint to finish cleanup for
finished, failed or cancelled runs.

## In scope

- Fresh store contexts for setup and clean-check cleanup outcomes.
- Durable cleanup errors when release or deletion fails, including startup and launch failure cleanup.
- A shared terminal-run retry path and UI for retrying the recorded setup task.
- Context-aware tests for timed-out release, failed deletion and successful retry.

## Out of scope

- Clean-check retry UX redesign.
- Retry of failed setup session launch, which retains its existing action.

## Acceptance

- A release that exhausts its context still records the run as finished with a short cleanup error.
- Failed and cancelled runs retain deletion errors and clear them only after the recorded task is deleted or confirmed absent.
- A launch failure remains visible alongside a separate Retry removal action when its cleanup failed.

## ASCII UI preview

Profile cleanup error states (same compact card style as [UI-03 in the plan](plan.md#ui-03-saved-setup-with-cleanup-failure)):

```text
Desktop
| Setup launch failed: <reason>       [Retry setup] |
| Could not remove the setup environment.    [Retry removal] |

Phone
| Setup launch failed: <reason> |
| [Retry setup]                  |
| Could not remove the setup environment.     |
| [Retry removal]                |
```

The launch reason and release failure remain separate; the single additional
control retries cleanup of the same task. Copy is illustrative and localized.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/environmentsetup/checks.go","apps/backend/internal/environmentsetup/recovery.go","apps/backend/internal/environmentsetup/runs.go","apps/backend/internal/environmentsetup/runs_cleanup_test.go","apps/backend/internal/environmentsetup/runs_cleanup_timeout_test.go","apps/backend/internal/environmentsetup/runs_async_test.go","apps/backend/internal/environmentsetup/service.go","apps/backend/internal/environmentsetup/service_test.go","apps/web/components/settings/environment-setup/environment-setup-section-model.ts","apps/web/components/settings/environment-setup/environment-setup-section-parts.tsx","apps/web/components/settings/environment-setup/environment-setup-overview.tsx","apps/web/components/settings/environment-setup/environment-setup-section.test.tsx","apps/web/components/task/environment-setup/setup-panel.tsx","apps/web/components/task/environment-setup/setup-panel.test.tsx","docs/specs/executors/requirements/environment-setup.md","docs/specs/executors/system-design/environment-setup.md"],"scenarios":[{"id":"cleanup-timeout-is-persisted","ac":["AC-EXECUTORS-ENVIRONMENT-SETUP-002.8","AC-EXECUTORS-ENVIRONMENT-SETUP-002.10"],"owner":"08-setup-cleanup-recovery","risk":"high","cadence":"early","setup":"Make session completion and reset each consume their own context budget; make reset and clean-check deletion block until expiry and use a store fake that returns ctx.Err() for expired contexts.","action":"Save the setup, then exercise clean-check task cleanup with a timed-out deletion.","expected":"The run reaches finished with cleanup_error persisted even after reset timeout; the clean-check cleanup error is also stored with a live fresh context.","check":"Run context-aware environment setup service tests under the race detector.","surfaces":[]},{"id":"terminal-run-cleanup-retry","ac":["AC-EXECUTORS-ENVIRONMENT-SETUP-002.9","AC-EXECUTORS-ENVIRONMENT-SETUP-002.10"],"owner":"08-setup-cleanup-recovery","setup":"Make task deletion fail once for cancellation and for a failed launch.","action":"Reload the profile run issue, retry removal, and allow deletion to succeed.","expected":"Cancelled and failed runs retain cleanup_error, show Retry removal, delete the exact task on retry, and clear the error after success.","check":"Run service and profile/task UI tests.","surfaces":["desktop","phone"]}]}
```

## Verification

```bash
(cd apps/backend && go test -trimpath -race ./internal/environmentsetup -run '^(TestEnvironmentSetupFinishRunStoresAndRetriesCleanupErrorAfterTimeout|TestEnvironmentSetupSessionCompletionAndReleaseHaveSeparateBudgets|TestEnvironmentSetupCleanupCheckStoresErrorAfterTimeout|TestEnvironmentSetupRunCleanupRetriesFailedAndCancelledRuns|TestEnvironmentSetupRunCleanupRetryTreatsMissingTaskAsSuccess|TestEnvironmentSetupFinishRunStoresAndRetriesCleanupError|TestEnvironmentSetupCancelRunPersistsBeforeCancellingLaunch|TestEnvironmentSetupCancelRunCancelsInFlightLaunch|TestEnvironmentSetupRunLaunchFailurePersistsForReload)$' -count=1)
(cd apps/web && pnpm exec vitest run components/settings/environment-setup/environment-setup-section.test.tsx components/task/environment-setup/setup-panel.test.tsx)
```

## Files likely touched

- `apps/backend/internal/environmentsetup/checks.go`
- `apps/backend/internal/environmentsetup/recovery.go`
- `apps/backend/internal/environmentsetup/runs.go`
- `apps/backend/internal/environmentsetup/runs_cleanup_test.go`
- `apps/backend/internal/environmentsetup/runs_cleanup_timeout_test.go`
- `apps/backend/internal/environmentsetup/runs_async_test.go`
- `apps/backend/internal/environmentsetup/service.go`
- Setup profile and task panel components, models and tests under `apps/web/components/`
- Requirement and design documents for remote environment setup

## Dependencies

Task 07.

## Risks

- The persisted state must distinguish successful task release from a timeout whose provider call may have completed after its request deadline.

## Parallelism

`sequential`

## Inputs

- `AC-EXECUTORS-ENVIRONMENT-SETUP-002.8`, `.9` and `.10`.
- Existing setup cleanup retry and cancellation tests.

## Results

Timeout persistence, terminal-run retry and focused profile/task UI regressions passed.

```json
[
  {
    "id": "cleanup-timeout-is-persisted",
    "attempt": 1,
    "revision": "9a08c8c6cb0a371fbc999072ef6e9e227af297dc-dirty",
    "digest": "70c8afcecfa4650fa307444ce0cce07faaf48356adf812e273a4c3e9f45f942a",
    "observed": "The reset timeout test uses a store that honors ctx.Err(); the run reaches finished and records cleanup_error using a fresh store context. Clean-check cleanup also records its timeout, and completion and release use separate budgets.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/round5-backend-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/round5-web-vitest.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/round5-backend-race.log": "d87256271e7a9765dddb12d44ba4a412647e687961c71aba012d01b58e13c21e",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/round5-web-vitest.log": "6992d45eb94d75914dcefd00a54a1f5b107cde179c51e87893db8dba49e88c9d"
    }
  },
  {
    "id": "terminal-run-cleanup-retry",
    "attempt": 1,
    "revision": "9a08c8c6cb0a371fbc999072ef6e9e227af297dc-dirty",
    "digest": "70c8afcecfa4650fa307444ce0cce07faaf48356adf812e273a4c3e9f45f942a",
    "observed": "Failed and cancelled task deletion errors persisted and were cleared after retry; failed launch reason remains separate from the Retry removal action. The focused profile and task UI suites passed.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/round5-backend-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/round5-web-vitest.log",
      "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets/environment-setup-agent-journey--setup-cleanup-retry.png",
      "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets/environment-setup-agent-journey--setup-cleanup-retry-phone.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/round5-backend-race.log": "d87256271e7a9765dddb12d44ba4a412647e687961c71aba012d01b58e13c21e",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/round5-web-vitest.log": "6992d45eb94d75914dcefd00a54a1f5b107cde179c51e87893db8dba49e88c9d",
      "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets/environment-setup-agent-journey--setup-cleanup-retry-phone.png": "0d0f061ba27a4e64ea7e6b87d7a964fa5b4b4a20abf98c8114b5606c246f318c",
      "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets/environment-setup-agent-journey--setup-cleanup-retry.png": "429a4eb45516af5fb39cde6fbc9e05b83ae748b0e2e60d63c172abf24673726a"
    },
    "review": {
      "desktop": {
        "capture": "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets/environment-setup-agent-journey--setup-cleanup-retry.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The launch error and cleanup recovery use the existing notice pattern with one retry action for each failure.",
        "visual": "The short cleanup line and Retry removal control remain readable on desktop."
      },
      "phone": {
        "capture": "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets/environment-setup-agent-journey--setup-cleanup-retry-phone.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The cleanup retry stays in the existing compact phone panel.",
        "visual": "The cleanup line and Retry removal control remain readable on phone."
      }
    }
  },
  {
    "id": "cleanup-timeout-is-persisted",
    "attempt": 2,
    "revision": "36e6aafec314607f698a66ed86e0ced053790135-dirty",
    "digest": "ef5b1fd6017a16fd916d93f0a2f6ccb92e5dc5f5b64a0579374f4b0bbc6cd880",
    "observed": "Context-aware cleanup tests passed for persistence of release errors after cleanup timeout.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/task04-backend-race.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log": "2c4c19d8309235867f53a71df6771457fa260b854a7d116489de9441b79f0074",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md": "ba34a0622806a34e058889c31f7119dc4bb0169354a1f2c2c324b431d3a00b54",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md": "d271ee7203c8dc288424cbe1c40d0d7619c4e087240bbce015cbbd5e8e0a034f",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/task04-backend-race.log": "147a9b85f7ea520afcaf58d0bc4b4f9e8b51274d3808c77256fc43661962a722"
    },
    "resolution": "Refreshed against the final post-merge review-fix tree and validated with current package and browser checks."
  },
  {
    "id": "terminal-run-cleanup-retry",
    "attempt": 2,
    "revision": "36e6aafec314607f698a66ed86e0ced053790135-dirty",
    "digest": "ef5b1fd6017a16fd916d93f0a2f6ccb92e5dc5f5b64a0579374f4b0bbc6cd880",
    "observed": "Backend and desktop/phone tests passed for retrying cleanup from terminal setup runs.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/desktop-e2e.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/mobile-e2e.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/task04-web-vitest.log",
      "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets/environment-setup-agent-journey-shows-a-saved-setup-cleanup-error-with-one-retry-action--setup-cleanup-retry-phone.png",
      "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets/environment-setup-agent-journey-shows-a-saved-setup-cleanup-error-with-one-retry-action--setup-cleanup-retry.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/desktop-e2e.log": "1b5fd2d0895ca8c6a000d87d88445ee8cc1eb03ca335e3f3669840cdb32d74f3",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log": "2c4c19d8309235867f53a71df6771457fa260b854a7d116489de9441b79f0074",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/mobile-e2e.log": "6f028d5527b430a00be9e40d059b5954acdc3aad90c79794a9448933521fc20c",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md": "ba34a0622806a34e058889c31f7119dc4bb0169354a1f2c2c324b431d3a00b54",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md": "d271ee7203c8dc288424cbe1c40d0d7619c4e087240bbce015cbbd5e8e0a034f",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/task04-web-vitest.log": "4d9215dd85bcf2a91af982abea05a33297b3a7051dcf76e39b3dc5062d9f57d0",
      "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets/environment-setup-agent-journey-shows-a-saved-setup-cleanup-error-with-one-retry-action--setup-cleanup-retry-phone.png": "71cc61d6e8bbafd9bacd10f28babba9f1cc4265a327da00732c2faafa1ec2af4",
      "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets/environment-setup-agent-journey-shows-a-saved-setup-cleanup-error-with-one-retry-action--setup-cleanup-retry.png": "b2ff7ed17011a183c38791a5f437cdefb939d504b36706d54b85cc6f1945872a"
    },
    "resolution": "Refreshed against the final post-merge review-fix tree and validated with current package and browser checks.",
    "review": {
      "desktop": {
        "capture": "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets/environment-setup-agent-journey-shows-a-saved-setup-cleanup-error-with-one-retry-action--setup-cleanup-retry.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The desktop flow keeps the setup state and its primary action in the existing panel structure.",
        "visual": "The desktop capture keeps the setup status, controls and content readable at the tested viewport."
      },
      "phone": {
        "capture": "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets/environment-setup-agent-journey-shows-a-saved-setup-cleanup-error-with-one-retry-action--setup-cleanup-retry-phone.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The phone flow keeps the setup state and its primary action in the existing panel structure.",
        "visual": "The phone capture keeps the setup status, controls and content readable at the tested viewport."
      }
    }
  },
  {
    "id": "cleanup-timeout-is-persisted",
    "attempt": 3,
    "revision": "c04518769ecdb00226c3f710435930a68259e453-dirty",
    "digest": "6944904a85c3e8fbe8b0f37818af7d64cb8210c521a1f1ebe9cedd8ee6fa1c3e",
    "observed": "Prior scenario-specific checks and captures remain valid for this behavior. The final environment-setup race suite and changed Go lint passed; current setup UI tests, fast type-check, lint and Prettier passed where relevant.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/task04-backend-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/environmentsetup-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/go-changed-lint.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log": "2c4c19d8309235867f53a71df6771457fa260b854a7d116489de9441b79f0074",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md": "ba34a0622806a34e058889c31f7119dc4bb0169354a1f2c2c324b431d3a00b54",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md": "d271ee7203c8dc288424cbe1c40d0d7619c4e087240bbce015cbbd5e8e0a034f",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/task04-backend-race.log": "147a9b85f7ea520afcaf58d0bc4b4f9e8b51274d3808c77256fc43661962a722",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/environmentsetup-race.log": "aa599b9ff49afa9abc53f4d880efd707fd0c5f93bce322b7f6c3ac370906bb17",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/go-changed-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "resolution": "Refreshed against the current package inputs. Preserved prior focused evidence and captures; added current regression checks for any affected setup worker or UI behavior."
  },
  {
    "id": "terminal-run-cleanup-retry",
    "attempt": 3,
    "revision": "c04518769ecdb00226c3f710435930a68259e453-dirty",
    "digest": "6944904a85c3e8fbe8b0f37818af7d64cb8210c521a1f1ebe9cedd8ee6fa1c3e",
    "observed": "Prior scenario-specific checks and captures remain valid for this behavior. The final environment-setup race suite and changed Go lint passed; current setup UI tests, fast type-check, lint and Prettier passed where relevant.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/desktop-e2e.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/mobile-e2e.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/task04-web-vitest.log",
      "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets/environment-setup-agent-journey-shows-a-saved-setup-cleanup-error-with-one-retry-action--setup-cleanup-retry-phone.png",
      "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets/environment-setup-agent-journey-shows-a-saved-setup-cleanup-error-with-one-retry-action--setup-cleanup-retry.png",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/environmentsetup-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/go-changed-lint.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/desktop-e2e.log": "1b5fd2d0895ca8c6a000d87d88445ee8cc1eb03ca335e3f3669840cdb32d74f3",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log": "2c4c19d8309235867f53a71df6771457fa260b854a7d116489de9441b79f0074",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/mobile-e2e.log": "6f028d5527b430a00be9e40d059b5954acdc3aad90c79794a9448933521fc20c",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md": "ba34a0622806a34e058889c31f7119dc4bb0169354a1f2c2c324b431d3a00b54",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md": "d271ee7203c8dc288424cbe1c40d0d7619c4e087240bbce015cbbd5e8e0a034f",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/task04-web-vitest.log": "4d9215dd85bcf2a91af982abea05a33297b3a7051dcf76e39b3dc5062d9f57d0",
      "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets/environment-setup-agent-journey-shows-a-saved-setup-cleanup-error-with-one-retry-action--setup-cleanup-retry-phone.png": "71cc61d6e8bbafd9bacd10f28babba9f1cc4265a327da00732c2faafa1ec2af4",
      "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets/environment-setup-agent-journey-shows-a-saved-setup-cleanup-error-with-one-retry-action--setup-cleanup-retry.png": "b2ff7ed17011a183c38791a5f437cdefb939d504b36706d54b85cc6f1945872a",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/environmentsetup-race.log": "aa599b9ff49afa9abc53f4d880efd707fd0c5f93bce322b7f6c3ac370906bb17",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/go-changed-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "resolution": "Refreshed against the current package inputs. Preserved prior focused evidence and captures; added current regression checks for any affected setup worker or UI behavior.",
    "review": {
      "desktop": {
        "capture": "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets/environment-setup-agent-journey-shows-a-saved-setup-cleanup-error-with-one-retry-action--setup-cleanup-retry.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The desktop flow keeps the setup state and its primary action in the existing panel structure.",
        "visual": "The desktop capture keeps the setup status, controls and content readable at the tested viewport."
      },
      "phone": {
        "capture": "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets/environment-setup-agent-journey-shows-a-saved-setup-cleanup-error-with-one-retry-action--setup-cleanup-retry-phone.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The phone flow keeps the setup state and its primary action in the existing panel structure.",
        "visual": "The phone capture keeps the setup status, controls and content readable at the tested viewport."
      }
    }
  },
  {
    "id": "cleanup-timeout-is-persisted",
    "attempt": 4,
    "revision": "3ca3fd8c77a6a95feac3e32fa6744a3ad6daa558-dirty",
    "digest": "8e06576fbe5746aceddcdc182af632872648fe1c818cc849d7253db5c39b64b0",
    "observed": "Prior scenario-specific checks and captures remain valid for this behavior. The final environment-setup race suite and changed Go lint passed; current setup UI tests, fast type-check, lint and Prettier passed where relevant.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/task04-backend-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/environmentsetup-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/stopped-check-vitest-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log": "2c4c19d8309235867f53a71df6771457fa260b854a7d116489de9441b79f0074",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/task04-backend-race.log": "147a9b85f7ea520afcaf58d0bc4b4f9e8b51274d3808c77256fc43661962a722",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/environmentsetup-race.log": "aa599b9ff49afa9abc53f4d880efd707fd0c5f93bce322b7f6c3ac370906bb17",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/stopped-check-vitest-final.log": "a6da110ccf01d7fdf21c26f46f5e6b48c3dd707a147e2313104d19bcc4ab9244"
    },
    "resolution": "Revalidated the passing implementation evidence against the final package inputs; focused or integrated checks were rerun for changed UI behavior."
  },
  {
    "id": "terminal-run-cleanup-retry",
    "attempt": 4,
    "revision": "3ca3fd8c77a6a95feac3e32fa6744a3ad6daa558-dirty",
    "digest": "8e06576fbe5746aceddcdc182af632872648fe1c818cc849d7253db5c39b64b0",
    "observed": "Prior scenario-specific checks and captures remain valid for this behavior. The final environment-setup race suite and changed Go lint passed; current setup UI tests, fast type-check, lint and Prettier passed where relevant.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/desktop-e2e.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/integrated-desktop-final.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/integrated-mobile-final.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/stopped-check-vitest-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/desktop-e2e.log": "1b5fd2d0895ca8c6a000d87d88445ee8cc1eb03ca335e3f3669840cdb32d74f3",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log": "2c4c19d8309235867f53a71df6771457fa260b854a7d116489de9441b79f0074",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/integrated-desktop-final.log": "ddf0e867faeaac68891c1da21526e7fd5bbcf2a3cfa8fa6540bec17f39e89c1b",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/integrated-mobile-final.log": "29f62538d83c683d15e1a3b604ecca08b0fc76e157786ee80d7d742030fe8912",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/stopped-check-vitest-final.log": "a6da110ccf01d7fdf21c26f46f5e6b48c3dd707a147e2313104d19bcc4ab9244",
      "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets-history/run.tU3oAr86/assets/environment-setup-agent-journey-shows-a-saved-setup-cleanup-error-with-one-retry-action--setup-cleanup-retry.png": "dd2f60e017b4a21a61e12d2f36072a970c4f99629d6eee2408011e263fdd5bcc",
      "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets-history/run.tU3oAr86/assets/environment-setup-agent-journey-shows-a-saved-setup-cleanup-error-with-one-retry-action--setup-cleanup-retry-phone.png": "b5cbee3c0a9bd395224877ecb5624d11e2f2829139279b83150b3ab8cd2c739b"
    },
    "resolution": "Revalidated the passing implementation evidence against the final package inputs; focused or integrated checks were rerun for changed UI behavior.",
    "review": {
      "desktop": {
        "capture": "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets-history/run.tU3oAr86/assets/environment-setup-agent-journey-shows-a-saved-setup-cleanup-error-with-one-retry-action--setup-cleanup-retry.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The desktop flow keeps the setup state and its primary action in the existing panel structure.",
        "visual": "The desktop capture keeps the setup status, controls and content readable at the tested viewport."
      },
      "phone": {
        "capture": "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets-history/run.tU3oAr86/assets/environment-setup-agent-journey-shows-a-saved-setup-cleanup-error-with-one-retry-action--setup-cleanup-retry-phone.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The phone flow keeps the setup state and its primary action in the existing panel structure.",
        "visual": "The phone capture keeps the setup status, controls and content readable at the tested viewport."
      }
    }
  },
  {
    "id": "cleanup-timeout-is-persisted",
    "attempt": 5,
    "revision": "58a45fe3249d6a3df7b7c9753f8a83db4fd8705d",
    "digest": "138cc6ca1b30f53797218fc86d41ae820b6ca5da40a228d0ce62f69daf19818c",
    "observed": "Context-aware race tests passed for separate completion/release budgets, store writes after timeout, and persisted setup plus clean-check cleanup errors.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/final-plan-refresh/task04-08-backend-race.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/final-plan-refresh/task04-08-backend-race.log": "d7f7baf6e0b779f1b52ebbf03ba3b9a184c07009e51fffc417f3cf3ff786c104"
    },
    "resolution": "Rebound timeout-aware cleanup persistence proof to the finalized package inputs."
  },
  {
    "id": "terminal-run-cleanup-retry",
    "attempt": 5,
    "revision": "58a45fe3249d6a3df7b7c9753f8a83db4fd8705d",
    "digest": "138cc6ca1b30f53797218fc86d41ae820b6ca5da40a228d0ce62f69daf19818c",
    "observed": "Failed and cancelled task-deletion errors remain visible and retryable; profile and Saved panel tests passed, and desktop/phone setup journeys showed the single Retry removal action.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/final-plan-refresh/task04-08-backend-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/final-plan-refresh/task03-web-vitest.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/final-plan-refresh/desktop-e2e.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/final-plan-refresh/mobile-e2e.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/final-plan-refresh/task04-08-backend-race.log": "d7f7baf6e0b779f1b52ebbf03ba3b9a184c07009e51fffc417f3cf3ff786c104",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/final-plan-refresh/task03-web-vitest.log": "0fefe9292bf3508e0528973295b2483dad08dfe7be487b5bebf7edab76fdf136",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/final-plan-refresh/desktop-e2e.log": "f58405075174dc4251aa4aa5e89788d42179e11e530e48324e59204b2412a846",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/final-plan-refresh/mobile-e2e.log": "c704e73f55c2d63f1b87a2da1fa2fa1417e04a99047929b01f44f852c3658c5c",
      "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets-history/run.5dHvhSSv/assets/environment-setup-agent-journey-shows-a-saved-setup-cleanup-error-with-one-retry-action--setup-cleanup-retry.png": "dd2f60e017b4a21a61e12d2f36072a970c4f99629d6eee2408011e263fdd5bcc",
      "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets-history/run.5dHvhSSv/assets/environment-setup-agent-journey-shows-a-saved-setup-cleanup-error-with-one-retry-action--setup-cleanup-retry-phone.png": "b5cbee3c0a9bd395224877ecb5624d11e2f2829139279b83150b3ab8cd2c739b"
    },
    "resolution": "Rebound failed/cancelled run retry evidence to the finalized package inputs and inspected desktop and phone captures.",
    "review": {
      "desktop": {
        "capture": "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets-history/run.5dHvhSSv/assets/environment-setup-agent-journey-shows-a-saved-setup-cleanup-error-with-one-retry-action--setup-cleanup-retry.png",
        "simplicity_verdict": "pass",
        "simplicity": "One concise cleanup status and one retry action appear in the setup card.",
        "visual_verdict": "pass",
        "visual": "The cleanup message and retry control are readable and grouped."
      },
      "phone": {
        "capture": "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets-history/run.5dHvhSSv/assets/environment-setup-agent-journey-shows-a-saved-setup-cleanup-error-with-one-retry-action--setup-cleanup-retry-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The short cleanup status and single retry action fit the phone card.",
        "visual_verdict": "pass",
        "visual": "The message stays on one line and the retry control fits."
      }
    }
  }
]
```
