---
id: "02-workspace-credential"
specification_version: 1
title: "Workspace-scoped plugin credential"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-PLUGIN-SYNC-001
acceptance_criteria:
  - AC-INTEGRATIONS-PLUGIN-SYNC-001.2
  - AC-INTEGRATIONS-PLUGIN-SYNC-001.4
  - AC-INTEGRATIONS-PLUGIN-SYNC-001.5
system_design:
  - ../../specs/integrations/system-design/plugin-sync-provider.md
---

# Task 02: Workspace-scoped plugin credential

## Summary

Add a sync credential path that resolves a plugin Git credential scoped to the
workspace only — no task session — reusing the existing registry enumeration
and `ResolveGitCredential` call, and surfacing actionable errors when the
plugin runtime is down or the workspace has no connection.

## In scope

- Sync credential resolver finding the contributing plugin for a provider
  (active + `repository_providers`), confirming the runtime is running, and
  calling `ResolveGitCredential` with `ProviderID` and `WorkspaceID` set and
  `TaskID`/`SessionID`/`RepositoryID` empty.
- Host authorization by plugin activity and provider declaration only; the
  plugin validates the workspace connection and returns credential-unavailable
  otherwise.
- The credential stays transient: never persisted, never in config or logs.

## Out of scope

- Fetch mechanics (task 03), UI (task 04), and the plugin-side relaxation,
  which lives in the plugin repository and is a prerequisite for end-to-end
  Azure DevOps sync.

## Acceptance

- A sync-scope resolution with a valid workspace connection returns a
  transient credential; the host stores nothing.
- A workspace without a connection yields an actionable "connect the
  provider" error and saving the sync config still succeeds.
- A down or missing plugin runtime yields the same actionable family of
  errors, never a panic or a silent fallback.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/backendapp/git_credentials.go",
    "apps/backend/internal/gitcredentials/broker.go",
    "apps/backend/internal/plugins/service.go"
  ],
  "scenarios": [
    {
      "id": "workspace-resolve",
      "ac": ["AC-INTEGRATIONS-PLUGIN-SYNC-001.2"],
      "setup": "Active plugin runtime and a workspace integration connection for the provider",
      "action": "Resolve a Git credential with ProviderID and WorkspaceID set and task/session/repository scope empty",
      "expected": "A transient credential is returned; no secret is persisted by the host",
      "check": "Focused backendapp credential resolver tests with a fake plugin remote",
      "surfaces": [],
      "owner": "02-workspace-credential"
    },
    {
      "id": "no-connection",
      "ac": ["AC-INTEGRATIONS-PLUGIN-SYNC-001.5"],
      "setup": "Workspace has no integration connection for the provider",
      "action": "Resolve the credential and save a sync config naming the provider",
      "expected": "Resolution fails with an actionable connect-the-provider message; the config save still succeeds",
      "check": "Focused backendapp tests covering credential-unavailable from the plugin",
      "surfaces": [],
      "owner": "02-workspace-credential"
    },
    {
      "id": "runtime-down",
      "ac": ["AC-INTEGRATIONS-PLUGIN-SYNC-001.4"],
      "setup": "Plugin active in the registry but its runtime is not running",
      "action": "Resolve the credential",
      "expected": "Actionable error naming the provider plugin; no panic, no fallback to another provider",
      "check": "Focused backendapp tests with a stopped fake runtime",
      "surfaces": [],
      "owner": "02-workspace-credential"
    }
  ]
}
```

## Verification

**workspace-resolve** (AC-INTEGRATIONS-PLUGIN-SYNC-001.2). Sync-scope
resolution returns a transient credential for a valid connection.

**no-connection** (AC-INTEGRATIONS-PLUGIN-SYNC-001.5). Missing connection
fails actionably; config save is unaffected.

**runtime-down** (AC-INTEGRATIONS-PLUGIN-SYNC-001.4). Stopped runtime fails
actionably without fallback.

```bash
cd apps/backend
go test -trimpath ./internal/backendapp -count=1
go test -trimpath ./internal/plugins -count=1
```

## Files likely touched

- `apps/backend/internal/backendapp/git_credentials.go` (sync credential path)
- `apps/backend/internal/gitcredentials/broker.go` (scope handling, if needed)
- New focused tests alongside both files

## Dependencies

None. Complements task 01 through the shared registry enumeration.

## Risks

- The plugin must accept a workspace-scoped `ResolveGitCredential`; until the
  plugin repository ships that relaxation, end-to-end Azure DevOps sync cannot
  be proven from the host alone. Host tests use a fake plugin remote.

## Parallelism

`parallel-safe` with task 01: disjoint files, shared only by the enumeration
helper task 01 introduces.

## Inputs

[Requirement](../../specs/integrations/requirements/plugin-sync-provider.md)
and [design](../../specs/integrations/system-design/plugin-sync-provider.md).
Existing task-session-gated path: `pluginGitCredentialResolver` and
`githubBrokerScopeAuthorizer` in
`apps/backend/internal/backendapp/git_credentials.go`.

## Results

- `apps/backend/internal/backendapp/sync_credentials.go`:
  `syncCredentialResolver` implements `syncclone.CredentialFunc` with a
  workspace-scoped `ResolveGitCredential` (no task, session, or repository
  scope). Provider lookup reuses the existing registry enumeration in
  `pluginCredentialServiceAdapter.Provider`; no-connection, missing plugin,
  and unreachable-runtime all fail closed without fallback. The credential is
  returned for one fetch and never cached, logged, or persisted.
- Error mapping: plugin unavailable or runtime unreachable →
  `reposync.ErrProviderUnavailable`; empty or rejected response →
  `reposync.ErrConnectionRequired` (both actionably classified and preserved
  through the sanitizers).
- Tests: `sync_credentials_test.go` covers workspace-scoped resolution,
  no-connection, runtime-down, missing-plugin/unreachable-runtime, and empty
  response. `go test ./internal/backendapp` shows only the two pre-existing
  usage-history failures that also fail on a clean tree.
- Deviation from "files likely touched": the resolver landed in a new
  `sync_credentials.go` next to the existing adapter instead of modifying
  `git_credentials.go`; `gitcredentials/broker.go` needed no change.
- Plugin side: `kandev-plugin-azure-devops` relaxed `verify()` to accept
  workspace-scoped requests (PR #7), unblocking end-to-end Azure DevOps sync.
