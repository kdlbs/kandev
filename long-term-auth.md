# Long-Term Agent Authentication & Remote Credential Architecture

> **Status:** Architectural Vision & Coordinator Reference (backed by formal ADRs, specs, and atomic plan package in Section 9)  
> **Scope:** Cross-agent, cross-executor authentication, credential delivery, and durable-state separation across remote Kandev executors (`k8s`, `local_docker`, `remote_docker`, `sprites`, `ssh`, and remote executor plugins).  
> **Triggering issue:** [Issue #5590](https://github.com/kdlbs/kandev/issues/5590) (Codex native conversation state lost on Kubernetes Pod replacement because session `HOME` lives on memory-backed tmpfs to keep credentials off persistent PVCs).  
> **Implementation scope in this workspace** is limited to the [Phase 1A work order](docs/plans/long-term-remote-auth/task-01-k8s-split-pvc-and-codex-durable-state.md). The full roadmap below provides architectural context. Section 9 lists the formal requirements, designs, ADRs, and local plan.

---

## 1. Problem Statement

Four structural gaps exist across Kandev's remote executors and agent integrations:

1. **Credentials and native conversation state are colocated by upstream CLIs.**
   Codex (`$CODEX_HOME`), Claude Code (`$CLAUDE_CONFIG_DIR`), OpenCode (`$XDG_DATA_HOME/opencode`), Copilot (`~/.copilot`), Cursor (`~/.cursor`), OMP (`~/.omp`), Pi (`~/.pi/agent`), and Antigravity (`~/.gemini/antigravity-acp`) store authentication artifacts alongside conversation transcripts and SQLite indexes. Keeping session `HOME` on memory-backed tmpfs (Kubernetes `kandev-auth`) avoids persisting secrets to PVCs, but destroys native conversation state on Pod replacement. Moving `HOME` onto PVCs preserves conversations, but persists long-lived credentials onto disk and PVC snapshots.
2. **Remote executors diverge in where secrets and state land.**
   Docker persists seeded credentials on the host filesystem, Sprites and SSH write into the remote user's shared `$HOME`, and Kubernetes uses per-session tmpfs `HOME` while placing `agentctl` journals under `/workspace/.kandev`.
3. **Copying OAuth credentials across sandboxes breaks under token rotation.**
   Single-use / rotating OAuth refresh tokens fail when the host and multiple concurrent remote sandboxes independently refresh copies of the same token (`docs/specs/executors/system-design/opencode-v2-credentials.md`).
4. **Bring-your-own remote credentials and organization-managed credentials lack a unified contract.**
   Kandev must support:
   - **Bring-your-own remote auth:** an SSH VM (or pre-authenticated image/Sprite) whose existing logins must be reused without Kandev clobbering files or injecting shadowing env vars.
   - **User personal auth:** a developer running remote environments using their own subscription or API key.
   - **Organization-managed auth:** centralized API keys, enterprise LLM gateways, or sanctioned enterprise token-minting systems where each remote environment receives a session-scoped, revocable credential rather than a raw master secret.

---

## 2. Current State Inventory & Existing Contracts

Before introducing new primitives, every existing credential path must be accounted for so new contracts extend or migrate existing code cleanly rather than creating parallel mechanisms.

### 2.1 Existing Code & Specifications

| Existing Component / Spec | Current Responsibility | Long-Term Disposition |
| --- | --- | --- |
| `agents.Agent.RemoteAuth()` (`internal/agent/agents/`) | Per-agent declaration of remote `files` and `env` methods (with optional `SetupScript`, `FileConflictPolicy`, `ProvisionAtLaunch`) across ~30 agents. | **Extend** with an optional state-separation declaration (`AgentStateSpec`) and proxy/minting adapter metadata; keep `RemoteAuth()` intact for all agents without an opt-in declaration. |
| `agents.PortableConfigAgent` (`internal/agent/agents/`) | Declares non-auth config bundles (`codex.config`, `claude.settings`, `opencode.config`, `pi.config`). | **Keep**, with explicit data-classification warning that user config files (e.g., Pi `models.json`, Claude `settings.json`) can carry inline tokens. |
| `internal/agent/remoteauth` (`catalog.go`, `admission.go`) + `docs/specs/agents/system-design/remote-auth-admission.md` | Builds host-aware auth catalog (`agent:<id>:files:<n>`, `agent:<id>:env:<VAR>`) and validates workflow/profile readiness against `secrets.NewUserVisibleStore`. | **Extend** admission to respect `executor` (inherit) mode (where remote credentials satisfy admission without controller-side secret proof) and broker-backed `managed` bindings. |
| `internal/agent/credentials` (`manager.go`, `env_provider.go`, `file_provider.go`, `augment_provider.go`) | Legacy/host credential provider chain (`CredentialProvider`, cached `GetCredential`). | **Keep scoped to host/container fallback**; do not add new remote-broker state here. Authoritative secret storage remains `internal/secrets` with actor-scoped access. |
| `remote_credentials` & `remote_auth_secrets` on `ExecutorProfile` + `docs/specs/executors/system-design/resume-remote-auth.md` | Selects file methods and global secret IDs per executor profile; reloaded on Kubernetes resume. | **Preserve & migrate** as `managed` bindings; add explicit auth mode (`managed` vs `executor`) with non-breaking migration rules (Section 3.1). |
| `internal/common/acpprovider` + `docs/specs/agents/system-design/openai-compatible-providers.md` | Delivers `ProviderGatewayAuth` via ACP `authenticate(gateway)` for `codex-acp`. | **Reuse directly** as the Codex transport hook for Mechanism A (`agentctl` loopback proxy). |
| `docs/specs/executors/system-design/opencode-v2-credentials.md` | Launch-time `auth export/import --standalone` with `empty` / `present` / `pending` destination ownership. | **Preserve** as the reference implementation of Mechanism C (guarded launch provisioning) and destination-ownership checks. |
| `docs/specs/agents/system-design/pi-remote-auth.md` | `current` spec for Pi (`.pi/agent/auth.json` merge + env keys + `pi.config` bundle). | **Preserve** under the default agent policy until/unless Pi opts into durable state or broker proxying. |
| `internal/githubauth` + `docs/specs/integrations/system-design/github-authentication-02.md` | `managed` vs `executor` Git credential policy, broker lease redemption, `agentctl` helper, generation fencing. | **Model precedent** for vocabulary (`managed` / `executor`), generation-based revocation, and clean env stripping. |
| `docs/specs/executors/system-design/proxy-control-credential-containment.md` & `agentctl-authentication-modes.md` | `agentctl` auth modes and stripping control-plane `Authorization` before proxying. | **Reuse** header-stripping and authenticated-control-channel invariants for `agentctl`'s LLM proxy. |
| `docs/specs/agents/system-design/session-authentication-recovery.md` & `cursor-mcp-oauth-bridge.md` | Auth failure recovery UX and MCP OAuth bridging. | **Align** broker `401` / expired-binding errors with existing `auth_required` recovery; classify MCP OAuth files explicitly (Section 6.2). |

### 2.2 Where Secrets and Native State Land Today (Executor x Storage)

| Executor | Where Uploaded Auth Files Land Today | Where Env Secrets Land Today | Where Native Agent State Lands Today | Survives Compute Replacement? |
| --- | --- | --- | --- | --- |
| **Kubernetes (`managed_pvc`)** | `/run/kandev/sessions/<hash>/home/...` (RAM `emptyDir`) | `/run/kandev/.../auth.env` (RAM) + `agentctl` process env | `/run/kandev/sessions/<hash>/home/...` (RAM `emptyDir`) | **No** (wiped on Pod replacement; only `/workspace` PVC & `/workspace/.kandev/agentctl-journals` survive) |
| **Kubernetes (`existing_claim`)** | `/run/kandev/sessions/<hash>/home/...` (RAM `emptyDir`) | `/run/kandev/.../auth.env` (RAM) + `agentctl` process env | `/run/kandev/sessions/<hash>/home/...` (RAM `emptyDir`) | **No** |
| **Local Docker** | Host disk `~/.kandev/agent-sessions/<instance_id>/...` (bind-mounted at `SessionDirTarget`) | Container env / `agentctl` process env | Same host dir (`~/.kandev/agent-sessions/<instance_id>/...`), deleted on destructive stop | **Yes** (host-persisted; **creds currently persist on host disk** until destructive cleanup) |
| **Remote Docker** | Seeded into container `SessionDirTarget` (`remote_docker_inputs.go`) | Container env / `agentctl` process env | Container volume / filesystem | Depends on container retention |
| **Sprites.io** | Remote `$HOME/...` (Sprite persistent rootfs) | Process env via `agentctl` | Remote `$HOME/...` (shared across sessions on Sprite) | Yes (until Sprite destroyed; **creds persist on Sprite disk**) |
| **SSH** | Remote `$HOME/...` via SFTP (`executor_ssh_credentials.go`) | Stdin-piped env into `agentctl` (allowlisted keys) | Remote `$HOME/...` (shared across sessions on host) | Yes (**creds persist on remote disk**; can overwrite remote user files) |

---

## 3. Core Architecture

The architecture separates **three orthogonal contracts**:

1. **Credential Mode & Binding Scope** (who supplies auth and who owns the secret)
2. **Delivery Mechanism** (how the remote agent authenticates)
3. **Four-Plane Remote Storage** (where workspace, caches, durable state, and ephemeral auth live)

### 3.1 Credential Mode & Binding Scope (Aligned with GitHub Auth)

Rather than mixing inheritance and secret ownership into one enum, use the two axes already established by `github-authentication-02.md` and `docs/specs/multi-tenancy/spec.md`:

#### Axis 1 — Auth Mode (`managed` | `executor`)
- **`managed`**: Kandev resolves and supplies agent authentication on every launch and resume (via Mechanism A, B, or C). Conflicting ambient provider credentials in the remote child environment are cleared before applying the resolved auth block.
- **`executor`**: The remote environment owns its own authentication (e.g., an SSH VM with existing logins, a pre-authenticated Sprite, or a custom Docker/Kubernetes image with cluster-injected workload identity). Kandev does **not** upload auth files, does **not** run auth `SetupScript`s, does **not** relocate remote `$HOME` away from existing logins, and does **not** inject shadowing provider env vars.

#### Axis 2 — Secret / Credential Binding Scope (applies when Mode = `managed`)
Aligned with `internal/secrets/models.go` (which currently defines `ScopeGlobal` and `ScopeWorkspace`; `docs/specs/multi-tenancy/spec.md` remains `status: draft`):
- **`global` (`ScopeGlobal`):** Personal secret owned by the launching user and visible to that user across workspaces (`secrets.NewUserVisibleStore` enforces caller visibility; never shared across users).
- **`workspace` (`ScopeWorkspace`):** Shared secret or gateway binding owned by a workspace.
  - **Current visibility caveat:** Today, any caller authorized for a workspace can reveal workspace secrets (`Service.RevealForWorkspace`), and under Mechanism B/C secret bytes enter the sandbox environment/filesystem anyway. Enforcing *"admins bind, members use without raw secret exposure"* requires **both** Mechanism A (backend broker) **and** new admin-only secret-use handles (new work scoped to Phases 2–3, not existing `secrets.NewUserVisibleStore`).
- **`org` (deferred):** Organization-wide secret scope is deferred until multi-tenancy (`docs/specs/multi-tenancy/spec.md`) ships.

#### Storage, Precedence, Defaults, Authorization, and Migration
- **Where stored:**
  - `auth_mode` (`managed` | `executor`) lives on the **executor profile** only (no speculative per-agent-profile or per-agent-entry override in the initial contract; add narrower overrides only if a concrete mixed-mode need arises).
  - Credential bindings (`secret_id`, gateway reference, or enterprise auth provider reference) live on the **agent profile** (provider-specific) and **executor profile** (`remote_auth_secrets` / `remote_credentials`), preserving existing `OriginAgentProfile` > `OriginExecutorProfile` precedence from `docs/specs/executors/system-design/executor-profile-env-precedence-01.md`.
- **Defaults for newly created profiles:**
  - `k8s`, `local_docker`, `remote_docker`, `sprites`: default `managed`.
  - `ssh`: explicit choice during setup (default `executor` for new SSH profiles when no `remote_credentials` or `remote_auth_secrets` are configured, or `managed` as soon as the user selects a Kandev-managed method).
- **Non-breaking migration for existing profiles:**
  - Existing `ssh` and `sprites` profiles with non-empty `remote_credentials` or `remote_auth_secrets` (or agent-profile credential env vars) **must resolve to `managed`**.
  - Existing `ssh` profiles with neither `remote_credentials` nor `remote_auth_secrets` resolve to `executor` (matching their effective runtime behavior today).
  - Never silently flip a working profile from `managed` to `executor` or vice versa.
- **Authorization (multi-tenancy):**
  - Only administrators may create or edit server-side upstream gateway URLs and (once Phase 2/3 admin-bound handles ship) bind shared workspace/org secrets without granting raw reveal.
  - Members may bind their own `global` (`ScopeGlobal`) secrets and select admin-approved shared bindings.
  - Non-admin profiles can **never** supply an arbitrary upstream `baseUrl` to the backend proxy (prevents SSRF and header exfiltration of shared credentials).

---

### 3.2 Three Credential Delivery Mechanisms

#### Mechanism A: `agentctl` Loopback Proxy + Backend Credential Broker *(North Star — Offline-Capable Direct Egress Primary)*

Addresses the two critical architectural constraints of remote execution: **surviving Kandev host restarts and maintenance windows offline without interrupting running agents**, and **keeping master credentials off disk and out of agent process environments**.

```text
  Remote Sandbox (K8s Pod / Docker / Sprite / SSH)          Kandev Control Plane
┌───────────────────────────────────────────────────┐     ┌──────────────────────────────────┐
│ [Agent CLI process]                               │     │ [Backend LLM Credential Broker]  │
│   Env / ACP gateway (frozen at process spawn):    │     │                                  │
│   • baseUrl = http://127.0.0.1:<port>/<route>     │     │ Checks on every auth/mint call:  │
│   • auth    = <local_process_nonce>               │     │ • Control-channel identity       │
│         │                                         │     │ • (session_id, execution_id,     │
│         ▼                                         │     │    harness_generation)           │
│ [agentctl loopback proxy (127.0.0.1:<port>)]      │     │ • Canonical TaskSessionState     │
│   1. Validates <local_process_nonce>              │     │ • Task archived_at == nil        │
│   2. Strips inbound Authorization / x-api-key     │     │ • Binding credential_generation  │
│   3. Routes ONLY to server-defined upstream       │     │                                  │
│      ├── Mode A1 (Primary — Direct Egress,        │◄───►│ Pushes & proactively refreshes   │
│      │   Minted Token): injects RAM-held short-   │     │ short-lived upstream token       │
│      │   lived token (STS/OIDC/virtual key);      │     │ (STS/OIDC/virtual gateway key)   │
│      │   egresses directly over HTTPS (offline-   │     │ over control channel             │
│      │   capable while Kandev host restarts)      │     │                                  │
│      ├── Mode A1-static (Primary default for      │◄───►│ Pushes static API key into       │
│      │   static API keys — Direct Egress):        │     │ agentctl RAM over control chan;  │
│      │   injects RAM-held API key; egresses       │     │ supports hot rotation & revoke   │
│      │   directly over HTTPS (survives Kandev     │     │ on reconnect (never on disk or   │
│      │   host restart/maintenance offline)        │     │ in agent subprocess env)         │
│      └── Mode A2 (Explicit Opt-In — Control-      │◄───►│ Attaches static master API key   │
│          Channel Hairpin): streams over control   │     │ on backend and proxies upstream  │
│          channel for zero-key-in-sandbox or       │     │ (requires live Kandev host;      │
│          air-gapped deployments                   │     │ no offline turn execution)       │
└───────────────────────────────────────────────────┘     └──────────────────────────────────┘
```

**Key invariants of Mechanism A:**

1. **Decoupled two-hop authentication & offline resilience across Kandev restarts/maintenance:**
   - **Hop 1 (Agent -> `agentctl`):** `agentctl` generates a cryptographically random **per-process local nonce** (32 bytes) when spawning the agent subprocess and passes it via env/ACP gateway headers. This nonce never expires for the lifetime of that agent subprocess, never leaves the sandbox, and has zero upstream value.
   - **Hop 2 (`agentctl` -> Backend Broker):** Authorized by the **existing authenticated `agentctl` control channel + `(session_id, execution_id, harness_generation)`** (which already survives backend restarts via persisted control-token/recovery credentials).
   - **Behavior when the Kandev host restarts or goes offline for maintenance:**
     - Hop 1 never returns `401` on backend disconnect/restart, and surviving agent processes never need to be restarted or auto-resumed to receive a new env secret.
     - Under **Mode A1 (Direct Egress — Minted Token)**, `agentctl` keeps proxying HTTPS calls directly to the provider/gateway while Kandev is offline for the remaining lifetime of the short-lived upstream token (and buffers turn output events in `delivery.bbolt`). When Kandev reconnects, `agentctl` hot-swaps a freshly minted token in RAM without interrupting the agent.
     - Under **Mode A1-static (Direct Egress — RAM-Held Static API Key)**, `agentctl` keeps proxying HTTPS calls directly to the provider/gateway throughout Kandev host restarts or maintenance windows while buffering events in `delivery.bbolt`, without requiring a live backend round trip per LLM request. On reconnect, Kandev can hot-rotate or revoke the RAM-held key immediately.
     - Under **Mode A2 (Explicit Opt-In — Backend Hairpin)**, the HTTP/SSE stream itself crosses the backend, so **turns cannot execute while Kandev is offline and in-flight A2 streams terminate on backend restart**. `agentctl` surfaces that disconnect as a **retryable `503`/transport error** (never `401`), allowing the agent to retry or fail the turn cleanly while keeping its native conversation state intact.
     - Stopping a session or rotating a shared credential revokes upstream access immediately when the control channel is connected (and clears `agentctl` RAM on stop/revoke RPC).
2. **Offline-capable direct egress primary vs explicit opt-in hairpin:**
   - **Mode A1 (Preferred when supported — Direct Egress with Short-Lived Upstream Token):** For providers that can mint short-lived, narrowly scoped upstream tokens (AWS Bedrock STS, GCP Vertex OAuth access tokens, enterprise LLM gateways issuing per-session virtual keys, GitHub tokens), the backend mints/refreshes the short-lived upstream token centrally and pushes it into `agentctl` RAM. `agentctl` injects the latest token on outbound HTTPS requests directly from the sandbox, preserving offline continuity and avoiding backend bandwidth hairpins.
   - **Mode A1-static (Default for static API keys — Direct Egress with RAM-Held Key):** When the upstream credential is a static API key (e.g., OpenAI/Anthropic API key) and strict zero-key-in-sandbox isolation is not opted into, Kandev pushes the API key over the authenticated control channel into `agentctl` RAM (never written to PVCs, container disk, Pod specs, ConfigMaps, or the agent subprocess environment). `agentctl` egresses directly to the server-defined HTTPS upstream, giving remote agents full offline continuity across Kandev restarts/maintenance while enabling centralized rotation and revocation.
   - **Honest exposure boundary (Mode A1 / A1-static vs Mode A2):** Because the upstream credential resides in `agentctl` process memory inside the sandbox under Mode A1 and Mode A1-static, a compromised same-UID process could potentially read it (e.g., via `/proc/<pid>/mem` under permissive `ptrace_scope` or debug introspection). Mode A1 tokens are therefore **Tier 1** (exfiltratable within their short TTL and narrow scope), and Mode A1-static exposes the static key to same-UID memory inspection even though it stays off disk and out of agent env. *"Nothing usable upstream exists inside the sandbox"* and *"workspace members use shared keys with zero raw-key exposure"* hold **strictly under Mode A2** (and with bounded TTL/scope under Mode A1).
   - **Mode A2 (Explicit Opt-In — Control-Channel Hairpin):** Enabled explicitly by executor/workspace policy when deployments require zero upstream secrets in sandbox memory (e.g., shared workspace/org static master keys where raw reveal is withheld, or air-gapped sandboxes without direct provider egress). Streams multiplex over the authenticated control channel with bounded concurrency, explicit request/response body caps, idle/turn timeouts, backpressure, and `agent_proxy_*` metrics/logs (`docs/agent-observability.md`).
3. **Strict proxy protocol and security contract:**
   - **Server-defined upstream table only:** The backend owns the route-to-upstream mapping (e.g., `/openai` -> `https://api.openai.com`, `/anthropic` -> `https://api.anthropic.com`, `/gateway/<admin-id>` -> admin-registered HTTPS URL). Neither the agent nor non-admin profile fields can redirect upstream hosts.
   - **Inbound auth header containment:** Following `proxy-control-credential-containment.md`, `agentctl` validates the local nonce, strips inbound `Authorization` / `x-api-key` / `x-goog-api-key` headers before forwarding, and never logs request/response bodies or headers.
   - **Provider-specific wire framing:** Per-provider route handlers support SSE (`text/event-stream`), chunked responses, WebSocket upgrades (where required, e.g., Realtime/Responses WS), and required upstream headers (e.g., Anthropic version/beta headers).
   - **Side-calls outside base URL:** Calls that do not traverse the model base URL (telemetry, CLI self-update checks, web search, native `/usage` allowance queries) are classified explicitly per agent: telemetry/update checks run unauthenticated or disabled; provider usage/quota polling (`costs/subscription-usage`) runs on the control plane using backend-held credentials where supported, never by scraping sandbox files.
   - **Loopback isolation on shared hosts & Pods:** On shared SSH hosts (where other local OS users can reach `127.0.0.1`), `agentctl` validates the 256-bit per-process nonce on every request (and uses a `0600` Unix domain socket where the CLI supports it). Inside a Kubernetes Pod, all containers share the task trust boundary (`ADR-2026-09-23`), and the per-process nonce prevents accidental cross-session mixing or unauthenticated companion-container access.
4. **Canonical revocation and re-admission states:**
   - Uses canonical `TaskSessionState` values (`internal/task/models/models.go`):
     - **Eligible for broker authorization:** `STARTING`, `RUNNING`, `WAITING_FOR_INPUT` (only when owning task `archived_at == nil` and `credential_generation` matches).
     - **Denied (fail closed):** `CREATED`, `IDLE`, `COMPLETED`, `FAILED`, `CANCELLED`, or any archived/deleted task.
   - **Resume of a terminal session (`COMPLETED`, `FAILED`, `CANCELLED`):** Mirrors `AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-001.3` — authorized resume transitions the session to `STARTING` under the per-session resume lock **before** broker authorization or credential issuance runs, enabling fresh authorization without weakening terminal-session rejection.

#### Mechanism B: Ephemeral Runtime Injection *(In-Memory Env / ACP RPC)*
- Used as **Phase 1** before Mechanism A lands, or for closed-protocol agents whose CLI accepts an env token (`CURSOR_API_KEY`, `COPILOT_GITHUB_TOKEN`) without supporting a custom base URL.
- **Honest security boundary:** Mechanism B protects against **at-rest exposure** (no credentials on PVCs, disk snapshots, Pod specs, ConfigMaps, or argv). It does **not** protect against runtime exfiltration by a compromised agent or same-UID process reading `/proc/*/environ`. Only Mechanism A keeps master secrets out of the sandbox completely.

#### Mechanism C: Scoped Launch Provisioning / File Seeding *(Guarded Fallback)*
- Used strictly for agents whose authentication requires local vendor-managed files or CLI stores (consumer subscription OAuth, OpenCode v2 multi-provider `auth export/import --standalone`, Antigravity standalone token files).
- Credentials are written only to **ephemeral auth storage** (`/run/kandev` tmpfs on Kubernetes), never onto durable `/var/lib/kandev` state, unless an explicit future operator policy accepts task-disk retention.
- Uses the `empty` / `present` / `pending` destination-ownership state machine from `opencode-v2-credentials.md` so pre-existing remote credentials are never clobbered.

---

### 3.3 Four-Plane Remote Storage Model

Standardize four logical roots across executors so agent adapters target logical capabilities rather than executor-specific paths:

| Plane | Survives Compute Replacement? | Visible to `/workspace`, Git, Docker builds, companion mounts? | Kubernetes (`managed_pvc`, `split-v1`) | Kubernetes (`existing_claim` / legacy) | Docker / Remote Docker | Sprites.io | SSH (`managed`) | SSH (`executor`) |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| **1. Workspace** | Yes | Yes | PVC `subPath: workspace` -> `/workspace` (companion grants also get `subPath: workspace`) | PVC root -> `/workspace` | Bind/volume -> `/workspace` | `/workspace` | `<workdir_root>/<task>` | `<workdir_root>/<task>` |
| **2. Runtime / Cache** | No | No | `kandev-runtime` disk `emptyDir` -> `/opt/kandev` | `/opt/kandev` | Container FS / cache volume | `/opt/kandev` or cache dir | `~/.kandev/bin` + cache | `~/.kandev/bin` + cache |
| **3. Durable State** | **Yes** | **No** | **Same PVC** `subPath: state` -> `/var/lib/kandev` | Unavailable (`ephemeral_home_only`) | Dedicated state volume/dir -> `/var/lib/kandev` | `/var/lib/kandev` (outside `/workspace`) | `~/.kandev/state/<task>/<hash>` (outside repo) | Remote `$HOME` (untouched) |
| **4. Ephemeral Auth** | No | No | `kandev-auth` RAM `emptyDir` -> `/run/kandev` | `/run/kandev` | Tmpfs / in-memory env | `/dev/shm/kandev` or in-memory env | In-memory env / tmpfs | Remote `$HOME` (untouched) |

- **Session directory identity (`<hash>`):** `hex(sha256(req.SessionID)[:16])`, identical to existing `kubernetesSessionHome` (`executor_kubernetes_session_env.go:23-24`). It is deterministic from the durable Kandev `SessionID`, independent of `ExecutionID` and `Pod.UID`, and therefore stable across Stop/Resume and Pod replacement.
- **Per-session state-layout pinning (native-session continuity):** Moving `CODEX_HOME`, `CLAUDE_CONFIG_DIR`, etc. strands existing sessions whose native conversation IDs live in the previous location (remote `$HOME` on SSH/Sprites, `~/.kandev/agent-sessions/<instance_id>` on Docker, or tmpfs on legacy Kubernetes pods). Therefore:
  - Task-level `kubernetes_storage_layout = "split-v1"` governs the PVC mount geometry on Kubernetes.
  - **Session-level `state_layout`** is persisted on each session at first native creation. Existing sessions keep their recorded paths until they end (including existing managed SSH sessions that wrote to remote dotfiles); only newly created sessions receive the new durable state paths.
- **Durable journals:** On `split-v1` Kubernetes tasks, `agentctl`'s `delivery.bbolt` moves from `/workspace/.kandev/agentctl-journals/<ownerID>/delivery.bbolt` to `/var/lib/kandev/agentctl-journals/<ownerID>/delivery.bbolt`, aligning with Docker (`durable_journal.go`) and removing Kandev internal files from `/workspace`.

---

## 4. Agent Coverage & Per-Agent Designs

### 4.1 Default Policy for All ~30 Agents

`internal/agent/agents/` currently contains ~30 agent implementations (`gemini`, `pi`, `goose`, `grok`, `auggie`, `hermes`, `amp`, `kilocode`, `qwen`, `kimi`, `droid`, `devin`, `iflow`, `kiro`, `minimax`, `qoder`, `trae`, `muse`, `custom-acp`, `dynamic`, `tui`, plus the seven below).

- **Default rule (no opt-in `AgentStateSpec`):**
  - Storage policy defaults to **`ephemeral_home_only`**.
  - Existing `RemoteAuth()` and `PortableConfig()` behavior remains unchanged (including `pi-acp`, preserving `docs/specs/agents/system-design/pi-remote-auth.md`).
- **Custom ACP agents (`custom-acp`):** Remain `ephemeral_home_only` by default; operators explicitly configure env/secrets through profile env vars and cannot override backend proxy upstreams.
- **Dynamic routing (`dynamic`, virtual agent):** Virtual agent carries no credentials of its own; credential mode, delivery mechanism, and state policy resolve from the **selected concrete target agent profile** after routing.

### 4.2 Detailed Breakdown for the Seven Primary Agents

> **Qualification gate rule:** Claims marked **[Qualify]** must be verified against the exact pinned CLI/bridge version in CI or a recorded qualification run before enabling durable state or proxy delivery for that agent.

#### 1. Codex (`codex-acp` & `codex-app-server`)
- **Existing code:** `codex_acp.go`, `codex_app_server.go`, `internal/common/acpprovider`.
- **State & auth coupling:** `CODEX_HOME` holds `config.toml`, `auth.json`, `sessions/`, `archived_sessions/`, `state_*.sqlite`, and Codex MCP OAuth stores. Only SQLite has an independent override (`CODEX_SQLITE_HOME`). Do **not** symlink `$HOME/.codex/sessions` onto a PVC (triggers upstream `state_5.sqlite` symlink vs canonical rollout path mismatches).
- **Delivery & modes:**
  - **Phase 1A (`managed`, API-key / OpenAI-compatible gateway):** On `split-v1` executors, set `CODEX_HOME=/var/lib/kandev/sessions/<hash>/codex` and configure `cli_auth_credentials_store = "ephemeral"` (merged safely with any `codex.config` portable bundle). Deliver `OPENAI_API_KEY` or `GatewayAuth` in memory. **[Qualify]** exact `config.toml` schema/precedence for `cli_auth_credentials_store = "ephemeral"` against the pinned `@agentclientprotocol/codex-acp` version, and verify `auth.json` is never written.
  - **Phase 3 (`managed`, Mechanism A proxy):** Reuse existing ACP `authenticate({ methodId: "gateway", _meta: { gateway: { baseUrl, headers, providerName } } })` pointing at `agentctl`'s loopback proxy with the per-process local nonce. Works for org API keys, enterprise gateways (Azure OpenAI / LiteLLM / Portkey), and any sanctioned enterprise token provider.
  - **`codex-app-server` parity:** **[Qualify]** whether `@openai/codex app-server` honors `OPENAI_BASE_URL` + `OPENAI_API_KEY` + `cli_auth_credentials_store = "ephemeral"` without writing `auth.json` (owned qualification task, not assumed from `codex-acp`).
  - **Consumer ChatGPT OAuth (`user`):** Keep on vendor CLI / guarded Mechanism C in ephemeral `/run/kandev` tmpfs (do not proxy consumer ChatGPT OAuth through Kandev; see Section 5).
  - **`executor` mode (SSH/VM):** Leave `CODEX_HOME`, `OPENAI_API_KEY`, `config.toml`, and `auth.json` untouched.

#### 2. Claude Code (`claude-acp`)
- **Existing code:** `claude_acp.go`, `docs/specs/agents/system-design/remote-auth-admission.md`.
- **State & auth coupling:** When `CLAUDE_CONFIG_DIR` is set, Claude Code stores **both** `projects/<encoded-cwd>/<session>.jsonl`, `settings.json`, `.credentials.json`, **and `.claude.json`** (onboarding state, personal MCP server configs/env, account metadata) inside `$CLAUDE_CONFIG_DIR` — **not** in `$HOME/.claude.json`.
  - Consequence: Moving `CLAUDE_CONFIG_DIR` to `/var/lib/kandev` also moves `.claude.json` onto durable storage. Any MCP env secrets or OAuth tokens written to `.claude.json` would persist on the PVC unless audited and excluded.
- **Delivery & modes:**
  - **Phase 1B (`managed`, `ANTHROPIC_API_KEY` only):** **[Qualify]** exact files written to `$CLAUDE_CONFIG_DIR` (including `.claude.json`) under `ANTHROPIC_API_KEY` with `claude-agent-acp` before enabling durable `/var/lib/kandev/sessions/<hash>/claude`. Never run the `CLAUDE_CODE_OAUTH_TOKEN` `SetupScript` (which writes `.credentials.json`) against a durable state dir.
  - **Phase 3 (`managed`, Mechanism A proxy):** Set `ANTHROPIC_BASE_URL=http://127.0.0.1:<port>/anthropic` (origin-only, no `/v1` suffix) and `ANTHROPIC_AUTH_TOKEN=<local_process_nonce>`. Backend proxy routes to Anthropic API, corporate gateway, or AWS Bedrock / GCP Vertex (Mode A1 direct egress with STS/OIDC where configured).
  - **Consumer Claude Pro/Max OAuth (`user`):** Remains on vendor CLI / ephemeral `/run/kandev` `SetupScript` (`CLAUDE_CODE_OAUTH_TOKEN`), not proxied as a third-party OAuth client.
  - **`executor` mode (SSH/VM):** Do not set `CLAUDE_CONFIG_DIR`, `ANTHROPIC_BASE_URL`, `ANTHROPIC_API_KEY`, `ANTHROPIC_AUTH_TOKEN`, or `CLAUDE_CODE_OAUTH_TOKEN`; skip `SetupScript`.

#### 3. OpenCode (`opencode-acp` v1 & v2)
- **Existing code:** `opencode_acp.go`, `docs/specs/executors/system-design/opencode-v2-credentials.md`.
- **State & auth coupling:** Multi-provider agent storing data/auth under `$XDG_DATA_HOME/opencode` (v1 `auth.json`, v2 SQLite/store) and config under `$XDG_CONFIG_HOME/opencode/opencode.json`. Supports `OPENCODE_CONFIG` with per-provider `options.baseURL` and `{env:VAR}` interpolation.
- **Delivery & modes:**
  - **Phase 3 (`managed`, Mechanism A proxy):** Generate a session-ephemeral `OPENCODE_CONFIG` file in `/run/kandev` mapping each org/user-allowed provider to `http://127.0.0.1:<port>/opencode/<provider>` with `"apiKey": "{env:KANDEV_LLM_PROXY_NONCE}"`. Place `$XDG_DATA_HOME` under `/var/lib/kandev/sessions/<hash>/xdg-data` so OpenCode's conversation store survives Pod replacement with zero real keys inside it.
  - **Multi-provider personal OAuth (v2):** Preserve existing `opencode-credential-bootstrap.v1` (`auth export/import --standalone`, `empty` / `present` / `pending`) into ephemeral storage for user-owned OAuth stores.
  - **`executor` mode (SSH/VM):** Leave remote `$XDG_DATA_HOME` / `$XDG_CONFIG_HOME` untouched and skip controller export unconditionally (formalizing the existing `present` destination-ownership rule).

#### 4. GitHub Copilot (`copilot-acp`)
- **Existing code:** `copilot_acp.go` (`RemoteAuth()` currently returns `nil`).
- **Token model & critical constraints:**
  - Precedence: **`COPILOT_GITHUB_TOKEN`** > **`GH_TOKEN`** > **`GITHUB_TOKEN`** > `gh` / `copilot login` store.
  - **Per-user delegation vs org token:** Standard GitHub App **repository installation tokens do not grant user Copilot seat access**. User-scoped tokens (fine-grained PAT with `Copilot Requests`, or GitHub App user-to-server OAuth token — 8h expiry with rotating refresh tokens) authenticate as a licensed user. GitHub also documents org-level `organization_copilot_requests: read` App tokens for org-billed CLI usage, **[Qualify]** whether the exact pinned `@github/copilot --acp` binary accepts org App installation tokens (`ghs_`) vs requiring a user-to-server token, and **[Qualify]** whether `@github/copilot` ever persists env tokens or MCP secrets into `~/.copilot` (`mcp-config.json`).
  - **Isolation from Kandev's Git broker:** Kandev's managed Git access injects/shims `GH_TOKEN` using repo-scoped tokens. `copilot-acp`'s child environment must **never** accidentally inherit a repo-scoped `GH_TOKEN` that shadows a valid `executor` login or fails Copilot entitlement; when `managed` Copilot auth is active, inject via `COPILOT_GITHUB_TOKEN` (highest precedence).
- **Delivery & modes:**
  - **`managed` (per-user delegation / org App if qualified):** Store user fine-grained PAT or manage GitHub App user-to-server refresh centrally on the backend (serialized refresh coordinator). Because env vars are frozen for a running `copilot-acp` process (cannot refresh an 8h token mid-process without reconnect), surface token expiry cleanly via `session-authentication-recovery.md` and re-inject a fresh token on resume.
  - **`executor` mode (SSH/VM):** Do not set `COPILOT_GITHUB_TOKEN` and keep managed Git `GH_TOKEN` isolated from the Copilot subprocess so remote `copilot login` / `gh` auth works untouched.

#### 5. Cursor (`cursor-acp`)
- **Existing code:** `cursor_acp.go`, `docs/specs/agents/system-design/cursor-mcp-oauth-bridge.md`.
- **State & auth coupling:** `cursor-agent acp` uses proprietary HTTP/2 bidirectional streaming to Cursor's backend; no official custom LLM base URL for replacing Cursor's backend (standard `HTTP_PROXY`/`HTTPS_PROXY` only). Accepts in-memory `CURSOR_API_KEY` or `CURSOR_AUTH_TOKEN`, plus interactive `NO_OPEN_BROWSER=1 cursor-agent login`.
- **Delivery & modes:**
  - **`managed` (Mechanism B — API key):** Inject user or team `CURSOR_API_KEY` in memory via `agentctl`. **[Qualify]** that `cursor-agent` does not cache `CURSOR_API_KEY` into `~/.cursor` before enabling durable state on `/var/lib/kandev/sessions/<hash>/cursor`, and note that Cursor's MCP OAuth bridge (`cursor-mcp-oauth-bridge.md`) stores MCP tokens separately and must stay classified under Section 6.2.
  - **Interactive browser login (`user`):** Stays in ephemeral `/run/kandev` tmpfs on Kubernetes.
  - **`executor` mode (SSH/VM):** Leave `~/.cursor` untouched; do not inject empty or overriding `CURSOR_API_KEY` / `CURSOR_AUTH_TOKEN`.

#### 6. Oh My Pi (`omp-acp`)
- **Existing code:** `omp_acp.go`, `omp_update_check.go` (`RemoteAuth()` currently returns `nil`).
- **State & auth coupling:** Multi-provider agent reading `~/.omp/agent/models.yml` and `~/.omp/agent/config.yml`, provider env vars (`ANTHROPIC_API_KEY`, `OPENAI_API_KEY`, `GEMINI_API_KEY`, etc.), and `/login` OAuth tokens. `models.yml` supports `baseUrl`, `api` adapter (`openai-completions`, `anthropic-messages`), and indirect `apiKey: ENV_VAR_NAME`.
- **Delivery & modes:**
  - **Phase 3 (`managed`, Mechanism A proxy):** Generate a session `models.yml` pointing configured providers at `agentctl`'s loopback proxy with `apiKey: KANDEV_LLM_PROXY_NONCE` (no literal secret in YAML). Persist `~/.omp` conversation state on `/var/lib/kandev/sessions/<hash>/omp`.
  - **Phase 1B (`managed`, direct env keys):** Inject provider API keys in memory (only when `/login` OAuth is not written into durable state).
  - **Side-calls:** `omp update --check` (`omp_update_check.go`) does not require LLM credentials and continues using its isolated check context.
  - **`executor` mode (SSH/VM):** Leave remote `~/.omp/agent/` (`models.yml`, `config.yml`, `/login` store) untouched and omit overriding provider env vars.

#### 7. Antigravity (`antigravity-acp`)
- **Existing code:** `antigravity_acp.go`, `docs/specs/agents/system-design/antigravity-acp-agent.md`.
- **State & auth coupling:** Two runtimes with distinct stores: CLI (`agy acp --process-per-session`, vendor native keychain/file store via `agy acp --login`) and standalone (`agy_acp_server.par`/`.exe`, `~/.gemini/antigravity-acp/{settings.json,acp_token.json,acp_business_token.json}`, plus `GEMINI_API_KEY` / `GOOGLE_API_KEY`). Local subscription launch explicitly strips `GEMINI_API_KEY`, `GOOGLE_API_KEY`, `GOOGLE_APPLICATION_CREDENTIALS`, and `GOOGLE_CLOUD_*`.
- **Delivery & modes:**
  - **Sanctioned API-key / Vertex path (`managed`):** Proxy Gemini/Vertex traffic via Mechanism A (Mode A1 short-lived Google OAuth/Workload Identity access tokens for Vertex, or Mode A2 proxy for `GEMINI_API_KEY`). **[Qualify]** exact standalone/CLI behavior when pointed at a Gemini proxy vs direct `GEMINI_API_KEY`.
  - **Personal & Business Google OAuth:** Vendor-owned and closed. Local host retains `agy acp --login` / standalone PKCE flow. Remote copy of `acp_token.json` / `acp_business_token.json` remains opt-in Mechanism C in ephemeral `/run/kandev` tmpfs (never on durable PVC; rotation caveat documented).
  - **`executor` mode (SSH/VM):** Do **not** apply local-personal env stripping (`GEMINI_API_KEY`, `GOOGLE_CLOUD_*`, `GOOGLE_APPLICATION_CREDENTIALS`) and do not touch remote `agy` or `~/.gemini/antigravity-acp` stores.

### 4.3 User "Copy" Flows for Codex and Claude Code Subscriptions

When a developer wants a remote executor to run using their personal ChatGPT Plus/Pro (Codex) or Claude Pro/Max (Claude Code) login rather than an API key or enterprise gateway, Kandev uses two different Mechanism C flows because the upstream CLIs store credentials differently on the host:

1. **Codex (`~/.codex/auth.json` file copy):**
   - **Host source:** Local `~/.codex/auth.json` created by `codex login` (declared in `codex_acp.go:100-115` as `RemoteAuthMethodFiles`).
   - **Remote transfer:** On every fresh launch and Pod replacement, Kandev's `UploadCredentialFiles` reads the host file and uploads it over the authenticated control channel into the session's **ephemeral auth plane** (`/run/kandev/sessions/<hash>/home/.codex/auth.json` on Kubernetes, mode `0600`).
   - **Storage & durability trade-off:** Because `auth.json` lives inside `CODEX_HOME`, copying `auth.json` keeps the session on **`ephemeral_home_only`** so OAuth refresh tokens are never persisted to the durable PVC (`/var/lib/kandev`). If the Pod is replaced, Kandev re-uploads `~/.codex/auth.json` from the host, while native Codex conversation state falls back to `continue_from_history`.
   - **Rotation caveat:** If the host or multiple concurrent remote sandboxes independently refresh a rotating OAuth refresh token, stale copies can expire and surface `auth_required` until the user re-authenticates.
2. **Claude Code (`claude setup-token` -> `CLAUDE_CODE_OAUTH_TOKEN` + `SetupScript`):**
   - **Host source:** On macOS, Claude Code stores OAuth credentials in Keychain rather than a portable plaintext file, so Kandev does **not** copy a host credential file. Instead, the user runs `claude setup-token` once locally and stores the resulting long-lived token in Kandev's encrypted secret store (`CLAUDE_CODE_OAUTH_TOKEN`).
   - **Remote materialization:** On every fresh launch and Pod replacement, Kandev delivers `CLAUDE_CODE_OAUTH_TOKEN` over the control channel and runs Claude's `SetupScript` (`claude_acp.go:130-161`) inside the remote sandbox to write `.credentials.json` and `.claude.json` into the session's **ephemeral auth plane** (`/run/kandev/sessions/<hash>/home/.claude` on Kubernetes, RAM tmpfs).
   - **Storage & durability trade-off:** Because `SetupScript` writes `.credentials.json` into `$CLAUDE_CONFIG_DIR`, sessions using `CLAUDE_CODE_OAUTH_TOKEN` remain **`ephemeral_home_only`** and never point `CLAUDE_CONFIG_DIR` at `/var/lib/kandev`. On Pod replacement, Kandev re-runs `SetupScript` in fresh RAM tmpfs and resumes via `continue_from_history`.
   - **Offline resilience:** Both Codex and Claude "copy" flows talk directly from the remote sandbox to OpenAI/Anthropic over HTTPS, so active turns continue uninterrupted if the Kandev host restarts or enters maintenance.

---

## 5. Provider ToS & Scope Boundary for OAuth

Centrally refreshing and proxying **consumer subscription OAuth** (ChatGPT Plus/Pro, Claude Pro/Max, Google personal Antigravity) would require Kandev to act as the vendor CLI's OAuth client and replay consumer subscription traffic from a third-party server. That carries material provider Terms-of-Service and account-suspension risk.

**Explicit scope rule:**
- **Sanctioned for central broker / minting / proxy (Phases 3–4):**
  - First-party API keys (OpenAI, Anthropic, Google Gemini, OpenRouter, etc.)
  - Enterprise LLM gateways (Azure OpenAI, LiteLLM, Portkey, corporate proxies)
  - Cloud IAM short-lived credentials (AWS Bedrock STS, GCP Vertex OIDC / Workload Identity)
  - GitHub Apps / sanctioned GitHub OAuth delegation (within GitHub's published App/Copilot terms)
- **Out of scope for central proxying (stays vendor-owned):**
  - Consumer subscription OAuth logins remain on the vendor's official CLI login flow (or explicit user-initiated Mechanism C copy into ephemeral tmpfs, with documented rotation limits).

---

## 6. Security, Data Classification, Retention & Observability

### 6.1 End-to-End Remote Setup Flow (All Executors)

On every fresh launch, resume, and Pod/container replacement:

1. **Resolve Policy & Admission (Backend):** Resolve `auth_mode` (`managed` | `executor`) and binding scope (`global` | `workspace`; `org` deferred to multi-tenancy) under caller authorization (`secrets.NewUserVisibleStore` for existing user/workspace secrets; new admin-only secret-use handles introduced in Phases 2–3 when raw reveal must be withheld). Never persist resolved secret values or proxy tokens in `executors_running` metadata or workload snapshots.
2. **State Policy Selection (Backend):** For an existing session, honor its pinned session `state_layout` so native conversation IDs are never stranded. For a new session, select `durable_state_root` (`/var/lib/kandev/sessions/<hash>/<agent>`) **only** when (a) the executor provides a durable state plane outside `/workspace` (e.g., K8s `split-v1`, Docker state volume, Sprite/SSH state root) **and** (b) the active `(Agent, Mode, Delivery)` is qualified as free of durable upstream master credentials. Otherwise select `ephemeral_home_only`.
3. **Provision Compute & Storage (Executor):**
   - **Kubernetes (`managed_pvc`, `split-v1`):** Mount `subPath: workspace` -> `/workspace` (main + companion grants) and `subPath: state` -> `/var/lib/kandev` (main only). Existing PVCs and `existing_claim` retain root `/workspace` mount and `ephemeral_home_only`.
   - **Docker / Remote Docker:** Mount durable state root at `/var/lib/kandev` for new sessions (preserving `~/.kandev/agent-sessions/<instance_id>` for pre-existing sessions); migrate seeded auth files out of host-persisted session directories into ephemeral tmpfs/env over Phases 2–3.
   - **Sprites.io:** Use `/var/lib/kandev/sessions/<hash>` outside `/workspace` for new sessions; ephemeral auth in memory/shm.
   - **SSH:** In `executor` mode, touch neither `$HOME` nor auth files; in `managed` mode for new sessions, isolate durable state under `~/.kandev/state/<task>/<hash>` and deliver credentials via stdin/configure RPC without modifying remote user dotfiles.
   - **Orphaned state reconciliation:** On compute start/reconcile, `agentctl` reconciles `/var/lib/kandev/sessions/` against the backend's authoritative live session set for that task/environment and deletes orphaned `<hash>` directories left by sessions deleted while the compute was unreachable or stopped.
4. **Configure `agentctl` & Spawn Agent:**
   - For Mechanism A: `agentctl` binds its loopback proxy (`127.0.0.1:0`), mints a fresh per-process local nonce, passes the nonce + loopback route URL to the agent subprocess, and authorizes upstream requests/token fetches over the control channel.
   - For Mechanism B: `agentctl` clears inherited conflicting provider env vars and applies the resolved ephemeral env in memory.
   - For Mechanism C: `agentctl` runs destination-ownership inspection (`empty` / `present` / `pending`) before provisioning into ephemeral auth storage.
5. **Pod/Container Replacement & Idle Parking:**
   - **Pod/container replacement:** Replacement compute mounts the same durable state plane (`/var/lib/kandev`), backend re-runs Steps 1–4, and the agent resumes its native conversation from `/var/lib/kandev/sessions/<hash>/<agent>` with fresh authorization.
   - **Idle runtime parking (`docs/specs/executors/system-design/idle-runtime-parking.md`):** Idle suspension stops only the selected agent process tree while preserving durable state and resume tokens. On focus/message wakeup, the session respawns with a fresh per-process local nonce and reattaches to the **same** `<hash>` durable state directory.

### 6.2 Data Classification & Retention of Durable State

"Zero master credentials on durable storage" does **not** mean `/var/lib/kandev` is non-sensitive. Classify every artifact explicitly:

| Tier | Contents | Allowed Storage | Retention & Deletion |
| --- | --- | --- | --- |
| **Tier 0 — Master Credentials** | Org/workspace API keys, OAuth refresh tokens, GitHub App private keys, cloud service-account keys | Kandev encrypted secret store (`internal/secrets`) only; **never** in sandboxes under Mechanism A | Owned by secret lifecycle / admin |
| **Tier 1 — Ephemeral Runtime Auth** | Local proxy nonces, **Mode A1 short-lived upstream tokens** (exfiltratable within TTL by same-UID processes; must be narrowly scoped & short-lived), **Mode A1-static RAM-held static API keys** (off disk and out of agent env, but readable by same-UID memory inspection), Mechanism B env API keys (at-rest protection only), Mechanism C tmpfs auth files | Process memory or RAM `emptyDir` (`/run/kandev`) only | Destroyed on process exit / Pod stop / replacement / revoke RPC |
| **Tier 2 — Sensitive Durable Session State** | Native rollouts/transcripts (may contain secrets read from repo files or tool outputs), SQLite indexes, `agentctl` journals, **MCP server auth/config** (Codex MCP OAuth, Claude `.claude.json` MCP env, Copilot `mcp-config.json`, Cursor MCP OAuth bridge), **PortableConfig bundles** (may contain inline tokens such as Pi `models.json`) | Private durable state plane (`/var/lib/kandev/sessions/<hash>`, mode `0700`/`0600`), strictly outside `/workspace` | **Session delete:** deleted immediately when compute is reachable, otherwise swept on next compute start/reconcile by `agentctl` against the backend's live session set. **Task archive/delete (destructive stop):** terminal cleanup removes the entire managed PVC / Docker state dir / Sprite or SSH state directory (preserving Docker's existing destructive-stop deletion semantics while keeping ordinary Stop non-destructive). Subject to storage bounds (`docker-storage-bounds.md`, `kubernetes-retained-compute.md`). |

### 6.3 Failure Modes (Fail-Closed)

| Condition | Required Behavior |
| --- | --- |
| Binding revoked, deleted, or upstream token expired | Broker returns structured `401` (`auth_required`), routed through `docs/specs/agents/system-design/session-authentication-recovery.md` without clearing native conversation ID or falling back to ambient/host credentials. |
| Backend restarts or goes offline for maintenance during active remote turn | Hop 1 local nonce remains valid (no `401`). Mode A1 direct HTTPS streams continue uninterrupted until token TTL, and Mode A1-static direct HTTPS streams continue uninterrupted across the outage while buffering turn events in `delivery.bbolt`; `agentctl` refreshes/reconciles on reconnect. Mode A2 (opt-in hairpin) in-flight streams terminate and surface as a retryable `503`/transport error; agent retries or fails the turn while preserving native conversation state. |
| Legacy `agentctl` lacks `llm_proxy.v1` capability | Fail closed with upgrade guidance when Mechanism A is required; never silently downgrade to dumping raw API keys onto disk. |
| `executor` mode selected on SSH/VM that is not logged in | Agent reports the provider's normal authentication failure; Kandev never silently copies host credentials onto the remote machine. |
| No durable state plane (legacy K8s PVC, `existing_claim`, or `empty_dir`) | Remains `ephemeral_home_only`; Pod replacement surfaces `native_state_missing` with explicit `continue_from_history` recovery rather than silent conversation replacement. |
| Non-admin profile attempts to supply custom proxy upstream URL | Rejected at save and launch (`PROVIDER_MISCONFIGURED` / forbidden); server-owned route table is authoritative. |

### 6.4 Capacity, Backpressure & Observability (Mode A2 Hairpin)

When Mode A2 hairpins streaming LLM traffic through the Kandev backend:
- **Bounds:** Enforce per-session concurrent request limits, bounded header/request-body sizes, streaming flush without full-response buffering, explicit dial/header/idle timeouts, and cancellation propagation when a session stops.
- **Metrics (`docs/agent-observability.md`):** Add bounded-label metrics (`agent_auth_broker_requests_total{provider,delivery,outcome}`, `agent_proxy_active_streams{provider}`, `agent_proxy_stream_bytes_total{provider,direction}`) — never include session IDs, secret IDs, URLs, or provider error text in labels.
- **Non-session credential consumers:** Provider usage/quota polling (`costs/subscription-usage`) and host utility inference/probes read credentials through the same backend broker/secret store rather than reading sandbox state; native update checks (`omp_update_check.go`, etc.) remain credential-free.

---

## 7. Phased Rollout Plan (Incremental Layers)

Each phase describes an independently verifiable outcome. Follow the [Phase 1A
implementation plan](docs/plans/long-term-remote-auth/plan.md) for this workspace.

### Phase 1A — Kubernetes `split-v1` PVC Layout & Minimal `AgentStateSpec` for Codex *(Resolves #5590)*
- **Scope:**
  - Add `kubernetes_storage_layout = "split-v1"` for newly created `managed_pvc` tasks: `subPath: workspace` -> `/workspace` (main + companion grants) and `subPath: state` -> `/var/lib/kandev` (main only), with full admission validation (`ComposePod`, `ValidateAdmittedPod`, `workspace_grant.go`).
  - Move `agentctl` `delivery.bbolt` for `split-v1` tasks into `/var/lib/kandev/agentctl-journals/<ownerID>/delivery.bbolt`.
  - Introduce the minimal declarative `AgentStateSpec` interface on `agents.Agent` (avoiding a Codex-hardcoded stopgap in Kubernetes lifecycle; all undeclared agents default to `ephemeral_home_only`), with **`CodexACP`** as the first implementing agent: on `split-v1` using API-key / OpenAI-compatible gateway auth (no `.codex/auth.json` file method, no operator `CODEX_HOME` override), pin session `state_layout` to `/var/lib/kandev/sessions/<hash>/codex` and apply `cli_auth_credentials_store = "ephemeral"` (safely merged with `codex.config`).
  - Existing PVCs, `existing_claim`, and OAuth `auth.json` sessions keep current behavior (explicitly documented in `docs/public/k8s.md`).
- **Verification (hard gates):**
  - **Codex CLI qualification gate:** Pin `@agentclientprotocol/codex-acp` version and verify empirically that (a) `cli_auth_credentials_store = "ephemeral"` prevents `auth.json` creation under `CODEX_HOME`, and (b) ACP `authenticate(gateway)` header/key material is never written into `config.toml` or `auth.json` under `CODEX_HOME`.
  - Unit tests for `ComposePod`, `ValidateAdmittedPod`, `workspace_grant.go`, `AgentStateSpec` resolution, `kubernetesSessionEnvironment`, `codex.config` TOML merge, legacy-PVC compatibility, and `recreateMissingKubernetesPod`.
  - Live Kind acceptance (including DinD companion workspace grant) + Kata (`kata-vm-isolation`) / non-root `fsGroup` `subPath` qualification verifying Pod deletion + replacement preserves native Codex resume with `auth.json` absent and `/workspace` clean.
  - Public docs update (`/docs-maintainer`) for `docs/public/k8s.md`.

### Phase 1B — Extend `AgentStateSpec` Across Qualified Agents & Durable State GC
- **Scope:**
  - Extend `AgentStateSpec` declarations to additional qualified agents: Claude Code (`ANTHROPIC_API_KEY`, after auditing `.claude.json`), `codex-app-server`, Copilot (`COPILOT_GITHUB_TOKEN`), and Cursor (`CURSOR_API_KEY`).
  - Persist per-session `state_layout` across Docker, Sprites, and SSH so pre-existing sessions keep their original native paths (`~/.kandev/agent-sessions/<instance_id>`, remote `$HOME`) while new sessions adopt `/var/lib/kandev/sessions/<hash>` (or `~/.kandev/state/<task>/<hash>` on managed SSH).
  - Implement orphaned durable-state reconciliation in `agentctl` on compute start/reconcile (against the backend's live session set) plus storage-bounds reporting (`docker-storage-bounds.md` / `kubernetes-retained-compute.md`).
- **Verification:** Qualification evidence per agent (pinned CLI versions proving no secret written to state dir) + per-session layout preservation tests + orphan GC & idle-parking wakeup integration tests.

### Phase 2 — Unified `managed` / `executor` Auth Mode & Binding Scope
- **Scope:**
  - Introduce executor-profile `auth_mode` (`managed` | `executor`) aligned with GitHub auth + explicit `global` (`ScopeGlobal`) / `workspace` (`ScopeWorkspace`) secret binding semantics and new admin-bound secret-use handles (for Mechanism A adoption without raw member reveal; `org` scope deferred to multi-tenancy).
  - Non-breaking migration for existing SSH/Sprites/Docker/K8s profiles (preserving per-session paths for active sessions); isolate managed Git `GH_TOKEN` from `copilot-acp` in `executor` mode.
  - Update Remote Credentials settings UI across desktop and mobile (`mobile-parity`), all 7 i18n locales (`en`, `ja`, `ko`, `pt-pt`, `zh-cn`, `zh-hk`, `zh-tw`) plus regenerated `pseudo`, and Playwright E2E tests; update public docs (`/docs-maintainer`).

### Phase 3 — `agentctl` Offline-Capable Loopback Proxy & Backend LLM Broker (`llm_proxy.v1`)
- **Scope:**
  - Implement capability-negotiated `llm_proxy.v1` in `agentctl` (per-process local nonce, inbound auth stripping, server-defined upstream routes, SSE/WS streaming, primary offline-capable direct egress with Mode A1/A1-static RAM token push + hot-swap, and explicit opt-in Mode A2 control-channel hairpin).
  - Wire Codex (via existing ACP `gateway` auth), Claude Code (`ANTHROPIC_BASE_URL` + `ANTHROPIC_AUTH_TOKEN`), OpenCode (`OPENCODE_CONFIG`), and OMP (`models.yml`), plus admin-only secret-use handles where raw reveal is withheld under Mode A2.
  - Add `agent_auth_broker_*` / `agent_proxy_*` metrics and backpressure limits.
- **Verification:** Live HTTP/SSE/WS integration tests covering Kandev backend restart/offline maintenance during active turns (Mode A1 and Mode A1-static direct egress continuity with `delivery.bbolt` event replay on reconnect; Mode A2 retryable `503`/transport disconnect with no `401` and preserved native state), immediate revocation on `CANCELLED`/`COMPLETED`/archive, SSRF/redirect rejection, and header containment.

### Phase 4 — Sanctioned Enterprise Token Minting & Refresh Coordinators
- **Scope:**
  - Control-plane short-lived token minting (Mode A1 direct egress): AWS Bedrock STS, GCP Vertex OIDC/Workload Identity, enterprise LLM gateway virtual keys, and GitHub Copilot delegation (per-user OAuth / qualified org App).
  - Centralized serialized refresh locking on the backend so concurrent sandboxes never race on rotating refresh tokens.

---

## 8. Open Qualification & Design Questions

1. **Fresh-PVC `subPath` directory creation (Kind & Kata):** AKS `kata-vm-isolation` (v1.37.1, `managed-csi`, `virtiofs`, UID 1000) passed worker writes, companion isolation, and Pod-replacement persistence in `#5590` using an init container to pre-create `workspace` and `state`. Confirm whether `subPath` also succeeds on fresh PVCs **without** an init container under non-root `runAsUser: 1000` / `fsGroup: 1000` (or add a minimal main-image init step in `task-01` if required).
2. **Mode A2 streaming over Kubernetes `transport=exec`:** Measure throughput, memory overhead, and backpressure of multiplexing SSE LLM streams over `pods/exec` (`agentctl tcp-stdio`) vs prioritizing Mode A1 direct egress wherever enterprise gateways or STS/OIDC are available.
3. **Agent qualification items (must be pinned with CLI version + test output before Phase 1A/1B):**
   - Exact `codex-acp` and `codex-app-server` versions supporting `cli_auth_credentials_store = "ephemeral"` without creating `auth.json`, and proving ACP `authenticate(gateway)` header/key material is never written to `config.toml` or `auth.json` under `CODEX_HOME`.
   - Exact `claude-agent-acp` behavior for `$CLAUDE_CONFIG_DIR/.claude.json` under `ANTHROPIC_API_KEY` (confirming no secrets persist).
   - Exact `@github/copilot --acp` acceptance of org `organization_copilot_requests: read` App tokens (`ghs_`) vs user-to-server tokens, and whether env tokens are ever written to `~/.copilot`.
   - Exact `cursor-agent` behavior verifying `CURSOR_API_KEY` is never persisted under `~/.cursor`.
4. **Copilot long-running session token expiry:** For an 8-hour GitHub user-to-server token (or 1-hour App token) injected via frozen env var `COPILOT_GITHUB_TOKEN`, confirm whether `copilot-acp` can re-authenticate mid-session or requires graceful `auth_required` pause + resume with a fresh token.

---

## 9. Formal Specification, ADR & Atomic Plan Package

The authoritative durable artifacts corresponding to this vision live in Kandev's standard documentation tree (validated with `python3 scripts/list-docs.py validate` and `python3 scripts/lint-spec-files.py --all`):

| Artifact Type | Owner System | Path | Scope |
| --- | --- | --- | --- |
| **ADR 1** | `executors` / `infra` | `docs/decisions/2026-11-30-kubernetes-split-pvc-storage.md` | Amends `2026-08-24-kubernetes-executor-resource-ownership.md` for `split-v1` `managed_pvc` (`subPath: workspace` + `subPath: state` -> `/var/lib/kandev`) and companion grant rewrite. |
| **ADR 2** | `executors` / `agents` / `security` | `docs/decisions/2026-11-30-agent-remote-credential-architecture.md` | Records the 4-plane storage model, per-session `state_layout` pinning, `managed` / `executor` auth mode, offline-first two-hop `agentctl` loopback proxy (Mode A1/A1-static primary vs Mode A2 hairpin opt-in), and consumer OAuth ToS boundary. |
| **K8s Pod Spec (Amended)** | `executors` | `docs/specs/executors/requirements/kubernetes-task-pod.md` & `docs/specs/executors/system-design/kubernetes-task-pod.md` | Adds `AC-EXECUTORS-KUBERNETES-TASK-POD-001.12`–`.13` and `split-v1` durable state + journal relocation design. |
| **Agent State Spec** | `agents` | `docs/specs/agents/requirements/agent-durable-state-contract.md` & `docs/specs/agents/system-design/agent-durable-state-contract.md` | `REQ-AGENTS-DURABLE-STATE-001`: declarative `AgentStateSpec`, default `ephemeral_home_only`, Codex/Claude copy flows, per-agent qualification gates, `dynamic`/`custom-acp` rules. |
| **Remote Credentials & Broker Spec** | `executors` | `docs/specs/executors/requirements/remote-agent-credentials.md` & `docs/specs/executors/system-design/remote-agent-credentials.md` | `REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-001`–`004`: 4-plane storage + pinning + GC, `managed`/`executor` auth mode + migration + UI, offline-capable `llm_proxy.v1` + Mode A2 opt-in, enterprise Mode A1 token minting. |
| **Phase 1A plan** | cross-system | `docs/plans/long-term-remote-auth/plan.md` | Scope, implementation order, and verification for issue #5590. |
| **Phase 1A work order** | executors and agents | `docs/plans/long-term-remote-auth/task-01-k8s-split-pvc-and-codex-durable-state.md` | The sole implementation assignment in this workspace. |
