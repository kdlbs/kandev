---
status: draft
system: executors
requirements:
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-001
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-004
---

# Remote Agent Credentials and Storage System Design

## Purpose and boundaries

The `executors` system owns remote storage planes, per-session state-layout
pinning, executor-profile `auth_mode`, the Remote Credentials settings UI, and
the `agentctl` loopback proxy / backend LLM credential broker.

Per-agent `AgentStateSpec` declarations, CLI config overlays, and copy-flow
boundaries live in
[agent durable state contract](../../agents/system-design/agent-durable-state-contract.md).
Kubernetes `split-v1` PVC mechanics live in
[kubernetes-task-pod.md](kubernetes-task-pod.md). Existing `remote_auth_secrets`
resume handling extends [resume-remote-auth.md](resume-remote-auth.md), and
header containment reuses
[proxy-control-credential-containment.md](proxy-control-credential-containment.md).

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-001` | [Four-plane storage and session pinning](#four-plane-storage-and-session-pinning), [Persistence and garbage collection](#persistence-and-garbage-collection) |
| `REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002` | [Auth mode, binding scope, and migration](#auth-mode-binding-scope-and-migration), [Remote Credentials settings UI](#remote-credentials-settings-ui) |
| `AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.7` | [Kubernetes auth setup](#kubernetes-auth-setup) |
| `REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003` | [Offline-capable loopback proxy (`llm_proxy.v1`)](#offline-capable-loopback-proxy-llm_proxyv1), [Failure and recovery](#failure-and-recovery), [Security and data classification](#security-and-data-classification), [Observability and capacity bounds](#observability-and-capacity-bounds) |
| `REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-004` | [Sanctioned enterprise token minting](#sanctioned-enterprise-token-minting) |

## Components and responsibilities

- **Lifecycle storage & session pinning (`internal/agent/runtime/lifecycle/`):**
  Persists per-session `state_layout`, resolves `AgentStateSpec` against
  executor storage capability, and builds per-session env/mounts for Kubernetes,
  Docker, Remote Docker, Sprites, and SSH.
- **Executor profile auth policy (`internal/agent/runtime/lifecycle/`,
  `internal/executors/`, `internal/agent/remoteauth/`):** Stores and migrates
  `auth_mode` (`managed` | `executor`), isolates managed Git `GH_TOKEN` from
  `copilot-acp`, and updates remote-auth admission.
- **Admin-only secret-use handles (`internal/secrets/`):** Extends `ScopeGlobal`
  and `ScopeWorkspace` bindings with handle references usable by the backend
  broker under Mechanism A without granting raw secret reveal to workspace
  members.
- **Remote Credentials UI (`apps/web/components/settings/profile-edit/`):**
  Adds the `auth_mode` selector and responsive desktop/mobile state handling to
  `RemoteCredentialsCard`, profile serialization, and all 7 locale bundles plus
  `pseudo`.
- **`agentctl` loopback proxy (`apps/backend/internal/agentctl/`):**
  Advertises `llm_proxy.v1`, binds `127.0.0.1:0` (or `0600` UDS where
  supported), validates 32-byte per-process nonces, strips inbound auth headers,
  and routes outbound traffic via Mode A1/A1-static direct HTTPS egress or
  opt-in Mode A2 control-channel hairpin.
- **Backend LLM credential broker (`internal/agent/llmproxy/`):** Authorizes
  requests against canonical `TaskSessionState` and `credential_generation`,
  owns the server-defined upstream route table, pushes/rotates RAM credentials
  over the control channel, hosts Mode A2 stream termination, and runs
  serialized enterprise token minting/refresh coordinators.

## Four-plane storage and session pinning

| Plane | Durable? | Visible to `/workspace` & companions? | K8s `split-v1` | K8s legacy / `existing_claim` | Docker / Remote Docker | Sprites | SSH (`managed`) | SSH (`executor`) |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| **Workspace** | Yes | Yes | PVC `subPath: workspace` -> `/workspace` | PVC root -> `/workspace` | Bind/volume -> `/workspace` | `/workspace` | `<workdir_root>/<task>` | `<workdir_root>/<task>` |
| **Runtime / Cache** | No | No | `emptyDir` -> `/opt/kandev` | `/opt/kandev` | Container FS / cache vol | `/opt/kandev` | `~/.kandev/bin` | `~/.kandev/bin` |
| **Durable State** | Yes | No | PVC `subPath: state` -> `/var/lib/kandev` | Unavailable | Private state volume -> `/var/lib/kandev/sessions` | `/var/lib/kandev` | `~/.kandev/state/<task>/<hash>` | Remote `$HOME` (untouched) |
| **Ephemeral Auth** | No | No | RAM `emptyDir` -> `/run/kandev` | `/run/kandev` | Tmpfs / RAM env | `/dev/shm/kandev` / RAM | RAM env / tmpfs | Remote `$HOME` (untouched) |

- **Session hash:** `<hash> = hex(sha256(SessionID)[:16])`, stable across
  Stop/Resume, idle parking wakeup, and Pod/container replacement.
- **Per-session pinning:** `state_layout` is recorded on the session row at
  first native creation (`legacy_home`, `legacy_docker_host_dir`,
  `ephemeral_home_only`, or `durable_state_v1`). Pre-existing sessions keep
  their recorded paths through native resume. Docker keeps the existing host
  bind or container session directory. SSH and Sprites keep their original
  remote home. Existing Kubernetes sessions keep their tmpfs home or their
  recorded Phase 1A durable home.

## Auth mode, binding scope, and migration

- **Storage.** The executor profile API and the stored profile use
  `config.auth_mode`. A supplied value must be exactly `managed` or
  `executor`. The parent Kubernetes executor's `config.auth_mode` selects
  cluster access independently. The launch resolves agent auth from the
  authorized profile and carries it separately from cluster access.
- **Defaults & migration:**
  - Newly created `k8s`, `local_docker`, `remote_docker`, `sprites`: default
    `managed`.
  - Newly created `ssh`: explicit choice defaulting to `executor` unless the
    user selects a managed method.
  - Existing profiles without `auth_mode`: resolve to `managed` whenever
    `remote_credentials`, `remote_auth_secrets`, or profile-scoped agent auth
    env vars are present. Without a selection, use the same defaults as new
    profiles of those executor types.
- **Implicit mode.** A missing key stays implicit. The selected agent can
  supply profile environment credentials that are unknown when the executor
  profile is saved. An omitted mode on update preserves the saved choice.
  Pre-existing profiles with omitted `auth_mode` preserve ambient container,
  PodTemplate, or host provider environment until `auth_mode` is explicitly set.
- **Provider environment.** In explicit `managed` mode, clear inherited
  provider keys declared by the selected agent before applying its resolved
  credentials.
  For conflicting provider literals from the two profiles, the agent profile
  takes precedence. Differing secret identities and mixed secret and literal
  bindings still fail closed. All other environment precedence follows the
  [general resolver](executor-profile-env-precedence-01.md).
- **Scopes (`internal/secrets/models.go`):** `global` (`ScopeGlobal`, per-user)
  and `workspace` (`ScopeWorkspace`, workspace-scoped); `org` deferred until
  multi-tenancy ships. Admin-only secret-use handles withhold raw reveal under
  Mode A2. Existing method-to-secret-ID selections use the stored secret's
  scope. A Workspace selection requires access to the secret in the task's
  authorized workspace. General profile environment references keep their
  Global scope.
- **Proxy routes.** `proxy_upstream_url` is reserved for validation at profile
  save and launch. Only the server route registry can supply an upstream, and
  administrators control that registry. Return forbidden at save for a
  non-admin override and `PROVIDER_MISCONFIGURED` at launch. An admin-supplied
  profile URL also fails validation while a server route is required.
  The existing OpenAI-compatible agent profile endpoint is a separate contract.
- **Subprocess isolation in `executor` mode:** Skip `UploadCredentialFiles`,
  skip auth `SetupScript`, skip `$HOME` relocation, omit provider auth env vars,
  strip managed Git `GH_TOKEN` from `copilot-acp`'s environment, and skip local
  Antigravity credential stripping. Use the existing OpenCode v2
  destination-owned behavior and skip controller export. Keep the existing
  state-layout compatibility checks for sessions with native state.

### Kubernetes auth setup

Fresh Pod bootstrap and shared agentctl instance creation call
`materializeKubernetesCredentials` after writing the session auth environment.
The setup exec checks the Pod UID and targets the main container. It sets
`HOME` to the session home and sources that session's auth file before the
script runs.

The live client opens streams for non-nil I/O fields. Kubernetes requires
at least one of stdin, stdout, or stderr for `pods/exec`.
[Kubernetes stream validation](https://github.com/kubernetes/kubernetes/blob/v1.35.5/staging/src/k8s.io/kubelet/pkg/cri/streaming/remotecommand/httpstream.go#L45-L65)

Use `io.Discard` for stdout and stderr to drain script output without logging
it. Leave stdin and TTY disabled. If exec fails, log the method ID and sanitized
error, then continue credential materialization.

## Remote Credentials settings UI

`RemoteCredentialsCard`
(`apps/web/components/settings/profile-edit/remote-credentials-card.tsx`) adds a
profile-level **Authentication mode** control above the credential accordion:

- **Desktop:** Segmented radio group (`Kandev managed` / `Use remote host
  credentials`) inside the card header/top section. Switching to `executor`
  hides agent credential upload/secret rows, retains Git identity controls if
  applicable, and shows a concise status notice explaining that remote host
  logins and dotfiles will be reused untouched.
- **Mobile (`mobile-parity`):** Stacked full-width radio cards (minimum 44px
  touch target height) with concise 1-line descriptions, avoiding horizontal
  squeezing or overflow.
- **Dirty tracking & save:** `hasRemoteCredentialsChanges`,
  `serialize-executor-config.ts`, `build-create-profile-config.ts`, and
  `executor-profile-baselines.ts` track `auth_mode` cleanly alongside existing
  fields. All new strings go into `apps/web/src/locales/{en,ja,ko,pt-pt,zh-cn,zh-hk,zh-tw}/executors.json`
  plus regenerated `pseudo` with zero em-dashes.

## Offline-capable loopback proxy (`llm_proxy.v1`)

1. **Capability handshake:** Backend checks `llm_proxy.v1` in `agentctl`'s
   advertised capabilities. If Mechanism A is required and `llm_proxy.v1` is
   missing, launch fails closed with upgrade guidance.
2. **Two-hop auth:**
   - **Hop 1 (Agent -> `agentctl`):** `agentctl` binds `127.0.0.1:0` (or `0600`
     Unix socket where supported), generates a 32-byte random per-process
     nonce, and injects `baseUrl = http://127.0.0.1:<port>/<route>` plus the
     nonce via the agent's `ProxyAdapterSpec`. Valid for the subprocess
     lifetime; never expires on backend restart.
   - **Hop 2 (`agentctl` -> Backend Broker):** Uses the authenticated control
     channel + `(session_id, execution_id, harness_generation)`. Broker checks
     canonical `TaskSessionState` (`STARTING` | `RUNNING` | `WAITING_FOR_INPUT`),
     `task.archived_at == nil`, and matching `credential_generation`. Resuming
     a terminal session transitions to `STARTING` under the resume lock before
     issuing credentials.
