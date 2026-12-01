# ADR-2026-11-30-agent-remote-credential-architecture: Cross-Executor Agent Storage, Auth Modes, and Offline-Capable LLM Proxy

**Status:** proposed
**Date:** 2026-11-30
**Area:** backend, security, protocol, infra

## Context

Kandev runs ~30 agents across five remote executor families (`k8s`,
`local_docker`, `remote_docker`, `sprites`, `ssh`) plus remote executor plugins.
Currently, each executor places uploaded credentials and native agent state in
different locations (RAM tmpfs on Kubernetes, host disk on local Docker, remote
user `$HOME` on SSH and Sprites), and credential policy mixes bring-your-own
remote logins with Kandev-managed credential delivery.

Three additional constraints govern any long-term solution:

1. **Offline continuity across Kandev host restarts and maintenance:** Remote
   agents running under `agentctl` already survive backend restarts and buffer
   events in `delivery.bbolt`. Credential delivery must allow active remote
   turns to keep calling LLM providers while the Kandev host is restarting or
   temporarily offline, without returning `401` to frozen agent subprocess
   environments.
2. **Existing native sessions and remote profiles:** Moving agent state paths or
   defaulting remote profiles to a new auth mode must not strand active native
   conversation IDs or silently break configured SSH and Sprites profiles.
3. **Provider Terms-of-Service boundary:** Centrally refreshing and proxying
   consumer subscription OAuth (ChatGPT Plus/Pro, Claude Pro/Max, Google
   personal Antigravity) creates provider ToS and account-suspension risk.

## Decision

Standardize remote agent authentication and state handling around five durable
contracts:

1. **Four-plane logical storage model with per-session layout pinning:**
   - Every remote executor maps four logical planes: Workspace (`/workspace`),
     Runtime/Cache (`/opt/kandev`), Durable State (`/var/lib/kandev`, private
     and outside `/workspace`), and Ephemeral Auth (`/run/kandev` or in-memory).
   - Session state directories use `<hash> = hex(sha256(SessionID)[:16])`.
   - Each session pins its `state_layout` at first native creation so existing
     sessions keep their historical paths until they end, while new sessions
     adopt the durable state plane when qualified.
   - `agentctl` reconciles `/var/lib/kandev/sessions/` against the backend's
     live session set on compute start/reconcile to garbage-collect orphaned
     state directories.
2. **Declarative agent state contract (`AgentStateSpec`):**
   - Agents opt into durable state separation and proxy adapters through a
     declarative `AgentStateSpec` owned by the `agents` system.
   - Undeclared agents default to `ephemeral_home_only` and retain their
     existing `RemoteAuth()` and `PortableConfig()` behavior unchanged.
   - Each agent's durable-state eligibility is gated on qualification at or
     above its declared minimum CLI version, proving upstream master credentials
     are not written to the durable state directory.
3. **Two-axis credential policy (`auth_mode` + secret binding scope):**
   - Executor profiles store `auth_mode: managed | executor` (aligned with
     `github-authentication-02.md`).
   - `managed` supplies credentials from Kandev and strips conflicting ambient
     provider env vars. `executor` leaves remote `$HOME`, dotfiles, and existing
     logins untouched and isolates managed Git `GH_TOKEN` from `copilot-acp`.
   - Secret scopes align with `internal/secrets` (`global` = `ScopeGlobal`,
     `workspace` = `ScopeWorkspace`; `org` deferred until multi-tenancy lands).
   - Existing profiles migrate without behavior changes: profiles with
     `remote_credentials` or `remote_auth_secrets` resolve to `managed`; SSH
     profiles without them resolve to `executor`.
