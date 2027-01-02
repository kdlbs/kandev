---
title: "Executors"
description: "Choose and configure local, worktree, Docker, Kubernetes, SSH, or Sprites task environments."
---

# Executors

An executor determines where Kandev creates a task environment and runs `agentctl`, the selected agent, terminals, and Git commands. An executor profile supplies reusable settings for that executor. A task environment is the concrete workspace created for one task; several sessions may reuse it.

## Quick path

1. Choose **Worktree** for normal isolated Git work.
2. Choose **Local** only when sharing the selected checkout is intentional.
3. Choose Docker, Kubernetes, SSH, or Sprites when the host boundary or remote location is part of the requirement.
4. Review credentials, scripts, mounts, and network policy as part of the executor trust boundary.

## Quick Chat executor selection

The code-monitor **Environment** button in Quick Chat appears when your catalog contains a configured remote runtime profile visible to you, including a configured Local Docker profile; seeded executor entries without profiles do not reveal it. It offers the executor profiles available to **New Task** for the selected agent and sources, under the same access, policy, and compatibility rules. Unavailable profiles remain listed with the reason they cannot be selected. Hover or focus the button on desktop to read the effective environment. On a phone, the chooser opens as a bottom sheet. When the button is absent, repository-free drafts use Local and repository drafts use Worktree.

Adding any repository selects an isolated Worktree by default, including sources from a set or a pasted remote URL. Workspace defaults and remembered choices for other executor types yield to Worktree. When the **Environment** chooser is shown, choose **Local** explicitly in the current setup when the agent should edit the selected checkout; with a host-only catalog and no chooser, repository drafts stay on Worktree. A compatible explicit choice stays selected. Removing the last repository reevaluates the automatic environment, and adding a folder to a repository-free draft switches to Local. Folders remain live sources in the selected environment. Remote repositories use the selected executor's normal preparation and credential rules; a clone, credential, or executor failure does not silently switch to another environment. If Worktree is unavailable, the draft stays editable with recovery guidance instead of falling back to the host checkout. See the relevant executor section below for its setup requirements.

A new Quick Chat restores the last successfully started agent, executor/profile, and ordered sources for the current user and workspace. Without a saved setup, workspace defaults take precedence over the existing fallback. Retry and resume preserve each conversation's recorded executor/profile binding; changing defaults does not migrate existing chats. Configuration chats keep their existing profile behavior and do not use the remembered ordinary setup.

## Stable remote helpers

Stable standard installs include a manifest for remote helpers. They do not include the helper
executables. On the first remote task for a platform, Kandev downloads that Stable release's helper
when no verified copy is cached. It checks the helper digest from the installed manifest before use.

The Kandev host needs outbound HTTPS to `github.com` and `release-assets.githubusercontent.com`.
GitHub redirects release-asset downloads to the second host. If network access is not available,
install a full CLI archive or set an existing helper-path override. A full Stable Desktop installer
or updater is not available. Containers and npm Nightlies include all remote helpers.

## Current support

| Executor      | Current status                                                                  | Workspace                                                               | Use it when                                                              |
| ------------- | ------------------------------------------------------------------------------- | ----------------------------------------------------------------------- | ------------------------------------------------------------------------ |
| Worktree      | Supported; normal default                                                       | Dedicated Git worktree on the Kandev host                               | Parallel coding on a trusted machine                                     |
| Local         | Supported                                                                       | The selected checkout, or an explicit folder for a repository-free task | One controlled task must work in that exact folder                       |
| Local Docker  | Supported when the global Docker runtime is enabled and its daemon is reachable | `/workspace` in a new Docker container                                  | You need a repeatable container boundary                                 |
| Kubernetes    | Dependency-bound on cluster access, namespaced RBAC, admission, storage, and streaming support | `/workspace` in one Pod per task | You need sessions scheduled inside an administrator-managed cluster boundary |
| Sprites.dev   | Supported, provider-dependent                                                   | `/workspace` in a provider sandbox                                      | You need remote compute and accept provider lifecycle/billing            |
| Plugin remote | Available through an installed, active, compatible provider                       | Provider-owned environment with reported retention and expiry           | You need a remote provider that implements the Kandev executor contract  |
| SSH           | Supported for repository sources on a trusted host                              | A task folder on a trusted SSH host                                     | You need a remote host with SSH, SFTP, forwarding, and clone credentials |
| Remote Docker | Supported over SSH; local Git sources are not yet rejected (see below) | `/workspace` in a container on a remote Docker daemon | You want a container boundary on one remote machine, including a host that accepts no filesystem writes, and do not run Kubernetes |

`mock_remote` also exists in backend models for tests. It is not a product executor.

## Runtime selection is required

A saved executor or executor profile is an execution boundary, not a preference. When a launch
resolves to a concrete executor, Kandev requires that executor's runtime:

- If the required runtime is disabled or not registered, the launch fails before credential
  resolution, preparation scripts, workspace mutation, or worker allocation. Kandev does not run
  the task on Local or Worktree instead. For example, a Local Docker profile fails while the global
  Docker runtime is disabled.
- A registered runtime that then fails to start (unreachable daemon, failed image build, or failed
  container creation) reports the provider error. Kandev never retries the task on a different
  runtime, and a retry keeps the same selection.
- An empty selection keeps the existing default. Local, legacy `local_pc`, and Worktree all use the
  standalone host runtime. An unknown or uninstalled plugin executor is refused.
- A retained session is reused only when its recorded runtime satisfies the current selection.
  A worker that actually runs standalone does not satisfy Local Docker, even if Docker later becomes
  available. Refused reuse preserves the workspace, history, and runtime inventory, and an
  authorized operator can still stop that exact worker.
- Session detail and session summary responses include `execution_runtime`, the observed runtime
  recorded for the same execution as `container_id`. `null` means unknown; the selected executor is
  never used as a substitute. A successful Local Docker launch reports a separate container and its
  daemon-verifiable container ID.

Use **Stop** and start a new session on the intended runtime when a retained worker no longer matches
the selection. Changing the saved selection is a deliberate operator action; Kandev never migrates a
retained environment automatically.

### Remote Docker

Only administrators can create, edit, or test a Remote Docker executor, and only administrators can build its image. A saved profile grants effective root on the remote host, and a build runs Dockerfile instructions with that daemon's authority. Tasks with two or more repositories can use Remote Docker; every selected repository is cloned inside the task container.

Remote Docker reaches its daemon over SSH, not over a daemon URL. The profile stores an SSH target, and Kandev rejects any value carrying a scheme, so `tcp://` is excluded by construction. An unsecured daemon port is remote root; `ssh://` needs no extra setup because Docker's SSH transport runs `docker system dial-stdio` over the connection you already have. The older stored fields `docker_host`, `docker_tls_verify`, and `docker_cert_path` are not used by this runtime.

Remote Docker writes nothing to the remote host's filesystem. The `agentctl` helper, the agent's session directory, and the credential and configuration files seeded into it are all delivered into the container through the Docker Engine API, so they live in Docker-managed storage and are removed when the container is. Nothing accumulates in the SSH user's home directory, and archiving or deleting a task removes that agent's credentials with its container. Agent credential delivery applies in **Kandev managed** mode; **Use remote host credentials** reuses the container image's login instead. `agentctl` and selected portable configuration bundles are still delivered in either mode. Selected portable configuration files land at their declared paths under the container agent's home, `/root` for the default root-run image. Managed credential copies honor the profile's file selections; disabling file copying leaves host credential files out of the container. See [Remote Credentials](#remote-credentials).

That makes the remote host's requirements narrow: an SSH account that can run commands (`docker system dial-stdio` and a platform probe) and open TCP forwards, plus access to the Docker socket. Remote Docker needs no SFTP subsystem and no writable home directory, so a minimal or immutable host where Docker is the only management surface is supported. This is the one place Remote Docker is less demanding than SSH, which does require SFTP and a writable workdir root.

If you ran Remote Docker before this change, the remote account may still hold a `~/.kandev` tree from those launches. Kandev removes a task's own `~/.kandev/agent-sessions/<instance-id>/` directory when you archive or delete it. The cached `~/.kandev/bin/agentctl` helper is shared with the SSH executor and is left alone; remove it by hand if no SSH profile targets that host.

The connection test's **Docker daemon** step reports which of three different problems it hit, because each needs a different fix on the remote host. The SSH user cannot use the Docker socket: add that user to the `docker` group there, then test again over a new connection, since group membership applies from the next login. The host has no `docker` command: install the Docker CLI, which the SSH transport needs in addition to the daemon. The CLI ran but no daemon answered: start Docker on that host. Each failure shows the remote's own error alongside the fix.

Choose Remote Docker over a single-node Kubernetes cluster when you want a container per task on one machine and do not otherwise run Kubernetes. Kubernetes covers the same ground and adds resource limits, admission control, and scheduling, but it asks for a storage provisioner, a namespace, RBAC, and a worker image built and pushed to a registry by digest. Remote Docker keeps the Docker executor's Dockerfile-and-build loop, with no registry in the basic case.

<a id="docker-log-and-temporary-storage-limits"></a>

## Docker container limits

Container limit values apply when Kandev creates a Docker container. Existing containers keep their original limits when Kandev reconnects.

By default, Kandev uses the selected agent definition's memory limit and does not set a logging driver or rotation options. Docker uses the driver and defaults configured for its daemon. Kandev does not add a `/tmp` mount, so the image keeps its own `/tmp` contents and settings.

To set limits, open a Local Docker or Remote Docker profile. Enter values in **Container limits**, then save the profile. Leave a field blank to use the agent, Docker, or image default. The editor does not save a size that is not positive (such as `0` or `lots`) or a file count below 1.

| Profile field | Example | Effect |
| --- | --- | --- |
| Memory limit | `10g` | Sets the container memory limit instead of the selected agent definition's limit. |
| In-memory `/tmp` size | `2g` | Mounts an executable tmpfs at `/tmp` with mode `1777`, `nosuid`, and `nodev`. |
| Maximum log file size | `100m` | Sends Docker the `max-size` log option. |
| Maximum log files | `3` | Sends Docker the `max-file` log option. |

Docker selects the logging driver from its daemon configuration. It can reject container creation when the driver does not support supplied rotation options. For example, the `journald` driver can reject them. A file count needs an effective maximum file size to rotate logs.

The `/tmp` tmpfs hides content supplied by the image. It uses host memory and swap. Its use counts against the container's memory limit. The tmpfs size does not increase that limit. Temporary writes can cause an out-of-memory termination before the tmpfs is full.

If a task mount targets `/tmp`, including `/tmp/`, Kandev does not add the configured tmpfs. The task mount keeps its own storage policy. Tmpfs content disappears when Docker stops the container. A session stop that leaves the container running does not clear it. Store required outputs in persistent task storage.

These options do not limit the writable layer, workspace, other bind mounts, or evidence archives. Those need separate retention and cleanup.

### Finished processes

Kandev creates Docker containers with an init process, like `docker run --init`. It cleans up finished processes whose parent is gone, so they do not fill the container's process limit. Docker Engine normally includes the `docker-init` program for this. Podman needs `catatonit` on its host. If the host has no init program, new task containers fail to start, and Kandev does not retry without one.

Existing containers keep the init setting they were created with. If a container was created without an init, reset its task environment to get one. A reset can remove the container and its workspace, so commit and push your work first.

## Task memory limit

A large build or test suite can use all the memory on a machine and slow every
task. Set a shared limit in **Settings > Preferences > Task Behavior > Runtime**.
Both switches are off by default, and only administrators can change them.

| Setting | What it does |
| --- | --- |
| **Limit memory for tasks on this computer** | All local tasks share one limit. Automatic keeps 25% of memory free, from 4 GB to 8 GB and never more than half. Move the slider to choose another size. |
| **Limit memory for remote tasks** | Each Linux SSH host gets an automatic limit based on its own memory. The local size and **Pause limit** do not apply. |

There is no limit for a single task. One task can use the whole amount when the
others need little. At the limit, Linux stops a task process, usually the
largest. It can belong to a different task than the one that filled the memory.
Kandev keeps running. If the agent itself is stopped, its session reports that
tasks ran out of memory. Tasks can also use some swap, up to half of the limit.

Select **Pause limit** before a benchmark or another large job. The limit returns
when you resume it or restart Kandev.

A change to the remote setting applies to new sessions. Running sessions keep
their current limit.

### Requirements for a memory limit

The limit needs Linux with systemd and cgroup v2. On macOS and Windows the local
switch is disabled. The remote switch still works for Linux SSH hosts.

Linux must also keep your user services running after you log out. If it does
not, Kandev shows the command to run once on that machine:

```bash
sudo loginctl enable-linger <user>
```

Restart Kandev if the setting then says that a restart is needed. For SSH, run
the command on each host as an administrator. A host that cannot apply the limit
still runs tasks, and its agentctl log records the reason.

Docker, Kubernetes, Sprites and plugin environments keep their own limits. A
container that a local task starts is not part of the shared limit.

## Plugin-managed remote executors

Plugin remote providers appear in **Settings > Executors** when an installed, active plugin declares a compatible `executor_providers` contract. No separate feature flag or restart is required. Disabled, incompatible, or unavailable providers remain ineligible for new launches, and built-in executors continue to work when no provider plugin is installed.

The plugin provisions and removes provider compute. Kandev owns agentctl, agent lifecycle, workspace materialization, task authorization, and durable resource inventory. A provider must support recovery with the original operation identity. Kandev keeps unresolved cleanup inventory when a provider is unavailable or removal is not confirmed.

Review each provider's retention and expiry before launch. `persistent` means the provider reports no fixed expiry. `bounded` includes a maximum lifetime. `ephemeral` means workspace data ends with the compute environment. `unknown` makes no retention promise. The task environment disclosure reports effective retention, known expiry, current status, and available cleanup actions.

A backend restart preserves the attachment record for an established provider resource so recovery can retry with the original operation identity. This does not extend the lifetime reported by the provider.

While recovery is still running, a launch or resume is refused with a retryable message. If the recorded provider installation is unavailable, the message names the unavailable executor plugin; another failed recovery step reports that the last recovery attempt failed. Kandev keeps retrying in the background and keeps queued messages. Resume becomes available after the recorded environment is attached again or the session settles. The backend log also names the blocked session, its execution, and the failing stage at the default level.

