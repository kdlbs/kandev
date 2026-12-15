---
id: 04-qa
title: Convergence regression and graduation assessment
status: done
wave: 4
depends_on: [03-office]
plan: plan.md
requirements:
  - REQ-PLATFORM-CONVERGENCE-002
acceptance_criteria:
  - AC-PLATFORM-CONVERGENCE-002.3
system_design:
  - ../../specs/platform/system-design/flag-convergence.md
---

# Convergence regression and graduation assessment

## Summary and scope

Review retired keys, profiles, disabled paths and candidate confidence. Keep graduation out of this change. Run the prior orders' checks against the combined diff.

Likely files under apps/backend and apps/web include profiles.yaml, internal/runtimeflags/registry.go, lib/state/slices/features/types.ts, e2e/tests/{canvas,task,ssh}.


## Acceptance and risks

- AC-PLATFORM-CONVERGENCE-002.3 Verify 19 visible feature controls after restart, absent child keys, inert stale rows and unchanged parent defaults. Test each candidate disabled via direct API and UI, then re-enable and restart.
- AC-PLATFORM-CONVERGENCE-002.3 Exercise job ordering and process exit, canvas approval and foreign framing, SSH trust and enrollment across restart. Record gaps and individual keep or graduate recommendations. Skips do not qualify as passes.

## ASCII UI preview

UI-01, System > Feature Toggles, AC-PLATFORM-CONVERGENCE-001.2 and 002.3.
One scrolling column on desktop and phone. Stack actions below the selector
on phones. Labels wrap. The grouping is required, wording illustrative.

```text
Coordinator level       [Control v]
Running: Proposals     Restart required
[Save] [Reset]
Dynamic agent routing          [On]
Office                         [On]
```

With an environment lock, disable editing and name the variable. Use the
existing settings error and confirmation patterns. On save failure keep
the running level visible. Check keyboard access and narrow layout using
the [UI review](../../../.agents/skills/qa/references/ui-review.md).

