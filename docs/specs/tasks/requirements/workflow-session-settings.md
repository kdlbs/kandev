---
status: active
system: tasks
created: 2026-08-01
owners:
  - kandev
---
# Conditional Workflow Session Settings Requirements

The tasks system owns how workflow steps temporarily change a conversation’s model and options.

## Requirements

### REQ-TASKS-WORKFLOW-SESSION-SETTINGS-001: Conditional Workflow Session Settings

**Intent:** Let workflow authors vary model settings without losing user choices.

#### Acceptance criteria

- **AC-TASKS-WORKFLOW-SESSION-SETTINGS-001.1:** When a consumer uses this capability, the system shall provide the observable behavior and exclusions documented below.
- **AC-TASKS-WORKFLOW-SESSION-SETTINGS-001.2:** When a fixed step profile differs from the active session profile, Kandev shall create or activate a session for that profile. Kandev shall route the step entry actions to this session. This rule applies to an active CLI passthrough session.
- **AC-TASKS-WORKFLOW-SESSION-SETTINGS-001.3:** When Kandev cannot validate or prepare a fixed-profile session, it shall not run the destination step on the previous profile. Kandev shall leave the previous session recoverable.
- **AC-TASKS-WORKFLOW-SESSION-SETTINGS-001.4:** Each ACP conversation, including a handoff or reused profile tab, shall retain its own starting model and selectable options. Chat edits shall replace only the chosen fields in that session’s preferences. Restart, resume, profile edits and provider updates shall preserve them.
- **AC-TASKS-WORKFLOW-SESSION-SETTINGS-001.5:** In the active matching conversation, Set shall temporarily override named fields before the prompt. Keep and omitted rules shall preserve effective values. Before the prompt, Restore original shall reapply starting values. Restore user settings shall use the latest manual choice for each field or its starting value. Neither shall erase manual choices. No other session or task shall change.
- **AC-TASKS-WORKFLOW-SESSION-SETTINGS-001.6:** Fresh or already restored sessions shall proceed silently. On an existing session without a trustworthy starting snapshot, both operations shall leave every field unchanged and warn once per attempt, even if later manual choices exist. Unsupported fields shall retain their values with a warning while other fields restore.
- **AC-TASKS-WORKFLOW-SESSION-SETTINGS-001.7:** Desktop and phone editors shall offer **Restore original** and **Restore user settings**, explain the fallback to starting values, and preserve existing rules on reload and import. Fixed profiles and explicit targets shall remain mutually exclusive with conditional rules.

## Why

A workflow can use different models for different phases while keeping the conversation and the user’s choices.

## What

- A workflow step can use one of three mutually exclusive agent behaviors:
  - keep the current agent behavior;
  - switch to a fixed agent profile using the existing step profile override; or
  - conditionally control the active session's ACP model settings.
- Conditional session settings contain at most one rule per agent family, identified by the stable agent name such as `codex` or `claude`, rather than by a specific agent profile.
- A rule operation is one of:
  - `set`: apply the specified model, selectable ACP options or both;
  - `keep`: acknowledge that settings inherited from an earlier step should remain active without changing them; or
  - `restore_original`: restore the active session’s starting values.
  - `restore_user_settings`: restore the active session’s preferences.
- Exactly one resolved family rule may apply to the active session. An unrelated family has no effect.
- Conditional rules never create or activate a tab, switch profiles or change another conversation.
- Kandev applies a matching Set or either restore rule before the step's auto-start prompt. A start-step rule applies before the task's first prompt.
- A successful rule updates the same durable session runtime overrides used by the task chat model selector. Its values survive agent-process recreation and backend restart and remain active in later workflow steps.
- Applying a later `set` rule replaces only the fields named by that rule. Unnamed fields retain their current values.
- Restore user settings uses the last manual choice for each field and the session’s settled starting value for every other field.
- Restored values are persisted as explicit session runtime overrides. A later resume uses the restored values even if provider defaults or the agent profile have since changed.
- The workflow editor reuses the shared model/configuration selector used by the task chat input. It shows the selected model and all supported ACP select options supplied by that agent family's capability data; it does not hard-code provider-specific option names or values.
- The editor performs conservative workflow-path analysis by agent family. When a step can be reached with settings changed by an earlier rule and has no explicit `set`, `keep`, `restore_original`, or `restore_user_settings` decision for that family, the step shows a warning that the earlier values may carry forward.
- From that warning, the workflow author can explicitly keep the inherited values, use either restoration, or choose new values for the affected family. Saving any of those choices resolves the warning for that family and path.
- Workflow-path warnings consider configured relative and explicit transitions, including cycles. They are advisory and do not attempt to predict arbitrary manual card moves.
- The conditional rule editor is fully usable on desktop and mobile. On phones, rule cards form a one-column flow; family, operation, model, and option controls remain reachable by touch without document-level horizontal scrolling.
- The step header places `Override session options` beside the fixed profile selector. Help explains changes in the active conversation and that they can remain active in later steps until another action changes them.
- The conditional rule editor is shown below the WIP controls only when `Override session options` is checked. The fixed profile selector and this checkbox are mutually exclusive.
- Agent-family choices in conditional rules come only from agent families represented by configured agent profiles; capability data for an unconfigured family does not create a new choice.
- Read-only synced workflows display their rules and carry-forward warnings but do not allow edits, matching existing workflow settings behavior.

See the [session settings design](../system-design/workflow-session-settings.md).

## Permissions

The same users who can edit a workspace workflow can create, change, or remove conditional session rules. Synced read-only workflows remain non-editable. Runtime application occurs as part of the authorized task workflow transition and does not add a separate user-facing mutation permission.

