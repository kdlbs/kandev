---
status: active
system: platform
created: 2026-08-19
owners:
  - kandev
---
# Session Config Reconciliation Across Agent Types Requirements

## Overview

A task session persists its runtime configuration options globally (model, mode,
and provider-defined options like reasoning effort). When a session that ran
earlier under one agent type is resumed under a different agent type, options
that only the earlier agent understood are replayed onto the new agent. The new
agent rejects them, the user sees a startup warning, and the model/mode selector
disappears from the chat input, leaving the user unable to change model or mode
for the resumed session.

A model change within one agent can also change which options are available.
For example, Cursor can remove Fast and Grok can remove Reasoning Effort.
A cold resume must use the running provider's options for the effective model
in that attempt.

## Requirements

### REQ-PLATFORM-SESSION-CONFIG-CROSS-AGENT-RECONCILE-001: Session Config Reconciliation Across Agent Types

**Intent:** Restore supported session settings when the active agent or model
changes. Keep the model and mode controls available and report genuine failures
to apply supported settings.

#### Acceptance criteria

- **AC-PLATFORM-SESSION-CONFIG-CROSS-AGENT-RECONCILE-001.1:** On session startup and resume, Kandev SHALL apply only persisted runtime options that the running agent advertises. For model-dependent options, the advertisement must identify the effective model for that attempt. Kandev SHALL defer unverified options when the catalog is missing or partial.
- **AC-PLATFORM-SESSION-CONFIG-CROSS-AGENT-RECONCILE-001.2:** Dropping an unsupported option SHALL NOT be surfaced to the user as a failure warning. The startup config warning is reserved for options the agent *does* advertise but fails to apply.
- **AC-PLATFORM-SESSION-CONFIG-CROSS-AGENT-RECONCILE-001.3:** On startup or resume, Kandev SHALL apply the saved value of each restorable option that the active catalog verifies. This includes provider options such as reasoning effort, context, and Fast.
- **AC-PLATFORM-SESSION-CONFIG-CROSS-AGENT-RECONCILE-001.4:** The chat model/mode selector SHALL render for a resumed session whenever the current agent has reported its model list and config options, even if the session's persisted metadata still records option keys the current agent does not advertise. Un-advertised persisted keys SHALL NOT be treated as required for the selector to render.
- **AC-PLATFORM-SESSION-CONFIG-CROSS-AGENT-RECONCILE-001.5:** When an agent advertises different options after an in-session model change, the selector SHALL display the new model's advertised controls.
- **AC-PLATFORM-SESSION-CONFIG-CROSS-AGENT-RECONCILE-001.6:** Startup and resume SHALL filter saved runtime options against the active catalog before sending them to the provider. A catalog for a previous model cannot authorize a write to the effective model.
- **AC-PLATFORM-SESSION-CONFIG-CROSS-AGENT-RECONCILE-001.7:** Frontend: `requiredConfigKeys` / `hasCompleteDynamicConfig` do not require a persisted key that the current agent's advertised config options (`sessionModelsData.configOptions`) do not include. The selector renders from the agent's live advertised options.
- **AC-PLATFORM-SESSION-CONFIG-CROSS-AGENT-RECONCILE-001.8:** **GIVEN** a session whose persisted `runtime_config.config_options` contains `effort` and `thinking` (written by a prior agent) plus `model`, `reasoning`, and `fast`, **WHEN** the session is resumed under an agent that advertises only `mode, model, context, reasoning, fast`, **THEN** the backend applies `reasoning` and `fast`, does not call `SetConfigOption` for `effort` or `thinking`, and emits no "could not be applied at startup" warning for them.
- **AC-PLATFORM-SESSION-CONFIG-CROSS-AGENT-RECONCILE-001.9:** When any provider supplies a complete option catalog for its confirmed active model, Kandev SHALL remove absent IDs from the saved effective runtime options. For supported IDs, Kandev SHALL save provider-reported values and retain saved values where the provider supplies no value. A missing or partial catalog SHALL preserve saved options that it omits. Profile settings, explicit session selections, and original settings remain separate sources.
- **AC-PLATFORM-SESSION-CONFIG-CROSS-AGENT-RECONCILE-001.10:** During startup and resume, when an agent advertises a boolean setting, Kandev shall treat saved `on` and `off` as `true` and `false`. A confirmed match shall require no repeat write or warning. If values differ or the current value is unknown, Kandev shall request the saved boolean. A rejected runtime change shall still warn. Select options retain their literal choices except for the Codex rule in .11 and the on/off rule in .13.
- **AC-PLATFORM-SESSION-CONFIG-CROSS-AGENT-RECONCILE-001.11:** When Codex switches between a boolean Fast mode setting and a Speed selector with Standard and Fast choices, startup, resume and context reset shall preserve the saved speed in both directions, including legacy `on` and `off` preferences. A verified match shall produce no write or warning. For a different or unknown speed, Kandev shall request the equivalent advertised value, honor runtime overrides over profile settings and report runtime rejections. Other selectors and ambiguous choices shall keep their existing validation.
- **AC-PLATFORM-SESSION-CONFIG-CROSS-AGENT-RECONCILE-001.12:** When context reset or its process restart fallback restores a captured option that the replacement session uniquely advertises as boolean, Kandev shall restore `off` as `false` and `on` as `true` before the next prompt. Canonical booleans and literal select choices shall retain their meaning, subject to .13. When the replacement session has no model selector, explicit config-option evidence tagged to that session shall still establish option types. A cached or current display-only catalog shall not authorize conversion; only matching verified evidence for the replacement session and effective model may supply types. Missing or ambiguous type information shall never trigger conversion, and option types from a prior session or model shall never authorize it. On reset, a partial or display-only catalog may filter captured options whose advertised category is `model` or `mode`, but its omissions shall not remove captured IDs. Only a complete non-display catalog, including a settled empty snapshot, may establish that an omitted ID is absent. This omission behavior is specific to reset capture/replay; startup and resume shall continue to drop IDs not verified by their active catalogs. A genuine restoration rejection shall still fail the reset and block automatic prompting.
- **AC-PLATFORM-SESSION-CONFIG-CROSS-AGENT-RECONCILE-001.13:** When startup, resume, context reset or its process restart fallback replays a saved `true` or `false` to an option that the current session uniquely advertises as a select with exactly the choices `on` and `off`, Kandev shall request `on` or `off` respectively. This is the reverse of .10 and .12 and requires the same type evidence. Any other choice set, including one that contains `true` or `false`, and any missing, duplicate or ambiguous option shall keep the saved value and its existing validation. Codex speed handling in .11 takes precedence. Stored selections shall not be rewritten. The [replay package](../../../plans/acp-recovery-and-watch-links/plan.md) records implementation.

