---
id: "03-compiler"
specification_version: 1
title: "Recipe checker"
status: done
wave: 2
depends_on: ["01-status"]
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLUGINS-CHAT-002
acceptance_criteria:
  - AC-PLUGINS-CHAT-002.1
system_design:
  - ../../specs/plugins/system-design/chat-plugins.md
---

# Task 03 · Recipe checker

## Summary

Add a bounded Check service. Fetch the pinned compiler on first use, verify and install it, and generate declarations from the starter contract. Release packaging does not change.

## In scope

Compile valid TSX, then wrong props, broken syntax, missing frame, raw colour, forbidden import, timeout, offline first use, corrupt download and unsupported platform.

## Out of scope

Draft persistence and activation.

## Acceptance

Only valid input emits one module, failures identify stage and location where applicable and leave no output.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/plugins/tscompiler/manager.go","apps/backend/internal/plugins/tscompiler/run.go","apps/backend/internal/plugins/check.go","apps/backend/internal/plugins/check_test.go","apps/backend/internal/plugins/recipes/status.tsx"],"scenarios":[{"id":"compiler","ac":["AC-PLUGINS-CHAT-002.1"],"owner":"03-compiler","setup":"Serve a fake compiler archive from a local fixture server, then run the pinned compiler once by opt-in","action":"Compile valid TSX, then wrong props, broken syntax, missing frame, raw colour, forbidden import, timeout, offline first use, corrupt download and unsupported platform","expected":"Only valid input emits one module, failures identify stage and location where applicable and leave no output","check":"Inspect TestRecipeCheck and tscompiler diagnostics","surfaces":[],"risk":"high","cadence":"early"}]}
```

## Verification

AC-PLUGINS-CHAT-002.1 · Tests use a local fixture server and a fake compiler and never need the network.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/plugins/tscompiler)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/plugins -run 'TestRecipeCheck')
(cd apps/backend && KANDEV_TSC_REAL=1 go test -trimpath -run TestRealCompiler -v ./internal/plugins/tscompiler)
```

## Files likely touched

- `apps/backend/internal/plugins/tscompiler/`
- `apps/backend/internal/plugins/check.go`
- `apps/backend/internal/plugins/recipes/`

## Dependencies

01-status.

## Risks

A registry outage blocks the first Check on a new install.

## Parallelism

sequential

## Inputs

[Design](../../specs/plugins/system-design/chat-plugins.md) · REQ-PLUGINS-CHAT-002. See scenario inputs for the verification boundary.

## Results

Done. `tscompiler.Manager` fetches, verifies and installs the pinned native TypeScript 7.1.2 package, then compiles in a private directory with a clean environment, limits and timeout. `RecipeChecker` enforces the status recipe, source and structure rules, localized state labels, reserved names and stable diagnostics, and emits the host wrapper with a shared resource and route. Covered by the fixture-server compiler tests, `TestRecipeCheck*`, the opt-in real compiler test and the committed module fixture test.
