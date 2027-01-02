---
status: current
system: agents
created: 2026-09-29
updated: 2027-01-01
requirements:
  - REQ-AGENTS-PROFILE-DISCOVERY-001
  - REQ-AGENTS-PROFILE-DISCOVERY-002
  - REQ-AGENTS-PROFILE-DISCOVERY-003
  - REQ-AGENTS-PROFILE-DISCOVERY-004
  - REQ-AGENTS-PROFILE-DISCOVERY-005
---

# Profile capability discovery system design

## Purpose and boundaries

Profile capability discovery uses a validated host launch context for both baseline and model-dependent probes.
It extends the existing host utility boundary without changing session startup policy or managed package activation.

The current profile refresh calls `FetchDynamicModels(agentName, refresh)` and `ResolveAgentModelConfig` without profile launch settings.
Both paths reach `hostutility.buildProbeRequest`, which supplies only `agents.RuntimeEnvFor` and the managed inference command.
Session startup separately consumes `AgentProfileInfo.EnvVars`, `CLIFlagTokens`, and `CommandPrefixTokens`.

Observed regression: Codex ACP 2.0.0 starts bundled Codex 0.158.0 and omits GPT-6.1 Sol.
The same bridge with `CODEX_PATH` pointing to Codex 0.159.0 advertises that model.
These versions describe the reproduction, not a production rule or compatibility allowlist.

## Requirement mapping

| Requirement                      | Design sections                                       |
| -------------------------------- | ----------------------------------------------------- |
| REQ-AGENTS-PROFILE-DISCOVERY-001 | API and authority; Launch context; Probe execution    |
| REQ-AGENTS-PROFILE-DISCOVERY-002 | Cache identity and refresh; Failure and observability |
| REQ-AGENTS-PROFILE-DISCOVERY-003 | Editor state; Responsive behavior                     |
| REQ-AGENTS-PROFILE-DISCOVERY-004 | Cache identity and refresh; Editor state; Responsive behavior |
| REQ-AGENTS-PROFILE-DISCOVERY-005 | Saved login precedence |

## API and authority

Retain `GET /api/v1/agent-models/:agentName` for agent-wide discovery.
Add `POST /api/v1/agent-models/:agentName/probe` for profile discovery.
Extend the existing `POST /api/v1/agent-models/:agentName/resolve` with the same optional launch context.
Existing callers without that context retain the agent-wide behavior.

The new body contains `profile_id`, optional `launch_settings`, and `refresh`.
The resolve body also contains its existing `model`, `mode`, and `config_options` fields.
`launch_settings` is a typed snapshot containing exactly `env_vars`, `cli_flags`, and `command_prefix`.
These fields reuse profile DTO types. A supplied snapshot replaces all three launch-setting fields for this request only.
Empty arrays and an empty prefix explicitly clear inherited values. Reject incomplete snapshots and unknown fields.

- Saved profile: require an authorized concrete `profile_id`. Without a snapshot, load its current saved launch settings.
- Saved draft: authorize that profile, then validate the complete snapshot as an execution-setting edit.
- New draft: omit `profile_id`, require the complete snapshot, and enforce the existing authority to create that agent's profiles.
- Reject a profile whose agent differs from the route, a foreign profile, or a dynamic profile before spawning.
- Do not accept a package name, executable command, protocol, working directory, or raw secret value through a new special-purpose field.
- Resolve secret references on the server under existing secret-scope rules. Preserve ordinary literal environment values as profile input.

Require the same execution authority for both baseline and resolve requests with a launch context.
The legacy read endpoint must not become an alternate path for executing an unauthorized draft.
No changes to public MCP tool schemas are required. Context-free consumers retain their present behavior.

The response retains existing capability or model-option DTO fields and adds an opaque `context_revision` for profile requests.
It identifies the resolved launch context, not a database revision, and contains no raw environment or CLI values.

### Identity before the first profile save

The registry owns an agent's executable and inference identity.
An `agents` row owns persisted profile membership.
An enabled registered agent can therefore accept a new draft before its parent row exists.
Installation, authentication, and protocol failures retain their existing probe statuses.

