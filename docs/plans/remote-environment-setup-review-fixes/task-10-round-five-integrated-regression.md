---
id: "10-round-five-integrated-regression"
specification_version: 1
title: "Recheck round five changes and web checks"
status: done
wave: 10
depends_on:
  - "07-sprites-token-fallback"
  - "08-setup-cleanup-recovery"
  - "09-run-visibility-authorization"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-ENVIRONMENT-SETUP-002
  - REQ-EXECUTORS-ENVIRONMENT-SETUP-003
  - REQ-EXECUTORS-SPRITE-RUNTIME-001
system_design:
  - ../../specs/executors/system-design/environment-setup.md
  - ../../specs/executors/system-design/sprite-runtime.md
acceptance_criteria:
  - AC-EXECUTORS-ENVIRONMENT-SETUP-002.8
  - AC-EXECUTORS-ENVIRONMENT-SETUP-002.10
  - AC-EXECUTORS-ENVIRONMENT-SETUP-003.5
  - AC-EXECUTORS-SPRITE-RUNTIME-001.6
  - AC-EXECUTORS-SPRITE-RUNTIME-001.7
---

# Task 10: Recheck round five changes and web checks

## Summary

Repair the file-browser type narrowing and format affected setup UI files.
Recheck the focused review regressions and existing completed-workspace and
setup journeys after the changes are integrated.

## In scope

- File-browser `setupRun` narrowing and Prettier compliance.
- Web fast type-check and focused cleanup panel tests.
- Integrated backend and desktop/phone regressions.
- Specification, plan and diff validation.

## Out of scope

- Live provider, PostgreSQL, hosted CI or publishing.

## Acceptance

- Fast web type-check and Prettier check pass on changed web inputs.
- The completed-workspace and environment setup journeys pass on desktop and phone.
- The review fix plan and specifications validate with actual fresh results recorded.

## Scenarios

```json
{"version":1,"inputs":["apps/web/components/settings/environment-setup/environment-setup-overview.tsx","apps/web/components/settings/environment-setup/environment-setup-section-model.ts","apps/web/components/settings/environment-setup/environment-setup-section-parts.tsx","apps/web/components/settings/environment-setup/environment-setup-section.test.tsx","apps/web/components/settings/environment-setup/use-environment-setup.test.tsx","apps/web/components/task/environment-setup/setup-panel.test.tsx","apps/web/components/task/environment-setup/setup-panel.tsx","apps/web/components/task/file-browser-data.ts","apps/web/components/task/file-browser-load-state.test.tsx","apps/web/e2e/fixtures/test-base.ts","apps/web/e2e/helpers/pr-asset-capture.test.ts","apps/web/e2e/helpers/pr-asset-capture.ts","apps/web/e2e/tests/session/completed-workspace-restoration.spec.ts","apps/web/e2e/tests/session/mobile-completed-workspace-restoration.spec.ts","apps/web/e2e/tests/settings/environment-setup-agent-journey.spec.ts","apps/web/e2e/tests/settings/mobile-environment-setup-journey.spec.ts","docs/plans/remote-environment-setup-review-fixes/plan.md","docs/specs/executors/requirements/environment-setup.md","docs/specs/executors/requirements/sprite-runtime.md"],"scenarios":[{"id":"round-five-integrated-regression","ac":["AC-EXECUTORS-ENVIRONMENT-SETUP-002.8","AC-EXECUTORS-ENVIRONMENT-SETUP-002.10","AC-EXECUTORS-ENVIRONMENT-SETUP-003.5","AC-EXECUTORS-SPRITE-RUNTIME-001.6","AC-EXECUTORS-SPRITE-RUNTIME-001.7"],"owner":"10-round-five-integrated-regression","setup":"Use managed Chromium and mobile-chrome fixtures plus local fake-provider and SQLite tests.","action":"Run the changed web type-check, format check, focused cleanup tests, completed-workspace restoration and setup journeys.","expected":"No type or formatting errors; terminal cleanup retry and workspace authorization remain visible and safe; retained workspaces and setup journeys pass on desktop and phone.","check":"Run the exact web, backend, browser, documentation and plan commands in Verification.","surfaces":["desktop","phone"]}]}
```

## Verification

