---
status: draft
system: costs
requirements:
  - REQ-COSTS-MISTRAL-VIBE-001
  - REQ-COSTS-MISTRAL-VIBE-002
  - REQ-COSTS-MISTRAL-VIBE-003
created: 2026-12-20
owners:
  - kandev
---

# Mistral Vibe Usage System Design

## Purpose and boundaries

The costs system owns Vibe token measurements, estimated session costs,
retained history, and subscription budget projections. The agent system owns
the built-in runtime, login storage, and ACP-to-unified-session identity in
[Managed Mistral Vibe](../../agents/system-design/mistral-vibe-managed.md).
Plugin Host APIs keep their existing plugin-system ownership.

## Requirement mapping

| Requirement | Design sections |
| --- | --- |
| `REQ-COSTS-MISTRAL-VIBE-001` | Unified-store contract, live control flow, pricing, failure and recovery |
| `REQ-COSTS-MISTRAL-VIBE-002` | Retained control flow, persistence, security |
| `REQ-COSTS-MISTRAL-VIBE-003` | Billing contract, budget control flow, security, observability |

## Components and responsibilities

- `kandev-plugin-session-cost/reader-rs/src/main.rs` scans and parses Vibe
  unified sessions and emits normalized token and estimated-cost measurements.
- `kandev-plugin-session-cost/server/plugin.go` uses that embedded reader for
  eligible live Vibe targets and retains the existing tokscale CLI path for
  other clients and fallback cases.
- `kandev-plugin-session-cost/server/source_reader.go` and the Rust
  `PARSER_SEMANTICS` value version the new reader contract together. Existing
  collector, ownership, and import plumbing remains in place.
- `kandev-plugin-provider-usage/server/mistral.go` resolves the existing Vibe
  login read-only and calls Mistral's subscription and budget endpoints.
- `kandev-plugin-provider-usage/server/plugin.go`, `agent_tool.go`,
  `ui/bundle.js`, and `manifest.yaml` project the reading into polling, the
  agent tool, settings, and desktop/phone UI without merging budget types.

## Data and contracts

### Vibe unified session

The reader accepts only the declared `mistral.vibe.unified-session-store/v1`
layout under `$VIBE_HOME/logs/session/unified/<uuid>/`. An unknown store format
or incompatible minor version returns `unsupported`.

- `meta.json` supplies `session_id` and fallback `config.active_model`.
- `generations/<generation>/runtime-state.json` supplies
  `session_metadata.active_model` for that journal generation.
- `journal/<generation>.jsonl` supplies completion usage. Current records place
  usage at `payload.result.result.usage` and
  `payload.input.command.result.usage`.
- Mirrored records share `payload.action_id` and
  `payload.input.command.action_id`. That action ID is the deduplication key.
  Token-value similarity alone is not an identity.

Each usage object contains `input_tokens`, `output_tokens`, `total_tokens`,
`cached_input_tokens`, `cache_write_tokens`, and `reasoning_tokens`. Vibe
validates `total_tokens == input_tokens + output_tokens`. Cached and cache-write
input are subsets of input; reasoning is a subset of output.

The normalized breakdown is:

```text
uncached_input       = input_tokens - cached_input_tokens - cache_write_tokens
cache_read           = cached_input_tokens
cache_write          = cache_write_tokens
non_reasoning_output = output_tokens - reasoning_tokens
reasoning            = reasoning_tokens
session_total        = input_tokens + output_tokens
```

Negative results, `cached_input_tokens + cache_write_tokens > input_tokens`, or
`reasoning_tokens > output_tokens` mark the affected coverage invalid. The
subsets are never added to `session_total` a second time.

### Pricing and model attribution

The existing tokscale pricing service supplies estimated prices and currency.
Every Vibe monetary value is marked estimated. Missing model or price coverage
omits cost rather than emitting zero. Model resolution prefers the matching
generation's runtime state and falls back to session metadata only when that
evidence is absent. Conflicting evidence produces unknown attribution for the
affected records.

### Mistral billing

The provider adapter calls, with no redirects and a bounded timeout:

- `GET https://api.mistral.ai/v1/billing/subscription`
- `GET https://api.mistral.ai/v1/billing/budget`

`vibe_budget` maps to the primary `Vibe Code` monthly window. `api_budget`, when
present, maps to a separate scoped `API` window. Each preserves its own
`usage_percentage`, `initial_budget`, `currency`, `reset_at`, and
`payg_enabled`. Amounts and currency appear in detail text or the existing
spend projection; the agent-tool schema changes only if a new field is required.

## Control flow

### Live session cost

1. Resolve the Kandev session to the Vibe unified-session UUID through the agent
   identity contract.
2. An explicit operator tokscale command retains precedence. In automatic mode,
   an eligible Vibe target uses the embedded reader first; other clients and
   unsupported targets use the existing CLI fallback.
3. Deduplicate completions by `action_id`, normalize token subsets, resolve model
   per generation, and estimate cost.
4. Return estimate and coverage state to the existing session-cost display.

### Retained history

1. Existing authorized collection discovers eligible unified sessions.
2. The same parser emits observations with source semantics, model, coverage,
   and estimated-cost basis.
3. Existing ownership and canonicalization code deduplicates replays and
   preserves actor, workspace, and organization boundaries.
4. Rotated or unreadable records reduce coverage and create a visible gap; they
   do not create synthetic usage.

### Subscription budget

1. Resolve the existing Vibe login read-only using the agent-system precedence.
2. Fetch subscription and budget data on the existing provider poll schedule.
3. Project Vibe Code and API windows independently, including currency, reset,
   PAYG, stale, and setup states.
4. Serve the snapshot to the UI and agent tool without exposing the credential.

## Failure and recovery

- Unsupported store formats, missing identity, malformed records, and invalid
  token relationships produce unsupported, unknown, or incomplete results, never
  fabricated totals.
- Journal rotation is a permanent coverage limit for records no longer present.
  Collection while sessions are live can preserve later history; deleted journal
  content is not reconstructed.
- Missing prices produce unknown cost. Existing clients retain their CLI
  behavior, and an explicit operator command retains precedence.
- Billing 401/403/404, transport errors, and malformed JSON produce setup or
  unavailable states. Rate limits use existing backoff; bounded successful
  readings may be served as stale. No failure becomes measured zero.
- Expired OIDC credentials require Vibe re-login. Collectors never refresh them.

## Persistence

Reader semantics change only when the normalized contract changes, with the Rust
and Go semantics values updated together. Retained observations use the existing
idempotent history and correction machinery. Credentials and OIDC refresh grants
are never persisted by collectors.

## Security

Collectors read only usage metadata and credential material required for the
immediate request. They do not collect prompts, responses, or source code.
Credential values are excluded from logs, UI, metrics, retained observations,
and errors. Login files and keyring entries are read-only, and remote credential
sharing is excluded.

## Observability

Readings expose provider source, estimated-cost basis, model attribution,
coverage, freshness, and setup or error state. Logs omit credential values and
completion content. Budget windows retain independent labels and scoped flags.

## Related decisions

- [ADR-2026-12-20-mistral-vibe-managed-integration](../../../decisions/2026-12-20-mistral-vibe-managed-integration.md)

## Implementation plans

- [Managed Mistral Vibe core plan](../../../plans/mistral-vibe-managed/plan.md)
- Companion plans in `kandev-plugin-session-cost` and
  `kandev-plugin-provider-usage` implement the external collector boundaries.
