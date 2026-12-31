---
id: "01-status"
specification_version: 1
title: "Typed live status"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLUGINS-CHAT-001
acceptance_criteria:
  - AC-PLUGINS-CHAT-001.1
system_design:
  - ../../specs/plugins/system-design/chat-plugins.md
---

# Task 01 · Typed live status

## Summary

Ship selectedAgent, openChat and the resource adapter on an existing native plugin fixture. Type the card subset in a separate recipe interface so legacy component props stay valid.

## In scope

Change session state, cancel one listener, switch workspace during a slow fetch, revoke and unload.

## Out of scope

Board lists and managed installation.

## Acceptance

Both bundles load, the survivor tracks running, waiting and idle, and empty, offline, retry and late replies never leak old state.

## Scenarios

```json
{"version":1,"inputs":["apps/packages/plugin-sdk/src/index.ts","apps/web/lib/plugins/types.ts","apps/web/lib/plugins/host-api.ts","apps/web/lib/plugins/host-data.ts","apps/web/lib/plugins/host-data.test.ts","apps/packages/plugin-sdk/test/status-consumer.node.mjs","apps/backend/internal/plugins/status.go","apps/backend/internal/plugins/status_test.go"],"scenarios":[{"id":"status","ac":["AC-PLUGINS-CHAT-001.1"],"owner":"01-status","setup":"Use an old bundle and a new SDK-only consumer with two subscribers","action":"Change session state, cancel one listener, switch workspace during a slow fetch, revoke and unload","expected":"Both bundles load, the survivor tracks running, waiting and idle, and empty, offline, retry and late replies never leak old state","check":"Compare host-data.test.ts \u201cselection\u201d snapshots and TestStatusScope denials, then typecheck the isolated recipe","surfaces":[],"risk":"high","cadence":"early"}]}
```

## Verification

AC-PLUGINS-CHAT-001.1 · Use an old bundle and a new SDK-only consumer with two subscribers. Compare host-data.test.ts “selection” snapshots and TestStatusScope denials, then typecheck the isolated recipe. Keep the focused test output as nonvisual evidence.

```bash
pnpm --dir apps install --frozen-lockfile
pnpm --dir apps/packages/plugin-sdk typecheck
pnpm --dir apps/packages/plugin-sdk exec node --test test/status-consumer.node.mjs
pnpm --dir apps/web test lib/plugins/host-data.test.ts
(cd apps/backend && go test -trimpath -tags fts5 ./internal/plugins -run 'TestStatusScope')
```

## Files likely touched

- `apps/packages/plugin-sdk/src/index.ts`
- `apps/web/lib/plugins/types.ts`
- `apps/web/lib/plugins/host-api.ts`
- `apps/web/lib/plugins/host-data.ts`
- `apps/web/lib/plugins/host-data.test.ts`
- `apps/packages/plugin-sdk/test/status-consumer.node.mjs`
- `apps/backend/internal/plugins/status.go`
- `apps/backend/internal/plugins/status_test.go`

## Dependencies

None.

## Risks

An aborted subscriber could strand its sibling.

## Parallelism

sequential

## Inputs

[Design](../../specs/plugins/system-design/chat-plugins.md) · REQ-PLUGINS-CHAT-001. See scenario inputs for the verification boundary.

## Results

Done. `host.dataV1` exposes `selectedAgent` and `openChat` through the SDK `PluginDataV1` types and the shared `DataResource` adapter. Selection uses only the viewer's explicit active or remembered ordinary chat; snapshots clear on switch, disconnect and unload, and late replies are ignored. `RecipeStatusFrame` renders loading, empty, error and live states, passes localized agent state labels and announces updates politely. Covered by `host-data.test.ts`, `TestStatusScope*`, `recipe-status-frame.test.tsx`, `recipe-status-module.test.tsx` and the SDK consumer typecheck.
