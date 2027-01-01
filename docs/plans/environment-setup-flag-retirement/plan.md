---
created: 2026-12-27
status: implemented
requirements:
  - REQ-EXECUTORS-ENVIRONMENT-SETUP-008
system_design:
  - ../../specs/executors/system-design/environment-setup.md
legacy_specs: []
---

# Implementation Plan: Environment setup flag retirement

## Overview

Remove the environment setup runtime flag and make the existing capability
available for every eligible remote executor profile. One vertical work order
retires the configuration identity, removes backend and frontend gates, keeps
profile eligibility and authorization, and updates the public guide and
regression coverage.

## Scope

### In scope

- Remove features.environmentSetup and
  KANDEV_FEATURES_ENVIRONMENT_SETUP from profile defaults, typed config, active
  runtime flag registration, backend conditions, frontend defaults and UI gates.
- Add the exact key and environment variable to the append-only retired runtime
  flag identities. Leave persisted override rows inert and preserve existing
  environment setup records without migration.
- Make the service, HTTP handlers, MCP proposal tool, task readiness evaluation,
  and frontend surfaces available without a toggle while preserving profile
  eligibility and existing authorization checks.
- Remove feature-toggle setup from environment setup, task-readiness, and
  Docker E2E cases and verify them using default configuration.
- Update the public executor guide to describe the capability as generally
  available on eligible remote profiles.

### Out of scope

- Changes to setup scripts, approval, clean checks, agent checks, readiness
  rules, executor eligibility, or access control.
- Provider snapshots, images, storage migrations, or real-provider conformance
  testing. Existing fake-provider and managed workflow coverage remains the
  evidence for this change.
- Other runtime flags.
- Publication is deferred to the assigned PR step.

## Technical approach

1. Remove the profile entry from
   apps/backend/internal/profiles/profiles.yaml, the FeaturesConfig field from
   apps/backend/internal/common/config/config.go, and the active registration
   from apps/backend/internal/runtimeflags/registry.go. Append the exact
   key/environment-variable pair to retiredRuntimeFlagIdentities. Add
   regression coverage that old environment variables and saved overrides
   remain inert and that neither identity can be registered again.
2. Make environmentsetup.Service unconditional. Remove Enabled and
   ErrFeatureDisabled paths from service, launch, recovery, start, HTTP, MCP,
   readiness, and composition code. Keep the existing supported-profile,
   permission, repository, and task/session authorization checks.
3. Remove the frontend flag default and every useFeature("environmentSetup")
   gate from settings, task panels, task links, and task creation. Keep the
   existing eligibility checks. Update test fixtures so they do not carry the
   removed field, and stop setting the removed environment variable in E2E.
4. Update docs/public/executors.md to state that environment setup is available
   on eligible remote profiles without a feature toggle. Preserve the existing
   security, SSH, workflow, and recovery guidance.

## ASCII UI preview

### UI-01: Environment setup on an eligible remote profile

Entry: Settings > Executors > profile after upgrading to a build with the flag
retired. The section appears without a server-side toggle. Ineligible local,
Worktree, and Windows SSH profiles keep their existing hidden state.

~~~text
Desktop
Settings > Executors > remote profile
+ Environment setup -------------------------------+
| Not set up                                       |
| [Set up with an agent] [Write script manually]   |
+--------------------------------------------------+

Phone
Settings > Executors > remote profile
+ Environment setup +-------------------+
| Not set up                           |
| [Set up with an agent]               |
| [Write script manually]              |
+--------------------------------------+
~~~

The profile eligibility boundary and the two setup actions are required. The
spacing is illustrative. Applicable criteria: AC-EXECUTORS-ENVIRONMENT-SETUP-008.1
and .2.

## Tests

