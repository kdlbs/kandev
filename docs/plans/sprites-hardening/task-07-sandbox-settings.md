---
id: "07-sandbox-settings"
specification_version: 1
title: "Update the sandbox settings"
status: done
wave: 2
depends_on:
  - "06-sandbox-api"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-SPRITE-RUNTIME-003
acceptance_criteria:
  - AC-EXECUTORS-SPRITE-RUNTIME-003.1
  - AC-EXECUTORS-SPRITE-RUNTIME-003.2
  - AC-EXECUTORS-SPRITE-RUNTIME-003.4
  - AC-EXECUTORS-SPRITE-RUNTIME-003.5
  - AC-EXECUTORS-SPRITE-RUNTIME-003.6
  - AC-EXECUTORS-SPRITE-RUNTIME-003.7
system_design:
  - ../../specs/executors/system-design/sprite-runtime.md
---

# Task 07: Update the sandbox settings

## Summary

The profile page shows which sandboxes are in use, asks before it destroys any, keeps failed
ones in the list and shows each step of the token test.

## In scope

- One row layout for the sandbox list, with the use marker and failed-row reasons.
- Confirmation for one and for all, with shared state and separate desktop and phone presentation.
- Translated token test steps, and corrected list text in all locales.
- Updates to `docs/public/executors.md`, which also advises users to replace a token that older sandboxes received.

## Out of scope

- New settings or another entry point.
- Repairs to the unused general Sprites page beyond shared components.

## Acceptance

- No destroy request is sent before confirmation, and it contains exactly the confirmed names.
- Failed rows stay with a reason and can be tried again. Destroyed rows leave.
- Both viewports have the same information and actions.

## UI mocks