Remote environments need outbound access to the Kandev API. Set `githubCredentialBroker.publicBaseUrl` (or `KANDEV_GITHUB_CREDENTIAL_BROKER_PUBLIC_BASE_URL`) to a non-local HTTPS URL of this Kandev; plugin launches fail without it. Plugin-managed profiles keep their existing credential interface and do not expose the built-in authentication-mode selector. Kandev copies the selected agent authentication files into the environment and passes selected secrets as agent environment variables; selected portable configuration bundles are non-auth files and remain independent. When the profile sets both a Git name and email, Kandev writes them to the same effective global Git configuration that the agent uses, before the agent starts. Providers return short-lived HTTPS connection leases for agentctl. Do not place provider credentials in endpoint URLs, task metadata, or resource state. See [Authoring plugins](plugins-authoring.md#remote-executor-providers) and the [plugin manifest reference](plugins-manifest.md#remote-executor-providers).

## Embedded VS Code availability

**VS Code (Embedded)** starts code-server inside the active task environment, so its availability
follows that session's executor rather than the operating system of the browser or desktop app.
It is available for Local and Worktree sessions on Linux or macOS, and for Linux-backed Local
Docker, Kubernetes, Sprites, and supported SSH sessions. Native Windows Local and Worktree sessions do not
offer it. See [Developer tools](developer-tools.md#files-and-editor-integrations) for code-server network and
download requirements.

## Create and select a profile

Open **Settings > Executors**, then choose **Local**, **Worktree**, **Docker**, **Kubernetes**, **Sprites.dev**, **Remote Docker**, or **SSH** under **Create New Profile**. Local and Worktree profiles already exist in a new database.

Open a saved profile from the Executors hub, the Settings tree, an executor profile list, Settings search, or a task's executor disclosure to use the same complete profile editor.

![Settings > Executors showing existing Local and Worktree profiles plus Local, Worktree, Docker, Sprites.dev, Remote Docker, SSH, and Kubernetes profile creation options.](../screenshots/settings-executors.png)

<DocsVideo
  webm="./media/feature-guides/profile-executor-selection.webm"
  mp4="./media/feature-guides/profile-executor-selection.mp4"
  poster="./media/feature-guides/profile-executor-selection.webp"
  title="Choose an agent and executor profile"
  caption="Agent, model, repository, and executor choices are reviewed before starting a task."
/>

A profile stores:

- its name;
- environment variables, supplied as a literal value, a direct Kandev secret reference, or a workspace-provided input;
- a prepare script and cleanup script;
- an MCP policy JSON object;
- runtime-specific configuration.

Literal environment values are stored with the profile. Use secret references for credentials. Resolved values and copied credential files normally become accessible to the agent and commands in that environment, including repository setup scripts and the terminal panel's shells. A terminal that is already open keeps the environment it started with; open a new terminal after changing the profile. SSH is narrower: its remote agent process and terminals receive only the credential allowlist documented below, not arbitrary profile variables.

Choose **Workspace-provided** on an environment entry to let each consuming workspace select a local Shared or eligible Org secret. Save the profile, then bind the input under **Settings > Workspaces > _workspace_ > Profile credentials**. This also works without a repository. Generic profile configuration and provisioning credentials such as `SPRITES_API_TOKEN` remain outside this mechanism. See [workspace-provided profile credentials](team-access.md#workspace-provided-profile-credentials) for eligibility and recovery limits.

## Remote environment setup

Remote executor profiles can prepare their tools and dependencies before an agent starts. Environment setup is available on eligible remote profiles without a feature toggle. The profile section, setup routes, proposal tool, and readiness checks follow the profile's existing eligibility and access rules.

**Upgrade notice:** After upgrading, active setup scripts run in each new environment for eligible remote profiles. Before upgrading, authorized profile managers should review saved scripts and secret bindings; remove setup from any profile that must not run it in a new environment. The retired features.environmentSetup flag and KANDEV_FEATURES_ENVIRONMENT_SETUP variable no longer disable setup.

Open an eligible remote profile under **Settings > Executors**. Local and Worktree profiles, Windows SSH profiles, and ineligible executors do not show the section. On desktop and phone, the **Environment setup** section shows whether setup is missing, waiting for review, checking, verified, or needs attention.

- **Write a setup by hand:** enter a shared script, one script and optional check command for each repository, and any required secret names. Saving creates a proposal for review.
- **Set up with an agent:** choose one or more repositories and branches, the setup agent, optional agents to test, and extra instructions. The setup task runs on the selected remote profile. While it is active, a link with its current stage appears above the task list in the sidebar, in the phone task list, and above the board. The profile section also links to it at every stage, and the setup task links back to the profile. It is not a board card and does not appear in quick-chat or history lists. Only that setup task's session can submit a proposal for its own profile.
- **Review a proposal:** inspect the shared script, repository scripts and checks, changes from the saved setup, the summary, and required secret names. Agents submit secret names only. A proposal containing a resolved secret value is rejected. Approval applies only to the exact displayed content; changed content requires a reload. Required secret names without a value on the profile must be bound to a stored secret before approval.
- **Request changes:** send comments to the active setup session. A new proposal replaces the earlier one and needs its own approval.

Approval starts a **clean check** in a new environment that no agent has used. The check runs the shared script once, each repository script in its repository directory, and each repository check command. The shared script runs against the profile's prepared remote environment; `prepare_script`, `cleanup_script`, and local repository setup scripts keep their existing behavior and are not replaced or reordered by this feature. The shared script and repository scripts run before the agent starts, using the same login `PATH` as agent commands. Repeated tasks in a reused environment do not run the setup again. A repository without a script or check is skipped.

Only a passing clean check activates the setup. Activation saves the scripts and chosen secret bindings together; the previous setup moves to history. A failed script or check leaves the saved setup unchanged, shows the failed step and output, and returns the proposal for review or sends the failure to the active setup agent. Stopping a check or restarting Kandev returns the proposal to review and leaves the saved setup unchanged. The check environment is removed after success, failure, or stop. If removal fails, the check names the remaining environment and offers a retry. **Verify again** proves the saved setup in another new environment without changing it; a failure marks it as needing attention.

When a passing check saves the setup, the setup session stops and its sandbox is released. The setup task and its conversation stay available: its task page keeps the Saved panel with a link to the profile, including after reload. If a setup cannot start, its sandbox is released and the profile section shows the reason. Choose **Open setup task** there to read the conversation. Starting another setup deletes that failed task. Stop an active setup before editing scripts manually.

### SSH profiles

For an SSH profile, setup commands change the shared SSH host. The clean check uses a new directory on that same host. Host-wide tools and services can remain between environments; the UI states this before starting and before approval. SSH hosts running Windows are not eligible.

### Agent checks

A clean check can also test selected agent profiles in the same environment. Each tested agent reports **Installed**, **Signed in**, and **Test prompt** separately, using the credentials an ordinary task on that profile would receive. Testing an agent uses its own profile environment and selected executor authentication methods. Before a test prompt runs, the page notes that it uses a small amount of the agent's quota.

Agent check results do not delay or affect saving the setup. A failed level marks that agent as **Needs attention** with the failed level and an action to fix it; other agents keep their own results. Use **Test again** to run agent checks without another approval. Agents that cannot run an unattended prompt, passthrough profiles, dynamic profiles, and agents bound to the LLM proxy report **Cannot be tested automatically** with a reason and are neither passed nor failed. Results are stored with the tested configuration fingerprint and time.

### Task creation readiness

When creating a task and starting an agent on a remote profile, Kandev evaluates the starting agent and every fixed workflow agent after replacements. Missing credentials block a start, including direct create-and-start requests; the message names the agent, affected steps, and profile, with actions to change the agent or add credentials. Saving a task without starting it remains available. Failed, changed, stale (older than 30 days), or untested agents on a profile with a saved setup show a warning with **Test now** and never block the start. Changing the workflow, profile, agent, or a replacement updates the result, and late responses for an earlier selection are ignored.

### Automation credential bindings

An automation creator can choose a personal Global secret for a supported secret-backed field on a shared agent or executor profile. The creator makes this choice at the field in the automation editor. The choice is stored on that automation and overrides the profile's secret reference for its runs. It does not change the shared profile or another automation. The resolved value is available to the run's agent and commands, subject to the executor's environment boundary. Portable automation exports omit this choice and import disabled for review. If the profile field becomes workspace-provided, the creator must explicitly remove an existing personal choice before execution can proceed. See [Automation credentials](automation-and-mcp.md#automation-credentials).

The MCP editor checks only that the value is a JSON object. Its presets cover stdio, HTTP, and SSE transport allowances, server allowlists, and URL rewrites. Test restrictive policies with the actual MCP servers the agent needs; see [Automation and MCP](automation-and-mcp.md).

Profile edits apply when Kandev provisions a launch, but a Docker container or Sprite resume can reconnect to the already provisioned process, image, environment, credentials, and files. Kubernetes Pod sessions keep their recorded workload snapshot when a Pod needs replacement. A Kubernetes Sandbox keeps its workload snapshot for the life of the task environment. Sessions that join or resume that environment use the recorded snapshot, including after reset. To apply a changed Sandbox profile, launch a task in a new environment. For executors that replace their environment on reset, use **Reset Environment** to apply configuration changes. Deleting or editing a profile does not tear down an already-running resource.

An ordinary partial API save keeps each omitted prepare or cleanup script,
including a newer value saved concurrently. Supplying a script replaces it;
supplying an empty string clears it. The profile editor submits both scripts,
so a stale full editor draft can still replace newer script values.

### Private executors and profiles

With authentication enabled, use **Profile access** in the profile editor to
choose **Shared** or **Only me**. Administrators can also choose another active
user. A new profile is shared unless you choose an owner. Ownership changes use
the page's Save/Discard controls; on phones the owner selector opens a drawer.

A private profile is visible and usable only by its owner and configuration
administrators. A non-system executor also has **Executor access**. A private
executor restricts every profile beneath it, including profiles marked Shared.
A profile's owner must match its private executor's owner. Built-in executor
parents stay shared; their individual profiles can be private.

Owners can return their resources to Shared. Administrators can reassign or
clear ownership, including when an owner has left. Members cannot claim an
existing shared resource or assign someone else. Existing administrator-only
connection settings retain their restrictions.

Sharing a workspace or task does not grant access to someone else's private
compute. Task history remains readable according to workspace permissions, but
starting, resuming, prompting, and shell access check executor eligibility.
If a selected profile becomes unavailable, choose an accessible replacement
before starting. Ownership changes apply to subsequent operations and do not
terminate work already admitted.

A deleted executor or profile can remain in a task's saved selection. These
unavailable selections do not prevent task or workflow edits. The edit does not
restore the deleted resource or authorize a launch. A live private selection
still requires access, and new selections must exist and be accessible. Task
and workflow edits return 403 (`FORBIDDEN` over WebSocket) when a live private
selection is not accessible. A workflow edit returns 409 (`CONFLICT` over
WebSocket) with `workspace_default_executor_unavailable` when the configured
workspace default no longer resolves.

The HTTP and MCP profile APIs accept `owner_user_id`. Omit it on creation for a
shared resource. On update, omission preserves ownership; `null` or an empty
string clears it. Invalid users and conflicting parent/profile owners are
rejected. Private configuration is filtered from catalogues, boot payloads, and
live notifications. This is an application access boundary; Local and Worktree
still use the server's OS account and its on-disk credentials. See
[Authentication limitations](authentication.md#limitations).

### Repository environment secrets

Open a workspace repository's editor to add **Environment secrets** bindings. Each binding maps a POSIX environment key to a Global secret or a Workspace secret from that same workspace. A task receives the bindings from every repository attached to it, along with its selected executor profile environment. The resolved snapshot is available to repository setup scripts, the agent, child shells, and new terminal-panel terminals on supported executors.

Kandev fails closed before provisioning when a repository binding is missing, deleted, unreadable, unauthorized, or from another workspace. It also rejects ambiguous keys: identical references to the same secret are merged, while different secret IDs, literal-versus-secret bindings, or different literal values for one key are a launch error. The error identifies the key and source origins without exposing secret values or IDs. Editing a binding or rotating a secret does not mutate a running process or an open terminal. Fresh provisioning resolves the current bindings; warm resume keeps its existing snapshot.

SSH has an additional forwarding boundary. Remote agent and terminal instances receive the managed credential allowlist plus the repository keys explicitly approved by these bindings. Arbitrary host, request, or unrelated executor-profile variables are not forwarded to the remote process.

#### Manage the environment from a task

Open a task, choose **Add panel**, then **Environment**. On a phone, open **Panels**, then **Environment**. The panel groups the sources selected for the active session:

- **Repository bindings**: one group for each repository attached to the active session. Use a repository's add or edit control to bind a key to an eligible secret. If you can create Workspace secrets, the binding editor can create one while adding a binding.
- **Executor profile** and **Agent profile**: the environment variables from the profiles selected by this session. These groups are read-only and link to their Settings pages.

The binding editor identifies the workspace, repository, key, secret owner and scope, and which other tasks can be affected. Creating a Workspace secret from that editor repeats the workspace, repository, key, and scope, and lets you choose its owner when your permissions allow it. Canceling either editor does not save a binding or create a secret.

Before saving a binding, Kandev previews how its key will be selected at launch. The editor labels each source as selected, excluded, overridden, or conflicting. If Kandev cannot check the preview, save stays blocked until you retry. If another user changes or occupies the binding while you edit, review the latest bindings before retrying; unrelated changes are preserved. When secret creation succeeds but the binding write fails, the new secret stays in the workspace and the editor lets you retry the binding without creating another secret.

The panel shows source names only when the current account can read them. It masks values and does not list unrelated secrets or unselected profiles. Empty sources, missing references, and unavailable metadata have distinct states; retry an unavailable source from its group.

The panel does not inspect or edit `.env` files or other workspace files. Use **Files** to browse the workspace. Managing secrets and changing profile values remain in Settings.

After launch, Kandev compares the selected bindings and profile variables with the inputs recorded for that session. A verified comparison can identify added, removed, or changed keys, including a rotated secret; unrelated and overridden definitions are excluded. The launch record does not contain secret values. A warm resume keeps the original launch baseline, so saving settings, reopening chat, or resuming a warm session does not clear a verified difference. If the resume restarted the agent, Kandev keeps reporting differences but no longer confirms that the session is up to date.

While Kandev checks a session, the panel says **Checking environment status**. A verified match reports **Environment is up to date**; if no environment has been provisioned, the panel explains that the next launch will use current settings. If Kandev can't compare the session with current settings, for example because the session started before Kandev recorded launches, the panel says **Change tracking is off for this session**. Select **Why?** for the reason, or **New session** to start a tracked one. The same applies after a resume restarted the agent and no difference remains. To track changes, start a new session. Where **Executor settings** offers **Reset environment**, a reset also restarts tracking but may discard uncommitted work. A failed check reports **Environment status is unknown** and offers **Retry**. Neither state is treated as current. When a change is pending, the panel shows affected key names and task chat shows a generic warning with **View environment**. That warning clears after Kandev verifies a matching fresh launch, or when you undo the change after a resume restarted the agent and no difference remains. A failed check keeps the warning. If you save a binding and Kandev can't verify the result, chat instead says that settings changed after the agent started, and you can **Dismiss** that notice. This status check does not change a running process or restart a session.

Keys that would conflict at launch are marked in the inventory. Review their source groups and remove or change conflicting definitions in the repository or profile settings before starting a fresh environment.

### Portable agent configuration

Local Docker, Kubernetes, SSH, and Sprites profiles can copy selected agent configuration
bundles. Open an agent row in the remote credentials settings to choose that
agent's authentication files and configuration bundles independently.
Kandev owns the allowlist. You cannot enter an arbitrary host path or copy a
complete agent home.

Kandev copies each selected file without changes. A file can contain secrets,
environment values, hooks, commands, model settings, permissions, MCP servers,
endpoints, or host paths that do not work in the executor. A fresh provision or
**Reset Environment** can replace the target file. A warm resume keeps the
existing executor file and does not read the host again.

Each configuration file is limited to 1 MiB and each launch is limited to
4 MiB of copied configuration. Kandev writes copied files with owner-only
mode `0600`. Missing, unreadable, invalid, or oversized optional files produce
a preparation warning and do not stop the launch. File contents are not
returned by the API or stored in the profile.

SSH writes below the configured remote user's home. If that account is shared,
the copied configuration can affect other processes that use the same account.
Review the selected bundles before saving the profile.

### Agent lifetime and reconnect

Kandev also keeps durable delivery records in retained executor storage when
the executor supports them. The records help Kandev replay accepted output
after an agentctl replacement or backend restart. A compatible surviving
agentctl keeps its delivery identity, and Kandev replays committed records
before it accepts new work. These records do not replace native harness state.

Local and worktree agents stop with Kandev by default. To keep supported local
agents alive across a backend restart, enable **Agent survival across backend
restart** under **Settings > System > Feature Toggles**, then restart Kandev.
The equivalent environment variable is `KANDEV_FEATURES_AGENT_SURVIVAL=true`.
This installation setting is not an agent-profile setting.

Remote agents continue when the local Kandev backend stops or disconnects.
Remote survival does not depend on the local survival setting. When Kandev
returns, it verifies the recorded execution and reconnects to the same agent.
It replays saved output without sending another prompt. **Stop** still stops
the selected remote agent.

When workspace ACP idle suspension is enabled, a recovered settled session
continues its recorded idle interval across a backend restart. Replayed output,
health checks, and saved-message metadata updates do not restart that interval.
If the earlier activity time is unavailable or invalid, Kandev gives the session
a full interval after observing it settled. Existing focus and policy changes
still refresh the interval. An explicit focus interval also survives a backend
restart for that same execution.

The executor needs usable disk space to retain output during a long outage.
Provider expiration and external process termination can still stop a remote
agent. Backend tools and credential services require connectivity to Kandev.
If the retained journal is unavailable, Kandev blocks unsafe prompt admission.
It does not silently use a less durable path.

### Recovery guarantees and status

In **New task**, open the info button beside the remote executor to see how long your
files stay available and whether Kandev can restore missed messages. These
are separate. The agent can save changes on the remote machine even if some
messages never reach Kandev.

If Kandev goes offline, the remote agent can keep working while its machine
and tools are available. When Kandev reconnects, it checks the original
session and restores saved messages. Wait for **Restoring messages** to
finish before sending the same request again. If messages are missing,
check the files for changes the agent already made.

**Details** opens an anchored panel on desktop or a phone sheet with focus
return and touch-sized controls. While a verified live reattachment is in
progress, recovery actions stay hidden. A verified stopped session offers the
existing **Resume** action on the same workspace. Only a confirmed missing
Sprite replaces **Resume** with **Start fresh**, together with a warning that
unpushed files in the lost Sprite cannot be recovered. Timeouts, authorization
errors, and unavailable journals never qualify as confirmed loss. When delivery
storage is blocked, unsafe sending is disabled and storage details remain
available.

While Kandev prepares the environment or starts a new workflow agent, follow
the progress in chat. If startup fails, check the failed step before retrying.

Open the cloud icon beside the task title to check the connection, recovery
details, [resource usage](operations.md#resource-metrics) and available machine
specifications. When everything is back in sync, the panel shows **Connected**
and **Last saved**. This time refers to saved messages. It tells you nothing about when
your files were last committed or pushed.

### Offline budget

While an agent cannot reach Kandev, its Kandev tool calls wait for the
connection instead of failing, and nothing is queued or replayed. Each call
sends a periodic keepalive so the harness does not time it out. If a call was
already sent when the connection dropped, the agent receives an "outcome
unknown" error and should check the result before retrying.

The wait is limited by an offline budget of 15 minutes. To change it for an
executor profile, set the key `offline_budget_minutes` to a whole number from
1 to 1440. Any other value fails the profile save or launch with an error that
names the key. When the budget runs out, Kandev cancels the running turn and
records a "paused" notice in the conversation when the connection returns. A
turn that ends while Kandev is unreachable is also marked with a notice.

Upgrade note: for agents with a managed harness tool timeout, Kandev sets it
to the offline budget plus 10 minutes so the budget elapses first. A profile
that sets `MCP_TOOL_TIMEOUT` explicitly must exceed the budget by at least one
minute (16 minutes at the default budget). A smaller or invalid value now fails
launch; raise it or remove it.

### Model selection in remote executors

The host model probe helps edit a profile, but it is not the launch authority.
At launch, the selected executor's advertised ACP catalog decides whether
Kandev sends the saved model. Profiles are compatible by default. When the
saved model is absent, Kandev can use an advertised explicit fallback, one
unique bracketed variation, or the executor's current or default model. An
automatic-fallback profile continues with the provider default and ignores its
saved explicit fallback. Kandev writes one warning to task chat when it uses a
different model.

Set **If the model is unavailable** to **Stop with an error** on a profile when a substitution is not allowed.
The executor must advertise and accept the saved model before the first prompt.
An unavailable model, empty or unsupported catalog, or failed apply stops the
session before inference. The session error reports the requested model, the
effective model when known, and a stable reason. Kandev does not send an
unadvertised model or rewrite the saved profile model.

A missing host-probe model remains an advisory warning and does not disable
profile selection. Portable configuration can improve parity, but it does not
guarantee equal host and executor model catalogs.

### Script behavior is runtime-specific

Do not treat the two script fields as universal hooks:

| Runtime          | Prepare script                                                                                                                                                                                                                                                                                                                                                                                                                                                                 | Profile cleanup script                                                                                                                                                                                                                                                  |
| ---------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Local / Worktree | Runs on the host during preparation, with the common `KANDEV_TASK_PREPARATION_TIMEOUT` limit (`10m` by default). A failure is shown but is non-fatal, so the agent can still start for diagnosis.                                                                                                                                                                                                                                                                              | Not executed by the executor runtime. Repository-level worktree cleanup is a separate repository setting.                                                                                                                                                               |
| Local Docker     | Runs inside the container before `agentctl`, with the common preparation limit. After a failure, Kandev confirms the script has stopped and retries required setup steps. The agent starts when those steps pass.                                                                                                                                                                                                                                                               | Not executed.                                                                                                                                                                                                                                                           |
| Kubernetes       | Runs in the main container before `agentctl`. After a failure, Kandev confirms the script has stopped and retries required setup steps. The agent starts when those steps pass. The default is idempotent for a retained PVC. Kandev injects the script and helper through Pod exec rather than requiring them in the image.                                                                                                                                                           | Runs in the verified main container only for terminal task/session archive or delete cleanup. Failure is logged but does not prevent exact Pod/PVC deletion. Plain Stop and backend restart preserve the Pod and workspace and skip cleanup.                            |
| Sprites          | Runs inside a newly created sandbox, with the common preparation limit. After a failure, Kandev confirms the script has stopped and retries required setup steps in that sandbox. The agent starts when those steps pass.                                                                                                                                                                                                                                                          | Runs, with a 60-second limit, only when a live execution is stopped with a task/session archived or deleted reason; failure does not prevent the subsequent destroy attempt. Plain Stop, **Reset Environment**, and profile-page direct destroy do not run this script. |
| SSH              | Runs on the target before `agentctl`, with the common preparation limit. After a failure, Kandev confirms the script has stopped and retries required setup steps. The agent starts when those steps pass. An empty profile script uses the SSH default, which materializes the primary repository at the task-workspace root, reuses a matching checkout, runs repository setup, and selects the Kandev branch.                                                                 | Runs on the target, with a 60-second limit, only for task/session archive or delete stops. Failure is logged but does not prevent controller teardown. Plain Stop and backend restart preserve the task workspace and skip cleanup.                                     |

For eligible remote profiles, a prepare script failure appears in the task as a
warning with its output. The task can continue when Kandev confirms that the
script stopped and its required setup steps pass. The warning offers **Ask the
agent to fix it**; that sends a visible message in the conversation. The agent
can read the saved setup and propose a replacement prepare script for review.
Only a user can approve the proposal, and the proposed script must pass a clean
check before Kandev saves it to the profile. A failed or rejected proposal
leaves the saved script unchanged.

Keep working prepare scripts noninteractive and idempotent. Kandev resolves supported placeholders and appends its managed branch checkout for Docker, Kubernetes, Sprites, and SSH after the user script. A profile cleanup script must never remove paths outside the environment it owns.

The SSH default checkout matches the target branch's Git object format before it initializes the task workspace, so SHA-256 repositories also work on hosts whose Git defaults to SHA-1 and the reverse. The host Git client must support the repository's format. Kandev also recognizes an earlier built-in SSH default saved in a profile and applies the current one. If a retained task workspace uses a different format from the target branch, preparation stops with both formats and leaves the checkout and its local work unchanged; start a fresh task to recover.

The common preparation limit is configured through
`KANDEV_TASK_PREPARATION_TIMEOUT`; see [Configuration](configuration.md#setup-and-launch-timing)
for duration syntax, fallback behavior, and the derived launch-phase limit.

Two current preparation exceptions are easy to miss:

- A repository-free Local task bypasses the environment-preparer stage, even when it uses an explicit workspace folder. Its profile prepare script therefore does not run.
- A Worktree task with two or more attached repositories runs each repository's setup script while creating that repository's worktree, but the current multi-repository preparer does not run the executor profile's task-level prepare script.

## Remote Credentials

Every Docker, Kubernetes, Sprites.dev, Remote Docker, and SSH profile has an **Authentication mode** under **Remote Credentials**. Open a saved profile from **Settings > Executors**, or find the same card in a remote create form. Choose one of two modes:

- **Kandev managed** delivers the credential methods selected in the profile. Depending on the selected agent, this can copy authentication files, resolve a stored secret into the agent's provider environment, or run an agent authentication setup script.
- **Use remote host credentials** leaves provider authentication to the destination. Kandev does not upload authentication files, run an agent authentication setup script, relocate the remote home directory, or inject provider authentication environment variables. The destination's own login and authentication files are reused unchanged.

New Kubernetes, Local Docker, Remote Docker, and Sprites.dev profiles start with **Kandev managed**. New SSH profiles start with **Use remote host credentials**. The choice is stored as `config.auth_mode` with the exact value `managed` or `executor`, and a selected mode is saved explicitly.

An explicit **Kandev managed** choice gives the selected agent's managed credentials precedence over conflicting provider authentication environment that Kandev resolves into the agent environment. Literal provider variables declared directly in a Kubernetes PodTemplate remain in the Pod and can still conflict, so do not put agent provider credentials there when you use managed mode. An automatic legacy profile keeps its existing ambient provider environment until you save an explicit choice.

A profile without `auth_mode` stays automatic for compatibility. Automatic mode resolves to managed when the profile has selected credential methods, selected agent secret bindings, or provider environment declared for the selected agent. Otherwise SSH resolves to executor, and the other remote executor types resolve to managed. The editor states the profile default below the unselected choices and notes that the selected agent's provider environment can change the effective mode at launch. An unrelated save omits the key, so a legacy profile keeps its existing automatic behavior until you choose and save a mode. **Reset** returns the control to the saved state or to automatic mode.

In **Use remote host credentials** mode, credential upload and secret controls are hidden, but their saved selections are retained and become active again if you return to managed mode. Portable agent configuration bundles and Git identity settings are independent of the authentication mode and remain available.

If the destination has no usable login, the agent CLI reports its provider authentication error. Kandev does not copy host credentials in this mode. To restore a managed login, renew the source credential on the controller, then save the profile, use **Reset Environment** where the executor supports it, or start a new environment so the credential is delivered again. A retained workload can reject a native resume when its recorded native state was created under a different authentication mode; the error names the recorded and requested modes instead of silently discarding state.

### Copilot App Grant

A Copilot profile can use a separately issued GitHub App user-to-server grant.
The grant must come from a dedicated GitHub App that is not registered as a
Kandev integration. An administrator imports it for a workspace with
`POST /api/v1/github/copilot/grants`. The request contains the App client ID and
secret, an expiring `ghu_` access token and its refresh token, and the refresh
token's expiry. Kandev verifies the token and its access expiry with GitHub,
binds the grant to the calling account and workspace, and returns an opaque
reference such as `cpg_...`.

Add that reference as the literal value of `KANDEV_COPILOT_APP_GRANT` in the
saved Copilot profile. In **Kandev managed** mode, Kandev resolves the grant at
each process start, refreshes it through the backend coordinator when needed,
and adds `COPILOT_GITHUB_TOKEN` only to the final child environment. The grant
reference and the access token are not written to the workspace, instance
configuration, journals, or logs. In **Use remote host credentials** mode,
Kandev skips the grant entirely, removes the selector, and keeps the
destination login.

Do not combine the grant selector with an explicit `COPILOT_GITHUB_TOKEN` in the
same profile. Revoke a grant with
`DELETE /api/v1/github/copilot/grants/{id}`. Deleting the workspace removes its
grants.

### Managed Codex and Claude Code setup

For Codex, sign in with the controller account that owns `~/.codex/auth.json`, then open the Codex row and select **Copy auth files**. For a Claude Code subscription, run `claude setup-token` on the controller account, store the token as a Global secret, then select the `CLAUDE_CODE_OAUTH_TOKEN` secret in the Claude row. The separate `ANTHROPIC_API_KEY` route uses a stored API key and does not create an OAuth credential file. Both Claude routes can be saved independently.

Credential lifetime depends on the executor. Kubernetes keeps managed agent authentication files in the memory-backed `/run/kandev` directory, outside the workspace and managed PVC, so they end with the Pod. Local Docker stores its per-execution credential files under `<KANDEV_HOME_DIR>/agent-sessions/` on the controller host and mounts them into the container; they persist on the controller until cleanup. Remote Docker delivers them through the Docker Engine API into container-managed storage, so they end with the container and are not written to either host home. Sprites and SSH write selected files under the destination user's home, where they can outlive the session; Sprites removes them with the sandbox, while SSH leaves them until the remote account or files are cleaned up. Provider login and token refresh remain the source of truth for subscription credentials. If the provider login expires, renew it at the source and re-provision the environment.

### Managed LLM proxy bindings

An administrator can route a managed remote launch through the agent's loopback LLM proxy instead of delivering the upstream key to the environment. The executor profile stores this opt-in as `config.llm_proxy_bindings`. The config value is a string containing a JSON object keyed by concrete agent ID.

Each entry selects a delivery `mode` and a bounded list of credentials. An ordinary credential is `{route_id, auth_kind, secret_id}` and may add `workspace_id` for a personal Workspace secret. A workspace handle is `{route_id, auth_kind, handle_id, workspace_id}`.

Proxy adapter declarations exist for Codex ACP, Codex app-server, Claude Code, OpenCode, and OMP. The live catalog decides which are qualified for selection. Unsupported agents, routes, and auth kinds, mixed handle and ordinary credentials, handles outside Mode A2, duplicate routes, and legacy credential conflicts return a validation error.

| Agent and runtime | Qualified floor (inclusive) | Routes | Durable native state |
| --- | --- | --- | --- |
| Codex ACP (`@agentclientprotocol/codex-acp` with its bundled Codex) | `2.12.1` | `/openai`, `/gateway/<id>` | `CODEX_HOME` for API-key, gateway, and proxy delivery |
| Codex app-server (`@openai/codex`) | Gated | `/openai`, `/gateway/<id>` | Not qualified |
| Claude Code (`@agentclientprotocol/claude-agent-acp`) | `0.109.0` | `/anthropic` | `CLAUDE_CONFIG_DIR` for proxy delivery |
| OpenCode V1 (`opencode-ai`) | `1.19.6` | `/opencode/openai`, `/opencode/anthropic` | Gated: MCP OAuth store not qualified |
| OpenCode V2 (`@opencode/cli`) | `2.4.2` | `/opencode/openai`, `/opencode/anthropic` | Gated: MCP OAuth store not qualified |
| OMP (native `omp`) | Gated | `/openai`, `/anthropic`, `/gateway/<id>` | Not qualified for remote executors |

Each qualified row requires a worker that advertises `llm_proxy.v1`, and a typed launch also requires `llm_proxy_agent_adapters.v1`. A durable native state path also requires a private state plane such as Kubernetes `split-v1` or a managed Docker state volume. The Codex app-server and OMP rows remain gated. Codex app-server did not proxy its native WebSocket transport and persisted the proxy key in its shell snapshots. OMP was qualified only on a standalone controller binary; durable-state executors launch a different worker binary, so the remote delivery has no runtime evidence.

The selection requires an explicit `config.auth_mode` of `managed`. A save with a nonempty binding sends `auth_mode: "managed"` even when the mode control did not change. A proxy launch strips raw provider environment values from the child and injects only a per-process loopback nonce. Existing profiles without the key, executor-mode profiles, copied OAuth files, and sessions that already run on an older helper keep their current behavior.

#### Configure a proxy binding

Open **Settings > Executors** and edit a Kubernetes, Local Docker, Remote Docker, SSH, or Sprites profile, or open a remote create form. Under **Remote Credentials**, select **Kandev managed**. A qualified agent row shows **LLM proxy** with **Configure LLM proxy** for a new binding or **Edit LLM proxy** for a saved one.

The editor loads route and adapter metadata from `GET /api/v1/llm-proxy/catalog`. Loading discovery alone creates no draft or profile config. Choose one route from each `route_groups` entry and a credential for that route.

Some gateway-capable adapters group `/openai` with registered `/gateway/<id>` routes into one slot; select only one route from the group. Ordinary credentials use one of the route's `allowed_auth_kinds`; the `default_auth_kind` is preselected. The catalog limits are 16 agents, 16 routes per agent, and 8192 bytes for the whole value.

- **Ordinary secret**: select a Global secret or your own Workspace secret. The editor excludes Shared secrets because the proxy resolves only Global and personal Workspace secrets. A personal Workspace choice records its `workspace_id` and must match the task workspace at launch.
- **Workspace handle**: select a readable workspace and one of its handles. The binding uses the handle's exact route, auth kind, and workspace, and that workspace must match the task workspace at launch. Handle bindings always use **Through Kandev** delivery. See [Admin-bound secret-use handles](#admin-bound-secret-use-handles).

Use one workspace for every scoped reference on one agent. **Apply** updates the profile draft only; the existing profile **Save** commits it. A saved edit applies to the next launch or resume that reads the profile, not to a session that is already running. A session that already accepted proxy delivery can keep it across a replacement when the profile no longer selects one, so start a fresh session after clearing a binding to return to ordinary credentials.

Qualification gates new selection in Settings. A qualified row offers **Configure LLM proxy**; an unqualified row shows an explanation, and a saved binding for it remains available for repair or removal. Launch requires the adapter to be qualified, the effective runtime to meet its floor, and the helper to advertise `llm_proxy.v1`; otherwise the launch fails closed. If discovery is unavailable, ordinary credential controls remain available and the editor offers a retry.

#### Choose a delivery mode

- **Direct egress (A1-static)** sets `a1_static`. Kandev pushes the static key over the control channel into the helper's RAM, never to disk, the Pod spec, or the agent environment. The helper connects directly over HTTPS to the server-defined upstream. Active turns can continue while the backend restarts or is temporarily unavailable, and events reconcile after reconnect. The key remains in sandbox process memory, so treat that environment as trusted.
- **Through Kandev (A2)** sets `a2`. Inference streams pass through the authenticated control channel and the backend attaches the upstream key. The key never enters the worker. The backend connection is required: an outage ends active streams with a retryable transport error, not an authentication error, and the native conversation is preserved. Handles require this mode.

Both modes use routes from the server registry. A profile selects a route ID, never an upstream URL. Switching an agent binding from ordinary secrets to a handle forces Mode A2 for that whole agent.

#### Clear, replace, or repair a binding

- **Remove one agent binding**: remove the agent's proxy row and save. Other agents keep their bindings.
- **Clear every binding**: remove all proxy rows. When the profile has a stored selection, the save writes `config.llm_proxy_bindings` as the exact string `"{}"`.
- **Switch to remote host credentials**: confirm the clear when proxy bindings exist. The save writes `auth_mode: "executor"` and, for a stored selection, `llm_proxy_bindings: "{}"`.
- **Use a legacy credential for a bound agent**: confirm replacing that agent's proxy binding. The same save removes that agent and commits the legacy method or secret. Other agents, GitHub settings, Git identity, and portable bundles are unchanged.
- **Add a proxy binding for an agent with legacy credentials**: confirm replacing that agent's conflicting `remote_credentials` entries and `remote_auth_secrets` keys together.
- **Revoked handle, missing route, or unreadable stored value**: the row shows a repair or unavailable state with **Remove** or **Clear**, even when the catalog cannot load. Repair or clear a saved invalid document before saving another config change.

Profile validation rejects unsupported adapters, routes, and auth kinds; mixed ordinary and handle credentials; handles outside Mode A2; a handle without its workspace; duplicate routes; and the legacy conflicts above. These rejections use the existing profile invalid-config response, not a separate `403`. Cancelling a confirmation leaves the draft unchanged.

#### Discovery and profile format

`GET /api/v1/llm-proxy/catalog` returns the allowlisted routes and enabled concrete adapters to authenticated callers. It returns `503` when the broker is unavailable. The response excludes upstream URLs and credential data. Example rows:

```json
{
  "routes": [
    {"route_id": "/anthropic", "allowed_auth_kinds": ["x_api_key", "authorization_bearer"], "default_auth_kind": "x_api_key"},
    {"route_id": "/openai", "allowed_auth_kinds": ["authorization_bearer"], "default_auth_kind": "authorization_bearer"}
  ],
  "adapters": [
    {"agent_id": "claude-acp", "display_name": "Claude", "qualified": false, "route_groups": [["/anthropic"]]},
    {"agent_id": "codex-acp", "display_name": "Codex", "qualified": false, "route_groups": [["/openai"]]}
  ],
  "limits": {"max_agents": 16, "max_routes_per_agent": 16, "max_config_bytes": 8192}
}
```

The example shows the response shape, not the qualification of the current server. Use the live `qualified` values. An adapter with `qualified: false` appears in discovery but cannot be selected.

The config string contains a JSON object keyed by concrete agent ID. This example selects direct egress with an ordinary Global secret for Codex and Mode A2 with a workspace handle for Claude:

```json
{
  "codex-acp": {
    "mode": "a1_static",
    "credentials": [{"route_id": "/openai", "auth_kind": "authorization_bearer", "secret_id": "<secret-id>"}]
  },
  "claude-acp": {
    "mode": "a2",
    "credentials": [{"route_id": "/anthropic", "auth_kind": "x_api_key", "handle_id": "<handle-id>", "workspace_id": "<workspace-id>"}]
  }
}
```

The values are opaque references. Neither the catalog nor the profile API returns a secret or handle value.

`mode` defaults to `a1_static` when omitted; a handle reference requires `a2` and the handle's exact `auth_kind` and `workspace_id`. An ordinary `auth_kind` may be omitted to use the route default. Send the exact JSON string `"{}"` as `config.llm_proxy_bindings` to clear a stored document through the profile API.

### Admin-bound secret-use handles

An installation administrator with `secret.manage` in a workspace can bind an upstream key to a workspace-scoped secret-use handle. Workspace ownership alone is not sufficient. The handle stores the key encrypted and exposes only metadata: display name, route, auth kind, creator, and timestamps.

An operator who can edit the executor profile and has `workspace.read` plus `session.prompt` in the handle's workspace can select the `handle_id` in `config.llm_proxy_bindings` with the same `route_id`, `auth_kind`, and `workspace_id`. Installation admin plus `secret.manage` gates creating and revoking the handle, not selecting it for a profile. A handle selection always uses Mode A2, so the upstream key stays on the Kandev backend and never enters the worker.

#### Create and revoke a handle

1. Open **Settings > Workspaces > _workspace_ > Secrets**.
2. In **LLM proxy secret-use handles**, select **Add handle**.
3. Enter a display name, choose a route and an allowed auth kind, enter the upstream key, and select **Create**. The form sends the value only in the create request; no list or response returns it. Creation needs a current route and auth kind, so a route discovery outage disables **Create** but not listing or revoking existing handles.
4. To remove a handle, select **Revoke** and confirm. The confirmation names the handle and warns that future proxy requests fail until the referencing profile is repaired. Revocation deletes the handle; it does not edit saved profile references. To rotate a key, follow the replacement sequence below instead of revoking first.

The **LLM proxy secret-use handles** group shows create and revoke actions only to a current installation administrator who also has `workspace.read`, `session.prompt`, and `secret.manage` in that workspace. Members with `workspace.read` and `session.prompt` see metadata only. A member without those scopes sees an explanation.

A handle's value cannot be revealed or edited, and its route and auth kind are fixed at creation. To rotate one, create a replacement, update every profile that references it, and revoke the old handle after the new profiles are saved. A revoked or missing handle remains visible on the profile as an unavailable reference for repair or removal.

Handles require multi-user authentication. When authentication is disabled or the synthetic single-user identity is in use, the Secrets group explains the requirement and the handle list, create, and revoke endpoints return `403` with the message “Admin-bound secret-use handles require multi-user authentication.”

Profile save rejects a handle reference through the existing profile invalid-config path, and launch fails closed. Ordinary `secret_id` bindings remain available in single-user mode.

Deleting a handle, removing a member, or losing workspace access affects later Mode A2 streams for that binding. The next stream resolves the handle again and returns `auth_required` without changing the native conversation. A1-static bindings are unaffected because they do not reference handles.

#### Handle API

The [catalog endpoint](#discovery-and-profile-format) supplies the handle route and auth choices. `GET /api/v1/workspaces/<workspace-id>/llm-proxy-secret-handles` returns metadata only. `POST` to the same path accepts `name`, `route_id`, `auth_kind`, and `value`, and returns the created metadata with status `201`. `DELETE /api/v1/workspaces/<workspace-id>/llm-proxy-secret-handles/<handle-id>` returns `204`.

Example list row:

```json
[
  {
    "id": "<handle-id>",
    "workspace_id": "<workspace-id>",
    "name": "Team Anthropic key",
    "route_id": "/anthropic",
    "auth_kind": "x_api_key",
    "created_by": "<user-id>",
    "created_at": "2026-12-06T12:00:00Z",
    "updated_at": "2026-12-06T12:00:00Z"
  }
]
```

Create request:

```json
{
  "name": "Team Anthropic key",
  "route_id": "/anthropic",
  "auth_kind": "x_api_key",
  "value": "<upstream-key>"
}
```

`auth_kind` may be omitted to use the route default. The route and auth kind must pass the live catalog. The response never includes `value`.

### Downtime and remote agent survival

A remote agent that survives a Kandev restart can continue turns while its worker, provider network, and credentials remain valid. That does not grant new Kandev credentials or tool access during the outage. After reconnect, Kandev replays retained output without sending another prompt. Supported Kandev tool calls wait for the connection within the offline budget. Credential services and other controller-dependent requests require connectivity to Kandev and do not necessarily wait for it. See [Agent lifetime and reconnect](#agent-lifetime-and-reconnect) and [Offline budget](#offline-budget) for the per-executor limits.

## Managed GitHub credentials

The workspace's GitHub connection and the task's Git transport policy are separate. New workspaces
default to **Inherit executor Git credentials**. Existing workspaces keep their saved policy, and a
legacy compatibility fallback can still select **Managed workspace credentials**. Select the
inheritance option in workspace GitHub settings to leave Git and `gh` to the host or selected
executor; Kandev then injects no GitHub broker helper or shim. Local and Worktree use host-visible
Git/SSH credentials, while Docker, Kubernetes, SSH, and cloud require executor-configured
credentials. An explicit executor-profile `GH_TOKEN` or `GITHUB_TOKEN` overrides the managed
workspace route.

For attached GitHub repositories, Kandev normally gives the task an opaque lease for each
repository instead of placing the workspace PAT, selected CLI token, or App installation token in
its ambient environment. Git's credential helper selects the lease whose HTTPS host and path
exactly match the repository. A broker-aware `gh` shim redeems the primary repository lease for
each invocation, sets `GH_TOKEN` only on the child `gh` process, and isolates CLI configuration
from the host.

With a PAT or named `gh` CLI connection, a task with an attached GitHub repository can also use
other repositories on the same GitHub host that the account can access. `gh` and HTTPS `git`
clone, fetch, and push work there, including writes. This needs no setting. Attached repositories
keep their own leases, and Kandev does not fall back to the account when one of those fails. SSH
remotes are not changed. An agent that follows instructions from untrusted content, such as an
issue comment, can reach those repositories too. To keep a task limited to its repositories, use a
GitHub App connection, which this change does not affect. Executor inheritance does not limit access
either. To limit what the account can reach, use a fine-grained PAT. Restart sessions that were
already running to add this access.

For Local and Worktree tasks, managed credentials cover Kandev's checkout operations and the
launched task processes. Per-repository setup scripts still receive executor-profile and repository
environment bindings, user-configured Git settings, and Kandev's managed build cache, but Kandev
removes broker leases and generated Git and `gh` helper routing before those scripts start. If a
repository setup script needs authenticated GitHub access, configure an explicit scoped profile or
repository credential, or select **Inherit executor Git credentials** and configure the host.

When the workspace uses a GitHub App, the redeemed installation token is minted for that one
repository. On a multi-repository task, Git can redeem each repository's lease, but App-backed
`gh` commands are primary-repository scoped. Run cross-repository GitHub API work through Kandev's
workspace-aware backend surfaces.

PAT and named-CLI automation tokens cannot be cryptographically reduced after redemption. The
trusted agent subprocess
receives a bearer token with all scopes and repositories granted by GitHub. An explicit profile
`GITHUB_TOKEN` or `GH_TOKEN` bypasses managed broker selection entirely and is the operator's
unmanaged grant. Personal GitHub tokens and App registration private keys never enter executors.

Managed Git leases expire after 12 hours without use. With reissue enabled, eligible launches also
receive a 30-day bearer capability that lets the helper request a replacement lease after expiry or
broker restart. The default signer is derived from the installation's `data/master.key`; the
optional `githubCredentialBroker.reissueSigningKey` setting overrides it. Because the capability is
a bearer, treat executor environments that use managed Git as trusted. Set
`githubCredentialBroker.disableReissue` to suspend capability issuance and exchange while ordinary
leases continue to work. For configuration, backup, and rotation details, see
[Git credential reissue settings](configuration.md#authentication-office-plugins-and-feature-flags)
and [Operations](operations.md#state-and-storage).

If a retained process has only a lease and receives an invalid or expired lease response, use
**Restart session** to stop it and launch a fresh process in the same session. If the session is
already stopped, **Resume** starts a fresh process. A warm Resume can reconnect to an existing live
process and keep its original environment. See [managed Git recovery](git-operations.md) for the
helper's error guidance.

For Kubernetes tasks using managed Git access, both preparation and the agent's
commands use the session's current repository leases. Stop/Resume on a retained
Pod refreshes that access for the resumed agent. Changing task access or replacing
the GitHub connection takes effect on the next launch or resume; old managed
leases and generated helpers are not inherited by that new process. Git tokens
do not need to be added to the worker image or executor profile.

Managed Docker, Kubernetes, Sprites, and SSH launches probe the exact credential-resolution route from inside
the executor before clone or agent startup and require its `204 No Content` readiness response.
Network failures, redirects, proxy routing errors, and broker server errors stop launch instead of
falling back to another GitHub credential.

A newly opened task terminal and a CLI-passthrough agent tab use the same task-scoped Git and
GitHub CLI routing as the agent that owns the execution. This applies only after the task
ownership check and does not change **Inherit executor Git credentials** mode. A terminal that is
already open keeps the environment from its launch; reopen it after a new session launch, resume,
or a Git credential-policy change.

### Workspace automation identity and task Git transport

The workspace GitHub connection is the automation identity Kandev uses for provider operations,
such as finding or creating a pull request. The task Git credential policy is separate: it decides
whether Git uses Kandev-managed credentials or the selected executor's own Git and SSH setup.
Changing the workspace connection does not install an SSH key in an executor.

For **Inherit executor Git credentials**, configure the executor where Git runs. Local and Worktree
use the Kandev host's Git configuration, SSH agent, known-hosts file, and credential helpers.
Docker uses the credentials in the container, while SSH and Sprites use the credentials configured
on the remote environment. A host `gh` login or `~/.ssh` file is not automatically available in a
Docker, SSH, or Sprite executor.

To make host GitHub CLI operations prefer SSH, run this on the Kandev host:

```bash
gh config set git_protocol ssh --host github.com
```

Restart Kandev after changing the host GitHub protocol. The restart lets Kandev reconcile managed
repository origins before the next task launch. For an SSH or Docker executor, configure the
equivalent GitHub SSH access, known-hosts entry, and agent or key on that executor instead.

## Worktree

Worktree creates a dedicated host Git worktree and runs the standalone `agentctl` service against it. It separates branches and files between tasks, but the process still has the Kandev user's host permissions, network access, and readable credentials.

Repository settings control the base branch, branch naming, pull-before-create, setup and cleanup scripts, and optional copies of ignored files.

With **Always pull before creating a new worktree** enabled, a host Worktree refresh is best effort when the selected local base exists. Authentication, network, timeout, missing-ref, divergent-ref, and uncertain-ancestry errors produce a credential-safe warning. The host worktree then uses its verified local base. The warning states that remote changes can be absent from the worktree.

For a numbered GitHub PR, Kandev uses the current PR base when it can verify that base. Git-confirmed deletion of that remote base permits a separately refreshed configured fallback. The fallback often names the repository default branch. Kandev warns about both branch names. Authentication, network, timeout, and other unproven PR refresh errors remain fatal.

When no local ref exists, an inherited or automatic host base can use a fallback after Git confirms that the requested ref is absent. Kandev refreshes and verifies the configured fallback or live remote default before it creates the worktree. Explicit base selections and unproven refresh errors remain fatal. Remote executors require the requested branch to materialize successfully.

Disable this setting only for an intentional offline local workflow. Copy ignored files narrowly because `.env` and similar files often contain production secrets. Multi-repository tasks get one materialized worktree per attachment. Use per-repository setup scripts because the profile-level prepare script is skipped for that path.

Worktree tasks normally start inside their first repository. In **Advanced settings**, a task with one
initial repository can opt into a parent workspace folder so later repositories are siblings and the
agent starts above the repositories. Multiple initial repositories select this layout
automatically. The initial layout is stored with the task and reused after relaunch or reset.
Git actions and worktree cleanup use each repository checkout inside that parent folder.

Normal stop keeps the task environment available. Task deletion or **Reset Environment** removes the tracked worktree when configured to clean worktrees. Preserve or push valuable changes first; see [Git Operations](git-operations.md).

If a managed repository clone changes while a task worktree has local changes, Kandev shows a recovery notice titled **Move your files to resume**. The notice explains that the files are safe in an older copy of the repository and offers **Move files and resume** with a confirmation before moving files into worktrees from the current clone and resuming the same session. It reports the current repository, phase, and last update. That progress survives page reloads and reconnects, and it blocks another transfer while the recovery runner is live. If Kandev cannot confirm the recovery status, use **Check status** before choosing another recovery action.

The original repository clone and a recovery snapshot remain on disk. Git staging choices do not transfer. After every selected repository's files have moved, Kandev reports session startup separately; moved files do not mean the agent is ready. Review the changes before committing. Recovery preserves ignored files as part of the worktree contents and does not promise a faster copy or show a time estimate.

Typical failures:

- dirty or conflicting source repository state;
- a base branch is missing locally and remote materialization cannot provide it;
- a remote-only executor cannot verify its refresh or checkout;
- worktree path already registered in Git metadata;
- setup dependencies absent on the host;
- repository cleanup failure leaving a stale worktree.

Use `git worktree list --porcelain` in the source repository when diagnosing stale registrations. Do not delete a worktree directory by hand before checking whether Git still tracks it.

## Local

Local runs directly in the selected checkout. It provides no file isolation: concurrent tasks, the user, and other tools can edit the same files. When sources are attached, Local uses each user-owned repository's current checkout; Kandev does not switch its branch.

Use Local for an intentionally shared checkout, a controlled single task, or a repository-free task with an explicit workspace folder. Prefer Worktree for parallel coding. Stop ends the agent process but does not clean the checkout or undo its changes.

## Workspace sources

An idle, non-archived task with a prepared workspace can add sources from **Files > + > Add repositories or folders**. Repository sources (saved workspace repository, local Git repository, or remote Git repository) are supported on **Worktree**, **Local/Local PC**, **Local Docker**, **Remote Docker**, **Kubernetes**, **SSH**, and **Sprites**. Worktree materializes Remote Git from Kandev's owned host cache. Docker, Remote Docker, Kubernetes, SSH, and Sprites clone repository sources inside the current executor workspace and require a cloneable origin for local Git rows; Worktree and Local/Local PC can use host repositories directly. This flow also works for Local folder and scratch tasks when their workspace is prepared.

Every repository row records a base branch. Worktree, Docker, SSH, and Sprites may also materialize an existing checkout branch for repository rows. Local/Local PC always uses the repository's current checkout and does not offer or perform a branch switch.

For a single-repository Worktree task, the Add sources dialog offers two nested destinations for a
repository, folder, or mixed batch: `kandev/` below the current repository or a directory beside the current
repository's files. Both keep the agent CWD and running processes unchanged. Kandev previews and
stores the relative destination and excludes the nested worktree from the outer repository's normal
staging. Parent-rooted tasks add repository siblings directly. Workspace-root expansion remains
unavailable until explicit idle session recovery is supported.

Arbitrary folders are supported only on **Worktree** and **Local/Local PC**. They remain live host paths; Kandev links them into the established task workspace and never copies, moves, or deletes their contents. Local folder and scratch workspaces keep their current root, CWD, and running processes while sources are added. Docker and remote executors do not offer folders and reject a forged folder request. **Upload folder** is a separate copy flow when uploads are supported. Remote Docker rejects folders for the same reason as the other remote executors: the daemon cannot read the Kandev host's filesystem. At task creation, it does **not** yet reject a local Git repository source without a cloneable origin. The host checkout is never sent to the remote daemon, so nothing wrong is mounted, but the task is created and then fails while running its prepare script. Give the repository a reachable origin, or choose a local executor. The same gap applies to SSH, Kubernetes, and Sprites; see [kdlbs/kandev#3778](https://github.com/kdlbs/kandev/issues/3778).

Source batches are atomic: if validation, cloning, or runtime adoption fails, Kandev removes the new records and Kandev-owned entries while preserving existing task contents. Persisted attachments are reapplied after reload, relaunch, or **Reset Environment**; a previously attached folder that later disappears is reported instead of silently skipped. See [Tasks and workflows](tasks-and-workflows.md#add-sources-to-an-existing-task).

## Local Docker

> **Daemon authority:** Dockerfile instructions run with the configured daemon's authority. Treat profile creation as an administrative operation on that daemon.

<details>
<summary>Local Docker details</summary>

### Prerequisites and profile creation

Install a reachable Docker Engine and leave `docker.enabled: true` (the non-containerized backend default). The published Kandev service image overrides this to `false`; see [Docker](docker.md#using-docker-for-agent-environments). The runtime health method is currently a no-op and the client is initialized lazily, so a green control-plane startup does not prove daemon access; image build or first task launch is the effective check.

Choose **Settings > Executors > Docker**. The current UI requires an image tag, Dockerfile content, and a successful **Build Image** operation before it creates the profile. **Use defaults** supplies:

- image tag `kandev/multi-agent:latest`;
- `node:22-slim`;
- `git`, CA certificates, and `curl`;
- `/workspace` as the working directory.

The build request sends a single Dockerfile-only context to the configured daemon. `COPY` cannot see repository files. Every Dockerfile instruction runs with the daemon's authority, so profile creation is an administrative operation on that daemon.

At launch Kandev:

1. uses the profile's `image_tag`;
2. creates `kandev-agent-<execution-prefix>` with Kandev task/session labels;
3. bind-mounts a released Linux `agentctl` helper read-only at `/usr/local/bin/agentctl`;
4. publishes control and agent ports to random ports on Docker-host loopback;
5. runs the resolved prepare script, which normally clones attached repositories into `/workspace` and checks out the Kandev branch;
6. starts `agentctl` even if prepare failed, then creates the agent instance.

The repository workspace itself is not a normal host bind mount. For a local filesystem clone URL, Kandev temporarily mounts that local clone source read-only so the in-container `git clone` can read it. Images need the selected agent's dependencies; they do not need to contain `agentctl`.

The daemon connection comes from global Kandev configuration. At present, the client uses `docker.host` and optional `docker.apiVersion`. The accepted `docker.tlsVerify` and `docker.volumeBasePath` settings are not applied by the current Docker client/container manager. Per-executor `docker_host` values are also not used by this runtime.

Kandev selects the `agentctl` helper that matches the architecture of the agent image: Linux/arm64 for an ARM64 image, otherwise Linux/amd64. The daemon must be able to run the image, natively or with correct emulation. An ARM64 image uses only `KANDEV_AGENTCTL_LINUX_ARM64_BINARY` as a helper override. If you supplied an ARM64 helper through `KANDEV_AGENTCTL_LINUX_AMD64_BINARY` or `KANDEV_AGENTCTL_LINUX_BINARY`, switch to that variable.

Kandev passes each agent definition's CPU limit and, unless the Docker profile sets a memory limit, its memory limit to Docker. The memory limit is available in the profile's **Container limits** card; the CPU limit remains an agent implementation default. Apply additional daemon, cgroup, storage, and network policy outside Kandev when required.

</details>

### Container networks

Both Docker profiles have a **Container networks** card. It chooses which Docker networks a task container attaches to. Kandev never creates a network; every name must already exist on the daemon that will host the container.

**Primary network** is the network the container is created on, and the one Docker publishes its ports on. Kandev reaches the agent through a published port, so this must be a network that publishes ports. A `macvlan`, `ipvlan`, or `null` network is refused here, as is a network mode such as `host`, `none`, or a `container:` value. A missing network is refused too, and every rejection names the field and the reason before any container is created.

Leaving it empty uses the daemon's own default network, which is what Kandev did before the network was configurable. There is no global setting: a network name only means something on the daemon that owns it, and a Local Docker profile and a Remote Docker profile do not share one.

**Additional networks** are attached after the container is created and before it starts, so the agent sees every interface for its whole life. Any driver is allowed here, which is where a `macvlan` or `ipvlan` network belongs when a task container needs an address on your physical LAN.

**Gateway priority** selects which attachment provides the container's default route; the highest value wins. Set it when a secondary attachment would otherwise capture the default route and break the return path for the agent connection arriving on the primary network. Leave every priority empty to keep Docker's own choice. The field requires Docker 28 or newer; an older daemon ignores it rather than reporting an error.

### User namespace support

Profiles can enable **User namespace support** under the Dockerfile build card. When enabled, the container is launched with a tailored seccomp profile that relaxes namespace-related syscall restrictions, plus `apparmor=unconfined`. This allows agent runtimes that sandbox file edits via user namespaces (e.g., Codex's `apply_patch` → bwrap) to work inside the container.

The setting is **off by default**, only available on Docker profiles, and affects **newly created containers only**. Existing task environments must be reset for the change to take effect. See the [security ADR](../decisions/2026-08-18-executor-userns-security-options.md) for details on the exact syscall changes and security model.

### Credentials and security

> **Trust boundary:** A container is useful but not a hostile-code sandbox. The daemon has host-level power, bind mounts expose sources, agents can use injected secrets, and the default image has outbound network access. Kandev does not mount the Docker socket automatically. The User namespace support option relaxes container isolation. See the [security ADR](../decisions/2026-08-18-executor-userns-security-options.md).

<details>
<summary>Docker credential and security details</summary>

Docker profiles can inject resolved environment secrets. In **Kandev managed** mode, agent file-based authentication selectively seeds a per-execution directory under `<KANDEV_HOME_DIR>/agent-sessions/` and mounts that directory at the agent's expected config path. It does not intentionally mount the entire host home. Remote Docker seeds the same files, but delivers them into the container through the Docker Engine API instead of mounting a directory, so nothing is written to either the Kandev host or the remote host. **Use remote host credentials** skips these deliveries and uses the container image's existing login. See [Remote Credentials](#remote-credentials).

A container is a useful boundary, not a hostile-code security sandbox. The Docker daemon has host-level power, bind mounts expose their sources, the agent can use every injected secret, and the default image has outbound network access. Kandev does **not** mount the Docker socket into agent containers automatically.

Plain Stop preserves a healthy container for resume. For Remote Docker, a backend restart preserves the established container and workspace for resume, even when the agent has stopped or Kandev cannot restore the native conversation. Recoverable agent failure also retains the established container and workspace, including when the container was stopped externally. Internal account fallback and agent retries preserve the established container and uncommitted workspace files on both Local Docker and Remote Docker. A failed or cancelled resume that attached to an existing container follows the same rule; A new container is also retained when its first agent start fails or is cancelled, so **Retry runtime** can use it. A fresh allocation that fails before the agent start is requested still rolls back. This does not resend an interrupted prompt. A later launch reconnects to an existing running container, or starts one in a stopped/exited state; if reconnect fails, it creates a fresh container. Stale execution cleanup stops the container and preserves it for resume. Archive, delete, explicit force-stop, removal in the profile page, and **Reset Environment** can remove it. Inspect matching containers before manual cleanup:

```bash
docker ps -a --filter label=kandev.managed=true
```

A session that resumes after a failure can be blocked before the agent starts when agentctl cannot open its delivery journal. Kandev keeps the container, the journal, and the recorded execution identity, and reports the failure instead of opening a second writer or removing the lock. Retry after the previous owner has stopped. The reported reason distinguishes the cases:

- **Lock timeout**: another agentctl instance still owns the same session journal. Wait for that session to finish stopping, then retry. Do not delete `delivery.bbolt` or its lock file.
- **Permission denied**: the journal path or its directory is not readable or writable by the agentctl user. Fix the container's permissions or storage configuration.
- **Filesystem full or quota exceeded**: free space in Docker-managed storage. Compaction cannot succeed without writable space.
- **I/O failure or corruption**: inspect Docker storage health. Keep the container if the workspace is still needed; a corrupt journal is not a reason to delete the workspace.

Never remove a journal or force-remove a container as a routine recovery action. Those remove the evidence recovery needs and can discard unpushed work.

</details>

## Kubernetes

> **Cluster authority:** A Kubernetes profile uses an administrator-authored Pod or Sandbox configuration. A Sandbox can also use an operator-owned template or warm pool. These workloads can request powerful settings, and every injected task credential is available to the main container. Use admission policy, a dedicated namespace, a narrowly scoped API identity, and a separate workload service account.

Kubernetes maps each task to a namespaced Pod or Sandbox. A paused Sandbox retains its workspace while its Pod is absent. Each session has an independent agentctl instance, and Kandev reaches it through a process-local loopback connection. The backend can authenticate from an absolute kubeconfig path on the Kandev host or from its own in-cluster service account. It never falls back to a local executor when cluster configuration, admission, exec, or port-forward fails.

The current experimental matrix validates API and `agentctl` connectivity on Kubernetes 1.34.8 and 1.36.1 and runs the full lifecycle suite on 1.36.1. Other server versions have not yet been validated.

Choose **Settings > Executors > Kubernetes**. Only an administrator can create, change, delete, or test a Kubernetes executor or profile. Members can view and select configured profiles, start or resume their own authorized sessions, and read the sanitized session inventory. Administrator change and deletion confirmations use a global impact count without exposing cross-user task or session identities.

Opening a saved Kubernetes profile puts the shared cluster connection editor, connection test, and executor-wide active sessions before workload settings. The test uses current unsaved connection and profile values. Administrators edit both resources through one Save/Reset flow, while members see the same hierarchy read-only. Configured executor rows and task settings icons open the selected profile directly; the standalone connection route remains only for an executor with no profiles. Agent authentication under **Remote Credentials** is separate from the executor's **Cluster connection** kubeconfig or in-cluster mode. See [Remote Credentials](#remote-credentials).

Kubernetes Pod glyphs on Kanban cards and in task lists hydrate from the exact task/session status when they render, before any hover. While the page is visible, mounted indicators refresh automatically every 90 seconds and retry failed reads. Fine-pointer hover or keyboard focus shows a compact structured Pod summary; touch opens the same summary in a bottom Drawer without activating the task row. Duplicate indicators for the same session share the current read instead of issuing parallel requests.

Each executor fixes one namespace and connection configuration. Each Pod profile supplies one strict `core/v1` `PodTemplate`, a main-container name, `linux/amd64` or `linux/arm64`, and one workspace mode:

| Workspace mode | Persistence and ownership |
|---|---|
| Managed PVC | Kandev creates one claim for the task, preserves it across ordinary stop, backend restart, and Pod replacement, then deletes it only during task archive/delete cleanup after exact identity checks. |
| `emptyDir` | Fast Pod-scoped storage. It survives a main-container restart but is lost with the Pod, so a missing Pod cannot be recovered. No PVC permission is required. |
| Existing claim | Kandev verifies and mounts the named claim in the executor namespace. It never creates or deletes that claim. Concurrent-access safety depends on the claim and application. |

The starter template uses `ghcr.io/kdlbs/kandev:latest`, which is a moving tag. Pin a released `ghcr.io/kdlbs/kandev:X.Y.Z` tag or immutable digest for controlled environments. A custom main-container image must match the selected Linux architecture and provide `sh`, `sleep`, `git`, Node.js, npm, the selected agent CLI or its installation prerequisites, CA trust, and any repository build tools. It must also allow the runtime user to write `/opt/kandev`, `/run/kandev/home`, and `/workspace`; set a compatible user/group or Pod `fsGroup` when the storage driver requires it.

The repository also provides copyable `minimal`, `node-pnpm`, and `python`
worker recipes in [`k8s/worker-images`](../../k8s/worker-images/README.md) plus
strict [`k8s/presets`](../../k8s/presets/) examples. Build and smoke-test a
selected target with the pinned base image, then replace its image marker with
an immutable registry digest. The current Kind evidence covers Linux `amd64`
only. These files are profile inputs, not standalone Pod manifests; Kandev
continues to own bootstrap, credentials, runtime mounts, and the workspace.

On a Pod profile, Stop, including force-stop, removes only the selected agentctl instance. Other sessions and the task workspace remain available. Agent, main-container, and backend restarts preserve the Pod and workspace. Resume verifies the recorded name, UID, and complete ownership-label identity, creates a new local port-forward, and reconnects. Every managed create also carries a fresh 256-bit request nonce so an ambiguous API response cannot make Kandev adopt or delete a copied-label object. Task archive/delete cleanup deletes only the exact recorded Pod and, for managed storage, the exact Kandev-created PVC. A same-name object with another UID, ownership identity, or create nonce is left untouched and cleanup fails closed.

Saved executor connection settings are different from the recorded workload snapshot. Current kubeconfig/in-cluster credentials, context, and timeout are used to reach an existing session; changing them can restore or break reconnect and cleanup. Existing sessions continue to target their recorded namespace even if the saved namespace changes, and the saved namespace affects new task Pods only. Current Pod template, image, platform, main container, and storage settings also affect new task Pods only; additional sessions reuse the task's recorded workload. If Kandev must replace a missing Pod, it uses the recorded namespace and workload snapshot rather than the edited profile.

An executor cannot be deleted or changed into or out of Kubernetes while runtime inventory still references it. Clear the sessions through normal terminal cleanup first; deleting a profile does not mutate or destroy a retained workload.

The profile's **Active sessions** card also shows retained rows after Stop.
Separate session and Pod states explain whether the recorded session is active,
retained, terminating, terminal, missing, or unknown. Main-container CPU and
memory values are requests from the verified Pod spec, not actual usage or
cost. Stop preserves a resumable Kandev-managed workspace; Archive or Delete
can remove it. Kandev does not delete an operator-owned existing claim.

All sessions in a task share one credential trust boundary. Same-UID agents can read sibling credentials even when their profiles differ. Operators must trust every attached agent and revoke or rotate exposed credentials after compromise. See [Kubernetes](k8s.md#configure-the-kubernetes-executor) for the trust boundary, kubeconfig and in-cluster setup, the opt-in namespaced RBAC manifest, exact ownership labels, diagnostics, template rules, and recovery guidance.

### Run tasks with Agent Sandbox

Select **Sandbox** as the workload type to release compute when the last session stops. The existing **Pod** option works on clusters without the Agent Sandbox APIs.

1. Install the core Agent Sandbox v1beta1 API and controller in the cluster. Template and pool references also require the extensions API. Kandev targets release v1.0.12. [Upstream installation](https://github.com/kubernetes-sigs/agent-sandbox/releases/tag/v1.0.12)
2. In the Kubernetes profile, select an inline Sandbox or SandboxTemplate, a template name, or a warm pool name. Named resources must exist in the executor namespace. A direct template must permit unmanaged network policy. For a direct workload, select a managed PVC or an existing claim. Pools require a private managed workspace.
3. Run **Test connection** with the executor credentials. The identity needs Pod inspection and exec access. The port-forward transport also requires access to the Pod port-forward subresource. Direct mode requires get, create, patch and delete on `sandboxes.agents.x-k8s.io`. Template references need get on `sandboxtemplates.extensions.agents.x-k8s.io`. Pool mode needs get on the pool and template, get/create/delete on claims, and get/patch on bound Sandboxes. Allow get on the workspace PVC. For Sandbox profiles, the check verifies reconciliation and permissions. Live transport remains unconfirmed because streaming requests cannot require the verified Pod UID. Inline SandboxTemplate manifests must set `networkPolicyManagement: Unmanaged`.
4. Start a task. Stop releases the selected agent session. After the last session stops, the controller removes the Pod. The **Paused** state confirms suspension. An open terminal stays disconnected while the Sandbox is paused. Use **Resume** or create a new terminal to start compute for the same workspace. **Active sessions** lists each task by title. After the first successful launch, Reset replaces compute and retains the Sandbox workspace. Archive and delete remove the task-owned workload and its managed storage. Kandev runs the configured cleanup script when it verifies a running worker. A paused Sandbox stays paused until deletion.

Opening or refocusing an idle-suspended Agent Sandbox conversation leaves it parked and preserves its workspace. Send a message to continue a waiting conversation. For a stopped or failed session, use **Resume** when that action is available. Actionable workflow events can still wake it automatically.

To configure a pool, start with a direct Sandbox that successfully launched on the same Kandev release. Copy its `spec.podTemplate.spec` into the operator-owned SandboxTemplate. Keep the main container command, arguments, ports and runtime mounts. For the pool layout, remove `subPath` from the `/workspace` mount and remove the `/var/lib/kandev` mount. Remove the task-specific workspace volume from the Pod spec. Copy its workspace entry from `spec.volumeClaimTemplates` with just the template name and storage spec. Omit task identity labels and annotations. Give the pool its own network policy and reference the template by name.

A pool can supply its own private workspace claim template. A claim that requests its own volume claim template cold-starts. **Unknown** status means Kandev could not verify the workload. Check access and controller conditions before retrying.

## Sprites.dev

Kandev supports Sprites 1 and Sprites 2. It reads the version from each sandbox and uses the matching private connection. If your organizations use different versions, create a profile for each organization with its own token. Switching the local CLI organization leaves saved profiles unchanged.

> **Protect your credentials.** Use a trusted sandbox. Setup scripts and agents can use all of a selected host GitHub account’s token permissions, including access to other repositories. Kandev applies configured network rules before uploading credentials on a fresh launch. If the rules are invalid or the provider rejects them, fix the rules or token permissions before retrying.

Sandboxes created by older Kandev releases may still contain the Sprites account token. Rotate that token in Sprites.dev and update the secret selected by this profile before reusing those sandboxes.

<details>
<summary>Sprites.dev details</summary>

### Configure

1. Open **Settings > Executors** and choose **Sprites.dev** under **Create New Profile**. You can also choose **Add** on the Sprites.dev executor page.
2. Name the profile. Under **API Key > Secret**, select a personal global secret or choose **Create new secret** to save your Sprites token. Kandev uses that secret for `SPRITES_API_TOKEN`.
3. Choose **Test Connection** to check the token, list sandboxes, create a temporary sandbox, run a command, and delete the temporary sandbox. The check creates a real sandbox. After the sandbox is created, Kandev attempts cleanup even if a later step fails.
4. Under **Sprites version**, choose the version your Fly.io organization uses for new sprites. With **Sprites 2**, you can also choose the size and idle behavior.
5. Review remote credentials, Git identity, scripts, and network policy, then choose **Save changes**.

### Sprites version

Fly.io sets the version for the whole organization, under **Settings** in its dashboard. Choose the same version in Kandev. Your choice here does not change the organization. Profiles use **Sprites 1** until you change them.

**Sprites 2** shows these settings. They apply to new Sprites. Existing tasks keep the Sprite they have.

| Setting | Range | Notes |
|---|---|---|
| CPU | 1 to 16 vCPU | |
| Memory | Up to 32 GB | Above 16 GB, a Sprite stops when idle and cannot suspend. |
| Disk | Up to 1024 GB | The disk cannot shrink after creation. |
| When idle | Suspend, Stop, Keep running | **Suspend** continues processes where they left off. **Stop** keeps files, but processes may restart. **Keep running** is billed the whole time. |
| Idle after | 10 seconds to 24 hours | Hidden while **Keep running** is selected. |

**Sprites default** leaves a setting to Sprites.dev. If you choose resources but the organization still creates Sprites 1 sandboxes, the task starts with a warning and without your CPU, memory, disk and idle settings. Turn on Sprites 2 for the organization in Fly.io, and check that the profile's token belongs to that organization.

### Use a host GitHub account

On a single-user installation with authentication disabled, sign in with `gh` as the OS user running Kandev. Under **Remote Credentials > Host GitHub CLI account**, select a github.com login and save. Remove any competing GitHub token first. The retired host login method stays disabled until you choose an account.

Choose **Disabled** to stop sharing with new processes. Revoke a compromised credential at GitHub. Changing this setting cannot revoke a token already in use.

Kandev checks the selected login again on launch and resume. If authentication fails, sign in again on the host and retry. Inside the agent, check `gh api user --jq .login` and `gh pr comment --help` for `--attach`. Older Sprites need network access to GitHub release downloads for a verified CLI upgrade. The host CLI stays unchanged. Repository permissions still determine whether uploads succeed.

With write access, run `git push` from the agent on the generated task branch. Git sets the upstream on the first successful push. To check tracking, run `git branch -vv`. Starting a new agent in a retained Sprite also repairs older checkouts that track only the base branch. Reconnecting to an already running agent keeps its current settings.

Kandev preserves custom push destinations and explicit Git settings. If authentication fails, check `gh api user --jq .login` inside the agent, confirm the account can write to the repository, and check that `origin` uses GitHub HTTPS. Branch protection rules still apply.

### Other authentication options

By default, Sprites profiles leave host GitHub logins on the host. In **Kandev managed** mode, Kandev may copy explicitly selected agent credential files, resolve selected Kandev secrets into agent environment variables, or run an agent auth setup script. **Use remote host credentials** leaves provider authentication to the Sprite instead. See [Remote Credentials](#remote-credentials). A profile-selected GitHub token is an unmanaged override. With **Managed workspace credentials**, an attached GitHub repository uses the workspace credential broker. With **Inherit executor Git credentials**, configure Git credentials for the Sprite because Kandev injects no broker helper. Set `githubCredentialBroker.publicBaseUrl` (or `KANDEV_GITHUB_CREDENTIAL_BROKER_PUBLIC_BASE_URL`) to an HTTPS Kandev URL reachable from remote executors. Managed launches receive automatic lease recovery by default. The signer uses the installation's `data/master.key`; the sensitive `githubCredentialBroker.reissueSigningKey` setting remains an optional override, and `githubCredentialBroker.disableReissue` suspends capability issuance and exchange. Preserve the matching `master.key` with the database to keep encrypted secrets and outstanding default capabilities usable. A 30-day execution capability is a bearer, so treat the remote sandbox as trusted. The broker uses `/api/v1/git/credentials/resolve` and `/api/v1/git/credentials/reissue`; the older GitHub paths remain compatibility aliases. These settings are independent of GitHub App registration. A credential file transfer error can stop launch. Check setup warnings if the agent later fails to authenticate. Use a scoped provider token and least-privilege repository credentials.

### Go build environment

For a Go-heavy repository, you can opt one Sprites profile into conservative Go runtime settings by adding these environment entries in **Settings > Executors > Sprites.dev**:

| Variable | Example value |
|---|---|
| `GOMEMLIMIT` | `4GiB` |
| `GOMAXPROCS` | `2` |
| `GOGC` | `50` |

These are examples to measure against your build. Kandev passes selected profile values to setup, the agent process, and its managed controller. Commands they start, including Go builds run through repository scripts or `make`, inherit the environment unless a tool replaces it. Unconfigured profiles receive no Go defaults, and the settings do not change other executors. Editing a profile does not change the environment of processes that are already running.

`GOMEMLIMIT` is a soft target for Go runtime-managed memory in each process; it is not a memory cap for the whole Sprite and can be exceeded. Use provider resource limits when you need a VM-level bound.

### Launch and recovery

Network rules are stored in `sprites_network_policy_rules` as JSON entries with `domain`, `action` (`allow` or `deny`), and optional `include`. Kandev applies them only on fresh sandbox creation, before uploading credentials or running preparation. A malformed policy or provider failure aborts launch rather than continuing without the configured policy. Provider semantics remain authoritative; verify the resulting policy with the provider.

Fresh launch creates a sandbox named `kandev-<execution-prefix>`, uploads the Linux/amd64 `agentctl`, uploads credentials, runs prepare, starts the controller, and opens a local proxy to its control port. The current Sprites path does not probe sandbox architecture; it assumes x86-64. A failed fresh launch destroys the new sandbox. Choose **Resume** to reconnect to the recorded sandbox. Kandev can restart a missing managed controller when it verifies the saved workspace and confirms the previous agent is inactive. A custom controller requires manual recovery. Keep Python 3 and `flock` available for the recovery checks.

On Sprite 1 and Sprite 2, **Standby** means the provider reports a warm Sprite. **Sleeping** means it reports a cold one. Opening an eligible idle conversation in the foreground reconnects to its original workspace without sending a message. The cloud shows the environment state. Check the conversation separately to see whether the agent is connected.

If the status is **Unknown**, use **Retry** to check again. Manually stopped conversations stay stopped. If Kandev cannot verify the previous session, open recovery details before choosing **Resume**.

If **Resume** reports that the controller cannot reclaim an idle instance, the installed `agentctl` may predate the ownership check. Kandev leaves the workspace and other sessions in place. Ask the Sprite administrator to verify that all sessions are idle, preserve the workspace and session journals, and upgrade the controller on that same Sprite to the version shipped with Kandev. Retry **Resume** after the upgrade. **Reset Environment** can destroy the sandbox.

If the sandbox is missing, a session that requires its original workspace stops with an error. When fresh provisioning is allowed, Kandev warns and creates a sandbox on the recorded branch. Uncommitted files from a deleted sandbox cannot be restored.

Backend shutdown closes the local proxy and leaves the remote agent working.
Automatic startup recovery reconnects only to the recorded sandbox and agent.
It preserves unavailable resources for a later retry and does not provision a replacement or send a prompt.

In new sandboxes, agents that run through `npx` start with the Node.js installed in the sandbox, outside your repository. A `mise.toml` or `.tool-versions` file does not stop them from starting, and Kandev does not trust the file for you. If Kandev cannot find that Node.js or the package has no Node.js executable, the agent starts as before. A sandbox kept from an earlier Kandev version keeps its old `agentctl`. Upgrade the controller on that Sprite, or use **Reset Environment**, which destroys the sandbox and its uncommitted files. Commands that the agent runs still follow your repository, so they can fail until you add `mise trust` to your prepare script. Agents without a pinned version may use the sandbox's Node.js for their commands too.

Plain Stop preserves the sandbox and workspace for resume. Archive/delete terminal stops attempt to destroy it, and the profile page can list and explicitly destroy Kandev-named sandboxes with the selected provider token. **Reset Environment** first uses the token secret reference recorded with the sandbox at launch, including after a backend restart. If that reference is unavailable, reset falls back to the profile's current `SPRITES_API_TOKEN` secret or value. A typed 404 or exact `sprite not found` response proves the sandbox is gone only when reset used launch-bound token metadata. A 404 from the profile fallback is ambiguous because the profile may now point to another account, so reset reports a cleanup error and keeps the environment record. Restore the launch credential or the matching profile token, then retry. Provider retention, quotas, network behavior, and billing remain provider-dependent. Destroying a sandbox out of band breaks any session that still references it.

</details>

## SSH

Guarded workflow changes require a usable selected credential for the destination agent profile. The check uses the current user's personal Global visibility, current Org policy, or the eligible binding for an effective workspace-provided input. An agent-profile `ANTHROPIC_API_KEY` binding satisfies the check without a duplicate executor binding. See [Agents and profiles](agents-and-profiles.md#environment-variables-and-secrets) for profile environment guidance.

> **Trust boundary:** Verify host fingerprints independently. Managed connections pin both destination and bastion keys. An unknown or changed key requires review in **Access**. Remote credential transfers write sensitive material under the remote user's home.

<details>
<summary>SSH details</summary>

SSH is implemented as a separate remote connection per session. Kandev uploads a platform-matched `agentctl` helper over SFTP, starts it in the remote task directory, and forwards its port to local loopback.

### Host requirements

- Linux `amd64`/`arm64`, macOS `amd64`/`arm64`, or Windows x64 (`windows/amd64`);
- SSH public-key authentication and SFTP;
- `bash` on Linux, `zsh` on macOS, or `powershell` on Windows by default, or a compatible configured login shell (on Windows, only `powershell` or `pwsh`; on Linux and macOS, a PowerShell shell fails the launch);
- TCP forwarding enabled by `sshd` and enough `MaxSessions` capacity;
- the selected agent command already installed and visible to a login shell;
- writable remote home and adequate disk/process capacity.

Released Kandev bundles include helpers for all five supported platforms. The full automated SSH task E2E target currently exercises a Linux/amd64 container. Windows CI runs the generated PowerShell through `cmd.exe`, as stock Windows OpenSSH does. Other platform gates and helper selection are unit-tested.

### Windows hosts

Kandev runs every remote command on a Windows host through PowerShell, so the stock OpenSSH configuration works: `DefaultShell` can stay `cmd.exe`. The host needs:

- the built-in OpenSSH Server with its `sftp` subsystem;
- Windows PowerShell 5.1 or PowerShell 7 (`pwsh`);
- Git for Windows and the agent CLI on the user or machine `PATH`;
- permission for the SSH user to start processes through WMI (`Win32_Process.Create`), which a default local account has.

Kandev starts `agentctl.exe` through WMI. Windows OpenSSH ends every process that an exec channel started when that channel closes, so a process started directly would not survive.

On a Windows host:

- The default shell is `powershell`; choose `pwsh` in the connection's shell setting to use PowerShell 7. Any other saved shell, including `cmd`, Git Bash, MSYS2, and Cygwin, fails the launch before preparation.
- Profile prepare and cleanup scripts run as PowerShell. An empty prepare script uses Kandev's Windows default, which clones or reuses the task checkout and selects the Kandev branch, or the branch or pull request you chose for the task.
- Kandev keeps its files under `%USERPROFILE%\.kandev`. The helper is `bin\agentctl.exe`, and task directories are under `tasks\`.
- A helper upgrade renames a running `agentctl.exe` aside, so sessions that still use the old helper keep running.
- Stop forcibly ends the controller's process tree, because Windows has no graceful stop signal. The next controller start removes the temporary files that a stopped controller left in `%TEMP%`.
- The task terminal panel opens a PowerShell session in the task directory.

<details>
<summary>Not supported on Windows hosts</summary>

- ARM64 Windows hosts. They fail the connection test as an unsupported platform.
- Remote Docker and CLI passthrough.
- Task-directory reclamation. Kandev keeps the directory and records the cleanup as skipped (`unsupported_platform`).
- Agent remote-authentication setup scripts. They are POSIX shell scripts, so Kandev skips them and logs a warning.
- WSL as a Windows host. Run `sshd` inside the WSL distribution and connect to it as a Linux host instead.
- Paths that contain `%NAME%` sequences, which `cmd.exe` expands.

</details>

If Microsoft Defender quarantines the uploaded `agentctl.exe`, launches fail after a successful upload. Allow `%USERPROFILE%\.kandev\bin` in Defender, or use your organization's approval process for the helper.

### Set up an SSH connection

See [Manage SSH connections and executors](ssh-connection-manager.md) for the full setup and recovery guide.

SSH connections are enabled by default. An administrator manages the connections that SSH executors use.

1. Open **Settings > Executors > SSH connections** from the settings tree. You can also select the full-width **SSH connections** card before **Profiles** on the Executors page. The entry is available even before you create an executor profile. The **Connections** and **Identities** tabs below the manager title list saved items with their status and identifying details. The **New connection** or **New identity** action sits beside those tabs on desktop and below them on phone. Old `/settings/ssh-connections` bookmarks redirect here.
2. Select **New connection**. Enter a name, host, port, and remote account. Select an identity, or choose **Create identity** beside its field. This saves the connection details before opening identity creation. Generate an Ed25519 key or import a private key, entering its passphrase when needed. Creation returns with the new identity selected; select **Save changes** to store that selection. **Cancel** returns without changing it.
3. Open the saved connection. Its page shows the SSH endpoint, status, selected identity, and any bastion. Select **Edit** to change those settings. To establish trust, select **Inspect host key** and compare the fingerprint with the host console or administrator. Select **Trust this host key** only after it matches. The **Server key** row in **Access** displays the saved fingerprint. A matching inspection shows its result in the same section. A changed key shows the old and new fingerprints. If a retained session holds the old key, choose **New connection** for the replacement server and verify its key separately.
   - **Test SSH access** attempts an SSH login with the selected identity. The connection page keeps the last completed result and its time after reload. If the account rejects the key, it shows the failure and available recovery actions. A retry replaces the result.
   - In **Access > Local checks**, select **Check setup** to inspect the saved host, port, user, trusted key and identity on the Kandev host without attempting an SSH login. For a bastion, it checks both hops. Problems appear below the control, grouped by hop, with available remedies. You can inspect the host or open and close key installation and still see the report for the same connection revision.
4. If the remote account needs the public key, select **Install public key** on the connection page. A dialog opens on desktop and a bottom sheet opens on phone. Choose **Use SSH password**, **Use an existing identity**, or **Copy public key**. The copy option shows the public key and manual installation instructions. For assisted installation, enter the existing access details and select **Review installation**. Check the remote account, optional bastion, server fingerprint, and public key fingerprint. Only the final **Install public key** action changes the remote account. Enrollment preserves existing keys and restrictions, does not use `sudo`, and verifies access with the selected key. Back, method changes, and leaving the form clear the password. Installation clears it before sending the request. Leaving a pending operation does not cancel remote work. An earlier failed installation is available under **Last installation attempt**. If the result is uncertain or access could not be verified, check the remote account and test access before another attempt.
5. In the SSH executor editor, choose a saved connection and run **Test executor** before saving. Unfinished connections stay in the picker with their next step. For a trusted, untested connection, the action first checks sign-in and then the remote platform. A check mark confirms SSH login and support for the remote operating system and architecture. Multiple profiles can reuse the same connection. **SSH verified** records authentication for the saved settings; it does not guarantee current reachability or executor tool readiness. Run **Test SSH access** for a fresh connection check.

If you start from an SSH executor editor, **Manage connections** keeps the entered name, connection selection, and new-profile owner while you finish connection setup. **Return to executor** keeps the original connection selection. **Use connection** selects the ready destination you are viewing. Both return actions require a fresh **Test executor** before you save the profile. If another administrator changed the profile during setup, discard the draft and reload its current settings before continuing.

The unsaved executor draft exists only in the current settings session. Saving or discarding the profile, leaving this setup flow, signing out, or reloading clears it. Saved connection details remain available after reload. Secret inputs are cleared when you leave identity creation and are never restored with the draft.

Managed keys are encrypted with Kandev's master key and work after restart without a shell's `ssh-agent`. Existing backend key-file and agent-socket references remain available.

For a bastion, first create, trust, and test its own direct connection. Edit the destination, expand **Use a bastion**, and select it under **Connect through a bastion**. Each hop has its own account, identity, and trusted fingerprint. Only one direct bastion hop is supported; credentials are not forwarded and a failed bastion connection never falls back to a direct destination connection. **Create bastion** preserves the destination details while you configure the bastion. Return to the destination, select the ready bastion, and save the change.

#### Upgrading existing SSH executors

Kandev converts saved SSH executor settings into shared connections at startup. The executor, its profiles and their task links keep their IDs and names. Conversion uses local settings and works while the remote server is offline. A key-file reference continues to point to the same file. A reference to the default SSH agent uses the socket available to the backend when it connects.

The first launch checks the saved server fingerprint, signs in and checks the remote platform. For a bastion, Kandev also requires an exact trusted key for that host and port. If a server offers several host keys, Kandev uses the key that matches the saved fingerprint. If trust is missing or a fingerprint changed, open the saved connection, verify the affected server with its administrator, and review its key. After changing a route, return to the executor, select the repaired connection, run **Test executor**, and save. If an agent or server is temporarily unavailable, restore access and retry.

Before upgrading, take a consistent database backup and keep the matching master key. To roll back, stop the upgraded instance and restore the backup and matching key with the previous binary. Changes made since that backup belong to the upgraded database.

#### Recovery and credential custody

Back up the database and its matching `master.key` together. A database restored without its matching key cannot decrypt managed identities. Kandev does not export managed private keys or automatically revoke public keys from remote hosts. Deleting an identity or connection does not modify remote `authorized_keys`.

**Outcome unknown** means enrollment was interrupted and the key may already be installed. Inspect the remote account and test SSH access before explicitly starting another attempt. **Installed, unverified** likewise requires checking access rather than assuming installation failed. Enrollment refuses unsafe file permissions, symlinked SSH files, and an existing enrollment lock. Verify ownership and permissions on the remote account; remove a stale lock only after confirming no enrollment is active. Changing credentials does not bypass a filesystem or lock failure.

Enrollment failures identify the destination or bastion when that information is available. An authentication rejection does not prove that the public key is missing. Cancelling the confirmation clears the one-time password. Changing the approved route also clears the password and removes the old enrollment result from the setup view.

Select **Delete** beside **Edit** on a saved item, then confirm. Connections and identities cannot be deleted while referenced. An identity’s details show the connections, executors, and retained sessions that use it, including connections reached through a bastion. Open the linked management pages to resolve those dependencies before retrying deletion. Transport changes are blocked while live or recoverable sessions depend on either hop; display-name edits remain available. Changing a host key requires independent verification and a new explicit trust action.

To disable SSH executors, turn off **SSH Connection Manager** in **Settings > System > Installation controls** and restart, or set `KANDEV_FEATURES_SSH_CONNECTION_MANAGER=false` and restart. Local conversion still runs. The switch blocks SSH executor connections, including remote recovery and cleanup, until you enable it again. It is on by default in every shipped profile and remains independent of other installation controls.

### SSH workload settings

The profile editor exposes remote shell and agent-readiness checks. Backend/API configuration also recognizes `ssh_workdir_root` (default `~/.kandev`) and `ssh_shell`; the current profile UI exposes `ssh_shell` but not a workdir-root field.

The remote-auth card is built from the currently enabled agents. Depending on an agent's declared methods, it can copy selected local credential files, resolve a stored secret into that agent's authentication environment variable, or run an agent-specific setup script on the remote host. These deliveries apply only in **Kandev managed** mode; **Use remote host credentials** reuses the destination login instead. See [Remote Credentials](#remote-credentials). GitHub can use an explicitly selected `GITHUB_TOKEN` secret as an unmanaged profile override; Kandev does not copy the host-active `gh` token.

Org-backed managed authentication rechecks the active actor and the task's current workspace before delivery, including recovery. Kubernetes recovery defers when saved actor authority is unavailable; it does not silently omit an Org credential. Independent stop and cleanup permissions remain available. Compute-provider provisioning tokens remain personal.

For Claude, the card offers two independent stored-secret choices: `CLAUDE_CODE_OAUTH_TOKEN` and `ANTHROPIC_API_KEY`. Select the route that matches the account on the remote host. You can save both choices independently; clearing one does not convert or clear the other. The API-key route sets `ANTHROPIC_API_KEY` for the child process and does not create an OAuth credential file. The OAuth route keeps the existing remote credentials-file setup.

Profile environment entries use personal Global or eligible [Org secrets](team-access.md#org-secrets) as direct references, or [workspace-provided inputs](team-access.md#workspace-provided-profile-credentials). A selected managed authentication method resolves the stored secret's own scope instead: it can use a Global secret or a Workspace secret that the task's authorized workspace can access, and a foreign or inaccessible Workspace secret blocks admission. Kandev checks the selected binding when it previews or applies a guarded workflow change. A missing, deleted, unreadable, empty, or unauthorized binding blocks the change before the task moves. An agent-profile `ANTHROPIC_API_KEY` binding satisfies this check without a duplicate executor binding. This check validates configuration only. It does not contact Anthropic and does not prove that the provider accepts the credential.

OpenCode V1 credential copies merge top-level provider entries with the existing remote `auth.json`. Remote-only providers remain, and the selected host entry replaces the same provider on the remote. If either file is unreadable or is not a JSON object, Kandev leaves the remote file unchanged and reports the credential-copy error.

For managed OpenCode V2, **Copy auth files** bootstraps an empty session credential store through the CLI before ACP starts. This method requires managed V2 2.1.2 or newer and an agentctl worker advertising the credential-bootstrap capability. Native/custom V2 launchers are unsupported for this method. These requirements do not raise the minimum version for launches without credential provisioning.

Sign in with V2 under the Kandev controller's OS account and its configured `HOME`/XDG environment before the first bootstrap. The controller captures that environment at startup. The destination uses the session's effective environment, including its credential-store overrides. Existing accounts, refreshed tokens, and active-account selections belong to the destination: restarting an already provisioned session does not export controller credentials, and changing the controller's active account does not switch existing sessions. A saved account is not proof that the provider still accepts it.

An interrupted import leaves a secret-free pending marker beside the CLI's credential database. Retry the launch with controller credentials available to complete the merge; partial imports cannot count as completed bootstrap. Unknown status, unreadable state, incompatible workers, and import errors stop launch. Do not remove the marker to bypass recovery. Retaining a workspace alone does not retain provider history or recover a lost Kubernetes bootstrap environment.

To reauthenticate or switch accounts in an existing session:

1. Stop the agent and open an executor shell using that session's effective `HOME`, XDG variables, and any `OPENCODE_DB` override.
2. Use the same pinned managed OpenCode V2 version as the session. Run `auth login --standalone` to authenticate, or `auth switch <integration> <credential> --standalone` to select an existing credential by ID or label. These are subcommands of that pinned CLI, not a different system-installed OpenCode.
3. If a revoked account must be removed, explicitly choose it with `auth logout <integration> <credential> --standalone`, then log in again. Preserve unrelated accounts and session history.
4. Restart the session. If a pending bootstrap still exists, first retry its import successfully; account recovery does not bypass that state.

Legacy file transfers write sensitive material under the remote user's home and are best-effort; selected V2 provisioning must succeed before launch. Verify authentication on the remote after saving. Although the profile editor also stores Git name/email controls for SSH, the current SSH runtime does not apply them; configure Git identity on the remote host yourself.

Pi credential copies merge `~/.pi/agent/auth.json` the same way, by provider. Pi can also take an API key for Anthropic, OpenAI, Gemini or OpenRouter from a stored secret; a credential in the remote `auth.json` takes precedence over it. The **Copy Pi settings and models** bundle copies `settings.json` and `models.json` from `~/.pi/agent`; `models.json` can hold inline API keys, which the copy carries. Kandev reads the default agent directory and ignores `PI_CODING_AGENT_DIR`. On Local Docker, managed mode mounts the per-execution session directory at `/root/.pi` and seeds `auth.json` only when the profile selects **Copy auth files**; legacy implicit profiles keep automatic seeding. Executor mode copies only the bundle.

Kandev copies selected bundle files during fresh provisioning or environment reset. A warm resume keeps remote edits to these files.

</details>

### CLI passthrough

Enable **CLI passthrough** on the selected agent profile to use its terminal UI
on the SSH target. Passthrough is unavailable on Windows hosts. The CLI runs in the remote task workspace. Install and
authenticate that CLI on the target before starting the session. A custom
prepare script is not required. Environment variables follow the same SSH
credential forwarding policy as ACP sessions.

The agent terminal sends input, resize, and interrupt actions to the remote
PTY. Closing a browser tab preserves the process. Reconnecting restores recent
output and keeps the same process. Desktop and phone use their existing agent
terminal controls.

Kandev prepares MCP files on the target and uses the remote controller's
loopback address. It preserves existing user configuration and files claimed
by another session. It does not write global agent configuration.

Cursor and Pi use workspace MCP files. If another session claims a different
controller URL in that file, preparation fails. Stop that session before
retrying, or use a separate task.

When you reset an SSH agent, Kandev stops its CLI before applying changed MCP
settings. If preparation then fails, the CLI stays stopped. Resolve the
configuration conflict before you resume the session.

After a backend interruption, **Resume** reconnects to a verified live remote
CLI. If that process is absent, Resume uses the preserved workspace and the
agent's conversation resume options. Missing authentication or uncertain
ownership blocks replacement. If the retained helper lacks passthrough
support, update Kandev and start a fresh session.

### Inspect and remove task directories

Open the SSH executor in **Settings > Executors**, then select **Scan host** under
**Task directories on this host**. Scanning is on demand. The list shows directories
under the configured workspace roots, known sizes, task ownership, and the last
recorded cleanup result. An unavailable size is not zero, and a listed directory
is not necessarily safe to remove.

Archive an active task before selecting **Remove**. Confirm the directory and host
in the dialog. Removal permanently deletes the directory, including ignored files.
If the owner is unknown, you must also acknowledge that another Kandev installation
may own it.

Kandev checks ownership again and preserves directories with active borrowers,
running controllers, uncommitted changes, unpushed commits, or stashed changes.
An inconclusive check also preserves the directory. Manual removal does not change
the profile's automatic cleanup setting or run its cleanup script.

If the connection changes, review a new **Scan host** result before trying again.
A failed rescan leaves the previous rows visible but disables removal. Windows
hosts can be scanned, but directory removal is not available.

### Repository sources and cleanup

> **Cleanup:** SSH task directories stay by default. A profile can enable task-directory reclamation after terminal archive or delete. Reclamation removes ignored files, including secrets. Keep required ignored data elsewhere. Windows hosts never reclaim task directories.

<details>
<summary>SSH repository source details</summary>

SSH materializes the primary attached repository at the remote task-workspace root and additional repository sources in direct child directories. The default prepare script initializes or reuses the root checkout, verifies the configured origin, fetches the base branch, runs repository setup, and lets Kandev's managed postlude select the task branch. A stored profile script replaces that default and must leave the same verified primary checkout before `agentctl` starts. Existing matching checkouts retain local commits and untracked files; a different origin, missing checkout, failed script, timeout, or cancellation fails the launch before a controller is started. Ensure the remote host has the required Git credentials and can reach every selected remote; folders cannot be attached to SSH tasks.

The runtime preflights the selected agent command and reports an installation hint when missing; it does not install the agent or its toolchain. Only these resolved credential environment names are forwarded to the remote agent: `CLAUDE_CODE_OAUTH_TOKEN`, `ANTHROPIC_API_KEY`, `OPENAI_API_KEY`, `GEMINI_API_KEY`, `GOOGLE_API_KEY`, `OPENROUTER_API_KEY`, `CURSOR_API_KEY`, `AUGMENT_SESSION_AUTH`, `META_API_KEY`, `WINDSURF_API_KEY`, `XAI_API_KEY`, `GITHUB_TOKEN`, and `GH_TOKEN`. Arbitrary profile variables and control-plane process variables are not forwarded to that agent process. Agent-specific auth setup scripts can still consume a selected stored secret and materialize their own remote login state.

Stop attempts to stop the session's remote `agentctl` and removes only the remote session-runtime directory. It then closes forwarding and SSH. Terminal archive/delete jobs run the profile cleanup script first. A cleanup-script error does not block controller teardown. Plain Stop skips the script and keeps the task workspace for resume.

Task-directory reclamation stays off by default. When enabled, terminal archive/delete cleanup removes a task directory only after all Git safety probes pass. Reclamation removes Git-ignored files, including `.env` secrets. Move required ignored data outside the task directory before you enable the setting.

Default SSH preparation creates or reuses a standalone checkout at the task root. Custom scripts or existing repositories can use linked worktrees. For a linked worktree, Git checks the task's `HEAD` and stashes whose recorded branch matches its current branch. Reclamation leaves the shared repository and other worktrees intact. For a standalone clone, Git checks every local branch and stash. Unknown layouts, nested repositories, unknown stash attribution, locked worktrees, and checkouts with submodules stay on disk. Reclamation requires Git 2.36 or later for its complete probe set; safe path detection alone requires 2.31. Older Git preserves the directory but does not affect SSH launch support. Kandev does not sweep old task directories.

The cached helper and checksum at `~/.kandev/bin/agentctl` and `agentctl.sha256` remain for later sessions. Periodically audit remote processes, session directories, and `<workdir-root>/tasks/`. An explicit **Resume** reconnects to SSH and reuses a live recorded PID when possible. Otherwise Kandev starts a fresh remote controller and runs preparation again. Use **Restart session** when a retained live process needs fresh launch credentials; it stops the current process and launches a new one in the same session.

When a receipt proves that the recorded controller is absent, Resume starts a
new controller in the preserved task workspace. This also applies after a
verified Linux host reboot. Resume uses the existing provider conversation and
refreshes the managed credential broker lease. If process identity, boot
evidence, or ownership is unknown or conflicting, Kandev blocks replacement
until you resolve the host or credential problem. The old session-runtime
directory can remain when the controller was already absent. Its receipt does
not prove that a matching pidfile owns the directory.

When an SSH executor becomes reachable, background cleanup can stop abandoned agentctl processes after checking their task and session ownership. Managed executors use their saved connection and host trust for this check. A disabled, unavailable, or changed managed connection cannot fall back to inline SSH settings. Background cleanup preserves task directories.
#### Controller recovery after session-directory loss

A managed Linux SSH launch records the controller's own process identity during
its authenticated handshake. Kandev stores that receipt with the session's
runtime record, outside the remote session directory, so it survives a backend
restart and the loss of that directory. Each launch attempt receives a new
generation, and a replacement controller never inherits a predecessor's
receipt. macOS launches keep the guarded pidfile stop because the race-safe
pidfd operation is Linux-only.

When a stop on a Linux host finds the recorded controller still alive but its
session directory gone, Kandev runs a private `agentctl ssh-reconcile` helper on
the host before any signal. The helper opens a Linux pidfd, verifies the recorded process birth
identity, launch generation, user, command, and workdir, confirms the directory
is still absent, and sends SIGTERM only through that handle. It never removes a
path, escalates to SIGKILL, or falls back to a numeric PID signal. A replaced
process, replaced directory, or unreadable evidence leaves the recorded runtime
and its cleanup inventory intact.

Outcomes of that recovery:

- **Stopped, or already absent:** cleanup settles the recorded owner.
- **Legacy launch with no recorded receipt, or a receipt that conflicts with
  the runtime record:** unresolved. Start the session again to record proof, or
  inspect the original host and stop that exact process under your own change
  control, then retry the same cleanup.
- **Unsupported pidfd kernel, permission failure, or unreadable process
  evidence:** unresolved. Fix host policy or SSH permissions and retry the same
  cleanup.
- **Controller still alive after SIGTERM:** unresolved. Kandev does not
  force-kill it. Confirm the process on the host before any manual action.

Reconciliation never publishes a bare-PID kill instruction. A directory that
reappears during recovery is preserved untouched, and one completed target
never erases another target that is still unresolved.

If a settled session’s remote controller dies while its SSH connection still answers, idle reclaim can release its runtime reservation after confirming the recorded process is absent. An unreachable SSH connection or inconclusive process check leaves the reservation unchanged; idle reclaim does not reconnect to establish absence.

Backend shutdown closes forwarding and SSH without killing remote processes or running cleanup.
Startup recovery reconnects to the recorded controller and verifies its authenticated session identity before replay.

If the SSH host restarted, Kandev can verify that the recorded controller and
its child processes are gone. It preserves the conversation, and the next
message can start a new controller. An unreachable host does not count as proof
that the controller stopped.

If SSH disconnects during a durable ACP prompt, Kandev tries to reconnect for up to five minutes.
It verifies the same remote controller and checks the saved output.
If the agent finished while offline, Kandev can recover the answer from the remote journal.
Kandev does not resend the prompt or start a replacement controller.

If automatic recovery stops, select **Retry connection** to check again.
Missing authentication, conflicting ownership, or unavailable evidence keeps recovery blocked.
A local Stop after transport loss can leave the remote controller running.
Check the remote processes before cleanup.

</details>

### Reachability

A background poller probes each active SSH executor's configured host on
`executors.sshReachabilityIntervalSeconds` (default 60s; see
[Configuration](configuration.md)) and records whether the TCP dial and SSH
handshake succeeded. The result (reachable, unreachable with a failure
reason, or unknown before the first probe) appears on the executor's
**Settings > Executors > SSH** page, including the probed host, how long ago
the last successful probe was (or that none has ever succeeded), and a manual
**Probe now** action.

If a task launches against a host currently recorded as unreachable, Kandev
publishes a `session.launch.warning` event for the launched session. The task's
chat panel shows an inline warning naming the host and the age of the last
successful probe before the attempt proceeds. The gateway keeps the latest
warning while the backend is running, so a later session subscriber receives
it too. Workflow and dependency launches use the same event path.

The probe deliberately does two things and no more: it reports what it
observed, and it never blocks or delays a launch on that basis. It does not
retry a failed connection immediately, and it does not move, reconfigure, or
otherwise repair a host that has become unreachable or changed address;
fixing the host or the connection settings remains an operator action.

## Lifecycle and cleanup

The task environment reports `creating`, `ready`, `stopped`, or `failed`; individual execution records have finer states. Stop is deliberately not synonymous with destroy for resumable Docker, Kubernetes, and Sprites environments.

If an initial launch fails or its owner disappears before creating workspace resources, the next explicit start or new session can prepare that same task or shared workspace again. A live launch retains its claim, and Kandev does not retry in the background. A failed environment with a recorded worktree, container, sandbox, repository inventory, or Kubernetes workload metadata requires **Reset Environment**. A child task that inherits a failed parent environment cannot reset or re-materialize it through a child launch; recover the owning parent environment first.

Use a task's **Reset Environment** action when you need a clean materialization. Kandev blocks reset while a task session is starting or running, can optionally push the current branch, and requests teardown of the recorded worktree, container, Pod/managed PVC, or sandbox. It normally keeps the environment record when teardown returns an error. For a Kubernetes Agent Sandbox, reset suspends compute and keeps the workspace volume. The next launch starts a new Pod on that volume. For Pod workloads, Kubernetes keeps an externally supplied claim. An ambiguous UID or owner blocks deletion. Sprites reset first uses launch-bound token metadata. If its recorded secret is unavailable, Kandev tries a cached token for the same execution and then the current profile token as a fallback. If only the profile fallback is available and the provider returns 404, reset keeps the environment record because the profile may belong to a different account. Restore the launch credential or matching profile token and retry. SSH reset leaves the remote task directory; reclamation runs only after terminal archive or delete when the profile option is enabled.

Before deleting any environment, push or otherwise preserve uncommitted work. Profile deletion and provider/daemon-side deletion can bypass normal lifecycle safeguards.

## Troubleshooting

- **Profile missing at launch:** ensure the executor is active, the profile still exists, and the task/workflow references the correct IDs.
- **Prepare reports failure but agent starts:** expected for Local, Worktree, and Docker; inspect the failed step output and retry commands inside the same environment.
- **Docker unavailable:** verify global `docker.enabled`, effective `docker.host`, daemon permission, image existence, and the released Linux helper path.
- **Docker clone fails:** test the clone URL, base branch, DNS, CA trust, and token scope from inside the selected image.
- **Contribution source fetch fails:** open the preparation details for the Git failure reason. Check the executor's network access after a timeout, its Git credentials after an authentication error, or whether the source branch still exists after a missing-branch error. Then retry setup.
- **Preparation warns about incomplete Git history:** the agent can start on the task branch, but diffs and rebases may need commits outside the shallow checkout. Restore access to the origin and fetch the full history before relying on those operations.
- **Kubernetes test fails at streaming:** check `pods/exec` and `pods/portforward` `get/create`, API proxy WebSocket/SPDY upgrades, probe-Pod scheduling, and image support for `sh`/`sleep`.
- **Kubernetes session cannot resume or clean up:** restore cluster credentials and context that can reach the recorded namespace, then compare the recorded Pod/PVC UID and complete ownership labels. Do not delete a same-name object.
- **Kubernetes workspace fails:** inspect StorageClass, quota, claim binding/access mode, volume permissions, runtime user, and Pod `fsGroup`; an `emptyDir` workspace cannot survive a missing Pod.
- **Sprite cannot resume**. Check that the profile token belongs to the original organization and permits private command execution. Check sandbox retention, quota and network rules. See [Sprites.dev](#spritesdev) for recovery limits.
- **SSH handshake fails:** test ssh-agent/key access, host fingerprint, bastion trust, SFTP, TCP forwarding, and remote OS/architecture.
- **SSH agent is missing:** run the reported `command -v` check through the configured login shell and install the agent on that host.
- **SSH cleanup is unresolved after the session directory disappeared:** inspect the recorded controller on the original host. Linux launches that recorded launch proof are reconciled automatically. Legacy controllers, unsupported pidfd kernels, permission failures, and controllers still alive after SIGTERM stay unresolved and keep the cleanup inventory. Do not kill by bare PID; confirm the controller's command, workdir, and launch generation first, then retry the same cleanup.
- **Disk usage grows:** inspect **Settings > System > Disk usage**, Docker containers, provider sandboxes, host worktrees, and SSH task directories that remain after cleanup.

Related guides: [Docker](docker.md), [Git Operations](git-operations.md), [Operations](operations.md), and [Windows Support](windows-support.md).

## Restrict executor availability

Instance administrators can disable executor types under **Settings > Executors >
Executor policy**. Plugin providers appear by name and can be restricted independently. **Remote Executor Providers** controls all present and future plugin providers. Disabling Worktree applies to Worktree tasks. Disabling
Local also disables Worktree, host terminals, agent login terminals, and
utilities that invoke agent CLIs on the backend host. Set up worker credentials
in the selected SSH, Remote Docker, Kubernetes, Sprites.dev or plugin executor profile before launching there. See
[Disable executor types](configuration.md#disable-executor-types).