## Failure modes

- If the active session family does not match any rule, Kandev performs no configuration call, records no override, and proceeds with the step normally.
- A handoff or profile switch alone never causes a warning. A fresh session with nothing to undo proceeds silently.
- A matching rule applies best-effort by field. Unsupported or rejected models/options do not roll back successful fields and do not block the step's auto-start prompt.
- Any failed field produces one visible warning that identifies the step, agent family, failed fields, and values actually retained. Provider errors are sanitized before display.
- If a live field applies but its durable override cannot be persisted, Kandev warns that the value may not survive restart; other fields continue.
- If the session is not running but can be launched or resumed, Kandev records the requested overrides first so initialization applies them before the next prompt.
- If either restore targets an older session lacking a starting snapshot, even with later manual choices, Kandev changes nothing, warns that restoration is unavailable for that legacy or incomplete session, and continues the step.
- If an option captured in the original snapshot is no longer advertised, restoration skips that option, restores the remaining fields, and reports the skipped option in the warning.
- Capability discovery keeps the conditional editor readable and shows a localized, retryable status. While discovery is pending, coordinated save is blocked. After a failed discovery, the author may save the selected model without new or unverified option values; existing persisted rules remain visible, and failed discovery does not remove their saved option values.

## Persistence guarantees

- Workflow rules survive reload, workflow export/import, and backend restart through the existing workflow-step `events` JSON.
- Each session retains its starting configuration and manual choices across resume, backend restart and agent-process recreation. New-task selections are starting values. A start-step Set is excluded.
- Successful Set and both restoration results survive restart through explicit session runtime overrides.
- `keep` stores workflow author intent only; it writes no task-session runtime state.
- A provider update or profile edit does not rewrite either the starting snapshot or manual choices.
- Deleting the task session deletes its starting snapshot and manual choices (`user_session_settings`) with the session row.

## Scenarios

- **GIVEN** a task starts with any Codex profile and the next step has `Codex -> Luna / max`, **WHEN** the task enters that step, **THEN** the active session tab remains active and its model and reasoning effort change before the step prompt runs.
- **GIVEN** the same step also has a Claude rule and the task started with Claude, **WHEN** the task enters the step, **THEN** only the Claude rule applies to the active Claude session.
- **GIVEN** rules for Codex and Claude and a task that started with Grok, **WHEN** the task enters the step, **THEN** no settings change and the step proceeds without a no-match warning.
- **GIVEN** a Codex profile originally selected Sol while reasoning effort settled to the provider default High, and a prior Set changed both without manual edits, **WHEN** a later Codex rule restores user settings, **THEN** Kandev actively sets both Sol and High and persists both values.
- **GIVEN** a prior Codex rule changed settings and a reachable later step has no Codex decision, **WHEN** the author edits that later step, **THEN** the editor warns that the prior values may remain and offers Keep, both restore actions and Set.
- **GIVEN** that warning, **WHEN** the author chooses keep, **THEN** the warning resolves and entering the step performs no runtime mutation.
- **GIVEN** that warning, **WHEN** the author chooses Restore user settings, **THEN** the warning resolves and entering the step reapplies user settings before any auto-start prompt.
- **GIVEN** a workflow cycle can re-enter a step through both changed and original configuration paths, **WHEN** the author edits the step, **THEN** the editor conservatively reports that changed values may enter until the family has an explicit rule.
- **GIVEN** a matching rule whose model succeeds but one config option is rejected, **WHEN** the task enters the step, **THEN** the model remains changed, the prior option value remains, one visible warning describes the partial result, and auto-start continues.
- **GIVEN** B starts on Luna and the user chooses Mini, **WHEN** a later rule sets Sol and Restore original runs, **THEN** B returns to Luna. Restore user settings then returns B to Mini. A stays unchanged throughout.
- **GIVEN** a new task starts directly in a step with a matching `set` rule, **WHEN** its ACP session initializes, **THEN** Kandev captures the starting configuration before any rule, applies the rule, and sends the first prompt with the selected settings.
- **GIVEN** a legacy task session with no trustworthy original effective snapshot, **WHEN** a restore rule matches, **THEN** no value is guessed or changed and the conversation shows that restoration is unavailable.
- **GIVEN** a saved conditional-settings step, **WHEN** the workflow is exported and imported into another workspace with the same agent family capability, **THEN** the family rule, model, option values, and operations round-trip without profile matching.
- **GIVEN** a phone viewport, **WHEN** the author adds Codex and Claude rules and chooses model/config values, **THEN** every action is reachable by touch, the rule list has one vertical scroll owner, and the page has no horizontal overflow.
- **GIVEN** a step with no fixed profile override, **WHEN** the author leaves `Override session options` unchecked, **THEN** the conditional rule editor is not shown below the WIP controls.
- **GIVEN** the checkbox is selected, **WHEN** the rule editor opens, **THEN** it explains restoration in the active tab.
- **GIVEN** capability data for Codex and Grok but configured profiles only for Codex, **WHEN** the author adds a conditional rule, **THEN** the family selector offers Codex but not Grok.

## Out of scope

- Matching one specific agent profile rather than an agent family.
- Creating, switching, reactivating, or renaming task sessions.
- Changing agent credentials, CLI flags, permission mode, executor, environment, MCP configuration, or profile settings.
- Automatically restoring settings merely because a task leaves a step.
- Predicting arbitrary manual card moves in the editor's carry-forward analysis.
- Inferring, translating, or aliasing provider-specific model and option identifiers.
