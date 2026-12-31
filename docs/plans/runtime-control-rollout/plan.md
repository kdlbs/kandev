---
created: 2026-12-29
status: in_progress
requirements:
  - REQ-PLATFORM-ROLLOUT-001
  - REQ-PLATFORM-ROLLOUT-002
  - REQ-PLATFORM-ROLLOUT-003
  - REQ-PLATFORM-ROLLOUT-004
  - REQ-PLATFORM-ROLLOUT-005
  - REQ-PLATFORM-ROLLOUT-006
  - REQ-AGENTS-HOLD-RELEASE-001
system_design:
  - ../../specs/agents/system-design/account-hold-release.md
  - ../../specs/platform/system-design/runtime-control-rollout.md
legacy_specs: []
---

# Production rollout and permanent installation controls

## Overview

[Requirements](../../specs/platform/requirements/runtime-control-rollout.md) and [design](../../specs/platform/system-design/runtime-control-rollout.md). Pilot Inbox. Fold navigation into Coordinator. Move Authentication, SSH and Canvases to Installation controls. Verify Usage History after Costs. Fold the keyword classifier into opt-in dynamic routing and withdraw both Claude experiments. Work in wave order where eligible. The routing fold and Claude withdrawal are independent of Costs.

## Scope

[Order 02](task-02-navigation.md) folds Integrated Control into the running Coordinator level. Coordinator stays off by default in production and development. E2E retains Autonomy. The ordinary Kanban overview and session wait notices remain independent.

