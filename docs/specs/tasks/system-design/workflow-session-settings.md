---
status: draft
system: tasks
requirements:
  - REQ-TASKS-WORKFLOW-SESSION-SETTINGS-001
---

# Workflow session settings system design

## Purpose and boundaries

Tasks own session metadata, workflow execution and the projection of user choices. The provider owns capability discovery and acceptance. Fixed profile routing and explicit session targeting stay separate.

## Requirement mapping

REQ-TASKS-WORKFLOW-SESSION-SETTINGS-001 covers the rule contract below, per-session persistence, application and the editor. See the [decision](../../../decisions/2026-12-19-workflow-user-settings.md).

## Persistence and ownership

Set `starting_config_capture_pending` on new non-terminal ACP rows in the common creation path, including handoffs and profile switches. Only the initial launch can consume this marker. Retire it on capture or loss of that launch, before resume, without touching the row when no pending marker exists. Never backfill it. Leave `session_origin` and `IsOriginalTaskSession` unchanged for routing in `workflow_session_target.go`. Preview uses the predicted creation outcome, never the pending marker. Consume only a trustworthy first settled event for that session before step changes. In sessionOriginalEffectiveConfigurationForEvent retain write-once protection and reject stale deliveries. A resume must never turn current overrides into a starting snapshot. Keep existing snapshots readable. Persist the first session's settled new-task seed (`initial_session_runtime_config`) as `starting_config_seed` rather than retaining the launch-only task key, and include that seed in starting values. Verify that `OriginalConfigCandidate` supplies pre-rule options and the model comes from the same pre-rule state. Exclude start-step Set from both capture and preferences. No schema migration or historical inference.

Store sparse model and selectable option choices in user_session_settings metadata. PersistSessionRuntimeModel and PersistSessionRuntimeConfigOption update only the accepted field alongside runtime_config_overrides within the same route-guarded metadata mutation. Normalize a config option named `model` or classified in the `model` category into the model field and skip `mode`. Preserve existing empty-input no-ops. No clear operation is introduced. Exclude permission mode, provider echoes, profile edits and workflow writes. Retain the existing runtime layer for resume. Deletion follows the session row.

## Application and preview

Resolve against the routed active session after task membership, transport and family validation. Remove the initial-ID restriction for conditional actions only. Share a pure resolver across resolveWorkflowSessionConfigTarget and applyPreviewConfigureSession. Use the unchanged starting snapshot for `restore_original`. For `restore_user_settings` overlay manual fields on a copy. Accept both tokens on save, import and export. Neither mutates preferences. Include preferences in preview freshness checks.

A fresh launch with no earlier workflow change needs no restore or missing-snapshot notice. Suppress the missing-snapshot warning only while a pending first capture is still in progress. Skip known equal option values only when the model does not change; when the model changes, retain options equal to their restore targets because the model switch can reset them. For a stopped session persist the requested effective overrides before launch. Apply live model first, then validate options against authoritative provider capabilities, ignoring display-only convergence catalogs. Persist only fields the provider confirmed were applied and report unconfirmed fields with the failed fields. In `persistWorkflowSessionConfigOverride` replace the separate read and whole-key write with `UpdateTaskSessionRuntimeConfigIfCurrentRoute`. Pass the execution profile ID and route generation captured before application. Inside the locked mutation read the latest overrides and merge only successful workflow fields, never preferences. This serializes with chat writes across services. Reject stale ownership and surface persistence failure. Do not retry on a replacement tab.

## Failure and recovery

For an existing session missing a trustworthy snapshot refuse both restores entirely, including when manual fields exist. Emit one warning, make no provider or override writes and continue the step. Keep an existing original snapshot as fallback when no manual choice is recorded. Do not infer choices from old mixed overrides. Retain best-effort partial success, sanitized field warnings and prompt continuation. Preserve user preferences for retry. Keep existing authorization and avoid logging configuration payloads.

## Editor

Reuse the localized operation selector, carry-forward actions, help and preview labels. Explain that Set changes can remain active in later steps until another action changes them, that Restore original returns to starting values, and that Restore user settings uses each field’s latest chat choice or its starting value. Suppress carry-forward action buttons on fixed-profile or explicitly targeted steps. Preserve read-only behavior, family validation, target exclusion and phone stacking.

## Data model

### Workflow step rule action

Conditional rules are stored inside the existing `workflow_steps.events` JSON as one `on_enter` action. No workflow-step table column is added.

