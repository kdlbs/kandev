---
id: 03-pace
title: Pace ranking from subscription usage
status: done
wave: 3
depends_on: [01-ordered-tiers]
plan: plan.md
requirements:
  - REQ-AGENTS-ORDERED-TIERS-001
acceptance_criteria:
  - AC-AGENTS-ORDERED-TIERS-001.7
system_design:
  - ../../specs/agents/system-design/ordered-profile-tiers.md
---

# Task 03: Pace ranking from subscription usage

## Summary

Add the `pace` tier mode. Rank a tier by remaining allowance over the measured
burn until the proved reset, using readings from the existing subscription
usage cache. Selection never fetches; a background refresher reads only
candidates of pace tiers.

## In scope

- Pure ranking: available, then unknown, then exhausted; pace score inside the
  available group; stored order on ties and for unknown readings.
- `tierUsageSnapshot` lookup and one-minute refresher over
  `usageProviderAdapter`, wired only when the feature is enabled.
- A per-decision selection log line for pace tiers.

## Out of scope

Provider-reported usage for agents without a subscription usage client, account
grouping across profiles, and configured provider limits.

## Verification

```text
cd apps/backend && go test -p 2 -tags fts5 ./internal/agent/runtime/dynamic ./internal/agent/usage ./internal/backendapp -run 'Tier|Usage|Pace'
```

## Results

- Passed with `-race` and `-tags fts5` across `agent/runtime/dynamic`, `agent/usage`, and `backendapp`.
