---
id: "01-project-activity"
specification_version: 1
title: "Project stable activity rows"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-UI-COMPACT-ACTIVITY-001
system_design:
  - ../../specs/ui/system-design/compact-chat-activity.md
acceptance_criteria:
  - AC-UI-COMPACT-ACTIVITY-001.1
  - AC-UI-COMPACT-ACTIVITY-001.2
  - AC-UI-COMPACT-ACTIVITY-001.4
---

# Project stable activity rows

## Summary

Extract the grouping decision from use-processed-messages.ts into hooks/chat-activity.ts. Prove compact mode without changing the shipped default.

## In scope

Pure grouping, stable member lookup, call count and action descriptors using existing types. Reuse shared predicates. Keep translation at render time. Compare legacy output against current fixtures.

## Out of scope

Enabling the native option, DOM, scroll and provider changes.

## Acceptance

- Projection table proves membership and identity for the design matrix including missing turn IDs, late background evidence, interruption and replay.
- Existing coordinator and standalone behavior stays available with the old default.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/hooks/chat-activity.ts",
    "apps/web/hooks/chat-activity.test.ts",
    "apps/web/components/task/chat/types.ts",
    "apps/web/lib/types/http.ts",
    "apps/web/hooks/use-processed-messages.ts",
    "apps/web/hooks/use-processed-messages.test.ts"
  ],
  "scenarios": [
    {
      "id": "projection",
      "ac": [
        "AC-UI-COMPACT-ACTIVITY-001.1",
        "AC-UI-COMPACT-ACTIVITY-001.2",
        "AC-UI-COMPACT-ACTIVITY-001.4"
      ],
      "owner": "01-project-activity",
      "setup": "Mixed turns, lone and interleaved Thinking, tool updates, two identical backgrounds and nested agents",
      "action": "Append one then many, replay, prepend, reverse results and remove async markers",
      "expected": "Stable ordered membership, real call counts, no duplicate children or invented success",
      "check": "Vitest projection table checks IDs, labels, status and legacy mode",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    }
  ]
}
```

## Verification

Run the projection table before wiring the renderer. The most serious failure is an out-of-order result overwriting a sibling with the same title. Assert membership, parent and terminal state by ID after each update. Retain the Vitest report and changed-file lint output. This order has no rendered change.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run hooks/chat-activity.test.ts hooks/use-processed-messages.test.ts)
(cd apps/web && pnpm exec oxlint -c oxlint.config.mjs --deny-warnings hooks/chat-activity.ts hooks/chat-activity.test.ts components/task/chat/types.ts lib/types/http.ts hooks/use-processed-messages.ts hooks/use-processed-messages.test.ts)
git diff --check
```

## Files likely touched

- `apps/web/hooks/chat-activity.ts`
- `apps/web/hooks/chat-activity.test.ts`
- `apps/web/components/task/chat/types.ts`
- `apps/web/lib/types/http.ts`
- `apps/web/hooks/use-processed-messages.ts`
- `apps/web/hooks/use-processed-messages.test.ts`

## Dependencies

None.

## Risks

A grouping change can accidentally swallow a special renderer or count Thinking as a call.

## Parallelism

`sequential`

## Inputs

[Requirements](../../specs/ui/requirements/compact-chat-activity.md) and [design](../../specs/ui/system-design/compact-chat-activity.md). Use the scenario input list for source and fixture dependencies.

## Results

```json
[
  {
    "id": "projection",
    "attempt": 1,
    "revision": "2d1665f57b314f7d823fa61dd72cca0fa5683833 + working tree",
    "digest": "803261a7a13345f9ede90d66437f0622aa1ffb138ecdfbc05dd56c947ccddbf9",
    "observed": "Single-call grouping failed before the change. After correcting a syntax error and extracting the memoized rows hook, both suites passed 48 tests. Frozen install, scoped oxlint and diff check passed. Identity, status and legacy mode verified.",
    "evidence": [
      ".kandev/proof/green1c",
      ".kandev/proof/red1"
    ],
    "sha256": {
      ".kandev/proof/green1c": "97bba852c39fda8490a3e72c96b7a0e0a62567b62dbf1d84ba7518d45c75f9e4",
      ".kandev/proof/red1": "e552bd2a7d59c5414ef31dd0d3f03e2571b0d7323b89746243c9794d4954da54"
    },
    "verdict": "pass"
  },
  {
    "id": "projection",
    "attempt": 2,
    "resolution": "Corrected the typed fixture and kept monitor and subagent control renderers separate. Reran both suites and lint.",
    "revision": "2d1665f57b314f7d823fa61dd72cca0fa5683833 + working tree",
    "digest": "3023c497a4b7b4c18dd203acbf60d8b2451cbf6d92aabbbf6052e5b81112e695",
    "observed": "Single-call grouping failed before the change. After correcting a syntax error and extracting the memoized rows hook, both suites passed 48 tests. Frozen install, scoped oxlint and diff check passed. Identity, status and legacy mode verified.",
    "evidence": [
      ".kandev/proof/green1d",
      ".kandev/proof/red1"
    ],
    "sha256": {
      ".kandev/proof/green1d": "1af81172da1ba0e5eea85a877c961a23dfb11194675e486266c3cfffbef32668",
      ".kandev/proof/red1": "e552bd2a7d59c5414ef31dd0d3f03e2571b0d7323b89746243c9794d4954da54"
    },
    "verdict": "pass"
  },
  {
    "id": "projection",
    "attempt": 3,
    "resolution": "Kept subagent control calls grouped according to the existing transcript contract. Rechecked projection and lint.",
    "revision": "2d1665f57b314f7d823fa61dd72cca0fa5683833 + working tree",
    "digest": "5844ea355f170a2ebf0ed1bd3d0ffd1a293a9fb632bfc03f94c9ac39a6e2987c",
    "observed": "Single-call grouping failed before the change. After correcting a syntax error and extracting the memoized rows hook, both suites passed 48 tests. Frozen install, scoped oxlint and diff check passed. Identity, status and legacy mode verified.",
    "evidence": [
      ".kandev/proof/green1e",
      ".kandev/proof/red1"
    ],
    "sha256": {
      ".kandev/proof/green1e": "16be2504130dc0b9766bb64f20a4725c1b5c62f90a7cce0ee3a2ba88f5b1566c",
      ".kandev/proof/red1": "e552bd2a7d59c5414ef31dd0d3f03e2571b0d7323b89746243c9794d4954da54"
    },
    "verdict": "pass"
  },
  {
    "id": "projection",
    "attempt": 4,
    "resolution": "Moved the subagent re-export below imports. Preserved the unknown-turn boundary by design. Rechecked projection and lint.",
    "revision": "9798282b5367ac46ee7bb590e5da10e6e2613502 + working tree",
    "digest": "12ea90a77a2a50e8b38d3f9e6a85326405fae03ae626f255ac6be969c1b45a95",
    "observed": "Single-call grouping failed before the change. After correcting a syntax error and extracting the memoized rows hook, both suites passed 48 tests. Frozen install, scoped oxlint and diff check passed. Identity, status and legacy mode verified.",
    "evidence": [
      ".kandev/fix/first-projection",
      ".kandev/proof/red1"
    ],
    "sha256": {
      ".kandev/fix/first-projection": "2e7f7b08e0cf78a0f4360ecc49b7251209278514ef88dda0a3a4c9653066c704",
      ".kandev/proof/red1": "e552bd2a7d59c5414ef31dd0d3f03e2571b0d7323b89746243c9794d4954da54"
    },
    "verdict": "pass"
  }
]
```
