---
id: "02-navigation"
specification_version: 1
title: "Fold Integrated Control into Coordinator"
status: in_progress
wave: 2
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLATFORM-ROLLOUT-002
acceptance_criteria:
  - AC-PLATFORM-ROLLOUT-002.1
  - AC-PLATFORM-ROLLOUT-002.2
  - AC-PLATFORM-ROLLOUT-002.3
system_design:
  - ../../specs/platform/system-design/runtime-control-rollout.md
---

# Fold Integrated Control into Coordinator

## Summary

Use the running Coordinator level for navigation. Retire only the standalone control. Keep Coordinator defaults and independent Kanban overview admission unchanged.

## In scope

Remove KANDEV_FEATURES_INTEGRATED_CONTROL from profiles.yaml, FeaturesConfig.IntegratedControl and registration bindings, and integratedControl from frontend feature defaults and discovery. Append the exact features.integratedControl and environment pair to retiredRuntimeFlagIdentities. Preserve SQLite rows, reject old edits and ignore legacy values. Keep route identifiers and translation keys. Publish the [upgrade notes](plan.md#upgrade-notes-for-orders-02-05-and-06).

Reuse the normalized coordinator bit for the picker, sidebar, SPA and provider. Resolve the independent overview first. No additional backend privileges. Keep existing native authorization and stale-read invalidation. In backendapp workspace route fixtures replace the removed config field with Coordinator off/on coverage.

## Out of scope

Coordinator promotion, new automation rights, changes to shared counts, changes to chat recovery and creation of coordinator conversations.

## Acceptance

- AC-PLATFORM-ROLLOUT-002.1 Running level controls all integrated views and deep links after restart.
- AC-PLATFORM-ROLLOUT-002.2 Upgrades ignore both legacy values. Providers follows the parent. Chat notices remain.
- AC-PLATFORM-ROLLOUT-002.3 Preserve original authorized sessions and the two-board Kanban overview threshold.

## ASCII UI preview

### UI-02 — Workspace picker

AC-PLATFORM-ROLLOUT-002.1 through .3. Desktop menu and phone navigation sheet share this order. With fewer than two readable Kanban workspaces omit the first row in both states. Keep one phone scroll owner, wrapped labels and 44px touch targets.

```text
Disabled                 Proposals or higher
Kanban overview          Kanban overview
Workspace A              Integrated Control > Providers
Workspace B              Workspace A
                         Workspace B
```

A direct disabled dashboard link returns to ordinary navigation. Preserve the existing empty, denied and failed states when enabled. The phone sheet closes on selection.

[Combined preview](plan.md#ascii-ui-preview)

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/profiles/profiles.yaml",
    "apps/backend/internal/common/config/config.go",
    "apps/backend/internal/runtimeflags/registry.go",
    "apps/backend/internal/runtimeflags/registry_test.go",
    "apps/backend/internal/runtimeflags/coordinator_level_test.go",
    "apps/backend/internal/backendapp/workspace_overview_routes_test.go",
    "apps/backend/internal/backendapp/workspace_running_counts_routes_test.go",
    "apps/web/lib/state/slices/features/types.ts",
    "apps/web/lib/state/slices/features/features-contract.test.ts",
    "apps/web/src/spa-routes.tsx",
    "apps/web/src/spa-routes.integrated-control.test.ts",
    "apps/web/src/spa-routes.coordinator.test.ts",
    "apps/web/components/app-sidebar/app-sidebar-workspace-picker.tsx",
    "apps/web/components/app-sidebar/app-sidebar-workspace-picker.test.tsx",
    "apps/web/components/integrated-control/integrated-control-provider.tsx",
    "apps/web/components/integrated-control/integrated-control-conversation.test.tsx",
    "apps/web/components/integrated-control/integrated-control-dashboards.test.tsx",
    "apps/web/hooks/domains/coordinator/use-integrated-control-data.ts",
    "apps/web/hooks/domains/coordinator/use-integrated-control-data.test.tsx",
    "apps/web/lib/navigation/integrated-control.ts",
    "apps/web/e2e/tests/coordinator/integrated-control-helpers.ts",
    "apps/web/e2e/tests/coordinator/kanban-overview-helpers.ts",
    "apps/web/e2e/tests/settings/feature-toggles-restart-helpers.ts",
    "apps/web/e2e/tests/coordinator/integrated-control.spec.ts",
    "apps/web/e2e/tests/settings/feature-toggles-restart.spec.ts",
    "apps/web/e2e/tests/layout/workspace-picker-shortcut.spec.ts",
    "apps/web/e2e/tests/office/workspace-picker.spec.ts",
    "apps/web/e2e/tests/task/workspace-switch-sidebar-isolation.spec.ts",
    "apps/web/e2e/tests/coordinator/empty-states.spec.ts",
    "apps/web/e2e/tests/session/provider-wait.spec.ts",
    "apps/web/e2e/tests/coordinator/mobile-integrated-control.spec.ts",
    "apps/web/e2e/tests/settings/mobile-feature-toggles-restart.spec.ts",
    "apps/web/e2e/tests/session/mobile-provider-wait.spec.ts",
    "apps/web/e2e/helpers/coordinator-level.ts"
  ],
  "scenarios": [
    {
      "id": "levels",
      "ac": [
        "AC-PLATFORM-ROLLOUT-002.1"
      ],
      "owner": "02-navigation",
      "setup": "Clean prod, dev and E2E snapshots and all 16 legacy Coordinator masks",
      "action": "Stage a level change, reload before restart, restart and revisit picker, /control, every view and a conversation deep link",
      "expected": "Only the running prefix admits routes. Disabled makes no integrated request. Proposals and higher expose the destination even with an empty list",
      "check": "TestCoordinatorLevelOfAllSixteenMasks, SPA route matrix and both integrated-control suites with request tracing",
      "surfaces": [
        "desktop/disabled",
        "desktop/pending",
        "desktop/enabled",
        "desktop/empty",
        "phone/disabled",
        "phone/pending",
        "phone/enabled",
        "phone/empty"
      ]
    },
    {
      "id": "upgrade",
      "ac": [
        "AC-PLATFORM-ROLLOUT-002.2"
      ],
      "owner": "02-navigation",
      "setup": "Saved and environment true and false for the old key, crossed with parent off and on. Seed a provider wait",
      "action": "Restart upgraded installation, inspect Settings and boot data, try stale PATCH and open Providers then the chat",
      "expected": "Old key absent, edits rejected, neither value changes navigation. Providers follows Coordinator and chat still explains the wait",
      "check": "Registry retirement test, feature contract, both restart suites, provider-wait and integrated-control suites",
      "surfaces": [
        "desktop/retired",
        "desktop/providers",
        "desktop/chat-wait",
        "phone/retired",
        "phone/providers",
        "phone/chat-wait"
      ]
    },
    {
      "id": "identity",
      "ac": [
        "AC-PLATFORM-ROLLOUT-002.3"
      ],
      "owner": "02-navigation",
      "setup": "Proposals only, two allowed workspaces, denied workspace and existing coordinator draft",
      "action": "Open original conversation, switch away and back, deny a read then fail a refresh. Inspect HTTP and WS activity",
      "expected": "Same selection, IDs and draft. No denied data, replacement, launch, prepare, resume or prompt. Failed and empty remain distinct",
      "check": "Reuse controlNavigationCases and existing conversation, permissions and transport assertions",
      "surfaces": [
        "desktop/draft",
        "desktop/denied",
        "desktop/failed",
        "phone/draft",
        "phone/denied",
        "phone/failed"
      ]
    },
    {
      "id": "overview",
      "ac": [
        "AC-PLATFORM-ROLLOUT-002.3"
      ],
      "owner": "02-navigation",
      "setup": "Coordinator disabled then enabled. One readable Kanban workspace plus Office, then add a second readable board",
      "action": "Open picker and direct overview, switch boards by keyboard or touch and recheck after access revocation",
      "expected": "Threshold counts only readable Kanban boards. Direct minimum state below two. Above it counts work at both levels, with no integrated reads when disabled",
      "check": "Backend workspace route fixtures, shortcut regression and both kanban-overview helper suites",
      "surfaces": [
        "desktop/minimum",
        "desktop/overview",
        "desktop/picker",
        "phone/minimum",
        "phone/overview",
        "phone/picker"
      ]
    }
  ]
}
```

## Verification

Highest risk is a stale provider or sidebar read exposing another workspace after restart or permission loss. Capture network traces, identity and draft assertions, no-launch evidence and desktop and phone states. Verify the following changes to existing tests.

- Replace TestIntegratedControlIsOptInAndRestartRequired with TestIntegratedControlRetired. Check all profiles, retired collisions, runtime flags, feature responses, stale writes and both legacy override sources. Replace the client false-default assertion with absence. Preserve all sixteen parent masks.
- Parameterize integrated-control-helpers.ts and kanban-overview-helpers.ts using explicit parent levels, including all bits false and Proposals only. Do not force the parent on for disabled cases. Keep an unmodified E2E default case. For the disabled upgrade, seed the conversation before disabling Coordinator.
- In layout/workspace-picker-shortcut.spec.ts the second ArrowDown currently expects the first workspace. With two boards the default sequence becomes overview, Integrated Control, first board. Test the original sequence with Coordinator disabled too. Verify Office picker, empty states and sidebar isolation select by identity. Do not globally disable Coordinator to recover test order.
- Use features.agentProjects, KANDEV_FEATURES_AGENT_PROJECTS and the Agent Projects switch for RESTART_REQUIRED_CARD, save/reset and the environment-lock case in feature-toggles-restart.spec.ts and its shared helper. It defaults off and requires restart. Keep the Office pending-restart stub independent. Run both desktop and phone.

Run from root after manifest setup. Record Results with fixture levels, prior overrides, traces and screenshots. Follow the [release gates](plan.md#release-gates-and-owner-documents).

```bash
set -e
(cd apps/backend && go test -trimpath ./internal/runtimeflags ./internal/profiles ./internal/common/config)
(cd apps/backend && go test -trimpath ./internal/backendapp -run 'WorkspaceOverview|WorkspaceRunningTaskCounts')
(cd apps && pnpm --filter @kandev/web test -- lib/state/slices/features/features-contract.test.ts src/spa-routes.integrated-control.test.ts src/spa-routes.coordinator.test.ts components/app-sidebar/app-sidebar-workspace-picker.test.tsx components/integrated-control/integrated-control-conversation.test.tsx components/integrated-control/integrated-control-dashboards.test.tsx hooks/domains/coordinator/use-integrated-control-data.test.tsx)
(cd apps/web && pnpm run typecheck && pnpm run lint)
(cd apps/web && pnpm e2e:run --host --project chromium tests/coordinator/integrated-control.spec.ts tests/settings/feature-toggles-restart.spec.ts tests/layout/workspace-picker-shortcut.spec.ts tests/office/workspace-picker.spec.ts tests/task/workspace-switch-sidebar-isolation.spec.ts tests/coordinator/empty-states.spec.ts tests/session/provider-wait.spec.ts)
(cd apps/web && pnpm e2e:run --host --project mobile-chrome tests/coordinator/mobile-integrated-control.spec.ts tests/settings/mobile-feature-toggles-restart.spec.ts tests/session/mobile-provider-wait.spec.ts)
git diff --check
```

## Files likely touched

See the scenario inventory, configuration guide and Coordinator documentation. Include additional touched fixtures and locale files in the inventory before verifying.

## Dependencies

None. Serialize shared registry and Settings fixture edits in manifest order.

## Risks

Explicit former opt-outs cease to hide navigation. Document both upgrade directions and verify no new access or side effects.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/platform/requirements/runtime-control-rollout.md), [design](../../specs/platform/system-design/runtime-control-rollout.md), [navigation](../../specs/ui/system-design/integrated-control-navigation.md) and [Coordinator](../../specs/coordinator/system-design/coordinators.md).

## Resume

```json
{
  "progress": "Completed the Coordinator navigation fold, standalone flag retirement, docs, restart helpers and focused route/picker tests on the current working tree. Linked browser specs now pass locally; release evidence is still open.",
  "files": "Coordinator/integrated-control navigation and provider changes, retired-identity contracts, restart helpers, coordinator-level test helper and docs recorded in Scenarios inputs.",
  "evidence": "Focused Go and web checks passed. Rebased onto origin/main 4efa800ddc; local browser runs on 2026-12-30, repeated after the rebase: integrated-control, Kanban overview, Feature Toggles restart and provider-wait specs passed in chromium and mobile-chrome; workspace picker specs passed in chromium. No surface captures, production-profile pilot or version 1 receipt is recorded, and these runs do not prove every scenario variant.",
  "remaining": "Production-profile pilot and upgrade from saved and environment values of the retired key; a reviewed capture for every surface; version 1 receipts.",
  "next": "Run the disposable production-profile pilot, map each scenario surface to a reviewed capture, retain proof files in an allowed location, then write version 1 Results receipts.",
  "code_complete": true
}
```

## Results

Retired `features.integratedControl` / `KANDEV_FEATURES_INTEGRATED_CONTROL` with append-only identity retention. SPA routes, picker and provider now consume the running normalized Coordinator bit; Kanban overview stays independent. Preserved coordinator defaults, permissions, conversation identity and upgrade docs. Focused Go contracts, route/picker tests, typecheck, lint and docs validation passed; the linked browser suites passed locally on 2026-12-30. Updated workspace route fixtures and restart helpers to Coordinator/Agent Projects coverage.
