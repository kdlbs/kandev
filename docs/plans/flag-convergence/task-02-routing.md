---
id: 02-routing
title: Tier support under dynamic routing
status: done
wave: 2
depends_on: [01-coordinator]
plan: plan.md
requirements:
  - REQ-PLATFORM-CONVERGENCE-002
acceptance_criteria:
  - AC-PLATFORM-CONVERGENCE-002.1
system_design:
  - ../../specs/platform/system-design/flag-convergence.md
---

# Tier support under dynamic routing

## Summary and scope

Remove the tiers switch. Update ordered-profile-tiers specs and editor coverage. Preserve inactive policy data and document the upgrade. Avoid changing unrelated failure policies.

Likely files under apps/backend and apps/web include internal/agent/runtime/dynamic/ordered_tiers.go, internal/backendapp/{main,services}.go, components/settings/dynamic-agent-candidate-list.tsx, e2e/tests/settings/ordered-dynamic-tier-editor-helpers.ts.
Retire the exact key and environment name across profiles.yaml, config, registry, typed web defaults, tests and docs. Keep override rows inert.

## Acceptance and risks

- AC-PLATFORM-CONVERGENCE-002.1 Upgrade flat, active and dormant profiles, restart twice and compare saved JSON and actual candidate choices. Activate a dormant policy explicitly, verify round-robin, paced ordering and no revisits after failure.
- AC-PLATFORM-CONVERGENCE-002.1 Disable routing and verify no tier edit, selection or refresh occurs. Inspect the editor on desktop and phone with long names.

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

See the [combined preview](plan.md#ascii-ui-preview). In the existing profile editor, show [Activate saved tiers] only for dormant policies.

## Verification

Run from the root after frozen install. Extend the named suites before changing behavior. Build the web and host fixtures with the managed runner before raw checks on a fresh checkout.

```sh
make -C apps/backend build-agentctl-linux build-mock-agent-linux
(cd apps/backend && go test -trimpath ./internal/agent/runtime/dynamic ./internal/runtimeflags)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/settings/coordinator-level.spec.ts tests/settings/candidate-flags.spec.ts)
(cd apps/web && pnpm e2e:raw --project=mobile-chrome tests/settings/mobile-coordinator-level.spec.ts)
(cd apps/web && pnpm e2e:raw --project=chromium tests/settings/dynamic-agent-profile-card.spec.ts)
(cd apps/web && pnpm e2e:raw --project=mobile-chrome tests/settings/mobile-ordered-dynamic-tier-editor.spec.ts)
```

## Results

- Revision `1d1def0c9404` with the convergence and review-remediation changes, including CI review fixes for YAML migration recovery.
- `go test -count=1 ./internal/agent/runtime/dynamic ./internal/runtimeflags ./internal/agent/settings/controller ./internal/agent/settings/store ./internal/agent/runtime` passed.
- Added migration tests classify pre-existing tier metadata as active/dormant/unknown/legacy from the last effective retired setting, preserve selection JSON and unknown metadata byte-for-byte, keep settled decisions across repeat migration, and preserve an intentionally omitted activation on update. Startup migration now recovers the retired `features.dynamic_profile_tiers` value from the selected YAML configuration file as one-time input after environment and saved-override precedence; config-loading and precedence tests pass.
- Added controller tests prove dormant selection edits and joined-member changes are rejected until explicit `activate_tiers`, unrelated edits preserve saved metadata and dormant state, activation persists on reload, and legacy profiles can add tiers and become active.
- Added resolver tests prove active tiers use the ordered no-revisit chain, dormant and unknown profiles keep legacy flat traversal, profiles without metadata keep legacy traversal, and disabled routing rejects active tier execution. Usage lookup and background refresher are gated on `features.dynamicAgentRouting`.
- Removed `features.dynamicProfileTiers` from config, profiles, registry, backend wiring, frontend defaults/types and editor gating; exact key and environment moved to the retired identity set. Vitest dynamic tier/normalize/editor tests passed; typecheck and lint passed.
- Desktop `tests/settings/dynamic-agent-profile-card.spec.ts` passed 3 scenarios and phone `tests/settings/mobile-ordered-dynamic-tier-editor.spec.ts` passed 1, including restored dormant/unknown upgrade, dormant protection rejection (400 with unchanged saved row), explicit activation, and restart readback.
- Review remediation clarified the unknown-tier action as "Review and activate saved tiers" in every locale (regenerated zh-tw/zh-hk through the hant converter), removed fixed minimum heights from activation buttons, cleared staged activation once a save response is accepted during a concurrent name edit, and added resolver coverage that flat and dormant waiting routes retry after an account hold is released.
