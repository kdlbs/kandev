---
status: current
system: integrations
created: 2026-12-22
requirements:
  - REQ-INTEGRATIONS-PLUGIN-SYNC-001
owners:
  - kandev
---
# Plugin-Contributed Sync Sources System Design

## Approach

Sync gains a plugin-contributed provider family alongside the built-in GitHub and GitLab providers. A plugin contributes a provider by listing it in its manifest `repository_providers` and implementing the host Git credential handler; the Azure DevOps plugin already satisfies both. The host adds no provider-specific code and stores no secret: the provider list is derived from installed active plugins, and the Git credential is resolved from the workspace's integration connection through the plugin. A plugin-contributed source is fetched by cloning the repository over Git and reading `.kandev/workflows` and `.kandev/prompts`; built-in providers keep their existing API-based fetch.

## Components

### Provider catalog

`reposync` gains a provider catalog that merges the built-in providers (`github`, `gitlab`) with the providers declared by installed, active plugins. Plugin contribution is discovered exactly as the existing Git credential path already does: enumerate the plugin registry, keep records that are `active`, and read each record's `repository_providers`. No new manifest field is introduced; `repository_providers` is the single declaration a plugin uses for both repository ownership and sync contribution, and a plugin only becomes a sync provider when it also implements the Git credential handler.

The catalog is exposed to the sync settings API so the UI can render one option per available provider, each labeled and marked as plugin-contributed. A provider whose contributing plugin is removed or deactivated disappears from the catalog; any stored config naming it then fails the fetch with an actionable message rather than being silently dropped.

### Workspace-scoped credential resolution

The existing plugin Git credential resolver (`pluginGitCredentialResolver`) already calls a plugin's `ResolveGitCredential`, but the credential broker only admits a scope backed by a verified task session. Sync has no task or session. The design therefore adds a sync credential path that:

1. Resolves the contributing plugin for the provider through the same registry enumeration as the catalog.
2. Confirms the plugin runtime is running.
3. Calls `ResolveGitCredential` with `ProviderID` and `WorkspaceID` set and `TaskID`/`SessionID`/`RepositoryID` empty.

The host authorizes this by plugin activity and provider declaration only; the plugin owns validating that the workspace actually has a usable connection and returns `ErrCredentialUnavailable` otherwise. The returned credential is transient, never persisted by the host, and scoped to the workspace.

### Git-clone fetch

Plugin-contributed sources are fetched by cloning, not by a provider API. The fetch performs a shallow clone of the configured repository at the configured branch and ref, authenticated with the resolved credential injected as an ephemeral Git credential (never written to the config, the remote URL, or disk). It then reads `.kandev/workflows` and `.kandev/prompts` from the checkout and hands the file set to the existing sync apply/reconcile path unchanged. Clones are cached per source and refreshed on the poll interval and on forced sync, so a re-sync reflects upstream changes instead of serving a stale tree.

Built-in GitHub and GitLab sources are untouched and keep their directory-listing API fetch.

### Sync configuration

The sync config row gains the plugin-contributed provider as a valid `provider` value. Validation is provider-conditional like the existing GitHub/GitLab split: a plugin-contributed provider addresses its repository the way that provider requires (for Azure DevOps, the repository's Git remote), and stores no credential. The per-workspace single-source rule and the apply/reconcile ownership semantics are unchanged.

## Plugin contract (separate repository)

The contributing plugin must accept a workspace-scoped `ResolveGitCredential` request — `ProviderID` and `WorkspaceID` present, `TaskID`/`SessionID`/`RepositoryID` empty — and, when the workspace has a valid connection for the provider, return the Git credential. This relaxes the current task-session-only verification. The plugin remains the sole owner of its connection and secret; the host never reads or stores them. Plugin delivery is tracked in the plugin's own repository and is a prerequisite for an end-to-end Azure DevOps sync, not part of this host change.

## Failure modes

| Condition | Behavior |
| --- | --- |
| Contributing plugin not installed or not active | Provider absent from the catalog; a stored config for it fails the fetch with an actionable "install/enable the provider plugin" message. |
| Plugin runtime not running at fetch time | Fetch fails with the same actionable message; the poller records the failure and retries on the next tick. |
| Workspace has no integration connection | Plugin returns credential-unavailable; sync fails directing the user to connect the provider. Save still succeeds. |
| Credential rejected by the host (401/403) | Fetch fails with an actionable "update the connection" message; recorded, never fatal to the poller. |
| Clone or branch/directory missing | Wrapped fetch error; failure recorded, matching built-in provider behavior. |
| Directory exists but is empty | Successful sync applying an empty file set, deleting previously-synced definitions. Matches built-in providers. |

## Out of scope

- Writing definitions back to the repository.
- Multiple simultaneous sync sources per workspace.
- Recursive directory fetch.
- Webhook-driven sync.
- A new manifest field for sync contribution; `repository_providers` plus the credential handler is the declaration.
- The plugin-side connection and credential implementation, which lives in the plugin repository.