[Graduation order 04](../selected-feature-graduation/task-04-dynamic-routing-default-on.md) owns the default-on change in all three profiles. Keep the restart-required off switch. Deliver [keyword consolidation](task-05-keywords.md) first under opt-in routing. Complete [account hold recovery](task-07-account-holds.md) and its desktop and phone verification before enabling the default. The button may ship earlier or in the same release. Close the [base-plan gaps](../dynamic-agent-routing/plan.md#promotion-readiness-audit) and verify upgrades with explicit false overrides intact.

## Technical approach

Edit apps/backend/internal/profiles/profiles.yaml through its root symlink. Before each approved promotion use a disposable production installation with explicit on, exercise the owning journey, restart off and confirm recovery. Record the version and outcome before changing the fallback. Preserve environment locks, override rows and restart semantics. Revert each fallback independently if its journey fails.

Set StabilityStable in internal/runtimeflags/registry.go for Authentication & users (off), SSH and Canvases (on). Scope FeatureTogglesSettings by existing metadata and expose a sibling System destination. No migration or new API. Keep the Canvases off switch permanently. Follow runtime-feature-flags, docs-maintainer and localization guidance during implementation.

[Costs order 04](../workflow-usage-consistency/task-04-defaults.md) remains the owner of compatible plugin defaults and the installed-release gate. By explicit user decision on 2026-12-31, the runtime `features.usageHistory` default is now on in production, development, and E2E ahead of that gate; the gate remains open and no installed receipt is claimed. Keep explicit configured, saved, or environment opt-outs. Reuse installed evidence only on unchanged inputs. Order 04 here owns the cross-source retention regression and upgrade documentation. The [startup contract](../../specs/costs/requirements/usage-history-startup.md) now records the early default flip.

Keep Organizations experimental and Team SSO unchanged. Validate dependencies across both pages using saved effective settings. Confirm first-admin ownership and loss of sign-in protection before changes. Update authentication, configuration and security guidance.

## Release gates and owner documents

Each promotion requires a production-profile pilot on a private disposable installation for one complete clean start, upgrade, on/off restart and recovery cycle. Include a second client and phone, and for Costs at least one full configured background collection interval and final-session publication. Require every linked scenario, zero skipped required cases, no unauthorized reads, duplicate writes or missing recovery. Stop on failure and restore the old fallback. Record build, configuration sources, start/end times, fixture, observations, redacted captures and rollback in the owning Results before rollout. Costs owns that evidence for Usage History. At PR assignment evaluate each promotion and control move under the [release highlight rules](../../../.agents/skills/pr/references/release-highlights.md) and record inclusion or reason for omission.

- 01 updates public sessions-and-review.md, operations.md and configuration.md for Inbox.
- 02 updates the public configuration and Coordinator guides, removes the standalone toggle and documents both upgrade directions and the independent overview.
- 03 extends [operator configuration toggles](../../specs/platform/requirements/feature-toggles.md) and [Auth AC .2](../../specs/auth/requirements/auth.md). During implementation record the permanent operator exception in an ADR amending [opt-in authentication](../../decisions/2026-07-24-opt-in-authentication.md) and [release gating](../../decisions/2026-08-01-release-toggle-gating-contract.md). Update .agents/skills/runtime-feature-flags/SKILL.md accordingly. Preserve mandatory retirement for temporary flags. [Canvas retirement](../selected-feature-graduation/task-06-canvases-retirement.md) is cancelled. Routing promotion depends on 05 and 07, independently of this settings move.
- 03 updates docs/public/{authentication,organizations,operations,feature-status,security,canvases,ssh-connection-manager,executors,configuration}.md. Add the SSH row. Mark opt-in Authentication supported. Distinguish the stable Canvases switch from experimental canvas apps. No SSO or Organizations graduation.
- 04 adds the Usage History row to configuration.md and aligns usage-history.md and operations.md with Costs at cutover. Include each key, environment variable, default, restart, opt-out and menu path.

## Upgrade notes for orders 02, 05 and 06

- Retire `features.integratedControl` / `KANDEV_FEATURES_INTEGRATED_CONTROL`. Coordinator users at Proposals or higher gain Integrated Control even with an explicit old false. Users who enabled only Integrated Control lose the dashboard and Providers view of current provider waits. Chat wait notices, Kanban overview and saved conversations remain intact. Remove obsolete environment entries. No Coordinator level changes automatically.

- Retire `features.providerKeywordContext` / `KANDEV_FEATURES_PROVIDER_KEYWORD_CONTEXT`. Previous saved or environment false no longer disables contextual classification for eligible dynamic attempts. True cannot activate it when routing is off. Disable dynamic routing and restart to opt out of the parent capability. A prior standalone keyword opt-in no longer changes fixed recovery.
- Retire `features.claudeBackgroundPromptHandoff` / `KANDEV_FEATURES_CLAUDE_BACKGROUND_PROMPT_HANDOFF` and `features.claudeMidTurnSteering` / `KANDEV_FEATURES_CLAUDE_MID_TURN_STEERING`. Even previous opt-ins now queue while running. Remove old deployment variables. Preserve history and existing queued work.
- Publish these notices in configuration, operations and release highlights. Include the removed opt-ins in the breaking-change evaluation. During implementation supersede the [steering ADR](../../decisions/2026-08-04-mid-turn-steering.md), the prompt-admission exception in the [busy-signal ADR](../../decisions/2026-07-28-coarse-running-busy-signal.md) and corresponding parts of [ADR 0049](../../decisions/0049-fine-grained-foreground-idle-busy-signal.md). Keep the accounting and coarse state contract.

## ASCII UI preview

### UI-01 — Promote Inbox

AC-PLATFORM-ROLLOUT-001.1 and AC-PLATFORM-ROLLOUT-001.2. Workspace on desktop and phone.

```text
Inbox     [On]     Office [Off]
Questions > Answer > History | Failed
GitHub connected: PR attention
```

Use one scrolling column. On phones wrap labels and place actions below values. Preserve keyboard focus and accessible status text. Grouping and visibility are required, spacing and wording illustrative.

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

### UI-03 — Separate permanent installation controls

AC-PLATFORM-ROLLOUT-003.1 through AC-PLATFORM-ROLLOUT-003.4. Settings > System on desktop and phone.

```text
Before: Feature Toggles > Authentication, SSH, Canvases
After:  Installation controls
Authentication & users   [Off] [Reset]
SSH Connection Manager   [On]  Locked by environment
Canvases     Running On   [Off] [Reset]
Save Auth changes > Review access risks
[Cancel] [Enable / Disable]
If blocked: Turn off Organizations first > Feature Toggles
[Save]    Restart required
Save failed            [Retry]
```

Use one scrolling column. On phones wrap labels and place actions below values. Preserve keyboard focus and accessible status text. Grouping and visibility are required, spacing and wording illustrative.

### UI-04 — Verify the Costs rollout against installation policy

AC-PLATFORM-ROLLOUT-004.1 and AC-PLATFORM-ROLLOUT-004.2. Workspace on desktop and phone.

```text
Stats > Token Usage
Preparing usage history > Saved totals
Off: Token Usage hidden
```

Use one scrolling column. On phones wrap labels and place actions below values. Preserve keyboard focus and accessible status text. Grouping and visibility are required, spacing and wording illustrative.


### UI-05 — Fold keyword context into routing

AC-PLATFORM-ROLLOUT-005.1 and AC-PLATFORM-ROLLOUT-005.2. Desktop and phone use one scrolling column. Preserve wrapping, keyboard focus and touch actions. Removed cards have no placeholder. Labels illustrate the required state order.

```text
Feature Toggles > Dynamic agent routing  [Off]
Routing on > Eligible failure > Recovery action
Ambiguous evidence > Manual recovery
```

### UI-06 — Withdraw Claude concurrent input experiments

AC-PLATFORM-ROLLOUT-006.1 and AC-PLATFORM-ROLLOUT-006.2. Desktop and phone use one scrolling column. Preserve wrapping, keyboard focus and touch actions. Removed cards have no placeholder. Labels illustrate the required state order.

```text
Task or Quick Chat > Running   [Cancel]
Queued (1) > Message + attachment
Settled > Send     Background jobs > Inspect
```


### UI-07 — Provider account recovery

AC-AGENTS-HOLD-RELEASE-001.1 through .3. Chat links to Settings > Agents. Desktop and phone use one scrolling column. Stack actions below the profile name on phone. Labels are illustrative.

```text
Timed wait        [Try now]
Account hold      [View held profiles]
Other viewers     Contact a settings administrator

Settings > Agents
Profile A         Account hold
Restore provider access first.
[Release hold] > [Cancel] [Confirm release]
Result            Released / Already clear / Failed [Retry]
```

## Tests

- AC-PLATFORM-ROLLOUT-001.1 and AC-PLATFORM-ROLLOUT-001.2 extend `apps/backend/internal/profiles/profiles_test.go` with `TestInboxRollout` and runtimeflags/service_test.go with `TestInboxOverrides`. Run Chromium `chat/needs-you-inbox-answer.spec.ts` and mobile-chrome `chat/mobile-needs-you-inbox-answer.spec.ts` under apps/web/e2e/tests.
- AC-PLATFORM-ROLLOUT-002.1–.3 replace the retired opt-in assertion in runtimeflags/registry_test.go, retain TestCoordinatorLevelOfAllSixteenMasks, and extend spa-routes.integrated-control.test.ts and both coordinator/integrated-control Playwright suites. See order 02 for upgrade, focus, restart and permission checks.
- AC-PLATFORM-ROLLOUT-003.1–.4 extend runtimeflags/registry_test.go TestDefinitionsIncludeCanvasMetadata and TestCutoverSSHDefaults. Cover Auth defaults separately in TestApplyProfile_DefaultsToProd. Reuse dependency_test.go and service_test.go for reset and SSO denial. See 03 for named SSH and auth checks.
- AC-PLATFORM-ROLLOUT-004.1–.2 reuse profiles/profiles_test.go TestApplyProfile_DefaultsToProd after Costs cutover, backendapp/usage_history_toggle_test.go TestUsageHistoryToggleOffStopsWritesAndKeepsErasure and the installed cases in 04.

- AC-PLATFORM-ROLLOUT-005.1–.2 extend routingerr/classify_test.go TestClassifyKeywordDisabledAndKnownPriority, orchestrator/dynamic_unclassified_fallback_test.go TestNamedProviderFailureExactConsumerBoundary and runtime/fixed_profile_circuit_test.go TestFixedProfileCircuitUsesDynamicRoutingFlag.
- AC-PLATFORM-ROLLOUT-006.1–.2 convert orchestrator/steer_test.go to queue admission regressions and keep parked_projection_no_flag_test.go coverage. Both orders extend runtimeflags/registry_test.go retired identity checks and features-contract.test.ts. See the orders for exact desktop and phone cases.

- AC-AGENTS-HOLD-RELEASE-001.1–.3 extend TestReleaseAccountBlockEndpoint and TestResolveExistingAccountBlockedProfileRequiresRelease, plus desktop and phone provider-wait specs and authenticated permission scenarios in 07.

## E2E tests

Run the desktop and phone pairs in the linked orders. Use auth for desktop organization, login and usage scope tests. Run scoped commands in each order. Capture retry, lock, restored and disabled states. Match actual data to server state after reload. The highest risk is duplicate or misattributed retained charges after restart. Compare known native and plugin observations with published totals and inspect scope erasure.

## Work orders

- [ ] [Promote Inbox](task-01-inbox.md)
- [ ] [Fold Integrated Control into Coordinator](task-02-navigation.md)
- [ ] [Separate permanent installation controls](task-03-controls.md)
- [ ] [Verify the Costs rollout against installation policy](task-04-retention.md)

- [ ] [Fold keyword context into routing](task-05-keywords.md)
- [ ] [Withdraw Claude concurrent input experiments](task-06-claude.md)

- [ ] [Account hold recovery](task-07-account-holds.md)

## Verification results

Implementation is present for orders 01, 02, 03, 05, 06, and 07, with focused Go, web, contract, typecheck/lint/i18n, and documentation checks passing in local runs. Those orders remain `in_progress` with open checklists because their version 1 scenario receipts, desktop and phone browser captures, visual reviews, and disposable production-profile pilots have not been run or retained. No browser receipt is claimed here. On 2026-12-31 the user explicitly directed the runtime `features.usageHistory` default on in production, development, and E2E ahead of the [workflow usage consistency order 04](../workflow-usage-consistency/task-04-defaults.md) installed-release gate; profiles, specs, public docs, and focused SQLite/PostgreSQL startup tests now reflect that early flip. Order 04 remains pending its installed-plugin evidence and policy gate, and no installed or browser receipt is claimed. From root prepare once before package checks.

```bash
(cd apps && pnpm install --frozen-lockfile)
make -C apps/backend build-agentctl-linux build-mock-agent-linux
```

On stable inputs run the combined contract checks once. Leave broad Go lint and full test suites to CI. CI cannot establish installed plugin compatibility.

```bash
(cd apps/backend && go test ./internal/runtimeflags ./internal/common/config ./internal/profiles)
(cd apps && pnpm --filter @kandev/web test -- lib/state/slices/features/features-contract.test.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Risks

An upgrade may silently enable a disabled capability. Compare persisted false and locked values before and after restart. Never treat missing plugin evidence as zero usage or a passing rollout.
