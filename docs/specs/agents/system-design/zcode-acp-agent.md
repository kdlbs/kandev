---
status: draft
system: agents
requirements:
  - REQ-AGENTS-ZCODE-001
  - REQ-AGENTS-ZCODE-002
---

# ZCode model selection system design

## Purpose and boundaries

Agents owns the built-in descriptor, its runtime contract and model identity.
The local ZCode CLI runs the coding session. Kandev manages the
[independent ACP bridge](https://github.com/william0wang/zcode-acp)
through its pinned npm runtime catalog. It translates ACP to ZCode's own app-server protocol.
This keeps the existing agentctl ACP transport, profile storage, prompts and
permission handling. No new transport, database migration or API is needed.

## Requirement mapping

| Requirement | Design sections |
| --- | --- |
| REQ-AGENTS-ZCODE-001 | [Discovery](#discovery), [Model selection](#model-selection) |
| REQ-AGENTS-ZCODE-002 | [Model selection](#model-selection), [Task execution](#task-execution), [Recovery](#recovery) |

## Discovery

Add an enabled Go descriptor called `ZCodeACP` in `internal/agent/agents`
and register it through `registry.Registry.LoadDefaults`. Use the stable ID
`zcode-acp`, display name `ZCode` and order 26. Use the existing icon fallback
and product names for metadata. Implement `Agent` and `InferenceAgent`
directly, with `ManagedNPMRuntimeAgent`, empty install script and no
remote auth or passthrough declaration.

Check for npx on PATH and run a bounded `zcode --version` check. Share a
single in-flight check per executable across concurrent callers. One caller
can cancel its own wait without stopping another caller's discovery.
Discovery requires both and never downloads anything. The user installs
and authenticates ZCode. Declare `zcode-acp-server` in the managed runtime
catalog and `BuiltinManagedNPMRuntime`. Follow Muse's bridge pattern.
Use the selected version for `BuildCommand`, and the reviewed default for
`RuntimeConfig.Cmd` and `InferenceConfig.Command` before version resolution.

```sh
npx --yes --prefer-offline --prefix <private-prefix> zcode-acp-server@<version> server --backend zcode
```

Keep the existing npx allowlist and managed command validation. The package
exports two aliases. Set `ZCODE_ACP_BACKEND=zcode` as well, because the
server alias ignores subcommand flags. Use the existing Node runtime with
`ZCODE_ACP_RUNTIME=node` to avoid automatic recompilation or handover.
The reference combination is Node 24, npm package `zcode-acp-server@0.118.1`
and ZCode CLI 0.18.4.

## Model selection

The bridge uses the JavaScript entry path to locate ZCode's adjacent
provider catalog. Resolve paths in agentctl from the child environment for
sessions, probes and inference. Keep machine paths out of shared defaults.
Honor an explicit `ZCODE_BIN` first. Otherwise resolve
a linked `zcode.cjs` or a simple POSIX launcher that only executes Node
with that entry and forwards all arguments. Preserve the wrapper's Node
path unless `ZCODE_NODE` is set. Inspect only small regular files, never
evaluate shell code and leave other launchers to the bridge. Keep the bridge responsible
for provider availability. The bundled public model list alone does not
establish which options are selectable for an account.

Treat the single-choice BigModel startup catalog as provisional. After
`session/new`, recognize it by the model select's
`_meta.zcode.currentProviderId` of `builtin:bigmodel-coding-plan` and one
flat choice. Check the advertised agent method `zcode-credentials` with
`authenticate` before binding a fresh session, publishing a probe or using
one-shot inference. The bridge checks local readiness without starting login.
A local or mixed catalog can work without account credentials, so skip
the check for other catalog shapes. Project ACP rejection `-32000` as
authentication required. Keep other failures distinct. A missing method or
`-32601` retains normal session creation. Leave native restore unchanged.

Use the ACP probe's typed model select in `configOptions`. Treat each
[bridge option value](https://github.com/william0wang/zcode-acp/blob/main/docs/CONFIG-OPTIONS.md)
as opaque. For example, the observed value
`account:bigmodel-individual-coding-plan\GLM-5.3` includes one literal
backslash. Preserve its case, punctuation and provider through profile save,
reload, selection and readback. Display the advertised name including any
provider disambiguation. Never construct IDs from a label or treat a changed
provider prefix as equivalent. Do not ship a model list or a model CLI flag.

Use the existing profile editor and `ModelConfigSelector` with its desktop
popover and phone drawer. Keep the same options, saved value, exact-model
toggle and refresh behavior. Continue using the task chat, permission request
and launch error surfaces. There is no new web copy or provider-specific UI.

The executor's session catalog governs launch. For an advertised non-current
choice, `sessionmodel.Apply` uses `session/set_config_option` with config ID
`model`. Preserve the returned options and shared selection checks. A strict
profile requires the exact choice to be confirmed before the initial prompt.
Keep compatible warnings, fallback settings and intentional live overrides
under the [existing policy](../requirements/no-silent-model-fallback.md).
Never silently match Flash, a different account or an updated provider prefix
as the same requested identity. Offer a fresh selection when the ID changes.

## Task execution

Set `agent.ProtocolACP`, workspace working directory, default resource limits
and native session resume. Use the standard initialize, new, prompt, update,
cancel and negotiated resume/load paths. The observed bridge advertises HTTP
MCP, load and resume. Supply authorized MCP servers through ACP, respecting
the actual handshake. Keep the existing process manager responsible for exit
and cleanup. Do not create project configuration files.

Set `ZCODE_ACP_MODE=build` in `RuntimeConfig.Env` for fresh sessions and
verify the same default reaches utility launches through `RuntimeEnvFor`.
The bridge otherwise defaults to `yolo`. Explicit bridge file settings
(`session.mode`) take precedence over the environment. Explain this in
setup documentation and verify the reported mode. Never rewrite user files.
Use `emptyPermSettings` and the existing ACP approval policy for requests
that reach Kandev. ZCode controls which operations require a request.
Do not declare managed tool policy support or enable remote bridge services.

## Recovery

A clean-home probe of version 0.118.1 returned GLM-5.3 and build mode on
`session/new` but rejected explicit model application without a configured
provider. Do not infer authentication from discovery or a model label.
A failed probe, model application or prompt uses the corresponding existing
error surface. Preserve the saved profile and allow refresh after external
sign-in. Never retry a rejected selection by submitting the task on a
different model under exact policy.

Use existing probe and session diagnostics to distinguish binary failure,
empty options, selection rejection and authentication errors. Record sanitized
versions, method order, selected model and outcome in verification. Keep
credentials, raw protocol frames and provider files out of the repository.
The bridge runs with host permissions and can access ZCode credentials and
workspace content. Document the community dependency and its access alongside the setup steps.

## Related decisions

- [ACP compatibility dialects](../../../decisions/0044-acp-agent-compatibility-dialects.md)
- [Provider-neutral model catalog](../../../decisions/2026-11-03-provider-neutral-model-catalog.md)
- [Explicit profile strictness](../../../decisions/2026-09-15-explicit-profile-model-strictness.md)