4. **Offline-capable two-hop `agentctl` loopback proxy (`llm_proxy.v1`):**
   - **Hop 1 (Agent -> `agentctl`):** Per-process 32-byte random local nonce
     bound at agent spawn. Never expires while the subprocess runs, eliminating
     `401` failures caused by frozen process environments across backend
     restarts.
   - **Hop 2 (`agentctl` -> Backend Broker):** Uses the authenticated `agentctl`
     control channel plus `(session_id, execution_id, harness_generation)`
     validated against canonical `TaskSessionState` (`STARTING`, `RUNNING`,
     `WAITING_FOR_INPUT` with non-archived task and matching
     `credential_generation`).
   - **Direct egress is primary for offline continuity:**
     - **Mode A1 (preferred):** Backend mints and proactively refreshes
       short-lived, narrowly scoped upstream tokens (AWS Bedrock STS, GCP Vertex
       OIDC/Workload Identity, enterprise LLM gateway virtual keys) into
       `agentctl` RAM. `agentctl` egresses directly over HTTPS.
     - **Mode A1-static (default for static API keys):** Backend pushes the
       static API key over the authenticated control channel into `agentctl` RAM
       (never on disk, PVC, Pod spec, ConfigMap, or agent env). `agentctl`
       egresses directly to the server-defined HTTPS upstream, surviving Kandev
       host restarts and maintenance offline while buffering events in
       `delivery.bbolt` and accepting hot key rotation/revocation on reconnect.
   - **Mode A2 (control-channel hairpin) is an explicit opt-in:** Available when
     deployments require zero upstream credentials in sandbox RAM (e.g.,
     admin-bound shared workspace keys with raw reveal withheld, or air-gapped
     sandboxes without direct provider egress). In-flight Mode A2 streams
     terminate as a retryable `503`/transport error (never `401`) on backend
     restart while preserving native conversation state.
   - Server-defined upstream route tables only; non-admin profiles can never
     supply arbitrary upstream base URLs. Inbound auth headers are stripped
     before forwarding.
5. **Consumer subscription OAuth boundary:**
   - Central token minting, refresh coordinators, and LLM proxying apply only to
     sanctioned API keys, enterprise LLM gateways, cloud IAM short-lived tokens,
     and sanctioned GitHub App/OAuth delegation.
   - Consumer subscription OAuth logins (ChatGPT Plus/Pro via `~/.codex/auth.json`
     copy, Claude Pro/Max via `CLAUDE_CODE_OAUTH_TOKEN` `SetupScript`, Google
     personal Antigravity) stay on vendor CLI flows or ephemeral `/run/kandev`
     tmpfs copy without central Kandev OAuth proxying.

## Consequences

- Remote agents using Mechanism A direct egress (Mode A1 / Mode A1-static) keep
  running through Kandev backend restarts and maintenance windows with zero
  credentials persisted on disk or PVCs.
- Security exposure is stated honestly by mode: Mode A1 tokens are Tier 1
  (exfiltratable within short TTL by same-UID processes), Mode A1-static keeps
  keys off disk and out of agent env but allows same-UID `agentctl` memory
  inspection, and only Mode A2 guarantees zero upstream key material inside the
  sandbox.
- Legacy `agentctl` binaries lacking `llm_proxy.v1` fail closed with upgrade
  guidance when Mechanism A is required rather than downgrading to disk keys.
- Delivering this architecture in five incremental phases lets Issue #5590 ship
  first (Phase 1A) on the permanent `AgentStateSpec` + `split-v1` foundation
  without throwaway stopgaps.

## Alternatives Considered

- **Defaulting static API keys to Mode A2 backend hairpin:** rejected as the
  default because every LLM turn would fail whenever the Kandev host restarts or
  undergoes maintenance, contradicting `agentctl`'s offline survival design and
  forcing all LLM streaming bandwidth through the Kandev control server. Kept as
  an explicit opt-in for strict zero-key-in-sandbox or air-gapped deployments.
- **Passing a short-lived backend lease directly in agent process env:**
  rejected because subprocess env is frozen at spawn, causing `401` errors after
  TTL expiry or backend restart without restarting the agent process.
- **Centralizing consumer subscription OAuth refresh in Kandev:** rejected due
  to provider ToS and account-suspension risk.
- **Hardcoding Codex paths in Kubernetes lifecycle without `AgentStateSpec`:**
  rejected as a stopgap that would have to be replaced in Phase 1B.
