---
status: active
system: plugins
created: 2026-08-26
owners:
  - kandev
---

# Plugin Repository Task Creation Requirements

## Overview

The native task dialog can list repositories from an installed code-host
plugin before Kandev has stored those repositories. Today, the browser sends a
complete repository description during task creation. The task service does
not trust that description, so it tries to parse the URL as a built-in
provider. A Bitbucket URL then fails after the task row exists and leaves an
empty task.

Kandev must resolve a first-use plugin repository through the active plugin on
the server. The browser can select a repository, but it cannot define the
repository identity or the host that can receive credentials.

## Terminology

- **Repository selection:** Untrusted request data that identifies what the
  user selected. It is a lookup hint, not authority.
- **Authoritative descriptor:** A complete, credential-free repository
  identity returned by the active manifest owner through a verified workspace
  action.
- **First-use repository:** A provider repository that is visible in the
  picker but does not yet have a Kandev repository row.

## Requirements

### REQ-PLUGINS-REPOSITORY-TASK-CREATION-001: Server-Resolved Plugin Repository Selection

**Intent:** Let users create tasks from first-use plugin repositories without
trusting repository identity supplied by the browser or leaving partial tasks
when resolution fails.

**User story:** As a workspace user, I want to select a repository from a
connected code-host plugin and create a task immediately, so that I do not have
to register the repository in a separate step.

#### Acceptance criteria

- **AC-PLUGINS-REPOSITORY-TASK-CREATION-001.1:** When a user selects a
  first-use repository from an active plugin provider in the native task
  dialog, Kandev shall resolve, register, and attach that repository during the
  same task-create operation.
- **AC-PLUGINS-REPOSITORY-TASK-CREATION-001.2:** Kandev shall resolve an
  unregistered plugin repository by invoking the active manifest owner's
  workspace-scoped `repositories.inspect` action from the backend.
- **AC-PLUGINS-REPOSITORY-TASK-CREATION-001.3:** For a first-use plugin
  selection, Kandev shall treat every provider host, scope, repository ID,
  owner, name, clone URL, and default branch received from REST, WebSocket, or
  MCP task-create input as untrusted. It shall persist only the descriptor
  returned by the verified plugin action. Existing repository IDs, valid
  built-in provider URLs, and authorized plugin Host `Tasks.Create` calls shall
  continue through their existing server-owned paths.
- **AC-PLUGINS-REPOSITORY-TASK-CREATION-001.4:** Before persistence, Kandev
  shall verify manifest ownership, workspace scope, provider identity,
  immutable repository identity, a credential-free HTTPS clone URL (or an exact
  credential-free HTTP clone URL when explicitly permitted under
  `REQ-PLUGINS-REPOSITORY-TASK-CREATION-002`), and clone origin agreement with
  the returned provider host. If request pinning hints are present, the
  returned immutable values shall match them.
- **AC-PLUGINS-REPOSITORY-TASK-CREATION-001.5:** When the provider is unknown,
  inactive, disconnected, or missing the inspect action, or when inspection
  times out, finds no match, or returns an invalid descriptor, Kandev shall
  return a safe, actionable error before it creates a task row, repository row,
  or task-repository association.
- **AC-PLUGINS-REPOSITORY-TASK-CREATION-001.6:** For a multi-repository task,
  Kandev shall resolve and validate every first-use plugin selection before it
  creates the task or any repository. One failed selection shall not leave a
  partial task or a partially registered repository set.
- **AC-PLUGINS-REPOSITORY-TASK-CREATION-001.7:** Existing workspace repository
  IDs, built-in provider URLs, and authorized plugin Host `Tasks.Create` calls
  shall keep their current resolution paths. A retry with an already-settled
  external task ID shall return the existing task without invoking a plugin.
- **AC-PLUGINS-REPOSITORY-TASK-CREATION-001.8:** The native task dialog shall
  keep the user's input open and show the bounded provider-resolution error.
  It shall not show plugin secrets, raw authenticated URLs, or unrestricted
  upstream error text.
- **AC-PLUGINS-REPOSITORY-TASK-CREATION-001.9:** Desktop and phone users shall
  have the same repository selection, branch selection, submit, success, and
  failure capabilities through the shared native task dialog.
