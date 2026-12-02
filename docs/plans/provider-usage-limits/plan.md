---
created: 2026-12-02
status: in-progress
requirements:
  - REQ-COSTS-PROVIDER-USAGE-LIMITS-001
  - REQ-COSTS-PROVIDER-USAGE-LIMITS-002
  - REQ-COSTS-PROVIDER-USAGE-LIMITS-003
  - REQ-COSTS-PROVIDER-USAGE-LIMITS-004
  - REQ-COSTS-PROVIDER-USAGE-LIMITS-005
system_design:
  - ../../specs/costs/system-design/provider-usage-limits.md
legacy_specs: []
---

# Implementation Plan: Provider usage limits

## Overview

An opt-in provider usage-limit engine. Subscription and free accounts hit their
limits and today only the failure circuit reacts, after a prompt has failed.
The engine lands as a stack of pull requests; each work order below is one of
them.

## Scope

In scope: the `features.providerUsageLimits` flag (default off), usage observed
from the running execution's own account, a measured-limit refusal mapped to the
existing quota routing error, the profile usage read API, the limit computation
library, the provider limits API with the operator provider block, and
allowance admission and learning in dynamic routing, and the provider limits
settings card.

Excluded: editing per-tier account limits in the web UI (the API covers it)
and binding routing usage to the execution account.

## Technical approach

Reuse `agent/usage` clients and cache, the agentctl configure and utility prompt
requests, and `routingerr.CodeQuotaLimited` so dynamic routing fallback and the
failure circuit handle a measured limit without a new path. Unknown usage always
admits.

## Work orders

- [x] [Task 01: Observe usage from the running execution](task-01-execution-usage-observation.md)
- [x] [Task 02: Limit computation library and provider counters](task-02-limit-library.md)
- [x] [Task 03: Provider limits API and operator block](task-03-provider-limits-api.md)
- [x] [Task 04: Allowance admission and learning](task-04-allowance-admission.md)
- [x] [Task 05: Provider limits settings card](task-05-provider-limits-card.md)

## Changed-path coverage

Task 01 owns `internal/agent/usage/execution_usage*.go`, `observations.go`,
`native_provider_selection.go`, `client_claude_identity.go`, the Claude, Codex
and TeamClaude window provenance, the agentctl configure, usage endpoint and
utility executor changes, the lifecycle and host utility policy wiring, the
settings usage endpoint, the Office usage adapter, the feature flag, and the
documents in this plan package.

Task 02 owns `internal/agent/usage/tier_limits.go`, `tier_scopes.go`,
`tier_groups.go`, `windows.go`, `limit_catalog.go`, `limit_catalog.json`,
`client_opencode_go.go`, `client_openrouter.go`, the window scope, model class
and free-model counter types, and the cache refresh.

Task 03 owns `internal/backendapp/provider_limits*.go`, `provider_tier_limits.go`,
`usage_bindings.go`, `usage_binding_proof.go`, the limits gate in
`usage_adapter.go`, `internal/agent/settings/controller/provider_limits.go`,
`handlers/provider_limit_handlers.go`, `internal/agent/runtime/dynamic/provider_limit.go`,
`dynamic_resource_limits.go`, `Candidate.SuspendedUntil`, the provider limit
tables in `internal/task/repository/sqlite/provider_limits.go`, and the
required-store catalog and upgrade manifest entries.

Task 04 owns `internal/backendapp/provider_tier_limit_*.go`,
`dynamic_tier_admission.go`, the admission parts of `provider_tier_limits.go`,
`internal/agent/runtime/dynamic/admission.go`, the scoped circuit hooks in
`engine.go`, `failure_circuit.go` and `keyword_context.go`, the allowance check
in `dynamic_resource_limits.go`, and the usage and observation queries in
`internal/task/repository/sqlite/provider_limit_*.go` and
`usage_limit_observations.go`.

Task 05 owns `apps/web/components/settings/provider-limits-card.tsx`,
`provider-account-summary.tsx`, `apps/web/hooks/domains/settings/use-provider-limits.ts`,
`apps/web/lib/api/domains/provider-limits-api.ts`,
`apps/web/lib/settings/provider-limits.ts`, the card on the agents and profile
pages, and the `agents` locale keys.
