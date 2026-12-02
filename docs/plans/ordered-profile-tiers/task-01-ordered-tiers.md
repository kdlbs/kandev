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

## Verification

```text
cd apps/backend && go test -p 2 -tags fts5 ./internal/runtimeflags ./internal/profiles
cd apps/backend && go test -p 2 -tags fts5 ./internal/agent/runtime/dynamic ./internal/agent/runtime ./internal/agent/settings/controller
pnpm --dir apps/web exec vitest run components/settings/ordered-dynamic-tiers.test.ts
```

## Results

- Passed with `-race` and `-tags fts5` across `runtimeflags`, `profiles`, `agent/runtime/dynamic`, `agent/runtime`, `agent/settings/controller`, and `ordered-dynamic-tiers.test.ts`.
