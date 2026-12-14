---
status: draft
system: agents
requirements:
  - REQ-AGENTS-DURABLE-STATE-001
---

# Agent Durable State Contract System Design

## Purpose and boundaries

The `agents` system owns per-agent state declarations, CLI-specific auth-store
controls, and adapter hooks for `agentctl`'s loopback proxy. It extends
`agents.Agent.RemoteAuth()` and `agents.PortableConfigAgent` without moving
executor storage or credential-broker ownership into `agents`.

Executor-side storage planes, per-session layout pinning, `auth_mode`, and
`llm_proxy.v1` transport live in
[remote agent credentials](../../executors/system-design/remote-agent-credentials.md).
Remote auth catalog admission remains in
[remote-auth-admission.md](remote-auth-admission.md).

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-AGENTS-DURABLE-STATE-001` (`AC-.1`..`.6`) | [Components and responsibilities](#components-and-responsibilities), [Data and contracts](#data-and-contracts), [Per-agent contract matrix](#per-agent-contract-matrix), [User subscription copy flows](#user-subscription-copy-flows) |

## Components and responsibilities

- **`internal/agent/agents` (`StateSpecAgent` optional interface):** Implemented
  only by agents qualified for durable state separation or proxy routing. All
  other agents (~23 of ~30) automatically fall back to `ephemeral_home_only`
  with unchanged `RemoteAuth()` and `PortableConfig()` behavior.
- **`internal/agent/agents/codex_acp.go`:** First `StateSpecAgent` implementer
  (Phase 1A). Supplies `CODEX_HOME` durable-state rules, safe TOML merge for
  `cli_auth_credentials_store = "ephemeral"`, and ACP `authenticate(gateway)`
  proxy hook (`internal/common/acpprovider`).
- **Additional primary agent adapters (Phases 1B and 3):** `codex_app_server.go`,
  `claude_acp.go`, `copilot_acp.go`, `cursor_acp.go`, `opencode_acp.go`,
  `omp_acp.go`, `antigravity_acp.go`.
- **`internal/orchestrator/task_operations.go` (`resolveDynamicLaunchExecution`):**
  Selects the concrete execution profile before launch. The lifecycle resolver
  uses that profile's agent for state and credentials. `dynamic.go` declares
  neither contract.
- **`internal/agent/remoteauth` (`catalog.go`, `admission.go`):** Consumes
  `AgentStateSpec` metadata alongside `RemoteAuth()` to report whether a given
  `(agent, auth_mode, delivery)` selection qualifies for durable state.

## Data and contracts

```go
type StatePolicy string

const (
    StatePolicyEphemeralHomeOnly StatePolicy = "ephemeral_home_only"
    StatePolicyDurableStateRoot  StatePolicy = "durable_state_root"
)

