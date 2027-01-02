---
title: "Agents and Profiles"
description: "Install agent CLIs, create profiles, manage runtime updates, and configure models, modes, flags, secrets, permissions, plugins, passthrough, and MCP."
---

# Agents and Profiles

An **agent** is Kandev's integration with a coding-agent CLI. A **profile** is its reusable launch configuration. Create separate profiles when model, credentials, or permissions need different trust boundaries.

The composer model picker shows the session's agent CLI logo beside the selected model and beside **Model** in the open popover. This identifies the CLI running the session, even when it supports models from several vendors.

The chat button shows the model name and, when the agent reports a single thinking level, its current value in muted text. Open the picker for other settings. For OpenCode, the button drops the connector prefix from long display names. Open the picker to distinguish matching model names from different connectors.

Agent authentication is separate from repository and integration credentials.

## Recover from provider authentication failures

An agent may need to sign in to its model provider before it can create or
restore a conversation. Complete that sign-in on the host and as the operating
system user that runs the selected executor. A local agent uses the Kandev
backend user's environment. A remote agent uses the remote executor's
environment.

When Kandev confirms a provider authentication failure, the session recovery
card names the configured provider and asks you to sign in on the named
execution environment. It shows each usable terminal login command with
**Copy**; protocol-only login methods are not shown as commands. Use any
provider sign-in link shown in the notice when one is available. Run the
command, then choose **Restart session** or **Resume** when it is offered.
Kandev keeps the recovery card until the agent confirms that it is ready.

