---
id: "06-subscription-usage"
title: "Resolve quota credentials on the backend"
status: completed
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-COSTS-SUBSCRIPTION-USAGE-001
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-004
acceptance_criteria:
  - AC-COSTS-SUBSCRIPTION-USAGE-001.2
  - AC-COSTS-SUBSCRIPTION-USAGE-001.3
  - AC-COSTS-SUBSCRIPTION-USAGE-001.4
  - AC-COSTS-SUBSCRIPTION-USAGE-001.6
  - AC-COSTS-SUBSCRIPTION-USAGE-001.7
  - AC-COSTS-SUBSCRIPTION-USAGE-001.8
  - AC-COSTS-SUBSCRIPTION-USAGE-001.9
  - AC-COSTS-SUBSCRIPTION-USAGE-001.10
  - AC-COSTS-SUBSCRIPTION-USAGE-001.11
  - AC-COSTS-SUBSCRIPTION-USAGE-001.12
  - AC-COSTS-SUBSCRIPTION-USAGE-001.13
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-004.3
system_design:
  - ../../specs/executors/system-design/remote-agent-credentials.md
  - ../../specs/costs/system-design/subscription-usage.md
---

# Task 06. Resolve quota credentials on the backend

## Summary

Use an injected backend credential source for Claude and Codex quota reads
and subscription detection. A host compatibility adapter owns the current
file and refresh behavior. Keep the existing Office and pace contracts.

## In scope

- Have `backendapp.usageProviderAdapter` select the quota source from the
  authorized registered profile and the existing backend host account.
  Supply a narrow credential resolver to `ClaudeUsageClient` and
  `CodexUsageClient`. Return only the access value and needed plan or account
  metadata. Route `agents/billing.go` through the same host adapter for the
  read-only subscription check. Keep TeamClaude's explicit loopback gate.
- Move the existing `~/.claude/.credentials.json` and `~/.codex/auth.json`
  implementations into the backend credential adapter, including Claude's
  expiry-margin handling, Codex's single 401 retry, atomic writeback, and
  unknown-field preservation. The adapter is used only for the existing
  quota reads and their billing check. It uses the current host paths and
  fixed provider endpoints. The usage clients have no file or refresh-token
  access. If the host CLI has changed the account file since observation,
  require a current matching snapshot before writeback.
- Preserve `UsageService` and the provider-and-source cache identity. Preserve
  the five-minute TTL, provider-specific status handling, retry hints,
  negative caching, stale marking, and no-capacity behavior. Return safe
  errors without provider error bodies or credential material.
  Reflect the adapter boundary in the existing subscription usage design.

## Out of scope

- Consumer OAuth proxying or registration of those grants with the shared
  refresh coordinator. New Copilot quota discovery, cost ledger or pricing
  changes, new endpoint selectors, and Office rendering.

## Acceptance

1. The existing Office and tier pace entry points read the same quota
   windows and reported plan through the backend resolver. Provider usage
   clients use the injected credential even when a distinct sandbox
   credential fixture is present. No probe reaches that sandbox.
2. Temp-home fixtures preserve billing detection, Claude refresh near
   expiry, Codex 401 rotation and retry, and current host-file writeback.
   The resolver preserves a newer host CLI login. A quota reading, error,
   log, or cache key contains no access or refresh sentinel.
3. Keep the current registered and unregistered outcomes, 429 and stale
   behavior, and TeamClaude's explicit no-capacity response. TeamClaude
   quota sends no bearer token and invokes no credential resolver.

## Verification

Add `TestSubscriptionUsageUsesBackendCredentialResolver` in
`internal/backendapp`. Extend existing Claude and Codex refresh cases,
`TestProviderFetchUsageServiceStatusAndStale`, and the TeamClaude fixture
where needed. Reuse the adapter and tier snapshot tests across the same
production-facing usage interface. Use temporary host homes and local
HTTP fixtures.

```bash
(cd apps/backend && go test -trimpath -race ./internal/agent/usage ./internal/agent/credentials/hostusage ./internal/agent/agents ./internal/backendapp ./internal/office/agents -count=1)
```

## Files likely touched

- `apps/backend/internal/agent/credentials/hostusage/` (new)
- `apps/backend/internal/agent/usage/{client_claude,client_codex,fileutil}.go` and provider tests
- `apps/backend/internal/agent/agents/billing.go`
- `apps/backend/internal/backendapp/usage_adapter.go` and focused adapter tests
- `docs/specs/costs/system-design/subscription-usage.md` during implementation

## Dependencies

None.

## Risks

Changing the cache key source can trigger extra quota calls or hide a
valid usage reading. Moving the legacy adapter must retain the backend
home paths and access semantics. Exercise both stale usage and a live read
after a changed host login.

## Parallelism

`sequential`

## Inputs

- [Subscription usage requirements](../../specs/costs/requirements/subscription-usage.md)
- [Cache design](../../specs/costs/system-design/subscription-usage.md)
- [Subscription usage backoff work](../subscription-usage-backoff/plan.md)
- `backendapp/{proxy_usage,tier_usage_snapshot}.go` and
  `agent/usage/provider_backoff_internal_test.go`.

## Results

Added the `hostusage` credential adapter and injected it into Claude and Codex usage clients and billing reads. Existing cache, stale, retry, and TeamClaude behavior is preserved; added backend resolver coverage and full -race package verification.
