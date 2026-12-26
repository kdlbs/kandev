---
status: active
system: integrations
created: 2026-12-22
owners:
  - kandev
---
# Plugin-Contributed Sync Sources Requirements

## Overview

Workflow sync and prompt sync keep a workspace's definitions in lockstep with files committed to a repository. The repository source is today limited to the built-in GitHub and GitLab providers, reached through their APIs. A workspace whose code lives on another git host — Azure DevOps, for example — cannot sync, and supporting each new host would put provider code and a manually entered credential in the host. A plugin that already owns a workspace integration can instead contribute the sync source: the installed plugin supplies the provider, and the git credential is resolved from the workspace's existing integration connection, never a manually entered secret.

## Requirements

### REQ-INTEGRATIONS-PLUGIN-SYNC-001: Plugin contributes a sync provider

**Intent:** A workspace whose repository lives on a host covered by an installed integration plugin should be able to sync workflows and prompts from it, using the connection the workspace already established, without the host learning the provider or storing a new credential.

#### Acceptance criteria

- **AC-INTEGRATIONS-PLUGIN-SYNC-001.1:** When an installed, active plugin contributes a sync provider for a host, that provider appears as a selectable source in workflow sync and prompt sync for the workspace, alongside the built-in providers.
- **AC-INTEGRATIONS-PLUGIN-SYNC-001.2:** Selecting a plugin-contributed provider requires no manually entered credential. Authentication is resolved from the workspace's existing integration connection for that provider; the sync config stores no secret.
- **AC-INTEGRATIONS-PLUGIN-SYNC-001.3:** Sync obtains the repository's `.kandev/workflows` and `.kandev/prompts` definition files by cloning the repository over git with the resolved credential, and applies them with the same poller, diff, ownership, and recorded-status behavior as the built-in providers.
- **AC-INTEGRATIONS-PLUGIN-SYNC-001.4:** When the contributing plugin is not installed or not active, the provider does not appear, and any stored config naming it fails with an actionable message.
- **AC-INTEGRATIONS-PLUGIN-SYNC-001.5:** When the workspace has no integration connection for the provider, saving the config succeeds but syncing fails with an actionable message directing the user to connect the provider. No cross-workspace credential reuse is introduced.

## System design

See [plugin-contributed sync sources system design](../system-design/plugin-sync-provider.md).