Provider account sign-in does not grant repository access or authenticate an
MCP server. For those failures, check the repository's Git credentials and
environment or the MCP server's own authentication settings. See [Scope agent
profiles and MCP definitions](security.md#scope-agent-profiles-and-mcp-definitions)
for the separate credential boundaries.

## Quick path

1. Rescan or install the agent on the host running Kandev.
2. Authenticate it as the same operating-system user.
3. Create a profile and verify model, mode, permissions, environment, and executor compatibility.
4. Use the advanced sections only when you need passthrough, MCP, or custom launch behavior.

## Check sign-in on the Kandev host

In **Settings > Agents**, find the installed agent on the Kandev server.
For Claude Code, choose **Sign in** and finish the terminal steps. The login
dialog stays open. Choose its **Check sign-in** button to run the check, which
also closes the dialog. To check an existing login again later, select
the **Check sign-in** button on the agent row.

Open-source Kandev includes ChatGPT sign-in by default. For Codex ACP or
the enabled Codex app server, choose **Sign in**. The dialog starts the
ChatGPT authorization flow and shows the next step, so continue with the flow
it displays.
This connects the operating-system account running Kandev. Other jobs running
under that account can use the same login.

- In the desktop app, continue in the browser. If the browser does not open,
  choose **Open ChatGPT**. If the browser cannot return to Codex, choose
  **Use a device code**.
- From a phone or web browser, copy the displayed code, choose **Open ChatGPT**
  and enter the code on the authorization page. If device login is disabled,
  check your ChatGPT security settings or workspace policy. Use the browser
  option only on the machine running Kandev. Device codes work over a
  private network as long as Codex can reach OpenAI. You do not need to
  expose Kandev or publish a callback URL.

Return to Kandev. After approval, Kandev verifies the connection and closes
the dialog automatically. If your Codex version lacks the requested method,
choose **Use terminal** and finish with **Check sign-in**.

**For service operators**

Kandev does not check deployment eligibility.
[OpenAI excludes commercial and hosted services](https://learn.chatgpt.com/docs/app-server#auth-endpoints)
from Codex app-server authentication. If you offer such a service, use
OpenAI's [registered Sign in with ChatGPT integration](https://developers.openai.com/siwc)
instead. Kandev does not include that integration.

Start Task shows a sign-in note in its footer only when a matching host login
is needed. A successful check removes the note and keeps the draft for you to
start. On phones the note stays above the footer actions.
This applies when the selected Claude or Codex profile uses
the default credentials and the selected executor uses the Kandev host. This
applies to Local and Worktree profiles. Custom providers, profile credential
overrides, SSH, and container executors use separate credential contexts.
Use the executor's existing credential setup in those cases. The native
ChatGPT sign-in on the Kandev host does not copy a login to remote executors.

If a session cannot start because provider sign-in is required, its recovery
card names the executor recorded for that session. Complete sign-in in that
executor's environment, then use the available retry action.

## Agent page options

On **Settings > Agents**, open the page actions menu beside **Install agents**
and select **Options** to open Agent options. That menu also contains
**Agent runtime updates**, **Terminal**, **Rescan**, and **Add custom agent**.
Turn on **Hide disabled profiles from navigation** to remove disabled profiles
from the Settings navigation tree. Disabled profiles remain available
on the Agents page, and the preference applies immediately in this browser
profile.

## Install or detect an agent

Open **Settings > Agents** (`/settings/agents`). Kandev scans the host on which its backend runs, not the browser computer.

![Settings > Agents showing Ready, Sign in to use, and Other agents groups with profile counts, actions menus, and the Install agents button.](../screenshots/settings-agents.png)

The production registry currently shows Auggie, Claude, Codex, Copilot, Gemini, OpenCode, Amp, Qwen, iFlow (beta), Droid, Kilocode, Pi, Cursor, Kimi, Kiro, Qoder, Trae, `omp`, Devin, Grok, Hermes, Goose, Muse, Antigravity, MiniMax, FreeHand, ZCode, and Maki. An entry is usable only when its executable is supported on the current platform and available to the Kandev process. Development and E2E profiles can add mock agents that are not product integrations.

**Browse available agents** puts Claude, Codex, OpenCode, GitHub Copilot, Antigravity and Grok first when available to install. Existing Gemini and Cursor installations and profiles still work. For new setups, choose Antigravity or Grok.

For Claude, select **Install** to run Anthropic’s native Claude Code installer as the user running Kandev. This avoids global npm write permissions. Kandev manages the ACP bridge separately. If setup fails, check that the host can download the installer and write to the user’s home directory, then select **Retry** if the card is still visible. If Kandev already detects Claude, run `claude --version` as the service user. Fix any broken command earlier on the service’s PATH or rerun [Anthropic’s installer](https://code.claude.com/docs/en/setup) as that user, then refresh **Settings > Agents**.

Hermes launches with `hermes acp`. Install the required `hermes` executable from its **Settings > Agents** card, which runs the official Hermes installer. Hermes currently supports task and workspace sessions. Office-assigned skill injection is not yet supported.

Goose launches with `goose acp`. Its **Settings > Agents** card runs only the official `download_cli.sh` installer. Homebrew (`block-goose-cli`) and pip (`pip install goose-ai`) are manual alternatives. Configure your model provider with `goose configure`. Goose currently supports task and workspace sessions.

Grok setup is covered in [Use the Grok CLI](#use-the-grok-cli).

For Antigravity, select **Install Antigravity CLI** in **Settings > Agents > Browse**. If an existing standalone server hides the card, follow [Google’s CLI installation steps](https://antigravity.google/docs/getting-started/) as the user running Kandev and refresh **Settings > Agents**.

Kandev runs the vendor installer as the service user and verifies that `agy acp --help` advertises `--process-per-session` (CLI 1.5.0 or later). A failed check can leave the new CLI installed. Before retrying, check for an older `agy` earlier on the service’s PATH. In **Settings > Agents**, select **Sign in** to run `agy acp --login`. Local and worktree sessions launch with `agy acp --process-per-session`.

Existing standalone ACP servers keep their own sign-in and conversation storage. Keep the server and its harness together to resume older conversations. If they go missing, restore the pair from backup. Installing the CLI does not restore them. Kandev can still use an existing standalone installation when no compatible CLI is available. Remote and container executors use their own runtime and sign-in.

## Use the Grok CLI

Grok is the current xAI agent. Cursor stays available and is marked **Legacy** on **Settings > Agents**.

1. Install the unified Grok CLI from its **Settings > Agents** card. Setup runs the official installer on Linux and macOS. It installs into `~/.local/bin`. Setup reports an error if that directory is not on the `PATH` of the Kandev service, or if an older `grok` comes first on it.
2. Sign in as the same operating-system user with `grok login --device-auth`, or use the **Sign in** action.
3. Create a profile and choose a model. The model list and its settings come from your account.

A legacy Grok 1.x installation keeps working in chat. Install the unified CLI to use the terminal; see [What's new in Grok Build](https://docs.grok.com/build/whats-new). Kandev does not replace an existing installation for you.

### Update Grok

Run `grok update` on the host. Kandev shows the running version, the update channel and whether a newer release exists, but it never installs Grok updates or changes the channel. If the status is unknown, open the Grok entry under **Agent runtime updates** in the page actions menu and choose **Retry**.

### Create a Grok profile from Cursor

Choose **Create Grok profile** on a Cursor profile. Kandev opens an unsaved draft and keeps the Cursor profile, its sessions and its sign-in unchanged.

- The model carries over only when your Grok account offers the same model ID. Otherwise, choose a replacement before you save.
- Reasoning effort and fast mode carry over only when Grok advertises the same values.
- Flags, environment variables, command prefixes, provider settings, MCP settings and permissions are not copied. The draft lists what it left out.

### Use the Grok terminal

CLI passthrough requires unified Grok on Linux or macOS and a task with its own local worktree. Remote and container executors, shared workspaces and multi-repository tasks are refused; use chat for those.

- Grok asks you to trust each new worktree. Project MCP servers load only after you accept.
- Kandev writes a new `.grok/config.toml` with environment references, never literal URLs or credentials, and removes it when the session ends. If the file already exists, the launch stops and leaves it unchanged.
- **Always approve tools** is off by default. When on, Grok runs tools without asking.

## ACP version negotiation

Kandev negotiates ACP v2 automatically for every eligible structured ACP task
chat launch on local, worktree, SSH and Remote Docker executors with ordinary
credentials, including managed and user-installed binaries. Antigravity stays on
ACP v1 on every executor. No operator setting is required. Kandev offers v2
without changing the selected executable, arguments, installation policy, or
optional provider features. A candidate that selects v1 or returns a
recognizable legacy initialization response restarts once on a fresh v1
connection before any session operation. An ambiguous handshake fails the launch
instead of guessing the protocol.

Local Docker, Kubernetes, Sprites, plugin, gateway, utility, passthrough, and
non-ACP launches keep their existing protocol behavior. The former `features.acpV2` toggle and
`KANDEV_FEATURES_ACP_V2` environment variable have no effect. Remove the
variable from deployment files; Kandev keeps saved overrides inert.

If an ACP v1 or v2 process survives a restart, you can read its history, answer
pending requests, stop it, and send new prompts under the ordinary admission
rules without reconnecting. Kandev reports a restore error if the agent cannot
reopen the saved conversation.

## Codex app-server (experimental)

Kandev offers **Codex app server** as a separate native Codex profile. It uses the Codex app-server protocol, while **Codex ACP** continues to use the ACP bridge. Existing sessions keep their original agent identity.

Enable **Codex app server** in **Settings > System > Feature Toggles**, then restart Kandev. The toggle is off by default and requires a restart. The native profile is hidden from new-session selectors while the toggle is off. Keep it enabled while native sessions need to resume.

Kandev currently uses `@openai/codex` version `0.166.0` as its managed default. Sign in to Codex as the operating-system user that runs Kandev, or provide `OPENAI_API_KEY` to the executor. The profile uses the same workspace and MCP configuration as other structured sessions. On a remote executor, the controller login is copied only when the profile's [Remote Credentials](executors.md#remote-credentials) mode is **Kandev managed**; **Use remote host credentials** requires a login on the destination.

Native sessions show response and turn token usage in the chat footer. A provider thread usage estimate may appear when Codex reports one. It is an estimate, not a promise of the billed charge. Kandev keeps provider estimates separate from calculated cost.

After a completed turn, use **Fork conversation** to create another session through that turn. The new session keeps the task and executor, and files remain shared in the workspace. It does not create a branch or worktree. Native Codex subagents and background commands stay within the session; they do not become separate Kandev tasks.

### Inspect agent background work

Select the activity chip above the message box to see running subagents, commands, and monitors. Choose **View all** for a full list. You can also open **Agents** or **Background Work** from the desktop **+** panel menu or from **Views** on a phone in a managed session, even when nothing is running. See [Inspect background work](tasks-and-workflows.md#inspect-background-work) and [Follow subagents](tasks-and-workflows.md#follow-subagents).

Provider support differs, and Kandev shows only what the connected runtime verifies:

- **Claude ACP and native Codex** report job lifecycle and, for native Codex, supported job actions. Explicit controls appear only for an advertised capability.
- **Codex ACP with negotiated ACP v2** reports detached terminals and child sessions from live background snapshots. Kandev retains available terminal output and exit status. This ACP adapter does not expose workload controls.
- **OpenCode ACP** reports a detached shell launch with its native shell identity. A launch alone enters History as **Unknown**. When the plugin verifies an active shell, the composer counts it as background work. On an eligible OpenCode v2 runtime (2.2.0 or later), Kandev supplies its integration plugin and can move that same job to its reported completed, failed, or interrupted outcome when the native shell exits. Without the plugin, or on any other runtime, the job stays inspectable and its later activity remains unknown. Neither path provides live output or process controls, and the original launch banner stays in the tool message. OpenCode ACP also reports background child sessions when the connected runtime reports child-session updates. A confirmed child counts as a running agent. Its view shows its text and tool activity, including calls that arrive after the parent turn returns. When OpenCode reports its outcome, the agent becomes completed, failed, or stopped without adding a parent reply. If the native session is replaced or the connection is lost before an outcome, the agent becomes Unknown.
- **Cursor ACP** reports background subagents when the CLI supports child lifecycle notifications. A child counts as a running agent until Cursor reports its outcome. Cursor does not share the child's messages, and can deliver the result in the original chat turn.
- **Grok** shares each subagent's messages, tool calls, and outcome, including for subagents that continue after the main agent's turn ends.
- **Antigravity** reports only that a subagent was launched. Kandev shows it as **Started**, with its prompt but without messages or an outcome.
- **Oh My Pi (`omp`)** reports `bash`, `eval`, and `task` calls that it moves to the background. See [Oh My Pi background jobs](#oh-my-pi-background-jobs).
- **Other ACP agents** keep their existing behavior when they do not report background lifecycle.

A bounded probe or reconnect can also leave a job unknown. Unknown activity is neither a successful completion nor a verified running job, and retained history stays reachable after the active count reaches zero.

#### Oh My Pi background jobs

Oh My Pi keeps its turn open while a background job runs, then continues in the same turn when the job finishes. Kandev shows the job in **Active** until then:

- A `bash` job shows its full command.
- An `eval` job shows its cell title, or its language and first line of code when it has no title.
- A `task` call shows one subagent entry, even when it starts several agents.

A finished job moves to **History** as completed, failed, or interrupted. `bash` and `eval` jobs then show the output that Oh My Pi reported, and long output keeps only its end. The entry for a `task` call has no result text. The agent may summarize the results in its reply, but does not always do so.

A `task` call can run some agents in the background and wait for others. If the call itself fails, its message in chat shows the failure and any error that Oh My Pi reported. The entry in Background Work keeps the outcome of the background agents, so it can still show **Completed**.

A message that you send while a job runs waits in the queue until the turn ends.

Limits:

- You cannot stop a job or send it input from Background Work, and its output appears only after it finishes.
- If you cancel the turn, the job can keep running, but Oh My Pi reports on jobs only during a turn. Soon after the cancellation, the job becomes **Unknown**. What happens next depends on when it ends:
  - If the job is still running when you send the next message, it returns to **Running** and can finish normally.
  - If the job ends before that, it stays **Unknown** and its output does not appear in Background Work. The agent can still get the result. Changes to the task's MCP packages then wait until you use **Restart session**.
- A crash or lost connection can leave a job **Unknown** or **Ended**, even if it finished.
- Changes to the task's MCP packages wait while a job is running or **Unknown**, because applying them restarts Oh My Pi. To apply them without waiting, use [**Restart session**](sessions-and-review.md#manage-session-state), which also ends the job.
- Applying a package change restarts Oh My Pi and loses variables kept only in its Python or JavaScript interpreter.
- The `task` message in chat may not show successful results, even from agents that the call waited for.
- After you cancel a turn, or if it fails, a tool message in chat can show the wrong state or lack its error. The job in Background Work is not affected. If a `task` message still shows as running, changes to the task's MCP packages wait until you use **Restart session**.
- Commands that a shell starts with `&`, and Oh My Pi named services, do not appear.

#### Keep an agent stopped after Stop

When you stop a running managed agent, Kandev keeps that session idle. Background
results and scheduled prompts cannot restart it. Jobs may keep running, and
Kandev continues to record their state and results.

While the chat lists running background jobs, select **Wakeups paused** above
the message box, then **Allow wakeups** to let background results restart the
agent. When the last job finishes, the control disappears. Wakeups stay paused
even when no running jobs are listed. Send a message to continue the agent.

If background work tries to restart a held agent, Kandev stops the agent and
shows **Agent stopped** above the message box. Open **Details** for the latest
finished job, any tool that started before the wakeup was blocked, and whether
the conversation can resume. A job name is context, not proof it caused the wakeup.
Select **Resume agent** to continue with one visible message describing the result.
If Details says the conversation cannot resume, your next message starts a new
agent conversation.

Close the notice to hide it without resuming the agent or stopping background
jobs. Dismissal survives reload in this browser when browser storage is available.
The compact **Agent stopped** control still offers details and Resume, even with
no running jobs. A new stopped incident shows its own notice.

The hold lasts until you send a message or allow wakeups. If the current
workflow step enables completion on cancellation, Stop can also run its
configured transition and destination actions. An accepted destination
auto-start prompt ends the hold. Terminal passthrough sessions are not covered.

While a session is held, **Background Work** can also list commands that remain
from the stopped turn, including commands the agent did not report, when Kandev
can verify their process ownership. Select **Stop command** to end only that
command and its child processes; the agent, sibling commands, and hold remain
unchanged. If Kandev cannot inspect processes safely, it says so and does not
offer the control. Process inspection is unavailable on Windows and on systems
where the process table cannot be read.

#### OpenCode terminal outcomes

On supported OpenCode 2.x runtimes starting with 2.6.7 and using ACP 1,
the chip above the composer includes commands verified by
OpenCode, including commands that outlive their foreground timeout.
Open it to see each job, its elapsed time or result, and whether OpenCode
is expected to continue. Select a row to inspect that job, or select
**View all** to open Background Work.

After the final command exits, Kandev waits for OpenCode to continue.
If a minute passes without continuation, the list footer explains that
you can send a message to carry on. If a command is unconfirmed, check it
before sending another message. Questions and permissions still take
priority, and turn-finished notifications follow your settings.

Kandev can supply a small integration plugin to eligible OpenCode v2 task
launches. The plugin observes native shell terminal events through a private
loopback callback, so an owned job can move from unknown to completed, failed,
or interrupted after the foreground prompt ends.

Kandev supplies this integration automatically for eligible OpenCode v2 task
launches over either ACP version. No operator setting is required. The former
**OpenCode integration plugin** toggle, `features.opencodePlugin`, and
`KANDEV_FEATURES_OPENCODE_PLUGIN` environment variable have no effect. Remove
the variable from deployment files; Kandev keeps saved overrides inert.

Requirements and behavior:

- The runtime must be a stable OpenCode v2 release at or above 2.2.0. Older
  versions, prereleases, and OpenCode v1 keep the existing ACP behavior and the
  unknown-job fallback.
- Kandev checks the selected version before launch. It activates shell outcomes
  only after the plugin starts its event subscription and confirms the behavior
  contract. A startup error, a missing behavior, or a version mismatch keeps
  ordinary ACP behavior for that launch.
- On stable OpenCode 2.5.1 and later v2 runtimes, the plugin also reports
  attributed native scheduled executions in the bound root session over either
  the negotiated ACP v2 connection or the fresh v1 fallback. The existing
  conversation shows one active turn with its tool and assistant output, then
  retains that output after completion, failure, or interruption. If a restart
  loses scheduled ownership, committed history is retained and uncertainty is
  disclosed even when no further native event arrives; queued input stays
  parked until explicit evidence settles the run. Automatic observations never
  resubmit the automation prompt, answer permission requests, or advance
  workflow placement. Shell outcomes remain available on 2.2.0 and later;
  unsupported scheduled observations leave ordinary chat and shell behavior
  unchanged.
- On stable OpenCode 2.5.1 and later v2 runtimes, the plugin also measures
  context usage from completed native steps and the model's configured limit.
  The composer ring appears after the first valid step, shows the newest
  changed reading at most once every 10 seconds while the turn runs, and keeps
  the latest accepted reading after reload. Native ACP usage takes precedence
  for the remainder of that turn. Context measurements do not enable shell
  inspection, scheduled automation, or background work. Missing model limits
  or invalid step evidence leave the ring unchanged, and plugin observations do
  not change chat, billing, usage totals, inferred compaction counts, or turn
  completion.
- Kandev supplies the plugin automatically. Do not install an npm package or
  add a project plugin.
- Existing `opencode.json`, inline configuration, user plugins, credentials,
  and MCP settings keep their meaning. A malformed or conflicting inline
  configuration disables only this integration for that launch.
- A terminal result can arrive after the foreground prompt. Intermediate
  activity can still show unknown. Output streaming and process controls remain
  unavailable. OpenCode decides when to send a follow-up.
- A job with no live or terminal evidence stays unknown. The plugin does not replay
  events lost while OpenCode or the executor was stopped.

Codex questions sent through Kandev's `ask_user_question_kandev` MCP tool or through the native app-server `item/tool/requestUserInput` method use the normal clarification UI. Native options and permitted free-text answers map back to Codex's answer format. Secret questions fail closed because Kandev's clarification flow stores answers in the conversation. If Codex resolves a pending request, Kandev closes the corresponding clarification.

### ZCode

Kandev runs the local [ZCode CLI](https://zcode.z.ai/en/docs/configuration)
through the community [zcode-acp-server](https://github.com/william0wang/zcode-acp)
bridge. Kandev manages the bridge version and downloads it through `npx` on
first use. The bridge runs as the Kandev user and can access the workspace
and local ZCode credentials.

1. Install ZCode and Node.js 24 or later on the Kandev host. As the user
   running Kandev, check that `zcode --version`, `node --version` and
   `npx --version` work.
2. Sign in with `zcode login zai` or `zcode login bigmodel` for your account.
   Select your plan in ZCode Desktop or use the bridge's
   [manual Coding Plan setup](https://github.com/william0wang/zcode-acp#manual-coding-plan-account-setup)
   for an individual plan key. A CLI login alone may leave the bridge
   without a provider. Enter keys only at the terminal prompt.
3. In **Settings > Agents**, open the page actions menu and select **Rescan**. Open a **ZCode** profile
   and refresh its capabilities.
4. Choose any model the bridge advertises, including models from custom
   providers. Check the provider when names repeat. **GLM-5.3** and
   **GLM-5.3-Flash** are separate choices. Under **If the model is unavailable**,
   select **Stop with an error** to
   stop the task if ZCode cannot confirm your selection.
5. Save the profile and select it when starting a task.

If Kandev reports that ZCode needs authentication, check the plan setup
above. Older bridges may show only **GLM-5.3** as a fallback even when
no provider is ready.

- Kandev follows a `zcode` symlink to `zcode.cjs` and recognizes simple
  two-line shell launchers that run Node directly. For other wrappers,
  set `ZCODE_BIN` to the absolute path of `zcode.cjs` in the environment
  where ZCode runs. Use paths on the executor for remote tasks. Keep
  `zcode` on `PATH` for discovery.
- An explicit `ZCODE_PROVIDER` limits the catalog to one provider. Check the
  backend environment if you expect more providers.

Refresh capabilities after changing your setup. Reselect the model if its
provider changed. A listing alone does not confirm that an account can run
the model.

Kandev requests `build` mode for new sessions. Check the active mode before
starting work. An explicit `session.mode` in `~/.config/zcode-acp/config.json`
overrides that default. Kandev can show only the approval requests ZCode sends.

### MiniMax Code

MiniMax uses the official [MiniMax Code](https://github.com/MiniMax-AI/minimax-code)
CLI directly through `mcode acp`. Install it from **Settings > Agents > Browse**,
or install the tested release with npm:

```bash
npm install -g @minimax-ai/code@0.5.10 --registry=https://registry.npmjs.org/ --ignore-scripts=false --include=optional --allow-scripts=@minimax-ai/code,better-sqlite3
mcode --version
```

Use a supported Node.js version (22.19+ in the 22 series, 24.2+ in the 24 series,
or 25/26). The optional SQLite dependency and its installation scripts must be
allowed. Kandev reports MiniMax installed only when `mcode` is on its PATH and
responds to `--version`; npm alone does not count as an installation.

Sign in as the operating-system user running Kandev. For a mainland China
account use `mcode login --no-browser`; for a Global account use:

```bash
env -u MINIMAX_DATA_DIR -u MAVIS_DATA_DIR \
  -u __MAVIS_RUNTIME_DATA_DIR -u __MAVIS_RUNTIME_PROFILE \
  mcode login --region global --no-browser
```

Choose **Mainland China** or **Global** when Kandev opens the login setup.
The selected login terminal prints a browser authorization link. Close an existing
sign-in terminal before choosing a different region in another tab. After login,
click **Done** to refresh
capabilities, create a MiniMax profile, and choose a model from the native
catalog. Subscription access stays with MiniMax Code; no OpenCode wrapper or
static API key is required.

Native catalog entries currently include MiniMax-M3, M3.1-Flash-Preview,
MiniMax-M2.7-highspeed and MiniMax-M2.7. Available models and thinking variants
come from your CLI/account and may change. The native defaults for the two M3
models are 512k context, with an optional 1M window; M2.7 models use 200k.
These are upstream catalog values, not guaranteed account entitlements.
MiniMax's ACP interface currently accepts text prompts and does not advertise
image, audio or video inputs, even when the underlying model supports media.

Kandev retains the native ACP provider/model/variant identifiers in profiles.
CLI passthrough translates them into `--model provider/model#variant` and uses
`--session <id>` or `--continue` for resume. Structured sessions use ACP model
selection, permission requests, MCP configuration, cancellation and session load.
Kandev does not add a MiniMax permission bypass flag.

MiniMax owns its config, subscription credentials and sessions under
`~/.minimax`. Kandev's native integration targets that default directory and
removes `MINIMAX_DATA_DIR`, `MAVIS_DATA_DIR`, `__MAVIS_RUNTIME_DATA_DIR` and
`__MAVIS_RUNTIME_PROFILE` from agent launches and POSIX login. If you already use a named
MiniMax profile or a custom data directory, sign in to the default directory
for this integration. MiniMax's installation directory `~/.minimax-code` is
separate from its data directory.

The login terminal requires a POSIX host shell. On native Windows, sign in with
`mcode login --no-browser` outside Kandev after clearing the four data/profile
override variables above from that shell. Otherwise login can target a
directory that Kandev's ACP runtime does not use.

Containers persist an isolated `.minimax` directory at `/root/.minimax`.
Remote/container executors need their own installation and native login inside
that environment. Kandev does not copy host OAuth tokens: native credential
records include the absolute auth-directory identity and cannot be treated as
portable credentials. No provider or account fallback is injected on failure.

### Claude Code and Codex CLI version and model discovery

In **Settings > Agents**, select the **Runtime details** button on an agent
row. Under **For new sessions**, you can see which runtime
Kandev selects. Managed runtimes show the npm package and effective version.
The Codex ACP entry names the bridge and its package. Unavailable runtime or
version information appears as unknown.

In the same view, **Diagnostics** shows the detected local CLI path when
available. For Claude and Codex, it also shows the local CLI version or the
reason the version check failed. The local CLI can have a different version
from the selected session runtime. Installing an agent refreshes discovery
without a backend restart.

The profile editor's Start model dropdown includes suggestions from the host CLI.
Suggestions discovered from the host CLI are labeled **Host CLI** inside the picker.
The Codex CLI publishes a model list (`codex app-server`), so its dropdown shows that
list merged with the models the running session already advertises, and a
note under the selector states the source and CLI version. The Claude Code
CLI does not publish a model list, so the dropdown keeps the session's list
and the note says so. For both agent types you can type any model ID as a
free-text entry, useful the day a vendor ships a model (for example a new
Opus release) before Kandev's own build catches up. A profile's saved model
that is missing from every list still shows up as a selectable entry with
its exact identifier, and saving without changing it leaves it unchanged.
Whether the running session actually accepts a typed identifier is up to
that session; an identifier it does not recognize fails with its own error
at the start of the next turn, the same as for a listed model.

The Codex catalogue can be bundled or cached by the CLI. Listing a model does
not confirm account entitlement or availability in a profile that uses a
different command, configuration, or executor. The profile's capability probe
and the selected executor still determine whether that model can run.

### Muse command surfaces

Muse Code has no native ACP server, so Kandev runs it through the community
[`@bex-co/muse-code-acp`](https://github.com/bex-co/muse-code-acp) adapter,
which is not affiliated with Meta:

- Structured ACP sessions and one-shot inference use the managed
  `@bex-co/muse-code-acp` package at the selected effective version. This
  needs Node.js 22 or later.
- The adapter drives the native `muse` executable through `muse serve`; CLI
  Passthrough starts `muse` directly.
- On POSIX hosts, the Muse install action runs the official
  `https://dev.meta.ai/install.sh` installer into the first writable directory
  on the backend's `PATH`. Windows has no automated Muse install action because
  the official installer is a POSIX shell script.

Kandev detects Muse when `muse` is on the `PATH` of the backend process and
responds to `--version`. Sign in with `muse login`, or set `META_API_KEY` for
headless and remote executors. Muse keeps sessions under
`~/.local/share/muse`, which Kandev uses for session resume.
Kandev removes `XDG_CONFIG_HOME` and `XDG_DATA_HOME` overrides from Muse
processes so credentials and sessions use these managed paths. Executors use an
isolated home directory for both `~/.config/muse` and `~/.local/share/muse`; the
real host home directory is not mounted.

The adapter starts sessions on the `model` in Muse's
`~/.config/muse/settings.json` and falls back to its own default otherwise,
while the interactive `muse` CLI falls back to Meta's catalogue default. To
pin one model for both, set it there, for example
`{"schema_version": 1, "model": "muse-spark-1.3"}`.

### FreeHand

FreeHand runs through its native ACP v1 server at `freehand acp`. Kandev
detects FreeHand when `freehand` is on the backend's `PATH` and answers
`--version`. FreeHand owns the provider, model, and configuration, so Kandev
adds no provider picker and shows no ACP model catalogue.

Sign in on the Kandev host with `freehand login` for a ChatGPT Plus or Pro
plan. The **Login** action runs only that ChatGPT sign-in. For another
provider, run `freehand login <provider>` in a host shell, for example
`freehand login copilot`, `freehand login anthropic`, or
`freehand login bedrock`.
FreeHand cannot use Claude or Antigravity subscription credentials; Anthropic
models need an Anthropic API key or a supported cloud-provider sign-in. A
profile with no model starts on FreeHand's configured default.

On POSIX hosts, the FreeHand install action runs the official
`https://raw.githubusercontent.com/microsoft/FreeHand/main/install.sh`
installer and links the `freehand` command into the first writable directory on
the backend's `PATH`. Windows has no automated install action because FreeHand
supports native Windows only through WSL.

FreeHand ACP does not request tool approvals. Its bash commands run with the
user's file, network, and credential access, and **Auto-approve all
permissions** has no effect. Treat FreeHand as outside Kandev's approval
boundary and use it only in trusted workspaces.

FreeHand profile CLI flags are not supported. Kandev appends them after `acp`,
and FreeHand accepts provider and model flags only before `acp`. Configure
provider overrides in FreeHand itself.

For remote and container executors, select **Copy auth files** to deliver
`~/.freehand/auth.json`. The copied file covers ChatGPT and API-key sign-ins.
GitHub Copilot sign-in stays in FreeHand's separate SDK secure store and must
be completed on the destination. Remote executors that support credential
setup can also bind `OPENAI_API_KEY` or `ANTHROPIC_API_KEY` from a secret.
Selecting `ANTHROPIC_API_KEY` sets the destination provider to Anthropic;
ChatGPT and OpenAI keep FreeHand's default otherwise. Docker executors use the
copied auth file. Containers keep an isolated FreeHand home at
`/root/.freehand`, which holds both the delivered sign-in and saved sessions;
Kandev does not copy sessions, `config.json`, or the host home. A copied
ChatGPT sign-in can refresh and invalidate the host copy. Renew it with
`freehand login` on the host, then reset or reprovision the environment.

### Maki

[Maki](https://maki.sh) runs through its native ACP server at `maki acp`.
Kandev detects Maki when `maki` is on the backend's `PATH` and
`maki acp --help` succeeds. The models and the `build` and `plan` modes come
from Maki.

Maki needs a model provider before Kandev can read its models. Set a provider
key such as `ANTHROPIC_API_KEY`, or run `maki auth login` on the Kandev host.
Without a provider, the Maki profile shows a login warning. **Open terminal**
in that warning runs `maki auth login`. The provider list is long, so scroll
up for the built-in providers.

On POSIX hosts, the Maki install action runs the official
`https://maki.sh/install.sh` installer into the first writable directory on
the backend's `PATH`. The action fails if another `maki` earlier on that `PATH`
would run instead. On Windows, use Maki's
[PowerShell installer](https://maki.sh/docs/quick-start/).

By default, Maki edits files inside the task workspace without asking. It asks
before shell commands, web requests, and MCP tools, including Kandev's own. To
allow Kandev's task tools without a prompt, add this to
`~/.config/maki/permissions.toml`:

```toml
[mcp.kandev]
default = "allow"
```

Maki loads a repository's `.maki` configuration only from folders you trust,
and every task worktree is a new folder. To load it in worktrees, add their
location to `~/.config/maki/init.lua`. Trusted repositories can run code when
Maki starts, so do this only when you trust every repository you open:

```lua
maki.setup({ trust = { paths = { "~/.kandev/tasks/**" } } })
```

Kandev adds profile CLI flags after `maki acp`, which accepts only `--model`
and `--yolo`. `--yolo` turns off Maki's permission prompts.

For remote and container executors, select **Copy auth files** to deliver the
Anthropic, OpenAI, Google, Copilot, xAI, and Z.AI sign-ins saved in
`~/.local/state/maki/auth`. You can also bind `ANTHROPIC_API_KEY`,
`OPENAI_API_KEY`, `GEMINI_API_KEY`, or `OPENROUTER_API_KEY` from a secret.
Kandev removes an `XDG_STATE_HOME` override from Maki processes, so sign-ins
and sessions always use that default location. If you set the variable, sign in
again from Kandev. Containers keep sign-ins and sessions in an isolated
`/root/.local/state/maki`. Kandev does not copy host sessions or
`~/.config/maki`. A copied OAuth sign-in can refresh on the executor and
invalidate the host copy. To recover, run `maki auth login` on the host, then
reset the environment.

### Pi command surfaces

Pi uses separate executables for its two Kandev modes:

- Structured ACP sessions and one-shot inference use the managed `pi-acp`
  package at the selected effective version.
- CLI Passthrough starts the globally installed `pi` executable.
- The Pi install action runs `npm install -g --ignore-scripts @earendil-works/pi-coding-agent`.

After installation, open the page actions menu in **Settings > Agents** and
select **Rescan**. Kandev detects Pi when `pi` is on the
`PATH` of the backend process and responds to the non-interactive `--version`
check. The `pi-acp` adapter is not the interactive terminal CLI, and managed
ACP runtime selection does not replace the passthrough command.

1. Open the page actions menu in **Settings > Agents** and select **Rescan**
   after installing or updating a CLI.
2. If the card offers an install action, review the command before running it. Installation runs on the Kandev host.
3. If the card reports that login is required, open its login terminal or authenticate the CLI as the same operating-system user that runs Kandev.
4. Open the seeded default profile and review it before selecting the agent in a workflow step or session. Discovery creates one default profile the first time it provisions an agent. If you deliberately delete every profile, later rescans do not recreate one; create a replacement manually.

The status shown on this page is authoritative for the current host. A CLI that works in your interactive shell can still be absent from Kandev when the service has a different `PATH`, home directory, or operating-system user.

### Pi thinking levels

Pi's session mode controls its **thinking level**. It does not control tool permissions.
The available levels depend on the selected model and the installed Pi provider extension.
A model can advertise only **off**, even when its name contains “High”.

In **Settings > Agents > Pi**, open the profile and choose **Thinking level**:

- **Use provider default** removes the profile's thinking override. It keeps the model and exact-model setting.
- A supported level, including **off**, saves an explicit override.
- An unavailable saved value stays visible until you replace or clear it.

If startup reports an unavailable or unapplied thinking level, no prompt was sent.
If the level came from the profile, select **Edit profile**, choose a supported level or **Use provider default**, and save.
If the level came from a session or workflow override, change that override or use the existing session configuration reset when applicable.
If Kandev cannot identify the source, check both the profile and any overrides.
Start a fresh session after you correct the setting. Saving a profile does not resend the failed prompt.

Kandev uses the capabilities reported by Pi. Incorrect model metadata in a provider extension must be corrected in that extension.

### Update Oh My Pi on the Kandev host

On an installed `omp` card under **Settings > Agents**, select the **Update omp**
button.
Review the installed version, the result of OMP's own update check, and the
`omp update` command, then choose **Update runtime** or **Repair runtime**.
Kandev runs OMP's own updater as the Kandev service user on the host, streams
its output, and refreshes ACP capabilities only after a successful probe.
Active sessions are not restarted.

Kandev decides whether an OMP update is available by running
`omp update --check` on the host, with the same environment as the updater.
The check reads OMP's configured stable or canary channel, so Settings and the
update dialog show the latest version for that channel (for example
`18.22.0-canary.3`), **Channel: canary** when OMP reports a canary channel, or
**Up to date.** An available update produces the usual runtime update
notification. Kandev does not query npm for OMP, does not choose a channel, and
does not pass `--canary`, `--stable`, `--force`, or a version.

When the check cannot give a result, Settings explains why: the check failed
(for example, the release feed is unreachable), another installer manages this
OMP installation, the output was not recognized, the check timed out or
produced too much output, the `omp` executable was not found, the check
describes a different installation than the running agent, or the agent is
disabled or unavailable. These states never show **Up to date.**, and the
update action stays available.

Kandev reuses a successful check result for six hours and a failed one for
fifteen minutes. It checks again sooner when the `omp` executable, the
version reported by the running agent, or OMP's update configuration changes:
the profile and directory environment variables, OMP configuration and
project settings files, the installation's `manager.json`, `.npmrc` and
`.bunfig.toml`, and OMP's `.env` files. An edit that keeps a file's size and
modification time takes effect when the cached result expires. Finishing an
update job, successful or not, also discards the cached result.

OMP detects whether its installation is managed by Homebrew, mise, Bun, npm,
or a standalone binary and updates through that method. A Nix-managed
installation cannot be updated by this action. The installed version reported
by OMP after updating is the version for its configured channel. There is no
version picker, Kandev pin, or rollback for OMP, and automatic updates are not
available for it.

The check and the update affect only the host installation, not task
containers or remote executors. If OMP's updater or the follow-up ACP probe
fails, Settings reports the error and retains the previous capability
catalogue; Kandev cannot restore an executable that OMP already changed.

### Update a managed agent runtime

On **Settings > Agents**, open the page actions menu beside **Install agents**
and select **Agent runtime updates**. The menu button shows the available update
count when it is above zero. The count includes known newer versions that have
a supported individual update action; unknown checks, external guidance,
unavailable runtimes, and active maintenance do not increase it.

The manager groups available updates first. Each row shows the agent, current and
available versions, and the supported actions. A confirmed managed Codex app-server
row also names Kandev as its owner. Up-to-date, unknown, externally
managed, and unavailable registrations stay available in separate groups. For
every other runtime, its details hold the source and ownership information.

The update button on an agent row (for example **Update omp**), **Manage versions**, and the manager
row all open that agent's details in the same desktop dialog or phone drawer.
Closing the surface returns focus to the button that opened it. Opening a notification fragment does not
scroll to another card or open a second overlay.

The update control is available on managed Claude, Codex, OpenCode, Copilot,
Gemini, Pi, and Muse agent cards when Kandev owns their managed runtime. It
prepares their pinned npm runtime on the Kandev host. OMP uses the separate
self-update flow above.

Each managed runtime has a reviewed Kandev default. If you have not selected a
version, Kandev uses that exact default for probes, sessions, standalone
inference, containers, and SSH commands. A successful version update stores
your exact selection for this Kandev installation. The selection takes
precedence for the current default generation. **Use Kandev default** clears
it, and a later shipped package or reviewed default resets it during startup.
Kandev does not store the default as a user selection.

When a Kandev upgrade changes the managed package or its reviewed default,
Kandev removes the older selection during startup before the service becomes
ready. New probes and launches then use the reviewed default for that release.
On the first startup with this generation tracking, Kandev treats an existing
selection without a generation marker as legacy and resets it once.
When the package and default stay the same, Kandev preserves your selection
across restarts and unrelated upgrades. A process that is already running is
not replaced, so the new default applies when Kandev starts a future process.

After startup, open the update control to select any validated stable version,
including an older version. This lets you roll back the new default when a
provider or environment requires it. The selection remains active until you
change it or a later Kandev release changes that agent's package or default.

When the cached npm check finds a newer stable release, the update control has
a blue dot and its accessible label includes the effective and latest
versions. The dot is only a hint. Opening the control performs a fresh,
authoritative preview before any update starts. If the check is unavailable,
the control has no dot but remains usable.

1. Select **Agent runtime updates** from the page actions menu, or select
   the update button on an agent row.
2. Review the current and selected versions.
3. To choose another stable version or restore the default, select **Change version**.
4. Select **Update to** for the selected version, or use the action for rollback, repair, or the default.
5. Wait for the exact version to prepare and pass its runtime capability probe.

**Runtime details** shows the package, who manages it, and any manual update guidance.
Open **Command Preview** to review the command for the selected version.

OpenCode has two runtime families. Fresh Kandev installations use the managed
v2 package `@opencode/cli`. Kandev keeps an existing v1 selection on
`opencode-ai` until you choose the v2 migration action.

If a configured, managed OpenCode runtime is missing and you have agent
management permission, open **Settings > Agents** and select **Reinstall** on
its card. This opens **Install agents** with OpenCode first. Select **Install**
to prepare the selected package and version. If installation fails, select
**Retry** on the OpenCode card.

#### Move OpenCode from v1 to v2

Use this action only after you review the shared-data boundary. OpenCode v1 and
v2 use the same configuration and session data paths.

1. Stop standalone OpenCode v1 processes that use the same session data.
2. Select the update button on the OpenCode row in **Settings > Agents**.
3. Select **Upgrade to managed OpenCode v2** and review the package, version, and scope.
4. Select **Upgrade to managed OpenCode v2** again to start the upgrade.
5. Keep Kandev open while it installs the package and checks ACP startup.

The selection applies to future OpenCode launches across every OpenCode
profile in this Kandev installation. This includes local, container, and SSH
executors. The action installs the managed v2 package; it leaves a standalone
`opencode` installation unchanged.

Kandev saves v2 as the active runtime only after the exact package passes an
isolated ACP probe. Kandev-owned active OpenCode work blocks activation. The
upgrade does not stop that work. If the probe or database write fails, v1
remains selected. If capability discovery fails after activation, v2 remains
selected and Kandev reports the discovery error.

Kandev keeps saved OpenCode session IDs when it restores a conversation. If
OpenCode cannot restore a saved conversation, Kandev reports the error in that
session. It does not create a replacement conversation. Kandev cannot reverse
changes that OpenCode v2 makes to shared session data, so selecting v1 later
does not guarantee a rollback.

When an existing native OpenCode v1 installation remains selected, same-family
updates can still update that native executable. A v2 migration always uses
the managed `@opencode/cli` package and does not run a global npm install.

If a native OpenCode version check still fails after retries, Kandev can use a
recent supported detection or the selected supported version. Cancelling the
launch stops it. An observed unsupported major blocks launch until a later
check reports a supported version; a transient probe failure cannot clear it.

Kandev enables the action only after the backend validates the selected version
against the trusted package catalogue. It does not accept package names, npm
tags, prereleases, registry URLs, or command text. When the active version,
observed version, and target version match, the action is disabled as **Up to
date**. A successful activation updates the advertised models, modes,
configuration options, commands, and runtime version without a page reload.

- The active exact version survives Kandev and browser restarts.
- Later host-local probes, utility calls, and standalone sessions use the active exact version.
- Active sessions keep running. They are not restarted or hot-swapped.
- Passthrough agents and authentication helpers remain unchanged. The Settings
  update job prepares the host runtime only; remote executor and new-container
  commands still use the effective exact version and must resolve that package
  in their own environment. Running sessions and containers are unchanged.
- If preparation, ACP validation, authentication, or persistence fails, Kandev keeps the previous active version and capability catalogue. Select another stable version or retry the same target.
- Kandev may prepare the exact version again if npm removes its cache entry. Kandev does not own an offline package inventory, and global npm cache cleanup is not required.

When a native OpenCode installation is present on the host, its vendor update guidance stays separate from **Manage fallback versions**. That control selects the managed package used by remote and container launches; it does not update the native host or a remote native installation. Update, rollback and return to the Kandev default remain available for the managed fallback. A rejected or busy manual request leaves automatic-update consent unchanged; an accepted manual selection turns it off.

#### Recover a managed runtime startup failure

Managed runtime startup can retry once when npm reports a strict `ETARGET` for
the selected exact package or a recognized temporary network or cache error.
A cache-preferred launch can also retry if npm reports an unresolved stable
exact dependency version and startup evidence identifies the failed process.
Prerelease versions and version ranges do not qualify. An already online
command reports this dependency failure without another retry.
The `ETARGET` retry prefers an online lookup. Kandev can also retry an ordinary
process exit before ACP initialization when complete, generation-matched
startup evidence confirms that stderr was empty. It can also recover an npm
`ENOENT` when independent inspection verifies an installed exact package whose
execution-tree root `package.json` is missing. Generic missing-file errors do
not qualify. Incomplete evidence, other
permanent or unrecognized npm errors, cancellation, signal termination, and
failures after ACP initialization do not trigger this automatic retry. Kandev first confirms
that the failed process has stopped, then waits two to three seconds before the
replacement starts.

The retry uses the same agent, package, exact version, environment, executor,
session, and initial prompt. It does not delete the selected npm execution tree
or a sibling tree. While it waits, the existing session status shows the second
attempt. If that attempt succeeds, the conversation continues without a
recovery card. If it fails, the card reports the cause and actual attempt count
in one short reason, shows one **Retry runtime** action, and keeps the detailed
diagnostics in **Technical details**.

This startup recovery applies to managed npm runtimes on a local PC, in a local
Docker executor, or in a remote SSH executor. It does not establish that an npm
race caused any particular startup failure. Host capability discovery has a
separate recovery: an exact-package `ETARGET` result can retry once with an
online-preferred lookup. Verified missing execution manifests also recover
automatically during startup discovery, profile discovery, and model-option
resolution, including managed Codex app-server profiles. These retries preserve npm execution
trees and keeps the saved model, fallback model, mode, runtime version, and
enabled state unchanged.

For a verified missing execution manifest, Kandev prepares the same exact
package in a private npm cache on the execution host. It validates the package
and executable before replacement and keeps those files while the process uses
them. The incomplete shared cache and healthy sessions remain available.
Preparation and replacement share one retry and a maximum 90-second budget.

After the replacement reaches protocol initialization, Kandev publishes it in
an execution-host repair store. Later compatible cold launches use that
validated installation on their first attempt, including saved-session resume
and startup, profile, and profile-model discovery. Reuse does not run a package
installation, change the saved profile, or restart a running agent. Normal npm
freshness behavior still applies, so a later launch can make ordinary metadata
requests. The store keeps each published installation on disk until you remove
it explicitly, so disk use follows distinct repairs rather than session count.

Reuse requires the same runtime owner, execution-host user, platform, exact
package, npm toolchain and configuration, and authorized installer environment.
A different version, user, registry configuration, or installation environment,
a damaged publication record, or a replacement that never initialized does not
authorize reuse. Kandev then falls back to the existing private preparation
within the same attempt and deadline limits. Published installations last only
while the execution host's Kandev storage persists: a new container, a rebuilt
remote host, or lost executor storage is a normal cold start. Shared npm trees
are never removed or rebuilt by automatic recovery.

After an upgrade or restart, open the affected task normally. Eligible automatic
resume keeps the saved conversation and transcript. You do not need to clean
npm caches, change settings, update the runtime, or create another session.
Archived sessions and sessions that require an explicit start keep those rules.
Older executor helpers without private-preparation support report the failure
without deleting cache files. Authentication, permissions, registry policy,
disk-space failures, and custom launch wrappers do not qualify for this recovery.

Managed `npx` runtimes use a Kandev-owned npm project directory, so an `.npmrc`
in the task repository does not change the managed runtime's package lookup.
The task repository remains the command's working directory. User and global npm
settings still apply, including `min-release-age` and `before` policies. If an
age policy blocks the selected version, Kandev does not repair the npm cache or
repeat the lookup online. The card states that the version is too new and
offers **Retry runtime**; **Technical details** names `min-release-age` or
`before` as the npm settings to check. Wait until the version meets the policy,
or select an older trusted version, then choose **Retry runtime**.

Do not use `npm cache clean --force` as the normal recovery step. It removes
unrelated npm data and does not target the stale execution tree. If the
specialized retry cannot resolve the runtime, check that the Kandev service
uses the expected npm installation and configured registry. Run `npm config get registry` as the Kandev service user to inspect the registry used by that process. Then use the runtime update controls to select and prepare another trusted stable version.

#### Remove published managed runtime repairs

Published repairs live under
`<KANDEV_HOME_DIR>/managed-runtime-repairs/v1/` on each execution host. Without
a home-directory override, the path is `~/.kandev/managed-runtime-repairs/v1/`
under the operating-system user that runs Kandev or agentctl. A Docker
container, SSH host, or other remote executor has its own store.

Kandev does not remove this store automatically. Before you remove it, stop
every process that can use it: agent provider processes, npm installers,
host-utility probes, retained or remote agentctl instances, and any service
that would relaunch an agent automatically. Stopping the backend alone is not
enough while a surviving or remote agent is still running.

Remove only the exact repair store after those consumers are stopped. Preserve
`.npm`, provider credentials and state, task workspaces, and the rest of the
Kandev home directory. The next eligible launch uses ordinary preparation and
recovery. If you are not sure whether a consumer still owns the store, keep the
store instead of deleting it.

### Refresh profile models after a runtime update

Manage runtime versions from **Agent runtime updates** in the page actions menu on **Settings > Agents**.
Profile pages focus on model selection and launch settings.

After a managed runtime update succeeds, an open profile refreshes its model
catalog with the current draft settings. The selected model stays unchanged.
Unsaved launch settings remain unsaved. A failed update keeps the previous catalog.

After you edit launch settings, choose **Refresh models** to check the current draft.
The provider returns the model catalog. Discovery success does not confirm
catalog completeness or account access to every model.

### Create the first profile for a newly installed agent

If you install an agent CLI after Kandev started, **Settings > Agents** can list it
as available before any profile row exists. Open its card and create the profile
as usual. Supported agents load their models automatically when the new profile opens.
Model discovery and dependent option resolution use the complete draft,
so the model list, modes, and dependent options work before the first Save.
Saving creates the agent and then its first profile. Invalid profile input is
rejected before the agent row is created; a later storage failure reports an
error instead of claiming a partial success. Discovery alone does not create a
profile, change an existing one, or start a task session.

### Model groups and composed selections

Some providers advertise models under native groups instead of one flat list.
The picker keeps the supplied group names, order, and descriptions. Search matches
model labels, exact values, group paths, and, for a composed family, its
dimension labels and values.

A composed family opens a focused view with one row per supplied dimension. When
the exact model resolves, the view also shows that model's real provider options,
such as Thinking or Speed, so the whole configuration can be reviewed before the
single **Use configuration** action. Only a complete combination that resolves to
exactly one currently advertised model can be applied. Selecting a dimension keeps
the rest of your draft visible; values that can no longer complete a pairing are
marked and must be replaced before applying. Thinking, Speed, Effort, and other
provider options remain separate controls and keep the selected model's
authoritative option snapshot. Kandev does not guess pairings from model names:
a family renders as composed only when the provider supplies verified
relationships, so an unqualified family stays an ordinary group.

On a phone the picker opens as one sheet with internal Back navigation, one
vertical scroll region, and a fixed Apply action. Closing the sheet without
applying leaves your saved configuration unchanged.

### Runtime notifications and automatic updates

Kandev checks enabled, available agent runtimes in the background, including
native CLIs with a verified release source. Open **Settings > Agents** to review
runtime versions and update policies. A notice for one runtime names it and links
directly to its details in the runtime manager. The existing
update-available notification preferences apply; repeated notices for the same
runtime and version are suppressed across reloads.

At startup or after reconnect, available runtime updates discovered within the
same 30-second window appear in one summary. **Review updates** opens the runtime
manager. A notice for one runtime keeps its name and direct link. Update
success, failure, and interruption notices remain individual and immediate.

**Agent runtime updates** is available in the page actions menu on desktop and
phones. The manager groups available updates first, then
up-to-date, unknown, externally managed, and unavailable registrations. **Unknown**
means Kandev could not verify the version or release source. It does not mean the
runtime is up to date. Unavailable and disabled registrations remain listed
separately, without background checks. Offline and source failures do not create
error notifications.

Runtime source, ownership, retained outcomes, and manual guidance stay in each
runtime's details. Closing the manager preserves unsaved policy drafts on the
same settings route. A failed refresh keeps the last known information visible
without presenting it as a fresh check.

Automatic updates are off by default. An administrator can enable **Automatic
updates** for each eligible managed runtime, then select the explicit
**Save changes** action inside the runtime manager. **Reset** discards the draft
without writing. Closing or reopening the manager preserves the draft. This
consent applies to the Kandev installation and survives reloads.
Kandev checks on startup and every 15 minutes; successful release lookups are
cached for six hours and failed lookups for 15 minutes.

An automatic update prepares a stable exact version and validates it before
activating it for future launches. Running sessions keep their existing process
and version. The retained result records the old and target versions. If
preparation, validation, or activation fails, that attempt preserves the previous
selection. Kandev reports the failure and does not repeatedly retry that target. An interrupted
update has an unconfirmed result; review the current selection before retrying.

### Update several managed runtimes at once

The manager reviews exact targets before approval. Select the rows to change, or
use the select-all control, then choose **Update all** or **Update selected**.
An empty selection disables approval. Compatibility information returned by the
preview stays visible before you approve.

Bulk updates cover only enabled, available, Kandev-owned pinned runtimes with a
known newer version and a supported validated update. External installations,
harness-owned updaters, managed fallbacks, OpenCode family migrations, rollback,
repair, and unknown checks keep their individual actions. A runtime with unsaved
automatic-update changes must Save or Reset that policy before it can join bulk
approval.

When a bulk preview check fails, that row cannot join approval. One failed check
shows its reason in the row with **Retry check** and, when available, **Manage
versions**. Multiple failed checks share one summary with a group retry. Both retry
actions perform only a check; they do not install an update.

Each approved target is attempted once through the normal per-runtime validation
path. If the runtime identity, family, source, selection, or target changes after
review, that row fails and requires a new review. One failed admission does not
stop other approved rows. The backend can prepare independent runtimes
concurrently.

The result list shows submission, job progress, success, failure, or an
unconfirmed result. Queued and accepted states are progress, never success.
**Retry failed** returns only failed targets to review; successful targets keep
their result. A lost response stays unconfirmed and is never replayed
automatically. Use **Refresh status** to recover retained server jobs. Closing
the manager or changing routes does not cancel approved work, but reload cannot
reconstruct which unsubmitted requests a lost browser approved.

Use **Manage versions** to retry manually, choose an older stable version, or
return to the Kandev default. A manual version choice turns off automatic updates,
so Kandev does not undo your choice. Disabling automatic updates also prevents a
candidate still being prepared from activating. To retry automatically after a
failure, turn the option off and save, then turn it on and save again.

Externally managed npm packages and native CLIs show **Manual update guidance**
when vendor documentation is available. Their supported vendor or package-manager
updates remain owned by the operator. Kandev does not infer update authority from
`PATH` or run an unverified global updater. Custom commands, virtual agents, and
other runtimes without a supported updater explicitly show the unsupported state.

<details>
<summary>Add a custom terminal agent</summary>

### Add a custom terminal agent

In **Settings > Agents**, open the page actions menu and select **Add custom agent** for a CLI that Kandev does not register. Enter a display name, a protocol, and a command. The entire command is split on whitespace with Go's `strings.Fields`.

That parser is not a shell and is not quote-aware: quotes and backslashes do not preserve a path or model containing spaces as one argument. Test the exact resulting argument split before assigning it to work.

A **Terminal** agent runs as passthrough. It also takes an optional model label, and `{{model}}` in the command is replaced by that value. It gains no ACP features: no structured permission prompts, no model discovery, no modes, no session configuration.

An **ACP** agent is driven over the Agent Client Protocol instead, so it does get structured chat, tool calls, permission prompts, and probed models and modes. Enter the command that starts the CLI's ACP server, usually behind a flag such as `--acp`. Its model comes from the capability probe rather than the command, and its MCP servers travel in `session/new`, so neither the model label nor the MCP strategy is offered.

</details>

## Create and configure a profile

Select an agent, create a profile, then open **Settings > Agents > _Agent_ > _Profile_**. The page shows only the settings supported by that agent, in this order:

- the profile name;
- **Model**, with the start model, mode, and the **If the model is unavailable** choice;
- **Permissions**;
- **Launch options**. Rows such as MCP servers, environment variables, CLI flags, AI provider, command prefix, and command preview show their current value and open in place. A row you have changed shows that it is unsaved, even while closed.

**Enabled** and **Duplicate** are at the top of the page, and **Delete profile** is in the **...** menu beside them. On phones, **Duplicate** is also in that menu and **Enabled** is a row below the name.

**Duplicate**, on the profile page or in the agent's profile list, opens a dialog where you set the copy's name, start model, and mode. Everything else is copied, including permissions, CLI flags, environment variables, and MCP configuration. From the profile page, unsaved changes go to the copy and the original stays as saved. Workspace MCP server selections are not copied; Kandev asks you to save or discard unsaved ones before it leaves the page.

On **Settings > Agents**, administrators can reorder an agent's profiles using its drag handle with a pointer or touch. For keyboard control, focus the handle, press **Space** to pick up the profile, use the arrow keys to move it, and press **Space** again to save (or **Escape** to cancel). The order is saved for that agent, shared with other open Settings pages, and used in the Settings navigation tree. Creating or duplicating a profile places it first in that agent's Settings list.

This order applies only to Settings. Task creation, in-task agents, handoff, and other profile selectors keep their existing option order, contextual recency, and default selection.

| Setting                                | Runtime behavior                                                                                                                                                                                                                                                                                                                                   |
| -------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Name                                   | Label shown in workflow, session, and automation selectors.                                                                                                                                                                                                                                                                                        |
| Model                                  | Requested through ACP when the agent supports model selection. Leaving it unset uses the agent's default where the form allows that.                                                                                                                                                                                                               |
| If the model is unavailable            | **Use the executor default** (the default), **Use another model** that you pick, **Choose automatically**, or **Stop with an error**. Stopping keeps your saved fallback choice for later. If the saved model is absent and exactly one bracketed variation is advertised, Kandev can use that variation with a warning.                           |
| Mode                                   | Requested through the installed agent's advertised ACP session control before the first prompt. Kandev prefers its mode config option and supports legacy `session/set_mode`. An explicit mode must be confirmed by the agent or startup holds the prompt. Applying a mode does not write Claude settings or redirect its configuration directory. |
| Configuration options                  | Dynamic ACP values requested with `session/set_config_option`.                                                                                                                                                                                                                                                                                     |
| CLI flags                              | Enabled entries are tokenized and appended to the ACP launch command.                                                                                                                                                                                                                                                                              |
| Command prefix                         | Optional launcher argv for structured sessions, ACP probes, and native terminal passthrough. No provider plugin is required.                                                                                                                                                                                                                       |
| Environment                            | Literal values or references to Kandev secrets, resolved when the process starts.                                                                                                                                                                                                                                                                  |
| Provider                               | Native uses the agent default. OpenAI-compatible sends ACP requests to the configured HTTP(S) router and can use a direct API-key secret or a workspace-provided key.                                                                                                                                                                              |
| CLI passthrough                        | Uses the CLI's native terminal interface instead of a structured ACP conversation.                                                                                                                                                                                                                                                                 |
| Enabled                                | Keeps the profile available to existing sessions and settings while hiding it from new task, session, handoff, and Quick Chat selectors.                                                                                                                                                                                                           |
| Auto-approve all permissions           | Answers automatically with an offered `allow_once` or `allow_always` option. Requests without an allow option stay pending for a person to answer. Every automatic decision keeps its option and source in permission history. It is off by default.                                                                                               |
| MCP servers                            | Adds profile-specific external MCP servers when the agent supports MCP.                                                                                                                                                                                                                                                                            |
| Share local Cursor MCP credentials     | Enabled by default for Cursor ACP and Cursor-strategy terminal profiles. It applies only to local executions that share the backend home directory.                                                                                                                                                                                                |
| Import local Cursor plugin MCP servers | Enabled by default for Cursor ACP and Cursor-strategy terminal profiles. Imports supported local plugin and user MCP definitions into task worktrees. On supported macOS installations, enabled marketplace plugins are discovered from Cursor’s account service and matched to their exact cached revision.                                       |

Agents can inspect and update declared profile settings through the compact
`search_settings_kandev`, `describe_setting_kandev`, `get_settings_kandev`,
and `update_settings_kandev` tools. Use the separate
`agent_profile_mcp` target for the profile MCP document. The settings tools
preserve profile validation and save replacement lists atomically. They never
return environment values or MCP credentials; use references or the existing
interactive credential flow when a secret is required.

Model and mode choices are probed from the locally installed CLI. Opening a saved concrete profile checks its saved environment, CLI flags, and command prefix. Saving or duplicating an unchanged profile can reuse a successful check for 30 seconds; **Refresh models** forces a fresh check. If you edit any of these launch settings, select **Refresh models** before you choose a model. Kandev probes the current draft without saving it or sending a prompt. A secret reference is resolved on the Kandev host and its value is not sent back to the browser. Probe status can report **auth required**, **not installed**, **not configured**, **unsupported**, or **failed**; a saved model name does not prove that the current provider account can use it.

When an ACP agent returns a mode config select, **Start mode** shows its choice
names and saves the exact values. Kandev uses legacy mode IDs only when the agent
does not return that select. A saved ID outside the current catalog stays visible
as a custom entry. Keep it when the task repository defines that mode. Otherwise,
select an advertised choice and save the profile. Startup stops before the first
prompt if the active session rejects the saved ID.

For a mode defined in a repository, open **Start mode**, type its exact ID,
select the custom entry, and save the profile. The host probe runs outside the
task repository, so it may omit that mode and show options for the host default.
Leaving the mode unset uses the agent's default.

### Use an OpenAI-compatible provider

Open the **Provider** section in a profile that supports this feature. Select
**OpenAI-compatible provider**, enter the absolute router base URL, and select
an optional personal Global or eligible Org API-key secret, or choose
**Workspace-provided** and bind the key in [Workspace Settings](team-access.md#workspace-provided-profile-credentials). Enter the model ID that the router accepts.
The model field is free text because the router owns the model catalogue.
A credentialed URL, including one with a workspace-provided key, requires
HTTPS or a loopback host. Changing the provider recipient requires rebinding
the workspace key.

Kandev sends the provider URL and optional bearer key through the ACP gateway
authentication request when a new process starts. A running process keeps its
existing provider settings until it restarts. CLI passthrough cannot use this
provider because that path does not run the ACP authentication handshake.

Configuration options are resolved for the model selected in the profile. An
agent can therefore show a different option set for each model. If a model
change makes a saved option value unsupported, Kandev removes that value after
a successful resolution; a failed resolution keeps the draft unchanged so you
can retry it.

### Use a dynamic profile

> [!EXPERIMENTAL]
> Dynamic agent routing is enabled by default in production, development, and
> E2E. To turn it off, disable `features.dynamicAgentRouting` under
> **Settings > System > Feature Toggles** and restart Kandev. Saved profiles and
> circuit history are retained while it is off.

Choose the **Dynamic** agent family when you create a profile. Add concrete
profiles in the order that Kandev must try them. The logical dynamic profile
stays selected in the task and utility binding, while each launch uses one
concrete candidate behind the scenes. Candidates must be enabled, launchable
profiles. Dynamic profiles and rich Office profiles cannot be candidates.

Use the **Dynamic agents** card at the top of **Settings > Agents** to create
and list dynamic profiles. The card is hidden, and dynamic profiles cannot be
selected for new work, when dynamic routing is disabled. A new profile starts
with its name and candidates; enable or disable it later from the profile
editor.

Office identities select a concrete or dynamic execution profile on their
Configuration page. On upgrade, legacy Office workspace routing, agent
overrides, fallback order, role tiers, and provider tier mappings are migrated
once per workspace into deterministic dynamic profiles, and unbound Office
identities are bound to them. Existing bindings and user-edited profiles are
not overwritten; legacy rows remain unchanged but are no longer editable or
served. Unrepresentable configuration such as wake-reason tier policy is
reported as a migration warning on the Office dashboard. With dynamic routing
disabled, concrete Office bindings continue to launch and dynamic Office
bindings launch their first enabled candidate without fallback.

**Candidate tiers.**

Candidate tiers are part of the single **Dynamic agent routing** setting; there
is no separate tiers toggle. With dynamic routing enabled, select **=** between
adjacent candidates in the dynamic profile editor to join or split their tier.
Move and remove controls retain candidate identity and saved selection metadata.
Turning dynamic routing off hides dynamic profiles and preserves their saved
tier metadata.

Each tier head offers saved order, round-robin or pace, plus same-tier-next or
next-tier failure direction. Tier order always takes precedence. Existing
failure policies still decide retries, waits and whether to continue; fallback
does not return to an earlier tier or an already tried candidate in the same
failure chain. If a candidate edit leaves the route unable to locate its
previous tier, select **Retry** to start a fresh chain. A verified successful
turn ends the chain. Turning tiers off restores flat routing and retains saved
groups. Turn tiers back on before saving an edit that splits a saved group.

Round-robin rotates committed choices within a tier after the last choice. Task
sessions, utility calls and taskless Office runs share that history; review
calls do not advance it.

Pace prefers the candidate with the most subscription allowance left relative
to how fast it is being used before its reset. It reads the same subscription
usage that Kandev shows for Claude and Codex subscription logins, refreshed in
the background for pace tiers only; selection never waits for a usage request.
A candidate without a reading keeps its saved position after the measured ones.
Kandev skips candidates whose allowance is used up. When an eligible candidate
has remaining allowance and no measured pace, Kandev compares remaining
percentages across the tier.

Each candidate has a policy for two shared provider-error classes:

- **Transient errors** include capacity, overload, network, timeout, rate, and
  provider-availability failures.
- **Hard errors** include authentication, subscription, quota, credit, model,
  provider-configuration failures, and provider account restrictions.

For each class, configure exponential same-candidate retries, the maximum
retry count, the initial interval, reset-date waiting with a maximum wait, and
the final **Skip candidate** or **Stop for manual recovery** outcome. Kandev
uses a trusted future reset date at most once for a candidate and class when it
fits the configured maximum. It then applies the retry schedule and outcome.
Unclassified, task, repository, permission, tool, and ambiguous mid-turn
failures stop for manual recovery by default. The optional repeated-failure
policy below is a narrow exception for eligible, current, effect-safe
unclassified failures. The error catalogue is versioned and can grow as
provider signals become known; an ambiguous new signal fails closed. A future
classifier may improve catalogue coverage, but no model is called to classify
errors today.

Native code review uses the same saved candidate policy for classified provider
failures and keeps its selected candidate across prompt batches in one review
run. Each prompt batch permits at most eight candidate dispatch attempts. Partial
output, cancellation,
and inference admission refusals stop automatic fallback. A request deadline
without confirmed child termination also stops the review, even while its parent
budget remains active; automatic recovery from that deadline is not available.

Dynamic profiles also have an API-only option for repeated, safe unclassified
failures. It is off by default and is not exposed in the profile editor. In a
candidate's `policies` object, set `unclassified` to:

```json
{
  "enabled": true,
  "consecutive_failure_threshold": 3
}
```

When enabled, the threshold must be an integer from `2` to `10`. Configure the
field through `POST /api/v1/agents/dynamic/profiles` or
`PATCH /api/v1/agent-profiles/:id`, along with the candidate's existing
transient and hard policies. An omitted or disabled policy does not count
failures; a disabled policy must use a threshold of `0`.

Kandev counts only a current task-session failure that has complete trusted
evidence and no output or tool activity. Eligible errors are a terminal
`unknown_provider_error` before output, or a typed agent process-start or
session-initialization `agent_runtime_error`. A turn that ends normally
(`end_turn`) with no assistant answer text, plan content, or tool activity also counts,
including a turn that contains only reasoning;
consecutive empty turns match each other. For provider errors, each counted
failure must have the same code, origin, phase, provider, and complete
diagnostic. Kandev normalizes whitespace only; case and punctuation remain
significant. Diagnostics that need redaction or truncation stay on manual
recovery. Task, repository, permission, tool, cancellation, ambiguous
mid-turn, stale, and other unclassified failures also remain manual.

Below the threshold, each failure stops for manual recovery. Use **Retry** to
make the next attempt; there is no automatic retry timer. On the threshold
failure, Kandev tries the next enabled candidate in order, without wrapping to
an earlier candidate. If no next candidate is eligible, recovery remains
manual. The count resets when a failure is unsafe or different, when the
candidate, profile, policy, or workflow step changes, or after a successful
turn. This extension applies to task sessions. Office runs and utility calls
remain outside its scope.

Any workflow step can veto this policy with
`disable_unclassified_fallback: true`. The field is available through the
workflow-step API and is included in workflow import/export. The veto applies
to the step's task session even when the candidate policy is enabled.

After a provider switch, the failed resource enters the shared circuit backoff:
1, 5, 15, and 30 minutes, then 1, 2, and 4 hours. Failures in one open window
count as one incident. A failed probe advances the ladder, while a successful
probe keeps its count. A clean completed turn resets the count. A trusted
provider reset time can extend the wait; inferred reset times are capped at
24 hours. Kandev runs an exclusive health probe before a dynamic candidate
becomes eligible again.

Because `features.dynamicAgentRouting` is enabled by default, fixed profiles use
the same shared circuits even when no dynamic profile exists. A fixed profile waits for
its resource circuit to expire and does not switch to another provider. The
flag ships off in production, development, and E2E profiles and requires a
restart. Setting it to `false` stops new fixed-profile circuit charging and
resets and preserves saved dynamic profiles and circuit history. This shared
error classification is used by task/Kanban, utility and Office execution,
while per-candidate policies are configured on dynamic profiles.

#### Send messages while a fixed profile waits

A notice above the composer names the provider and the reset time. You can keep
sending messages: Kandev queues them and delivers them after the wait ends.

If the limit ended early, for example after you upgraded your plan, select
**Try now** in the notice. Kandev permits one turn in that session. The turn
uses the next queued message, or your next message if the queue has auto-run
off or is empty.

- If the turn completes without a provider error, every session waiting on the
  same resource can continue.
- If the provider still refuses, or you cancel the turn, the other sessions
  keep waiting.

**Resume**, **Start fresh session**, and continuing from history in the recovery
card also permit one turn. A provider account hold has no **Try now** action;
see [Release a provider account hold](#release-a-provider-account-hold).

When a usage limit stops a session and no other agent takes over, a bar replaces
the message box and shows when the limit resets. Select **Use another agent** to
continue in a new session with a different profile, or **Resume** after the reset.
**More actions** has **Start fresh session** and the technical details. Kandev
does not resume the session for you at the reset time. If **Resume** fails, the
bar shows the reason and offers **Try again**.

When **Resume** returns to the saved conversation, its history row says the
turn did not finish. Select **Continue** to send one visible `continue` message;
your composer draft stays in place. Continue is available while no later
message or response appears and the session accepts input, regardless of the
reset time.

When a task launch waits for session capacity, Kandev keeps the selected
destination and retries it automatically. Inspecting another session does not
change the workflow's selected step or primary session. You can open another
session and use its normal controls. Kandev resumes it when the session can run;
the automatic session ceiling still applies unless you explicitly start,
resume, or use Send Now on the session.

Opening or refocusing a conversation parked by the ACP idle policy normally uses
automatic admission. [Agent Sandbox conversations](executors.md#run-tasks-with-agent-sandbox)
stay parked on focus. Send a message to continue a waiting conversation.
For a stopped or failed conversation, use **Resume** when that action is available.
With **Limit automatic sessions** enabled and capacity
full, it stays parked without a manual-override notice. A queued focus resume,
including a completed conversation, retries when capacity is available and
only while the same conversation remains idle-suspended. Explicit **Resume**
and **Send Now** keep manual admission. Ordinary message delivery waits for
capacity through the same ceiling. When **Prevent auto-start on open** is
enabled in the web app, focus does not send that resume; the composer shows the
start hint and a message to the parked conversation resumes it instead.

Provider errors that occur before a result can use the configured action, such
as retrying the current candidate or trying the next candidate. A started turn
with an ambiguous result does not switch providers automatically. If no
candidate is eligible, the session waits for a recovery action. After the
current turn settles, use **Retry current agent** or **Try next agent** in the
session recovery surface. These actions use the current route generation, so a
stale browser action does not replace a newer route decision.

Each dynamic profile has a **Try the next candidate after a provider limit**
toggle in its profile editor, below the candidate list (off by default; shown
while dynamic routing is enabled). When it is on for the profile that drives a
task, a rate limit, exhausted quota, overloaded or unavailable provider, or
model capacity error that stops a turn which already produced output or edited
files performs **Try next agent** once for
you after the turn settles. The next candidate continues from the saved task
context; the failed request is not sent again. One line in the conversation then
says which agent stopped, why, and which one continued. This also covers a turn that the
agent started itself, for example after a background job finished. If the same
candidate fails the same way again in that chain, or no candidate is left, the
session waits for you as before.

The same dynamic profile editor can also turn on **Retry a failed route
automatically** and set its limit (1 to 3, default 1). When a rate limit,
exhausted quota or unavailable provider leaves a task route waiting for a
recovery action, Kandev presses **Retry** for you once the candidate's limit
has passed, no sooner than one minute later. It stops after the limit until a
turn succeeds, or when the same candidate fails the same way again. If mid-turn
failover is also on, it acts first. A manual **Retry** on a route with no
selected candidate picks again in candidate order, including after **Stop**.

#### Release a provider account hold

An account restriction has a different recovery path from a timed backoff.
When a gateway diagnostic starts with `Error from provider ...: 403 Forbidden`
and contains `user_blocked` or `your access has been restricted`, dynamic
routing holds the failed concrete execution profile. A plain or structured
HTTP 403 does not establish this hold. Other profiles, including profiles
sharing credentials, remain eligible.

The hold has no expiry or health probe and survives a restart after its state
is saved. Retries, reset waits, retained-route resumes, and selected launches
cannot bypass it. A hold never replays a prompt or starts another agent by
itself; the existing output and tool-effect safeguards still decide whether
fallback is safe.

Resolve the account restriction with your provider first. In the chat notice,
choose **View held profiles**, or open **Settings > Agents**. Find the affected
profile and choose **Release hold**, then **Confirm release**. This clears the
hold for that profile only; other profiles sharing the same credentials remain
eligible. Return to your session to continue. Kandev does not resend a message
automatically.

If you cannot configure settings, ask someone with settings configuration access
to release the hold. If the hold is already clear, refresh the session. If
release fails, check the profile status and retry if it is still held. **Try now**
is available only for timed waits.

Release changes no credentials, profile settings, other holds, or candidate
order. The authenticated release request is still available if the UI is rolled
back: `POST /api/v1/agent-profiles/:id/account-block/release` with settings
configuration access and the interim settings interlock; HTTP 200 returns
`{"released":true}` for a closed hold or `{"released":false}` when already
clear. HTTP 404 means missing or workspace-scoped, 503 means runtime unavailable,
and 500 means the hold remains. A 401 or 403 indicates authentication,
permissions, or interlock rejection. Bearer credentials are rejected on this
settings route; see
[Scope agent profiles and MCP definitions](security.md#scope-agent-profiles-and-mcp-definitions).

#### Provider keyword and context classification

Contextual classification is governed by `features.dynamicAgentRouting` for
eligible dynamic attempts; the standalone keyword-context setting is retired
and its old saved or environment overrides are inert. This classifier recognizes
unmatched provider diagnostics using structural signals and keyword
combinations. Existing typed errors, known signatures, candidate policies and
output/tool safety checks still take precedence, and fixed or non-route attempts
use the classifier-off baseline. New assistant text remains output unless the
existing diagnostic correlation accepts it; routing never authorizes replay
after effects.
Explicit reset hints control suspension expiry. Model-scoped failures do not
suspend unrelated models. Account-wide limits require a proven current launch
credential binding; unknown bindings retain narrower scope.

### Host probes and executor model catalogs

The model list shown while editing a profile comes from a host probe. It is an
editing hint, not a launch gate. A profile remains selectable when its saved
model is missing from that host list. Profile selectors show an amber warning
icon for this difference. On a desktop pointer, hover or focus the icon to
read its tooltip. On a touch device, select the icon to open its warning
drawer. Inspect the model list in profile settings for discovery details.
Authentication, installation, and probe-failure indicators remain visible on
profile selectors.

At task launch, the selected executor's ACP catalog is authoritative. Kandev
sends the requested model only when the executor advertises it. Profiles are
compatible by default, so an unavailable saved model can use an advertised
explicit fallback (**Use another model**), one unique bracketed variation, or the executor's current
or default model. Kandev records one warning with the requested and effective
models when it continues with a different model. **Choose automatically** allows
provider-default continuation and ignores the saved explicit fallback.

Select **Stop with an error** when the profile must keep the saved model. The
executor must advertise and accept that model before the first prompt. An empty
or unsupported catalog, an unavailable model, or a failed apply stops the
session before inference. Kandev never sends an unadvertised model and never
rewrites the saved profile model.

For Claude ACP profiles, you cannot save a new or changed strict selection when
Start model is the bare `sonnet`, `opus`, `haiku`, or `fable` alias and the same
profile sets a different nonblank `ANTHROPIC_MODEL` value. Select the full model
ID you want to use, or remove that environment entry. Existing profiles with
this pair can still be edited in other ways or repaired. Save validation checks
only literal values in the profile. It does not resolve secret-backed or
inherited values, and this alias/environment conflict check runs only when you
save the profile. At launch, exact-model policy checks whether the selected
executor advertises and accepts the requested model ID before the first prompt.
A successful save does not guarantee that the selected executor advertises the
model.

For Auggie ACP task sessions, Kandev also requires the selected model and mode
to take effect before it sends the first prompt. If a failed session offers the
explicit recovery **Resume** action, it keeps the same conversation and skips
saved mode and model overrides for that attempt only. Saved profile and session
settings remain unchanged, and later ordinary starts or resumes enforce them
again. See [Manage session state](sessions-and-review.md#manage-session-state)
for the recovery notice and resolved or dismissed history in Chat.

The host model list is only an editing hint. A missing host-probe model keeps a
profile selectable and shows an advisory warning; the executor catalog decides
the launch result. Upgrades and omitted API fields keep existing profiles
compatible, with strictness off until a user enables it. Optional portable
configuration can copy selected allowlisted files to a remote executor, but it
cannot guarantee equal host and executor model catalogs.

When a started ACP probe fails during discovery, inspect the backend logs for
the child-side cause. Failed profile probes record the managed-runtime failure
classification and a bounded, sanitized stderr tail while their response stays
generic. A line cut off at the beginning of the retained tail is omitted to
avoid exposing part of a credential.

### Handle a quiet agent turn

After five minutes without turn output, Chat shows **Still waiting for the
agent.** or identifies the tool it is waiting on. If the turn resumes and goes
quiet again, Chat shows a new notice. The turn stays active.
Silence alone does not mean the agent failed or that it is safe to repeat the
instruction.

Copilot can post its final message and keep the turn open while a shell command
still runs. Chat then shows **Still waiting on a background command.** Select
**Background** above the message box to see the command. Copilot continues when
the command ends. Kandev cannot stop one Copilot command separately, and
**Cancel turn** can leave the command running. To stop it, end its process on the
machine that runs the agent.
The command's reported exit code also appears on its original chat card.

Select **Cancel turn** to request cancellation. The control stays disabled and
shows a progress indicator until the request settles, including after a page reload.
When cancellation is confirmed, you can continue the conversation. If Kandev
cannot confirm the outcome, delivery remains blocked and Chat shows the
existing recovery controls. Kandev does not automatically replay the instruction.

Select **Resume** to check the saved conversation. If received events are still
being applied, Resume can wait up to 10 seconds. Its control stays busy during
the check. If the wait expires or the evidence cannot be verified, delivery
stays blocked. You can try Resume again after the connection or storage issue
is resolved.

### Monitor capability and subscription status

Use the profile refresh control after installing, authenticating, or upgrading an agent. A manual refresh updates both the advertised models, modes, and commands and the visible capability status, so an old failure banner does not remain authoritative after the local CLI recovers.

<details>
<summary>Office agent quota and provider usage</summary>

### Monitor Office agent quota

> [!EXPERIMENTAL]
> Office mode is feature-flagged and disabled in the production profile by
> default. Enable **Office mode** under **Settings > System > Feature Toggles**
> and restart Kandev to try it; its routes and agent surfaces are still in
> progress. For stable host-CLI installation and profile configuration, use
> **Settings > Agents**.

When [Office mode](feature-status.md) is enabled, open **Office > Agents** and
select an Office agent to see its **Subscription Quota** on the overview; the
Office dashboard also summarizes the highest utilization across subscription
agents. These cards appear only for supported subscription agents with provider
credentials.

For account-wide provider usage across supported providers, install the
[Provider Usage plugin](https://github.com/kdlbs/kandev-plugin-provider-usage).
It adds a provider pill to the session top bar and can add a compact display to
the global status surface. That surface is off by default and follows the
portable **Show status bar** preference under **Settings > Preferences >
Appearance > Status Bar**; saving applies without a restart. If it is off, the
session top-bar pill remains available. When it is on, the plugin can also
appear in the desktop/tablet bottom bar or phone Status drawer. Configure the plugin under
**Settings > Plugins > Provider Usage**. These usage surfaces are operational
signals, not a billing ledger or a guarantee that the next request will be
accepted; provider availability, account policy, and concurrent usage still
apply.

</details>

<details>
<summary>CLI flags and command prefixes</summary>

### CLI flags

Each flag entry has a raw value, description, enabled state, and an agent-specific default where applicable. Only enabled entries reach the process. Kandev tokenizes each raw value as command arguments: `--add-dir /shared` becomes two arguments.

The field is not a shell script. Pipes, redirects, variable expansion, and command substitution do not run as shell syntax. Empty or malformed quoting is rejected. Keep separate profiles for materially different permission or workspace flags, and recheck customized flags after upgrading the CLI.

Claude CLI passthrough uses standard output by default. Add an enabled `--verbose` entry to the profile CLI flags when you need diagnostic output.

For Copilot, enable **Long context** in **CLI Flags** to pass `--context long_context` at launch. This option is off by default. To use long context for a new session, select a profile with the flag enabled and a model that supports it. Copilot controls the effective window and billing. Larger windows can use more AI credits. See [GitHub's supported Copilot models](https://docs.github.com/en/copilot/reference/ai-models/supported-models#models-with-extended-capabilities).

For a Copilot ACP profile, open **Start model**, choose **Copilot Fusion**, select a tier in the picker, and save. The choices come from the installed CLI. Your account or organization policy may restrict which tiers run. Kandev requests the tier for new sessions; Copilot may report **Auto** in chat. To stop requesting Fusion, select a different start model, including **Auto**, and save. If a saved tier cannot be verified, refresh the model list or choose **Remove Fusion**. See [GitHub's Fusion documentation](https://docs.github.com/en/copilot/concepts/models/copilot-fusion).

For Antigravity, **Skip Antigravity CLI tool prompts** adds `--dangerously-skip-permissions` to a supported `agy acp` launch. It is off by default. When applied, Antigravity automatically approves all tool requests. Kandev applies it only when the selected CLI advertises the flag and the session policy allows blanket approval; standalone, coordinator, and managed-tool sessions keep their normal permission flow. This is separate from Kandev's **Auto-approve all permissions** setting.

Some older profiles contain compatibility fields such as Auggie's `allow_indexing`; current launch behavior is represented by the active profile settings and flags.

### Command prefixes

**Command prefix** wraps structured agent sessions, ACP model discovery and utility prompts, and native terminal passthrough. Basic wrapping requires no provider-specific plugin. Kandev parses the prefix into structured argv rather than running a shell: quote a path containing spaces, for example `"/opt/launchers/safe wrapper" --`. The resulting argv is prefixed to the agent command, so shell features such as pipes, redirects, variable expansion, and command substitution are not evaluated.

The prefix must contain a nonempty first argv element that is not flag-like. Malformed quotes, a trailing escape, an empty launcher, or a prefix beginning with `-` is rejected when you save or preview it. If an older persisted profile contains an invalid prefix, Kandev fails the launch rather than silently running the agent without its configured launcher. Check the command preview after changing a prefix.

The wrapper executable and all paths must exist on the execution host. Host model discovery uses the Kandev host. Remote sessions use their executor. A bare executable name uses the final process `PATH`. A relative executable path is relative to the working directory. Kandev does not search the current directory implicitly.

Use these references as complete, separately quoted arguments:

- `"{{kandev.work_dir}}"` resolves to the current execution working directory.
- `"{{kandev.managed_npm_dir}}"` resolves to Kandev's private managed npm directory on that host.

For example, `"/opt/launchers/safe wrapper" --work-dir "{{kandev.work_dir}}" --` passes the working directory as one argument. Embedded references such as `--work-dir={{kandev.work_dir}}`, unknown references, and references in the executable position are rejected. Triple braces escape a literal reference: `"{{{kandev.work_dir}}}"` passes `{{kandev.work_dir}}` unchanged.

Kandev applies the wrapper once per process launch, including restart and resume. A missing wrapper or incompatible execution runtime fails the operation. Kandev does not retry without the wrapper. A failed model refresh preserves the selected model. Correct the prefix and select **Refresh models** to retry.

Wrapped ACP probes require an authenticated agentctl control connection. Agentctl with authentication disabled refuses wrapped control requests. Native non-ACP utility transports do not support wrappers and return **unsupported**. This restriction does not prevent a supported agent's native terminal passthrough from using a wrapper.

SSH native terminal passthrough does not yet carry wrapper settings. Kandev refuses a wrapped SSH terminal launch before starting the remote agent. Local native terminal wrapping and compatible remote ACP execution remain supported.

Wrapping alone does not establish a sandbox policy. The wrapper owns its access rules and platform support. Rich sandbox configuration through plugins is not implemented.

</details>

## Environment variables and secrets

Create reusable secrets at **Settings > Global Secrets** (`/settings/secrets`), then select a secret reference in a profile environment entry. Secret names are 1–100 characters and values are 1–10,000 characters. Editing a secret with a blank value keeps the saved value.

Kandev has two secret scopes:

- **Global** secrets are available to the current user across their workspaces. When authentication is disabled, Global is install-global.
- **Workspace** secrets belong to one workspace and can be selected by that workspace's repositories. Direct Agent and Executor profile references use personal Global or eligible Org secrets. A **Workspace-provided** input can use a local Shared or eligible Org secret selected by the consuming workspace. A selected managed authentication method can use a Workspace secret when the task's authorized workspace can access it.

The Global Secrets page manages personal Global and administrator-managed Org secrets. Manage Workspace secrets from **Settings > Workspaces > _workspace_ > Secrets**. Direct Agent and Executor profile secret selectors show personal Global and eligible Org secrets. Choose **Workspace-provided** to declare an input, save the profile, then bind it under **Settings > Workspaces > _workspace_ > Profile credentials**. A direct Workspace secret ID in the profile remains invalid. See [workspace-provided profile credentials](team-access.md#workspace-provided-profile-credentials) for eligibility, missing-binding behavior, copies, and retained-task restrictions.

To rotate a secret, choose **Edit**, change the name or value, and save. The edit form replaces that secret’s row, hiding any previously revealed value. After saving, choose **Reveal** to fetch the current value. These controls are also available on phones. Org values rotate under the same ID; current access policy is checked before delivery. Saving does not change the environment of an already-running process or an open terminal. To use the new value in a task, stop its sessions, preserve uncommitted work, use **Reset Environment**, and launch a new session; a restart or warm resume can retain the old environment snapshot. For Sprites, verify the old sandbox was destroyed.

Copy or move a secret between scopes from the **Copy/Move** action on a personal secret row. Shared and Org secrets cannot be copied or moved. The dialog picks Copy or Move, chooses a destination (Global or another workspace), and lets you edit the target name; it is pre-filled as `<name> (from Global)` or `<name> (from <workspace name>)` so copied secrets keep their origin visible. Moving removes the original after the copy is safely in place, and the value is transferred server-side between encrypted rows. It is never shown or copied through the browser. A target name that already exists in the destination blocks the action until you rename it.

Kandev encrypts secret values at rest with AES-256-GCM. The encryption key is `<KANDEV_HOME_DIR>/data/master.key` (by default `~/.kandev/data/master.key`) and is created with owner-only file permissions. `KANDEV_DATABASE_PATH` does not relocate this key. Protect and back it up with the Kandev database; losing it makes stored values unreadable. Reveal requires the saved secret's management authority; reaching the Secrets settings alone does not grant access.

Profile environment rules are:

- at most 100 entries;
- key length at most 256 characters and value length at most 8,192 characters;
- keys cannot contain `=` or a NUL character, and values cannot contain NUL;
- duplicate keys are rejected;
- `TASK_DESCRIPTION` and `KANDEV_*` keys are reserved, apart from the dedicated controller-owned Copilot grant selector;
- an entry must use exactly one source: a literal value, a direct secret reference, or **Workspace-provided**;
- provisioning credentials such as `SPRITES_API_TOKEN` and the Copilot grant selector cannot use **Workspace-provided**.

Kandev resolves secret references at process launch and cold resume. Required references must be readable before the agent starts. Org references and workspace-provided inputs always fail closed, including paths that allow an unavailable personal environment entry to be omitted. Resolution errors identify the environment key and its source.

Secret deletion is blocked while an agent profile, executor profile, or repository environment references the secret. When you select Delete, Kandev checks first. If the secret is in use, a dialog lists the affected resources and does not offer a delete action. Remove or replace those references before deleting the secret.

If a reference is already broken, open the named profile and select the replacement secret for the affected key, save, and retry. For a visible repository reference, open that repository's environment settings and replace the binding. A redacted `repository` reference means the repository is in a workspace that you cannot access; a workspace user with edit permission must locate and replace the binding in that workspace's repository settings. If no such user exists, ask a workspace owner or administrator to grant access or repair the binding. Creating a secret with the same name does not repair the reference because each secret has a separate ID.

API clients can explicitly force deletion. This leaves broken references; repair them before launching affected tasks. Deleting an Org secret also preserves restrictions on tasks that already received it; replacing a profile binding does not remove that history. See [Org secrets](team-access.md#org-secrets). See the [secret deletion API contract](websocket-api.md#settings-secrets-and-automations).

Repositories can bind an environment key to a Global secret, an eligible [Org secret](team-access.md#org-secrets), or a Workspace secret from the same workspace under **Settings > Workspaces > _workspace_ > Repositories**. A task inherits bindings from every attached repository. Repository bindings are secret references, never values, and a repository binding to a deleted or unreadable secret blocks that task's launch. If two sources provide the same key, Kandev deduplicates an identical secret reference and rejects every other collision; repository order never chooses a winner.

Literal values remain in profile configuration. A secret reference avoids copying a token there, but the selected agent and its child processes still receive the plaintext at runtime. Use narrowly scoped credentials, and keep read-only review profiles separate from profiles allowed to publish, merge, deploy, or administer external systems.

For Claude on a remote executor, an `ANTHROPIC_API_KEY` entry in the agent profile is enough in **Kandev managed** mode. You do not need to select the same secret again on the executor profile. `ANTHROPIC_API_KEY` and `CLAUDE_CODE_OAUTH_TOKEN` are separate routes: the API-key route does not write an OAuth credential file, and the OAuth route keeps its existing setup script. Both bindings can be saved independently in executor settings. A guarded workflow preview or apply validates every retained profile and executor binding for the current user. It rejects a missing, deleted, unreadable, empty, or otherwise unauthorized effective binding even when another valid route exists. Direct Workspace secret IDs remain invalid in profile environment entries; workspace-provided inputs use the consuming workspace binding. A valid API key therefore does not hide an unusable retained OAuth secret; repair or remove that binding if you no longer use it. This admission checks configuration only; the provider still decides at execution time whether it accepts the credential. These agent-profile environment entries use personal Global or eligible Org direct references, or an explicitly workspace-provided input. A selected managed Claude method in **Remote Credentials** resolves the stored secret's own scope and can use a Workspace secret that the task's authorized workspace can access. **Use remote host credentials** on the executor profile leaves Claude authentication to the destination and skips these managed deliveries; see [Remote Credentials](executors.md#remote-credentials).

### Use two OpenCode accounts

Supported stable OpenCode v2 runtimes at version 2.1.2 or newer can use a saved login before a profile's `OPENCODE_API_KEY`. To use two accounts in separate profiles, store each account's key as a secret, then set `XDG_DATA_HOME` in the profile that should use its key to a new directory dedicated to that profile. OpenCode keeps saved logins and other data under this directory.

Save the profile and refresh its model list. Kandev warns only when runtime detection succeeds and a bounded probe confirms an active saved OpenCode login that can take priority over the profile key. The warning does not block saving or change either login.

## Permissions and unattended work

In a structured ACP session, the agent can present a permission request and its available responses. With **Auto-approve all permissions** disabled, a person chooses a response in the session. With it enabled, Kandev selects an offered `allow_once` response, or `allow_always` when allow-once is not offered, without waiting. If the agent supplies no allow response, the request stays pending for a person. Automatic approval never supplies a denial or cancellation. It shows the ordinary tool progress instead of an approval prompt, and permission history keeps the selected option and automatic source.

If an automatic decision fails before dispatch while the request is still answerable, Kandev exposes the request for a person. After a decision is dispatched, a failed or uncertain outcome shows non-actionable feedback instead of a second answer.

Claude ACP and the Antigravity CLI have a narrower approval rule for the host-injected `kandev` MCP server. Kandev selects an offered allow-once response, or allow-always when allow-once is not offered, even when **Auto-approve all permissions** is disabled.

For Antigravity, the typed `mcp_kandev_<tool>` name must match one tool in the live Kandev Core catalog. Kandev checks the CLI's global, workspace, and plugin MCP settings for another server that could produce the same name. A possible collision keeps the request in the normal permission flow. If the permission request omits its name, Kandev uses a tool notification only when its session and tool-call IDs match. This rule applies to Antigravity CLI sessions, not the standalone ACP server. See Google's [MCP configuration](https://antigravity.google/docs/mcp#global-and-workspace-server-configs) and [plugin naming](https://antigravity.google/docs/build-plugins) documentation.

This rule is not a saved approval decision and is recreated for each task or Quick Chat session. Kandev still enforces MCP authentication, task and session authorization, user-question barriers, and workflow gates. Shell commands, file operations, third-party tools, ambiguous requests, and native Antigravity questions keep the normal permission flow.

An external MCP client can also list live pending requests for an authorized task and submit one
exact option originally offered by the agent. The request-generation ID prevents an old approval
from targeting a replacement prompt that reused a provider pending ID. Kandev records who selected
which option before delivery and rejects concurrent or replayed answers. It does not expose hidden
environment values, headers, raw MCP arguments, or option metadata. See
[Resolve a live agent permission request](automation-and-mcp.md#resolve-a-live-agent-permission-request).

### Devin permissions and sandbox

New Devin profiles start in **Smart** mode with **Devin sandbox** set to
**Disabled**, which stores an explicit `DEVIN_SANDBOX=false` entry. Existing
profiles keep their saved values, including an inherited setting that has no
entry. Smart availability varies by account and rollout; when the current
capability snapshot does not advertise it, the editor shows Smart as unavailable
and asks for an advertised mode instead of substituting Code, Ask, or Plan.

The sandbox control has three values:

- **Use CLI settings**: no profile entry. Devin applies its own policy and the
  profile keeps its explicit mode.
- **Disabled**: explicit `DEVIN_SANDBOX=false`.
- **Enabled**: explicit `DEVIN_SANDBOX=true` and **Autonomous** mode. Kandev
  validates the pair and refuses a contradictory Smart or Bypass mode before the
  provider starts.

Install or update Devin with the official command
`curl -fsSL https://cli.devin.ai/install.sh | bash`. Sandbox execution needs the
provider's own prerequisites on the host; a missing prerequisite fails visibly
and Kandev does not retry without the sandbox. The ACP Start mode controls
structured sessions only. With terminal passthrough enabled, the native terminal
keeps Devin's own permission behavior. Kandev **Auto-approve all permissions**
remains independent and only answers approval requests the provider still sends.

Auto approval can authorize shell commands, file changes, network calls, or any other capability exposed by that agent. Agent-specific flags that suppress permission prompts can be broader still. Use either only with a constrained executor, repository, environment, and credential set.

Workspace automation selectors do not offer passthrough agent profiles. Local executor profiles are available for the repository-free target; Worktree requires a repository. Hidden automation sessions receive a fixed workspace-scoped coordinator MCP surface. Visible normal-task automations use the ordinary task profile and MCP surface. The trusted automation principal is resolved before hidden-run dispatch, and a hidden automation task and its sessions cannot be used as mutation, messaging, stopping, spawning, or blocker targets. Cross-task spawning uses the target task's normal profile. Native provider continuation and compaction remain authoritative for a healthy reusable session. When native continuation is unavailable, Kandev uses an explicit recovery action and bounded saved history. It does not restore private harness state or repeat an uncertain prompt. See [Automation and MCP](automation-and-mcp.md).

When native continuation is unavailable, Kandev parks unattended work and
shows a recovery action. A provider retry, status update, or dismissed notice
does not clear this block. An operator must choose the recovery action before
the original work can run again. A context continuation creates a new native
conversation from saved history. It does not restore private harness state.

## Structured ACP and terminal passthrough

ACP sessions can expose typed messages, tool updates, permission requests, models, modes, dynamic configuration, todos, usage, and resume metadata. Each capability depends on the agent's actual ACP implementation. ACP-only profile settings, including structured configuration, do not add those capabilities to a terminal-passthrough CLI.

Terminal custom profiles use passthrough and preserve the CLI's native PTY interface. This is useful when the native terminal has features that ACP does not expose, but Kandev cannot manufacture structured capabilities that are absent. Custom ACP profiles use structured ACP sessions. Profile-specific MCP injection also varies by CLI; verify the command preview and the MCP section before depending on it.

> **MCP credential exposure:** MCP headers and environment values are stored in profile configuration. Codex may place them in process arguments, and Cursor or Pi may leave them in project files after teardown. Use short-lived, narrowly scoped credentials and review persisted files.

### Choose and prepare local Cursor MCP servers

On a saved Cursor agent profile, enable importing local MCP servers and choose
whether to inherit enabled servers or use only your selected servers. Refresh
discovery to see available server names grouped by plugin and whether reusable
credentials exist. A credential badge means data is available, not that a
connection has been verified. Selecting no servers in selected-only mode imports
none. Saved selections remain visible if discovery is temporarily unavailable.

The task's workspace preparation shows discovery, selection, credential reuse,
server approval and connection verification. Kandev applies the source
repository and task workspace disables before approving imported connections.
A profile selection cannot override those disables or executor policy. Host
imports are limited to eligible local/worktree executions using the backend's
home directory.

The task setup panel labels the row **Discover Cursor MCP servers**. A
**Details** disclosure shows the reason when discovery fails. The Marketplace
lookup has a five-second time limit. A parent setup deadline can end the lookup
before that limit. Kandev skips Marketplace plugin imports for that attempt. If
setup completes, other configured MCP servers can still connect.

When verification requires provider consent, choose **Authenticate** on the
preparation step. Kandev opens Cursor's native login flow in the task terminal;
complete its browser consent and choose **Retry connection**. For Cursor ACP,
recovery reloads the same task conversation. Automatic reload of a running
Cursor terminal session is currently unavailable because Kandev does not own
its native chat ID; Kandev never resumes an arbitrary latest chat. Preparation commands do not create agent chat
turns, and automatic server approval does not bypass tool-call permissions.
The login-terminal action currently requires a POSIX host shell; native Windows
login recovery is unavailable.

If native approval or verification fails, expand the preparation details to
review the operation, failure stage, optional exit status and sanitized cause.
These details do not include raw command output or credential values. If retry
reports that the agent is using the session, wait for its current turn to finish
before trying again. An early busy check runs no native command. A prompt can
also start after retry begins, after approval or verification commands have run.
In that case Kandev keeps the existing preparation details and rejects the
session reload without stopping, reloading or replaying the active prompt.

### Share local Cursor MCP credentials

The **Share local Cursor MCP credentials** profile option is enabled by default for Cursor ACP and custom terminal profiles that use Cursor's MCP strategy. It applies only to local and worktree executions that use the same home directory as the Kandev backend. Remote and container executors, and profiles that set a different `HOME`, do not share the backend user's credentials.

On launch, Kandev combines valid `mcp-auth.json` files from other local Cursor projects into `~/.cursor/kandev-mcp-auth-unified.json`. For duplicate server names, an object containing an access or refresh token takes precedence over registration-only data. Within each group, the newest source file wins; equal timestamps use project path order. Kandev selects the entire object, preserving its matching client registration, without combining credentials from different sources.

Kandev links the current project's auth path to this private shared file. It preserves an existing regular `mcp-auth.json` file. While sharing is enabled, it replaces an existing symlink at that path when it points elsewhere. Disabling sharing does not restore the replaced target. On a disabled launch, Kandev removes only its own project auth link and leaves unrelated symlinks unchanged.

Imported plugin definitions retain Cursor's `plugin-<plugin-name>-<server-name>` identity so existing workspace credentials match. Credential sharing and server import are separate preferences. Importing servers authorizes Kandev to approve only the eligible imported connections through Cursor's native CLI before starting the agent. This does not grant permission to invoke their tools. Automatic imports honor disabled-server preferences from the task's primary source repository and its own workspace. Other workspaces can supply credentials, but their disabled settings are not inherited.

For marketplace plugins, Kandev reads Cursor's enabled-plugin inventory and uses only the exact cached revision it identifies. This currently supports the observed macOS keychain installation. If the inventory cannot be read, local plugin and global MCP definitions remain eligible. If the selected workspace disable state cannot be read safely, automatic imports are skipped. Explicit profile and user-owned project entries are preserved. Kandev does not sign you in automatically, refresh Cursor account tokens, install plugins, or automatically approve tools. Provider consent starts only when you choose Authenticate.

The shared auth file is keyed by MCP server name. Kandev does not compare server URLs or OAuth issuers between projects. A project with a matching server name can therefore use a copied credential even when its MCP configuration points to a different endpoint. Enable sharing only for trusted local project configurations. If a credential may have reached an unintended endpoint, revoke it through that provider.

To stop sharing, clear the option and launch that profile again. That launch removes only the Kandev-created link for its project. Running processes keep credentials they already loaded. Cursor may refresh credentials through the link, but Kandev does not copy refreshed credentials back to source projects. A later launch rebuilds the shared file from those source projects. Kandev preserves a native-refreshed credential while its original source remains unchanged. Changed or removed source credentials invalidate that preservation; Kandev does not treat an old shared snapshot as an independent source.

### Load Copilot plugins for a profile

On a saved Copilot profile, open **Plugins** and choose **Refresh plugins**.
Kandev uses the profile's selected managed interactive Copilot CLI with its
effective home, path, and resolved secret references. The list shows installed
plugins, their marketplace and version, and the CLI's native enabled status.
A disabled installed plugin can still be selected for this profile. This
selection asks Copilot to load the whole plugin for this profile; it does not
enable the plugin globally.

When you refresh, Kandev checks the selected interactive CLI's native help for
the `--plugin-dir` option, then reads and validates its plugin inventory and
installation metadata. These checks use the exact runtime and launch context
selected for the profile. Kandev does not use a version or platform list to
decide whether plugin preparation is available, and it does not fall back to
an unrelated global CLI or change a runtime pin. A successful check confirms
the interface and the selected plugin roots; Copilot's own policy remains the
authority for whether a plugin component loads. The `mount_permitted` field
reports only observed option support. It does not mean policy approval,
authentication, or guaranteed plugin execution.

Before a Copilot runtime change, the update preview shows plugin compatibility
as unchecked because it does not run help or inventory for each saved profile's
concrete launch context. It also reports how many saved profiles select plugins
when that count is available. The notice is advisory. It does not block the
update, change selections, or stop a running process. Successful ACP validation
does not by itself verify profile plugin loading.

If the selected runtime does not advertise `--plugin-dir`, or its inventory
cannot be read, the profile keeps its saved selections and shows that plugin
preparation cannot be completed for the current observation. Remove the
selection before starting a new process, or repair the runtime and refresh.
Native enabled status is unknown for a saved plugin that the current successful
inventory did not observe; Kandev does not report that unknown state as
disabled.

A selection asks Copilot to load the whole plugin through its native support. A plugin
can run MCP servers, skills, agents, commands, hooks, and other executable
components. Loading is additive, not an exclusive whitelist. Copilot can still
load other plugins its own configuration enables, so review a plugin's
publisher and contents before selecting it.

Selections are stored on the profile and apply when the next Copilot process
starts. Saving a profile does not reload or stop a running process; it keeps
the plugins it started with. Plugin loading is limited to local and worktree
executions. A nonempty selection cannot start on Docker, SSH, Kubernetes,
Sprites, or another isolated executor. Clear the selection and Save to continue
without plugin mounts, or use a local or worktree executor. Empty selections
keep their existing behavior on every executor.

Unsupported runtimes and execution contexts, missing plugins, and unresolved
plugin roots remain visible and removable. A new process does not start while
its selected plugins cannot be prepared; Kandev does not silently omit them.
If inventory refresh fails, saved choices remain and availability is marked
unchecked. The profile's normal **Save**, **Reset**, and external-change
recovery flow applies.

If startup cannot prepare the selected plugins, the task conversation keeps a
recovery card after reload. It shows the safe failure reason and the exact
selected runtime version when available. It does not show plugin identities,
host paths, or native command output. The saved selection stays in place; repair
the plugin state or review the profile selection, then use the existing
recovery controls to try again. The same recovery information is available on
desktop and phone.

Older Kandev backends may return the legacy `policy_unverified` reason for a
profile capability or model-option probe. This is older-backend recovery, not
the supported-runtime default. To restore model discovery without the
selection, uncheck the plugins, Save the profile, then refresh models or retry
model options. This does not enable plugin mounting or change Copilot's native
policy.

Copilot remains responsible for native MCP disables, managed prohibitions,
component availability, authentication, and tool consent. Kandev does not edit
native activation or configuration, copy credentials, start a login, install,
enable, disable, or update plugins, reconstruct plugin MCP definitions, add
permission-bypass flags, or retry a native rejection under another runtime,
home, transport, or identity. Use Copilot's own commands for plugin management.

The command preview is deferred because plugin roots are resolved at process
start. It shows the base command and selected plugin identities, marks that
preview incomplete for the selected plugin launch, and never exposes resolved
host directories or a runnable `--plugin-dir` command.

Native diagnostics are limited and do not certify enterprise policy. Eight
full native acceptance attempts exited nonzero. A corrected 1.0.104 diagnostic
observed real calls and successful results from a plugin, a sibling plugin,
native-config MCP, and an ACP-injected MCP. In the disable observation, the
target received no traffic while an allowed sibling succeeded, but no
authoritative denial was captured. Copilot 1.0.88 reached the endpoints, but
its paired disable case was not reached. Managed policy was not tested. Copilot
1.0.105 passed isolated inventory, installation-metadata, manifest, and repeated
mount checks, but it was not part of the authenticated native diagnostics.
These observations are not evidence of enterprise-policy enforcement or
certification.

<details>
<summary>Configure workspace MCP servers</summary>

## Add MCP servers to a workspace

Open **Settings > Workspaces > _workspace_ > MCP servers**. The **Configured** view stores reusable MCP definitions for that workspace. The existing **External MCP** page is different: it exposes Kandev's own MCP endpoint to outside clients.

The **Built-in** section manages Kandev's native tool packages separately from these definitions. See [Choose built-in MCP packages](builtin-mcp-packages.md) for task opt-in, workspace limits, defaults, and safe application timing.

Choose **Add MCP server** for one of these setup modes:

- **Remote endpoint** connects to an HTTP or SSE endpoint when an agent uses the definition.
- **Managed npm package** pins an exact package name and version. Kandev materializes it in a task executor's managed cache when an agent first uses it.
- **Existing executable** runs a command that must already exist in the task executor. Kandev does not install it.

Add non-secret settings and bind required values to workspace secrets. A header or environment value can embed a bound secret value as `${INPUT_NAME}` (for example `Authorization: Bearer ${ACCESS_TOKEN}`); use a binding input name that differs from the header or environment variable name referencing it. Referenced bindings are interpolated inline and are not injected as extra headers or environment variables. Unreferenced bindings remain delivered directly under their input name. Saving a definition validates and stores it, but does not download, connect to, or start the server. MCP headers and environment values can reach the agent process, so use short-lived, narrowly scoped credentials.

The **Marketplace** view combines Kandev-curated templates with cached public Registry discovery. Registry metadata is publisher supplied and is not a Kandev security review. Review the publisher, transport, endpoint or exact package version, requested settings, and secret bindings before selecting **Add MCP server**. A marketplace action stores the reviewed workspace definition only; it does not install or start the server.

If public Registry discovery is unavailable, Kandev shows the most recent successful cache and marks it stale or degraded. Deprecated or deleted entries cannot be added from the marketplace. Existing configured servers remain available until you edit or disable them.

After registration, **Done** leaves the definition saved without selecting it.
Choose **Use in** from the saved confirmation or a catalog card to find a
repository, an enabled profile, or an existing task session in this workspace.
Review the scope before opening its MCP settings. Opening settings highlights
an available definition once; it never checks its box or saves a selection.
Global profiles still require this explicit workspace context. If discovery or
navigation fails, the saved definition remains in **Configured** for another
attempt. A session destination waits for you to open the plug menu and
**Customize**. Repository and profile changes use **Save changes**; explicit
session selections save automatically and retain normal provider timing.

## Find where a server is selected

In **Configured**, choose **Used in** on a saved server. The list names the
profiles, repositories, tasks, and sessions you can access that directly select
that definition. Open an owner to reach its existing settings or conversation.
Opening a link does not change any selection. A session link opens that exact
conversation; use its composer plug to customize MCP servers. A workspace-owned
profile opens its MCP selection card in that workspace, even when it is absent
from the global agent-profile list. These choices use the shared **Save changes**
control. Other profile configuration stays in its existing settings surface.

Use **Load more** for further results. If refreshing fails, retry before opening
an owner from the old list. No visible selections does not mean no other owner
uses the server: access permissions can limit the list. Inherited use and
connection evidence remain in the session.

## Select workspace MCP servers for agents

After a definition is configured, select it where it should apply:

- In an agent profile, choose the workspace context first when the profile is global. The selection applies only to that profile in that workspace.
- In repository settings, open the collapsed **MCP servers** section.
- In **New Task**, open **Advanced**, then use the compact **MCP servers**
  count selector to choose task-level additions. The info icon explains inherited
  servers. Desktop opens a popover; touch screens open a drawer.
- When starting another agent session, choose session-level additions.
- In an existing task session, click the **MCP plug** in the composer and select
  **Customize**. Desktop opens a dialog; phones open one sheet. **Connections**
  keeps server status and tool inspection available. Inherited entries show
  their profile, repository, task, or session name when available. Choose
  additions under **Additional servers**. Inherited entries retain all contributing
  origins. Choose **Exclude for this session** to leave out one inherited server,
  or **Restore inheritance** to use its current inherited selections again.
  Exclusion help appears only when there are inherited servers or saved
  exclusions. Check **Connections** for evidence of delivery or loaded tools.

Selections combine every repository attached to the task, its profile, task,
and session additions. An existing session can exclude a definition from this
combined set without changing repository, profile, task, or sibling-session
choices. Changing a definition or selection does not alter an active turn.

Exclusions survive closing the editor, reload, and restart of the same session.
They last until restored or the session or definition is deleted. A new session
starts without exclusions. **Saved exclusions** keeps a restore action when a
server is no longer inherited. Restore does not add that server or enable a
workspace-disabled definition. Disabling a server in workspace settings affects
other sessions' future setups; session exclusion affects only this session.
Required Kandev tools remain managed separately. Independently configured
provider servers are outside this catalog control.

The plug shows a clock while saved changes wait for idle, a next-start marker
when reconnection is unsupported, and a failure marker when application fails.
The dialog explains each state and offers retry when needed. **Setup up to date**
means the saved configuration was applied, not that every connection works.
Waiting changes use an amber clock, next-start changes use a blue marker, and
application failures use a red alert. Each state includes an explanation of
what remains in use and when the saved changes apply. Background refresh
keeps loaded choices visible while you search or edit.

In **Customize**, **Changes waiting to apply** lists each server that will be
added, removed, or updated. The same action appears beside its server choice.
Unchecking a server queues its removal; it stays in the last accepted setup
until the change applies. The pending list stays visible independently of
search and can still name a removed catalog entry.

Older sessions may not have a recorded setup to compare. Their saved choices
remain intact, but Customize explains why it cannot list individual changes.
If the saved and accepted setups match while confirmation is pending, the UI
says so. Once application is confirmed, the pending list clears. These are
setup changes; **Connections** still owns connection status.

For an existing task session, MCP changes save immediately. A compatible ACP
provider applies them by reconnecting the same session after the current turn
is idle. Providers without safe reconnection apply saved changes when the agent
starts again. The state notice tells you which timing applies. If reconnect
fails, the last accepted setup remains available for comparison and the UI
offers retry. A failed operation can leave provider state uncertain.

If another editor changes the saved choices, Kandev rejects your stale save.
Choose **Reload choices**, review your retained addition draft against the latest
saved choices, then repeat the intended action. Exclude and restore show saved
state only after a successful response. A save whose response is lost also
requires a reload before another attempt.

Repository and profile editors use **Save changes**. Session Customize saves
after an explicit selection change.

Application retry uses the saved session setup and keeps your checkbox draft.
After a rejected save, choose **Reload choices** before retrying application.
The pending-change list continues to describe the saved choices while a rejected
checkbox draft remains visible.

In the existing task editor, a failed MCP save also exposes **Reload choices**.
Reload keeps your task fields and MCP draft. Submit the task again only after
you review those choices.

For a saved global profile, **Workspace** selects the catalog context without
changing your active workspace. If settings have unsaved changes, switching
workspaces offers Save and leave, Discard and leave, or continued editing.
A failed save keeps the current workspace and draft. Repository and profile
choices still use the shared **Save changes** action. If a Used in list cannot
refresh, its retained rows stay unavailable until Retry succeeds. A failed
Load more request keeps earlier accepted links available. Opening a session
link after a temporary read failure offers Retry for that same conversation. Profile MCP choices appear
as one searchable checkbox list below the workspace selector on desktop and
phone. To edit catalog definitions, open **Settings > Workspaces > _workspace_ >
MCP servers**.

Existing legacy profile MCP JSON is imported into workspace definitions when possible. During migration, the legacy profile configuration remains the fallback for a profile-workspace pair that has not imported successfully. New persistent profile selections use the workspace catalog. If import is not
confirmed, callers with global configuration permission can open **Global profile
legacy configuration**. Those settings apply to the global profile and save
separately from workspace selections.

</details>

## Delete profiles and custom agents

Deleting a profile is irreversible. Kandev checks references before deletion:

- active sessions and watcher references are soft conflicts; force bypasses the active-session check and soft-deletes the profile, while disabling affected watchers is best effort rather than guaranteed cleanup;
- enabled automations bound to the profile are disabled **before** it is deleted, and a failure to disable them aborts the deletion. Unlike watchers, an automation has no preflight that would notice a profile had vanished, so it would otherwise keep firing at a profile that no longer exists;
- Kandev attempts to clean every ephemeral task with a session using the profile, including matching Quick Chat and Configuration Chat. A cleanup failure is logged and does not prevent profile deletion, so audit leftover resources afterward.

When tasks still use a profile, the conflict dialog lists them with their
session activity. **Also archive these tasks** is off by default. Selecting it
deletes each task's Git worktree and local changes, and stops its sessions;
subtasks stay active. Kandev deletes the profile only after all listed tasks
are archived. If any archive fails, the profile stays, the failed tasks are
shown, and you can retry or continue without archiving.

You can also disable a profile that live dynamic profiles or utility agents use.
The confirmation lists both kinds of references. A dynamic profile skips a
disabled candidate. If that profile has no other eligible candidate, routing
stops and needs action. New utility calls stop until you re-enable the profile
or repair the binding. Soft-deleted dynamic profiles do not block their former
candidates. When you delete a candidate, Kandev tries to remove its routes from
soft-deleted dynamic profiles; a cleanup failure can leave inert routes there.

Only custom TUI agents can be deleted from the agent list. Built-in definitions remain registered even when their CLI is not installed.

## Troubleshooting

- **Agent unavailable after install:** confirm the executable as Kandev's service user, select **Rescan** from the page actions menu, and compare the service `PATH` with your shell.
- **Login required:** for Claude Code or Codex on the Kandev host, select **Sign in** on the agent row and select the **Check sign-in** button on the row if Kandev cannot verify the result. For other agents, use the offered login terminal or authenticate as the operating-system user that runs the selected executor. A host login does not authenticate a remote executor.
- **Model, mode, or command probe fails:** authenticate first, refresh discovery, and choose a value advertised by the installed version.
- **Launch fails after editing flags:** inspect the command preview, remove stale arguments, and correct unmatched quotes or trailing escapes. If a queued automatic launch has an invalid built agent or continue command, Kandev drops that launch instead of retrying it. Correct the profile before starting the task again. Temporary provider or environment failures are not command-validation failures.
- **Managed npm runtime cannot start:** Retry covers strict `ETARGET` for the exact package or a verified exact dependency, recognized temporary npm errors, an ordinary pre-initialization exit with complete generation-matched evidence of empty stderr, and independently verified missing npm execution manifests. Other permanent or unclassified errors and incomplete evidence do not retry. Kandev confirms cleanup and keeps the selected package and npm trees. A successful repair is reused by later compatible cold launches on the same execution-host storage; a changed user, version, platform, npm configuration, or installer environment falls back to a normal start. If startup still fails, review the card's technical details and verify the service user's npm configuration and registry. Use **Settings > Agents** to prepare another trusted stable version when needed. Do not start with `npm cache clean --force`.
- **Environment value is absent:** confirm the secret still exists, the key is not reserved, and an executor/runtime variable is not already taking precedence.
- **MCP selection cannot save:** the previous saved selection remains in
  effect. A forbidden response explains that the current connection cannot save
  selections. Kandev's built-in port and editor forwarding consume their own
  control authentication before reaching the application. A separate proxy that
  sends bearer authorization to the application can still cause protected
  settings writes to be rejected; use a browser connection that preserves the
  application's authentication. A stale browser page instead shows **Reload
  required**; reload before retrying.
- **MCP server is absent:** confirm agent MCP support, valid JSON, transport mode, executor policy, and the session warning logs.
- **MCP tools are missing from one agent session:** open **MCP servers** in that
  session's chat toolbar. Select `kandev`, then find the tool in the scrollable
  list. Select the tool to inspect its description, token estimate, and
  arguments. Use **Back to tools**, then **Back to servers** on touch devices.
  **Connected** means the built-in server completed MCP initialize. **Active**
  means it served `tools/list`. **Not available** explains why a server was
  omitted, such as an unsupported HTTP transport. The desktop hover and phone
  drawer separate **Saved changes** from **Current agent** evidence.
  Red identifies an explicit sanitized error. **Delivered, connection
  unverified** uses neutral styling: configuration reached the agent, but
  connection has not been observed. A configured server without delivery
  evidence remains **Unknown**, even beside an active server. These
  neutral states can appear alongside saved changes waiting to apply. For a
  profile server that connects directly to the agent, Kandev cannot inspect its tools. Inspect the affected session
  because each report belongs to one session and execution.
- **Automation cannot select a profile:** passthrough agent profiles and Local executor profiles are intentionally omitted from the automation selectors.

Related: [Executors](executors.md), [Automation and MCP](automation-and-mcp.md), and the contributor guide [Adding a new agent CLI](add-agent-cli.md).

### Provider error signatures

Kandev recognizes provider diagnostic envelopes for exhausted usage, missing
models or endpoints, host capacity, connection failures and upstream timeouts.
OpenCode Free and Go usage-limit notices use the selected candidate's quota
policy. Kandev can also apply that policy when an ACP agent finishes a prompt
with only a recognized quota notice. A valid reset date or duration supplies a
reset time. Quoted errors in an agent's explanation stay ordinary output.

Request compatibility failures keep their normal recovery behavior. Only a
complete provider diagnostic received before any answer or tool effect can
enter the existing repeated-failure policy; an incomplete diagnostic or a turn
that already produced work cannot authorize automatic replay.
