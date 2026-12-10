---
id: "02-jira-oauth-rotation"
title: "Use the coordinator for Jira OAuth rotation"
status: completed
wave: 2
depends_on:
  - "01-refresh-coordinator"
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-004
acceptance_criteria:
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-004.2
system_design:
  - ../../specs/executors/system-design/remote-agent-credentials.md
---

# Task 02. Use the coordinator for Jira OAuth rotation

## Summary

Move the existing Jira rotating MCP OAuth grant onto the shared coordinator.
Keep Jira's REST and MCP retry behavior, manual refresh, and encrypted store.

## In scope

- Replace the refresh-only `perWorkspaceMutex` in `jira/oauth.go` with the
  injected coordinator. Authorize and resolve the workspace before reading an
  access or refresh token. Use the workspace's existing OAuth secret slot as
  the Jira key. Keep the existing rejection of OAuth config copies so two
  workspace keys cannot alias a live grant.
- Re-read the current config and pair inside the leader. A request carrying
  a rejected token first checks whether another request already replaced it.
  A manual refresh snapshots the current credential revision and asks for one
  rotation of that revision. If it joins a leader that found there was no
  exchange to do, recheck whether its requested revision actually changed
  before reporting success.
- Keep Jira's refresh-token-first persistence and client invalidation.
  Fence the commit against config replacement, disconnect, or reauthorization.
  Use the same short workspace mutation boundary for grant writes and
  invalidations, and keep the provider request outside it.
  Keep the existing persistence budget after a successful exchange.
  Return bounded status or fixed errors from the refresh boundary and reuse
  the shared metric observation.

## Out of scope

- Jira setup and health policy, MCP discovery and endpoint protocol changes,
  ticket behavior, and changes to other integrations' authentication.

## Acceptance

1. Concurrent REST, MCP, or manual refresh requests for one rejected grant
   perform one exchange and use the persisted replacement. A stale access
   token rejected after the flight ends does not trigger a second exchange.
2. Workspace denial precedes secret access. Cancellation of a subscriber
   leaves the authorized shared rotation intact. A replacement or deleted
   OAuth connection cannot be overwritten by a late response.
3. The existing clients retain one authorized retry on 401. Manual refresh and
   non-OAuth paths retain their existing response behavior.

## Verification

Add `TestJiraOAuthRefreshCoalescesCallers` in `jira/oauth_test.go`.
Extend `TestRefreshOAuthTokenAuthorizesBeforeReadingSecrets` and
`TestPersistRefreshedOAuthTokenOutlivesCanceledRequest` where needed. Reuse
`TestMCPClientRefreshUsesTokenSentByFailedRequest` for retry routing and
`TestCopyConfigToWorkspace_RejectsOAuthConnection` for binding isolation.
Use the existing HTTP fixture pattern with a blocked refresh and
independently observable store operations.

```bash
(cd apps/backend && go test -trimpath -race ./internal/jira ./internal/backendapp -count=1)
```

## Files likely touched

- `apps/backend/internal/jira/{oauth,service}.go` and `oauth_test.go`
- `apps/backend/internal/backendapp/services.go` for the injected coordinator

## Dependencies

[Task 01](task-01-refresh-coordinator.md).

## Risks

Mixed manual and stale-token callers can request different work on the same
grant. A late commit can replace reconnected credentials. Test both
conditions against the actual refresh entry point.

## Parallelism

`sequential`

## Inputs

- [Serialized refresh design](../../specs/executors/system-design/remote-agent-credentials.md#sanctioned-enterprise-token-minting)
- `jira/{oauth,service_oauth,cloud_client,mcp_client,handlers}.go`.

## Results

Jira rotating OAuth refresh uses the shared coordinator per workspace refresh slot. Manual refresh retries once only when the first flight did no exchange; stale-token callers reuse a replaced token. Commit now distinguishes committed, replaced, deleted, and store-failed outcomes, and config writes share the commit boundary. Added coalescing, disconnect, replacement, and store-outcome tests.