3. **Delivery modes (direct egress primary, hairpin opt-in):**
   - **Mode A1 (Primary — Minted Short-Lived Token):** Backend pushes
     short-lived upstream tokens into `agentctl` RAM and proactively refreshes
     before expiry. `agentctl` egresses directly over HTTPS.
   - **Mode A1-static (Primary default for static API keys):** Backend pushes
     the static API key over the authenticated control channel into `agentctl`
     RAM only (never on disk, PVC, Pod spec, ConfigMap, or agent env).
     `agentctl` egresses directly over HTTPS to the server-defined upstream,
     keeping active turns running offline during Kandev host restarts or
     maintenance while `agentctl` buffers turn events in `delivery.bbolt`. On
     reconnect, Kandev can hot-rotate or revoke the RAM credential immediately.
   - **Mode A2 (Explicit Opt-In — Control-Channel Hairpin):** Enabled when
     policy forbids upstream keys in sandbox RAM (e.g., admin-bound workspace
     secrets with raw reveal withheld, or air-gapped sandboxes). `agentctl`
     forwards HTTP/SSE/WS requests over the authenticated control channel;
     backend attaches the upstream key and streams to the server-defined
     upstream.
4. **Routing & header containment:** Server owns the immutable route map
   (`/openai`, `/anthropic`, `/gemini`, `/gateway/<admin-id>`). `agentctl`
   validates the local nonce, strips inbound `Authorization`, `x-api-key`, and
   `x-goog-api-key`, and never follows cross-host redirects automatically.

