---
id: "13-npm-package-binary"
title: "Start the package binary for Registry npm entries"
status: done
wave: 10
depends_on:
  - 02-integrate-public-mcp-registry
plan: "plan.md"
requirements:
  - REQ-AGENTS-WORKSPACE-MCP-CONFIGURATION-002
acceptance_criteria:
  - AC-AGENTS-WORKSPACE-MCP-CONFIGURATION-002.9
system_design:
  - ../../specs/agents/system-design/workspace-mcp-resolution-delivery.md
---

# Task 13: Start the package binary for Registry npm entries

## Summary

Registry `runtimeHint` names the runtime that launches a package, not its
binary. Let npx select the package binary unless an executable is set or
runtime arguments add packages.

## In scope

- Stop mapping `runtimeHint` to the package executable on install, and treat
  `npx` as unset when an older Registry install stored it as the executable.
  Preserve explicit executables and the `options.runtime_hint` fallback for
  definitions from other sources.
- Without an executable or runtime arguments that add packages, run
  `npx --yes <package>@<version>`, so npm starts the package's only binary or
  the one named after the unscoped package name.
- Runtime arguments add packages when their option name, without leading
  dashes and any `=value`, is `p` or `package`. Skip option values that look
  like flags. End package detection at `--`. When runtime options add a
  package, also pass `--package <package>@<version>` and run the unscoped
  package name. In this case npx needs the binary name.

## Acceptance

1. An npm entry with `runtimeHint: "npx"` and no runtime arguments that add
   packages materializes as
   `npx --yes [--registry <registry>] [runtime arguments] <package>@<version> [package arguments]`.
2. Runtime arguments `--package x`, `--package=x`, `-p x`, `-p=x` and `--p=x`
   keep `--package <package>@<version>` and the unscoped package name.
   `-prefer-offline` leaves binary selection to npx. A package-like cache
   path or a token after `--` also leaves binary selection to npx.
3. A Registry definition with `npx` stored as its executable uses package
   binary inference. A custom definition with an explicit executable keeps
   that executable, including `npx`. If a custom definition has no executable
   and has a string `options.runtime_hint`, it uses that value.

## Verification

```bash
(cd apps/backend && go test -trimpath ./internal/agent/mcpconfig/... -count=1 -race)
```

Result: passed.

## Files likely touched

- `apps/backend/internal/agent/mcpconfig/materialize.go`
- `apps/backend/internal/agent/mcpconfig/materialize_test.go`
- `apps/backend/internal/agent/mcpconfig/resolve_effective.go`
- `apps/backend/internal/agent/mcpconfig/registry/marketplace.go`
- `apps/backend/internal/agent/mcpconfig/registry/marketplace_test.go`
