---
status: draft
system: plugins
requirements:
  - REQ-PLUGINS-AGENT-PROFILE-MODEL-WRITE-001
created: 2026-12-23
owners:
  - Fclem
---

# Guarded Agent Profile Model Write System Design

## Purpose and boundaries

This design adds one conditional write to the plugin Host. The plugin system owns
the wire contract and the permission. Profile storage and validation stay in
`internal/agent/settings`, and model discovery stays in
`internal/agent/hostutility`. Paths are relative to `apps/backend/` unless they
start with `pluginsdk/`.

Kandev stores only concrete model IDs. No launch, resume, workflow or picker code
changes. The
[decision record](../../../decisions/2026-12-23-plugin-model-access-boundary.md)
explains why.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-PLUGINS-AGENT-PROFILE-MODEL-WRITE-001` | [Contract](#contract), [Control flow](#control-flow), [Security](#security) |

## Contract

The RPC is `ReplaceAgentProfileModel` in `kandev.plugin.v1.Host`. The SDK exposes
it as an optional Host extension in `pluginsdk/agent_profile_model.go`:

```go
writer, ok := pluginsdk.AgentProfileModels(host)
result, err := writer.Replace(ctx, pluginsdk.ReplaceProfileModelInput{
    ProfileID: id, Field: pluginsdk.ProfileModelStart, Expected: old, Model: new,
})
```

`AgentProfile` gains `FallbackModel`, `Kind`, `Enabled` and `RequireExactModel`,
so that a plugin can form a valid request from `AgentProfiles().List`. `Kind` is
`concrete` or `dynamic`. The Host derives it from the profile's agent.

| Situation | Result |
| --- | --- |
| Saved value equals the expected one, and the profile offers the new model | `replaced` with the new value |
| Saved value already equals the new model | `unchanged` |
| Saved value is anything else | `conflict` with the saved value |
| Unknown field, or an empty expected or new value | `InvalidArgument` |
| Profile is missing, deleted or owned by a workspace | `NotFound` |
| Dynamic profile, custom provider, Copilot Fusion start model, exact-model rule violated, or model not offered | `FailedPrecondition` |
| The profile's models cannot be checked now, or the profile was saved during the check | `Unavailable` |
| Capability not declared | `PermissionDenied` |
| Older host | `Unimplemented` |

A plugin acts on the status code. The message is a fixed sentence for its user.
The call is safe to retry: a repeated call finds the new model and returns
`unchanged`.

## Control flow

`settings/controller.Controller.ReplaceProfileModel` performs these steps:

1. Check the request, load the profile, and refuse a dynamic profile or a custom
   provider.
2. Return `unchanged` or `conflict` if the saved value is not the expected one.
   No discovery starts in this case. Then refuse a start model that
   `cliflags.ValidateFusion` does not allow: Copilot Fusion needs the `auto` model.
3. Discover what the profile offers with a `plugin:<id>` authorization scope.
   Results are cached for five minutes, and a miss starts one probe. See
   [Old model lists](#old-model-lists) for a list that lacks the model.
4. Apply `validateRequireExactModelPolicy` and
   `validateClaudeExactModelAliasConflict` to the resulting start model.
5. Run one conditional statement. The fallback variant uses its own column:

   ```sql
   UPDATE agent_profiles SET model = ?, user_modified = 1, updated_at = ?
   WHERE id = ? AND deleted_at IS NULL AND model = ? AND updated_at = ?
   ```

6. If no row changed, read the profile again. Return `unchanged` or `conflict`,
   or `Unavailable` if the model is still the expected one. If a row changed, log
   the plugin, profile, field and both models, and call `broadcastProfileUpdated`.

`store.ReplaceAgentProfileModel` replaces `UpdateAgentProfileModelIfEmpty`. The
adoption of a probed model is the same statement with an empty expected value. It
has no `updated_at` condition and leaves `user_modified` as it is.

`user_modified` marks a customized profile. Without it, the startup sync would
restore the default model and name of a profile that Kandev created.

### Models of the host account

`FetchProfileDynamicModels` adds the models that the agent's command-line tool
lists for the host account, and those hide the profile's own entries with the same
ID. For Codex, a profile with another account would appear to offer models that it
does not have. `ReplaceProfileModel` therefore uses `probeProfileModels`, the part
of `FetchProfileDynamicModels` before that merge.

### Old model lists

A session can report a model that the cached list does not have yet. If the list
lacks the requested model and its discovery ran at least one minute ago
(`profileModelRefreshAge`), the Host discovers once more with `Refresh` and
decides on the new list. If that discovery fails, the answer is `Unavailable`.

The age comes from the list itself, so no other state is needed. A list that this
call has just discovered is recent and is not discovered twice. The refreshed list
replaces the old one, so a plugin that keeps asking for an unknown model starts
the agent at most once a minute per profile. A failed discovery is not cached, so
the next call tries again.

A refresh makes older discoveries of the same context obsolete. The context
contains the `plugin:<id>` scope, so a model picker that loads at the same time is
not affected. Another call of the same plugin for the same profile can get
`Unavailable` and is safe to repeat.

A `refresh` field on the request was not selected. Every plugin would have to know
when a refusal is out of date, and the Host would still need the limit.

### Concurrent saves

`updated_at` is the version of the profile that step 1 loaded. A save during the
check can change the account, environment, secret references or provider, and so
the models that the profile offers. Such a save stops the write. An unrelated
save, such as a new name, does too, and a repeated call then succeeds. A new value
behind the same secret reference is not detected.

The statement writes one setting, so it cannot undo another one. A Settings
save that read the profile earlier writes the whole row later and can restore the
old model. That is acceptable: the person's save wins.

## Failure and recovery

Every discovery status other than `ok` is `Unavailable`, including an agent that
is not installed or does not support profile discovery. A profile that uses
workspace secrets has no value for them outside a workspace, so it is
`Unavailable` too. The discovery error stays in the host log.

If the plugin is disabled, has crashed or is uninstalled, profiles keep their
concrete models and sessions start as usual.

## Persistence

No table, column or migration is added.

## Security

- The capability is `api_write: agent_profiles` in the manifest. Profiles belong
  to the whole instance, so a workspace grant does not fit.
- The RPC is in `hostCallCallerExempt` beside `ListAgentProfiles`, because a
  plugin's background work has no live caller. The Host never uses the identity
  of a person who happens to be present.
- Discovery resolves the profile's personal global secrets without a user, as a
  background session start does. An organization secret needs a signed-in user,
  so such a profile is `Unavailable`. The plugin receives only the outcome.
- The Host does not publish `agent_profile.updated` on the event bus. That
  payload contains the profile's environment variables, and plugins can subscribe
  to it.

## Compatibility

All wire changes are additive to `kandev.plugin.v1`. A plugin that calls the
method sets `min_kandev_version` to the first release that contains it.

## Related decisions

- [Plugins change saved models, not launches](../../../decisions/2026-12-23-plugin-model-access-boundary.md)
- [Plugin Host data API](../../../decisions/0043-plugin-host-data-api.md)