### Control transport

The control listener exposes capability discovery at `GET /identity` before
authentication. LLM proxy operations require positive instance control
authentication and the exact execution binding. Tokenless requests and
`X-Instance-ID` alone cannot authorize a binding or stream.

The backend sends binding updates through its existing instance client. For
Mode A2, that client opens a dedicated authenticated WebSocket through the
executor transport. The helper opens inference streams over that connection
in the reverse direction. Control authentication captures the invalidation
signal for the socket. Provider traffic stays off `/api/v1/agent/stream` and
out of `delivery.bbolt`.

## Sanctioned enterprise token minting

- **AWS Bedrock STS:** Backend assumes configured IAM role with session-scoped
  tags/policy and pushes temporary STS credentials into `agentctl` RAM (Mode A1).
- **GCP Vertex OIDC / Workload Identity:** Backend mints short-lived OAuth2
  access tokens scoped to Vertex AI and pushes them into `agentctl` RAM (Mode A1).
- **Enterprise LLM gateways (LiteLLM / Portkey / Azure OpenAI):** Backend mints
  or leases per-session virtual keys/tokens with session TTL and budget caps
  (Mode A1).
- **Serialized refresh coordinator:** Single-flight per-binding mutex/DB lease
  on the backend serializes rotating refresh tokens (such as GitHub Copilot
  user-to-server 8h tokens) so concurrent sandboxes never invalidate each
  other. Non-session consumers (`costs/subscription-usage`, utility probes)
  read from this same broker layer.
