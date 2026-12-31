---
id: "09-routed-chat-presentation"
title: "Routed chat presentation"
status: in_progress
wave: 7
depends_on: ["06-logical-session-integration", "08-dynamic-profile-settings"]
plan: "plan.md"
requirements:
  - REQ-AGENTS-DYNAMIC-AGENT-ROUTING-001
acceptance_criteria:
  - AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.10
  - AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.18
  - AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.34
  - AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.35
system_design:
  - ../../specs/agents/system-design/dynamic-agent-routing-01.md
  - ../../specs/agents/system-design/dynamic-agent-routing-02.md
---

# Task 09: Routed chat presentation

- **Acceptance:** Apply route/capability events by generation, preserve logical
  tab and author identity, localize reason enums, render immutable concrete
  badges, replace controls without remounting the composer, and render waiting
  or action-required recovery actions with expected generations.
- **Files likely touched:** `apps/web/lib/state/slices/session/**`,
  `apps/web/hooks/domains/session/**`, `apps/web/components/task/chat/**`,
  `apps/web/components/task/dockview-{shared,panel-content}.tsx`, locale catalogs.
- **Dependencies:** Tasks 06 and 08.
- **Parallelism:** parallel-safe with Task 07. This task owns only frontend
  session and chat files after Task 06 fixes the event and action contracts.
- **Inputs:** Spec Route and capability events, Settings interaction and mobile
  parity, and API surface, Tasks 06 and 08, existing session action hooks and
  mobile task chat composition.
- **Output contract:** Report generation handling, localized route reasons,
  mobile recovery controls, files changed, exact commands and results,
  blockers, risks, and synchronized task and plan status.
- **Verification:** `cd apps && pnpm install --frozen-lockfile && pnpm --filter @kandev/web test -- lib/state/slices/session components/task/chat hooks/domains/session && cd web && pnpm run typecheck && pnpm run i18n:check && pnpm run i18n:ratchet`
- **Risks:** Late frames cannot overwrite new provider controls or historical attribution.

## Results

In progress. Session state applies route and capability events only at the
current route generation and discards stale frames. Provider/model turn
snapshots render as immutable concrete attribution; durable route rows use
localized reason enums and profile labels and survive reload. Capability
replacement updates model/mode/config stores for the matching generation, and
desktop/phone recovery controls send expected-generation `session.route_action`
requests while preserving drafts.

The order returns to in_progress because its declared dependency order 06 is
open again. A routed-session E2E journey proving live capability replacement
without remounting the composer is also still missing (tracked under order 13);
current evidence is unit/state-level plus fallback recovery E2E.

Verification:

- `pnpm --dir apps/web test -- --run lib/ws/handlers/session-routes.test.ts components/task/chat/messages/message-session-config.test.ts components/task/chat/dynamic-route-recovery.test.tsx`
- `pnpm --dir apps/web e2e:run --host --no-build --project dynamic-routing tests/task/dynamic-agent-routing.spec.ts` (2 passed)
- `pnpm --dir apps/web e2e:run --host --no-build --project dynamic-routing-mobile tests/task/mobile-dynamic-agent-routing.spec.ts` (1 passed)
