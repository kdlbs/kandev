---
status: draft
system: executors
created: 2026-11-30
owners:
  - kandev
---

# Remote Agent Credentials and Storage Requirements

## Overview

Remote executors (`k8s`, `local_docker`, `remote_docker`, `sprites`, `ssh`, and
remote executor plugins) currently diverge in how they store native agent state,
supply credentials, and handle bring-your-own remote environments. The
`executors` system owns remote storage planes, per-session state-layout pinning,
executor-profile credential modes, the Remote Credentials settings experience,
and the `agentctl` loopback credential proxy and backend broker.

Per-agent state-directory declarations and CLI-specific config overlays belong
to the [agents system](../../agents/README.md).

## Terminology

- **Four-plane storage:** Separation of remote filesystem paths into Workspace
  (`/workspace`), Runtime/Cache (`/opt/kandev`), Durable State
  (`/var/lib/kandev`), and Ephemeral Auth (`/run/kandev` or RAM).
- **Auth mode (`managed` | `executor`):** Executor-profile setting selecting
  whether Kandev manages agent credentials or the remote environment uses its
  own existing logins.
- **Mode A1 (Direct Egress — Minted Token):** `agentctl` loopback proxy holds a
  short-lived, narrowly scoped upstream token in RAM and egresses directly over
  HTTPS.
- **Mode A1-static (Direct Egress — RAM-Held Static Key):** Default Mechanism A
  path for static API keys where `agentctl` holds the key in RAM only and
  egresses directly over HTTPS so turns survive Kandev restarts/maintenance
  offline.
- **Mode A2 (Control-Channel Hairpin):** Explicit opt-in where static master
  keys never leave the Kandev backend and LLM traffic streams over the
  authenticated `agentctl` control channel.

## Requirements

### REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-001: Four-plane storage, per-session pinning, and state lifecycle

**Intent:** Provide a uniform, private durable state plane across remote
executors without breaking existing native sessions or leaking orphaned state.

#### Acceptance criteria

- **AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-001.1:** Remote executors (`k8s`
  `split-v1`, `local_docker`, `remote_docker`, `sprites`, and `managed` `ssh`)
  shall expose a private durable state plane outside `/workspace` using
  `<hash> = hex(sha256(SessionID)[:16])` for per-session subdirectories and an
  ephemeral auth plane for short-lived runtime credentials.
- **AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-001.2:** Every session shall persist
  its resolved `state_layout` at first native creation. A session shall reuse
  its original native state location on resume, including after stop, idle
  parking, or a terminal session state. The pin lasts until session deletion
  or terminal cleanup of the task.
- **AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-001.3:** On compute start and
  reconciliation, `agentctl` shall remove orphaned `<hash>` directories from
  the private session state root. The backend shall supply the set of all
  non-deleted sessions that own state there, including resumable terminal
  sessions. Session deletion shall remove the corresponding directory if
  compute is reachable. Terminal task cleanup shall remove all task durable
  state. Docker shall retain its destructive-stop semantics and report durable
  state bytes in storage accounting.
- **AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-001.4:** When an idle-parked session
  ([idle runtime parking](idle-runtime-parking.md)) wakes on focus or prompt,
  it shall reattach to the same `<hash>` durable state directory.
- **AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-001.5:** Durable state directories
  shall be created with private permissions (`0700`/`0600`) outside
  `/workspace`, and neither resolved secret values nor proxy tokens shall be
  persisted in `executors_running` metadata, workload snapshots, or logs.

### REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002: Unified `managed` vs `executor` auth mode, binding scopes, and settings UI

**Intent:** Give users explicit control over Kandev-managed credentials versus
bring-your-own remote logins with non-breaking migration and desktop/mobile UI
parity.

#### Acceptance criteria

- **AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.1:** Executor profiles shall
  store `auth_mode` (`managed` | `executor`). In `executor` mode, Kandev shall
  not upload auth files, run auth `SetupScript`s, relocate remote `$HOME`, or
  inject shadowing provider env vars; managed Git `GH_TOKEN` shall be isolated
  from `copilot-acp` subprocesses, and local-personal Antigravity env stripping
  shall not run.
- **AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.2:** Secret binding scopes in
  `managed` mode shall align with `internal/secrets` (`global` = `ScopeGlobal`,
  `workspace` = `ScopeWorkspace`; `org` deferred until multi-tenancy lands).
  Admin-only secret-use handles shall allow workspace members to run with
  admin-bound credentials without raw secret reveal only through Mode A2;
  Mode A1-static keeps the key in sandbox memory and does not satisfy that
  no-raw-key-exposure requirement. Non-admin profiles shall be rejected at save
  and launch if they attempt to specify an arbitrary proxy upstream URL.
- **AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.3:** If a profile lacks an
  explicit mode, selected credential files, secret bindings, or profile
  environment credentials for the agent shall select `managed`.
  Otherwise, both new and existing `ssh` profiles shall default to
  `executor`, and `k8s`, `local_docker`, `remote_docker`, and `sprites`
  profiles shall default to `managed`. New `ssh` profiles shall present this
  default as an explicit choice.
- **AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.4:** Remote authentication
  admission (`remote-auth-admission.md`) shall treat `executor` mode as
  satisfied without requiring controller-side secret proof, while preserving
  fail-closed admission for `managed` mode. If an `executor`-mode host is not
  logged in, the agent shall surface the provider's normal authentication error
  without Kandev copying host credentials.