- **Copilot App grant:** A dedicated GitHub App user-to-server grant is stored
  as one encrypted canonical `github:copilot:grant:` record keyed by verified
  issuer, App client, and GitHub user. `POST /api/v1/github/copilot/grants`
  verifies the token with GitHub before storing it; a second owner or workspace
  cannot alias the same rotating grant. `DELETE
  /api/v1/github/copilot/grants/:id` revokes it. The selected grant reference
  is a saved-profile input extracted before generic environment resolution.
  Resolution uses the authenticated actor captured at launch admission, fails
  closed for background launches without one, and revalidates the exact
  execution and startup attempt after the flight. Rotation stages and verifies a
  pending candidate, releases only the current committed revision, and records a
  rejected revision so explicit Resume rotates before loading the native
  conversation. Explicit `executor` mode performs no lookup and strips the
  selector. Authorized saved-profile host probes use the same resolver with a
  server-authorized workspace and a revision-scoped capability cache.

## Failure and recovery

| Condition | Behavior |
| --- | --- |
| Binding revoked, deleted, or upstream token expired | Broker returns structured `401` (`auth_required`), routed through `session-authentication-recovery.md` without clearing native conversation ID or falling back to ambient/host credentials. |
| Kandev host restarts or enters maintenance during active turn | Hop 1 nonce stays valid (no `401`). Mode A1 continues until token TTL; Mode A1-static continues uninterrupted over direct HTTPS while buffering events in `delivery.bbolt`, reconciling on reconnect. Mode A2 streams terminate as a retryable `503`/transport error (never `401`), preserving native conversation state. |
| Legacy `agentctl` lacks `llm_proxy.v1` | Fail closed with upgrade guidance when Mechanism A is required; never write raw keys to disk. |
| `executor` mode on unauthenticated remote host | Provider returns its normal auth error; Kandev never copies host credentials. |
| No durable state plane (`existing_claim`, legacy PVC, `empty_dir`) | Remains `ephemeral_home_only`; Pod replacement surfaces `native_state_missing` + `continue_from_history`. |
| Non-admin profile supplies custom upstream URL | Rejected at save and launch (`PROVIDER_MISCONFIGURED` / forbidden). |

## Persistence and garbage collection

