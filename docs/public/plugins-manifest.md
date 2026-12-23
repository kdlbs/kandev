---
title: "Plugin Manifest Reference"
description: "Complete field-by-field reference for a kandev plugin's manifest.yaml, including the full event-subscription vocabulary."
status: experimental
---

# Plugin Manifest Reference

`manifest.yaml` is the authoritative description of a plugin: identity,
runtime executables, capabilities, webhooks, agent tools, config schema, and
optional native UI or isolated web apps. Kandev parses and validates it
**before any plugin code runs**. See [Authoring a plugin](plugins-authoring.md)
for the build workflow and [Plugins](plugins.md) for install and operation.

## Quick path

1. Start from the annotated example.
2. Set identity, version, and either a runtime executable or `ui.web_apps`.
   Add only the capabilities the plugin needs.
3. Add config, webhooks, events, or UI fields only when the plugin uses them.
4. Validate the manifest before packaging.

## Annotated example

```yaml
id: "kandev-plugin-slack" # ^[a-z0-9][a-z0-9._-]*$
api_version: 2 # use 1 or 2; v2 is recommended for new packages
version: "1.0.0"
display_name: "Slack Notifications"
description: "Post to Slack on task events, relay messages to agents"
author: "kandev"
categories: ["connector"] # connector | automation | tools | analytics
repo_url: "https://github.com/kdlbs/kandev-plugin-slack" # optional; "Repo" link in Settings > Plugins

runtime:
  type: binary # only supported value today
  executables:
    linux-amd64: server/plugin-linux-amd64
    linux-arm64: server/plugin-linux-arm64
    darwin-amd64: server/plugin-darwin-amd64
    darwin-arm64: server/plugin-darwin-arm64
    windows-amd64:
      server/plugin-windows-amd64.exe
      # any subset; the host's <goos>-<goarch> key
      # is required at install time
min_kandev_version: "0.91.1" # required by api_read:messages or admin actions

capabilities:
  events: ["task.created", "task.state_changed", "agent.completed"]
  api_read: ["tasks", "agent_profiles"] # gates the Host data-reader RPCs
  api_write: ["tasks", "messages"] # gates Host task and message writes
  state: true
  secrets: true
  agent_invoke: true # gates Host.InvokeUtilityAgent
  agent_conversation: true # gates managed AgentConversations Ensure/Dispatch/Delete
  auth: true # gates external (OIDC/SAML) login; see ADR 0050
  user_state: true # gates host.storage (per-user browser storage)

webhooks:
  - key: "slack-events"
    description: "Slack Events API webhook"
    method: "POST" # informational only, not enforced
    access: public # public (default) or authenticated
    max_body_bytes: 4194304 # public maximum 4 MiB; authenticated maximum 16 MiB

actions: # authenticated manifest-declared actions; some are backend-invoked
  - key: "connection.save"
    scope: "workspace" # workspace | task | repository
    access: admin # authenticated (default) | admin
    max_body_bytes: 65536 # 1 through 1048576
  - key: "repositories.inspect"
    scope: "workspace"
    max_body_bytes: 16384
  - key: "repositories.branches"
    scope: "workspace"
    max_body_bytes: 16384

repository_providers: ["acme"] # optional provider ids owned while active
reference_sources: # optional dynamic composer sources
  - source: "acme-pull-requests"
    provider: "acme"
    kind: "pull_request"
    display_name: "Acme pull requests"
    kind_label: "Pull request"

auth_providers: # login buttons (needs capabilities.auth)
  - id: "google"
    display_name: "Google"
    initiate: "login-start" # names a webhook key above; the button navigates there

config_schema:
  type: object
  properties:
    bot_token:
      {
        type: string,
        secret: true,
        title: "Bot Token",
        description: "Slack bot OAuth token",
      }
    default_channel:
      { type: string, description: "Default channel for notifications" }
    notify_on_task_created: { type: boolean, default: true }
    agent_profile:
      {
        type: string,
        format: agent-profile,
        title: "Utility agent profile",
        description: "Optional profile used for plugin LLM calls",
      }
  required: ["bot_token", "default_channel"]

agent_tools:
  - name: add_tag
    description: Add an existing tag to the current task.
    surfaces: [kanban-task]
    input_schema:
      type: object
      properties:
        tag_id: { type: string }
      required: [tag_id]
      additionalProperties: false
    output_schema:
      type: object
      properties:
        task_id: { type: string }
      required: [task_id]
      additionalProperties: false
    annotations:
      read_only_hint: false
      destructive_hint: false
      idempotent_hint: true

Automation tools use the same declaration with `surfaces: [automation]`. They
do not require `managed_agent_tools`; the workspace owner approves exact tools
per private automation, and the approval expires when the plugin installation or
configuration changes.

ui: # optional native frontend plugin
  bundle: "/ui/bundle.js" # root-relative
  styles: ["/ui/plugin.css"] # optional, root-relative
  keybindings: # optional, requires ui.bundle
    - id: "open-panel" # plugin-local: ^[a-z0-9][a-z0-9-]*$
      default: "mod+shift+j" # combo grammar, see field reference
      description: "Open the Acme panel"
      allow_in_editor: false # optional; true lets it fire while typing
```

An instance read sets `invocation_scope: instance` and may opt into
`coordinator` and `external` contexts:

```yaml
agent_tools:
  - name: get_provider_usage
    description: Read the cached instance-wide provider usage snapshot.
    surfaces: [kanban-task, office-task, automation, coordinator, external]
    invocation_scope: instance
    input_schema:
      type: object
      properties: {}
      additionalProperties: false
    annotations:
      read_only_hint: true
      destructive_hint: false
      idempotent_hint: true
```

A declaration that names `coordinator` must use `invocation_scope: instance`.
A declaration that names `external` must use `invocation_scope: instance` or
`workspace`. Both surfaces require `annotations.read_only_hint: true`.
Configuration surfaces remain unsupported. External instance reads carry no
task, session, or workspace identity. Coordinator calls require an exact
version-2 conversation binding; a phase-1 or version-1 binding grants no
plugin reads.

A workspace read sets `invocation_scope: workspace` and may use the
`external`, `kanban-task`, and `office-task` surfaces:

```yaml
agent_tools:
  - name: read_workspace_settings
    description: Read one workspace's settings.
    surfaces: [kanban-task, external]
    invocation_scope: workspace
    input_schema:
      type: object
      properties:
        key: { type: string }
    annotations:
      read_only_hint: true
```

Workspace declarations cannot use `automation`, `coordinator`, or
`managed-conversation`. A declaration that names `external` must set
`annotations.read_only_hint: true`, and its `input_schema` must have a
top-level `type: object`. The host reserves the top-level input property
`kandev_workspace_id`; a declaration that uses it is rejected at install.

On the external surface, Kandev adds `kandev_workspace_id` as a required string
argument. Clients discover IDs with the `list_workspaces_kandev` tool. Kandev
checks the caller's current workspace read permission on every call, removes
the argument before dispatch, and passes only the verified workspace ID to the
plugin. Task-backed calls use the execution workspace and do not advertise the
argument. Set `min_kandev_version: "0.100.0"` or later for a workspace
declaration.

## Isolated web applications

An isolated web application is a packaged static app that Kandev loads in a
sandboxed iframe. It does not need a backend executable. The package uses the
relative `./_kandev/v1` protocol and does not receive an injected JavaScript
API.

```yaml
id: "acme-task-board"
api_version: 2
version: "0.1.0"
display_name: "Acme Task Board"
description: "A task board for Kandev canvases"
author: "Acme"

ui:
  web_apps:
    - key: main
      title: Task board
      entry: ui/index.html
      placements: [task-canvas, workspace-canvas]
      network_origins: [https://api.example.com]
```

The package contains the declared entry document and its static files:

```text
acme-task-board-0.1.0.tar.gz
├── manifest.yaml
└── ui/
    ├── index.html
    ├── app.js
    └── styles.css
```

