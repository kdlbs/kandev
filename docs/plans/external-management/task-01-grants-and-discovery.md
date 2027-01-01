---
id: external-management-01
title: Grant issuance and discovery
status: done
wave: 1
depends_on: []
plan: plan.md
requirements:
  - REQ-INTEGRATIONS-EXTERNAL-MANAGEMENT-001
  - REQ-INTEGRATIONS-EXTERNAL-MANAGEMENT-006
acceptance_criteria:
  - AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-001.1
  - AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-001.2
  - AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-001.3
  - AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-001.4
  - AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-001.6
  - AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-006.1
system_design:
  - ../../specs/integrations/system-design/external-management.md
---

# Grant issuance and discovery

## Summary

Make extended token grants usable at the existing external HTTP boundary.
Return effective organization and workspace operations and retain original
token behavior.

## In scope

- Add the transactional grant table and migration, the extended mint and
  account list types, and the normalized authentication context. Validate
  opt-ins alongside the corresponding base management grants.
- Add the role and grant intersection used by discovery and later mutations.
  Update original discovery and submit handlers to use it. Expose granted
  scope, effective operations, and paginated workspaces from the same API.
- Define the structured event fields and use them for original external task
  submission through an extended token. Register the new contract in OpenAPI.

## Out of scope

- Management mutations in work orders 02–05.
- Rendered settings and CLI command changes.

## Acceptance

1. A browser can issue, list, and revoke an extended token. Original PAT
   and external token rows still resolve as expected after schema replay.
2. A route fixture proves selected and live all-workspace reach across
   two workspaces and another account. Current scope loss, revocation,
   missing credentials, and credential-store failures produce the
   documented outcomes. The account list reports when only reads remain.
3. Generic clients with different user-agent strings have the same results.
   The token is accepted only at matched external routes and mutation
   events identify the token and account in retained backend logs. Reuse
   the `securityutil` redaction helpers for diagnostic text.

## Verification

Extend the original production-route harness. Check the original mint
shape, an extended form with a partial grant, future workspace creation,
a currently unreachable workspace, a role change, partial persistence
failure, and revocation. Verify tenant separation with the scope enabled.
Issue a task management token while one selected workspace allows writes.
Downgrade that workspace to read-only and assert empty effective writes,
`can_manage: false`, and successful reads through the original token.
Cover rejecting opt-ins without a base grant. Rotation uses a replacement
issuance, a client check, and revocation of the previous token.
Include a legacy reader's row projection and a new process reading the
same migrated database. Exercise SQLite and PostgreSQL and report each
engine result. The PostgreSQL run uses `KANDEV_TEST_POSTGRES_DSN`.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/auth ./internal/auth/store ./internal/auth/httpapi ./internal/auth/httpmw ./internal/backendapp -run '^(TestExternalAgentToken.*|TestExternalAgentGrantStore.*|TestExternalAgentAPI.*|TestExternalManagement(Grants|Authorization|PermissionLoss|Audit).*)$' -count=1)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/persistence/storeconformance -run '^(TestUpgradeFixtureManifest|TestPreviousStableUpgrade.*)$' -count=1)
(cd apps/backend && go run ./cmd/sqlguard ./internal)
make -C apps/backend check-external-openapi
```

## Files likely touched

- `apps/backend/internal/auth/{service_external_tokens.go,authn/identity.go,httpapi/handlers_admin.go,store/}`
- `apps/backend/internal/persistence/{requiredstores,storeconformance}/`
- `apps/backend/internal/backendapp/external_agent_api.go`,
  `external_management_api_test.go`, and the OpenAPI conformance fixture.
- `apps/backend/internal/task/handlers/external_agent_*.go` and
  `apps/backend/internal/task/service/service_access.go`
- `apps/backend/internal/externalagent/apiv1/`

## Dependencies and risks

Requires the original external agent release code and source contract.
Store the extension in a side table because older binaries select all
columns from the digest row. Test that an invalid extension cannot fall
back to an original grant. Preserve task creation replay and normal
workflow automation when applying the expanded grants.

## Inputs

- [Grant model](../../specs/integrations/system-design/external-management.md#grant-model)
  and [request authorization](../../specs/integrations/system-design/external-management.md#request-authorization)
- [Original token and discovery work order](../external-agent-access/task-01-token-and-discovery.md)
- `apps/backend/internal/backendapp/external_agent_api_test.go`

## Results

- Focused auth, store, HTTP API, middleware, and backend route tests passed.
- `TestExternalAgentAPI(Selected|AllAccessible|Management)` and
  `TestWorkspaceListReportsMembershipLookupFailure` passed.
- The previous-stable upgrade matrix passed on SQLite and PostgreSQL 18.
- The published v0.106.0 binary still authenticated existing personal access
  tokens and listed them after a binary rollback. This passed on SQLite and
  PostgreSQL 18 with databases upgraded from the release and from the preview.
  Single-workspace and management tokens survived migration and re-upgrade.
- `make -C apps/backend check-external-openapi`,
  `go run ./cmd/sqlguard ./internal`, `gofmt -l`, and `git diff --check`
  passed.
- Focused changed-Go lint passed for auth, token storage, and the HTTP
  handlers. The final package check includes the composed routes.