Follow the approved task-workspace mock used during implementation: UI-01 (003.1, 003.6),
UI-02 (003.2), UI-03 (003.4), UI-04 (003.5) and UI-05 (003.2, 003.4, 003.7).
The mock is retained outside the repository; the required structure is in the plan.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-6599.json",
    "apps/web/components/confirmation/mobile-confirmation-content.tsx",
    "apps/web/components/confirmation/mobile-confirmation-content.test.tsx",
    "apps/web/components/settings/sprites-settings.tsx",
    "apps/web/components/settings/sprites-settings.test.tsx",
    "apps/web/components/settings/sprites-destroy-confirmation.tsx",
    "apps/web/components/settings/profile-edit/sprites-api-key-card.tsx",
    "apps/web/components/settings/profile-edit/profile-general-groups.tsx",
    "apps/web/app/settings/executors/[profileId]/page.tsx",
    "apps/web/hooks/domains/settings/use-sprites.ts",
    "apps/web/lib/state/slices/settings/settings-slice.ts",
    "apps/web/lib/state/slices/settings/sprites-actions.ts",
    "apps/web/lib/state/slices/settings/types.ts",
    "apps/web/lib/state/app-state-types.ts",
    "apps/web/lib/api/domains/sprites-api.ts",
    "apps/web/lib/types/http-sprites.ts",
    "apps/web/e2e/tests/settings/sprites-sandboxes-flow.ts",
    "apps/web/e2e/tests/settings/sprites-sandboxes.spec.ts",
    "apps/web/e2e/tests/settings/mobile-sprites-sandboxes.spec.ts",
    "apps/web/src/locales/en/settings.json",
    "apps/web/src/locales/fr/settings.json",
    "apps/web/src/locales/ja/settings.json",
    "apps/web/src/locales/ko/settings.json",
    "apps/web/src/locales/pseudo/settings.json",
    "apps/web/src/locales/pt-pt/settings.json",
    "apps/web/src/locales/zh-cn/settings.json",
    "apps/web/src/locales/zh-hk/settings.json",
    "apps/web/src/locales/zh-tw/settings.json",
    "apps/web/src/locales/en/executors.json",
    "apps/web/src/locales/fr/executors.json",
    "apps/web/src/locales/ja/executors.json",
    "apps/web/src/locales/ko/executors.json",
    "apps/web/src/locales/pseudo/executors.json",
    "apps/web/src/locales/pt-pt/executors.json",
    "apps/web/src/locales/zh-cn/executors.json",
    "apps/web/src/locales/zh-hk/executors.json",
    "apps/web/src/locales/zh-tw/executors.json",
    "docs/public/executors.md",
    "apps/backend/internal/sprites/handlers.go",
    "apps/backend/internal/sprites/handlers_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_probe.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_probe_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_lifecycle_test.go",
    "apps/backend/internal/task/repository/sqlite/task_environment.go",
    "apps/backend/internal/task/repository/sqlite/task_environment_test.go",
    "apps/backend/internal/backendapp/helpers.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_executor.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_lifecycle.go"
  ],
  "scenarios": [
    {
      "id": "confirm-names-and-failures",
      "ac": [
        "AC-EXECUTORS-SPRITE-RUNTIME-003.2",
        "AC-EXECUTORS-SPRITE-RUNTIME-003.4"
      ],
      "owner": "07-sandbox-settings",
      "setup": "three listed sandboxes, one in use, and a fourth that appears after the dialog opens",
      "action": "cancel; then confirm destroy all, with one failed result",
      "expected": "cancel sends nothing; the request has the three displayed names; two rows leave, one stays with its reason",
      "check": "confirms a fixed name snapshot and keeps individual destroy failures retryable in components/settings/sprites-settings.test.tsx",
      "surfaces": []
    },
    {
      "id": "sandbox-journey",
      "ac": [
        "AC-EXECUTORS-SPRITE-RUNTIME-003.1",
        "AC-EXECUTORS-SPRITE-RUNTIME-003.2",
        "AC-EXECUTORS-SPRITE-RUNTIME-003.4",
        "AC-EXECUTORS-SPRITE-RUNTIME-003.5",
        "AC-EXECUTORS-SPRITE-RUNTIME-003.6",
        "AC-EXECUTORS-SPRITE-RUNTIME-003.7"
      ],
      "owner": "07-sandbox-settings",
      "setup": "mocked Sprites routes with sandboxes in use and not in use, and a token test with a failed command step",
      "action": "open the profile, destroy one, destroy all with one failure, try again, and test the token",
      "expected": "the use markers, the number in the confirmation, the corrected text, the failed row and the test steps are visible; the list is empty after the retry; the phone has a confirmation drawer, 44 px targets and no horizontal overflow",
      "check": "confirms, destroys and retries Sprites sandboxes in e2e/tests/settings/sprites-sandboxes.spec.ts; phone confirms, destroys and retries Sprites sandboxes in e2e/tests/settings/mobile-sprites-sandboxes.spec.ts",
      "surfaces": [
        "desktop",
        "phone"
      ],
      "cadence": "integrated"
    }
  ]
}
```

## Verification

The most likely failure is a list that refreshes while the dialog is open and changes what is
destroyed. The unit test adds a sandbox after the dialog opens. Build the web app and the
backend before the browser tests.

```bash
(cd apps && pnpm --filter @kandev/web exec vitest run components/settings/sprites-settings.test.tsx components/settings/profile-edit/sprites-cards-pseudo.test.tsx)
(cd apps && pnpm --filter @kandev/web typecheck && pnpm --filter @kandev/web i18n:check && pnpm --filter @kandev/web i18n:parity)
(cd apps/web && pnpm e2e:run tests/settings/sprites-sandboxes.spec.ts tests/settings/mobile-sprites-sandboxes.spec.ts)
```

## Files likely touched

- `apps/web/components/settings/sprites-settings.tsx`
- `apps/web/components/settings/sprites-settings.test.tsx`
- `apps/web/components/settings/sprites-destroy-confirmation.tsx`
- `apps/web/components/settings/profile-edit/sprites-api-key-card.tsx`
- `apps/web/lib/api/domains/sprites-api.ts`
- `apps/web/lib/types/http-sprites.ts`
- `apps/web/e2e/tests/settings/sprites-sandboxes-flow.ts`
- `apps/web/e2e/tests/settings/sprites-sandboxes.spec.ts`
- `apps/web/e2e/tests/settings/mobile-sprites-sandboxes.spec.ts`
- `apps/web/src/locales/en/settings.json`
- `apps/web/src/locales/fr/settings.json`
- `apps/web/src/locales/ja/settings.json`
- `apps/web/src/locales/ko/settings.json`
- `apps/web/src/locales/pseudo/settings.json`
- `apps/web/src/locales/pt-pt/settings.json`
- `apps/web/src/locales/zh-cn/settings.json`
- `apps/web/src/locales/zh-hk/settings.json`
- `apps/web/src/locales/zh-tw/settings.json`
- `apps/web/src/locales/en/executors.json`
- `apps/web/src/locales/fr/executors.json`
- `apps/web/src/locales/ja/executors.json`
- `apps/web/src/locales/ko/executors.json`
- `apps/web/src/locales/pseudo/executors.json`
- `apps/web/src/locales/pt-pt/executors.json`
- `apps/web/src/locales/zh-cn/executors.json`
- `apps/web/src/locales/zh-hk/executors.json`
- `apps/web/src/locales/zh-tw/executors.json`
- `docs/public/executors.md`

## Dependencies

Task 06, which provides the list fields, the destroy request and the test steps.

## Risks

- `RunningSprites` hides the card when the list is empty. The result of a completed destroy must not depend on the card.
- The list store is shared across profiles and loads once. Check that a change of token reloads it, because confirmed names belong to one token.
- Existing specs mock `/sprites/instances?*`. Add the `in_use` field to those that return rows.

## Parallelism

`sequential`

## Inputs

- [Sandbox management](../../specs/executors/system-design/sprite-runtime.md#sandbox-management)
- Approved UI mock from the task workspace, retained outside the repository.
- `secrets-delete-dialog.tsx`, the confirmation exemplar for both viewports, and `components/confirmation/AGENTS.md`.
- `sprite-resources-flow.ts`, the E2E pattern.
- `docs/public/executors.md`, sections Configure and Launch and recovery.

## Results

```json
[
  {
    "id": "confirm-names-and-failures",
    "attempt": 1,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "6cc85948652e8f3966615ea476cc1649c6398d4b29726905a2e3a0ad57ed16b7",
    "command": "pnpm --filter @kandev/web exec vitest run components/confirmation/mobile-confirmation-content.test.tsx components/settings/sprites-settings.test.tsx components/settings/profile-edit/sprites-cards-pseudo.test.tsx",
    "observed": "Passed 16 tests; cancel sent no request, confirmed names stayed fixed, failed rows remained with a retry reason, and phone cancellation appeared before the destructive action.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task07-sandbox-settings.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task07-sandbox-settings.md": "d87653a98b3e4609686838f8d30445b5be2f72f6a118f06453e545174ba9e756"
    },
    "verdict": "pass"
  },
  {
    "id": "sandbox-journey",
    "attempt": 1,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "6cc85948652e8f3966615ea476cc1649c6398d4b29726905a2e3a0ad57ed16b7",
    "command": "pnpm e2e:run --project chromium --project mobile-chrome tests/settings/sprites-sandboxes.spec.ts tests/settings/mobile-sprites-sandboxes.spec.ts; pnpm e2e:run --no-build --project chromium tests/settings/sprites-sandboxes.spec.ts",
    "observed": "Passed one phone test and one desktop test. Both exercised confirmation, exact destroy, partial failure and retry, and the token-test step states. Typecheck and i18n checks passed.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task07-sandbox-settings.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task07-sandbox-settings.md": "d87653a98b3e4609686838f8d30445b5be2f72f6a118f06453e545174ba9e756",
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/desktop-partial-failure.png": "1483a4c685fe52a62be63e2de22a427d897c4c158fc2f4f8eb750f0af0089a89",
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/desktop-test-result.png": "096e542e3067b33dbd3ffc02091080033ba17259ef97c397fe93f7688b073935",
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/phone-single-confirmation-viewport.png": "d17fd3135df8e36d3b3b2a513e403fab6b1a02e46475c01b9f7662a2e2f732de",
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/phone-partial-failure.png": "a80390a201c79690e98ddb71091b8b0299ba44f140a3ad2ee126e0b3d0e8c21a",
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/phone-test-result.png": "9d2be5686d4038452ab3caeb455dcc0469f630a5fdc36fffa0649d51b8d5bf98"
    },
    "verdict": "pass",
    "proof_environment": "local Playwright",
    "simulated_provider": "mocked Sprites API",
    "review": {
      "desktop": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/desktop-partial-failure.png",
        "simplicity_verdict": "pass",
        "simplicity": "The list groups status, use state, and a single retryable destroy action by sandbox.",
        "visual_verdict": "pass",
        "visual": "The failed row and red provider reason are readable within the approved settings card structure."
      },
      "phone": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/phone-single-confirmation-viewport.png",
        "simplicity_verdict": "pass",
        "simplicity": "The confirmation shows the sandbox, in-use warning, and a clear Cancel action before Destroy.",
        "visual_verdict": "pass",
        "visual": "The inset drawer matches the phone mock hierarchy; both actions fit in the safe-area-padded footer."
      }
    }
  },
  {
    "id": "confirm-names-and-failures",
    "attempt": 2,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "2caadab28fc3f0d27ff9e057dadb72ad009ac1b137f102797f14ca198d890b8f",
    "command": "pnpm --filter @kandev/web exec vitest run components/confirmation/mobile-confirmation-content.test.tsx components/settings/sprites-settings.test.tsx components/settings/profile-edit/sprites-cards-pseudo.test.tsx",
    "observed": "Passed 3 files and 16 tests; cancel sent no request, confirmed names stayed fixed, failed rows stayed retryable, and phone cancellation appeared before the destructive action.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task07-sandbox-settings-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task07-sandbox-settings-current.md": "c581e228994f1c1157b5cc8bea135d218d351166ae49b9e86e513922b8bbf6a3"
    },
    "verdict": "pass",
    "resolution": "Refreshed the focused UI assertions on the current checkout."
  },
  {
    "id": "sandbox-journey",
    "attempt": 2,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "2caadab28fc3f0d27ff9e057dadb72ad009ac1b137f102797f14ca198d890b8f",
    "command": "pnpm --filter @kandev/web typecheck && pnpm --filter @kandev/web i18n:check && pnpm --filter @kandev/web i18n:parity; scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --project chromium e2e/tests/settings/sprites-sandboxes.spec.ts; scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --reuse-build --project mobile-chrome e2e/tests/settings/mobile-sprites-sandboxes.spec.ts",
    "observed": "Typecheck and both locale checks passed. Managed Playwright passed one desktop test (10.4s) and one phone test (12.6s) against fresh/reused production builds.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task07-sandbox-settings-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task07-sandbox-settings-current.md": "c581e228994f1c1157b5cc8bea135d218d351166ae49b9e86e513922b8bbf6a3",
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/desktop-partial-failure.png": "1483a4c685fe52a62be63e2de22a427d897c4c158fc2f4f8eb750f0af0089a89",
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/phone-single-confirmation-viewport.png": "d17fd3135df8e36d3b3b2a513e403fab6b1a02e46475c01b9f7662a2e2f732de"
    },
    "verdict": "pass",
    "resolution": "The shared plan changed but the Task 07 UI files did not. Reran both projects; retained and rechecked visual evidence from the unchanged UI candidate.",
    "proof_environment": "local Playwright",
    "simulated_provider": "mocked Sprites API",
    "review": {
      "desktop": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/desktop-partial-failure.png",
        "simplicity_verdict": "pass",
        "simplicity": "Sandbox status, use state and retryable destroy action stay grouped by row.",
        "visual_verdict": "pass",
        "visual": "The failed row and provider reason remain readable in the approved settings card."
      },
      "phone": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/phone-single-confirmation-viewport.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone drawer presents the selected sandbox, in-use warning and Cancel before Destroy.",
        "visual_verdict": "pass",
        "visual": "The inset drawer and safe-area-padded actions match the approved phone hierarchy."
      }
    }
  },
  {
    "id": "confirm-names-and-failures",
    "attempt": 3,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "ec83858868a63e582a445beb6c2a62e75308838db2945e401fcdc5edec02e637",
    "command": "pnpm --filter @kandev/web exec vitest run components/confirmation/mobile-confirmation-content.test.tsx components/settings/sprites-settings.test.tsx components/settings/profile-edit/sprites-cards-pseudo.test.tsx",
    "observed": "Passed 3 files and 16 tests; cancel sent no request, confirmed names stayed fixed, failed rows stayed retryable, and phone cancellation appeared before the destructive action.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task07-sandbox-settings-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task07-sandbox-settings-current.md": "c581e228994f1c1157b5cc8bea135d218d351166ae49b9e86e513922b8bbf6a3"
    },
    "verdict": "pass",
    "resolution": "Reused the existing passing browser and UI evidence after replacing the local mock link with the required UI structure in plan.md; the previously captured desktop and phone results were already compared against the approved workspace mock."
  },
  {
    "id": "sandbox-journey",
    "attempt": 3,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "ec83858868a63e582a445beb6c2a62e75308838db2945e401fcdc5edec02e637",
    "command": "pnpm --filter @kandev/web typecheck && pnpm --filter @kandev/web i18n:check && pnpm --filter @kandev/web i18n:parity; scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --project chromium e2e/tests/settings/sprites-sandboxes.spec.ts; scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --reuse-build --project mobile-chrome e2e/tests/settings/mobile-sprites-sandboxes.spec.ts",
    "observed": "Typecheck and both locale checks passed. Managed Playwright passed one desktop test (10.4s) and one phone test (12.6s) against fresh/reused production builds.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task07-sandbox-settings-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task07-sandbox-settings-current.md": "c581e228994f1c1157b5cc8bea135d218d351166ae49b9e86e513922b8bbf6a3",
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/desktop-partial-failure.png": "1483a4c685fe52a62be63e2de22a427d897c4c158fc2f4f8eb750f0af0089a89",
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/phone-single-confirmation-viewport.png": "d17fd3135df8e36d3b3b2a513e403fab6b1a02e46475c01b9f7662a2e2f732de"
    },
    "verdict": "pass",
    "resolution": "Reused the existing passing browser and UI evidence after replacing the local mock link with the required UI structure in plan.md; the previously captured desktop and phone results were already compared against the approved workspace mock.",
    "proof_environment": "local Playwright",
    "simulated_provider": "mocked Sprites API",
    "review": {
      "desktop": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/desktop-partial-failure.png",
        "simplicity_verdict": "pass",
        "simplicity": "Sandbox status, use state and retryable destroy action stay grouped by row.",
        "visual_verdict": "pass",
        "visual": "The failed row and provider reason remain readable in the approved settings card."
      },
      "phone": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/phone-single-confirmation-viewport.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone drawer presents the selected sandbox, in-use warning and Cancel before Destroy.",
        "visual_verdict": "pass",
        "visual": "The inset drawer and safe-area-padded actions match the approved phone hierarchy."
      }
    }
  },
  {
    "id": "confirm-names-and-failures",
    "attempt": 4,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "73d72f7acb040a502e81cd7fee7b36a7a480ad139ac816041c5392c13787227e",
    "command": "pnpm --filter @kandev/web exec vitest run components/confirmation/mobile-confirmation-content.test.tsx components/settings/sprites-settings.test.tsx components/settings/profile-edit/sprites-cards-pseudo.test.tsx",
    "observed": "Passed 3 files and 16 tests; cancel sent no request, confirmed names stayed fixed, failed rows stayed retryable, and phone cancellation appeared before the destructive action.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task07-sandbox-settings-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task07-sandbox-settings-current.md": "c581e228994f1c1157b5cc8bea135d218d351166ae49b9e86e513922b8bbf6a3"
    },
    "verdict": "pass",
    "resolution": "Reused the prior passing desktop/phone evidence after removing the repository link to the workspace-only mock; the captured UI had already been compared with that approved mock and the required structure remains in plan.md."
  },
  {
    "id": "sandbox-journey",
    "attempt": 4,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "73d72f7acb040a502e81cd7fee7b36a7a480ad139ac816041c5392c13787227e",
    "command": "pnpm --filter @kandev/web typecheck && pnpm --filter @kandev/web i18n:check && pnpm --filter @kandev/web i18n:parity; scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --project chromium e2e/tests/settings/sprites-sandboxes.spec.ts; scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --reuse-build --project mobile-chrome e2e/tests/settings/mobile-sprites-sandboxes.spec.ts",
    "observed": "Typecheck and both locale checks passed. Managed Playwright passed one desktop test (10.4s) and one phone test (12.6s) against fresh/reused production builds.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task07-sandbox-settings-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task07-sandbox-settings-current.md": "c581e228994f1c1157b5cc8bea135d218d351166ae49b9e86e513922b8bbf6a3",
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/desktop-partial-failure.png": "1483a4c685fe52a62be63e2de22a427d897c4c158fc2f4f8eb750f0af0089a89",
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/phone-single-confirmation-viewport.png": "d17fd3135df8e36d3b3b2a513e403fab6b1a02e46475c01b9f7662a2e2f732de"
    },
    "verdict": "pass",
    "resolution": "Reused the prior passing desktop/phone evidence after removing the repository link to the workspace-only mock; the captured UI had already been compared with that approved mock and the required structure remains in plan.md.",
    "proof_environment": "local Playwright",
    "simulated_provider": "mocked Sprites API",
    "review": {
      "desktop": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/desktop-partial-failure.png",
        "simplicity_verdict": "pass",
        "simplicity": "Sandbox status, use state and retryable destroy action stay grouped by row.",
        "visual_verdict": "pass",
        "visual": "The failed row and provider reason remain readable in the approved settings card."
      },
      "phone": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/phone-single-confirmation-viewport.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone drawer presents the selected sandbox, in-use warning and Cancel before Destroy.",
        "visual_verdict": "pass",
        "visual": "The inset drawer and safe-area-padded actions match the approved phone hierarchy."
      }
    }
  },
  {
    "id": "confirm-names-and-failures",
    "attempt": 5,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "03edb29a0b4d88876df4aebf1c93146964c60968ca8eea853cf73bf52e5f86a3",
    "verdict": "pass",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task07-pr-refresh-20270101.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task07-pr-refresh-20270101.md": "529c20b6450dae0cd33220e96fcc41c5ce96be82718500a5c3663b91e4407298"
    },
    "resolution": "The E2E capture helper changed the shared Task 07 inputs. Re-ran this scenario on the current digest and retained its focused evidence.",
    "command": "pnpm --filter @kandev/web exec vitest run components/confirmation/mobile-confirmation-content.test.tsx components/settings/sprites-settings.test.tsx components/settings/profile-edit/sprites-cards-pseudo.test.tsx",
    "observed": "Passed 3 test files and 16 tests; cancel sent no request, confirmed names stayed fixed, failed rows stayed retryable, and phone cancellation appeared before the destructive action."
  },
  {
    "id": "sandbox-journey",
    "attempt": 5,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "03edb29a0b4d88876df4aebf1c93146964c60968ca8eea853cf73bf52e5f86a3",
    "command": "CAPTURE_PR_ASSETS=1 pnpm e2e:run tests/settings/sprites-sandboxes.spec.ts; CAPTURE_PR_ASSETS=1 pnpm e2e:run --project mobile-chrome tests/settings/mobile-sprites-sandboxes.spec.ts",
    "observed": "Managed Playwright passed one desktop test (11.4s) and one mobile test (13.2s). Both captures were checked against the exact two-entry manifest; the desktop list and phone in-use confirmation drawer render with synthetic fixture data.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task07-pr-refresh-20270101.md",
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task07-pr-refresh-assets/desktop-sandbox-list.png",
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task07-pr-refresh-assets/phone-in-use-confirmation.png",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_aiy6ubu1/kdlbs-kandev/apps/web/.pr-assets/manifest.json"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task07-pr-refresh-20270101.md": "529c20b6450dae0cd33220e96fcc41c5ce96be82718500a5c3663b91e4407298",
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task07-pr-refresh-assets/desktop-sandbox-list.png": "93fb1bdb34454eb40ccac00f3e1cfe604f28549841cb213b04cbd5700b1a2dfe",
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task07-pr-refresh-assets/phone-in-use-confirmation.png": "59882e08262ad36b28627e46aa0bacf6287ba248b4e3bcdc2cf598013feb8728",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_aiy6ubu1/kdlbs-kandev/apps/web/.pr-assets/manifest.json": "4f3cb04a7337df4e2aa20a4a5a2dd832c9ffe7caac7287f1a66000ca82c35f65"
    },
    "verdict": "pass",
    "resolution": "Re-ran both managed viewport journeys after adding optional PR capture support. Captures are fresh for the current inputs and were compared with the approved UI structure.",
    "proof_environment": "managed Playwright runner",
    "simulated_provider": "mocked Sprites API",
    "review": {
      "desktop": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task07-pr-refresh-assets/desktop-sandbox-list.png",
        "simplicity_verdict": "pass",
        "simplicity": "Sandbox rows keep running state, in-use state, age, and their destroy action together.",
        "visual_verdict": "pass",
        "visual": "The list, use markers, and destructive actions are readable at 1440 by 900 pixels."
      },
      "phone": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task07-pr-refresh-assets/phone-in-use-confirmation.png",
        "simplicity_verdict": "pass",
        "simplicity": "The drawer names the selected sandbox and its in-use consequence, with Cancel before Destroy.",
        "visual_verdict": "pass",
        "visual": "The drawer text and actions remain readable within the safe-area-padded phone viewport."
      }
    }
  },
  {
    "id": "confirm-names-and-failures",
    "attempt": 6,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "61e5424a9503b99159f25172cb7b68720d24ba7eeb750be44cb6c588d3810f74",
    "verdict": "pass",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task07-pr-refresh-20270101.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task07-pr-refresh-20270101.md": "529c20b6450dae0cd33220e96fcc41c5ce96be82718500a5c3663b91e4407298"
    },
    "resolution": "Refreshed the receipt after adding the PR release highlight to the scenario inputs. UI, test, and locale inputs are unchanged, so reused the immediately prior passing checks and captures without rerunning them.",
    "command": "pnpm --filter @kandev/web exec vitest run components/confirmation/mobile-confirmation-content.test.tsx components/settings/sprites-settings.test.tsx components/settings/profile-edit/sprites-cards-pseudo.test.tsx",
    "observed": "Passed 3 test files and 16 tests; cancel sent no request, confirmed names stayed fixed, failed rows stayed retryable, and phone cancellation appeared before the destructive action."
  },
  {
    "id": "sandbox-journey",
    "attempt": 6,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "61e5424a9503b99159f25172cb7b68720d24ba7eeb750be44cb6c588d3810f74",
    "command": "CAPTURE_PR_ASSETS=1 pnpm e2e:run tests/settings/sprites-sandboxes.spec.ts; CAPTURE_PR_ASSETS=1 pnpm e2e:run --project mobile-chrome tests/settings/mobile-sprites-sandboxes.spec.ts",
    "observed": "Managed Playwright passed one desktop test (11.4s) and one mobile test (13.2s). Both captures were checked against the exact two-entry manifest; the desktop list and phone in-use confirmation drawer render with synthetic fixture data.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task07-pr-refresh-20270101.md",
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task07-pr-refresh-assets/desktop-sandbox-list.png",
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task07-pr-refresh-assets/phone-in-use-confirmation.png",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_aiy6ubu1/kdlbs-kandev/apps/web/.pr-assets/manifest.json"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task07-pr-refresh-20270101.md": "529c20b6450dae0cd33220e96fcc41c5ce96be82718500a5c3663b91e4407298",
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task07-pr-refresh-assets/desktop-sandbox-list.png": "93fb1bdb34454eb40ccac00f3e1cfe604f28549841cb213b04cbd5700b1a2dfe",
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task07-pr-refresh-assets/phone-in-use-confirmation.png": "59882e08262ad36b28627e46aa0bacf6287ba248b4e3bcdc2cf598013feb8728",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_aiy6ubu1/kdlbs-kandev/apps/web/.pr-assets/manifest.json": "4f3cb04a7337df4e2aa20a4a5a2dd832c9ffe7caac7287f1a66000ca82c35f65"
    },
    "verdict": "pass",
    "resolution": "Refreshed the receipt after adding the PR release highlight to the scenario inputs. UI, test, and locale inputs are unchanged, so reused the immediately prior passing checks and captures without rerunning them.",
    "proof_environment": "managed Playwright runner",
    "simulated_provider": "mocked Sprites API",
    "review": {
      "desktop": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task07-pr-refresh-assets/desktop-sandbox-list.png",
        "simplicity_verdict": "pass",
        "simplicity": "Sandbox rows keep running state, in-use state, age, and their destroy action together.",
        "visual_verdict": "pass",
        "visual": "The list, use markers, and destructive actions are readable at 1440 by 900 pixels."
      },
      "phone": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task07-pr-refresh-assets/phone-in-use-confirmation.png",
        "simplicity_verdict": "pass",
        "simplicity": "The drawer names the selected sandbox and its in-use consequence, with Cancel before Destroy.",
        "visual_verdict": "pass",
        "visual": "The drawer text and actions remain readable within the safe-area-padded phone viewport."
      }
    }
  },
  {
    "id": "confirm-names-and-failures",
    "attempt": 7,
    "revision": "e1c6ae499c1a43074ab62cc2de651584c8f93544+dirty-worktree",
    "digest": "dd6c4c316f71bb90c5d361a15fe0f6cedf5b36f67fd389482ecccd905a91227e",
    "command": "pnpm --filter @kandev/web exec vitest run components/settings/sprites-settings.test.tsx --testNamePattern '^confirms a fixed name snapshot and keeps individual destroy failures retryable$'",
    "observed": "Vitest exited 0 but reported the file and all 10 tests skipped; the requested named test did not run.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/task07-vitest.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/task07-vitest.log": "a7c3dd37268aed1c2ffa6f6d7b06f1fae528ebfacd5e315a0607a22e358a5fc0"
    },
    "verdict": "fail",
    "resolution": "The anchored pattern did not match Vitest's full suite-qualified test name. This failed attempt is superseded by the exact-title run."
  },
  {
    "id": "confirm-names-and-failures",
    "attempt": 8,
    "revision": "e1c6ae499c1a43074ab62cc2de651584c8f93544+dirty-worktree",
    "digest": "dd6c4c316f71bb90c5d361a15fe0f6cedf5b36f67fd389482ecccd905a91227e",
    "command": "pnpm --filter @kandev/web exec vitest run components/settings/sprites-settings.test.tsx --testNamePattern 'confirms a fixed name snapshot and keeps individual destroy failures retryable'",
    "observed": "Vitest reported 1 test passed and 9 skipped; the exact fixed-name-snapshot test printed PASS.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/task07-vitest-final.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/task07-vitest-final.log": "55e82214c1943ba52f9218e2891d3845af0ec0bded718b18ce5086cc5d65854f"
    },
    "verdict": "pass",
    "resolution": "Reran after the no-match attempt with the exact title as an unanchored substring and confirmed the named test executed."
  },
  {
    "id": "sandbox-journey",
    "attempt": 7,
    "revision": "e1c6ae499c1a43074ab62cc2de651584c8f93544+dirty-worktree",
    "digest": "dd6c4c316f71bb90c5d361a15fe0f6cedf5b36f67fd389482ecccd905a91227e",
    "command": "pnpm --filter @kandev/web typecheck; pnpm --filter @kandev/web i18n:check && pnpm --filter @kandev/web i18n:parity; scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --project chromium e2e/tests/settings/sprites-sandboxes.spec.ts; scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --reuse-build --project mobile-chrome e2e/tests/settings/mobile-sprites-sandboxes.spec.ts",
    "observed": "Typecheck, i18n check, and locale parity passed. Managed Playwright passed the desktop journey (1 test, 11.4s) and phone journey (1 test, 12.5s). No UI sources changed after the previously reviewed captures.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/task07-typecheck.log",
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/task07-locales.log",
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/task07-desktop-e2e.log",
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/task07-mobile-e2e.log",
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task07-pr-refresh-20270101.md",
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task07-pr-refresh-assets/desktop-sandbox-list.png",
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task07-pr-refresh-assets/phone-in-use-confirmation.png",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_aiy6ubu1/kdlbs-kandev/apps/web/.pr-assets/manifest.json"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/task07-typecheck.log": "3056541b988481c62008e69dbcfc22dc49adadc2151d694a051f06f29a4207be",
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/task07-locales.log": "d235bfebe402e15562e5ede84a57bf4ce4d3b8666f46fdf85b656cf1b87d5b4e",
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/task07-desktop-e2e.log": "029f2ad41ec1a47b150fa12e85cc87939c231417142ee55c0c5d83de0038b48c",
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/task07-mobile-e2e.log": "d7ae721379e631deb0c71bdee06dc1821270d128d934ccc263c67cf293ae63ed",
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task07-pr-refresh-20270101.md": "529c20b6450dae0cd33220e96fcc41c5ce96be82718500a5c3663b91e4407298",
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task07-pr-refresh-assets/desktop-sandbox-list.png": "93fb1bdb34454eb40ccac00f3e1cfe604f28549841cb213b04cbd5700b1a2dfe",
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task07-pr-refresh-assets/phone-in-use-confirmation.png": "59882e08262ad36b28627e46aa0bacf6287ba248b4e3bcdc2cf598013feb8728",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_aiy6ubu1/kdlbs-kandev/apps/web/.pr-assets/manifest.json": "4f3cb04a7337df4e2aa20a4a5a2dd832c9ffe7caac7287f1a66000ca82c35f65"
    },
    "verdict": "pass",
    "resolution": "Refreshed both viewport journeys on current sources. Reused the prior reviewed screenshots because the UI inputs are unchanged; capture hashes and manifest still match.",
    "proof_environment": "managed Playwright runner",
    "simulated_provider": "mocked Sprites API",
    "review": {
      "desktop": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task07-pr-refresh-assets/desktop-sandbox-list.png",
        "simplicity_verdict": "pass",
        "simplicity": "Sandbox rows keep running state, in-use state, age, and their destroy action together.",
        "visual_verdict": "pass",
        "visual": "The list, use markers, and destructive actions are readable at 1440 by 900 pixels."
      },
      "phone": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task07-pr-refresh-assets/phone-in-use-confirmation.png",
        "simplicity_verdict": "pass",
        "simplicity": "The drawer names the selected sandbox and its in-use consequence, with Cancel before Destroy.",
        "visual_verdict": "pass",
        "visual": "The drawer text and actions remain readable within the safe-area-padded phone viewport."
      }
    }
  }
]
```
