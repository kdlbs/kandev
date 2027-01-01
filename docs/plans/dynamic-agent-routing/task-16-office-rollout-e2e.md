---
id: "16-office-rollout-e2e"
title: "Office rollout E2E"
status: completed
wave: 11
depends_on: ["10-office-routing-handoff", "13-routed-session-e2e"]
plan: "plan.md"
requirements:
  - REQ-AGENTS-DYNAMIC-AGENT-ROUTING-001
acceptance_criteria:
  - AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.4
  - AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.24
  - AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.31
system_design:
  - ../../specs/agents/system-design/dynamic-agent-routing-01.md
  - ../../specs/agents/system-design/dynamic-agent-routing-02.md
---

# Task 16: Office rollout E2E

- **Acceptance:** Prove desktop and phone Office identities can select concrete
  or dynamic execution profiles. Prove legacy routing rows remain unread. Cover
  `office=on` with dynamic routing off, persisted dynamic restart, re-enable
  reconciliation, and concrete Office execution.
- **Files likely touched:**
  `apps/web/e2e/tests/office/dynamic-agent-execution-profile.spec.ts`,
  `apps/web/e2e/tests/office/mobile-dynamic-agent-execution-profile.spec.ts`,
  `apps/web/e2e/tests/task/dynamic-agent-routing-rollout.spec.ts`, and focused
  Office or runtime-flag E2E helpers matched by the dedicated routing projects.
- **Dependencies:** Tasks 10 and 13.
- **Parallelism:** sequential. Office and rollout scenarios share restart and
  feature-flag fixture state.
- **Inputs:** Spec Use in Office, Delivery and rollout, Persistence guarantees,
  and legacy-row and flag scenarios, Tasks 10 and 13, `/e2e`, `/mobile-parity`,
  and current Office fixtures.
- **Output contract:** Report the flag matrix, mobile selector outcome,
  legacy-row evidence, RED and GREEN runs, discovered test counts, files
  changed, exact commands and results, cleanup, blockers, risks, and
  synchronized task and plan status.
- **Verification:** `cd apps && pnpm install --frozen-lockfile && cd web && pnpm e2e:run --project dynamic-routing tests/office/dynamic-agent-execution-profile.spec.ts tests/task/dynamic-agent-routing-rollout.spec.ts && pnpm e2e:run --project dynamic-routing-mobile tests/office/mobile-dynamic-agent-execution-profile.spec.ts`
- **Risks:** Every restart must restore baseline environment state. Poll exact
  session state before lifecycle assertions. Re-enabling the flag must reconcile
  durable state without a duplicate launch.

## Results

Completed. Desktop and phone Office identities select concrete or dynamic
execution profiles, and legacy routing surfaces/endpoints are removed while
legacy rows remain retained, unread, and unchanged.

- Desktop covers concrete/dynamic selection and removal of legacy routing
  surfaces, persisted dynamic binding across backend restart, re-enable
  reconciliation, launching the first enabled candidate for a dynamic-bound
  Office identity while dynamic routing is off, concrete Office execution with
  `office=on` and dynamic routing off on a fresh instance,
  prepared-session binding/replacement, legacy workspace routing migration with
  legacy rows preserved, and dashboard visibility of migration warnings. Phone
  covers the Office configuration binding, inline routed-session recovery, and
  migration warning visibility.
- Real-provider trial in a disposable Kandev instance using host logged-in CLI
  homes (no credential read/copy/print) completed cheap synthetic prompts for
  `claude-acp` through a dynamic profile, `codex-acp`, and `opencode-acp`:
  each reached `WAITING_FOR_INPUT` with the exact synthetic token response and
  no error; the dynamic Claude task reported route generation 1 / active.

Verification:

- `pnpm --dir apps/web e2e:run --host --project dynamic-routing` (12 passed)
- `pnpm --dir apps/web e2e:run --host --no-build --project dynamic-routing-mobile` (3 passed)
- `pnpm --dir apps/web e2e:run --host --no-build --project chromium tests/office/prepared-session-profile-replacement.spec.ts tests/office/office-review-author-exclusion.spec.ts tests/office/onboarding.spec.ts tests/office/workspace-selection-isolation.spec.ts` (13 passed)
- `pnpm --dir apps/web e2e:run --host --no-build --project mobile-chrome tests/office/mobile-dynamic-agent-execution-profile.spec.ts tests/office/mobile-onboarding.spec.ts` (7 passed)
- `pnpm --dir apps/web e2e:run --host --no-build --project mobile-chrome tests/chat/mobile-oversized-user-message.spec.ts -- --repeat-each=3` (3 passed)
- Real-provider disposable-instance trial (claude-acp dynamic, codex-acp concrete, opencode-acp concrete; 3/3 exact token responses, zero session errors)
- Real-provider fallback disposable-instance trial: a first claude-acp candidate pointed at a local failing endpoint returned classified `model_unavailable`; the route advanced to generation 2 (`policy_skip`) on a real codex-acp second candidate and returned the exact synthetic token. The disposable instance and stub were removed.
