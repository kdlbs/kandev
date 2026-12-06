---
id: "08-admin-secret-use-handles"
title: "Deliver admin-bound secret-use handles"
status: completed
wave: 3
depends_on:
  - "02-codex-acp-proxy"
  - "07-a2-workspace-authorization"
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-001
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003
acceptance_criteria:
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-001.5
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.2
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.6
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.1
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.4
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.6
system_design:
  - ../../specs/executors/system-design/remote-agent-credentials.md
---

# Task 08. Deliver admin-bound secret-use handles

## Summary

Let an administrator bind an encrypted key to a workspace and an approved
route. Let authorized workspace members select its handle for a managed
launch and use it only through the backend hairpin.

## In scope

- Add a dedicated `llm_proxy_secret_handles` table in `internal/secrets`
  with opaque ID, workspace ID, display name, bound route ID and auth kind,
  ciphertext, encryption nonce, and creation metadata. Reuse the master
  key provider and dialect-specific blob types. Use additive and idempotent
  DDL, with no row rewrite. Keep handle values outside the ordinary
  `SecretStore.Reveal`, `RevealForWorkspace`, Shared secret runtime-env,
  repository binding, copy/move, and profile env namespaces. Include handle
  deletion in the existing workspace cleanup transaction and share its
  workspace lock or FK ownership protection on creation.
- Add backend HTTP operations under
  `/api/v1/workspaces/:workspace_id/llm-proxy-secret-handles`.
  `POST` takes the new key and binds it to a server-defined route and auth
  kind. `GET` lists only usable handle metadata. `DELETE /:handle_id`
  revokes the handle. Require a live, non-synthetic admin with
  `secret.manage` in the owned workspace for create/bind and revoke. Members
  with session-prompt permission can list and reference a handle. Use
  existing workspace reach and scope failure conventions. Project only
  handle metadata, with neither plaintext nor encrypted fields.
- The handle API requires multi-user authentication. When authentication
  is disabled, reject the synthetic identity on create, list, and revoke
  with `403` and the message “Admin-bound secret-use handles require
  multi-user authentication.” Refuse handle selection, launch, and
  recovery in that mode. Ordinary `llm_proxy_bindings` with `secret_id`
  remain usable in single-user mode.
- Add a dedicated `HandleID` variant to `llmproxy.CredentialRef` and
  the profile selection from Task 02. Use the saved workspace ID for
  metadata validation and recheck it against the authorized task.
  Validate the exact route and auth kind at profile save and launch.
  Use the existing HTTP and WebSocket profile service for selection.
  On restricted executors such as Kubernetes, an admin can put the handle
  on a shared profile for eligible members to select under existing ACLs.
  Any handle makes the whole binding Mode A2. Reject direct modes at
  profile, intent, broker install/reconcile, and credential resolution.
- At install and recovery, use metadata to authorize a handle against
  the current workspace and actor before a worker can start. At stream
  time, require an installed A2 binding for the exact generation, a
  matching workspace and route, a live member, and a current handle.
  Decrypt only for the outbound backend request. The helper-side
  `InstallRequest.Binding` for A2 must carry zero credential material.
  If the helper lacks the proxy or adapter capability, control auth, or
  an A2 tunnel, fail closed with bounded guidance and rollback the
  pending binding. A deleted handle or membership yields
  `auth_required` on later use, including a reattached process.
- Use the required-store catalog and the released upgrade fixture
  manifest to verify fresh create, upgrade, and idempotent replay on
  SQLite and PostgreSQL. Record the new required table and post-upgrade
  columns in `testdata/upgrades/v0.93.0/manifest.json`. Keep the old SQL
  dumps as tagged fixtures. In `docs/public/executors.md`, document admin
  creation, member selection, Mode A2 failures, and the multi-user
  authentication requirement. Explain the `403` and the availability of
  ordinary `secret_id` bindings in single-user mode.

## Out of scope

- Converting Global keys or existing Shared secrets to protected handles.
- A browser editor, workspace cloning of handles, or service-side
  credential refresh.

## Acceptance

1. An admin can create, bind and revoke an opaque workspace handle. An
   authorized non-admin can list and select it and complete a managed turn
   over Mode A2. Existing secret APIs and alternate credential sources
   cannot reveal or inject its upstream key.
2. Cross-workspace, revoked, synthetic, unauthorized, or direct-mode
   attempts are refused. Old helpers, missing adapter capability, and
   unavailable A2 tunnels cannot produce a legacy or direct launch. A
   retained pre-proxy process can continue its accepted credential path.
3. SQLite and PostgreSQL migrations replay on existing data. Ordinary
   Global and Workspace credentials retain ownership, ciphertext, and
   existing read or usage behavior.

## TDD evidence

