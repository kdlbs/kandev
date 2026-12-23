# ADR-2026-12-20-mistral-vibe-managed-integration: Built-in Vibe runtime and read-only login reuse

**Status:** accepted
**Date:** 2026-12-20
**Area:** protocol

## Context

Kandev already starts Vibe through a custom ACP profile and contains a Vibe-specific HTTP MCP handshake compatibility rule. Usage plugins do not recognize Vibe's unified session store or its subscription billing API. The operator wants one built-in managed agent and wants usage collectors to reuse the existing Vibe login across three repositories.

## Decision

Kandev shall provide a built-in Mistral Vibe agent using the agent registry, credential injection, and Office routing contracts. Vibe distributes through PyPI (`mistral-vibe`, binaries `vibe`/`vibe-acp`/`vibe-app-server`) and is not published on npm, so the agent follows the existing native-binary ACP pattern (as `omp_acp.go` and `goose_acp.go` do) rather than the npm managed-runtime catalogue: `vibe-acp` is detected on PATH, its version is probed through `ProbeNativeRuntimeVersion`, release metadata stays read-only, and runtime updates remain externally owned in the manual update-capability class instead of pinned stage-probe-activate rollbacks.

Trusted local usage collectors shall reuse the existing Vibe API-key or unexpired OIDC login read-only. They shall not write, rotate, or refresh that login and shall not log or persist its value. Expired OIDC credentials produce a re-login-required state. The initial implementation shall not add a new host credential broker or remote credential transport.

Vibe session costs shall use the session-cost plugin's embedded reader for both live estimates and retained collection. Subscription budgets shall remain separate from token-based session estimates, and `vibe_budget` shall remain separate from `api_budget`.

## Consequences

- Vibe becomes a maintained built-in agent with version probes, install guidance, routing, and regression coverage; version pinning and rollback stay with the external PyPI/uv distribution.
- Collectors depend on Vibe's credential and unified-store formats. Format changes must produce an explicit unsupported state rather than incorrect totals.
- OIDC refresh remains owned by the Vibe process. Collectors cannot repair an expired browser login and must ask for re-authentication.
- Credentials remain inside the trusted collector process only for the immediate request. UI, logs, retained usage, and error reports receive no credential values.
- Live and retained costs are estimates. Missing prices remain unknown, and rotated journal data remains a disclosed coverage gap.

## Alternatives Considered

- **Pin Vibe through the npm managed-runtime catalogue:** rejected on verified facts — `@mistralai/mistral-vibe` does not exist on npm (the string is Vibe's ACP implementation name, not a package), and core has no pip/uv managed-runtime mechanism. Building one would add a new runtime subsystem to this delivery.
- **Keep only custom-ACP registration:** smaller, but does not satisfy the requested built-in managed-agent experience or managed runtime updates.
- **Require a separate plugin credential:** isolates each plugin but forces a second login and can drift from the Vibe account whose usage is being displayed.
- **Add a core-hosted credential broker or new plugin Host API:** centralizes credential access but expands the core plugin contract and delivery scope. The existing Host `Usage()` API carries token measurements, not subscription budget windows, so it is not a drop-in replacement.
- **Wait for an upstream tokscale Vibe parser:** the pinned parser targets an older Vibe layout and cannot read the current unified store. Waiting would leave both live and retained plugin paths unsupported and add a fourth repository to the requested delivery.