```bash
(cd apps/web && pnpm exec tsrs --noEmit --fast)
(cd apps/web && pnpm exec prettier --check components/task/file-browser-data.ts components/task/environment-setup/setup-panel.tsx components/settings/environment-setup/environment-setup-section-model.ts components/settings/environment-setup/environment-setup-section-parts.tsx components/settings/environment-setup/environment-setup-overview.tsx components/settings/environment-setup/environment-setup-section.test.tsx)
(cd apps/web && pnpm exec vitest run components/task/file-browser-load-state.test.tsx components/settings/environment-setup/environment-setup-section.test.tsx components/task/environment-setup/setup-panel.test.tsx)
(cd apps/web && pnpm e2e:run --project chromium tests/session/completed-workspace-restoration.spec.ts tests/settings/environment-setup-agent-journey.spec.ts -- --retries=0)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/session/mobile-completed-workspace-restoration.spec.ts tests/settings/mobile-environment-setup-journey.spec.ts -- --retries=0)
GOTMPDIR=/root/.cache/kdev-control/tmp/remote-env-round5 go test -trimpath -race ./internal/agent/runtime/lifecycle ./internal/task/service ./internal/environmentsetup ./internal/orchestrator/executor -run '^(TestDestroySandboxWithMetadata(UsesProfileFallback(Secret)?WhenRecordedSecretIsUnavailable|UsesCachedTokenBeforeProfileFallback|KeepsProfileFallbackNotFoundAsError|RetryUsesCorrectedSecretAfterFailure|EmptyExecutionIDDoesNotShareTokens)|TestResetTaskEnvironment(UsesProfileFallbackWhenRecordedSecretIsUnavailable|KeepsRowOnProfileFallbackNotFoundWithRecordedSecret)|TestEnvironmentSetup(FinishRunStoresAndRetriesCleanupError(AfterTimeout)?|SessionCompletionAndReleaseHaveSeparateBudgets|CleanupCheckStoresErrorAfterTimeout|RunCleanupRetriesFailedAndCancelledRuns|RunCleanupRetryTreatsMissingTaskAsSuccess|StartRunHandlerReturnsCreatedBeforeSlowLaunch|RunLaunchFailurePersistsForReload|RunStartupRecoveryFailsAndCleansStartingRun|LaunchSurvivesRequestCancellationAfterRunCreation|CancelRun(PersistsBeforeCancellingLaunch|CancelsInFlightLaunch)|Snapshot(TerminalRun(RequiresWorkspaceRead|AfterTaskDeletion|KeepsRepositoryFiltering)|HidesInaccessibleCheckStepsAndActiveRun))|Test(SessionStopErrorDescribesRequestedFinalState|CompleteSessionSynchronously(RecordsCompletedWithoutError|TransitionsWithoutLiveExecution)))$' -count=1
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
python3 scripts/plan.py validate docs/plans/remote-environment-setup-review-fixes
git diff --check
```

## Files likely touched

- Web file-browser and setup UI components/tests.
- Desktop and phone setup journey fixtures if assertions need adjustment.
- Plan and requirement/design documents updated by preceding work orders.

## Dependencies

Tasks 07, 08 and 09.

## Risks

- Sprite destruction is still validated against a fake provider server only.

## Parallelism

`sequential`

## Inputs

- The three preceding round-five work orders and their verified results.
- The completed-workspace restoration and setup-agent journeys.

## Results

Post-merge focused backend race and changed-package lint checks passed. The web
fast type-check, lint, i18n, Prettier and 68 focused tests passed. Desktop
Chromium passed 11 setup, task-readiness and completed-workspace tests;
mobile-chrome passed 7; and the Docker clean-check journey passed 1 test.
Public documentation and specification checks passed. Sprites tests use a fake
provider; real Sprites, SSH, Kubernetes and PostgreSQL environments were not
tested.

