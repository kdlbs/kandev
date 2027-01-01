---
created: 2026-09-25
status: in_progress
requirements:
  - REQ-OFFICE-IDENTITY-GRADUATION-001
  - REQ-OFFICE-IDENTITY-GRADUATION-002
  - REQ-OFFICE-IDENTITY-GRADUATION-003
  - REQ-OFFICE-IDENTITY-GRADUATION-004
  - REQ-CANVASES-DEFAULT-AVAILABILITY-001
  - REQ-PLATFORM-LSP-CONTINUITY-GRADUATION-001
  - REQ-AGENTS-DYNAMIC-ROUTING-GRADUATION-001
system_design:
  - ../../specs/office/system-design/session-identity-graduation.md
  - ../../specs/canvases/system-design/default-availability.md
  - ../../specs/platform/system-design/lsp-continuity-graduation.md
  - ../../specs/agents/system-design/dynamic-routing-graduation.md
legacy_specs: []
---

# Implementation Plan: Graduate four runtime features

## Overview

Office session identity and LSP continuity retired their release toggles. Canvases and dynamic routing retain their administrator off switches. Retirement orders 06 and 07 are cancelled.

## Routing rollout

[Order 04](task-04-dynamic-routing-default-on.md) owns the default-on change in all profiles. Complete [keyword consolidation](../runtime-control-rollout/task-05-keywords.md) first while routing is opt-in. Resolve the [base audit](../dynamic-agent-routing/plan.md#promotion-readiness-audit). Ship [account hold release](../runtime-control-rollout/task-07-account-holds.md) before or with promotion. Verify fixed-only installations can recover both timed waits and account holds. Honor existing opt-outs on upgrade.

## Scope

### In scope

- Make Office participant-session binding and decision re-evaluation
  unconditional, while keeping `features.office` independent.
- Promote canvases, LSP continuity, and dynamic routing to default-on in all
  shipped profiles, keeping the Canvases and routing switches.
- Retire only Office session identity and LSP continuity identities, leave old SQLite overrides
  inert, and remove their active feature response and settings entries.
- Preserve canvas grants and isolation, LSP resource/start policies, and dynamic
  routing fail-closed behavior; prove desktop and phone user outcomes.
- Update public configuration, feature-status, operator, and feature guides in
  the same implementation work orders as their behavior changes.

### Out of scope

- Enabling Office mode itself, changing authentication or multi-tenancy, or
  adding phone LSP.
- Changing canvas trust/grants, auto-creating applications, or making dynamic
  profiles the default selection for existing users.
- Rewriting historical flag overrides, Office session rows, or concrete agent
  profile bindings.

## Current evidence and dependencies

| Capability | Current state | Release outcome |
| --- | --- | --- |
| Office session identity | The flag retired in v0.97.0. | Complete. |
| LSP continuity | Stable releases enabled it by default from v0.97.0 through v0.103.1. Task 05 retired its flag. | Complete. |
| Canvases | The [ACP authoring evaluation](../plugin-backed-canvases-ux-follow-up/task-07-authoring-bundle-and-scaffold.md#results) passed. Task 03 enables all shipped profiles and keeps the off switch. | Keep the administrator switch permanently. |
| Dynamic routing | All profiles off. [Rollout blockers](../dynamic-agent-routing-rollout-blockers/plan.md) are complete, but the [base plan](../dynamic-agent-routing/plan.md) still records unfinished conductor, caller, Office, observability, and E2E work. | Complete base gates, keyword fold and hold recovery. Promote with opt-out. |

## Technical approach

### Release boundaries

1. Retire `features.officeSessionIdentity` with its already-default-on behavior.
2. Complete the canvas and dynamic prerequisites. Promote each of the three
   remaining flags by setting `prod/dev/e2e=true` in the canonical
   `apps/backend/internal/profiles/profiles.yaml`; retain their active registry
   entries, override precedence, and disabled paths. LSP can promote when its
   first stable release includes the implemented lease path.
3. Limit retirement to Office session identity and LSP continuity. Verify Canvases and routing still honor explicit false after upgrade.

### Shared retirement contract

For each of those two retired identities, append its key and environment variable to
`retiredRuntimeFlagIdentities` in
`apps/backend/internal/runtimeflags/registry.go`. Keep unknown
`runtime_flag_overrides` rows. Remove active fields from
`apps/backend/internal/common/config/config.go`, `defaultFeatureFlags`,
`/api/v1/features`, and the Feature Toggles registry. Remove any startup
configuration catalog entry that still classifies the old environment variable
as live. Tests must seed stale `false` environment and SQLite values and prove
the target behavior remains on and the former identity is absent from active
metadata. Other feature flags and settings remain unchanged.

### Runtime boundaries

- **Office:** make participant binding and calling-session re-evaluation
  unconditional in orchestrator and Office dashboard. Keep the Office-only
  transaction guard and live-preferring lookup; add no session migration or
  table-level uniqueness constraint.
- **LSP:** always construct and use the bounded lease manager at the gateway;
  remove the browser-owned proxy/client branch. Retain separate editor
  auto-start, executor, authorization, capacity, and phone-viewer checks.
- **Canvases:** retain service, tool, route and UI gates. Keep both environment and persisted opt-outs authoritative after restart.
- **Dynamic routing:** keep the restart-required setting and backend and frontend gates. Preserve pre-result safeguards, fixed bindings and generation fencing. Include the [account release view](../runtime-control-rollout/plan.md#ascii-ui-preview) in the rollout.

## ASCII UI preview

`UI-01: Desktop, normal installation after promotion` maps to canvas AC .4 and
dynamic routing AC .5. The existing sidebar, settings card, and task panels
become available without an admin feature-toggle step.

```text
Workspace sidebar                 Settings > Agents
  Tasks                            Dynamic agents       [Add profile]
  Canvases                         Profile: Balanced    [Edit]
  Settings

Task > Canvas panel: [Create canvas] | existing canvases | runtime state
```

`UI-02: Phone, normal installation after promotion` maps to the same criteria.
The existing mobile navigation and direct profile editor remain separate
focused surfaces; a canvas opens as a task or workspace destination.

```text
Workspace navigation drawer       Settings > Agents > Dynamic profile
  Tasks                            Balanced
  Canvases                         Candidates  [Reorder] [Edit]
  Settings                         [Save]
```

`UI-03: LSP lifecycle` maps to LSP AC .4. Desktop and tablet retain their
existing status and Stop/Retry controls. Phone stays a file viewer.

```text
Desktop toolbar: Go  [~] Reconnecting ... [Stop] -> [Ready]
Tablet drawer:  Language server | Reconnecting ... | [Stop]
Phone viewer:   < Back | main.go | file content (no LSP control)
```

Structural choices are required; labels and spacing are illustrative and use
localized copy. Desktop and phone use existing domain state and distinct
presentation. Phone navigation and actions remain visible touch targets with
one scroll owner; no new modal or compressed desktop panel is proposed.

## Tests

| Acceptance | Evidence |
| --- | --- |
| Office 001/002/003/004 | Orchestrator, Office dashboard, session repository, and retired-identity contract tests. |
| LSP graduation 001.1-001.5 | Profile/registry contracts, gateway lease tests, client reconnection tests, desktop/tablet/phone E2E. |
| Canvas availability 001.1-001.5 | Profile/registry contracts, service/MCP/HTTP authorization and package tests, desktop/phone E2E. |
| Dynamic graduation 001.1-001.7 | Base-plan completion evidence, profile/route/conductor/recovery tests, desktop/phone E2E. |

Keep permanent enabled behavior tests when deleting disabled-path tests. Run
the focused runtime registry, config, and profile contract checks after every
retirement, since they require exact backend/frontend/profile key equality.

## E2E tests

Build the backend and `apps/web` E2E bundle after changing embedded profiles or
frontend code. For canvas specs, also build the E2E plugin UI/package. Use one
worker per guarded shard as documented in `apps/web/e2e/README.md`.

- Office: `tests/office/workflow-quorum-transitions.spec.ts` on `chromium`.
- LSP: `tests/lsp/lsp-file-intelligence.spec.ts` on `chromium`,
  `tests/lsp/mobile-lsp-file-intelligence.spec.ts` on `mobile-chrome`, and
  `tests/docker/lsp-file-intelligence.spec.ts` on `containers` with Docker.
- Canvas: `tests/canvas/plugin-canvas.spec.ts` on `chromium` and
  `tests/canvas/mobile-plugin-canvas.spec.ts` on `mobile-chrome`;
  include `canvas-host-origins.spec.ts` for the hosting boundary.
- Dynamic routing: finish the base plan's dedicated desktop/mobile project
  matrix and rerun those specs without a feature override; include settings,
  task, utility, workflow, and Office routing scenarios.

## Work orders

- [x] [Task 01: Retire Office session identity flag](task-01-office-session-identity.md)
- [x] [Task 02: Promote LSP continuity](task-02-lsp-default-on.md)
- [x] [Task 03: Promote canvases](task-03-canvases-default-on.md)
- [ ] [Task 04: Promote dynamic routing](task-04-dynamic-routing-default-on.md)
- [x] [Task 05: Retire LSP continuity flag](task-05-lsp-retirement.md)
- [ ] [Task 06 cancelled: retain canvas control](task-06-canvases-retirement.md)
- [ ] [Task 07 cancelled: retain routing switch](task-07-dynamic-routing-retirement.md)

Task 04 requires the dependencies above. Neither cancelled order is executable.

## Verification results

Task 01 retired Office session identity after its prior default-on release.
Task 02 promoted LSP continuity to default-on with the restart-required kill
switch retained. Focused Go tests, backend lint/build, frontend typecheck/build,
32 focused Vitest tests, public-doc validation, 19 desktop E2E tests, 4
phone/tablet E2E tests, and 3 Local Docker E2E tests passed. See each work order
for command details.

Task 03 promoted canvases and kept the restart-required off switch. Its
work order records the external Codex ACP publication, desktop and phone
flows, and production-profile opt-out evidence. Task 06 is cancelled to preserve that switch.

Task 05 retired the LSP continuity toggle after nine default-on Stable releases. Its
work order records the stale override checks, desktop and tablet reattachment,
phone viewer behavior, and Local Docker tests.

Task 04 remains open: the default was flipped by explicit user decision ahead of the open graduation gates. The base routing plan, keyword pilot, Office migration, and remaining restart/flag-matrix/legacy-row evidence remain listed as open gates rather than being marked done. Final verification on the default-on tree passed backend build, vet, full tests, and lint (0 issues); web typecheck, lint, and i18n check/parity; all four Vitest shards; public, specification, and plan validation; the dedicated `dynamic-routing` (7), `dynamic-routing-mobile` (2), and `routing` (9) Playwright projects; and the desktop, auth, and phone E2E suite (82/25/46 passed).

## Risks

- For retiring flags only, superseding an old false override intentionally turns the behavior on for that
  installation. Release notes must call out this compatibility change.
- Canvas default exposure increases the number of installations able to run
  agent-authored packaged code. Existing grants, isolation, and startup failure
  recovery must be proven before promotion.
- LSP continuity retains task hosts and processes after browser detachment;
  capacity and one-hour expiry must bound resource use under default-on load.
- Dynamic routing cannot be promoted merely because its rollout-blocker repair
  is complete. Its base plan still lists unfinished lifecycle and E2E work.
- Each retirement touches shared registry/profile/frontend contract files.
  Implement them serially and rerun the exact contract tests after each edit.