The shared settings resolver distinguishes a new draft from a saved profile before persistence lookup:

- New draft: validate the registry entry and inference support without a parent-row lookup.
  Require the complete launch snapshot and the existing execution authority.
- Saved profile or saved-profile draft: require the persisted parent and validate the profile against its database ID.
  Retain the concrete, global profile restrictions and reject unavailable or mismatched records before execution.
- Both paths retain secret-scope validation, launch validation, managed runtime resolution, and existing disabled-agent checks.
  A saved-profile lookup failure never becomes a new draft.

Use the canonical registry ID in the new-draft scope: `<authorization-scope>:draft:<registry-id>`.
Use that scope whether or not a parent row already exists.
Saved profiles retain `<authorization-scope>:<profile-id>`.
The existing HMAC identity also includes the agent and complete effective launch context.
Parent creation must not change an otherwise identical draft scope or merge it with a saved profile's scope.

Apply this distinction to both `FetchProfileDynamicModels` and `ResolveAgentModelConfig` through their shared resolver.
The probe does not create an agent row, profile, task, or Kandev session.
Explicit Save remains responsible for persistence.
Availability listing and startup synchronization retain their existing responsibilities.

This corrects an implementation gap under AC-AGENTS-PROFILE-DISCOVERY-001.2.
It preserves the existing authority and persistence boundaries without a new ADR.
The [first-draft repair package](../../../plans/first-draft-profile-discovery/plan.md) records the reproduction and regression coverage.

## Launch context

Add a small typed resolver in the agent settings domain, shared by both profile endpoints.
Keep persistence lookup and authorization outside `hostutility`.
The resolver returns validated profile inputs, effective managed command identity, and resolved environment values.

Reuse `cliflags.Resolve`, `cliflags.ValidateCommandPrefix`, and `cliflags.Tokenise`.
Reuse the existing environment definition and secret-resolution primitives used by lifecycle launch.
Do not introduce a second precedence table or import the lifecycle manager into the settings controller.
If extraction is required, move the narrow pure resolution helper into the existing agent/common environment boundary.

Merge host runtime defaults and profile environment entries with the existing agent-profile precedence. A non-empty profile value or secret binding replaces a managed default with the same key. Ignore empty entries without a secret binding, matching session launch semantics.
Preserve `StripEnv` and managed npm project isolation.
Profile values must reach the child after inherited environment sanitization, exactly as supported by session launch.
Missing or inaccessible secret bindings fail before spawning. Do not copy the utility prompt path's omission of unresolved secrets.

Resolve the managed package command through `resolveInferenceCommand` on every request before cache lookup.
Append the validated CLI tokens once, and apply the validated prefix once.
The command uses the effective managed version. Profile fields cannot replace its trusted package identity.
Environment values such as `CODEX_PATH` remain provider-owned runtime inputs, without a Codex branch in Kandev.

## Probe execution

Extend the host utility probe input to accept an already-authorized launch context.
Populate `InferenceConfigDTO.Env`, `CLIFlags`, and `CommandPrefix` for both baseline and model-option resolution.
Keep the host temporary work directory and existing bounded process cleanup. Secondary subprocesses must also bound output-pipe waits and terminate descendants that retain those pipes after cancellation.
The ACP probe omits the dedicated model flag for initial discovery, then applies a requested model through existing session-model logic.
It must not strip user CLI flags that select a provider configuration or runtime.

`ACPInferenceExecutor.Probe` already calls `buildACPCommand` and `sanitizeEnvForAgent`.
Verify that command-prefix resolution selects the prefix executable consistently with prompt execution.
Preserve command allowlists and operator-defined command rules. Unsupported prefixes fail visibly instead of being ignored.

Audit secondary discovery commands, including OpenCode's `loadOpenCodeModels` refresh path.
They must receive the same applicable environment, prefix, and provider context or defer to the ACP snapshot.
Never merge a default-context secondary result into a profile snapshot.
Native protocol executors receive the same typed context only where their existing probe supports it.
An unsupported context returns a typed unsupported result without a default-context fallback.