```json
[
  {
    "id": "round-five-integrated-regression",
    "attempt": 1,
    "revision": "9a08c8c6cb0a371fbc999072ef6e9e227af297dc-dirty",
    "digest": "939700c5777b848d10be737e3943d144594dcb4f5d01bacfac13b25cfc1169a9",
    "observed": "The fast web type-check and Prettier passed; 29 focused Vitest tests passed; desktop and mobile managed journeys passed 4 and 2 tests; targeted backend race regressions passed across four packages; documentation/spec checks passed. Sprites behavior is proven against a fake HTTP provider only.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/round5-backend-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/round5-web-vitest.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/round5-web-tsrs.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/round5-web-prettier.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/round5-desktop-e2e.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/round5-mobile-e2e.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/round5-docs-validation.log",
      "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets/environment-setup-agent-journey--setup-cleanup-retry.png",
      "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets/environment-setup-agent-journey--setup-cleanup-retry-phone.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/round5-backend-race.log": "d87256271e7a9765dddb12d44ba4a412647e687961c71aba012d01b58e13c21e",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/round5-desktop-e2e.log": "ca482757f80ab9c3138fef16434102f3f4f68e88050a8a8106dcce36613434d6",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/round5-docs-validation.log": "e893aa74138e62063da24c57817950f98e6de61e3385f2c9d55c09f8af40a8a2",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/round5-mobile-e2e.log": "739628e5247689fba6d104cf2bad6b53533e6c8ce8626f074e228a5c657dcc5c",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/round5-web-prettier.log": "17aa973d3f004560237d9a95171210b0671deff23d61628eecf7322ff5938f20",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/round5-web-tsrs.log": "292803282d1d8fee57af986548e3f29d83d755d353b9c6e1db10d5b32c9f67d6",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/round5-web-vitest.log": "6992d45eb94d75914dcefd00a54a1f5b107cde179c51e87893db8dba49e88c9d",
      "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets/environment-setup-agent-journey--setup-cleanup-retry-phone.png": "0d0f061ba27a4e64ea7e6b87d7a964fa5b4b4a20abf98c8114b5606c246f318c",
      "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets/environment-setup-agent-journey--setup-cleanup-retry.png": "429a4eb45516af5fb39cde6fbc9e05b83ae748b0e2e60d63c172abf24673726a"
    },
    "review": {
      "desktop": {
        "capture": "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets/environment-setup-agent-journey--setup-cleanup-retry.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The setup cleanup feedback keeps one short status and one retry control in the existing profile section.",
        "visual": "The cleanup message and retry action remain readable in the desktop panel."
      },
      "phone": {
        "capture": "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets/environment-setup-agent-journey--setup-cleanup-retry-phone.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The setup cleanup feedback fits the existing compact phone panel.",
        "visual": "The cleanup message and retry action remain readable on phone."
      }
    }
  },
  {
    "id": "round-five-integrated-regression",
    "attempt": 2,
    "revision": "36e6aafec314607f698a66ed86e0ced053790135-dirty",
    "digest": "97058c8edb0da53dac8bc70c20dbb225053fbe5ec399460039210baa720e9a47",
    "observed": "Post-merge type-check, lint, i18n, Prettier, 68 Vitest tests, desktop/mobile/Docker E2E, backend race and docs checks passed. Real provider environments were not tested.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/desktop-e2e.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/docker-e2e.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/docs-catalog.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/mobile-e2e.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/mobile-readiness-e2e.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/setup-mcp-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/spec-lint.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/web-vitest-final.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/round5-desktop-e2e.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/round5-mobile-e2e.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/round5-web-prettier.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/round5-web-tsrs.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/round5-web-vitest.log",
      "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets/environment-setup-agent-journey-shows-a-saved-setup-cleanup-error-with-one-retry-action--setup-cleanup-retry-phone.png",
      "/root/.kandev/tasks/help-me-improve-the_czvrm75g/kdlbs-kandev/apps/web/.pr-assets/environment-setup-agent-journey-shows-a-saved-setup-cleanup-error-with-one-retry-action--setup-cleanup-retry.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/desktop-e2e.log": "1b5fd2d0895ca8c6a000d87d88445ee8cc1eb03ca335e3f3669840cdb32d74f3",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/docker-e2e.log": "7c6c08db6df5afa431454d62173b9532638abcbd911e971b5810150d2271eb00",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/docs-catalog.log": "227dbd9b31efca4d87201712cff976a5a4b2dd4ec0824db40020e543ff650517",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log": "2c4c19d8309235867f53a71df6771457fa260b854a7d116489de9441b79f0074",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/mobile-e2e.log": "6f028d5527b430a00be9e40d059b5954acdc3aad90c79794a9448933521fc20c",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/mobile-readiness-e2e.log": "75e0f0924374ddefba22ebfe0d98fc5b86a472e2ed3a7d0dda59ac10c0b9a5df",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md": "ba34a0622806a34e058889c31f7119dc4bb0169354a1f2c2c324b431d3a00b54",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/setup-mcp-race.log": "3c43a2adc68f0fdf5955aa29207cfec52f08ee6681af890a744db7a4acddf0eb",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/spec-lint.log": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md": "d271ee7203c8dc288424cbe1c40d0d7619c4e087240bbce015cbbd5e8e0a034f",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/web-vitest-final.log": "47a519cc7668b2ca667ac7a1904d25cbcfedad9426a7ab1942c550600a3b779d",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/round5-desktop-e2e.log": "ca482757f80ab9c3138fef16434102f3f4f68e88050a8a8106dcce36613434d6",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/round5-mobile-e2e.log": "739628e5247689fba6d104cf2bad6b53533e6c8ce8626f074e228a5c657dcc5c",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/round5-web-prettier.log": "17aa973d3f004560237d9a95171210b0671deff23d61628eecf7322ff5938f20",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/round5-web-tsrs.log": "292803282d1d8fee57af986548e3f29d83d755d353b9c6e1db10d5b32c9f67d6",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/round5-web-vitest.log": "6992d45eb94d75914dcefd00a54a1f5b107cde179c51e87893db8dba49e88c9d",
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
  }
]
```
