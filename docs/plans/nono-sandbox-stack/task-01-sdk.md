---
id: "01-sdk"
title: "Publish the optional sandbox provider wire contract for review"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-PLUGINS-SANDBOX-001
  - REQ-PLUGINS-SANDBOX-002
acceptance_criteria:
  - AC-PLUGINS-SANDBOX-001.2
  - AC-PLUGINS-SANDBOX-002.4
system_design:
  - ../../specs/plugins/system-design/sandbox-provider-v2.md
---

# SDK wire contract

## Scope

Carry the existing SDK interfaces, versioned schema, generated bindings, and
compatibility tests from the combined draft. Keep Go and npm release metadata in
sync. Host dispatch and production runtime support have separate checks.

## Verification

- Regenerate protobuf code and compare it with the original authored result.
- Run the standalone SDK tests under the race detector and run `go vet`.
- Check the release record and run local package and isolated-consumer tests.
- Run the normal commit checks.

## Results

The wire changes retain the combined draft's generated bindings. The isolated
consumer test controls package compatibility and does not publish an SDK.