Discovery creates no Kandev task/session and sends no model prompt.
A provider can internally allocate a temporary protocol session during the handshake, as it does today.
Cleanup terminates the owned process tree on success, timeout, cancellation, and failure.

The proposed [missing bundled Codex dependency extension](managed-npm-runtime-recovery.md#missing-bundled-codex-dependency)
qualifies the no-install rule only for an independently verified incomplete
managed runtime. The proposed [incomplete-cache extension](managed-npm-cache-recovery.md)
requires verified npm ENOENT for a missing execution-root manifest and matching installed package metadata. A missing executable link alone does not qualify. Both use the
same private-preparation owner. Their retry must preserve this document's launch context,
single-flight and late-result guards, and profile-only publication. Both
baseline discovery and dependent model-option resolution use that same bounded
recovery helper. It does not run a general runtime update or select another
binary.

## Saved login precedence

OpenCode v2 resolves saved credentials before environment keys. After a
successful `opencode-acp` profile probe, host utility checks the store only when
the resolved profile environment has a non-empty `OPENCODE_API_KEY` and no
command prefix is set.

The check runs only when the runtime that the probe launched is proven to be a
stable OpenCode v2 release that supports credential commands (2.1.2 or later,
the existing credential-provisioning floor). Identify it from the resolved
command, not from a second read of the runtime selection, which can change
during the probe:

- **Managed:** the command matches the managed launcher for the v2 package.
  Use the exact version in its package spec.
- **Native:** the command starts the native `opencode` binary. Use the family
  and version from `DetectOpenCodeNativeRuntime`. The selected family is not
  proof, because the binary on `PATH` can differ.

OpenCode v1, an older or prerelease v2, a missing version, a detection error, and
any other command shape mean unknown. Kandev does not run the export command for
them. One 10-second limit covers both native detection and the export command.

The check replaces the arguments of the resolved ACP command, from `acp` onward,
with `auth export --standalone`. It therefore uses the same native or managed
runtime. `--standalone` is required: without it the CLI queries the shared
background service, which reports that service's login and ignores the profile's
`XDG_DATA_HOME`. The command uses the profile environment and the existing
bounded host runner under the same 10-second limit.

Export output contains secrets. Decode only `integrationID` and `active`, then
discard the output. Never log stdout, stderr, labels, or IDs. An active entry for
`opencode` or `opencode-go` means the key can be overridden. A Console login uses
the `opencode` entry and can also serve Go, so the wording is "can use", not
"uses". Every error means unknown and produces no warning.

`ProfileCapabilityResult` carries `OverriddenEnvKey`, and the probe response
carries `overridden_env_key` with the value `OPENCODE_API_KEY`, or omits it. The
existing cache key already includes the profile environment. Refresh bypasses
the cache and repeats the check.

The editor shows the warning below the model and mode controls while
`discoveryState` is `ready`. A draft edit makes discovery stale and hides it.

## Cache identity and refresh

Separate profile observations from the existing agent-wide capability cache.
Use a bounded in-memory profile cache with the existing five-minute resolution TTL and at most 256 entries.
Evict least-recently-used entries. Cache successful snapshots and explicit unsupported results, but not transient failures.

One context identity includes authorization scope, concrete profile identity or new-draft scope, agent identity, protocol,
effective managed command/version, ordered arguments, prefix tokens, resolved environment, strip policy, and discovery generation.
Model-option keys additionally include the model, mode, and canonical option map.
Environment map order is irrelevant. Argument and prefix order is significant.

Derive the server identity with an HMAC using a process-local random key.
Resolve secret references before hashing, including their current values, but never retain those values in cache keys or results.
Do not return or log an ordinary hash of a credential. Only the opaque context identity can cross response boundaries.
The launch request holds resolved values only for its bounded execution lifetime.

Refresh bypasses matching entries and increments the generation for that complete authorized launch context. Keep context-generation tracking bounded to 256 entries with least-recently-used eviction; an evicted revision is stale and cannot validate an in-flight result.
Refresh in one profile does not change revisions or cache entries for another profile.
An older in-flight operation can finish, but cannot cache or return a result after its context generation changes.
Runtime activation advances a separate agent-wide generation and invalidates profile contexts for that agent as well as the existing agent-wide caches.
Capture that generation before resolving the managed command and recheck it after resolution so a command snapshot that spans activation is rejected.
Re-resolve runtime identity and secrets on each API call, including cache hits.
Check both generations before cache reads, cache writes, and returning probe results.
Serialize generation changes with profile-cache reads and writes so invalidation cannot race a stale cache publication.
Single-flight work shares only an identical authorized context and generation.
Reuse existing bounded host-instance operation admission; do not create an unbounded process pool.

The frontend keys profile state by profile identity, its complete launch-settings snapshot, and current model context.
Keep literal settings out of module-global cache keys and diagnostics. Use component-local draft generations and opaque server revisions.
A cache lookup for a profile must never fall back to `AvailableAgent.model_config` as authoritative profile data.
Agent-wide results can identify the agent, while the saved model label remains visible during profile discovery.

### Baseline resolution seeding and cache reuse

When `ProbeProfileCapabilities` succeeds (`StatusOK`) with a non-empty `CurrentModelID`, `setProfileCapabilityIfCurrent` also seeds `profileCache.setResolution` under the same `modelGenerationMu` and `profileFlightMu` currency check.
Seed the resolution entry for `(revision, CurrentModelID, mode="")` and, when `CurrentModeID` is non-empty, also for `(revision, CurrentModelID, mode=CurrentModeID)`, using request keys with empty `ConfigOptions` and the baseline snapshot's resolved options.
This keeps `DynamicModelsResponse` unchanged while turning the subsequent initial `POST /resolve` for an unchanged default model and mode into an immediate cache hit without spawning a second ACP probe process.

For `AC-AGENTS-PROFILE-DISCOVERY-004.1` and `AC-AGENTS-PROFILE-DISCOVERY-004.2`, `useProfileModelOptions` resolves options by `(launchKey, context_revision, selectedModel, profile.mode)` and omits `profile.config_options` from `buildOptionsRequestKey` and `optionRequest`.
Selecting a resolved option value or reconciling invalid saved values after a model switch therefore preserves the resolved snapshot and does not start another probe.
`useProfileModelOptions` keeps a component-local `Map<string, ModelOptionsState>` (scoped to the hook instance, never module-global, and cleared when `profileIdentity`, `launchKey`, or `context_revision` changes) so returning to a previously resolved `(model, mode)` reuses its snapshot immediately with no loading flash.
Explicit `refreshModelConfig` bypasses the component-local entry for the current key and requests a fresh snapshot.
`useCandidateModelOptions` omits `refresh: true` when calling `resolveAgentModelConfig` so candidate previews hit `profileCache` and do not advance `profileContextGenerations[baseRevision]` or cause `contextRevisionMismatch` on the active profile.

## Editor state

`useProfileFormCapabilities` passes the complete launch-settings draft to `useProfileModelCapabilities`.
Extend the profile form data boundary where environment fields currently live outside the narrowed model-selection type.
Thread profile identity from the route and distinguish a saved baseline from a new draft.

On opening a saved profile, request one baseline snapshot using saved settings.
Resolve dependent options only for the same launch context and selected model.
On a launch-setting edit, increment the local draft generation and mark results stale.
Do not spawn on each keystroke or automatically replay the previous model-option request against a partial draft.
The existing Refresh action explicitly probes the current draft, then resolves dependent options for that context.
A model change can resolve automatically after the launch context has a successful baseline.

Use these states: loading, ready, stale, and failed.
While stale or loading, retain the selected model label and draft values but disable unverified model/option choices.
Show progress in each affected field. Retry uses the current draft, not a captured older one.
Ignore late responses after navigation, profile switch, launch edit, or newer refresh.
Replace matching snapshots atomically; do not merge choices from two contexts.

Refresh alone never selects a model or rewrites the draft.
Preserve the existing reconciliation rules after an explicit model change with a complete matching snapshot.
Do not add a save deadlock for environment-only changes or a missing runtime.
Such edits can be saved under existing profile validation while discovery remains stale or failed.
Existing pending model-option reconciliation continues to gate a newly selected model's save.
Gateway profiles retain their current discovery bypass and provider-authentication behavior.
Workflow-only callers retain the existing resolver unless they explicitly carry a concrete profile context.

## Responsive behavior

Reuse the current profile route, selector, refresh button, and status panel.
The nearest shipped example is `mobile-agent-profile-config-selector.spec.ts` with `ModelConfigSelector`.
Keep the same model/option hierarchy and shared state on desktop and phone.
Hints and recovery actions wrap beneath the corresponding selector on phones and use the page's existing scroll owner.
Touch actions keep at least 44px targets; fine-pointer controls retain their existing compact dimensions.
The existing picker owns its internal scrolling, dismissal, and focus return.
This change does not introduce a new overlay, navigation path, or fixed action region.

For AC-AGENTS-PROFILE-DISCOVERY-003.5, replace the oversized labelled
`RefreshCapabilitiesButton` with an icon Button using the shared standard icon
sizing. Remove its `min-h-11`, `sm:min-h-9`, full-width and padding overrides;
the primitive owns 28px desktop and 44px phone/coarse-pointer dimensions. Retain
`profile-refresh-capabilities`, the translated `agents:refreshCapabilities`
accessible name, tooltip, busy spinner, disabled state, and refresh callback.
Error/status content must not stretch the action or move it above the selector's
baseline. Preserve the existing recovery behavior.

`CapabilitiesRow` keeps model, optional mode, and refresh aligned on desktop.
On phones, place model and refresh together, with the optional mode below;
the existing profile page owns scrolling. Cover both mode-present and
mode-absent rows, stale/loading/error states, keyboard activation, touch targets,
and containment. Full profile configuration and model-option behavior remain
available. The sizing correction is delivered by
[Task 04](../../../plans/first-run-agent-setup/task-04-profile-refresh.md).

### Inline selector loading feedback

For 003.6-003.8, distinguish profile discovery from dependent option resolution
in `profile-capabilities-row.tsx`. Use `discoveryState`, not the combined
`capabilities.isLoading`, to drive model and optional mode together. Keep
the shared option-only behavior below for `configIsLoading`. Do not start
additional requests or alter cache, reconciliation, or save eligibility.

During profile discovery use noninteractive field previews where the triggers
normally sit. Render known draft values at normal contrast using matching
display metadata when available, otherwise the actual identifier. Never infer
a value from the profile name or an unrelated catalog. Use a short skeleton
only for missing values. Reuse the inline loading affordance with localized
checking text visible on phones too, no chevron, reduced-motion support and
one polite announcement for the shared check. Keep the compact Refresh action
aligned to the fields independently of their hints.

In the profile editor, place `ModelDiscoveryNote` under the model and the
existing mode description under mode. Preserve provider exceptions and command
access. Keep `profile-capability-status` and its state observable without a
visible loading or ready paragraph. For failed discovery, pair field warning
icons with one visible explanation and Retry wired to `refresh`; preserve
specific login, installation, policy, stale and model-option recovery paths.
Do not rely on hover to explain a failure.

Use `PermissionToggleRow`'s existing auto-approval discriminator and checked
value to show a neutral border, amber triangle and conditional high-risk badge.
Keep its associated label, warning description, dirty state and switch behavior.
Limit the restyling to the full profile editor, not compact setup or onboarding.

For `AC-AGENTS-PROFILE-DISCOVERY-004.4` and `AC-AGENTS-PROFILE-DISCOVERY-004.5`, move model-option resolution progress onto `ModelConfigSelectorTrigger` so normal loading creates zero vertical layout shift across profile settings, workflow session configuration, and onboarding:

- Pass `isLoading={configOptionsLoading}` to `ModelConfigSelectorTrigger`.
- While loading, set `aria-busy="true"` and `data-loading="true"` on the trigger button and apply a restrained primary-accent border and surface tint (`border-primary/50 bg-muted/25 transition-colors duration-150`) that stays distinct from the green `data-settings-dirty` container border and red destructive states.
- On `variant="field"`, keep the truncated model label on the left and render a trailing inline status indicator (`data-testid="model-config-resolution-loading"`, `role="status"`) containing `<Spinner className="size-3.5 shrink-0 text-primary" />`, localized short text (`agents:loadingModelOptionsShort`, visible from `sm:` upward via `hidden sm:inline`), and a screen-reader label (`agents:resolvingModelOptions` via `sr-only sm:hidden`) before the chevron.
- On `variant="compact"`, replace `IconChevronDown` with `<Spinner className="size-3.5 shrink-0" />` so compact toolbar width remains stable.
- `ModelConfigResolutionStatus` returns `null` while loading or probing and remains below the selector exclusively for actionable error and recovery states (`failed`, `auth_required`, `policy_unverified` with Retry).
- Preserve `settingsControlClassName` height (`28px` desktop fine pointer, at least `44px` phone/coarse pointer), single scroll ownership, zero horizontal document overflow, and `motion-reduce:animate-none` legibility. Inside the open picker (`ModelConfigSelectorContent`), retain the existing selected-row spinner and `model-config-options-loading` row while an uncached model resolves.

## Failure and observability

Validation failures identify fields without echoing values.
Secret, authorization, missing-executable, unsupported-context, provider-authentication, and timeout failures use sanitized statuses.
No failure retries through agent defaults, clears a saved selection, or activates another runtime.
When a profile probe reports required authentication or a missing provider, preserve the existing login and host-terminal recovery actions with refresh on desktop and phone. Phone actions retain 44px touch targets.

The current ACP probe logs its complete command. Profile flags can contain credentials.
Remove that raw-argument logging from this path before forwarding profile settings.
Audit native and secondary probe logs too. Log provider identity, context revision, cache outcome, elapsed time, and stable failure class only.
Never log environment values, secret references with contents, raw arguments, or raw provider stderr.
Do not add profile IDs or context digests as metric labels.

## Persistence and compatibility

No database schema change and no persisted capability cache are required.
Draft discovery never writes profile data. Backend restart clears runtime caches.
Agent-wide startup probes and managed runtime candidate validation retain their trusted default context.
The live executor remains authoritative under the existing exact-model and fallback policy.
A host-only path such as `CODEX_PATH` can still be invalid on a remote executor.

## Related contracts and delivery

- [Model-aware resolution decision](../../../decisions/2026-08-07-model-aware-provider-capability-resolution.md)
- [Managed version selection](../../../decisions/2026-08-12-validated-managed-runtime-version-selection.md)
- [Explicit model strictness](../../../decisions/2026-09-15-explicit-profile-model-strictness.md)
- [Profile requirements](../requirements/profile-capability-discovery.md)
- [Implementation plan](../../../plans/profile-capability-discovery/plan.md)
- [Compact profile refresh delivery](../../../plans/first-run-agent-setup/plan.md)
- [Generic launch wrapper implementation plan](../../../plans/generic-launch-wrappers/plan.md)
- [First-draft profile discovery repair](../../../plans/first-draft-profile-discovery/plan.md)
- [Profile model options caching and inline loading UX](../../../plans/profile-model-options-cache-and-ux/plan.md)
- [Inline profile checks](../../../plans/profile-inline-checks/plan.md)
- [OpenCode account separation](../../../plans/opencode-account-separation/plan.md)

A global `CODEX_PATH` workaround cannot describe two differently configured profiles.
Overwriting the agent-wide cache would leak one profile's catalog into another profile.
The scoped context extends existing discovery contracts; this design preserves the rationale without a separate ADR.

The draft [generic wrapper design](generic-launch-wrappers.md) defines the planned extension to wrapper admission and runtime-path preparation.
It preserves trusted child-command admission and this document's discovery authority, cache, and failure contracts.
Until that package is implemented, unsupported prefixes retain the existing refusal behavior.
