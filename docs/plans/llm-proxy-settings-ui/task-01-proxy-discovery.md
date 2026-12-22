---
id: "01-proxy-discovery"
title: "Discover server routes and adapter support"
status: completed
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003
acceptance_criteria:
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.2
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.5
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.7
system_design:
  - ../../specs/executors/system-design/remote-agent-credentials.md
---

# Task 01. Discover server routes and adapter support

## Summary

Make the normalized route and enabled adapter catalogs available to Settings
through one read-only response. Give both callers the same typed web API and
load/retry hook.

## In scope

- Implement the [catalog contract](plan.md#discover-the-current-server-contract)
  at `GET /api/v1/llm-proxy/catalog`. Register it beside the executor
  profile routes with the current API middleware. Use the broker's existing
  registry and the same agent lister used by Remote Credentials.
- Project stable, detached route metadata under the read lock. Use the
  existing parser limits, `ProxyAdapterSpecForID` and
  `ProxyAdapterSupportsRoute` to project enabled concrete adapters. Keep
  `qualified: false` explicit in JSON. Give the built-in OpenAI route and
  supported gateways one group where the existing adapter shares that slot.
  Return an empty array when a list has no entries and 503 when the broker
  is unavailable.
- Add a typed client in `lib/api/domains/llm-proxy-api.ts` with
  `fetchJson`, then a settings hook with no-store reads and localized
  callers' loading, missing-backend and retry states. Separate the React
  hook from the pure response DTO. Keep registry data free of client-side
  route and qualification defaults.

## Out of scope

- Handle and profile mutations, upstream registration UI, bootstrap shape
  changes, new flags, migrations, and launch/runtime changes.

## Acceptance

1. The endpoint lists registered routes, normalized kinds and enabled
   adapter support from the real broker and agent catalog. Gateway and built-in
   choices share the correct slot, and false qualification is visible.
2. The response exposes only the allowlisted fields. It is readable in
   authenticated Settings and in single-user mode under existing middleware.
   Existing API responses and validation keep their current contracts.
3. The web client uses this metadata directly and has a testable unavailable
   path. Callers can keep legacy actions available during discovery failures.

## Verification

Add `TestLLMProxyCatalogHTTP` around the production registration and handler
with a registry containing a test gateway. Assert the exact field allowlist,
normalized default kinds, support intersection, exclusive slot, disabled
adapter filtering, 503 fallback, and middleware behavior. For each returned
built-in adapter, require the `qualified` field and compare its value with
`agents.ProxyAdapterSpecForID(id).Qualified`.

Add `TestLLMProxyCatalogUnqualifiedAdapterMetadata` using a dedicated
unqualified `AgentProxyAdapterSpec` fixture and the same projection and JSON
encoding as the handler. Assert that the response field is present with value
`false`. This covers false serialization regardless of when
`qualify-proxy-agents` merges. Reuse
`TestLLMProxyRejectsDuplicateOpenAISlot` as evidence that the slot projection
matches launcher enforcement. Add a client test for success and failed GET.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/backendapp ./internal/agent/agents ./internal/agentctl/server/process -run 'Test(LLMProxyCatalogHTTP|LLMProxyCatalogUnqualifiedAdapterMetadata|AgentProxyAdapterDeclarations|LLMProxyRejectsDuplicateOpenAISlot)$')
pnpm --dir apps/web exec vitest run lib/api/domains/llm-proxy-api.test.ts
git diff --check
```

In a fresh checkout, install the locked pnpm workspace dependencies from
`apps/` before the first web command.

## Files likely touched

- `apps/backend/internal/agent/llmproxy/routes.go` and
  `apps/backend/internal/agent/remoteauth/proxy_bindings.go` for the
  safe projections.
- `apps/backend/internal/backendapp/helpers.go` and new
  `llm_proxy_catalog.go` and `llm_proxy_catalog_test.go` beside it.
- `apps/web/lib/api/domains/llm-proxy-api.ts` and its test,
  `apps/web/hooks/domains/settings/use-llm-proxy-catalog.ts`.

## Dependencies

None.

## Risks

Serializing the registry entry directly would expose upstream addresses and
private routing settings. Use an allowlist DTO. Flat route support alone
would offer combinations that agentctl rejects, so verify the grouping
against the existing slot rule.

## Parallelism

`sequential`

## Inputs

- [Binding scopes and server routes](../../specs/executors/system-design/remote-agent-credentials.md#auth-mode-binding-scope-and-migration).
- `main.go`, `llm_proxy_wiring.go`, `agent_proxy_adapter.go`,
  `executor_profile_proxy_bindings.go` and the existing profile route
  registration and client conventions.

## Results

Implemented `GET /api/v1/llm-proxy/catalog` with a detached, stable-order
registry projection, explicit adapter qualification, route-group slotting, and
the parser limits. Added the typed web client and the load/retry catalog hook.
Tests: `TestLLMProxyCatalogHTTP`, `TestLLMProxyCatalogUnqualifiedAdapterMetadata`,
`TestLLMProxyCatalogUnavailable`, `llm-proxy-api.test.ts`, and
`use-llm-proxy-catalog.test.ts`.
