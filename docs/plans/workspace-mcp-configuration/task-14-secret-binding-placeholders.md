---
id: "14-secret-binding-placeholders"
title: "Expand secret binding placeholders in MCP configuration values"
status: done
wave: 11
depends_on:
  - 04-resolve-effective-runtime-mcps
plan: "plan.md"
requirements:
  - REQ-AGENTS-WORKSPACE-MCP-CONFIGURATION-004
acceptance_criteria:
  - AC-AGENTS-WORKSPACE-MCP-CONFIGURATION-004.9
system_design:
  - ../../specs/agents/system-design/workspace-mcp-resolution-delivery.md
---

# Task 14: Expand secret binding placeholders in MCP configuration values

## Summary

A non-secret remote header or stdio environment value can embed a bound secret
input as `${INPUT_NAME}`, such as `Authorization: Bearer ${ACCESS_TOKEN}`.
Resolution expands each placeholder in a single pass from the resolved secret
bindings, and referenced bindings are no longer injected as separate headers
or environment variables.

## In scope

- `resolveSecretBindings` in `apps/backend/internal/agent/mcpconfig/resolve_effective.go` expands `${INPUT_NAME}` placeholders in header and environment values in a single pass via `applySecretBindingValues`/`expandSecretPlaceholders`.
- Bound inputs referenced by a placeholder do not get a standalone header or environment variable entry.
- Unreferenced bindings remain delivered directly under their input name, and unknown placeholders remain unchanged.

## Verification

```bash
(cd apps/backend && go test ./internal/agent/mcpconfig/... -count=1)
node -e '<validateCoverage check over the changed files>'
node scripts/validate-public-docs.mjs
git diff --check
```

Result: `go test` passed (`mcpconfig` and `mcpconfig/registry` both `ok`);
`validateCoverage` returned `ok: true`, `status: "covered"`, `errors: []`;
public doc validation reported `Validated 62 published docs pages.`;
`git diff --check` produced no output.
