---
created: 2026-12-22
status: implemented
requirements:
  - REQ-INTEGRATIONS-PLUGIN-SYNC-001
system_design:
  - ../../specs/integrations/system-design/plugin-sync-provider.md
legacy_specs: []
---

# Implementation Plan: Plugin-Contributed Sync Sources

## Overview

Let an installed integration plugin contribute a repository source to workflow
sync and prompt sync, so a workspace can sync definitions from a host that has
no built-in provider — Azure DevOps first — using the connection the workspace
already established. The host adds no provider-specific code and stores no
secret. Order: make the provider discoverable and configurable, then make the
sync authenticate and fetch, then surface it in settings. Discovery/config
first because everything else keys off the provider id; fetch last because it
depends on both the catalog and the credential path.

## Scope

### In scope

- A sync provider catalog that merges built-in `github`/`gitlab` with the
  providers declared by installed, active plugins (via `repository_providers`).
- Sync config validation accepting a plugin-contributed provider.
- A workspace-scoped plugin Git credential path (no task/session).
- A Git-clone fetch that reads `.kandev/workflows` and `.kandev/prompts`.
- Sync settings UI exposing the plugin-contributed provider.

### Out of scope

- The plugin-side connection and workspace-scoped credential implementation;
  that lives in the plugin repository and is a prerequisite for end-to-end
  Azure DevOps sync, not part of this host change.
- Writing definitions back to the repository, recursive fetch, webhooks.
- A repo picker sourced from the plugin; the source repository is addressed by
  its Git remote in this change.

## Technical approach

**Provider catalog.** Extend `reposync` with a catalog that lists built-in
providers plus the `repository_providers` of installed, active plugins. Reuse
the existing discovery used by `pluginCredentialServiceAdapter.Provider`
(`apps/backend/internal/backendapp/git_credentials.go`): enumerate the plugin
registry, keep `StatusActive` records, read `RepositoryProviders`. Expose the
merged list through the sync settings API so the UI renders one option per
provider, each flagged as plugin-contributed.

**Config validation.** `reposync.Target.Normalize` gains the plugin providers as
valid values. A plugin-contributed provider addresses its repository by Git
remote and stores no credential. Provider-conditional validation follows the
existing GitHub/GitLab split; built-in providers are unchanged.

**Workspace-scoped credential.** Add a sync credential path that resolves the
contributing plugin for the provider (same registry enumeration), confirms the
runtime is running, and calls `ResolveGitCredential` with `ProviderID` and
`WorkspaceID` set and `TaskID`/`SessionID`/`RepositoryID` empty. Authorization
is plugin activity + provider declaration; the plugin validates the workspace
connection. The credential is transient and never persisted.

**Git-clone fetch.** For plugin-contributed providers, shallow-clone the
configured repository at the configured branch and ref with the resolved
credential injected ephemerally, then read `.kandev/workflows` and
`.kandev/prompts` and hand the file set to the existing apply/reconcile path.
Cache per source and refresh on poll/forced sync. Built-in providers keep their
API fetch.

Simplest sufficient solution: no new manifest field (`repository_providers` +
the credential handler is the declaration), no provider-specific host code, and
built-in providers are untouched.

## ASCII UI preview

```
Workflow Sync (settings)                 Phone
+----------------------------------+     +------------------------+
| Source                          |     | Source                 |
| ( ) GitHub  ( ) GitLab         |     | ( ) GitHub             |
| ( ) Azure DevOps  [plugin]     |     | ( ) GitLab             |
|                                |     | ( ) Azure DevOps       |
| Repository (Git remote)        |     |      [plugin]          |
| [https://.../_git/repo    ]    |     | Repository             |
| Branch [main]  Path [.kandev/] |     | [https://.../_git/... ]|
| Interval [300]                 |     | Branch [main]          |
|                 [Save]         |     | Path [.kandev/workflows]|
+----------------------------------+     |          [Save]        |
                                        +------------------------+
```

## Tests

- Catalog merge + plugin discovery: `reposync` catalog tests; active-only,
  removed-plugin disappearance. (AC-001.1, AC-001.4)
- Config validation for a plugin provider: `reposync` source tests. (AC-001.2)
- Workspace-scoped credential resolution: `backendapp`/`plugins` credential
  tests; empty task/session scope, missing connection, missing runtime.
  (AC-001.2, AC-001.5)
- Git-clone fetch reads `.kandev/workflows|prompts`: `reposync`/`workflowsync`
  fetch tests; refresh on re-sync. (AC-001.3)

## E2E tests

- Sync settings shows the plugin-contributed provider and saves a config:
  Playwright settings flow, desktop + phone. (AC-001.1, AC-001.2)
- Full sync against a live plugin is deferred to the plugin prerequisite and
  recorded as external-prerequisite evidence, not a host-only pass.

## Work orders

- [x] [Task 01: Provider catalog and sync config](task-01-provider-catalog-config.md)
- [x] [Task 02: Workspace-scoped plugin credential](task-02-workspace-credential.md)
- [x] [Task 03: Git-clone sync fetch](task-03-git-clone-fetch.md)
- [x] [Task 04: Sync settings UI](task-04-sync-settings-ui.md)

## Verification results

Pending.

## Risks

- The plugin must accept a workspace-scoped `ResolveGitCredential`; until the
  plugin repository ships that, end-to-end Azure DevOps sync cannot be proven
  from the host alone.
- Cloning a full repository per sync is heavier than the API fetch; the shallow
  clone and per-source cache bound it.
- `repository_providers` is shared with repository ownership; a plugin that
  declares a provider but does not implement the credential handler would
  appear in the catalog yet fail at fetch, which the failure modes cover.