## Related contracts

- [Saved launch settings](saved-launch-settings.md) defines how a value that the
  agent no longer offers is skipped and removed. The warnings and reset failures
  above still cover a value that the agent offers and then refuses.

## Migrated source detail

## Why

A task session persists its runtime configuration options globally (model, mode,
and provider-defined options like reasoning effort). When a session that ran
earlier under one agent type is resumed under a different agent type, options
that only the earlier agent understood are replayed onto the new agent. The new
agent rejects them, the user sees a startup warning, and the model/mode selector
disappears from the chat input, leaving the user unable to change model or mode
for the resumed session.

## What

- On session startup and resume, Kandev SHALL only apply persisted runtime
  config options that the currently running agent advertises. Options the
  current agent does not advertise are dropped, not sent to the agent.
- Dropping an unsupported option SHALL NOT be surfaced to the user as a failure
  warning. The startup config warning is reserved for options the agent *does*
  advertise but fails to apply.
- Persisted options that the current agent still advertises SHALL continue to be
  applied with their saved meaning, including provider-defined options such as reasoning
  effort, context, and fast.
- The chat model/mode selector SHALL render for a resumed session whenever the
  current agent has reported its model list and config options, even if the
  session's persisted metadata still records option keys the current agent does
  not advertise. Un-advertised persisted keys SHALL NOT be treated as required
  for the selector to render.
- The selector follows the agent's live advertisement after a model switch.

## Earlier cross-agent regression

1. Backend replay path `applyRuntimeSessionLayers`
   (`apps/backend/internal/agent/runtime/lifecycle/session.go`) sanitizes
   persisted options only with `profileconfig.SanitizeConfigOptions`, which
   strips `model`/`mode`/blank keys but keeps every other key. Keys from a prior
   agent (e.g. `effort`, `thinking`) are sent via `SetConfigOption`, the agent
   errors, and each failed key is collected into the `failed` list.
2. The orchestrator emits "Some session settings could not be applied at
   startup: effort, thinking." from that `failed` list
   (`apps/backend/internal/orchestrator/event_handlers_streaming.go`).
3. The frontend gate `hasCompleteDynamicConfig`
   (`apps/web/components/task/model-selector.tsx`) treats every key in
   `session.metadata.runtime_config(_overrides).config_options` as required
   (`requiredConfigKeys`). The current agent never advertises `effort`/`thinking`,
   so the gate never passes, `configHydrated` stays `false`, and the selector is
   hidden permanently.

## Desired behavior

