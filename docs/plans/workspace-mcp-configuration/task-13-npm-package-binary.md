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
  a stored executable of `npx` (written by earlier installs) as unset. Remove
  the unused `options.runtime_hint` fallback, which applied the same rule.
- Without an executable or runtime arguments that add packages, run
  `npx --yes <package>@<version>`, so npm starts the package's only binary or
  the one named after the unscoped package name.
- Runtime arguments add packages when their option name, without leading
  dashes and any `=value`, is `p` or `package`. Then keep
  `--package <package>@<version>` and run the unscoped package name, because
  npx does not infer a binary when packages are named.

## Acceptance

1. An npm entry with `runtimeHint: "npx"` and no runtime arguments that add
   packages materializes as
   `npx --yes [--registry <registry>] [runtime arguments] <package>@<version> [package arguments]`.
2. Runtime arguments `--package x`, `--package=x`, `-p x`, `-p=x` and `--p=x`
   keep `--package <package>@<version>` and the unscoped package name. Other
   options that start with `-p`, such as `-prefer-offline`, do not.
3. A definition stored with `npx` as its executable materializes as if it had
   no executable; any other explicit executable keeps `--package` and that
   executable.

## Verification

```bash
(cd apps/backend && go test -trimpath ./internal/agent/mcpconfig/... -count=1 -race)
```

Result: passed.

## Files likely touched

- `apps/backend/internal/agent/mcpconfig/materialize.go`
- `apps/backend/internal/agent/mcpconfig/materialize_test.go`
- `apps/backend/internal/agent/mcpconfig/registry/marketplace.go`
- `apps/backend/internal/agent/mcpconfig/registry/marketplace_test.go`
