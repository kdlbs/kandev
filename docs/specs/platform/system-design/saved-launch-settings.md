---
status: draft
system: platform
created: 2026-12-25
requirements:
  - REQ-PLATFORM-SAVED-LAUNCH-SETTINGS-001
  - REQ-PLATFORM-SAVED-LAUNCH-SETTINGS-002
owners:
  - kandev
---

# Saved launch settings system design

## Requirement mapping

| Criteria | Section |
| --- | --- |
| 001.1-.3, 001.5 | Record format |
| 001.4 | Frozen samples |
| 002.1, 002.4, 002.5 | Availability check |
| 002.2 | Reporting an unavailable choice; Removing a saved choice |
| 002.3 | Chat line |

The [decision](../../../decisions/2026-12-25-versioned-launch-settings.md) records
the rationale.

## Record format

`SessionRuntimeConfig` and `SessionOriginalEffectiveConfiguration` in
`internal/task/models` gain one additive JSON field, `version`. They back these
metadata keys:

- Task: `initial_session_runtime_config`.
- Session: `runtime_config`, `runtime_config_overrides`, `user_session_settings`,
  `starting_config_seed` and `original_effective_config`.

A value-receiver `MarshalJSON` stamps the current version, so existing writers
need no change. Loaders accept typed values, rehydrated maps and the historical
string map, then run ordered migrations from the stored version. The 0 to 1 step
keeps all values. `IsZero` ignores the version.

Existing field names stay at the top level, because SQL model summaries, web
readers and older releases use them. Typed and rehydrated forms of one record
must have equal canonical JSON for compare-and-swap writes and list digests.

Both types share one decoder and these rules:

| Stored input | Result |
| --- | --- |
| No version, or a version that is not a positive integer | Read as format 0 |
| Version newer than the running Kandev | Read the known fields; the next write saves the current format |
| Only a version, without settings | No record (`ok` is false) |
| Historical string map | `model`, `mode` and `version` never become options |

Reading a newer format is best effort, so a rollback keeps the session usable.
A zero value encodes as `{"version":1}`; writers continue to delete zero records.

The task-list digest is computed from the JSON as stored. A legacy seed therefore
keeps its digest until it is rewritten. Compare-and-swap callers must pass the raw
stored value as the expected value. A re-encoded record cannot match a legacy row.

## Frozen samples

`internal/task/models/testdata/launch_settings/` holds an input and an expected
result for each version. Tests load every sample, compare a fully populated
record with the newest sample, and pin the JSON field set to the version.

## Availability check

Add one function in the lifecycle package. It takes the agent ID, a verified
catalog, an option ID and a saved value. It resolves the value through
`startupOptionValue`, which includes the Codex speed rule, and returns the value
to send. It reports `unavailable` only when:

- `uniqueConfigOption` finds the option; and
- a `select` has at least one choice and none equals the resolved value, or a
  resolved `boolean` value is neither `true` nor `false`.

Any other evidence means available. The function never reads an agent version.

Startup applies it in `applyProfileSessionLayers` and
`applyRuntimeSessionLayers`. The skip happens before the catalog's current value
is cleared, so later layers and the chat line still see that value.

Restore applies it in `restoreSessionRuntimeConfigWithClient`, using
`typeEvidence` from the active session. That function gains the Codex speed
equivalence by using the same resolver. It still sends every available value,
even when it already matches. An unavailable value sends no option request and
does not fail the restore. A refused request keeps its existing handling.

`restoreSessionRuntimeConfigWithClient` also serves the process-restart fallback,
MCP reconfiguration and Cursor MCP recovery. They inherit the same behavior.
`reapplySessionConfigAfterWorkspaceRebind` is excluded, because it replays values
that the running agent just reported and does not read saved choices.

## Reporting an unavailable choice

An unavailable value is reported only when all of these are true:

- The same option ID and value are in `runtime_config_overrides`, read through
  `sessionWorkspaceInfo`. This covers inherited settings, which
  `applyStartingSessionSeed` can move into the profile layer. It ignores a seed
  value that a different override supersedes, and any profile-only value.
- No model was requested, or the requested model was applied exactly. Every other
  `ModelSelectionOutcome`, including a provider default, a configured fallback
  and a unique variation, suppresses the report.
- The provider-restored policy is not active.

Startup and restore publish one dedicated `session_models` event with the data key
`launch_settings_unavailable`. It follows `publishWorkflowSessionConfigFailures`.
Each entry has the option ID, option name, original saved value, current value
and current choice name. The event carries the model ID and settings generation
from the model snapshot used for availability checks; it does not carry the full
catalog.

Startup publishes after the option layers finish, whether or not
`SettleConfigOptions` is ready. Restore publishes after all settings succeed. The
event is host-generated, so it does not pass through the context reset buffer for
agent events.

## Removing a saved choice

`handleSessionModelsEvent` handles the report before the ordinary model snapshot
stale check, then returns. This lets a report for the same generation as the
stored model snapshot be handled while still fencing older sources and model
generations. For a same-attempt report from an older model generation, the
handler ordinarily ignores it. It may apply the report when the newer stored
snapshot uniquely identifies the option and its current catalog proves the
reported value unavailable. If the option is missing or duplicated, its choices
are empty, the value remains current or offered, or the option type cannot
establish that the value is unavailable, the older report remains stale. The
compare-and-delete still preserves any saved value that no longer matches the
report. The event does not reach the unsettled-startup gate, and does not change
`acp_model_state` or `runtime_config`.

The handler uses `UpdateTaskSessionRuntimeConfigIfCurrentRoute` and rechecks the
model generation inside that transaction. It deletes an option from
`runtime_config_overrides`, `user_session_settings` and `starting_config_seed`
only where the stored value still equals the original reported value.
`runtime_config` continues to follow provider reports.

The same transaction records the removed options in a pending notice marker.
Persist the status message with a deterministic ID, then clear the marker only
after the transcript write succeeds. A replayed report or later `session_models`
event retries pending notices; idempotent creation prevents duplicate lines.
After removal, publish the existing session state event with the unchanged state
and refreshed metadata so the browser does not compare later model reports with
the deleted choice until a reload.

If the session metadata write fails, keep the saved value and show no line. If
the message write fails after removal, keep the pending notice marker for retry.
A duplicate report after a successful message write removes nothing and creates
no second line.

## Chat line

When the update removes at least one override, persist one status message with
kind `launch_settings_unavailable` and the removed options in ID order. A small
sibling component of `status-message.tsx` renders them with the default muted style:

```text
Effort changed from max to High. max is no longer available.
```

- Several options appear as consecutive sentences in the same message.
- The option name falls back to its ID, and the current choice name to its value.
  The old value is shown as saved, because its name is no longer known.
- Without a known current value, the sentence says that the agent default is used.
- Names and values are provider text. Apply the existing safe-label check. Use
  generic localized copy when an option has no safe label.

Copy uses i18next in all supported locales. Desktop and phone share the component,
and the text wraps.
