---
id: "10-office-routing-handoff"
title: "Office routing handoff"
status: completed
wave: 8
depends_on: ["06-logical-session-integration", "08-dynamic-profile-settings"]
plan: "plan.md"
requirements:
  - REQ-AGENTS-DYNAMIC-AGENT-ROUTING-001
acceptance_criteria:
  - AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.4
  - AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.8
  - AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.31
system_design:
  - ../../specs/agents/system-design/dynamic-agent-routing-01.md
  - ../../specs/agents/system-design/dynamic-agent-routing-02.md
---

# Task 10: Office routing handoff

- **Acceptance:** Persist Office `execution_agent_profile_id`, use the shared
  resolver, remove legacy routing endpoints, UI, seeding, runtime ownership,
  `StartTaskWithRoute`, and the full `RouteOverride` overlay chain. Prove all
  three legacy tables and rows survive upgrade unchanged and unread.
- **Files likely touched:** `apps/backend/internal/office/{scheduler,onboarding,dashboard,service,routing,repository/sqlite}/**`,
  `apps/backend/internal/orchestrator/task_operations.go`,
  `apps/backend/internal/orchestrator/executor/{executor,executor_execute}.go`,
  `apps/backend/internal/backendapp/{main,adapters}.go`,
  `apps/backend/internal/agent/runtime/lifecycle/{manager_launch,types}.go`,
  `apps/backend/internal/agent/registry/canonical_routing_providers.go`,
  `apps/web/app/office/**`, `apps/web/hooks/domains/office/**`,
  `apps/web/lib/api/domains/office-routing-api.ts`,
  `apps/web/e2e/tests/office/{office-routing-*,mobile-provider-routing-profiles}.spec.ts`,
  `apps/web/e2e/helpers/office-routing.ts`, and `AGENTS.md`.
- **Dependencies:** Tasks 06 and 08.
- **Parallelism:** sequential.
- **Inputs:** Spec Use in Office, Delivery and rollout, and legacy-row scenario,
  ADR Legacy Office routing data, Tasks 06 and 08, the existing Office routing
  package and route-override launch chain.
- **Output contract:** Report removed runtime owners and tests, retained schema
  evidence, flag-matrix behavior, files changed, exact commands and results,
  blockers, risks, and synchronized task and plan status.
- **Verification:** `cd apps/backend && go test -tags fts5 ./internal/office/... ./internal/orchestrator/... ./internal/backendapp/... ./internal/agent/runtime/lifecycle/... && cd ../../apps && pnpm install --frozen-lockfile && pnpm --filter @kandev/web test -- app/office hooks/domains/office lib/state/slices/office`
- **Risks:** Do not drop, rewrite, or display legacy Office routing rows.
  Unrelated Office data and disabled-mode behavior must remain valid.

## Results

Completed. Office execution routing now uses the shared dynamic resolver and
has one runtime/SQL migration owner.

- `office/routingmigration` migrates legacy `office_workspace_routing`,
  overrides, fallback order, role tiers, and author exclusion/replacement into
  deterministic dynamic profiles at upgrade, records the
  `office_routing_migration` marker/report, is idempotent, never overwrites
  existing user edits, leaves all three legacy tables and rows unchanged,
  binds only unbound Office identities, skips exhausted retries after the
  bounded wait, and logs unrepresentable settings while surfacing them in the
  Office dashboard. Migration runs only when dynamic routing is enabled on
  upgrade, returns database failures so startup fails visibly and retries next
  boot, and leaves disabled legacy workspaces on their first-provider mapping.
  With dynamic routing turned off after migration, an Office identity bound to
  a dynamic profile launches its first enabled candidate without fallback.
- Legacy Office runtime ownership, endpoints, UI, onboarding seeding, agent
  override persistence, run-detail legacy route-attempt reads,
  `StartTaskWithRoute`, and the full `RouteOverride` overlay chain are removed.
  Office execution-profile selection includes concrete and dynamic profiles
  while excluding rich Office identities.
- Office author-provider exclusion and replacement use the shared resolver and
  scheduler launch metadata (`dynamic_excluded_providers`) and persist the
  resolved route for `GetTaskAuthorProvider`. Office sessions bind concrete
  launch profiles, follow concrete Office bindings on failure, and reselect
  when the Office identity's execution binding changes.
- Legacy tables remain retained and unread by request paths. SQLite and
  PostgreSQL migration/retention tests pass; desktop/mobile Office selection,
  prepared-session replacement, author exclusion, onboarding, and migration
  browser journeys pass.

Verification:

- `go test -tags fts5 ./internal/office/routingmigration -count=1` (SQLite and PostgreSQL passed with `KANDEV_TEST_POSTGRES_DSN` pointed at the local disposable PostgreSQL instance; includes disabled-workspace first-provider binding and failed-migration retry cases)
- `go test -tags fts5 ./internal/backendapp -run 'TestProvideRepositories(SkipsOfficeRoutingMigrationWhenDynamicRoutingDisabled|FailsVisiblyOnOfficeRoutingMigrationError)' -count=1` (passed)
- `go test -tags fts5 ./internal/office/dashboard -run 'TestDashboardRoutingMigrationWarnings' -count=1` (passed)
- `go test -tags fts5 ./internal/agent/runtime -run 'TestResolveOfficeDynamicBindingWhileRoutingDisabledUsesFirstEnabledCandidate' -count=1` (passed)
- `go test -tags fts5 ./internal/office/repository/sqlite -run 'LegacyOfficeRouting' -count=1` (SQLite and PostgreSQL legacy-row retention passed)
- `go test -tags fts5 ./internal/office/... ./internal/agent/runtime/... ./internal/orchestrator ./internal/orchestrator/executor ./internal/orchestrator/watcher -count=1` (passed)
- `go test -tags fts5 ./internal/backendapp -run 'TestTaskSessionExcludedProviders|TestTasklessRunResolvesBoundDynamicProfile' -count=1` (passed)
- `pnpm --dir apps/web e2e:run --host --project dynamic-routing` (12 passed, including Office migration, dashboard migration warnings, dynamic binding restart/re-enable, concrete execution, and flag-off rollout journeys)
- `pnpm --dir apps/web e2e:run --host --no-build --project dynamic-routing-mobile` (3 passed, including migration warning visibility)
- `pnpm --dir apps/web e2e:run --host --no-build --project chromium tests/office/prepared-session-profile-replacement.spec.ts tests/office/office-review-author-exclusion.spec.ts tests/office/onboarding.spec.ts tests/office/workspace-selection-isolation.spec.ts` (13 passed)
- `pnpm --dir apps/web e2e:run --host --no-build --project mobile-chrome tests/office/mobile-dynamic-agent-execution-profile.spec.ts tests/office/mobile-onboarding.spec.ts` (7 passed)
- `pnpm --dir apps/web e2e:run --host --no-build --project mobile-chrome tests/chat/mobile-oversized-user-message.spec.ts -- --repeat-each=3` (3 passed)
- `go test -tags fts5 ./internal/backendapp -run 'TestSSOAccountLifecycle|TestStartHTTPServers(MultipleLoopbackAddresses|AllFailIsFatal|PartialFailSelfHeals)' -shuffle=on -count=10` (passed; OS ephemeral ports and TLS idle-connection cleanup keep HTTP/goleak tests stable)
