---
id: "13-routed-session-e2e"
title: "Routed session E2E"
status: completed
wave: 10
depends_on: ["09-routed-chat-presentation", "11-core-routing-observability"]
plan: "plan.md"
requirements:
  - REQ-AGENTS-DYNAMIC-AGENT-ROUTING-001
acceptance_criteria:
  - AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.10
  - AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.18
  - AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.29
  - AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.30
  - AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.34
  - AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.35
system_design:
  - ../../specs/agents/system-design/dynamic-agent-routing-01.md
  - ../../specs/agents/system-design/dynamic-agent-routing-02.md
---

# Task 13: Routed session E2E

- **Acceptance:** Add isolated desktop and mobile Playwright projects for
  multi-provider routing. Prove one-tab fallback, immutable badges, localized
  route rows, capability replacement, waiting actions, stale-generation
  rejection, restart recovery, and retained composer state. Use explicit
  project matchers for every multi-provider spec in this package and exclude those
  paths from the default Chromium and mobile projects. The desktop project owns
  the task, rollout, workflow, utility, and Office files named in the plan. The
  mobile project owns the two phone files named there.
- **Files likely touched:** `apps/web/e2e/playwright.config.ts`,
  `apps/web/e2e/tests/task/dynamic-agent-routing.spec.ts`,
  `apps/web/e2e/tests/task/mobile-dynamic-agent-routing.spec.ts`, and focused
  dynamic-routing fixtures, helpers, or page-object methods.
- **Dependencies:** Tasks 09 and 11.
- **Parallelism:** parallel-safe with Task 15. This task owns E2E configuration
  and routing specs. Task 15 owns only public documentation.
- **Inputs:** Spec One logical chat, Route and capability events, API surface,
  Persistence guarantees, and route-action scenarios, Tasks 09 and 11, `/e2e`,
  `/mobile-parity`, current routing project isolation rules.
- **Output contract:** Report the dedicated project matchers, baseline reset,
  RED and GREEN runs, discovered test counts, files changed, exact commands and
  results, cleanup, blockers, risks, and synchronized task and plan status.
- **Verification:** `cd apps && pnpm install --frozen-lockfile && cd web && pnpm e2e:run --project dynamic-routing tests/task/dynamic-agent-routing.spec.ts && pnpm e2e:run --project dynamic-routing-mobile tests/task/mobile-dynamic-agent-routing.spec.ts`
- **Risks:** Each restart must restore baseline environment state. The desktop
  project must not match the mobile file, and neither spec can run in Chromium's
  default worker. Project matchers must also reserve the caller and Office specs
  owned by Tasks 14 and 16 without matching profile-settings specs.

## Results

Completed. Isolated `dynamic-routing` and `dynamic-routing-mobile` projects own
the multi-provider specs and the default projects exclude them.

- Desktop and phone journeys prove one logical session/tab while concrete
  execution profile attribution stays per turn, route-owned recovery controls,
  localized durable route rows, retained composer draft through recovery and
  reload, stale-generation rejection, capability replacement without composer
  remount, backend restart restoration of action_required, and accepted
  automatic fallback with no second session.
- Route recovery keeps the composer mounted and editable while blocking send
  through the shared recovery presentation path.
- Utility and workflow dynamic selection journeys also pass in the dedicated
  desktop project.

Verification:

- `pnpm --dir apps/web e2e:run --host --no-build --project dynamic-routing` (11 passed: 3 task routing, 3 Office dynamic execution, 2 rollout, 2 utility, 1 workflow)
- `pnpm --dir apps/web e2e:run --host --no-build --project dynamic-routing-mobile` (2 passed: phone route recovery and phone Office binding)
- `pnpm --dir apps/web e2e:run --host --no-build --project mobile-chrome tests/chat/mobile-oversized-user-message.spec.ts -- --repeat-each=3` (3 passed; wait sequencing around queue clear/server persistence and gate message fixed)
- `cd apps/web && pnpm exec vitest run e2e/scripts/source-index.test.ts` under six busy-loop CPU workers, 3 consecutive runs (10 passed each run; explicit per-test timeouts prevent aggregate load timeouts)