| Acceptance criterion | Evidence |
| --- | --- |
| AC-EXECUTORS-ENVIRONMENT-SETUP-008.1 | Runtime flag registry/profile/config contract tests; backend composition and orchestration compile checks; environment setup, HTTP/MCP and readiness package tests; feature contract and setup surface tests; desktop and phone environment setup and task-readiness journeys with no flag override; the Docker environment setup E2E case |
| AC-EXECUTORS-ENVIRONMENT-SETUP-008.2 | A retired-identity test seeds the old environment variable and saved override and verifies they do not appear in active state or hide the service; existing revision/run/check and setup service tests verify retained records; default-configuration desktop, phone, and Docker journeys verify use after upgrade; the PR release highlight describes default execution and the retired identity |

## E2E tests

- Desktop chromium: environment setup cases and
  task/create-task-agent-readiness.spec.ts, with the helper and fixtures no
  longer setting a flag.
- Phone mobile-chrome: mobile environment setup cases and
  task/mobile-create-task-agent-readiness.spec.ts on default configuration.
- Docker containers project: docker/environment-setup.spec.ts on default
  configuration.

## Work orders

- [x] [Task 01: Remove the environment setup feature flag](task-01-remove-environment-setup-flag.md)

## Verification results

- After rebasing onto main at 38849ea3141c92f55678bb7a506dfedbca44d000,
  go test -trimpath -tags fts5 -run '^$' ./internal/backendapp
  ./internal/orchestrator/executor passed as a compile-only check.
- go test -trimpath -tags fts5 across runtimeflags, common/config, profiles,
  environmentsetup, MCP handlers, and task handlers passed all six packages.
  bash scripts/lint-go-changed on the implementation Go files reported 0
  issues.
- The two container configuration lifecycle regressions passed on the updated
  base. Focused frontend tests passed: 10 files, 150 tests. pnpm run typecheck and
  pnpm run lint passed.
- Managed Playwright passed 16 desktop cases, 10 phone cases, and 1 Docker
  setup case with default configuration. Desktop and phone captures were
  reviewed at 1280x720 and Pixel 5 emulation.
- After the rebase, main advanced from 38849ea to 479299f before publication.
  merge-tree checks against the recorded PR base 27b524f and live main
  479299f were conflict-free. The changed paths on main and the candidate
  were disjoint, so no synthetic merge test was needed.
- The PR release highlight was validated against the exact base and candidate.
- python3 scripts/list-docs.py validate, python3
  scripts/lint-spec-files.py --all, node --test
  scripts/validate-public-docs.test.mjs (63/63), and
  node scripts/validate-public-docs.mjs (62 pages) passed. Formatting and
  git diff --check passed.
- A broader test attempt including the full backendapp suite was stopped after
  about eight minutes in CPU-bound startup/SSO tests. It had no reported
  assertion failure and is not counted as passing; the affected composition
  packages passed compile-only checks and behavior was covered by the six
  focused Go suites above.
- Refreshed the implementation receipts on source candidate
  `0e8a55cf3313f46ccff64651f14c0dc4fa85c740` against PR base
  `783459cd4b526f365343ab0788e9a5434c1b4da6` after the requirement, system
  design, and public upgrade guidance changed. Backend compile checks and all
  six focused Go packages passed; the work-order web focus set passed 150
  tests, typecheck and lint passed, and changed-file Go lint reported 0 issues.
  Managed Playwright passed 16 desktop cases, 10 phone cases, and 1 Docker
  setup case with default configuration. Fresh desktop and phone captures were
  reviewed. Documentation validation, all 63 public-doc validator tests, the
  62-page public-doc check, and PR release-highlight validation passed. No live
  Sprites, SSH, or Kubernetes environment was exercised.

## Risks

- Removing the flag also removes the operator kill switch. Saved setup scripts
  on eligible profiles will run in new environments after upgrade, including
  when a stored override or old environment variable says false. Authorized
  profile managers must review scripts and secret bindings before upgrade and
  remove active setup where future runs are not wanted.
- This change does not add live Sprites, SSH, or Kubernetes validation; it
  relies on the existing focused backend, fake-provider, and managed E2E
  coverage.
