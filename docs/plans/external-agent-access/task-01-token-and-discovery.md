---
id: external-agent-access-01
title: External agent token and discovery
status: done
wave: 1
depends_on: []
plan: plan.md
requirements:
  - REQ-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-001
  - REQ-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-002
  - REQ-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-004
acceptance_criteria:
  - AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-001.1
  - AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-001.2
  - AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-001.3
  - AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-001.4
  - AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-001.5
  - AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-002.1
  - AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-002.2
  - AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-002.3
  - AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-004.2
  - AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-004.3
system_design:
  - ../../specs/integrations/system-design/external-agent-access.md
---

# External agent token and discovery

## Scope

Add the account token issuance route and its persistence. Mount bearer-only
external routes for workspace discovery, task options, and task status. Keep
credential verification in Auth and workspace reach in Tasks. Use small
response projections for public discovery. Leave writes and account UI to
their work orders.

Define the read operations in the canonical OpenAPI file. Generate router
bindings, wire types, and the corresponding HTTP client. Check regeneration
in the existing backend static checks. [OpenAPI contract](../../specs/integrations/system-design/external-agent-access.md#openapi-contract)

## Acceptance

1. A real session issues a token for the selected workspace and allowed access
   level. Revocation, expiry, account status, and workspace permission changes
   take effect on the next request. The account list shows the token's kind,
   granted access, expiration, and workspace availability.
2. The token can read only the matched external routes. Missing, invalid, and
   legacy credentials cannot borrow cookie or synthetic authority there.
   The external token alone fails to authenticate on established routes.
3. Discovery returns only reachable workspace data and approved fields.
   Task pages use the existing stable update sort. Inaccessible task IDs
   match the 404 for an unknown task. The mounted read routes match OpenAPI.

## Files and dependencies

- `apps/backend/internal/auth/{tokens.go,service_credentials.go,service_users.go}`
- `apps/backend/internal/auth/{authn,httpmw,httpapi,store}/`
- `apps/backend/internal/backendapp/{helpers.go,auth.go,external_agent_api.go,external_agent_api_test.go}`
- `apps/backend/internal/common/securityutil/` for the new prefix in existing redaction.
- `apps/backend/internal/task/handlers/external_agent_reads.go`
- `apps/backend/internal/externalagent/apiv1/`, including the OpenAPI file,
  generator configuration, and generated binding.
- `apps/backend/Makefile` and `.github/workflows/backend-tests.yml` for the
  regeneration check.
- The Auth descriptor and adapter in `apps/backend/internal/persistence/`.
  Add `auth_api_tokens` to the required tables and cover upgrades with the
  existing schema fixture.

This work order has no implementation dependency. It uses the existing Auth
store and task authorization. An older binary must reject the new credential
prefix. Use exact matched routes for bearer resolution.

## Verification

Add focused coverage named `TestExternalAgentToken*` and
`TestExternalAgentAPIDiscovery*`. Include legacy-row replay and rejection of
the external token on normal REST, WebSocket, External MCP, and Office runtime
routes. Exercise enabled, setup, and disabled auth, stale membership, and
credential-store failures. Use two workspaces the token's owner can access
to prove the token boundary separately from owner reach.

Verify both token kinds in the account response. Check the 30-day expiration
and removal of the workspace name after loss of access. Confirm the unavailable
and expired records remain revocable. Use task fixtures with tied update
timestamps and titles to verify the ID order across page boundaries.

Compare the mounted methods and paths to OpenAPI. Assert its
`servers[0].url` matches the generated Gin mount's `BaseURL` and that an
origin plus that URL reaches the same route through the generated client.
Copy the schema and generator configuration to a temporary directory. Generate
there and compare the result byte for byte with the committed Go file. Reject
schema edits that leave the binding stale.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/auth ./internal/auth/store \
  ./internal/auth/httpapi ./internal/auth/httpmw ./internal/backendapp \
  -run '^(TestExternalAgentToken.*|TestExternalAgentAPIDiscovery.*|TestAPITokenLifecycle|TestEnabledModePATAuthenticates|TestOfficePATAuthentication|TestExternalWorkspaceToolPATIdentityHTTPAndSSE)$' -count=1)
(cd apps/backend && go test -trimpath ./internal/common/securityutil -count=1)
make -C apps/backend check-external-openapi
(cd apps/backend && go run ./cmd/sqlguard ./internal)
(cd apps/backend && go test -trimpath -race ./internal/persistence/storeconformance -count=1)
```

Run the schema replay check with SQLite and with the repository's
`KANDEV_TEST_POSTGRES_DSN` fixture. Record PostgreSQL coverage separately.

## Results

Implemented the workspace-bound `kandev_agent_` token, its nullable
`workspace_id`/`access` migration, bearer-only `/api/v1/external` group, scoped
discovery and task reads, the canonical OpenAPI document, generated Gin
bindings and client, and the regeneration gate.

Evidence:

- `go test -trimpath -tags fts5 ./internal/auth ./internal/auth/store ./internal/auth/httpapi ./internal/auth/httpmw ./internal/backendapp -run '^(TestExternalAgentToken.*|TestExternalAgentAPIDiscovery.*|TestAPITokenLifecycle|TestEnabledModePATAuthenticates|TestOfficePATAuthentication|TestExternalWorkspaceToolPATIdentityHTTPAndSSE)$' -count=1`
- `go test -trimpath ./internal/common/securityutil -count=1`
- `make -C apps/backend check-external-openapi`
- `go run ./cmd/sqlguard ./internal`
- `go test -trimpath -race ./internal/persistence/storeconformance -count=1`
- `TestExternalAgentAPIMatchesOpenAPI` also calls the generated client over a real listener with the declared server URL.

The legacy-schema migration test preserves a PAT row and then stores an external
token. SQLite conformance passed. No `KANDEV_TEST_POSTGRES_DSN` was available,
so the PostgreSQL upgrade matrix was not run in this environment.


Review follow-up: external token issuance now requires a live browser session, and
`httpmw` dispatches the external prefix before cookie/PAT resolution so an
incidental cookie or legacy lookup failure cannot mask a valid scoped bearer.
Coverage includes PAT issuance rejection, disabled/setup responses, cookie
lookup failure, and external token lookup failure.
