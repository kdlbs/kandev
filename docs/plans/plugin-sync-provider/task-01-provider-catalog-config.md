---
id: "01-provider-catalog-config"
specification_version: 1
title: "Provider catalog and sync config"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-PLUGIN-SYNC-001
acceptance_criteria:
  - AC-INTEGRATIONS-PLUGIN-SYNC-001.1
  - AC-INTEGRATIONS-PLUGIN-SYNC-001.2
  - AC-INTEGRATIONS-PLUGIN-SYNC-001.4
system_design:
  - ../../specs/integrations/system-design/plugin-sync-provider.md
---

# Task 01: Provider catalog and sync config

## Summary

Make plugin-contributed providers discoverable and valid in sync config: a
catalog merges built-in `github`/`gitlab` with the `repository_providers` of
installed, active plugins, and sync config validation accepts those provider
ids without storing a credential.

## In scope

- Provider catalog in `reposync` enumerating the plugin registry (active
  records only, reading `RepositoryProviders`), merged with built-in
  providers, each entry flagged plugin-contributed.
- Catalog exposed through the sync settings API used by workflow sync, prompt
  sync, and office config sync.
- `reposync` target normalization accepts plugin-contributed providers; a
  plugin-contributed provider addresses its repository by Git remote and
  stores no credential.
- A stored config naming a provider whose plugin is no longer active fails
  with an actionable message instead of being silently dropped.

## Out of scope

- Credential resolution (task 02), fetch mechanics (task 03), UI rendering
  (task 04), and plugin-side changes.

## Acceptance

- Catalog lists built-in providers plus each active plugin's declared
  repository providers, flagged as plugin-contributed.
- A config with a plugin provider and a Git remote saves with no credential
  field; a config naming a removed/inactive plugin's provider errors
  actionably.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/reposync/source.go",
    "apps/backend/internal/reposync/reader.go",
    "apps/backend/internal/plugins/service.go",
    "apps/backend/internal/workflowsync/provider.go",
    "apps/backend/internal/promptsync/provider.go",
    "apps/backend/internal/backendapp/prompt_sync_wiring.go",
    "apps/backend/internal/backendapp/services.go"
  ],
  "scenarios": [
    {
      "id": "catalog-merge",
      "ac": ["AC-INTEGRATIONS-PLUGIN-SYNC-001.1"],
      "setup": "One active plugin declaring repository_providers [\"azure_devops\"] plus the built-in providers",
      "action": "Request the sync provider catalog through the sync settings API",
      "expected": "azure_devops appears beside github and gitlab, flagged plugin-contributed; a non-active plugin's provider does not appear",
      "check": "Focused reposync catalog tests plus the sync settings wiring test",
      "surfaces": [],
      "owner": "01-provider-catalog-config"
    },
    {
      "id": "plugin-provider-config",
      "ac": ["AC-INTEGRATIONS-PLUGIN-SYNC-001.2"],
      "setup": "Sync config with provider azure_devops and a Git remote, no credential fields",
      "action": "Normalize and save the config",
      "expected": "Save succeeds; the stored config keeps the Git remote and stores no secret",
      "check": "Focused reposync target normalization tests",
      "surfaces": [],
      "owner": "01-provider-catalog-config"
    },
    {
      "id": "inactive-plugin",
      "ac": ["AC-INTEGRATIONS-PLUGIN-SYNC-001.4"],
      "setup": "Stored sync config naming a provider whose plugin was removed or deactivated",
      "action": "Request the catalog and run the sync fetch",
      "expected": "The provider is absent from the catalog and the fetch fails with an actionable install/enable-the-plugin message",
      "check": "Focused reposync catalog tests covering removal and deactivation",
      "surfaces": [],
      "owner": "01-provider-catalog-config"
    }
  ]
}
```

## Verification

**catalog-merge** (AC-INTEGRATIONS-PLUGIN-SYNC-001.1). Active plugin providers
merge with built-ins and are flagged; inactive ones are excluded. Use focused
reposync catalog tests and the sync settings wiring test.

**plugin-provider-config** (AC-INTEGRATIONS-PLUGIN-SYNC-001.2). A plugin
provider with a Git remote saves without a credential. Use focused target
normalization tests.

**inactive-plugin** (AC-INTEGRATIONS-PLUGIN-SYNC-001.4). Removed or deactivated
plugin providers leave the catalog and stored configs fail actionably.

```bash
cd apps/backend
go test -trimpath ./internal/reposync -count=1
go test -trimpath ./internal/workflowsync -count=1
go test -trimpath ./internal/promptsync -count=1
go test -trimpath ./internal/backendapp -run Sync -count=1
```

## Files likely touched

- `apps/backend/internal/reposync/source.go` (catalog, normalization)
- `apps/backend/internal/reposync/source_test.go` (catalog + validation tests)
- Sync settings API wiring in `apps/backend/internal/backendapp`
- `apps/backend/internal/workflowsync/provider.go`,
  `apps/backend/internal/promptsync/provider.go` (catalog consumption)

## Dependencies

None.

## Risks

- `repository_providers` is shared with repository ownership; a plugin that
  declares a provider without the credential handler appears in the catalog
  but fails at fetch — covered by task 02/03 failure mapping, and the catalog
  only flags it.

## Parallelism

`sequential` with task 02 only through the shared registry enumeration helper.

## Inputs

[Requirement](../../specs/integrations/requirements/plugin-sync-provider.md)
and [design](../../specs/integrations/system-design/plugin-sync-provider.md).
Reuse the registry enumeration already used by
`pluginCredentialServiceAdapter.Provider` in
`apps/backend/internal/backendapp/git_credentials.go`.

## Results

- Catalog: `reposync.ProviderCatalog` merges built-ins with plugin-declared
  providers (built-in ids win; duplicate plugin ids first-wins; ids matched
  case-insensitively, like the credential path). `Target.Normalize` accepts
  plugin providers only when present in the catalog, requires `git_remote`,
  and rejects the built-in coordinate fields; built-ins reject `git_remote`.
  `reposync.Source` carries `GitRemote` for task 03.
- Config plumbing: `workflow_sync_configs` and `prompt_sync_config` gained an
  idempotent `git_remote` column; `SetConfigRequest` (both services) and
  their fingerprints carry it. `SetConfigForWorkspace`/`SetConfig`/
  `SaveAndSync`/`checkTarget` normalize against a lazily built catalog.
- API: `GET /api/v1/workflow-sync/providers` and
  `GET /api/v1/prompt-sync/providers` serve the catalog as
  `{"providers": [{id, plugin_contributed, plugin_id}]}`.
- Missing provider: both sync chokepoints fail stored configs whose provider
  left the catalog with `reposync.ErrProviderUnavailable` (classified
  `FailureClassConfig`), preserved through the error sanitizers as an
  actionable install/enable-the-plugin message.
- Wiring: `wirePluginSyncProviders` installs a lazy registry-enumerating
  source (active records only) on both services in `provideServices`, after
  the plugins service exists.
- Office config sync is out of backend scope here: AC-001.1 names workflow
  and prompt sync only, and `internal/office/configsync` keeps its own
  standalone provider handling. Its FE provider guard is task 04.
- Verification: `go test -trimpath ./internal/reposync ./internal/workflowsync
  ./internal/promptsync -count=1`, `./internal/backendapp -run Sync`,
  `go run ./cmd/sqlguard ./internal`,
  `go test -race ./internal/persistence/storeconformance -count=1`, and
  `scripts/lint-go-changed` on all changed files — all green.
