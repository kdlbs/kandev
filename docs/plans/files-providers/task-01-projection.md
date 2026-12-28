---
id: "01-projection"
specification_version: 1
title: "Expose a scoped Files projection"
status: paused
pause_reason: "Files provider implementation is paused until it is authorized again."
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLUGINS-FILES-001
  - REQ-PLUGINS-FILES-004
acceptance_criteria:
  - AC-PLUGINS-FILES-001.1
  - AC-PLUGINS-FILES-001.2
  - AC-PLUGINS-FILES-004.1
system_design:
  - ../../specs/plugins/system-design/files-providers.md
---

# Task 01 — Expose a scoped Files projection

## Summary

Define the complete optional v1 types including intents and status. Exercise reads behind native without publishing a provider.

## In scope

Adapt the cache and server metadata to scoped resources. Check the SDK change declaration, host floor and old consumer with R05. Install frozen dependencies once per fresh checkout.

## Out of scope

Publishing registrations, writes and visual changes.

## Acceptance

  - Remaining reader consumes 201 ordered IDs exactly once despite UI updates.
  - No obsolete rows or loading updates survive. Fresh authorized snapshot replaces gaps.
  - Optional addition is classified and legacy usage still compiles.


## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/packages/plugin-sdk/src/index.ts",
    "apps/web/lib/plugins/sdk-contract.test.ts",
    "apps/web/lib/ws/workspace-files.ts",
    "apps/backend/internal/agent/handlers/workspace_file_handlers.go",
    "apps/backend/internal/agent/handlers/files_projection_test.go",
    "apps/web/components/task/files-controller.ts",
    "apps/web/components/task/files-controller.test.ts",
    "apps/web/components/task/file-browser-tree-reader.ts",
    "apps/web/components/task/file-browser-data.ts",
    "apps/web/components/task/file-browser-search.ts",
    "apps/web/components/task/file-browser-tree-cache.ts"
  ],
  "scenarios": [
    {
      "id": "pages",
      "ac": [
        "AC-PLUGINS-FILES-001.1"
      ],
      "owner": "01-projection",
      "setup": "Two readers, two roots and 201 static siblings in natural order",
      "action": "Cancel one shared reader. Publish each page, toggle loading, scroll and move focus and selection between pages and during delayed reads. Close search and continue children using each returned cursor.",
      "expected": "Remaining reader sees 100, 100 and 1 rows then end, all 201 IDs exactly once in order, without stale search hits, conflict or restart.",
      "check": "files-controller.test.ts asserts offsets 0, 100, 200, one resultRevision across advancing projection revisions, no first-page refetch and one transport call per shared read.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "freshness",
      "ac": [
        "AC-PLUGINS-FILES-001.2"
      ],
      "owner": "01-projection",
      "setup": "Delay A replies across scope A to B to A",
      "action": "Between pages insert, remove, recreate, rename, move and reorder in separate runs. Change query A to B to A. Delay old replies. Inject duplicate, gap, overflow, reconnect and revocation.",
      "expected": "Stale continuation conflicts without rows. Only the affected active result restarts from zero. Gaps replace the full authorized snapshot. No stale loading update survives.",
      "check": "TestFilesProjection and files-controller.test.ts compare IDs and both revisions. Assert no mixed pages, unrelated continuation succeeds, late replies cannot reset new results, repeated conflict offers Retry and retired or denied intents never restart.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "contract",
      "ac": [
        "AC-PLUGINS-FILES-004.1"
      ],
      "owner": "01-projection",
      "setup": "Pinned tagged SDK and old registration shape",
      "action": "Compare candidate, typecheck legacy and new consumers",
      "expected": "Optional addition is classified and legacy usage still compiles.",
      "check": "Inspect R05 JSON, declaration, host minimum and packed consumer diagnostics.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    }
  ]
}
```

## Verification

An obsolete page can expose another root. Delay replies until after reauthorization and inspect every publication. Reconcile the provisional R05 command and tag with accepted release evidence before running.

```bash
set -e
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/task/files-controller.test.ts lib/plugins/sdk-contract.test.ts)
(cd apps/backend && go test -trimpath ./internal/agent/handlers -run TestFilesProjection)
node scripts/pluginsdk/check-contract.mjs --base pluginsdk/v0.10.0 --commit a7cdfb9b4da941f5ae7008bbde3943a733da85f0
node --test scripts/pluginsdk/pack-candidate.test.mjs
node scripts/pluginsdk/consumer-smoke.mjs --mode local
```

Retain commands, exact input revisions, assertions and observed outcomes
with hashes under the private run directory. Reconcile inputs with actual
files before evidence capture. This checkpoint covers a nonvisual contract.

## Files likely touched

  - `apps/packages/plugin-sdk/src/index.ts`
  - `apps/web/lib/plugins/sdk-contract.test.ts`
  - `apps/web/lib/ws/workspace-files.ts`
  - `apps/backend/internal/agent/handlers/workspace_file_handlers.go`
  - `apps/backend/internal/agent/handlers/files_projection_test.go`
  - `apps/web/components/task/files-controller.ts`
  - `apps/web/components/task/files-controller.test.ts`
  - `apps/web/components/task/file-browser-tree-reader.ts`
  - `apps/web/components/task/file-browser-data.ts`
  - `apps/web/components/task/file-browser-search.ts`
  - `apps/web/components/task/file-browser-tree-cache.ts`

## Dependencies

None within this package. Apply the [entry gates](plan.md#decisions).

## Risks

An obsolete page can expose another root.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/plugins/requirements/files-providers.md),
[design](../../specs/plugins/system-design/files-providers.md) and scenario inputs above.

## Resume

```json
{
  "progress": "The design was reviewed. No implementation has been published.",
  "files": "None changed on main.",
  "evidence": "None recorded for this order.",
  "remaining": "All scenarios in this order.",
  "next": "Get new authorization, then confirm the base and the prerequisites listed in the plan."
}
```

## Results

Pending.
