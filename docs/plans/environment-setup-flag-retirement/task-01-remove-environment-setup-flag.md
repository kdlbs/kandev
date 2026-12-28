---
id: "01-remove-environment-setup-flag"
specification_version: 1
title: "Remove the environment setup feature flag"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-ENVIRONMENT-SETUP-008
acceptance_criteria:
  - AC-EXECUTORS-ENVIRONMENT-SETUP-008.1
  - AC-EXECUTORS-ENVIRONMENT-SETUP-008.2
system_design:
  - ../../specs/executors/system-design/environment-setup.md
---

# Task 01: Remove the environment setup feature flag

## Summary

Retire the environment setup feature flag end-to-end so the existing capability
is available by default on eligible remote executor profiles. Preserve profile
eligibility, authorization, saved setup data, and existing setup behavior.

## In scope

- Remove the flag from profile defaults, typed backend config, active registry,
  backend conditionals, frontend feature state, and all UI gates.
- Record the exact key and environment variable in the append-only retired
  identity registry. Keep old saved overrides inert and do not migrate or delete
  setup records.
- Remove the old environment toggle from setup, task-readiness, and Docker E2E
  helpers and cases.
- Update backend, frontend and E2E coverage to prove default availability,
  retained setup behavior, and unchanged eligibility/auth checks.
- Update docs/public/executors.md and the current requirement and design.
- Refresh the PR release highlight to disclose default setup execution and the
  retired flag identity.

## Out of scope

- Setup behavior changes, provider snapshots/images, data migrations, live
  provider validation, or changes to other runtime flags.
- Publication is deferred to the assigned PR step.

## Acceptance

- The old key and environment variable are absent from active configuration and
  registrations, recorded as retired, and cannot be reactivated by stale
  environment variables or saved overrides.
- Backend and frontend gates are removed while supported-profile eligibility,
  permissions, and task/session authorization continue to apply.
- Existing setup records remain readable and active saved setup still runs in
  new eligible environments; desktop, phone, and Docker E2E use default
  configuration.

## ASCII UI preview