- **AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.5:** The Remote Credentials
  settings card shall present the `auth_mode` selector (`managed` vs
  `executor`), explain `executor` mode clearly when selected without showing
  misleading upload controls, support full keyboard navigation and touch
  targets across desktop and phone layouts (`mobile-parity`), and localize all
  user-facing strings across all 7 locales (`en`, `ja`, `ko`, `pt-pt`, `zh-cn`,
  `zh-hk`, `zh-tw`) plus regenerated `pseudo` with zero Unicode em-dashes.
- **AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.6:** Public documentation under
  `docs/public/**` shall document `split-v1` durable state, `managed` vs
  `executor` auth mode, and remote credential copy/offline behavior.
- **AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.7:** When Kubernetes provisions
  managed agent auth, it shall run each declared environment auth setup script
  whose variable has a non-empty resolved value. Each script shall run in the
  main container with the session's home and credential environment.

### REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003: Offline-capable two-hop `agentctl` loopback proxy (`llm_proxy.v1`)

**Intent:** Deliver managed LLM credentials off disk and out of agent
environments while allowing remote agents to keep running offline across Kandev
host restarts and maintenance windows.

#### Acceptance criteria

- **AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.1:** `agentctl` and the backend
  shall negotiate the `llm_proxy.v1` capability. When Mechanism A is required
  and a legacy `agentctl` lacks `llm_proxy.v1`, launch shall fail closed with
  upgrade guidance and shall never silently downgrade to writing raw API keys
  onto disk.
- **AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.2:** Proxy authentication shall
  use two decoupled hops: a per-process 32-byte random local nonce (Hop 1,
  Agent -> `agentctl`, valid for the subprocess lifetime) and the authenticated
  `agentctl` control channel carrying `(session_id, execution_id,
  harness_generation)` (Hop 2, `agentctl` -> Backend).
- **AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.3:** Direct egress (Mode A1 for
  short-lived minted tokens and Mode A1-static for RAM-held static API keys)
  shall be the primary Mechanism A path. During a Kandev host restart or
  maintenance outage, Hop 1 shall never return `401`; active Mode A1 turns
  shall continue until token TTL and Mode A1-static turns shall continue
  uninterrupted over direct HTTPS while buffering events in `delivery.bbolt`,
  reconciling refreshed/rotated credentials on reconnect.
- **AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.4:** Operators and workspaces may
  explicitly opt into Mode A2 (control-channel hairpin) so static master API
  keys never enter sandbox memory or when sandboxes lack direct provider
  egress. On backend restart, in-flight Mode A2 streams shall surface as a
  retryable `503`/transport error (never `401`) while preserving native
  conversation state.
- **AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.5:** The proxy shall route only
  to server-defined upstream mappings (preventing SSRF and host redirection),
  strip inbound `Authorization` / `x-api-key` / `x-goog-api-key` headers
  (`proxy-control-credential-containment.md`), support SSE and WebSocket
  framing, enforce per-session concurrency, body-size, and timeout bounds, and
  emit bounded-label `agent_auth_broker_*` and `agent_proxy_*` metrics without
  logging payloads or secrets.
- **AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.6:** Broker authorization shall
  permit only sessions in canonical `TaskSessionState` `STARTING`, `RUNNING`,
  or `WAITING_FOR_INPUT` whose owning task has `archived_at == nil` and whose
  `credential_generation` matches; `CREATED`, `IDLE`, `COMPLETED`, `FAILED`,
  `CANCELLED`, and archived tasks shall be denied. Resuming a terminal session
  shall transition it to `STARTING` under the resume lock before credential
  issuance. Revoked or expired bindings shall return structured `401`
  (`auth_required`) routed through `session-authentication-recovery.md` without
  clearing native conversation IDs.
- **AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.7:** Mechanism A proxy adapters
  shall wire Codex (`authenticate(gateway)`), Claude Code (`ANTHROPIC_BASE_URL`
  origin-only + `ANTHROPIC_AUTH_TOKEN`), OpenCode (ephemeral `OPENCODE_CONFIG`),
  and OMP (ephemeral `models.yml` with indirect env var reference).

### REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-004: Sanctioned enterprise token minting and centralized refresh

**Intent:** Replace long-lived static credentials with short-lived, narrowly
scoped upstream tokens and serialized refresh for sanctioned enterprise
providers.

#### Acceptance criteria

- **AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-004.1:** The backend broker shall
  mint and proactively refresh short-lived upstream tokens (Mode A1 direct
  egress) for AWS Bedrock STS, GCP Vertex OIDC/Workload Identity, and
  enterprise LLM gateway virtual keys, hot-swapping them in `agentctl` RAM
  without restarting running agents.
- **AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-004.2:** Rotating upstream refresh
  tokens (including sanctioned GitHub Copilot user-to-server OAuth delegation
  or qualified org App tokens) shall refresh through a centralized serialized
  backend coordinator so concurrent sandboxes never race on token rotation.
- **AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-004.3:** Non-session credential
  consumers (`costs/subscription-usage`, utility probes) shall read credentials
  through the backend broker/secret store rather than reading sandbox state;
  native CLI update checks shall remain credential-free.

## Out of scope

- Central proxying or refresh of consumer subscription OAuth (ChatGPT Plus/Pro,
  Claude Pro/Max, Google personal Antigravity).
- Organization-wide `ScopeOrg` secrets (deferred until multi-tenancy lands).
- Cross-task Kubernetes pod pooling or changing task trust boundaries.
