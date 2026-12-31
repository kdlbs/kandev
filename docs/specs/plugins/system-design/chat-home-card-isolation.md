---
status: draft
system: plugins
requirements:
  - REQ-PLUGINS-CARDISO-001
  - REQ-PLUGINS-CARDISO-002
  - REQ-PLUGINS-CARDISO-003
  - REQ-PLUGINS-CARDISO-004
---

# Card chats run isolated

Decision: [card chats run isolated](../../../decisions/2026-12-31-card-chats-run-isolated.md). Requirements: [card isolation](../requirements/chat-home-card-isolation.md). Executors, images, source rules and startup come from [Quick Chat setup](../../tasks/system-design/quick-chat-setup-environment.md). No new sandbox and nothing new in the Kandev binary beyond code.

## What the code does today

Paths are relative to `apps/backend/internal`, read at `1bd1102bd97c`.

### Which executors separate the agent

| Executor | Apart from Kandev's files, database, tokens and processes | Evidence |
| --- | --- | --- |
| Local | No. Host process, same user | `agent/runtime/lifecycle/executor_standalone.go` |
| Worktree | No. Only the checkout differs; it uses the same host runtime | `env_preparer_worktree.go:677` also names the source `.git` |
| Docker, local daemon | Files and processes: yes. Network: not by itself, see below | `container.go:745-771`, `:893-975` |
| Remote Docker | As Docker, on the daemon's machine | same builder |
| Kubernetes, sprites | Separate filesystem and processes; network depends on the deployment. Not proven here | `executor_kubernetes.go`, `executor_sprites_operations.go` |
| SSH | Unknown. A full account on a host that may be this one, and loopback API URLs are forwarded back | `executor_ssh_runtime_api.go:35-97` |
| Plugin remote | Unknown. The provider decides | `executor_plugin.go` |

### Network from a Docker container

- Every agent container gets `host.docker.internal:host-gateway` (`container.go:757-761`). The default network is the daemon's bridge. Network modes such as `host` are refused (`container_networks.go:125-159`). agentctl ports are published on `127.0.0.1` only (`container.go:979-1002`).
- The default bind is `127.0.0.1` (`common/config/config.go:253`). Services and official containers bind `0.0.0.0`.
- Trial on Linux, Docker Engine 26.1.5, a `--rm` container with the same alias against two stub listeners: the loopback-only listener refused the connection; the all-interfaces listener answered and saw peer `172.17.0.2`.
- Docker Desktop, the usual Mac and Windows setup, is widely reported to forward `host.docker.internal` to the host's loopback. Docker's documentation does not say so plainly and it was **not tested here**. The design therefore checks instead of assuming.
- A request that does arrive with sign-in off gets the synthetic administrator (`auth/httpmw/middleware.go:47-52`). No `Origin` header means no origin check (`backendapp/middleware.go:45-90`). `POST /api/plugins/chat-card/v1/allow` then succeeds (`plugins/card_handlers.go`). With sign-in on, the same request gets 401.
- With sign-in off and a non-loopback bind, cards are already refused (`card_handlers.go:65`), but the rest of the API is open, so this design relies on the check, not the bind.

### Ways around the container that are not the network

1. **Kandev MCP.** The container holds no Kandev token. Tool calls travel over the agentctl stream the backend opened, and the backend takes task and session from that stream, never from the payload (`agent/runtime/lifecycle/mcp_identity.go`). They run as the task's owner. An ordinary chat's tool list includes `create_task_kandev` with any `executor_profile_id`, `message_task_kandev`, `spawn_session_kandev`, `add_workspace_sources_kandev` and canvas publishing (`mcp/profile/builtin_catalog.go`). Nothing read in `mcp/handlers/handlers.go` refuses a host profile from an isolated caller, so a new task could run on the host.
2. **Canvases** are served on Kandev's own origin with `sandbox allow-scripts allow-forms allow-same-origin` and `connect-src 'self'` (`plugins/webapp/policy.go`, decision 2026-09-19). A canvas script can read card state and call Allow with the person's sign-in.
3. **Previews.** `/port-proxy/:sessionId/:port` and `/vscode/:sessionId` serve the container's pages on Kandev's origin (`gateway/websocket/setup.go:108-118`). A tunnel serves them on another loopback port, which the origin policy accepts (`common/httpmw/origin.go`, `AllowedOrigin`) and which receives the same cookies. The preview frames use `allow-same-origin` (`browser-panel.tsx:46`, `html-preview-content.tsx:261`). A link in chat is enough.

So a container alone does not close the hole. All four paths are closed below.

### Mounts and credentials

A Docker chat clones inside the container. Mounts are the agent session directory and journal that Kandev owns (writable), the agentctl helper (read-only) and, for a local-only repository, its clone source (read-only) (`docker_launch.go:195`, `container.go:893-975`). The Docker socket is not mounted. The container receives the agent's login (copied files or environment secrets), Git provider tokens or a broker lease, and agentctl's own bootstrap secret, which only lets Kandev call agentctl (`container.go:1060-1160`). No Kandev API credential.

### How card tools are offered today

`orchestrator/executor/executor_execute.go:306` adds `CapabilityPluginAuthoring` when `plugins.AuthorAccess.Authorize` accepts the session: any ordinary, non-configuration quick chat of an eligible administrator, not terminal passthrough, on **any** executor. `sysprompt.homeCardGuidanceSection` follows the capability. A chat with no explicit or remembered environment and no repository runs Local; a repository defaults to Worktree; an explicit or last-used choice is honored.

## When isolation applies

Options considered:

| Option | Result |
| --- | --- |
| Isolate every chat that is offered card tools | Every administrator's Home chat would move to Docker and lose host tools and folders, for a feature most chats do not use |
| Offer card tools in any isolated chat | Docker chats people use for other work would have to lose tools to stay safe, or stay unsafe |
| **Offer card tools only in card chats (chosen)** | One visible choice, made before the first message. Ordinary chats do not change |

A person who asks an ordinary chat for a card is told to start a card chat and sends the request there.

## Marker, setting and admission

- **Marker.** `home_card_chat: true` in task metadata, written only by quick-chat creation from the `homeCard` request field and never changed. A creation retry reads the stored marker.
- **Setting.** `home_card_isolation` in the user's settings: absent or `isolated`, or `host`. Written through the user settings route. It is not in `settingscatalog` and no MCP action reads or writes it.
- **Admission.** `AuthorAccess.Authorize`, which both lists and runs card tools, keeps its current rules and adds, when the author's setting is not `host`: the task is a card chat, the session's recorded executor type is `local_docker` or `remote_docker`, and either sign-in is on or the current execution holds a passed reach check for the current listen address. Refusals use two new reasons: "start a Home card chat" and "this chat is not isolated".
- **Creation.** `httpStartQuickChatRequest` gains `homeCard`. With it and no opt-out, the resolved executor must be a Docker one, else `quick_chat_creation_rejected` with reason `card_chat_needs_isolation`. An omitted pair resolves to the only Docker profile. `homeCard` excludes configuration mode, folder sources and passthrough profiles. It skips the last-used write. The opt-out ignores the field.

## Reach check

Needed only for a card chat with sign-in off.

1. After the container is healthy and before the first agent start, including every container restart or replacement, the backend asks agentctl to open a TCP connection to Kandev's port on `host.docker.internal` and on the container's default gateway. New agentctl route `POST /api/v1/reach` takes hosts and a port and returns whether any connected. It reads and writes nothing else.
2. Any connection, a timeout other than a refused or unreachable result, or a missing route fails the launch with a typed error, `card_chat_backend_reachable` or `card_chat_check_failed`.
3. The pass is stored as backend-owned execution metadata with the listen address. It is not read from the container later. No record means no card tools.

The check runs before the agent exists. A repository setup script has already run at that point; it is configuration the person trusts, as in Worktree chats. The check does not see a proxy the person runs in front of Kandev.

## Restricting a card chat

A card chat without the opt-out, whether or not admission passes:

- **Actions.** A card-chat allow list, enforced in `guardedMCPDispatcher` next to `authorizeProjectAction`, from the server-derived principal: the home card actions, `ActionMCPAskUserQuestion` and the chat title action. Everything else is refused, including raw stream messages for unlisted tools. The launch profile carries the same restriction so the agent sees only those tools. Plugin tools and configured MCP servers are not attached.
- **Previews.** The port proxy, tunnel start, port list, editor proxy and HTML preview refuse sessions of a card chat with 403 and a stable code, after the existing access check. One helper answers the question for all of them.
- **Sessions.** An added agent session in a card chat gets the same rules.

## Environment in the composer

A labelled **Home card** switch sits in its own row inside the composer, above the toolbar, shown when the person can author cards and has no opt-out. It is not a toolbar icon: the toolbar already holds the plus, Attach, Environment, Configuration, agent and Send, and another 44px control does not fit a phone. Configuration and Home card exclude each other. On:

- the environment chooser lists Docker profiles only and picks the remembered Docker profile or the only one, using the existing ambiguous and missing guidance otherwise;
- folder sources are unavailable;
- a line under the switch says where the agent runs and what Allow means;
- a blocked state shows its reason as a status region, disables Send and offers **Set up Docker** (executor settings) and **Build on this computer**.

**Build on this computer** opens a confirmation that states the risk, then saves the setting. Settings shows one switch, "Run card chats in Docker", with the same confirmation when turned off.

| State | Person sees |
| --- | --- |
| No Docker profile | "Home card chats run in Docker. Set up a Docker environment first." |
| Docker not running | Existing unavailable reason, with the two actions |
| Agent not signed in for Docker | Existing agent compatibility reason; choose another agent or set up its login |
| Image not built, or start fails | Existing preparation error on the opening message, with Retry and Edit. Kandev does not pull or build the image at launch |
| Container can reach Kandev, sign-in off | "This container can reach Kandev while sign-in is off, so the agent could allow its own card. Turn on sign-in, or build cards on this computer." |
| Preview in a card chat | "Previews are off in Home card chats." |

## Start-up and repositories

A card chat needs no repository. The default Docker prepare script must skip clone and checkout when there is none. Repositories follow the existing Docker rules. Start takes as long as any Docker chat: the image is built once from the executor settings, an agent missing from it is installed at first start, and the existing preparation steps show progress.

## Upgrade

No migration. Cards, approvals and drafts are stored per person and are untouched. Older chats have no marker, so their card calls are refused at once, with the guidance to start a card chat. A running agent may still list the old tools until it restarts.

## Wording

Setup line: "The agent runs in Docker, apart from Kandev. A card you allow is still code that runs in your browser with your access." The opt-out confirmation: "The agent will run on this computer. It could allow its own card, read Kandev's data and act as you."

## What stays open

Other agents are not restricted. A host task agent can still call Allow, and a canvas or preview from any other task is trusted same-origin code. A card chat's messages are rendered by Kandev; markdown and attachment rendering were not audited for script execution. Containers on a shared Docker network can address each other; agentctl's own authentication is relied on there.

## Verification

Go tests for admission, creation refusals, the reach check, the action allow list by raw stream message and the preview refusals. Component tests for the toggle and states. Browser journeys on desktop and phone with a fake Docker-capable fixture, and one real Docker run that sends an Allow request from inside a card chat container and sees it fail.
