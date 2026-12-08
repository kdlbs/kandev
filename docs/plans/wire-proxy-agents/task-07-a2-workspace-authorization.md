---
id: "07-a2-workspace-authorization"
title: "Reauthorize Mode A2 workspace credentials"
status: completed
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003
acceptance_criteria:
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.2
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.4
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.6
system_design:
  - ../../specs/executors/system-design/remote-agent-credentials.md
---

# Task 07. Reauthorize Mode A2 workspace credentials

## Summary

Close the Phase 3 Core review finding for ordinary workspace-scoped
secrets used in Mode A2. Fetch the persisted actor's current access before
releasing a key to backend egress, including after any reconnect.

## In scope

- Extend `brokerllm.ResolveRequest` with the authorized mode and chosen
  auth kind from the broker route. `ResolveStream` already uses
  `actorScopeFromRecord` and rechecks the record after lookup. Keep those
  checks, including active session state, task archival, exact peer
  ownership, and credential generation.
- For a Workspace secret, load scope and owner metadata through the
  existing store with the persisted actor. Use the same live identity and
  workspace resolver as `sharedSecretAuthorityFor` and
  `Task.WorkspaceDecisionByID`. Rehydrate account status, tenant, and
  membership or inherited reach from present records, and require the
  workspace's session-prompt scope. Fetch for the workspace derived from
  the authorized task. Reject stale, disabled, missing, or removed actors.
  Preserve the store's owner and scope checks as separate predicates.
- A persisted synthetic actor is valid for this legacy use only if
  authentication is still disabled and the workspace exists. Keep the
  owned `ScopeGlobal` read path and its existing ownership semantics.
  Prefer the existing identity loader and workspace access checker with
  typed errors. Map authoritative loss of access to `ErrAuthRequired`
  and transient lookup failures to `ErrUnavailable`. Derive the
  authenticated org role from the live account.
- Clarify `RevealSelected`'s contract. It chooses the already authorized
  secret scope and enforces stored ownership. The Mode A2 resolver checks
  live workspace entitlement before calling it.

## Out of scope

- Protected handle storage and broad changes to ordinary workspace secret
  management or user-owned key delivery.

## Acceptance

1. A current workspace member using an owned Workspace key can run through
   an installed Mode A2 binding. Removing access denies the next stream as
   structured `auth_required`, including on a reopened tunnel.
2. A mismatched workspace, wrong owner, disabled account, stale caller
   role, or unknown authority cannot produce a key. Existing Global
   personal key reads retain the current behavior.

## TDD evidence

- Add `TestLLMProxyA2WorkspaceMembership` in backendapp using the real
  secret store and workspace authority. Start with a current collaborator
  and an owned Workspace secret. Remove the actor's current membership
  without altering the installed binding, then assert zero decrypt or
  upstream requests after denial. Restore membership in the fixture as a
  positive control. Use distinct accounts and workspaces.
- Extend `TestLLMProxyStreamUsesPersistedActor` and
  `TestLLMProxyHairpinReconnectsAfterTransportLoss` to cover the real
  stream/reconnect path. Distinguish structured 401 from retryable 503
  and verify no native ID change or replay from a stale peer.
- Run existing scoped secret, broker generation, and workspace auth
  regressions. Use account deletion, ownership mismatch, dropped grant,
  and auth-disabled cases in the same access matrix.

## Verification

```bash
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/backendapp ./internal/agent/llmproxy ./internal/secrets ./internal/task/service -run 'Test(LLMProxy|SQLiteStore_(PerUserScoping|ScopedSecretVisibility)|.*Workspace.*(Access|Decision|Membership))')
```

## Files likely touched

- `apps/backend/internal/backendapp/{llm_proxy_wiring,shared_secret_authority,main}.go`
  and proposed `llm_proxy_workspace_authorization_test.go`.
- `apps/backend/internal/agent/llmproxy/{broker,broker_test,tunnel,reconnect_test}.go`.
- `apps/backend/internal/secrets/selected.go` and existing
  `internal/task/service/service_access.go` authority as needed.

## Dependencies

None. Run in the main session after the lifecycle and adapter work to
avoid concurrent edits to broker wiring.

## Risks

Matching workspace IDs establishes where the secret belongs. Access
decisions can change even while the helper, binding generation, and owner
record stay live. The regression must vary membership independently.

## Parallelism

`sequential`

## Inputs

- [Mode A2 authorization and failure behavior](../../specs/executors/system-design/remote-agent-credentials.md#failure-and-recovery).
- [Phase 3 Core review finding](https://github.com/kdlbs/kandev/pull/5724#discussion_r4795026485).
- `auth.Service.IdentityForUser`, `WorkspaceDecisionByID`, and
  `secrets.RevealSelected`.

## Results

Mode A2 credential resolution now rechecks the persisted actor against live workspace membership and session-prompt scope before any ordinary workspace secret is revealed. Structured auth failures and retryable lookup failures are classified separately, and the existing record/generation fences remain in place.

### Review remediation (2026-12-06)

Broker reconcile now authorizes credential references against the committed record actor, not the incoming transport actor. This permits reattach without an HTTP identity and keeps a collaborator on an ordinary binding using the recorded owner's personal secret, while retaining the incoming peer/owner checks. Membership revocation still returns structured `auth_required`.

Verification: broker reconcile actor test, protected-handle install/stream tests, and full llmproxy package tests.