See [UI-01 in the plan](plan.md#ui-01-environment-setup-on-an-eligible-remote-profile).
The section and both setup actions appear on eligible remote profiles without a
flag override; ineligible profiles retain their existing hidden state.
Applicable criteria: AC-EXECUTORS-ENVIRONMENT-SETUP-008.1 and .2.

## Scenarios

```json
{"version":1,"inputs":[".changelog/pr-6157.json","apps/backend/internal/backendapp/environment_setup.go","apps/backend/internal/backendapp/types.go","apps/backend/internal/common/config/config.go","apps/backend/internal/environmentsetup/checks_test.go","apps/backend/internal/environmentsetup/handlers.go","apps/backend/internal/environmentsetup/handlers_test.go","apps/backend/internal/environmentsetup/launch.go","apps/backend/internal/environmentsetup/proposals.go","apps/backend/internal/environmentsetup/readiness.go","apps/backend/internal/environmentsetup/recovery.go","apps/backend/internal/environmentsetup/service.go","apps/backend/internal/environmentsetup/service_test.go","apps/backend/internal/environmentsetup/setup_tasks.go","apps/backend/internal/environmentsetup/start.go","apps/backend/internal/mcp/handlers/environment_setup.go","apps/backend/internal/mcp/handlers/environment_setup_test.go","apps/backend/internal/mcp/handlers/handlers.go","apps/backend/internal/orchestrator/executor/executor.go","apps/backend/internal/profiles/profiles.yaml","apps/backend/internal/runtimeflags/config_test.go","apps/backend/internal/runtimeflags/registry.go","apps/backend/internal/runtimeflags/registry_test.go","apps/backend/internal/task/handlers/agent_readiness.go","apps/backend/internal/task/handlers/task_agent_readiness_test.go","apps/web/components/settings/environment-setup/environment-setup-section.test.tsx","apps/web/components/settings/environment-setup/environment-setup-section.tsx","apps/web/components/settings/environment-setup/use-environment-setup.test.tsx","apps/web/components/task-create-dialog-composition.test.tsx","apps/web/components/task-create-dialog-creation-retry.test.tsx","apps/web/components/task-create-dialog-setup.test.ts","apps/web/components/task-create-dialog-setup.ts","apps/web/components/task-create-dialog-submit.test.tsx","apps/web/components/task-create-dialog.test.tsx","apps/web/components/task/environment-setup/setup-panel.test.tsx","apps/web/components/task/environment-setup/setup-panel.tsx","apps/web/components/task/environment-setup/setup-task-links.test.tsx","apps/web/components/task/environment-setup/use-environment-setup-task.ts","apps/web/components/task/environment-setup/use-setup-tasks.ts","apps/web/e2e/helpers/environment-setup.ts","apps/web/e2e/tests/docker/environment-setup.spec.ts","apps/web/e2e/tests/settings/environment-setup-agent-journey.spec.ts","apps/web/e2e/tests/settings/environment-setup-agent.spec.ts","apps/web/e2e/tests/settings/environment-setup-agents.spec.ts","apps/web/e2e/tests/settings/environment-setup-check.spec.ts","apps/web/e2e/tests/settings/environment-setup-journey.spec.ts","apps/web/e2e/tests/settings/environment-setup-launch.spec.ts","apps/web/e2e/tests/settings/environment-setup-task-links.spec.ts","apps/web/e2e/tests/settings/environment-setup.spec.ts","apps/web/e2e/tests/settings/mobile-environment-setup-agent.spec.ts","apps/web/e2e/tests/settings/mobile-environment-setup-agents.spec.ts","apps/web/e2e/tests/settings/mobile-environment-setup-check.spec.ts","apps/web/e2e/tests/settings/mobile-environment-setup-journey.spec.ts","apps/web/e2e/tests/settings/mobile-environment-setup-launch.spec.ts","apps/web/e2e/tests/settings/mobile-environment-setup-task-links.spec.ts","apps/web/e2e/tests/settings/mobile-environment-setup.spec.ts","apps/web/e2e/tests/task/create-task-agent-readiness.spec.ts","apps/web/e2e/tests/task/mobile-create-task-agent-readiness.spec.ts","apps/web/lib/api/domains/environment-setup-api.ts","apps/web/lib/state/slices/features/features-contract.test.ts","apps/web/lib/state/slices/features/types.ts","docs/plans/environment-setup-flag-retirement/plan.md","docs/plans/environment-setup-flag-retirement/task-01-remove-environment-setup-flag.md","docs/public/executors.md","docs/specs/executors/requirements/environment-setup.md","docs/specs/executors/system-design/environment-setup.md"],"scenarios":[{"id":"retired-identities","ac":["AC-EXECUTORS-ENVIRONMENT-SETUP-008.1","AC-EXECUTORS-ENVIRONMENT-SETUP-008.2"],"owner":"01-remove-environment-setup-flag","setup":"Seed the retired flag's old environment variable and runtime override while an eligible profile has saved setup data.","action":"Start the backend and inspect runtime flag state, setup HTTP/MCP availability, and the existing setup read model.","expected":"Neither old identity appears as an active toggle or disables setup; saved data remains visible and supported-profile and authorization checks still apply.","check":"Focused Go runtimeflags, config/profile contract tests, backendapp/orchestrator compile checks, environmentsetup, MCP and task-handler suites. The PR release highlight is validated against the exact base and candidate.","surfaces":[]},{"id":"default-setup-surfaces","ac":["AC-EXECUTORS-ENVIRONMENT-SETUP-008.1","AC-EXECUTORS-ENVIRONMENT-SETUP-008.2"],"owner":"01-remove-environment-setup-flag","setup":"Run setup E2E fixtures with no environment setup flag override and create eligible remote profiles on desktop and phone.","action":"Open the profile, use its setup section, and follow the existing setup journey.","expected":"The section and actions are available with default configuration; setup task and readiness behavior continue to work on eligible profiles.","check":"Managed Playwright setup, task-readiness, and Docker cases using default configuration, with feature contract and focused frontend tests.","surfaces":["desktop","phone"]}]}
```
~~~

## Results

The implementation was verified after rebasing onto main. The provider journey
used the local mock remote fixture; no live Sprites, SSH, or Kubernetes
environment was exercised.

```json
[
  {
    "id": "retired-identities",
    "attempt": 1,
    "revision": "b7841a1f3666aed1fe4fc1f6bd3222c6b0afaafd",
    "digest": "74988b7531c3b2592f11f53254889fe8c7519a4894ba5e392d17fa44c4c5b3d9",
    "observed": "The old key and environment variable are absent from active runtime state. A seeded false environment variable and saved false override do not hide the service, and the override row remains stored. Saved setup remains readable on an eligible remote profile; eligibility and authorization coverage passes.",
    "evidence": [
      "~/.cache/kdev-control/runs/environment-setup-flag-retirement/retired-identities.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/environment-setup-flag-retirement/retired-identities.txt": "6d6b66c252967d0bbd32e6859666bed4bff845b0af67386b0ea919eccf20ca55"
    },
    "verdict": "pass"
  },
  {
    "id": "default-setup-surfaces",
    "attempt": 1,
    "revision": "b7841a1f3666aed1fe4fc1f6bd3222c6b0afaafd",
    "digest": "74988b7531c3b2592f11f53254889fe8c7519a4894ba5e392d17fa44c4c5b3d9",
    "observed": "With no flag override, desktop setup and task-readiness journeys passed 16 cases, phone journeys passed 10 cases, and Docker setup passed 1 case. Temporary desktop and phone capture checks also passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/environment-setup-flag-retirement/default-setup-surfaces.txt",
      "~/.cache/kdev-control/runs/environment-setup-flag-retirement/desktop-e2e.log",
      "~/.cache/kdev-control/runs/environment-setup-flag-retirement/phone-e2e.log",
      "~/.cache/kdev-control/runs/environment-setup-flag-retirement/docker-e2e.log",
      "~/.cache/kdev-control/runs/environment-setup-flag-retirement/desktop.png",
      "~/.cache/kdev-control/runs/environment-setup-flag-retirement/phone.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/environment-setup-flag-retirement/default-setup-surfaces.txt": "193183938631827d0e3bbbccc46309d83584707f0ae841cc184b0eb853f6c8e4",
      "~/.cache/kdev-control/runs/environment-setup-flag-retirement/desktop-e2e.log": "50d8f39d281d3a1b38342f5d934d7f14ed110f95f0ea74994aa0884faa229fa1",
      "~/.cache/kdev-control/runs/environment-setup-flag-retirement/phone-e2e.log": "6b415a1aafc2b59805cede19d315ac110dc50e390c9ef4ba9317dc7cd9105215",
      "~/.cache/kdev-control/runs/environment-setup-flag-retirement/docker-e2e.log": "bb45634ee228b503452d5bd30a0c15610187c44e266f426c3952920b8d2f1515",
      "~/.cache/kdev-control/runs/environment-setup-flag-retirement/desktop.png": "6f099301d0199a7db01f665ef4b9db7b98d3f21641bc168152daf127fb8d7099",
      "~/.cache/kdev-control/runs/environment-setup-flag-retirement/phone.png": "be9724bcdcf1cea69d5946ae8a0b89f61f35ec3b45f8d9dc251b61be191bb237"
    },
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/environment-setup-flag-retirement/desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Both setup actions are available directly on the eligible profile without a separate toggle decision.",
        "visual": "At 1280x720, the card, status, guide, and both actions are fully visible and aligned with adjacent profile cards."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/environment-setup-flag-retirement/phone.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Both setup actions remain visible as the next steps on the eligible profile.",
        "visual": "On Pixel 5 emulation, the card and both actions fit the phone width; the journey reports no horizontal overflow."
      }
    },
    "verdict": "pass"
  },
  {
    "id": "retired-identities",
    "attempt": 2,
    "revision": "0e8a55cf3313f46ccff64651f14c0dc4fa85c740",
    "digest": "9d4996945628c0a0d7760a44afa86790e45618d39ac2d9c753e2d8285a7fc675",
    "resolution": "The first receipt became stale after the requirement, system design, and public upgrade guidance were clarified. Re-ran focused contract and backend coverage on the current source candidate.",
    "observed": "The exact old key and environment variable occur only in the retired identity registry and retirement regression constants. Compile-only backendapp/orchestrator checks and runtimeflags, common/config, profiles, environmentsetup, MCP handler, and task handler suites passed. The focused feature contract passed 14 tests; the full work-order frontend focus set passed 150 tests; web typecheck and lint passed; changed-file Go lint reported 0 issues.",
    "evidence": [
      "~/.cache/kdev-control/runs/environment-setup-flag-retirement/attempt-0e8a55c/retired-identities.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/environment-setup-flag-retirement/attempt-0e8a55c/retired-identities.txt": "24ece1e6448d4f61c5c550497879ff06bc76f405fef3328577b67eadb8006bcf"
    },
    "verdict": "pass"
  },
  {
    "id": "default-setup-surfaces",
    "attempt": 2,
    "revision": "0e8a55cf3313f46ccff64651f14c0dc4fa85c740",
    "digest": "9d4996945628c0a0d7760a44afa86790e45618d39ac2d9c753e2d8285a7fc675",
    "resolution": "The first receipt became stale after the requirement, system design, and public upgrade guidance were clarified. Re-ran desktop, phone, Docker, and focused capture journeys on the current source candidate.",
    "observed": "With no retired flag environment variable or override, the desktop Chromium setup and task-readiness journeys passed 16 cases, mobile-chrome passed 10 cases, and the fresh-container Docker setup journey passed 1 case. Desktop and phone captures were reviewed; the desktop profile shows both default setup actions and the phone view shows the setup card and reachable task controls without horizontal overflow.",
    "evidence": [
      "~/.cache/kdev-control/runs/environment-setup-flag-retirement/attempt-0e8a55c/default-setup-surfaces.txt",
      "~/.cache/kdev-control/runs/environment-setup-flag-retirement/attempt-0e8a55c/desktop-capture.log",
      "~/.cache/kdev-control/runs/environment-setup-flag-retirement/attempt-0e8a55c/phone-capture.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/environment-setup-flag-retirement/attempt-0e8a55c/default-setup-surfaces.txt": "d641f084eaded54dd174d621a6ec0e2f1564c0e907dc252c073676979b1677a0",
      "~/.cache/kdev-control/runs/environment-setup-flag-retirement/attempt-0e8a55c/desktop-capture.log": "f2e2e5b245f99013a17606649617dfd31651b2f8b2ffd7dd2616ffb3355ee9bc",
      "~/.cache/kdev-control/runs/environment-setup-flag-retirement/attempt-0e8a55c/phone-capture.log": "a53e440a745f2fe919de7d38641c2ec8b26177752aa8a77b5345df37216d9518",
      "~/.cache/kdev-control/runs/environment-setup-flag-retirement/attempt-0e8a55c/desktop.png": "7581ba44848a23164c0de692c547514ad9ded27df6d631598610144ebeb5d28e",
      "~/.cache/kdev-control/runs/environment-setup-flag-retirement/attempt-0e8a55c/phone.png": "f1dd0416063b6ecc919747613487b27b594ba15b0d8f8925333513786842a7e3"
    },
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/environment-setup-flag-retirement/attempt-0e8a55c/desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The eligible profile offers both setup actions directly without a toggle decision.",
        "visual": "At 1280x720, the status, setup actions, and running Sprites list are visible in a clear order."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/environment-setup-flag-retirement/attempt-0e8a55c/phone.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The setup card and task controls are reachable on phone without horizontal overflow.",
        "visual": "The captured phone view keeps the setup card and its task controls legible and touch-sized."
      }
    },
    "verdict": "pass"
  }
]
```

## Verification

- AC 008.1: With no toggle configured, an eligible profile exposes the settings
  section, HTTP setup routes, MCP proposal tool, and readiness checks. Local,
  Worktree, and unsupported remote profiles remain ineligible. Check the focused
  runtime flag, service, MCP, task-handler, frontend and E2E coverage.
- AC 008.2: Seed existing setup records plus the retired false environment
  variable and override. Confirm records remain available and active setup runs
  in a new eligible environment. Confirm the old identities are absent from
  active runtime flag state and cannot be reused. Validate that the release
  highlight describes default setup execution and the retired toggle.

```bash
# From apps/backend
go test -trimpath -tags fts5 -run '^$' ./internal/backendapp ./internal/orchestrator/executor
go test -trimpath -tags fts5 ./internal/runtimeflags ./internal/common/config ./internal/profiles ./internal/environmentsetup ./internal/mcp/handlers ./internal/task/handlers

# From apps
pnpm --filter @kandev/web test -- lib/state/slices/features/features-contract.test.ts components/settings/environment-setup/environment-setup-section.test.tsx components/settings/environment-setup/use-environment-setup.test.tsx components/task/environment-setup/setup-panel.test.tsx components/task/environment-setup/setup-task-links.test.tsx components/task-create-dialog-setup.test.ts components/task-create-dialog-composition.test.tsx components/task-create-dialog-creation-retry.test.tsx components/task-create-dialog-submit.test.tsx components/task-create-dialog.test.tsx

# From apps/web
pnpm run typecheck
pnpm run lint
KDEV_PILOT_MEDIA=1 pnpm e2e:run --host --shards 1 --project chromium \
  tests/settings/environment-setup-agent-journey.spec.ts \
  tests/settings/environment-setup-agent.spec.ts \
  tests/settings/environment-setup-agents.spec.ts \
  tests/settings/environment-setup-check.spec.ts \
  tests/settings/environment-setup-journey.spec.ts \
  tests/settings/environment-setup-launch.spec.ts \
  tests/settings/environment-setup-task-links.spec.ts \
  tests/settings/environment-setup.spec.ts \
  tests/task/create-task-agent-readiness.spec.ts
KDEV_PILOT_MEDIA=1 pnpm e2e:run --host --shards 1 --project mobile-chrome \
  tests/settings/mobile-environment-setup-agent.spec.ts \
  tests/settings/mobile-environment-setup-agents.spec.ts \
  tests/settings/mobile-environment-setup-check.spec.ts \
  tests/settings/mobile-environment-setup-journey.spec.ts \
  tests/settings/mobile-environment-setup-launch.spec.ts \
  tests/settings/mobile-environment-setup-task-links.spec.ts \
  tests/settings/mobile-environment-setup.spec.ts \
  tests/task/mobile-create-task-agent-readiness.spec.ts
KANDEV_E2E_CONTAINERS=1 pnpm e2e:run --host --shards 1 --project containers tests/docker/environment-setup.spec.ts

# From the repository root
bash scripts/lint-go-changed \
  apps/backend/internal/backendapp/environment_setup.go \
  apps/backend/internal/backendapp/types.go \
  apps/backend/internal/common/config/config.go \
  apps/backend/internal/environmentsetup/checks_test.go \
  apps/backend/internal/environmentsetup/handlers.go \
  apps/backend/internal/environmentsetup/launch.go \
  apps/backend/internal/environmentsetup/proposals.go \
  apps/backend/internal/environmentsetup/readiness.go \
  apps/backend/internal/environmentsetup/recovery.go \
  apps/backend/internal/environmentsetup/service.go \
  apps/backend/internal/environmentsetup/service_test.go \
  apps/backend/internal/environmentsetup/setup_tasks.go \
  apps/backend/internal/environmentsetup/start.go \
  apps/backend/internal/mcp/handlers/environment_setup.go \
  apps/backend/internal/mcp/handlers/environment_setup_test.go \
  apps/backend/internal/mcp/handlers/handlers.go \
  apps/backend/internal/orchestrator/executor/executor.go \
  apps/backend/internal/runtimeflags/config_test.go \
  apps/backend/internal/runtimeflags/registry.go \
  apps/backend/internal/task/handlers/agent_readiness.go \
  apps/backend/internal/task/handlers/task_agent_readiness_test.go
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
node scripts/release/pr-changelog.mjs validate 6157 479299fbc793ad4188691ad304f2f09b75e27bdd HEAD
git diff --check
```

## Files likely touched

- apps/backend/internal/profiles/profiles.yaml
- apps/backend/internal/common/config/config.go
- apps/backend/internal/runtimeflags/registry.go
- apps/backend/internal/runtimeflags/registry_test.go
- apps/backend/internal/runtimeflags/config_test.go
- apps/backend/internal/backendapp/environment_setup.go
- apps/backend/internal/backendapp/types.go
- apps/backend/internal/environmentsetup/handlers.go
- apps/backend/internal/environmentsetup/launch.go
- apps/backend/internal/environmentsetup/recovery.go
- apps/backend/internal/environmentsetup/service.go
- apps/backend/internal/environmentsetup/start.go
- apps/backend/internal/environmentsetup/checks_test.go
- apps/backend/internal/environmentsetup/handlers_test.go
- apps/backend/internal/environmentsetup/service_test.go
- apps/backend/internal/mcp/handlers/environment_setup.go
- apps/backend/internal/mcp/handlers/handlers.go
- apps/backend/internal/mcp/handlers/environment_setup_test.go
- apps/backend/internal/task/handlers/agent_readiness.go
- apps/backend/internal/task/handlers/task_agent_readiness_test.go
- apps/backend/internal/orchestrator/executor/executor.go
- apps/web/lib/state/slices/features/types.ts
- apps/web/lib/state/slices/features/features-contract.test.ts
- apps/web/components/settings/environment-setup/environment-setup-section.tsx
- apps/web/components/settings/environment-setup/environment-setup-section.test.tsx
- apps/web/components/task/environment-setup/setup-panel.tsx
- apps/web/components/task/environment-setup/setup-panel.test.tsx
- apps/web/components/task/environment-setup/use-environment-setup-task.ts
- apps/web/components/task/environment-setup/use-setup-tasks.ts
- apps/web/components/task/environment-setup/setup-task-links.test.tsx
- apps/web/components/task-create-dialog-setup.ts
- apps/web/components/task-create-dialog-setup.test.ts
- apps/web/components/task-create-dialog-composition.test.tsx
- apps/web/components/task-create-dialog-creation-retry.test.tsx
- apps/web/components/task-create-dialog-submit.test.tsx
- apps/web/components/task-create-dialog.test.tsx
- apps/web/e2e/helpers/environment-setup.ts
- apps/web/e2e/tests/settings/environment-setup-*.spec.ts
- apps/web/e2e/tests/settings/mobile-environment-setup-*.spec.ts
- apps/web/e2e/tests/task/create-task-agent-readiness.spec.ts
- apps/web/e2e/tests/task/mobile-create-task-agent-readiness.spec.ts
- apps/web/e2e/tests/docker/environment-setup.spec.ts
- docs/public/executors.md
- docs/specs/executors/requirements/environment-setup.md
- docs/specs/executors/system-design/environment-setup.md

## Dependencies

No work-order dependencies.