Omit `runtime`, `base_url`, and `endpoints` for a static web-app package. A
package can declare both `runtime.type: binary` and `ui.web_apps` when its web
app needs a managed backend. Use [Authoring a plugin](plugins-authoring.md#build-an-isolated-web-application)
for a complete authoring path.

## Notification content formatters

This additive extension is under development and is not present in published
SDK `0.1.0`. A plugin must validate the supporting host/SDK pair before release;
the SDK-wide minimum host version alone does not prove formatter support.

```yaml
notification_formatters:
  - key: text
    contract_version: 1
    provider_types: [apprise]
    management_actions: [content.prepare]
actions:
  - key: content.prepare
    scope: notification_provider
    max_body_bytes: 131072
```

The formatter key must be unique, the contract version must be `1`, and
`runtime.type` must be `binary`. Supported provider types are `apprise`,
`webhook`, `webpush`, `system`, and `local`. Every management action must be
declared with `scope: notification_provider` and a body cap of at most 128 KiB;
every action with that scope must belong to a formatter declaration. The host
also caps the complete formatter management request at 128 KiB, its response at
512 KiB, and its lifetime at five seconds.

The host authorizes provider ownership and exact candidate/active installation
and binding context. The formatter may prepare immutable text configuration but
cannot select itself, change subscriptions, read receiver credentials, or send
notifications through this extension. See the
[browser and Go formatter contract](../plans/plugins/PLUGIN-API.md#notification-content-formatters)
for the management envelope, owner-isolated editor slot, activation CAS,
preview, cancellation, and whole-pair fallback rules.

## Field reference

> **Security:** `capabilities.auth` lets a plugin assert external login identities. Grant it only to trusted plugins whose identity provider verifies email ownership; a spoofed email claim can take over an account.

### Repository provider transport

A plugin that declares `repository_providers` uses HTTPS clone URLs by default.
Kandev rejects `http://` repository descriptors unless an instance
administrator enables **Allow insecure HTTP clone URLs** for the installed
plugin at **Settings > Plugins > `<plugin>`**. The setting is administrator-only,
defaults off, and appears only for installed plugins that declare
`repository_providers`. It is host-managed, not a `manifest.yaml` field.

When enabled, Kandev accepts `http://` `provider_host` and `clone_url` values
from that plugin only when both are credential-free, contain no query or
fragment, and share the same exact `scheme://host[:port]` origin. Schemeless
hosts still default to HTTPS, SSH remotes are never rewritten to HTTP, and
built-in GitHub remains HTTPS-only.

**Security warning:** Git credentials and access tokens travel in cleartext
over HTTP. Use a TLS reverse proxy for production. Disabling the setting fails
closed immediately: Kandev revokes active HTTP credential leases and rejects
later HTTP clones, refreshes, and credential requests. HTTPS repositories are
unaffected.


<details>
<summary>Complete field reference and validation rules</summary>

| Field                              | Required                             | Type                                  | Notes                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                            |
| ---------------------------------- | ------------------------------------ | ------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `id`                               | yes                                  | string                                | Must match `^[a-z0-9][a-z0-9._-]*$` (lowercase alphanumeric, dots, underscores, hyphens; must start with a lowercase alphanumeric). Directory name under `~/.kandev/plugins/`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   |
| `api_version`                      | yes                                  | int                                   | Supported values are `1` and `2`. Version 1 keeps the legacy public default for omitted webhook access. Version 2 uses authenticated access for omitted webhook access.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          |
| `version`                          | yes                                  | string                                | Free-form; used as the version directory name (`~/.kandev/plugins/<id>/<version>/`).                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             |
| `display_name`                     | no                                   | string                                | Shown in Settings > Plugins.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| `description`                      | no                                   | string                                | Shown in Settings > Plugins.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| `author`                           | no                                   | string                                | Free-form.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| `categories`                       | no                                   | string[]                              | Each entry must be one of `connector`, `automation`, `tools`, `analytics`. Unknown values are rejected.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          |
| `icon`                             | no                                   | string                                | Package-relative path (e.g. `icon.svg`) to an image the package ships, rendered on the [marketplace](plugins-marketplace.md) card and in plugin lists. The registry index-build resolves it to an absolute `icon_url`; for an installed plugin it is served from the extracted package. Omit it and the card falls back to a letter tile.                                                                                                                                                                                                                                                                                                                                        |
| `repo_url`                         | no                                   | string                                | Absolute `http(s)` URL to the plugin's source repository. Rendered as a "Repo" link in Settings > Plugins (both the installed list and the plugin detail). Any other scheme (e.g. `javascript:`) is rejected at registration. Distinct from the marketplace card's `repo_url`, which the registry derives from `plugins.yaml`; declare this in the manifest so sideloaded and directly-installed plugins also carry the link.                                                                                                                                                                                                                                                    |
| `runtime.type`                     | conditionally                        | string                                | `"binary"` is the only supported value. Setting it (vs. leaving it empty) makes the manifest **runtime-managed**; see "Managed vs. legacy" below.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                |
| `runtime.executables`              | required when `runtime.type: binary` | map\<string,string\>                  | Key is `<goos>-<goarch>` (e.g. `linux-amd64`, `darwin-arm64`, `windows-amd64`); value is a clean, package-relative path under `server/` (no leading `/`, no `..` segments). At least one entry required; the running host's key must be present at install time. Windows values end in `.exe`.                                                                                                                                                                                                                                                                                                                                                                                   |
| `min_kandev_version`               | conditionally                        | string                                | Lowest released Kandev version this plugin supports. A manifest declaring `capabilities.api_read: messages` (for Go `Messages().List` or the browser conversation facade) must set at least `0.91.1`; `access: admin` actions have the same floor. A manifest declaring `agent_tools[].invocation_scope: workspace` must set at least `0.100.0`, and the `coordinator`/`external` surfaces require at least `0.99.0`. A manifest declaring `source_issue_providers` must set at least `0.106.0`. One capability-aware validator enforces missing, malformed, and lower values at manifest/archive/install/boot boundaries in stamped, development, and E2E builds; equal or higher values pass. Release values use up to three dotted numeric segments (`0.78.0`) and may have a leading `v`. |
| `capabilities.events`              | no                                   | string[]                              | Bus subjects (or wildcard patterns) this plugin subscribes to. See "Event subscription vocabulary" below.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| `capabilities.api_read`            | no                                   | string[]                              | Gates the Host data API's read-only accessors and exact query resources. Entries include `tasks`, `sessions`, `messages`, `interactions`, `workspaces`, `workflows`, `agent_profiles`, `executor_profiles`, `repositories`, `managed_agent_conversations`, `automations`, `task_inbox`, `task_directives`, `task_relations`, `task_transitions`, `change_requests`, `source_issues`, `usage`, and `session_turns`. Calling a matching accessor or exact manager without its resource declared returns gRPC `PermissionDenied`. See "Host data API resource vocabulary" below. |
| `capabilities.api_write`           | no                                   | string[]                              | Gates Host writes independently of `api_read`. `tasks` permits `Host.Tasks().Create` and `.Update`; `messages` permits `Host.Messages().Send`; `workspaces`, `workflows`, and `repositories` permit their typed exact administration calls when the matching Host v2 workspace grant is active. `execution` permits exact run, stop, turn cancellation, recovery, mode, and pending-transition commands when separately approved for a workspace; `interactions` permits exact permission and clarification responses only with a Host-issued human response receipt; `human_responses` permits account linking and, when separately approved for a workspace, receipts for the linked Kandev user; `managed_agent_conversations` permits exact lifecycle and input writes when separately approved for a workspace; `automations` permits exact managed-conversation schedule operations when separately approved for a workspace; `source_issues` permits linked issue comments and transitions through native workspace credentials or an owning tracker plugin when separately approved for a workspace; `source_issue_worklogs` permits session worklogs through the same approval model; `managed_agent_tools` permits the managed agent-tool surface when separately approved for a workspace. Undeclared writes return gRPC `PermissionDenied`. |
| `capabilities.state`               | no                                   | bool                                  | Gates `Host.GetState`/`SetState`/`DeleteState`/`ListState`. Calling any of them without this set to `true` returns gRPC `PermissionDenied`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      |
| `capabilities.secrets`             | no                                   | bool                                  | Gates `Host.RevealSecret`/`GetSecret`/`SetSecret`/`DeleteSecret`. Calling any of them without this set to `true` returns gRPC `PermissionDenied`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                |
| `capabilities.agent_invoke`        | no                                   | bool                                  | Gates `Host.InvokeUtilityAgent`, a one-shot completion. No options, or an empty `UtilityAgentOptions.ProfileID`, uses the current default profile from Settings > Utility Agents. A non-empty profile ID selects that exact eligible global, enabled, non-CLI profile whose agent supports sessionless inference. The host does not read plugin configuration or utility-agent records for selection. Calling without this capability returns gRPC `PermissionDenied`; a missing, deleted, disabled, CLI-passthrough, workspace-scoped, or non-inference explicit profile returns gRPC `FailedPrecondition` without fallback. See [explicit plugin utility selection](../decisions/2026-09-14-explicit-plugin-utility-selection.md). |
| `capabilities.agent_conversation`  | no                                   | bool                                  | Gates the optional `pluginsdk.AgentConversations(host)` manager. `Ensure` creates or repairs a hidden ephemeral task/session for one `(plugin, workspace, conversation key)`, `Dispatch` sends an idempotent prompt, and `Delete` removes the matching plugin-owned conversation. Calls without this capability return gRPC `PermissionDenied`.                                                                                                                                                                                                                                                                                                                                   |
| `capabilities.auth`                | no                                   | bool                                  | Lets the plugin log a visitor in against an external IdP (OIDC/SAML). Its webhook validates the token, then asserts the identity to Kandev via the `X-Kandev-Auth-Login` response header (`{provider, subject, email, display_name}`); Kandev mints the session and sets the cookie, so the plugin never sees the token. Requires authentication enabled; new users are provisioned as members, and Kandev never creates an admin nor auto-links to an existing admin account. **You MUST only assert an email the IdP verified as owned by the subject; a spoofed email claim is account takeover.** Highest-privilege capability; grant only to trusted plugins. See ADR 0050. |
| `capabilities.user_state`          | no                                   | bool                                  | Gates `host.storage` (`get`/`set`/`delete`/`list`/`subscribe`), the authenticated per-user browser storage surface at `/api/plugins/{id}/user-state/...`. Unlike `capabilities.state` (the gRPC `Host.SetState` family, written by the plugin's own backend), this is reachable directly from the plugin's frontend bundle with no Go backend required; every read/write is scoped to the calling user. Calling the route without this capability returns `403`. See [Authoring a plugin](plugins-authoring.md) and the per-user-plugin-storage decision record.                                                                                                                 |
| `capabilities.executor_provider`   | required with `executor_providers` | bool                                  | Enables the optional remote executor provider contract. Requires `runtime.type: binary` and at least one `executor_providers` declaration. Kandev exposes providers from active, compatible plugins whose processes implement the complete contract. Disabled, incompatible, or unavailable providers cannot accept new operations.                                                                                                                                                                                                                                                                                                    |
| `webhooks[].key`                   | yes                                  | string                                | Must be unique within the manifest. Used in the relay path `POST /api/plugins/{id}/webhooks/{key}`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              |
| `webhooks[].description`           | no                                   | string                                | Free-form.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| `webhooks[].method`                | no                                   | string                                | **Informational only**: kandev does not validate or enforce the inbound HTTP method against this value.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          |
| `webhooks[].access`                | no                                   | string                                | `public` (default) allows anonymous callers; `authenticated` requires a Kandev identity. Cookie-authenticated browser calls remain subject to Kandev's same-origin policy.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| `webhooks[].max_body_bytes`        | no                                   | int                                   | Request-body limit for this key. Defaults to 4 MiB. Public webhooks cannot exceed 4 MiB; authenticated webhooks can request up to 16 MiB. Plugins using this field should declare the first supporting `min_kandev_version`.                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| `notification_formatters[]` | no | object[] | Optional content-only extensions; requires managed binary runtime. See Notification content formatters above. |
| `notification_formatters[].key` | yes\* | string | Unique formatter key, using the action-key vocabulary. |
| `notification_formatters[].contract_version` | yes\* | int | Must be `1`. |
| `notification_formatters[].provider_types` | yes\* | string[] | Nonempty subset of `apprise`, `webhook`, `webpush`, `system`, and `local`. |
| `notification_formatters[].management_actions` | no | string[] | Explicit action keys with `scope: notification_provider` and body cap at most 128 KiB. |
| `actions[]`                        | no                                   | object[]                              | Authenticated, manifest-declared browser actions. They are distinct from public webhooks: the host validates the action key, limits the JSON body, authorizes the declared resource, and passes only a verified context to the plugin.                                                                                                                                                                                                                                                                                                                                                                                                                                           |
| `actions[].key`                    | yes\*                                | string                                | Unique non-empty action key, used at `POST /api/plugins/{id}/actions/{key}`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| `actions[].scope`                  | yes\*                                | `workspace` \| `task` \| `repository` \| `notification_provider` | Resource selector the host authorizes. Notification provider actions require an owning formatter declaration and the exact management context above. A task-scoped invocation may additionally name one repository attached to that verified task. Use the canonical field name `scope`; `resource_scope` is only a legacy read-compatibility spelling and must not be authored. |
| `actions[].access`                 | no                                   | `authenticated` \| `admin`            | Defaults to `authenticated`. `admin` is enforced before the action envelope is read and requires `min_kandev_version: "0.91.1"` or later so older hosts cannot silently treat it as authenticated.                                                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| `actions[].max_body_bytes`         | yes\*                                | int                                   | Maximum size of the decoded untrusted `body`, from 1 through 1,048,576 bytes. The whole HTTP envelope has a slightly larger hard cap.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                            |
| `actions[].live_usage_source` | no | bool | Opts a task action with `api_read: session_usage` into verified live transcript context when Usage History is off and a session is selected. Defaults to false. |
| `sidebar_groupings[]` | no | object[] | Complete saved-sidebar providers, independent of `ui.bundle`. At most 16; requires `min_kandev_version` at least `0.103.0` (unreleased). |
| `sidebar_groupings[].id` | yes\* | string | Unique plugin-local ID matching the manifest ID grammar, at most 128 bytes. The plugin ID must also be at most 128 bytes when declaring a grouping. Saved identity is `plugin:<plugin-id>:<id>`. |
| `sidebar_groupings[].label` | yes\* | string | Nonblank UTF-8 selector label, at most 256 bytes. |
| `sidebar_groupings[].label_key` | no | string | Optional translation key, at most 256 bytes; `label` is the fallback. |
| `sidebar_groupings[].action` | yes\* | string | Names a declared workspace-scoped action with authenticated access, not an admin action or public webhook. See [complete saved-sidebar groupings](plugins-authoring.md#complete-saved-sidebar-groupings) for the bounded snapshot contract. |
| `repository_providers`             | no                                   | string[]                              | Provider IDs this plugin owns while active. An active provider can register native repository discovery/URL inspection and may supply transient Git credentials. Native first-use task creation requires a workspace-scoped `repositories.inspect` action; Kandev invokes the active owner on the server and validates its descriptor before persistence. Plugin-originated task creation must use the authenticated plugin task-create path so the plugin reauthorizes the descriptor before Host Tasks.Create. Duplicate ownership is rejected.                                                                                                                                |
| `source_issue_providers`           | no                                   | string[]                              | Tracker provider IDs this plugin owns while active. Each ID is a lowercase identifier of at most 64 characters. `jira` and `linear` are reserved for the native integrations, and duplicate active ownership is rejected. Requires `runtime.type: binary`, `capabilities.api_read: ["source_issues"]`, `capabilities.api_write: ["source_issues"]`, and `min_kandev_version: "0.106.0"` or later. An owning plugin links a task to one of its issues with `LinkTaskSourceIssueExact`; the Host then dispatches capability reads, comments, transitions, and optional worklogs to that installation. See [source-issue providers](plugins-authoring.md#plugin-owned-source-issue-providers). |
| `executor_providers[]`             | no                                   | object[]                              | Declares a remote executor provider implemented by the complete optional Go SDK interface. Requires `capabilities.executor_provider: true` and `runtime.type: binary`. See "Remote executor providers" below.                                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| `executor_providers[].key`         | yes\*                                | string                                | Unique lowercase provider key, matching `^[a-z][a-z0-9_-]{0,63}$`. Kandev forms the provider identity as `plugin:<plugin-id>:<key>`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                  |
| `executor_providers[].display_name`| yes\*                                | string                                | Non-empty provider label, up to 100 characters.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   |
| `executor_providers[].description` | yes\*                                | string                                | Non-empty provider description, up to 1024 characters.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                            |
| `executor_providers[].contract_version` | yes\*                           | int                                   | Must be a contract version supported by the host. The current host supports version `1`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          |
| `executor_providers[].supported_state_versions` | yes\*                  | int[]                                 | One to sixteen unique positive state versions the plugin can read. The host uses these values when it checks whether an installed plugin can manage retained resources.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| `executor_providers[].profile_schema` | yes\*                              | object                                | Scalar-only object schema for provider profile fields. It supports `string`, `boolean`, `number`, and `integer` fields. String fields can use `secret: true`; secret values are delivered to provider operations and must not be persisted in resource state.                                                                                                                                                                                                                                                                                                                                                                                                                               |
| `executor_providers[].resource_state_schema` | yes\*                      | object                                | Scalar-only object schema for bounded, durable, non-secret provider state. Secret fields are not allowed.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          |
| `executor_providers[].capabilities` | yes\*                               | object                                | Declares `terminal`, `files`, `git`, `embedded_editor`, `preview`, `reattach`, and `retention`. Retention is `unknown`, `ephemeral`, `bounded`, or `persistent`; `bounded` requires `maximum_lifetime_seconds`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                          |
| `reference_sources[]`              | no                                   | object[]                              | Dynamic composer-reference source. Each entry declares `source`, `provider`, `kind`, `display_name`, and `kind_label`; `order` is optional. Candidate identity is not trusted: Kandev reauthorizes the canonical reference when it is submitted.                                                                                                                                                                                                                                                                                                                                                                                                                                 |
| `auth_providers[]`                 | no                                   | object[]                              | Login buttons this plugin contributes to the pre-auth login screen (needs `capabilities.auth`). Each is `{ id, display_name, initiate }`, where `initiate` names one of the plugin's `webhooks[].key` values; the button navigates to that webhook, which 302-redirects to the IdP. Surfaced anonymously in the boot payload as `auth.ssoProviders`.                                                                                                                                                                                                                                                                                                                             |
| `config_schema`                    | no                                   | object                                | JSON-Schema-like object driving the settings form at **Settings > Plugins > `<plugin>`** (`GET /api/plugins/{id}/config` and `PATCH /api/plugins/{id}`). See "Config schema validation and secret fields" below.                                                                                                                                                                                                                                                                                                                                                                                                                                                                 |
| `agent_tools`                      | no                                   | object[]                              | MCP tools implemented by the managed plugin's optional `AgentToolPlugin` SDK interface. Each declaration has a local `name`, `description`, `surfaces`, optional `invocation_scope`, required `input_schema`, optional `output_schema`, and optional MCP annotation hints. At most 16 tools are allowed.                                                                                                                                                                                                                                                                                                                                                                        |
| `agent_tools[].name`               | yes\*                                | string                                | Plugin-local name matching `^[a-z0-9][a-z0-9_]{0,31}$`. Kandev derives the global MCP name; authors cannot choose it.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                            |
| `agent_tools[].surfaces`           | yes\*                                | string[]                              | Any of `kanban-task`, `office-task`, `managed-conversation`, `automation`, `coordinator`, and `external`. Managed-conversation declarations also require `capabilities.api_write: [managed_agent_tools]`; the host exposes only per-instance selections. Automation declarations are opt-in: a workspace owner must select exact tools in a private automation editor and save, and plugin/config changes require reselection. Coordinator declarations are exposed only through an exact version-2 conversation binding and require `invocation_scope: instance`. External declarations are exposed only through the configured external MCP endpoint over its trusted in-process transport; endpoint authentication follows the deployment setting, and the call carries no task identity. `external` accepts `invocation_scope: instance` or `workspace`; `coordinator` and `external` require `read_only_hint: true`. Plugin tools are never exposed to `configuration` MCP surfaces. No agent provider currently passes the managed restriction gate, so managed turns fail before launch until provider evidence is added. |
| `agent_tools[].invocation_scope`   | no                                   | `task` \| `instance` \| `workspace`   | Defaults to `task`, preserving every existing declaration. `instance` marks a read that does not require task identity and may opt into the `coordinator` and `external` contexts. `workspace` marks a read that requires a host-verified workspace on `kanban-task`, `office-task`, or `external`; external calls advertise a required `kandev_workspace_id` argument and receive the verified ID. The scope does not grant Host capabilities or a workspace identity by itself. |
| `agent_tools[].input_schema`       | yes\*                                | object                                | Compiled object-root JSON Schema, at most 64 KiB serialized. Kandev rejects unknown top-level arguments before invoking the plugin.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              |
| `agent_tools[].output_schema`      | no                                   | object                                | Optional compiled object-root JSON Schema applied to structured plugin results.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                  |
| `agent_tools[].annotations`        | no                                   | object                                | MCP hints: `read_only_hint`, `destructive_hint`, `idempotent_hint`, and `open_world_hint`. Omitted values use conservative host defaults.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| `ui.bundle`                        | no                                   | string                                | Root-relative path (must start with `/`, e.g. `/ui/bundle.js`) to the plugin's native UI ES module, served at `GET /api/plugins/{id}/bundle`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                    |
| `ui.styles`                        | no                                   | string[]                              | Root-relative CSS paths (each must start with `/`), served at `GET /api/plugins/{id}/ui/*` and injected as `<link>` tags on load.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                |
| `ui.pages`                         | no                                   | object[]                              | Optional declarative metadata accepted by the manifest model. The current frontend does not render these entries; a native bundle registers its supported routes/nav/slots at runtime, so most plugins omit `ui.pages`.                                                                                                                                                                                                                                                                                                                                                                                                                                                          |
| `ui.pages[].key`                   | yes\*                                | string                                | Stable identifier for the page (\*required when a page entry is present).                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| `ui.pages[].title`                 | yes\*                                | string                                | Display title.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   |
| `ui.pages[].path`                  | yes\*                                | string                                | Route path for the page.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         |
| `ui.pages[].surface`               | yes\*                                | string                                | Metadata enum (`settings` · `task-panel` · `main-nav`) validated by the manifest parser. It is not a current frontend mount; use the registry hooks in the authoring guide.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      |
| `ui.web_apps`                      | no                                   | object[]                              | Packaged static web apps. Each entry declares one `key`, `title`, package-relative HTML `entry`, and one or more `placements`. Supported placements are `task-canvas` and `workspace-canvas`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                    |
| `ui.web_apps[].key`                | yes\*                                | string                                | Unique plugin-local key. It starts with a lowercase letter or digit, then uses lowercase letters, digits, `.`, `_`, or `-`, with a maximum length of 64 characters.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              |
| `ui.web_apps[].title`              | yes\*                                | string                                | Non-empty web-app title with a maximum length of 200 bytes.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      |
| `ui.web_apps[].entry`              | yes\*                                | string                                | Clean, package-relative path to the entry HTML document. It cannot start with `/` or contain a `..` path segment.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                |
| `ui.web_apps[].placements`         | yes\*                                | string[]                              | Non-empty list with no duplicates. Each value is `task-canvas` or `workspace-canvas`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                            |
| `ui.keybindings`                   | no                                   | object[]                              | Declares plugin keybindings bound at runtime via `registerKeybinding`. Requires `ui.bundle`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| `ui.keybindings[].id`              | yes\*                                | string                                | Stable, plugin-local slug (_required when a keybinding entry is present). Must match `^[a-z0-9][a-z0-9-]_$`and be unique within this plugin's own`ui.keybindings`list, not globally; the effective shortcut is namespaced`plugin:{pluginId}:{id}`.                                                                                                                                                                                                                                                                                                                                                                                                                               |
| `ui.keybindings[].default`         | yes\*                                | string                                | Default combo string. `+`-separated tokens: zero or more modifiers from `mod`, `ctrl`, `cmd`, `meta`, `alt`, `option`, `shift` (`mod` = ⌘ on macOS, Ctrl elsewhere) plus exactly one non-modifier key. `shift` may not combine with a digit or symbol key; the browser reports the shifted glyph for those keys, so the combo could never match.                                                                                                                                                                                                                                                                                                                                 |
| `ui.keybindings[].description`     | yes\*                                | string                                | Non-empty, human-readable label shown on the installed plugin's detail page at **Settings > Plugins > `<plugin>`**, where each user can configure a personal shortcut override.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                  |
| `ui.keybindings[].allow_in_editor` | no                                   | boolean                               | Lets this binding fire while an `input`, `textarea` or contenteditable holds focus. Defaults to `false`, so a plugin cannot shadow ordinary typing. Only accepted on a combo carrying a `ctrl`/`cmd`/`mod`/`alt` modifier; `shift` alone does not count. Kandev re-applies that requirement to the effective combo, so a user override that drops the modifier reverts to skip-while-typing behavior.                                                                                                                                                                                                                                                                            |

`ui.pages` is declarative manifest metadata only and is not currently rendered
by the frontend. A native bundle's runtime nav items, icons, routes, named
slots, and per-route title-bar chrome (`registerNavItem`, `registerRoute`, and
`registerComponent`) are the supported JS SDK surface with no corresponding
`manifest.yaml` field, see [Authoring a plugin](plugins-authoring.md).

`ui.web_apps` is the manifest surface for isolated static web apps. Kandev
owns the host label, placement, route, and canvas controls. The web app owns
the content inside its frame. It uses packaged scripts and styles, relative
Kandev protocol paths, and only the capabilities and network origins that the
host grants. Declare exact HTTPS origins in `network_origins` when the app
needs external network access. Paths, credentials, wildcards, query strings,
and fragments are rejected.

### Host version compatibility

Stamped Stable and published npm Nightly hosts enforce `min_kandev_version`
at install time. A Nightly is below the Stable release with the same numeric
core: `1.2.4-nightly.sha123456789abc` accepts a minimum of `1.2.3` but rejects
`1.2.4` or a newer minimum. Manifest minimums retain the stable numeric grammar
described above; prerelease minimums are not accepted.

Empty, development, git-describe, and unknown or malformed development host
versions retain their install-time comparison exemption. Independent manifest
validation, including capability-specific floors, still applies on those hosts.

Instance-read agent-tool contexts (`coordinator` and `external`) first appear
in release 0.99.0. A manifest that declares either surface must set
`min_kandev_version: "0.99.0"` or later.

Workspace-scoped agent tools first appear in release 0.100.0. A manifest that
declares `agent_tools[].invocation_scope: workspace` must set
`min_kandev_version: "0.100.0"` or later.

Complete saved-sidebar grouping declarations require
`min_kandev_version: "0.103.0"` or later. This is an unreleased compatibility
floor: Stable 0.102.0 does not support the contract. Coordinate publication with
a supporting Host release. Matching development hosts still validate the declared
minimum even when their own version comparison is exempt.

### Static web app network origins

`ui.web_apps[].network_origins` is optional. Each value must be an exact HTTPS
origin with no path, credentials, wildcard, query string, or fragment. Kandev
reviews each declared origin as a separate grant before the app can contact
it.

The runtime sets `form-action 'none'`, so packaged forms cannot submit to an
external origin. Requests to an approved `network_origins` value go directly
from the browser. The host tears down the app iframe immediately after a
release, grant, scope, archive, disable, or removal authority change, then
requires a fresh runtime binding before mounting it again.

### Portable canvas distribution metadata

A portable canvas adds a `distribution` block to the manifest. This block is
package metadata. It does not contain registry screenshots, repository
publication settings, credentials, or a live application URL.

```yaml
distribution:
  schema_version: 1
  kind: canvas
  license: MIT
  source_mode: static # static or project
```

The distribution validator requires one static web app with a
`workspace-canvas` placement, a compatible `min_kandev_version`, a license,
`README.md`, and generated `checksums.txt`. It rejects native UI, managed
backend, actions, webhooks, tools, repository providers, and other plugin
contributions in the same distribution. `static` source mode keeps only the
application package. `project` source mode also retains the bounded editable
project below `distribution/source/`, including its own manifest and README.

Registry preview images belong to `plugin-registry/plugins.yaml` or another
source's `index.json`. Do not add a `previews` field to `manifest.yaml`.

## Managed vs. legacy manifests

Setting `runtime.type: binary` makes a manifest **runtime-managed**: kandev
spawns and supervises the declared executable itself. A managed manifest
must **not** set `base_url` or an `endpoints` block (`health`/`events`/
`webhooks` paths on a remote service); those describe the old
remote/operator-hosted tier, and validation rejects a managed manifest that
sets them.

A manifest with an empty `runtime.type` still _parses_ as a legacy remote
manifest (with `base_url`/`endpoints` instead) and passes
`manifest.Validate()` on its own, but the **installer** rejects it: `pkgtar
.Install` requires `manifest.IsManaged()` to be true (`runtime.type:
binary`), so a legacy manifest can never actually be installed via `POST
/api/plugins/install` or a filesystem sideload. The remote tier is
effectively removed in practice, even though the manifest schema still
recognizes its shape.

## Remote executor providers

A managed plugin declares each provider in `executor_providers`. Provider keys
are unique within a plugin. The full provider identity is
`plugin:<plugin-id>:<key>`. The host currently supports contract version `1`.
The plugin must implement all seven provider RPCs; a partial implementation is
not available for profile creation or task launch.

```yaml
runtime:
  type: binary
  executables:
    linux-amd64: server/plugin-linux-amd64

capabilities:
  executor_provider: true

executor_providers:
  - key: remote-sandbox
    display_name: Remote Sandbox
    description: Remote Linux environments for isolated sessions.
    contract_version: 1
    supported_state_versions: [1]
    profile_schema:
      type: object
      required: [region]
      properties:
        region:
          type: string
          title: Region
        credential:
          type: string
          title: Provider credential
          secret: true
    resource_state_schema:
      type: object
      additionalProperties: false
      properties:
        instance_id:
          type: string
    capabilities:
      terminal: true
      files: true
      git: true
      embedded_editor: true
      preview: true
      reattach: true
      retention: bounded
      maximum_lifetime_seconds: 28800
```

`profile_schema` accepts one to 64 scalar fields. The resource-state schema
uses the same field types, cannot declare secrets, and must set
`additionalProperties: false`. The host persists only fields declared by that
schema, after validating required fields, scalar types, enum membership, and
numeric bounds. Numeric bounds are allowed only on `number` and `integer`
fields, must be finite numbers, and `minimum` cannot exceed `maximum`. Each
schema is limited to 64 KiB. State versions must be unique positive integers.
The manifest can declare at most 16 providers.

Profile schema fields (not the resource-state schema) can also set `default`,
`minLength`, `maxLength`, and `pattern` on `string` fields (`default` also
applies to the other scalar types). Lengths count Unicode code points. A
`pattern` is an RE2 expression that must match the whole value. The host
applies a default when the stored value is absent and reports a failed
check as a field error with the code `too_short`, `too_long`, or
`pattern_mismatch`. A provider that declares host capabilities also receives
typed values and secret store IDs, and its profile (public config plus secret
IDs) is limited to 4096 bytes.

A provider opts in to newer host behavior with `requires_host_capabilities`, a
list of `{name, version}` entries from the host capability registry. The host
records the negotiated set, as `name@version`, when it admits an environment,
and later attach, recovery, and cleanup follow that record instead of the
installed manifest. A provider response that carries a field belonging to a
capability the provider did not declare is rejected with `conflict`.

With `workspace_descriptor`, every provision and attach response must carry a
`workspace_path` and `workspace_identity`. The path is validated against the
environment platform (an absolute POSIX path for Linux and macOS, a
drive-letter path for Windows) and is never read or created on the backend host.
The identity is 1 to 128 characters from `[A-Za-z0-9._:-]`. The host records the
pair before first use and rejects any later response that changes it. Two
active environments of one installation cannot share a normalized path or an
identity. Without the capability the workspace path stays `/workspace`.

With `destroy_checkpoints`, a provider can call `CheckpointExecutorResource`
while Kandev holds a cleanup or recovery claim for its environment. A cleanup
claim accepts only the phase `cleanup_progress` and a recovery claim only
`recovery_progress`. Every such call carries a `sequence` of at least 1 that
rises with each call for that claim. Repeating the last sequence with the same
payload succeeds without a write; a lower sequence or a different payload at the
same sequence is `conflict`, a missing sequence or a phase of the other claim
kind is `invalid_config`, and a call that names no active claim is `not_found`.
Kandev treats an environment as absent only when the provider confirms absence
and at least one checkpoint of that claim was stored, so a provider must
checkpoint before it reports `confirmed_absent`.

With `drain_receipt`, Kandev seals and drains the agent runtime before it asks
the provider to destroy an environment that is being cleaned up (task or
session archive or delete, and launch rollback). An ordinary stop, a backend
shutdown, and a plugin disable never seal the runtime. The destroy request then
carries `drain_outcome` (`drained`, `unreachable`, `uncertain`, or
`not_attempted`; a failed-launch rollback sends `not_attempted`) and, only for `drained`, a `drain_receipt`. A receipt proves
the runtime stopped; it is never proof that the environment is absent. The
provider bootstrap payload also carries `idle_timeout_seconds: 0`, and the
provider must start the agent runtime with its idle reaper disabled
(`KANDEV_ACP_IDLE_TIMEOUT=0`) so the runtime stays drainable. A provider
declaring this capability can set `destroy_timeout_seconds` (30 to 300, default
30) to bound the destroy call; a value above 30 requires `drain_receipt`.

`drain_receipt` has versions 1 and 2; a manifest names exactly one. Under
version 1, `not_attempted` is sent only for a failed-launch rollback that never
started an agentctl handshake. Under version 2 it means the host never held an
agentctl credential for the runtime, so no agentctl instance, agent or shell can
exist, and it is sent for any cleanup reason (with `durable_bootstrap` also
covering a handshake that failed before a token existed). It says nothing about
the provider's own resource: a version 2 provider still verifies that its
resource is stopped and removed before it reports absence. A handshake that
agentctl rejected stays `unreachable`.

With `durable_bootstrap`, Kandev keeps the one-time agent runtime bootstrap
nonce in its runtime secret store until the launch is published, so a backend
restart in the middle of a launch can be recovered. On restart the host takes
the environment's recovery claim and repeats the agent runtime handshake with
the stored nonce. If the runtime accepts it, the host finishes the launch and
publishes the environment as ready. If the runtime rejects the nonce as already
consumed, the launch cannot be resumed and the host cleans the environment up
with the cleanup reason `bootstrap_consumed`. If publication finds that the
stored evidence no longer matches, the environment is retained and nothing is
adopted. The provider performs no extra calls for this; it only has to keep the
agent runtime reachable at the connection lease it returned.

The executor provider key `runtime_api_url` chooses how the agent runtime
reaches the Kandev API. `host_public` (the default) sends the runtime the
configured public HTTPS URL, unchanged. `provider_forwarded` requires the
`api_url_forward` capability: the provider forwards a host API URL into the
environment, Kandev skips the public HTTPS check, and the bootstrap payload
carries `host_api_url` instead of `api_url`. Kandev does not open a new
listener for this. Before it publishes the environment as ready, the host asks
the agent runtime to call the unauthenticated, read-only
`GET /api/v1/runtime/ping` on that URL with a one-time token, trying at most
twice within 10 seconds. If the host does not see its token arrive, the launch
is rolled back and the environment is cleaned up with the cleanup reason
`api_unreachable`.

A provider on a remote worker can also require `worker_api_url` (it needs
`api_url_forward`) and return `worker_api_url` in the provision resource: the
`http://127.0.0.1:<port>` (or `localhost`, `[::1]`) base URL of its forward on
the worker. The reachability probe then calls that URL instead of
`host_api_url`. Any other scheme, a non-loopback host, a missing port, user
info, a path, a query or a fragment rolls the launch back.

A connection lease has a `transport`: `https` (the default) or `host_tunnel`.
A provider may return `host_tunnel` only if its manifest requires the
`tunnel_transport` capability, and the lease then carries no `base_url`. Kandev
opens each stream to the provider itself, bound to the installation,
environment, ownership generation and one port (the agent runtime control port
or the recorded instance port; any other port is refused before a stream
opens). The provider acknowledges each stream before any request byte is sent;
a stream that is not acknowledged within 15 seconds closes as unavailable.
agentctl HTTP and WebSocket traffic, including the embedded editor and preview
proxies, uses these streams. A plugin restart, disable, a newer ownership
generation, a cancel or environment release closes them; the next request
gets a new lease and stream, and a mutating HTTP request is not replayed. An
environment may hold at most 64 open streams across both ports, in frames of
at most 64 KiB; the 65th open fails as `rate_limited`.

The executor provider key `workspace_preparation` is `core` (the default) or
`provider`. With `core`, Kandev materializes repositories through the agent
runtime as it always has. With `provider`, the manifest must also require
`repository_intent` and `workspace_descriptor`, the provider prepares the
repositories inside the workspace path, and Kandev neither clones nor fetches
into that workspace. The mode is fixed when the environment is allocated and
reused on recovery. A provider that requires `repository_intent` receives, in
the provision request, one intent entry per repository (ID, a locator without
credentials, branch, base branch and checkout ref; unset values are empty
strings), ordered by repository position and then ID, at most 32 entries and
2048 bytes per locator, plus an `agent_env` map of non-secret entries (at most
64 entries and 16 KiB: the profile's plain environment variables and a fixed
set of `KANDEV_*`, `LANG`, `LC_ALL` and `TZ` names; any name containing
`TOKEN`, `SECRET`, `PASSWORD`, `KEY` or `CREDENTIAL`, and every managed
credential, is dropped). A set over a limit fails the launch as
`invalid_config`. The intent is part of the operation input digest, so the same
operation ID with a changed intent returns `conflict`. For a provider-prepared
workspace the provider reports each repository's ID, a path inside the
workspace, branch and head commit; Kandev requires the reported set to equal
the intent (no missing, extra or duplicate entry), paths inside the workspace,
full head commits and the approved branch, and otherwise cleans up with the
cleanup reason `repository_inventory_mismatch`. Recovery re-checks the set,
path containment and commit format. A launch that selects managed Git
credentials is rejected before allocation when the provider prepares the
workspace: provider preparation uses executor-owned credentials only.

In the provider profile editor, an empty optional non-secret field is submitted
as an empty value so an existing value can be cleared. Secret fields use
explicit keep, replace, and clear behavior.

A secret field is saved as its plain value. Kandev stores the value in its
vault and keeps only an internal reference to it in the profile, so a client
never sends a `$kandev-secret:` reference and the API refuses one, for secret
and non-secret fields alike. The provider receives the plain value in
`secret_values`, keyed by property, for the duration of each operation that
carries the profile. With the `secret_references` capability it also receives
the vault ID of each stored secret in `secret_refs`. That ID is not a value and
cannot be resolved by the provider.

Provider capability declarations are upper bounds. Profile validation and
environment provisioning can reduce the effective capabilities. `bounded`
retention requires a maximum lifetime from 1 second through 365 days. Each
bounded resource must also return a parseable absolute expiry no later than
that maximum lifetime. For other retention values, omit
`maximum_lifetime_seconds`. Unknown retention makes no promise about workspace
survival.

After installation, an active plugin with a compatible provider contract can
create and use provider profiles without a separate feature flag or restart.
An unavailable provider remains visible for saved profiles but cannot accept
new operations. See [Authoring a plugin](plugins-authoring.md#remote-executor-providers)
for provider operations, callbacks, connection leases, and cleanup behavior.

## Host data API resource vocabulary

`capabilities.api_read` gates the read-only Host data accessors (ADR 0043,
ADR 0047). Recognized resource values include `tasks`, `sessions`, `messages`,
`interactions`, `workspaces`, `workflows`, `agent_profiles`, `executor_profiles`,
`repositories`, `managed_agent_conversations`, `automations`, `task_inbox`, `task_directives`,
`task_relations`, `task_transitions`, `change_requests`, `source_issues`, `usage`, or
`session_turns`. Declaring a resource grants
the matching `Host` accessor, the optional
`pluginsdk.ExecutorProfiles(host)` extension, or the exact managed conversation
reader. Exact workspace observations use `pluginsdk.HostExactQueries(host)` and
also require a matching workspace grant such as `host.v2.read:tasks` or
`host.v2.read:usage`. Automation history reads use
`pluginsdk.HostAutomationHistory(host)` and require the
`host.v2.read:automations` grant; the `automations` resource covers definitions
and retained run observations, not only managed-conversation schedules. Session
turn timing reads use `pluginsdk.HostSessionTurns(host)` and require the
`host.v2.read:session_turns` grant; the `session_turns` resource exposes only
retained agent turn timestamps for one task or session. The
Host advertises per-method support and authorization;
an RPC present in the protocol does not mean that every host has its data source.
See [Authoring a plugin](plugins-authoring.md). Calling an accessor or exact
manager without its resource declared returns gRPC `PermissionDenied`.

```yaml
capabilities:
  api_read:
    - tasks
    - sessions
    - interactions
    - messages
    - task_inbox
    - task_relations
    - task_transitions
    - change_requests
    - usage
```

Only declare the resources the plugin uses. Each exact query also requires its
separate workspace approval; the manifest declaration alone does not grant
access.
`capabilities.api_write` accepts `tasks`, `messages`, `workspaces`, `workflows`,
`repositories`, `execution`, `interactions`, `human_responses`,
`managed_agent_conversations`, `automations`, `source_issues`, and
`managed_agent_tools`.
`tasks` enables `Host.Tasks().Create` and `.Update`; `messages` enables
`Host.Messages().Send`; `execution` enables exact run, stop, turn
cancellation, recovery, session mode, and pending-transition commands,
subject to its workspace grant.
`workspaces`, `workflows`, and `repositories` enable typed workspace
administration commands, subject to their separate Host v2 workspace grants.
`interactions` enables exact responses subject to a separate human response
receipt from an authenticated user with session-control access. The legacy v1
interaction response methods return `PermissionDenied` because they cannot
carry that receipt or an observed revision. `human_responses`, with the separate
`host.v2.write:human_responses` workspace grant, lets the plugin redeem account
link codes (`LinkExternalIdentity`) and request receipts for the Kandev user
linked to an external account (`RequestHumanResponseReceipt`);
the settings page of a plugin that declares it shows a "Linked chat accounts"
card. `managed_agent_conversations`
enables exact lifecycle, enqueue, cancellation, and immediate-dispatch writes,
subject to its workspace grant. `automations` enables exact managed-conversation
schedule reads and mutations, and automation history reads, subject to their
separate workspace grants. History reads require `api_read: automations` plus
`host.v2.read:automations`; they expose safe definitions and retained run
observations with bounded snapshots and exact run refresh.
`managed_agent_tools` declares tools for the restricted managed-conversation
surface, subject to its separate workspace grant and
provider support gate. The host applies the same first-party task service and
message-delivery path as its own UI/API, emits the normal events, stamps created
rows/messages as `plugin:<id>`, and does not let a plugin supply that provenance.
A plugin may declare a read resource without its write capability, or vice
versa. Calling a write without the matching declaration returns gRPC
`PermissionDenied`.

`source_issues` enables exact linked Jira/Linear capability reads, comments, and
transitions through credentials already stored for the task's workspace. Each
read or write also requires `host.v2.read:source_issues` or
`host.v2.write:source_issues` approval. The Host verifies the persisted task
source link and current issue version. It does not return provider credentials
or accept a plugin-supplied issue URL. A timeout with an unknown provider
outcome returns an `UNCERTAIN` receipt, which the Host never resends
automatically.

`messages` reads historical **conversation content** (`Messages().List`):
one user/agent message per row (`id`, `session_id`, `task_id`, `turn_id`,
`author_type`, `content`, `type`, `created_at`, `source`), filterable by
session ids, task ids, a `created_at` time range (`since` inclusive / `until`
exclusive, RFC3339), and message `types`. Content is sanitized;
kandev-injected `<kandev-system>` blocks are stripped, so raw system prompts
are never exposed through this read. `author_type` is `user` or `agent`
(there is no `system` author). `source` is the message's persisted
provenance, for example `plugin:<id>` on a message a plugin sent, and is empty
when none was recorded. No other message metadata is exposed.

## Config schema validation and secret fields

`config_schema` is not an arbitrary, purely descriptive JSON Schema; kandev
validates submitted config against a specific subset of it before
persisting:

- `required` (an array of property names) is enforced; a `PATCH` missing a
  required property is rejected. Until every required property has a value
  (not missing, null, or a blank string), the plugin's `agent_tools` are not
  offered to agents.
- `type` (`string`, `boolean`, `number`, or `integer`) is checked against
  the submitted value.
- `enum` membership is checked when present.
- A string property with `format: utility-agent` is rendered as a picker of
  configured built-in and custom utility agents. The UI displays agent names
  but persists the selected agent's stable ID. Add the property to `required`
  when the plugin must always have a selection; optional fields include a
  **Not set** choice.
- A string property with `format: agent-profile` is rendered as a picker of
  enabled, global, non-CLI agent profiles whose agent supports sessionless
  inference. The UI stores the stable profile ID and keeps a stale saved value
  visible but unavailable. The property is ordinary plugin configuration. The
  plugin must pass a selected value through `UtilityAgentOptions.ProfileID`; an
  empty value delegates to the platform default. The host does not infer
  execution from the property's name or from any `utility-agent` property.
- A property with `secret: true`, or `format: "password"`, is treated as a
  **secret field** and must be `type: string` (or untyped); a non-string
  secret is rejected. Secret values are moved into kandev's encrypted vault;
  `GET /api/plugins/{id}/config` returns the literal mask `"********"` in
  their place, and resubmitting that mask unchanged is treated as "keep the
  stored value" rather than overwriting it with the literal string.
- `title` is read by the settings-page renderer as a display label
  override for the property (falling back to the property name); it has no
  backend validation effect.

Use `x-kandev-settings` at the root of `config_schema` to arrange the installation form.

```yaml
x-kandev-settings:
  order: [warn_threshold, high_threshold, command]
  advanced: [command]
  form_first: true
```

`order` lists properties to show first, in order. Other properties follow
in the normal form order. `advanced` lists optional properties to place
under a collapsed **Advanced** disclosure. Required fields stay visible.
Older hosts show all properties in their flat form. The hint affects
presentation only. Use `form_first: true` to place the form above the
`plugin-settings` contribution. The contribution receives a `savedRevision`
counter that starts at zero when the installation page mounts and increases
after a successful save.

The plugin process itself always sees real, unmasked values (secrets
included) via the `GetConfig` Host RPC; masking only applies to the
operator-facing API/UI.

## Event subscription vocabulary

`capabilities.events` entries are bus subjects (e.g. `task.created`) or
wildcard patterns using `*` as a **single dot-segment** wildcard (e.g.
`task.*`, `agent.*`, `github.*`). A pattern segment of `*` matches exactly
one subject segment; every other segment must match literally; and the
**pattern and subject must have the same number of dot-separated segments**
to match at all. `task.*` matches `task.created` (2 segments each) but does
**not** match a three-segment subject such as `shell.output.<sessionId>`
(`shell.*` would not match it either; 2 vs. 3 segments).

Any subject kandev publishes on its internal event bus is a valid
subscription target; this is not a closed list scoped to any one feature
area. The table below groups every subject defined in
`internal/events/types.go` by domain (some are further suffixed per-session,
e.g. `shell.output.<sessionId>`, `git.event.<sessionId>`; subscribe to the
literal wildcard segment count that matches, e.g. `shell.output.*`).

A delivered event's `event_type` (`pluginsdk.Event.EventType`) is the
**concrete subject it was published on**, i.e. the same string your pattern
matched, so a plugin subscribed to `shell.output.*` reads the session id off
`event_type` as its last segment. For an unsuffixed subject that string is
just the subject itself (`task.created`).
The table above documents backend `capabilities.events` bus vocabulary. The
browser conversation facade uses a separate Host-only revision-bound v2
vocabulary for live history, including `session.turn.started` and
`session.turn.completed`; those names do not change the backend subjects listed
here.

| Domain                     | Events                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      |
| -------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Tasks                      | `task.created`, `task.updated`, `task.state_changed`, `task.deleted`, `task.moved`, `task.tree_hold_created`, `task.tree_hold_released`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| Workspaces                 | `workspace.created`, `workspace.updated`, `workspace.deleted`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| Workflows                  | `workflow.created`, `workflow.updated`, `workflow.deleted`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                  |
| Workflow steps             | `workflow_step.created`, `workflow_step.updated`, `workflow_step.deleted`, `workflow.step_completion_signaled`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              |
| Comments / messages        | `message.added`, `message.updated`, `message.deleted`, `message.queue.status_changed`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| Task sessions              | `task_session.state_changed`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                |
| Task plans                 | `task_plan.created`, `task_plan.updated`, `task_plan.deleted`, `task_plan.revision.created`, `task_plan.reverted`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                           |
| Task walkthroughs          | `task_walkthrough.created`, `task_walkthrough.updated`, `task_walkthrough.deleted`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          |
| Session turns              | `turn.started`, `turn.completed`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                            |
| Repositories               | `repository.created`, `repository.updated`, `repository.deleted`, `repository.script.created`, `repository.script.updated`, `repository.script.deleted`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| Executors                  | `executor.created`, `executor.updated`, `executor.deleted`, `executor.profile.created`, `executor.profile.updated`, `executor.profile.deleted`, `executor.prepare.progress`, `executor.prepare.completed`                                                                                                                                                                                                                                                                                                                                                                                                                                                   |
| Users                      | `user.settings.updated`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| System                     | `system.job.update`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         |
| Environments               | `environment.created`, `environment.updated`, `environment.deleted`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         |
| Agent profiles             | `agent_profile.created`, `agent_profile.updated`, `agent_profile.deleted`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   |
| Agents                     | `agent.started`, `agent.running`, `agent.boot_ready`, `agent.ready`, `agent.completed`, `agent.failed`, `agent.stopped`, `agent.context_reset`, `agent.acp_session_created`, `agentctl.starting`, `agentctl.ready`, `agentctl.error`                                                                                                                                                                                                                                                                                                                                                                                                                        |
| Agent stream               | `agent.stream` (per-session: `agent.stream.<sessionId>`), `agent.turn.message_saved`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| Agent prompts              | `permission_request.received` (per-session: `permission_request.received.<sessionId>`)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      |
| Clarification              | `clarification.answered`, `clarification.primary_answered`, `clarification.cancelled`, `clarification.stale_dismissed`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      |
| Git / workspace status     | `git.event` (per-session), `git.ws` (per-session), `file.change.notified` (per-session)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| Shell I/O                  | `shell.output` (per-session), `shell.exit` (per-session)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                    |
| Dev server I/O             | `process.output` (per-session), `process.status` (per-session)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              |
| Session context            | `context_window.updated` (per-session), `available_commands.updated` (per-session), `session_mode.changed` (per-session), `agent_capabilities.updated` (per-session), `session_models.updated` (per-session), `session_info.updated` (per-session), `session_todos.updated` (per-session), `session_prompt_usage.updated` (per-session)                                                                                                                                                                                                                                                                                                                     |
| Automations                | `automation.triggered`, `automation.run.created`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                            |
| GitHub                     | `github.pr_feedback`, `github.pr_state_changed`, `github.new_pr_to_review`, `github.new_issue`, `github.task_pr.updated`, `github.task_ci_options.updated`, `github.watch.event`, `github.rate_limit.updated`                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| GitLab                     | `gitlab.mr_feedback`, `gitlab.mr_state_changed`, `gitlab.new_mr_to_review`, `gitlab.new_issue`, `gitlab.task_mr.updated`, `gitlab.watch.event`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              |
| Jira                       | `jira.new_issue`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                            |
| Linear                     | `linear.new_issue`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          |
| Sentry                     | `sentry.new_issue`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          |
| Office (autonomous agents) | `office.agent.created`, `office.agent.updated`, `office.agent.status_changed`, `office.skill.created`, `office.skill.updated`, `office.project.created`, `office.project.updated`, `office.approval.created`, `office.approval.resolved`, `office.comment.created`, `office.cost.recorded`, `office.run.queued`, `office.run.processed`, `office.run.event_appended` (per-run), `office.routine.triggered`, `office.inbox.item`, `office.task.status_changed`, `office.task.updated`, `office.task.decision_recorded`, `office.task.review_requested`, `office.provider.health_changed`, `office.route_attempt.appended`, `office.routing.settings_updated` |
| Cross-plugin               | `plugin.<plugin_id>.<name>`: published by `Host.EmitEvent`; subscribe with `plugin.<other-plugin-id>.*` to react to another plugin's events.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                |

> Event list current as of 2026-07-16; regenerate from
> `apps/backend/internal/events/types.go` if this page drifts from the code.

`message.*` event payloads are the bus payloads that the native chat UI
consumes. Their `content` is stripped of `<kandev-system>` blocks, but a
payload may also include `raw_content` with the unstripped content, and then
`metadata.has_hidden_prompts` is `true`. A plugin that must not handle system
content reads only `content`, or reads messages through `Messages().List`.

## Runtime-managed fields (do not author these)

Once installed, kandev writes several fields onto the stored record
alongside the parsed manifest. These are **kandev-owned runtime state, not
author-supplied manifest fields**: do not include them in `manifest.yaml`;
they have no effect there and are overwritten on install:

| Field           | Meaning                                                                                                                                                                                      |
| --------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `status`        | Current lifecycle state: `registered`, `active`, `error`, `disabled`, or `uninstalled`.                                                                                                      |
| `install_path`  | Absolute path the package was extracted to (`~/.kandev/plugins/<id>/<version>/`).                                                                                                            |
| `installed_at`  | Install timestamp.                                                                                                                                                                           |
| `restart_count` | Best-effort restart bookkeeping used by the supervision loop.                                                                                                                                |

Related: [Plugins](plugins.md), [Authoring a plugin](plugins-authoring.md).

</details>

## Automation conditions and signed webhook adapters

The optional `automation_conditions` contribution adds native conditions to a
workspace's automation editor. It requires a host build with the automation
adapter extension and an implementation of `pluginsdk.AutomationAdapter`.
Older plugins keep their existing RPC interface.

```yaml
automation_conditions:
  - key: push
    access: public
    verification_headers: [x-hub-signature, x-event-key]
    config_version: 1
    label: Push to branch
    description: Run for verified repository pushes.
    label_key: automationPush
    config_schema:
      type: object
      additionalProperties: false
      properties:
        repository:
          type: string
          title: Repository
        branches:
          type: array
          title: Branches
          items: { type: string }
      required: [repository]
    default_config: { repository: "", branches: [] }
```

Identity is the plugin ID plus condition key. The plugin routes its optional
RPC implementation by condition key. All
conditions require explicit `public` access. The host accepts at most 32 conditions
and 32 fields per schema, with string, boolean, string-enum, and string-list
controls. Unknown schema keywords and field types are rejected. Settings are
limited to 64 KiB, strings to 4,096 bytes, and lists to 100 strings.

`DescribeAutomationCondition` receives the host-authorized workspace and condition
configuration. It checks availability and validates repository access without
creating work. Return an opaque connection ID and revision that changes whenever
the underlying credentials or account binding changes. With no configuration,
the response can include `config_options`, a JSON object mapping string field
names to at most 100 workspace-authorized suggestions. The host renders these as
native searchable suggestions; the plugin must validate the chosen value again
before save and verification. Labels and descriptions use the existing plugin
localization namespace and English fallbacks.

`VerifyAutomationWebhook` receives the original bytes, declared verification
headers, immutable condition configuration, connection identity/revision, and a
transient host-generated signing secret. Verify the signature before parsing the
payload. Never persist or log the signing secret. Return one of:

| Outcome     | Meaning                                                          | HTTP response |
| ----------- | ---------------------------------------------------------------- | ------------- |
| `rejected`  | Authentication or connection binding failed                      | 401           |
| `malformed` | Authenticated body is not a valid event JSON object              | 400           |
| `ignored`   | Verified event does not match the configured condition           | 200           |
| `accepted`  | One matching normalized JSON object with the exact condition key | 202           |
| RPC error   | Verification cannot currently complete                           | 503           |

The host rejects compressed requests, bodies over 1 MiB, duplicate declared
headers, unknown event kinds, and invalid or oversized adapter output. Verification
has a ten-second deadline. Only declared `x-` provider headers are forwarded;
Kandev credentials are excluded. No adapter response can choose an automation,
workspace, task, or agent.

The host generates one binding URL and vault-backed secret per saved condition.
Authenticated `automation.webhook_binding` management accepts `automation_id`,
`trigger_id`, and operation `get`, `configure`, `rotate`, `reveal`, or `delete`.
The `receipts` operation lists the automation's latest 50 outcomes without secrets
or retained payloads. Configuration and rotation return a URL; only `reveal`
returns the plaintext signing secret.

A verified delivery is durably recorded before 202. Identical original bodies at
the same binding deduplicate for seven days after terminal handling, regardless
of unsigned delivery headers and run-history deletion. A transactional run and
pending dispatch record feed the ordinary automation consumer; a durable claim
prevents duplicate task creation. Pending work survives restart. If the host
stops after the task-creation claim, recovery marks the delivery failed instead
of replaying an operation with an uncertain outcome. Acceptance is distinct from
run success. Ordinary concurrency limits still apply.

Condition edits, binding changes, rotation, disabled automations, and plugin
lifecycle changes fence obsolete deliveries. Exports contain portable condition
configuration, with no binding IDs, receipts, or secrets; copied/imported
conditions need fresh binding configuration before receiving events.
`{{webhook.body}}` and `{{webhook.<path>}}` expose the verified original JSON;
`{{data.<path>}}` exposes normalized output. Payload content remains untrusted
context. Host diagnostics expose bounded `automation_webhooks` expvar counters
for HTTP outcomes, accepted/ignored/duplicate deliveries, cancellations, and
recovery passes.

### Signed automation webhook lifecycle

Plugin upgrades and reinstalls require **Configure webhook** again and updating
Bitbucket with the new signing secret. Ordinary Kandev restarts preserve the
binding. Saved bindings from the draft API also require reconfiguration after
upgrading the host to the generation-aware implementation.

A plugin-event automation cannot also have a scheduled trigger. The editor removes
its schedule when selecting a plugin condition; the API rejects mixed combinations.
Manifest defaults must contain only declared fields with valid values. Required
fields may be left for users to fill in before saving.

Delivery attempts use a persisted budget of eight attempts with exponential
backoff, capped at five minutes between attempts. This includes publishing a run
that has not yet been claimed. After the final waiting interval, an unclaimed
receipt fails and releases its admission slot. New deliveries remain eligible
while older failures wait. Deleting a condition or revoking its webhook settles
admitted but unclaimed runs before removing receipts.

The displayed webhook URL uses the configured backend origin. For live Bitbucket
delivery, expose that endpoint through an address reachable from your Bitbucket
installation; a local development address alone is not externally reachable.

### File viewer declarations

`ui.file_viewers` declares up to 16 native viewers. Each entry has a unique local
`id`, a `title`, and 1 to 32 unique `extensions`. Extension values use lowercase
ASCII without a leading period: `[a-z0-9][a-z0-9_-]{0,31}`. Wildcards, paths, MIME
guesses, and duplicate values are rejected. A UI bundle is required.

Set the optional `read_mode` to `range` for on-demand reads. Register that
viewer with `readMode: "range"`. Omit both fields for whole-file access.

Runtime `registerFileViewer({ id, Component })` must match a declaration. The host
owns selection, byte delivery, external-file consent, and lifecycle cleanup.
See [File viewer plugins](plugins-authoring.md#file-viewer-plugins).

## Data-only themes

Theme packages use `distribution.kind: theme` and declare palette variants,
without a runtime or executable contributions. See [Theme package reference](themes-authoring.md)
and [Appearance and themes](appearance.md) for the format and import flow.
