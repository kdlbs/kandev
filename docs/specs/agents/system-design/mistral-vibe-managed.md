---
status: draft
system: agents
requirements:
  - REQ-AGENTS-MISTRAL-VIBE-002
  - REQ-AGENTS-MISTRAL-VIBE-003
created: 2026-12-20
owners:
  - kandev
---

# Managed Mistral Vibe System Design

## Purpose and boundaries

The agent system owns the built-in Vibe identity, managed runtime, provider
login contract, and ACP session identity. The costs system owns the measurements
made from that identity. Marketplace plugin packaging and Host APIs retain their
existing plugin-system ownership; this design does not require a new Host API.

The existing [Vibe ACP design](mistral-vibe-acp.md) owns the custom-profile
handshake compatibility rule. This design extends the same runtime rather than
replacing it.

## Requirement mapping

| Requirement | Design sections |
| --- | --- |
| `REQ-AGENTS-MISTRAL-VIBE-002` | Components, data and contracts, control flow, failure and recovery |
| `REQ-AGENTS-MISTRAL-VIBE-003` | Data and contracts, security, failure and recovery |

## Components and responsibilities

- `apps/backend/internal/agent/agents/mistral_vibe_acp.go` introduces the
  built-in adapter on the native-binary ACP pattern (the same scaffold as
  `omp_acp.go` and `goose_acp.go`): it launches the `vibe-acp` binary
  provided by the `mistral-vibe` PyPI package, probes its version through
  `ProbeNativeRuntimeVersion`, declares read-only PyPI release metadata, and
  offers `MISTRAL_API_KEY` as a remote-auth env method. Vibe is not
  published on npm, so the npm managed-runtime catalogue
  (`managed_npm_runtime.go`, `managed_npm_runtime_versions.json`) does not
  apply; the agent registers in the manual update-capability class and
  runtime updates remain externally owned. Login and remote-auth interfaces
  are added only where the Vibe login flow requires them.
- `apps/backend/internal/agent/registry/registry.go` registers the built-in
  provider ID `mistral-vibe-acp` in `LoadDefaults`.
- `apps/backend/internal/agent/registry/canonical_routing_providers.go` adds
  `mistral-vibe-acp` to `RoutableProviderIDs` for Office consumers.
- `apps/backend/internal/agent/remoteauth/provider_env.go` gains a Mistral
  alias only if the selected login pattern requires one. Launch credentials use
  the existing `RuntimeConfig.RequiredEnv` and
  `runtime/lifecycle/environment_resolution.go` resolution path.
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go`
  retains `mistralVibeImplementationName` and the existing HTTP MCP handshake
  rule. Its session-identity mapping is the boundary exposed to usage
  collectors.

## Data and contracts

### Managed runtime

Vibe distributes through PyPI as `mistral-vibe` (binaries `vibe`, `vibe-acp`,
`vibe-app-server`; install with `uv tool install --python 3.14 mistral-vibe`).
It is not published on npm, so the built-in agent follows the native-binary
pattern instead of the npm managed-runtime catalogue: `IsInstalled` detects
`vibe-acp` on PATH, `ProbeNativeRuntimeVersion` reads `vibe-acp --version`
(with a credential-free probe environment), `RuntimeReleaseSource` declares
the PyPI/GitHub release metadata read-only, and `InstallScript` uses
`uv tool install`. The agent registers in the manual update-capability
class: Kandev surfaces the installed version and update guidance but does not
pin, stage, activate, or roll back candidate versions. Active sessions are
not replaced during any update.

### Launch identity and credentials

The built-in runtime declares `MISTRAL_API_KEY` through `RequiredEnv` when its
selected authentication mode needs it. `internal/agent/credentials` resolves
the value; profiles and launch logs carry only the variable name.

Authorized local usage collectors resolve the same Vibe login with this
read-only precedence:

1. `MISTRAL_API_KEY` in the collector process environment.
2. The Vibe keyring entries `ai.mistral.vibe` and legacy `vibe` for
   `MISTRAL_API_KEY`.
3. `MISTRAL_API_KEY` in `$VIBE_HOME/.env`, defaulting to `~/.vibe/.env`.
4. For browser login, the unexpired OIDC entry `cli-oidc:v1:tokens` in the
   `ai.mistral.vibe.oidc` keyring service, compared by recency against the
   `:fallback` entry of Vibe 3.2.7's file store `$VIBE_HOME/oidc_tokens.json`
   (the auto-mode fallback on hosts without a usable keyring backend; the
   newer session wins, ties favor `:fallback`). The stored payload is Vibe's
   `OidcTokens` JSON: `expires_at` is a unix epoch float and no headers are
   stored — the Authorization header derives from the access token.
   `VIBE_TOKEN_STORE` (keyring/file/memory) is honored; an invalid value
   fails closed as unavailable.

Collectors return only the credential source kind and usability state to their
callers. They never return the credential value. OIDC refresh and rotation stay
inside the Vibe process.

### Usage transcript identity

The usage transcript ID is the UUID in Vibe's
`logs/session/unified/<uuid>/meta.json` `session_id`. The implementation first
verifies whether the ACP session ID already equals that UUID. If it does not,
the ACP adapter supplies an explicit mapping from the ACP session to Vibe's
`session_id`; it must not guess from the Kandev task or session ID.

## Control flow

1. `LoadDefaults` registers the built-in agent with its native `vibe-acp`
   launch command.
2. Launch resolves the existing Vibe login. Missing or expired login produces a
   re-authentication state before a new process starts.
3. ACP initialization applies the existing Vibe HTTP MCP compatibility rule and
   starts the session with the selected packages.
4. The adapter records the ACP identifiers and resolves the Vibe unified-session
   UUID for authorized usage collectors.
5. Local collectors independently reuse the login read-only for their usage
   requests. No credential broker or new plugin Host API is introduced.

## Failure and recovery

- A missing `vibe-acp` binary makes the agent unavailable in discovery while
  other agents keep working; the install script guides the operator.
- Missing or expired login blocks only new Vibe launches and shows the
  re-authentication state. Active sessions are not terminated.
- An unresolved ACP-to-unified-session mapping disables cost attribution for
  that session while allowing the agent session to continue.
- An unsupported credential format or expired OIDC login makes only the affected
  usage reading unavailable. Other providers continue their normal polling.
- Collectors never attempt OIDC refresh. Expiry requires the operator to log in
  through Vibe again.

## Persistence

Runtime updates remain externally owned (manual update-capability class);
Kandev stores no candidate versions for this agent. Collectors do not write
Vibe credential files, keyring entries, or refresh
grants. Retained token measurements follow the costs system's existing ownership
and idempotency contracts; no credential is included in those records.

## Security

Credential values are confined to the trusted local collector for the immediate
request and are excluded from logs, UI responses, metrics, retained usage, and
error bodies. Collectors do not read prompt or response content. Direct login
reuse is limited to trusted local collectors; remote executors and refresh-grant
sharing are outside this design.

## Observability

Runtime version and probe state, authentication usability, and ACP identity
mapping outcomes are observable without credential values. Usage readings carry
source, estimate, coverage, and stale states rather than sensitive identifiers.

## Related decisions

- [ADR-2026-12-20-mistral-vibe-managed-integration](../../../decisions/2026-12-20-mistral-vibe-managed-integration.md)

## Implementation plan

[Managed Mistral Vibe plan](../../../plans/mistral-vibe-managed/plan.md)