type AgentStateSpec struct {
    // Subdirectory name under /var/lib/kandev/sessions/<hash>/ (e.g., "codex").
    StateSubdir string
    // Env var pointing the CLI at the durable state directory (e.g., "CODEX_HOME").
    StateEnvVar string
    // Config file below StateSubdir that receives the overlay (e.g., "config.toml").
    StateConfigRelPath string
    // Delivery modes under which durable state is qualified safe (no master creds written).
    DurableSafeDeliveries []string
    // Optional config overlay applied safely onto the durable dir (e.g., Codex TOML).
    EphemeralStoreConfig func(existing []byte) ([]byte, error)
    // Managed package identity, when applicable, and inclusive runtime version floor.
    RuntimePackage    string
    MinRuntimeVersion string
    // Independent runtime families under one declaration. OpenCode uses this
    // for its separate V1 and V2 package floors.
    RuntimeVariants []AgentStateRuntimeSpec
    // Adapter environment variable that selects an external CLI binary.
    BinaryOverrideEnvVar string
    // Optional proxy adapter binding (ACP gateway, base URL env, or ephemeral config file).
    ProxyAdapter *AgentProxyAdapterSpec
    // Conflicting env vars cleared in managed mode and never injected/stripped in executor mode.
    ManagedEnvKeys []string
}
```

Resolution rules:

1. If the agent does not implement `StateSpecAgent`, return
   `StatePolicyEphemeralHomeOnly`.
2. If the executor lacks a private durable state plane (legacy K8s PVC,
   `existing_claim`, `empty_dir`), return `StatePolicyEphemeralHomeOnly`.
3. If the operator explicitly overrides `StateEnvVar` (e.g., custom `CODEX_HOME`
   in profile env), respect the override and do not relocate state.
4. If the active delivery is not listed in `DurableSafeDeliveries` (for example
   Codex `.codex/auth.json` upload or Claude `CLAUDE_CODE_OAUTH_TOKEN`
   `SetupScript`), return `StatePolicyEphemeralHomeOnly`.
5. Apply `MinRuntimeVersion` as an inclusive SemVer floor (`>=`). For a managed
   package, use the version selected by the effective launch command. For a
   native binary, observe the binary that the executor will launch. If the
   runtime identity or version is unknown, return `StatePolicyEphemeralHomeOnly`.
6. Never symlink subdirectories such as `$HOME/.codex/sessions` onto a PVC;
   always relocate the CLI's native root env var after confirming credential
   persistence is disabled.

## Per-agent contract matrix

Every claim marked **[Qualify]** requires verification at or above the agent's
declared minimum CLI version before enabling durable state or proxy wiring in
production.

| Agent | Durable State Env / Dir | Safe Durable Deliveries | Proxy Adapter (Phase 3) | `executor` Mode Invariant |
| --- | --- | --- | --- | --- |
| `codex-acp` | `CODEX_HOME=/var/lib/kandev/sessions/<hash>/codex` + `cli_auth_credentials_store = "ephemeral"` | API key, ACP gateway, Mechanism A proxy (**[Qualified]** `@agentclientprotocol/codex-acp@2.12.1` with bundled `codex-cli 0.172.0`; audit `auth.json`; the proxy delivery also audits shell snapshots. A `CODEX_PATH` override disqualifies this route.) | Existing ACP `authenticate(gateway)` (`internal/common/acpprovider`), with the nonce kept in ACP metadata rather than the process environment | Leave `CODEX_HOME`, `OPENAI_API_KEY`, `config.toml`, `auth.json` untouched |
| `codex-app-server` | `CODEX_HOME` + `cli_auth_credentials_store = "ephemeral"` | Gated (**[Qualify]** the native `@openai/codex app-server` launch and resume path independently of ACP) | `OPENAI_BASE_URL` + `OPENAI_API_KEY=<nonce>` | Leave `CODEX_HOME` and auth untouched |
| `claude-acp` | `CLAUDE_CONFIG_DIR=/var/lib/kandev/sessions/<hash>/claude` | Mechanism A proxy (**[Qualified]** `@agentclientprotocol/claude-agent-acp@0.109.0`; `.claude.json` inside `$CLAUDE_CONFIG_DIR` wrote no secret. Direct `ANTHROPIC_API_KEY` and OAuth copy deliveries remain unqualified.) | `ANTHROPIC_BASE_URL=http://127.0.0.1:<port>/anthropic` (origin-only) + `ANTHROPIC_AUTH_TOKEN=<nonce>` | Do not set `CLAUDE_CONFIG_DIR` or `ANTHROPIC_*`; skip `SetupScript` |
| `opencode-acp` (v1 & v2) | `XDG_DATA_HOME=/var/lib/kandev/sessions/<hash>/xdg-data` | Gated: the proxy adapter is qualified, but durable state is not. OpenCode keeps its MCP OAuth store under `XDG_DATA_HOME`, and no qualification run has exercised an MCP OAuth login or an exclusion control. | Ephemeral `/run/kandev` `OPENCODE_CONFIG` with `{env:KANDEV_LLM_PROXY_NONCE}` | Leave `$XDG_DATA_HOME` / `$XDG_CONFIG_HOME` untouched; skip export |
| `copilot-acp` | `COPILOT_HOME` (**[Qualify]** with the `.copilot` store audit) | `COPILOT_GITHUB_TOKEN` (**[Qualify]** no env token writes in the relocated or default store) | Mechanism B (`COPILOT_GITHUB_TOKEN`) + backend serialized refresh coordinator (**[Qualify]** org App and user-to-server tokens) | Omit `COPILOT_GITHUB_TOKEN`; isolate managed Git `GH_TOKEN` from subprocess |
| `cursor-acp` | `CURSOR_CONFIG_DIR` (**[Qualify]** on the remote platform) | `CURSOR_API_KEY` (**[Qualify]** no key cache in the relocated or default `.cursor` store; audit MCP OAuth separately) | Mechanism B (`CURSOR_API_KEY`; HTTP/2 proprietary protocol has no LLM base URL) | Leave `~/.cursor` untouched; omit `CURSOR_API_KEY` / `CURSOR_AUTH_TOKEN` |
| `omp-acp` | `PI_CODING_AGENT_DIR` (**[Qualify]** a worker-side native `omp` runtime; standalone controller evidence does not prove the durable-state worker) | Gated: direct env-key and proxy deliveries are not qualified for remote durable-state executors | Ephemeral `models.yml` with `baseUrl` + `apiKey: KANDEV_LLM_PROXY_NONCE` (no literal secret) | Leave `~/.omp/agent/` untouched; `omp update --check` stays credential-free |
| `antigravity-acp` | Ephemeral by default (API/Vertex **[Qualify]**) | Sanctioned API/Vertex only (**[Qualify]** CLI vs standalone proxy support) | Mechanism A for Gemini/Vertex; vendor OAuth stays Mechanism C ephemeral | Disable local-personal env stripping (`GEMINI_API_KEY`, `GOOGLE_CLOUD_*`, `GOOGLE_APPLICATION_CREDENTIALS`) |
| All other ~23 agents (`pi`, `gemini`, `goose`, `custom-acp`, etc.) | `ephemeral_home_only` | Existing `RemoteAuth()` / `PortableConfig()` preserved | None until explicitly qualified | No credential upload or env injection in `executor` mode |

