---
id: "14-caller-selection-e2e"
title: "Caller selection E2E"
status: in_progress
wave: 11
depends_on: ["07-utility-profile-integration", "13-routed-session-e2e"]
plan: "plan.md"
requirements:
  - REQ-AGENTS-DYNAMIC-AGENT-ROUTING-001
acceptance_criteria:
  - AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.6
  - AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.7
  - AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.10
system_design:
  - ../../specs/agents/system-design/dynamic-agent-routing-01.md
  - ../../specs/agents/system-design/dynamic-agent-routing-02.md
---

# Task 14: Caller selection E2E

- **Acceptance:** Prove workflow and utility selectors pass one logical dynamic
  profile ID and receive routed concrete attribution. Prove a utility fallback
  returns one result without creating a task tab.
- **Files likely touched:**
  `apps/web/e2e/tests/workflow/dynamic-agent-profile.spec.ts`,
  `apps/web/e2e/tests/settings/dynamic-utility-profile.spec.ts`, and focused E2E
  helpers already matched by the dedicated routing project.
- **Dependencies:** Tasks 07 and 13.
- **Parallelism:** sequential.
- **Inputs:** Spec Use in Kanban and workflows and Use by utility agents, Tasks
  07 and 13, `/e2e`, and current workflow and utility fixtures.
- **Output contract:** Report caller attribution, utility tab-count evidence,
  RED and GREEN runs, discovered test counts, files changed, exact commands and
  results, cleanup, blockers, risks, and synchronized task and plan status.
- **Verification:** `cd apps && pnpm install --frozen-lockfile && cd web && pnpm e2e:run --project dynamic-routing tests/workflow/dynamic-agent-profile.spec.ts tests/settings/dynamic-utility-profile.spec.ts`
- **Risks:** Poll exact session state before lifecycle assertions. Use API state
  only as supporting evidence for a visible UI outcome.

## Results

In progress. Dedicated workflow E2E routes a dynamic logical profile through
the workflow selector to concrete turn attribution with one logical session.
The utility E2E routes a dynamic profile to its first concrete candidate without
creating a task tab and covers the classified pre-result fallback: the first
candidate returns an ACP provider-unavailable error once, the successor
completes the same logical utility call, and one call is recorded for the
second concrete profile with no task tab.

The utility fallback gap is closed. The order remains open because declared
dependencies orders 07 and 13 are open.

Verification:

- `pnpm --dir apps/web e2e:run --host --no-build --project dynamic-routing` (7 passed on final artifacts, including both `dynamic-agent-profile.spec.ts` workflow routing and `dynamic-utility-profile.spec.ts` success plus fallback)
- `go test -tags fts5 ./internal/utility/service ./cmd/mock-agent -run 'TestProfilePromptClassifiesWrappedUtilityACPError|TestConfiguredOnceFailureFailsFirstPromptOnly' -count=1` (passed)
- `go test -tags fts5 ./internal/backendapp -run 'TestPluginUtility|TestPlugins' -count=1`