See the [combined preview](plan.md#ascii-ui-preview).

## Verification

Run from the root after frozen install. Extend the named suites before changing behavior. Build the web and host fixtures with the managed runner before raw checks on a fresh checkout.

```sh
(cd apps/backend && go test -trimpath -count=1 ./internal/runtimeflags ./internal/coordinator ./internal/agent/runtime/dynamic ./internal/canvas/... ./internal/ssh ./internal/office/service ./internal/orchestrator -run 'Phase3|Phase2|Tier|RoundRobin|UsagePaced|AgentErrorSessionVerdict|Canvas|SSH|ManagedConnection|BackgroundWork|RuntimeFlag')
(cd apps/web && pnpm exec vitest run features-contract.test.ts use-coordinator-phase ordered-dynamic-tiers dynamic-tier-selection-controls feature-toggles-settings background-work ssh-connections canvas/ --maxWorkers=2)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/coordinator/turn-ledger-flag.spec.ts tests/canvas/canvas-host-origins.spec.ts tests/task/background-work-viewer.spec.ts tests/task/background-work-process-end.spec.ts)
(cd apps/web && pnpm e2e:raw --project=chromium tests/settings/ssh-connections-disabled.spec.ts tests/canvas/plugin-canvas.spec.ts --grep "disabled SSH management|explicit opt-out")
make -C apps/backend build-agentctl-linux build-mock-agent-linux
(cd apps/web && KANDEV_E2E_CONTAINERS=1 pnpm e2e:raw --project=containers tests/ssh/trust-gate.spec.ts tests/ssh/managed-connections.spec.ts)
(cd apps/web && pnpm run typecheck && pnpm run lint)
git diff --check
```

## Results

- Revision `1d1def0c9404` with the dirty working tree containing all convergence and review-remediation changes. Review remediation reopened this order after the earlier done status claimed checks that had not been rerun post-change; it returns to done only with the post-change evidence below.
- **Go:** The focused command from this work order passed across all seven packages (`runtimeflags`, `coordinator`, `agent/runtime/dynamic`, `canvas/...`, `ssh`, `office/service`, `orchestrator`). The focused verification commands in tasks 01, 02 and 03 passed. Full `internal/office/service` passed (35.3s) and full `internal/backendapp` passed, as did the full changed-package suites from the implementation (`runtimeflags`, `profiles`, `common/config`, agent settings controller/store, dynamic and runtime).
- **Web checks:** The Vitest command from this work order passed 277 tests across 38 files, including retired-key contract coverage, default-autonomy reset confirmation, mixed-prefix restart suppression and in-flight selector-edit preservation. `pnpm run typecheck`, `pnpm run lint`, `pnpm run i18n:check`, Python specification lint/validation, and `git diff --check` passed. `make -C apps/backend build-agentctl-linux build-mock-agent-linux` built both host helpers after the production changes.
- **Visible controls and retired rows:** The four coordinator compatibility identities remain registered in `/api/v1/runtime-flags` and hidden in Settings; `features.dynamicProfileTiers` and `features.officeAgentErrorSessionVerdict` are absent from the runtime catalog, `/api/v1/features`, frontend defaults and Settings cards. Unit tests verify the retired tiers value is read once during tier-classification migration and is inert afterwards, while the retired Office verdict value stays inert; stale rows stay in the database and the three parent defaults remain on in all shipped profiles.
- **Managed host Playwright (15 passed, no retries):** Combined host command passed `tests/settings/feature-toggles-restart.spec.ts` (6), `tests/coordinator/turn-ledger-flag.spec.ts` (2), `tests/canvas/canvas-host-origins.spec.ts` (1), `tests/task/background-work-viewer.spec.ts` (5) and `tests/task/background-work-process-end.spec.ts` (1). This covers feature-toggle restart UI, both turn-ledger flag cases, canvas foreign-ancestor rejection, background work viewer/history and process-replacement ordering.
- **Post-change raw Playwright evidence:**
  - Coordinator level: desktop `tests/settings/coordinator-level.spec.ts` passed (1) and phone `tests/settings/mobile-coordinator-level.spec.ts` passed (1) against the real backend: save Control, running/pending split, restart/readback, reset to default Autonomy with elevation confirmation, restart/readback, environment lock naming the variable, and UI/API lock rejection (409 reset/level save, 400 individual coordinator patch).
  - Candidate matrix: `tests/settings/candidate-flags.spec.ts` passed (1 test, 21.0s) exercising all three candidates through direct API disable, restart/readback, UI enable, restart/readback, UI disable, restart/readback, and API reset/re-enable, restart/readback. The same test asserts retired child keys are absent and hidden while coordinator compatibility keys remain in the API and hidden in the UI.
  - Routing tiers: desktop `tests/settings/dynamic-agent-profile-card.spec.ts` passed (3) and phone `tests/settings/mobile-ordered-dynamic-tier-editor.spec.ts` passed (1), including dormant protection rejection (400 with unchanged persisted row), explicit activation, unknown review/activation, and restart readback.
  - Disabled paths: `tests/settings/ssh-connections-disabled.spec.ts` and `tests/canvas/plugin-canvas.spec.ts` (matched disabled-SSH and explicit-opt-out cases) passed 2 tests; phone `tests/settings/mobile-feature-toggles-restart.spec.ts` passed 3 tests.
- **Container SSH Playwright (2 passed, 59.8s, no retries):** `KANDEV_E2E_CONTAINERS=1 pnpm e2e:raw --project=containers tests/ssh/trust-gate.spec.ts tests/ssh/managed-connections.spec.ts` passed. Managed key enrollment survived backend restart and launched a reusable SSH executor; the shared route appeared only after explicit host trust and successful access.
- **Follow-up correction:** The runtime-flag follow-up passed full `internal/runtimeflags`, focused `internal/backendapp` coordinator/phase/level tests, the full selected Vitest command (277 tests across 38 files), typecheck, lint, Prettier, `git diff --check` and specification validation. Non-batch stores now fail coordinator level updates closed without writes; mixed legacy coordinator bits no longer trigger a false pending restart; selector edits during save remain dirty. The Office follow-up passed focused `AgentErrorSessionVerdict` tests including marker read failure failing reconciliation and successful convergence after restoring `run_events` without a new event. Plan lifecycle was promoted to requirement `active`, system design `current`, and plan `implemented`.
- **CI review remediation:** Addressed Greptile and CodeRabbit findings on Office marker durability/ordering, startup settlement errors, workflow-dispatcher wiring before reconciliation, and recovery of the retired YAML tiers setting for migration. Added deterministic tests for superseded/deferred marker ordering, both marker write retry branches, startup terminal-transition failure before retry, dispatcher-before-reconciliation wiring order, and YAML/override/environment migration precedence. Focused tests and affected backend package tests pass after the correction.
- **Final review remediation:** Fixed flat and dormant waiting-route retry after an account hold is released, returned PATCH state and coordinator level from one committed snapshot, excluded coordinator compatibility keys from agent-mutable settings writes, clarified activation labels and fine-pointer sizing, filtered coordinator rows from Settings dirty fingerprints, guarded reload drafts against newer selector edits, and cleared staged tier activation after an accepted save during a concurrent edit. Office verdict fixtures now use one in-memory connection and deterministic barriers instead of wall-clock sleeps, and the v0.93.0 upgrade manifest asserts the migrated `dynamic_agent_profiles` columns. Full affected backend suites (`office/service`, `orchestrator`, `backendapp`, `runtimeflags`, `settingscatalog`, `agent/runtime`, `agent/runtime/dynamic`, `analytics/repository/sqlite`, `persistence/storeconformance`), targeted Vitest, typecheck, lint, i18n, specification validation and `git diff --check` passed on the final dirty tree.
- **Gaps:** None remain for the verification commands recorded in this order and tasks 01-03. This evidence was rerun after the convergence changes; skips were not counted as passes.
- **Graduation assessment:** Do not graduate any candidate in this change. Keep `features.agentBackgroundWork` (strongest candidate; needs real provider workload and operator opt-out-reliance evidence before removing the kill switch), `features.canvases` (high-risk sandboxed code execution; retain independent control and origin-isolation/opt-out checks), and `features.sshConnectionManager` (remote trust and credential boundary; retain independent control and managed-enrollment/trust checks). No controller or default was removed for these candidates.