## User subscription copy flows

- **Codex (`~/.codex/auth.json`):** `codex_acp.go` declares `RemoteAuthMethodFiles`
  for `~/.codex/auth.json`. On launch and Pod replacement, Kandev uploads the
  host file via `UploadCredentialFiles` into ephemeral `/run/kandev` tmpfs
  (`0600`). Because `auth.json` lives inside `CODEX_HOME`, sessions using this
  method remain `ephemeral_home_only` and recover across Pod replacement via
  `continue_from_history`. Concurrent host/sandbox refreshes of a rotating
  refresh token can trigger `auth_required`.
- **Claude Code (`claude setup-token` -> `CLAUDE_CODE_OAUTH_TOKEN`):** Because
  macOS stores Claude OAuth tokens in Keychain rather than a portable file, the
  user runs `claude setup-token` locally and saves the token as a Kandev secret.
  On launch and Pod replacement, Kandev delivers `CLAUDE_CODE_OAUTH_TOKEN` and
  runs `SetupScript` (`claude_acp.go`) to write `.credentials.json` and
  `.claude.json` inside ephemeral `/run/kandev` tmpfs. Because `.credentials.json`
  lands inside `$CLAUDE_CONFIG_DIR`, these sessions remain `ephemeral_home_only`
  and recover via `continue_from_history`.

## Failure and recovery

- If `EphemeralStoreConfig` TOML/config merge encounters malformed user
  `codex.config`, fail launch cleanly with a configuration error rather than
  silently dropping `cli_auth_credentials_store = "ephemeral"` or writing
  credentials to durable storage.
- If an unqualified agent or consumer OAuth flow runs on `split-v1`, it falls
  back to `ephemeral_home_only` and uses existing `native_state_missing` +
  `continue_from_history` recovery on Pod replacement.
- A session keeps its resolved state location after first native creation. A
  pinned ephemeral session keeps its home after it qualifies for durable state.
  If a change prevents a pinned durable session from safely reopening its
  directory, the launch fails and preserves the native conversation identity.
- Copilot 8-hour user-to-server token expiry mid-process surfaces `auth_required`
  through [session-authentication-recovery.md](session-authentication-recovery.md)
  so resuming injects a freshly refreshed token.

## Security

- Kandev-managed Tier 0 master credentials and OAuth refresh tokens must never
  be written to `/var/lib/kandev`.
- Agent qualification must verify that CLI-managed MCP OAuth stores are either
  excluded from durable state or kept in ephemeral `/run/kandev` storage before
  the agent may opt into `durable_state_root`. Current proxy evidence covers
  `codex-acp` `CODEX_HOME` and `claude-acp` `CLAUDE_CONFIG_DIR`. OpenCode and
  OMP durable state remain gated until their native credential/MCP stores and
  worker runtimes supply evidence.
  Copied Codex `auth.json`, MCP OAuth stores, direct API-key deliveries that
  were not separately audited, and all other consumer OAuth flows remain
  ephemeral. The qualified `codex-acp` direct API-key and gateway deliveries
  are the audited exceptions recorded in the matrix above; their qualification
  proves `cli_auth_credentials_store = "ephemeral"` leaves no `auth.json`.
- Operator-selected `PortableConfig` files (`codex.config`, `claude.settings`,
  `pi.config`, MCP configs) are non-auth user configuration. Operators must not
  embed raw secrets in them. Qualified bundles remain Tier 2 sensitive durable
  data under `0700`/`0600` permissions outside `/workspace`; any bundle carrying
  credential material must be excluded from durable state.
- Consumer subscription OAuth tokens are never replayed or refreshed by a
  Kandev-operated OAuth proxy.

## Observability

- Emit structured debug/info fields on session launch indicating resolved
  `state_policy` (`durable_state_root` vs `ephemeral_home_only`), `agent_id`,
  and qualification reason without logging credential values or file contents.

## Related decisions

- [Cross-executor agent storage, auth modes, and offline-capable LLM proxy](../../../decisions/2026-11-30-agent-remote-credential-architecture.md)
- [Split managed PVC storage layout](../../../decisions/2026-11-30-kubernetes-split-pvc-storage.md)