- **AC-PLUGINS-REPOSITORY-TASK-CREATION-001.10:** When the native task dialog
  rechecks remote URLs after provider registration, replacement, or removal,
  every previously cached URL in the same dialog and workspace shall be
  evaluated using the current provider availability, regardless of URL order.
  This includes URLs previously resolved successfully, failed, empty, or
  unsupported. Branch choices and inspected repository or pull-request data
  shall recover for every newly supported URL without re-entering it.
- **AC-PLUGINS-REPOSITORY-TASK-CREATION-001.11:** Once that recheck begins,
  results from requests made under the previous provider availability shall
  neither replace current URL results nor suppress their loading. Replacement
  shall use the new provider's results; removal shall stop exposing obsolete
  provider results through URL resolution and use the existing built-in or
  unsupported-URL behavior.
- **AC-PLUGINS-REPOSITORY-TASK-CREATION-001.12:** Repeated or concurrent checks
  of the same trimmed URL under an unchanged registry version shall share
  one resolution attempt, including a settled error or empty result. Explicit
  retry shall permit a fresh attempt. Results shall remain isolated between
  dialogs and workspaces, including a workspace change with requests pending.
- **AC-PLUGINS-REPOSITORY-TASK-CREATION-001.13:** When a task names a plugin
  provider repository whose checkout lies inside a Kandev task worktree, the
  provider repository Kandev uses instead shall keep the original's clone URL
  with its provider host, owner, and name, so the owning plugin can verify the
  Git credential request against it. When Kandev reuses an earlier replacement
  that has no clone URL, it shall record the original's clone URL on it, and it
  shall never replace a clone URL the replacement already has.

### REQ-PLUGINS-REPOSITORY-TASK-CREATION-002: Opt-In HTTP Plugin Repository Transport

**Intent:** Let operators connect self-hosted intranet repository-provider
plugins (such as Forgejo or Gitea) over plain HTTP only after an explicit
admin opt-in, while preserving HTTPS as the default and enforcing exact-origin
and exact-scheme credential boundaries.

**User story:** As an instance administrator running a self-hosted code host on
an internal HTTP network, I want to explicitly opt a repository-provider plugin
into HTTP clone URLs with clear security warnings, so that users can register
and work on internal HTTP repositories without weakening HTTPS defaults for
other providers.

#### Acceptance criteria

- **AC-PLUGINS-REPOSITORY-TASK-CREATION-002.1:** By default, Kandev shall
  reject plugin repository descriptors whose `provider_host` or `clone_url`
  uses `http://` across inspection, bare URL discovery, plugin Host
  `Tasks.Create`, trusted-descriptor resolution, clone URL repair, initial
  clone/refresh, and managed Git credential issuance. Existing HTTPS plugin
  behavior shall remain unchanged.
- **AC-PLUGINS-REPOSITORY-TASK-CREATION-002.2:** When a plugin returns an
  otherwise valid, credential-free, exact-origin `http://` repository
  descriptor while insecure HTTP is disabled for that plugin, Kandev shall
  return the dedicated error code `repository_selection_insecure_http` across
  HTTP, WebSocket, and MCP surfaces (including task creation, workspace remote
  repository registration, add-workspace-sources, and same-identity clone URL
  repair), without echoing URLs, plugin response bodies, or secrets. Every
  rendered web surface that handles repository selection failures shall map
  `repository_selection_insecure_http` through i18next to a localized,
  actionable message explaining that the plugin repository requires HTTPS
  unless insecure HTTP is enabled for that plugin in Settings > Plugins.
  Malformed, credentialed, or origin-mismatched HTTP descriptors shall still
  fail with `repository_selection_invalid`.
- **AC-PLUGINS-REPOSITORY-TASK-CREATION-002.3:** Installed plugins that declare
  at least one `repository_providers` entry shall expose a host-managed,
  admin-only `allow_insecure_http` opt-in setting that defaults to `false`,
  persists across restarts and in-place upgrades (while `repository_providers`
  remains declared), and is removed on uninstall. Non-admin users and plugins
  without `repository_providers` shall not be able to enable it.
