---
id: task-provider-usage-01
title: Add Host Provider Usage Reporting
status: in_progress
wave: 1
depends_on: []
plan: docs/plans/provider-usage-phase-one/plan.md
requirements: [REQ-PLUGINS-PROVIDER-USAGE-001]
acceptance_criteria:
  - AC-PLUGINS-PROVIDER-USAGE-001.1
  - AC-PLUGINS-PROVIDER-USAGE-001.2
system_design: docs/specs/plugins/system-design/provider-usage.md
---

# Add Host Provider Usage Reporting

Add manifest validation, the typed SDK/Host method, and an in-memory snapshot store with lifecycle removal. Own changes in pluginsdk/proto, pluginsdk/host.go, apps/backend/internal/plugins, and the runtime flag's existing config and profile wiring. Leave routing behavior to task 02.

- Accept a declared provider's complete report and reject undeclared or inactive instances atomically.
- Replace entries and apply expiry and lifecycle invalidation, including concurrent disable.
- Publish additive SDK and manifest documentation, including behavior on disabled/unsupported hosts.

Verification from apps/backend: **go test -tags fts5 -trimpath ./internal/plugins/... ./internal/runtimeflags ./internal/profiles**. From pluginsdk: **go test -trimpath ./...**. Run the repository protobuf regeneration target and verify that the checked-in bindings match. Exercise a fixture client sending and replacing a report through the real Host connection.
