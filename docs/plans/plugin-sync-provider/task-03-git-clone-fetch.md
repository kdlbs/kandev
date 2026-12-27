---
id: "03-git-clone-fetch"
specification_version: 1
title: "Git-clone sync fetch"
status: done
wave: 2
depends_on: ["01-provider-catalog-config", "02-workspace-credential"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-PLUGIN-SYNC-001
acceptance_criteria:
  - AC-INTEGRATIONS-PLUGIN-SYNC-001.2
  - AC-INTEGRATIONS-PLUGIN-SYNC-001.3
system_design:
  - ../../specs/integrations/system-design/plugin-sync-provider.md
---

# Task 03: Git-clone sync fetch

## Summary

Fetch plugin-contributed sources by cloning: shallow-clone the configured
repository at the configured branch with the workspace-scoped credential
injected ephemerally, read `.kandev/workflows` and `.kandev/prompts`, and hand
the file set to the existing apply/reconcile path unchanged. Cache per source
and refresh on poll and forced sync.

## In scope

- Git-clone fetch path for plugin-contributed providers, credential injected
  ephemerally (never in the remote URL, config, or on disk).
- Per-source clone cache refreshed on the poll interval and on forced sync.
- Failure mapping per the system-design failure table: plugin inactive,
  runtime down, no connection, rejected credential, missing clone or branch.

## Out of scope

- Built-in GitHub/GitLab fetch (unchanged API path), writing definitions back
  to the repository, and recursive directory fetch.

## Acceptance

- A plugin-provider sync clones the repo and applies `.kandev/workflows` and
  `.kandev/prompts` through the existing reconcile path with the same
  ownership and recorded-status behavior as built-in providers.
- A forced sync after an upstream change reflects the new files; an empty
  definition directory applies as an empty set.
- Clone and credential failures are recorded and retried on the next tick,
  never fatal to the poller.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/reposync/reader.go",
    "apps/backend/internal/reposync/source.go",
    "apps/backend/internal/workflowsync/poller.go",
    "apps/backend/internal/promptsync/poller.go",
    "apps/backend/internal/backendapp/git_credentials.go"
  ],
  "scenarios": [
    {
      "id": "clone-fetch",
      "ac": ["AC-INTEGRATIONS-PLUGIN-SYNC-001.3"],
      "setup": "Local fixture Git repository containing .kandev/workflows and .kandev/prompts definition files",
      "action": "Run a plugin-provider sync against the fixture remote",
      "expected": "Definitions are applied through the existing reconcile path; the credential never appears in the remote URL, config, or persisted state",
      "check": "Focused reposync and workflowsync fetch tests against a local fixture remote",
      "surfaces": [],
      "owner": "03-git-clone-fetch"
    },
    {
      "id": "refresh-on-resync",
      "ac": ["AC-INTEGRATIONS-PLUGIN-SYNC-001.3"],
      "setup": "A previously synced plugin-provider source with a cached clone",
      "action": "Add a definition file upstream and force a sync",
      "expected": "The new file is applied; the clone is refreshed instead of serving the stale tree",
      "check": "Focused reposync fetch tests covering cache refresh on forced sync",
      "surfaces": [],
      "owner": "03-git-clone-fetch"
    },
    {
      "id": "fetch-failures",
      "ac": ["AC-INTEGRATIONS-PLUGIN-SYNC-001.2"],
      "setup": "Fixture remote whose credential is rejected or whose branch is missing",
      "action": "Run the sync",
      "expected": "Failure is recorded with an actionable message and the poller keeps running; no panic, no secret leakage in logs",
      "check": "Focused reposync failure-mapping tests",
      "surfaces": [],
      "owner": "03-git-clone-fetch"
    }
  ]
}
```

## Verification

**clone-fetch** (AC-INTEGRATIONS-PLUGIN-SYNC-001.3). Clone reads
`.kandev/workflows` and `.kandev/prompts` and applies them through the
existing path; credential stays ephemeral.

**refresh-on-resync** (AC-INTEGRATIONS-PLUGIN-SYNC-001.3). Forced sync after
an upstream change reflects the new tree.

**fetch-failures** (AC-INTEGRATIONS-PLUGIN-SYNC-001.2). Rejected credential
and missing branch record actionable failures without killing the poller.

```bash
cd apps/backend
go test -trimpath ./internal/reposync -count=1
go test -trimpath ./internal/workflowsync -count=1
go test -trimpath ./internal/promptsync -count=1
```

## Files likely touched

- `apps/backend/internal/reposync/reader.go` (clone-backed reader)
- New clone fetch helper and tests under `apps/backend/internal/reposync`
- Poller wiring in `workflowsync` and `promptsync` if the reader interface
  needs a sync-scope credential hook

## Dependencies

Blocks on tasks 01 and 02: the catalog provides the provider and task 02 the
workspace-scoped credential.

## Risks

- Cloning is heavier than the API fetch; the shallow clone and per-source
  cache bound the cost. A corrupted cache must be recoverable by re-clone.

## Parallelism

`sequential`: consumes tasks 01 and 02 outputs.

## Inputs

[Requirement](../../specs/integrations/requirements/plugin-sync-provider.md)
and [design](../../specs/integrations/system-design/plugin-sync-provider.md).
Existing API-based fetch in `apps/backend/internal/reposync/reader.go` stays
unchanged for built-in providers.

## Results

- New `internal/syncclone` package: shallow-clone fetcher with a per-source
  cache under a configured BaseDir, refresh-on-every-fetch (a forced sync
  after an upstream change reflects the new tree), corrupted-cache recovery
  by re-clone, per-directory locks, and a 16 MiB per-file cap. A missing
  sync directory fails with `reposync.ErrSyncDirectoryNotFound`; an existing
  empty directory returns an empty file set.
- `repoclone.ConfigureGitAuthCommand` exported (`command_auth.go`): the
  credential is injected ephemerally through the Git credential helper and
  never appears in the remote URL, the config, or the cache.
- `reposync` gained `PluginSourceFetch` and `SourceFile{Path, Content,
  TooLarge}`; oversized files are marked instead of failing the fetch.
  workflowsync fails the fetch on `TooLarge`; promptsync maps it to a
  per-file warning.
- workflowsync and promptsync consume the fetcher through a lazily set
  `SetPluginSourceFetch`; the GitHub-host-bind guards (`bindsGitHubHost`,
  `usesPluginFetch`) exclude plugin providers, and unknown providers keep the
  built-in path with the provider-unavailable sentinel.
- backendapp `wirePluginSyncFetch` wires the fetcher unconditionally with
  BaseDir `<ResolvedHomeDir>/sync-clones`; services guard a nil fetcher with
  an actionable "not configured" error.
- Tests: `syncclone_test.go` (clone, refresh, corruption recovery, missing
  directory, empty directory), `plugin_fetch_test.go` in both sync services,
  and provider-catalog tests. `go test -trimpath ./internal/reposync
  ./internal/workflowsync ./internal/promptsync ./internal/plugins` green;
  `scripts/lint-go-changed` 0 issues.
