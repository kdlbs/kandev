---
status: draft
system: agents
created: 2026-11-30
owners:
  - kandev
---

# Agent Durable State Contract Requirements

## Overview

Upstream coding-agent CLIs colocate native conversation transcripts, SQLite
indexes, and authentication artifacts inside the same CLI home directory. The
`agents` system owns the per-agent declaration of state paths, credential-safety
invariants, proxy adapter bindings, and copy-credential boundaries so remote
executors can preserve native conversation state without writing master
credentials onto persistent storage.

Executor storage planes, credential modes, and broker transport belong to the
[executors system](../../executors/README.md).

## Terminology

- **AgentStateSpec:** Optional declarative metadata on an agent describing its
  durable state directory, environment overrides, ephemeral credential-store
  configuration, and proxy-route compatibility.
- **Durable state eligibility:** Condition where an agent's active credential
  delivery is qualified not to write upstream master credentials into its
  state directory.
- **Consumer subscription OAuth copy flow:** User-initiated transfer of
  personal subscription credentials (for example `~/.codex/auth.json` or
  `CLAUDE_CODE_OAUTH_TOKEN`) into ephemeral remote auth storage.

## Requirements

### REQ-AGENTS-DURABLE-STATE-001: Declarative agent state and auth separation

**Intent:** Allow qualified agents to persist native conversation state on an
executor's private durable state plane while keeping all undeclared agents and
disk-backed OAuth sessions safe on ephemeral storage.

#### Acceptance criteria

- **AC-AGENTS-DURABLE-STATE-001.1:** Any agent that does not declare an
  `AgentStateSpec` shall default to `ephemeral_home_only` and preserve its
  existing `RemoteAuth()` and `PortableConfig()` behavior unchanged (including
  `pi-acp` under `pi-remote-auth.md`).
- **AC-AGENTS-DURABLE-STATE-001.2:** When a session launches on an executor
  that provides a private durable state plane, the agent shall receive a
  durable state path only when its declared `AgentStateSpec` qualifies the
  active `(auth_mode, delivery_mechanism)` pair as free of durable upstream
  master credentials and no operator profile override disables that path;
  otherwise it shall remain `ephemeral_home_only`.
- **AC-AGENTS-DURABLE-STATE-001.3:** `codex-acp` shall declare an
  `AgentStateSpec` that places `CODEX_HOME` on the durable state plane when
  using API-key or OpenAI-compatible gateway authentication (with no
  `.codex/auth.json` file upload and no explicit operator `CODEX_HOME`
  override), sets `cli_auth_credentials_store = "ephemeral"` merged safely with
  any `codex.config` portable bundle, and is verified at or above its minimum
  CLI floor to never persist `auth.json` or gateway keys into `CODEX_HOME`.
- **AC-AGENTS-DURABLE-STATE-001.4:** Additional primary agents
  (`codex-app-server`, `claude-acp`, `copilot-acp`, `cursor-acp`,
  `opencode-acp`, `omp-acp`, `antigravity-acp`) shall opt into durable state
  or loopback proxy adapters only after qualification at or above their minimum
  CLI floor confirms no upstream master credential is persisted into the
  durable state directory (including Claude's
  `$CLAUDE_CONFIG_DIR/.claude.json`, Copilot's `~/.copilot`, and Cursor's
  `~/.cursor`).
- **AC-AGENTS-DURABLE-STATE-001.5:** The virtual `dynamic` agent shall carry no
  state or credential contract of its own and shall resolve `AgentStateSpec`
  and credential delivery from the selected concrete target agent profile after
  routing. `custom-acp` shall default to `ephemeral_home_only` and shall not
  override server-owned proxy upstreams.
- **AC-AGENTS-DURABLE-STATE-001.6:** Consumer subscription OAuth copy flows
  (Codex `~/.codex/auth.json` file upload, Claude `CLAUDE_CODE_OAUTH_TOKEN`
  `SetupScript`, Antigravity `acp_token.json` / `acp_business_token.json`, and
  OpenCode v2 standalone export) shall materialize credentials only into
  ephemeral auth storage, remain `ephemeral_home_only` when auth and state
  share a directory, and never be centrally proxied by Kandev as a third-party
  OAuth client.

## Out of scope

- Executor PVC mounts, Docker volumes, SSH directory layout, and orphan state
  garbage collection (owned by `executors` in
  [remote agent credentials](../../executors/requirements/remote-agent-credentials.md)).
- `agentctl` loopback proxy transport, revocation states, and enterprise token
  minting (owned by `executors`).
- Non-auth `PortableConfig` bundle semantics beyond safe TOML/config merge and
  data-classification warnings.