- Backend: the startup/resume replay filters persisted runtime config options
  against the current agent's advertised option catalog before sending them, so
  unsupported keys are neither applied nor reported as failures. The catalog is
  the same information used by the existing `sanitizeRuntimeConfigOptionsWithCatalog`
  reconciliation on the reset/restore path.
- Frontend: `requiredConfigKeys` / `hasCompleteDynamicConfig` do not require a
  persisted key that the current agent's advertised config options
  (`sessionModelsData.configOptions`) do not include. The selector renders from
  the agent's live advertised options.

## Data model

No schema change. Existing session metadata keys are unchanged:

- `runtime_config` -> `SessionRuntimeConfig{ model, mode, config_options }`
- `runtime_config_overrides` -> same shape

`config_options` remains a flat `map[string]string` of `{optionId: value}`.
Older sessions remain readable. Replay filters stale keys before applying
settings. A complete catalog for the confirmed active model also reconciles the
saved effective options.

## API surface

No new HTTP/WS contract. The existing `session.models_updated` WS event and the
existing startup config-warning message are reused. The warning message content
excludes unadvertised keys and settings confirmed to match.

## Failure modes

- **Agent config catalog not yet settled at replay time:** if the current
  agent's advertised option catalog is unknown when replay runs, the backend
  MUST fail safe by not sending options it cannot verify are supported, rather
  than sending all of them. It does not emit a spurious warning for options it
  chose not to send.
- **Agent advertises the option but rejects the value:** this remains a real
  failure and is still reported in the startup warning (unchanged).
- **Persisted metadata retains stale keys:** the selector and startup replay
  filter them against the active catalog. Kandev reconciles them when the running
  provider reports a complete catalog for the confirmed model.

## Persistence guarantees

- The session keeps the same metadata keys and value shapes across restarts.
- Startup filters stored settings for legacy rows as well as new rows.
  A complete active-model catalog also removes absent keys from the effective
  settings for that session. Explicit overrides and original settings keep their
  own values.

## Scenarios

- **GIVEN** a session whose persisted `runtime_config.config_options` contains
  `effort` and `thinking` (written by a prior agent) plus `model`, `reasoning`,
  and `fast`, **WHEN** the session is resumed under an agent that advertises only
  `mode, model, context, reasoning, fast`, **THEN** the backend applies
  `reasoning` and `fast`, does not call `SetConfigOption` for `effort` or
  `thinking`, and emits no "could not be applied at startup" warning for them.
- **GIVEN** the same resumed session, **WHEN** the frontend evaluates the
  model-selector gate after the agent reports its config options, **THEN**
  `configHydrated` is `true` and the model/mode selector renders.
- **GIVEN** a resumed session whose persisted options are all advertised by the
  current agent, **WHEN** the session resumes, **THEN** all persisted options are
  restored and the selector renders.
- **GIVEN** a resumed session where the agent advertises `reasoning` but rejects
  the persisted `reasoning` value, **WHEN** replay runs, **THEN** `reasoning`
  still appears in the startup warning (real failure preserved).
- **GIVEN** a running session under one agent, **WHEN** the user switches model
  and the agent re-advertises a different option set, **THEN** the live
  `session.models_updated` path updates the selector. A complete report also
  removes absent keys from the effective settings saved for the next resume.
- **GIVEN** a provider acknowledges a model switch and supplies only a partial
  report, **WHEN** Kandev restores the settings, **THEN** it uses only the
  options verified for that model and retains saved values for omitted keys.

## Out of scope

- A database-wide migration of saved option keys.
- Changing how provider option catalogs are discovered or the sessionless
  resolver in `docs/specs/agents/requirements/dynamic-provider-options.md`.
- Per-model nesting of persisted config options.
- Any change to the live in-session `session.models_updated` protocol.

## Open questions

- None.

## System design

- [Session config reconciliation](../system-design/session-config-cross-agent-reconcile.md).

## Implementation plans

- [Original cross-agent reconciliation](../../../plans/session-config-cross-agent-reconcile/plan.md).
- [Model change and resume fix](../../../plans/cursor-model-option-reconciliation/plan.md).
- [Selector availability with stale config](../../../plans/model-selector-stale-config-availability/plan.md).
  This package restores the selector availability criteria for catalogs without
  a true settlement marker. The acceptance criteria remain unchanged.
- [Cursor model option reconciliation](../../../plans/cursor-model-option-reconciliation/plan.md).
  This package covers model-dependent replay and effective runtime persistence.
- [Boolean option replay](../../../plans/boolean-option-replay/plan.md).
- [Codex speed replay](../../../plans/codex-speed-replay/plan.md).
- [Boolean replay after context reset](../../../plans/reset-boolean-replay/plan.md).
