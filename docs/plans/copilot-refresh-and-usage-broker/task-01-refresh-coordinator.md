---
id: "01-refresh-coordinator"
title: "Share the backend coordinator across GitHub App runtimes"
status: completed
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-004
acceptance_criteria:
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-004.2
system_design:
  - ../../specs/executors/system-design/remote-agent-credentials.md
---

# Task 01. Share the backend coordinator across GitHub App runtimes

## Summary

Route existing GitHub App user-token refreshes through one backend
coordinator. Keep the provider's encrypted store and generation checks.
Expose bounded refresh outcomes through the existing broker metrics.

## In scope

- Construct the coordinator with the backend service lifetime. Pass it to
  every App runtime from `buildDeploymentAppRuntimeWithClient`, including
  the mock runtime wiring. Use `singleflight.DoChan` or the equivalent
  existing primitive. Drop each completed flight and allow distinct grant
  keys to progress independently.
- Replace `PersonalAuthService.refresh` with that shared flight. Key it by the
  canonical `UserRefreshTokenSecretKeyForHost` slot with a provider namespace.
  Run the existing freshness check, including the five-minute margin and
  non-expiring token behavior, again after loading the current grant inside
  the flight. Registration and installation identity and generations
  guard the callback and its result.
- Cover exchange, provider identity and installation proof, and
  `ReplacePersonalConnection` before publishing a result. Read one coherent
  metadata and secret snapshot. Recheck the live workspace, runtime and
  connected account for each caller before issuance. On a replacement, use
  the new authorized view or return a typed stale outcome.
- Keep each caller's context cancellable. Bound the shared operation even
  when the leader's caller disconnects, and finish a valid acknowledged
  rotation under a bounded persistence context. Preserve the existing
  compensation boundary and ensure a superseded generation cannot overwrite
  a newer connection. If a valid provider response cannot be committed, retry
  its verification or commit within the same bounded operation. When that
  operation can no longer recover the pair, return safe reconnection guidance.
- Record one refresh outcome at the leader's exchange boundary in the same
  `llmproxy.Metrics` instance exposed by `handleLLMProxyMetrics`. Define and
  render `github_app`, `jira_oauth`, and `delivery=refresh` solely in
  `internal/agent/llmproxy/metrics.go`. Preserve `llmproxy.Provider.Valid()`,
  the wire delivery validator, and `llmproxy/routes.go` so the sibling
  `GET /api/v1/llm-proxy/catalog` work uses the existing provider and route
  contract. Map provider failures to fixed status and error codes before using
  `MarkPersonalConnectionInvalid` or publishing logs.

## Out of scope

- Copilot launch selection and storage, Jira call-site adoption, installation
  token minting, Git transport leases, and SQL schema changes.

## Acceptance

1. A blocked refresh through one runtime and a concurrent authorized request
   through its replacement use one upstream exchange for the same stored
   grant. Both admitted callers obtain the current committed token and a
   different provider binding can progress during the block.
2. Cancellation of one waiter and a concurrent revoke or reconnect preserve
   their existing ownership rules. Definitive revocation produces a safe auth
   failure, and transient errors preserve retry behavior where the grant is
   still usable. No caller receives a candidate that failed verification or
   commit.
3. Inject access, refresh, and provider error sentinels. Only the encrypted
   credential records carry token material. Metrics and durable diagnostics
   contain only their fixed outcome or error fields. Proxy validation
   continues to reject refresh-only values as providers, delivery modes,
   or built-in routes.

## Verification

Extend `TestPersonalAuthRefreshCoalescesConcurrentCallers`,
`TestPersonalAuthRefreshCallerCancellationDoesNotCancelSharedRotation`, and
the revoke and partial-write cases. Add
`TestPersonalAuthRefreshAcrossAppRuntimeReplacement` to
`service_app_auth_test.go`, plus `TestBrokerRefreshMetricsClosedLabels` at
the metrics boundary. Verify the added labels appear only in exposition
and reuse `TestLLMProxyBrokerRouteSecurity` for route isolation. Use channel
barriers and a fake issuer that invalidates the first grant on the first
successful exchange.

```bash
(cd apps/backend && go test -trimpath -race ./internal/credentialrefresh ./internal/github ./internal/agent/llmproxy ./internal/backendapp -count=1)
```

## Files likely touched

- `apps/backend/internal/credentialrefresh/` (new)
- `apps/backend/internal/github/{personal_auth_service,personal_connection_repository,service_app_auth,mock_app_runtime}.go` and focused tests
- `apps/backend/internal/agent/llmproxy/{broker,metrics}.go` and the metrics test
- `apps/backend/internal/backendapp/{main,services,llm_proxy_wiring}.go` and wiring tests

## Dependencies

None.

## Risks

GitHub can invalidate the saved pair before Kandev commits its replacement.
Treat ambiguous exchange outcomes and exhausted commit retries explicitly.
Keep the provider round trip outside SQL transactions and workspace mutation
locks.

## Parallelism

`sequential`

## Inputs

- [Remote credential design](../../specs/executors/system-design/remote-agent-credentials.md#sanctioned-enterprise-token-minting)
- [GitHub identity decision](../../decisions/0047-github-authentication-ownership.md)
- `github/app_token_cache.go` for nearby single-flight and request cancellation behavior.

## Results

Implemented `internal/credentialrefresh` as a process-owned singleflight coordinator. GitHub personal refresh keys by canonical host slot, rechecks workspace/connection authority after the flight, and records internal `github`/`jira` provider identifiers that `llmproxy/metrics.go` maps to its closed labels. Added cross-runtime replacement, cancellation, distinct-key, and metrics-boundary tests.