```json
{
  "type": "configure_session",
  "config": {
    "rules": [
      {
        "agent_name": "codex",
        "operation": "set",
        "model": "gpt-5.6-luna",
        "config_options": {
          "reasoning_effort": "max"
        }
      },
      {
        "agent_name": "claude",
        "operation": "restore_original"
      }
    ]
  }
}
```

Constraints:

- `agent_name` is non-empty and textually unique within the action. It is resolved against the agent registry before a rule is selected, so a canonical agent ID (`claude-acp`), a display name (`Claude`), or an agent name (`Claude ACP Agent`) all select the same family, case-insensitively.
- Resolution is refused rather than guessed when a reference does not name exactly one installed agent. Custom TUI agents choose their own slug and display name and share the built-ins' namespace, so a reference can name two agents at once; a canonical agent ID is unambiguous by construction and always resolves.
- Because uniqueness is validated on the written `agent_name` but selection happens after resolution, two textually different rules can name one family. That is detected when the step runs, not when the workflow is saved. Applying either would make array order decide the step's model, so neither is applied.
- Both refusals are scoped to the session being configured. A step routinely carries rules for agents this session is not running, and a reference is only refused when it could govern *this* session — that is, when the session's own family is among the agents it names. An ambiguous reference naming only other agents is the same deliberate no-op as any other rule for a different agent, and does not withdraw the rule that does match. Refusing the whole action instead would let one colliding agent name switch per-step model selection off for every agent at once, which is the defect this resolution exists to remove.
- Two outcomes are silent, both of them deliberate no-ops for this session: a rule naming a known but different agent, and a rule whose reference is ambiguous among agents that do not include this session's family. Naming no known agent, naming a reference ambiguous *for this session*, and two rules resolving to the session's family each apply nothing and raise a session warning saying which — a session setting that goes missing without explanation is the other half of the same failure mode.
- `operation` is `set`, `keep`, `restore_original`, or `restore_user_settings`.
- A `set` rule contains a non-empty `model` or at least one non-empty `config_options` entry.
- Keep and both restore rules do not contain `model` or `config_options`.
- A step contains at most one `configure_session` action.
- A step with `configure_session` has no step-level `agent_profile_id`; attempts to persist or import both are rejected.

Workflow import/export keeps the family-based rule unchanged because agent names, model IDs, and ACP option IDs are portable provider contracts rather than workspace profile IDs.

### Original session identity

Task-initial identity remains available to explicit workflow routing. It does not determine eligibility for conditional settings.

### Original effective configuration

After each ACP session initializes and profile settings settle, `task_sessions.metadata` stores one immutable original effective configuration snapshot:

```json
{
  "model": "gpt-5.6-sol",
  "config_options": {
    "reasoning_effort": "high"
  }
}
```

The snapshot includes the effective profile-selected model and every provider-advertised selectable option's settled raw value, including unchanged provider defaults. It is distinct from:

- the provider-default comparison baseline used by compact selector labels;
- the provider's latest mutable runtime state; and
- explicit session runtime overrides.

The snapshot is written once and is never replaced by workflow rules, user selections, provider events, profile edits, process recreation, or session resume.

## API surface

Existing workflow create/update, snapshot, import, and export contracts carry the new `events.on_enter` action. No new HTTP or WebSocket endpoint is required.

The backend validates the action on workflow-step create/update and import. Invalid rules return the existing validation response for the calling surface and do not partially persist the step.

Existing agent capability responses provide the editor's family names, models, and ACP select options. Existing task-session model/configuration mechanisms apply and persist runtime changes.

When an ACP provider's options depend on the selected model, the editor uses the model-aware capability contract in [Dynamic Provider Model Options](../../agents/requirements/dynamic-provider-options.md) to replace the baseline option snapshot before saving a rule.

## State machine

Here original means no outstanding workflow Set for carry-forward analysis. The two restore targets can differ. For each agent family on each possible workflow path, the editor and runtime use these effective states:

| Incoming state | Matching operation | Outgoing state | Runtime effect |
| --- | --- | --- | --- |
| original or changed | `set` | changed | Apply the named values. |
| original | `keep` | original | No mutation; intent is explicit. |
| changed | `keep` | changed | No mutation; carry-forward is explicit. |
| original or changed | `restore_original` | original | Return to starting values. |
| original or changed | `restore_user_settings` | original | Return to user settings. |
| original or changed | no matching rule | unchanged | No mutation; warn in the editor when the incoming state may be changed. |

When multiple configured paths reach a step with different states, the editor treats the incoming state as possibly changed and warns until that family has an explicit decision.
