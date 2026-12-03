---
id: 01-ordered-tiers
title: Native ordered tier editor and durable selection
status: done
wave: 1
depends_on: []
plan: plan.md
requirements:
  - REQ-AGENTS-ORDERED-TIERS-001
acceptance_criteria:
  - AC-AGENTS-ORDERED-TIERS-001.1
  - AC-AGENTS-ORDERED-TIERS-001.2
  - AC-AGENTS-ORDERED-TIERS-001.3
  - AC-AGENTS-ORDERED-TIERS-001.4
system_design:
  - ../../specs/agents/system-design/ordered-profile-tiers.md
---

# Task 01: Ordered tier slice

## Summary

Add the native `dynamicProfileTiers` flag, the `RulesJSON` selection codec with
partial-update preservation, the ordered engine chain, and the editor's
adjacent join/move/delete and tier head controls.

## In scope

- Restart-required flag, off in every profile; flat behavior when off.
- Tier derivation from `join_previous` and head `tier.mode`/`tier.on_failure`;
  save-time rejection of unsupported values.
- Durable `selection_chain` in route policy state, ended only by verified
  current output/effects; manual Retry of a waiting route starts a fresh chain.

## ASCII UI preview

UI-01 from [the plan](plan.md#ascii-ui-preview).

## Acceptance

- The editor joins adjacent candidates and saves mode and failure direction on
  desktop and phone. Reload restores the grouping and policy. A matching
  WebSocket update and PATCH response settle the save in either delivery order.
- Flat saves preserve a saved group while tiers are off and reject edits that
  split it.
- Automatic fallback waits if the last selected candidate cannot locate the
  tier. Manual Retry starts a fresh traversal.

## Verification

```bash
(cd apps/backend && go test -trimpath -race -p 2 -tags fts5 ./internal/runtimeflags ./internal/profiles ./internal/common/config ./internal/agent/runtime/dynamic ./internal/agent/runtime ./internal/agent/settings/controller -run 'Tier|Usage|Pace|Dynamic|Route|Ordinal|Native|Profile|Feature|Cancellation|Unclassified')
(cd apps && pnpm --filter @kandev/web exec vitest run components/settings/ordered-dynamic-tiers.test.ts components/settings/dynamic-tier-selection-controls.test.tsx components/settings/dynamic-agent-profile-editor-save-concurrency.test.tsx components/settings/agent-profile-reconciliation.test.ts lib/state/slices/features/features-contract.test.ts)
(cd apps && pnpm --filter @kandev/web run typecheck)
(cd apps/web && pnpm e2e:run --host tests/settings/dynamic-agent-profile-card.spec.ts -- --retries=0)
(cd apps/web && pnpm e2e:run --host --no-build --project mobile-chrome tests/settings/mobile-ordered-dynamic-tier-editor.spec.ts -- --retries=0)
```

## Results

- The targeted Go race tests passed for runtime flags, runtime profiles, config,
  agent routing and settings. The traversal regression also passed with an
  earlier tried candidate still present in the profile.
- The five focused Vitest files passed all 47 cases. Typecheck passed.
- Chromium passed all three settings-card tests with retries disabled. The
  save/reload case also verified that a rejected flat edit preserves the stored
  profile revision and tier data.
- The mobile-chrome editor spec passed with retries disabled. It used the
  touch join control, saved the policy and verified it after reload.