- **Session deletion:** After the backend commits deletion, remove the exact
  `<hash>` directory if compute is reachable. On compute start or reconcile,
  `agentctl` sweeps orphaned children of `/var/lib/kandev/sessions/` or the
  managed SSH task state root. The backend supplies every non-deleted session
  in that storage scope. The set includes `COMPLETED`, `FAILED`, `CANCELLED`,
  `CREATED`, `IDLE`, `STARTING`, `RUNNING`, and `WAITING_FOR_INPUT`. The sweep
  requires a complete, current set and verified ownership of the state root.
  The mount-boundary checks and `RemoveAll` are not atomic, so a mount created
  inside an orphan between the final check and removal is an accepted bounded
  TOCTOU window contained by the authenticated, owner-scoped root.
- **Delivery journals:** `split-v1` journals live at
  `/var/lib/kandev/agentctl-journals/<ownerID>/delivery.bbolt`, outside the
  per-session `<hash>` directories. `agentctl` owns journal creation and removes
  an owner directory only when that owner is permanently deleted and absent from
  the authoritative set; ordinary Stop and idle parking retain it for replay.
  Task archive/delete removes the entire managed state plane. The per-session
  `<hash>` sweep does not cover journals.
- **Idle runtime parking:** Preserves the pinned `<hash>` directory across
  process stop and wakeup. Mechanism A uses a fresh nonce per process as defined
  in the [loopback proxy contract](#offline-capable-loopback-proxy-llm_proxyv1).
- **Task archive/delete:** Terminal task cleanup deletes the managed PVC
  (Kubernetes), Docker state dir (preserving destructive-stop semantics while
  keeping ordinary Stop non-destructive), or Sprite/SSH task state directory.
- **Docker accounting:** Include the private state mount in Docker storage
  reporting. The [Docker storage bounds](docker-storage-bounds.md) for `/tmp`
  and logs still apply independently.

## Security and data classification

- **Tier 0 (Master Credentials):** Stored only in `internal/secrets`; never
  persisted to sandboxes. Strictly absent from sandbox RAM under Mode A2.
- **Tier 1 (Ephemeral Runtime Auth):** Local proxy nonces, Mode A1 short-lived
  upstream tokens (exfiltratable within short TTL by same-UID processes),
  Mode A1-static RAM-held static keys (off disk and out of agent env, but
  readable via same-UID `agentctl` memory inspection), Mechanism B env keys,
  Mechanism C `/run/kandev` tmpfs files. Destroyed on exit/stop/revoke.
- **Tier 2 (Sensitive Durable Session State):** Rollouts, transcripts, SQLite
  indexes, and qualified MCP configs / `PortableConfig` bundles at
  `/var/lib/kandev/sessions/<hash>` (`0700`/`0600`), plus `agentctl` delivery
  journals at `/var/lib/kandev/agentctl-journals/<ownerID>/delivery.bbolt`,
  outside `/workspace`. Tier 0 master credentials and OAuth refresh tokens never
  enter either path. Agent qualification must exclude or keep CLI-managed MCP
  OAuth stores ephemeral before opting into durable state; Phase 1A qualifies
  only `codex-acp` `config.toml` for API-key/gateway delivery. `PortableConfig`
  bundles are non-auth user config; operators must not embed raw secrets, and
  credential-bearing artifacts are excluded from durable state.

## Observability and capacity bounds

- **Bounds (Mode A2 hairpin and proxy):** Per-session concurrent stream limit,
  bounded header/request-body sizes, unbuffered SSE flush, explicit
  dial/header/idle timeouts, and context cancellation on session stop.
- **Metrics (`docs/agent-observability.md`):** Bounded-label counters/gauges
  `agent_auth_broker_requests_total{provider,delivery,outcome}`,
  `agent_proxy_active_streams{provider}`, and
  `agent_proxy_stream_bytes_total{provider,direction}` (never include session
  IDs, secret IDs, URLs, or error text in metric labels).

## Related decisions

- [Cross-executor agent storage, auth modes, and offline-capable LLM proxy](../../../decisions/2026-11-30-agent-remote-credential-architecture.md)
- [Split managed PVC storage layout](../../../decisions/2026-11-30-kubernetes-split-pvc-storage.md)