- Add `TestLLMProxyHandleAPI` for admin creation, metadata-only listing,
  member selection, and unauthorized mutation. Include direct
  `RevealForWorkspace`, legacy provider binding, copy/move, and profile
  env denials with ordinary-secret positive controls. In auth-disabled
  mode, assert the explanatory `403` on all handle routes and rejection
  of a handle selection. Verify a personal `secret_id` binding still
  launches in that mode.
- Add `TestLLMProxyHandleHairpin` from the backend API through actual
  profile admission and the existing broker/helper to a TLS fixture. Start
  a member session, assert the upstream canary appears only on the backend
  egress request, then revoke membership and the handle in independent
  cases. Assert a rejected A1-static binding never contacts the reveal
  callback. Use capability and tunnel failure variants to assert zero
  installs carrying credentials, zero legacy delivery, and zero child
  starts on failed admission.
- Add `TestLLMProxyHandleStore` for fresh create, replay, and workspace
  cleanup contention. Reuse `TestPreviousStableUpgrade` and
  `TestUpgradeFixtureManifest` for both database engines. Read old
  ordinary-secret sentinel rows through current APIs after upgrade.

## Verification

```bash
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/secrets ./internal/agent/llmproxy ./internal/agentctl/types/llmproxy ./internal/backendapp ./internal/task/service ./internal/task/handlers ./internal/agent/runtime/lifecycle -run 'Test(LLMProxy|SQLiteStore_(PerUserScoping|ScopedSecretVisibility)|.*SharedSecret)')
(
  : "${KANDEV_TEST_POSTGRES_DSN:?Set to the disposable PostgreSQL test DSN}"
  cd apps/backend && go test -trimpath -tags fts5 -race -count=1 -v ./internal/secrets ./internal/persistence/storeconformance -run 'Test(LLMProxyHandleStore|PostgresScopedSecretSchemaReplay|PreviousStableUpgrade|UpgradeFixtureManifest)'
)
node scripts/validate-public-docs.mjs
```

## Files likely touched

- Proposed `apps/backend/internal/secrets/{llm_proxy_handles,llm_proxy_handles_store,llm_proxy_handles_test}.go`
  plus `{sqlite_store,handlers,user_visible_store}.go`.
- `apps/backend/internal/agentctl/types/llmproxy/types.go`,
  `apps/backend/internal/agent/llmproxy/{broker,metadata,tunnel}.go`,
  `apps/backend/internal/backendapp/{llm_proxy_wiring,main}.go`, and
  proposed `llm_proxy_handles_test.go` for the integrated path.
- The Task 02 profile binding parser and
  `apps/backend/internal/task/service/executor_profile_auth_mode.go`.
- `apps/backend/internal/persistence/requiredstores/catalog.go`,
  `apps/backend/internal/persistence/storeconformance/upgrade_test.go`,
  and `apps/backend/internal/persistence/storeconformance/testdata/upgrades/v0.93.0/manifest.json`.
- `docs/public/executors.md`.

## Dependencies

[Task 02](task-02-codex-acp-proxy.md) and
[Task 07](task-07-a2-workspace-authorization.md). Use the Codex ACP
adapter as the first fully integrated success case.

## Risks

A generic Shared secret reference can enter existing env and repository
flows. The protected handle needs a distinct reference namespace and
dedicated resolver on every issuance path. A handle stored in an
executor profile proves selection only. Workspace admission still has to
use the task's current authority.

## Parallelism

`sequential`

## Inputs

- [Remote auth mode and binding scope](../../specs/executors/system-design/remote-agent-credentials.md#auth-mode-binding-scope-and-migration).
- `secrets.Service`, `SecretStore`, `WorkspaceLockKey`,
  `Broker.ResolveStream`, and the required-store upgrade fixture.

## Results

Added the additive `llm_proxy_secret_handles` store and schema, admin create/list/revoke HTTP API, workspace-cleanup integration, profile handle selection, A2-only broker refs, live membership and handle revalidation at install/recovery/stream, and single-user `403` behavior. Required-store catalog, upgrade fixture manifest, and public docs were updated.

### Review remediation (2026-12-06)

Handle create and revoke now require a live non-synthetic installation administrator in addition to `secret.manage`; workspace owners alone are rejected. Profile save validates the handle through a backend-wired metadata and live-entitlement check for exact workspace, route, and auth kind, and rejects handle selections while authentication is disabled. The unused unscoped service metadata method was removed. Handle creation now verifies the workspace row under the same PostgreSQL advisory lock used by workspace deletion, covering SQLite and PostgreSQL ordering.

Verification: admin/non-admin mutation, member selection, foreign/wrong-route handle, auth-disabled rejection, ordinary secret binding, and workspace-deletion race tests. PostgreSQL upgrade replay was not run in this environment; `storeconformance` covered SQLite, and the CI PostgreSQL jobs remain the authoritative check.
