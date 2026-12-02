---
created: 2026-12-02
status: in-progress
requirements:
  - REQ-COSTS-PROVIDER-USAGE-LIMITS-001
  - REQ-COSTS-PROVIDER-USAGE-LIMITS-002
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
existing quota routing error, and the profile usage read API.

Excluded from the first two work orders: configured per-provider limits,
learned allowances, dynamic routing candidate admission and the settings screen.

## Technical approach

Reuse `agent/usage` clients and cache, the agentctl configure and utility prompt
requests, and `routingerr.CodeQuotaLimited` so dynamic routing fallback and the
failure circuit handle a measured limit without a new path. Unknown usage always
admits.

## Work orders

- [x] [Task 01: Observe usage from the running execution](task-01-execution-usage-observation.md)
- [x] [Task 02: Limit computation library and provider counters](task-02-limit-library.md)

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