- **AC-PLUGINS-REPOSITORY-TASK-CREATION-002.4:** On desktop and phone, the
  plugin detail settings surface (`Settings > Plugins > <plugin>`) shall show
  the `allow_insecure_http` toggle to administrators for repository-provider
  plugins alongside an explicit warning that Git credentials will be sent in
  cleartext over HTTP and recommending a TLS reverse proxy for production.
  Non-admin users and plugins without `repository_providers` shall not see this
  control.
- **AC-PLUGINS-REPOSITORY-TASK-CREATION-002.5:** When `allow_insecure_http` is
  enabled for the active manifest owner of a provider, Kandev shall accept an
  `http://` `provider_host` and `clone_url` across `repositories.inspect`, bare
  URL discovery, plugin Host `Tasks.Create`, remote repository registration,
  task creation, and same-identity clone URL repair if and only if both URLs
  are credential-free, contain no query or fragment, pass raw-authority safety
  checks, and share an identical canonical `scheme://host[:port]` origin.
  Explicit default ports (`:80` for `http`, `:443` for `https`) shall normalize
  to the bare host so `http://host:80` equals `http://host` and matches Git
  credential host matching; non-default ports (such as `http://host:3000`,
  `http://host:443`, and `https://host:80`) shall remain distinct and require
  an exact match. Built-in GitHub shall remain HTTPS-only regardless of any
  plugin setting.
- **AC-PLUGINS-REPOSITORY-TASK-CREATION-002.6:** Remote repository registration
  and first-use task creation for an opted-in HTTP plugin repository shall
  persist the verified provider identity, `http://` `provider_host`, and exact
  `http://` `clone_url` unchanged.
- **AC-PLUGINS-REPOSITORY-TASK-CREATION-002.7:** Initial clone, strict worktree
  refresh, task execution, fetch, and push for an opted-in HTTP plugin
  repository shall issue and redeem plugin Git credentials scoped strictly to
  the exact `http://` scheme, host, port, and canonical repository path. No
  credential shall be issued or redeemed for a mismatched scheme (HTTPS for an
  HTTP lease or HTTP for an HTTPS lease), host, port, or path.
- **AC-PLUGINS-REPOSITORY-TASK-CREATION-002.8:** Managed Git credential helper
  configuration and protocol matching shall work across every executor that
  supports plugin-provided repositories (Worktree, Local, Docker, SSH/remote,
  Kubernetes, Sprites, and plugin executors), without weakening the requirement
  that non-local executors contact Kandev's credential broker over HTTPS.
- **AC-PLUGINS-REPOSITORY-TASK-CREATION-002.9:** Disabling
  `allow_insecure_http` on a plugin shall immediately revoke all active
  `http`-scheme Git credential leases for that plugin's declared providers
  without revoking active `https`-scheme leases, and shall cause subsequent
  HTTP initial clones, refreshes, lease issuances, redemptions, and capability
  reissues for those providers (including from already-running sessions) to
  fail closed, while leaving HTTPS repositories for that provider unaffected.
- **AC-PLUGINS-REPOSITORY-TASK-CREATION-002.10:** Public documentation for both
  operators (`docs/public/plugins.md`) and plugin authors
  (`docs/public/plugins-authoring.md`, `docs/public/plugins-manifest.md`) shall
  document the `Allow insecure HTTP` plugin setting, state that plugin
  repository clone URLs require HTTPS by default (HTTP is API-only unless the
  administrator enables insecure HTTP on the plugin), warn that credentials
  travel in cleartext over HTTP, and recommend a TLS reverse proxy for
  production.

## Out of scope

- Making every task-create write fully transactional after provider resolution.
- Adding a separate repository-registration wizard.
- Trusting a browser descriptor when the inspect action is unavailable.
- Changing built-in GitHub, GitLab, or Azure DevOps URL parsing.
- Changing how a plugin authenticates to its external code host.
- Global cache freshness across browser tabs or unrelated workspaces.
- Automatically rewriting committed repository selections after provider removal.
- Supporting `http://` in built-in GitHub/GitLab-only `RemoteContribution` bindings (`internal/task/models/remote_contribution.go`) or comparison-target reconciliation (`internal/task/service/service_comparison_target.go`), which are not currently used by plugin repository providers.

## System design

- [Plugin Repository Task Creation System Design](../system-design/repository-provider-task-creation.md)
- [Bare URL discovery requirements](repository-url-discovery.md) extend this flow when the caller has no provider hint.
