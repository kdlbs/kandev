---
status: current
system: platform
requirements:
  - REQ-PLATFORM-GOMOD-001
  - REQ-PLATFORM-GOMOD-002
  - REQ-PLATFORM-GOMOD-003
---

# Backend Go module identity system design

## Purpose and boundaries

Platform owns one source identity across developer builds, CI and release
artifacts. [SDK distribution](../../plugins/system-design/sdk-distribution.md)
owns plugin publication and wire compatibility. Its original extraction left
the backend unchanged. This design governs the subsequent rename.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| REQ-PLATFORM-GOMOD-001 | [Source resolution](#source-resolution) |
| REQ-PLATFORM-GOMOD-002 | [Package consumers](#package-consumers) |
| REQ-PLATFORM-GOMOD-003 | [Plugin boundary](#plugin-boundary) |

## Source resolution

[Backend go.mod](../../../../apps/backend/go.mod) declares
`github.com/kdlbs/kandev/apps/backend`. All current self-imports share that
prefix, including test packages, generated source and embedded Go snippets
compiled against HEAD. Keep the SDK and ACP replacements intact. No workspace,
backend alias or fallback to a remote backend is required.

The [Makefile](../../../../apps/backend/Makefile) and
[release workflow](../../../../.github/workflows/release.yml) continue building
relative command paths. Inspect the main module in `go version -m` and package
ownership in `go list`. A missing local package blocks the build. Investigate
stale imports before any dependency update. Private account control and proxy
availability are irrelevant to the build contract.

## Package consumers

The [test workflow](../../../../.github/workflows/backend-tests.yml) routes
SQLite to the repository matrix, pins backendapp, ACP transport and coordinator
to index 2 and applies its existing checksum to other full package paths.
Compare inventories by relative path. Ordinary buckets may move. Preserve
Windows runner selectors, source-boundary assertions and lint baseline entries
by changing only the module component. Never regenerate exemptions to silence
new violations. The [license collector](../../../../apps/web/scripts/generate-licenses.ts)
matches the backend root or slash-delimited descendants. Keep sibling SDK
and third-party classification independent.

## Plugin boundary

Follow the [template](https://github.com/kdlbs/kandev-plugin-template/blob/main/Makefile).
Build the plugin in its own module. Resolve stage and output paths there, then
run `go run ./cmd/plugin-pack` in a subshell under a trusted, pinned checkout's
`apps/backend`. Reject missing tooling without downloading an alternate command.

The [SDK smoke check](../../../../scripts/pluginsdk/consumer-smoke.mjs) rejects
both backend module names by exact module field. A consumer of the published
SDK needs neither. For older source consumers, move SDK and protobuf imports
to the standalone SDK. For direct backend packages, update imports, require
and local replace together. Main-module replacements do not propagate, so
supply any needed sibling SDK or ACP overrides explicitly. Mixing old and new
Go types can break assignments. The rename grants no access to internal packages.

The [legacy probe](../../../../apps/backend/internal/plugins/runtime/sdk_binary_compatibility_test.go)
uses current imports for the host and the original embedded import inside the
archived v0.97.0 tree. Preserve that split and the existing gRPC handshake.
There is no persisted-data migration. On failure keep consumers pinned to a
compatible checkout and revert the entire identity change as one unit.

## Related decisions

- [Backend module path](../../../decisions/2026-12-14-backend-go-module.md)
