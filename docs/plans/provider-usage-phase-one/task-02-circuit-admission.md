---
id: task-provider-usage-02
title: Apply Provider Usage in Circuit Admission
status: in_progress
wave: 2
depends_on: [task-provider-usage-01]
plan: docs/plans/provider-usage-phase-one/plan.md
requirements: [REQ-PLUGINS-PROVIDER-USAGE-002]
acceptance_criteria:
  - AC-PLUGINS-PROVIDER-USAGE-002.1
  - AC-PLUGINS-PROVIDER-USAGE-002.2
system_design: docs/specs/plugins/system-design/provider-usage.md
---

# Apply Provider Usage in Circuit Admission

Wire Host observations into the existing dynamic circuit, with explicit provenance from lifecycle credential selection. Own the affected orchestrator, dynamic circuit, and lifecycle boundary. Keep the plugin reporting API provider-neutral.

- A known default-account exhausted window blocks only its eligible model scope until the earlier deadline.
- Missing, unknown, expired, or inactive observations preserve dispatch, including fallbacks and existing refusal/backoff. Candidate order is stable.

Verification from apps/backend: **go test -tags fts5 -trimpath ./internal/agent/runtime/dynamic ./internal/agent/runtime/lifecycle ./internal/orchestrator -run 'ProviderUsage|Circuit|AuthFile'**. Test with the existing route fixtures and one disposable Host/plugin round trip that inspects circuit readback.
