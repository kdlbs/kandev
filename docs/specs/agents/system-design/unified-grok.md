---
status: current
system: agents
requirements:
  - REQ-AGENTS-GROK-001
  - REQ-AGENTS-GROK-002
  - REQ-AGENTS-GROK-003
---

# Unified Grok CLI system design

## Purpose and boundaries

Agents owns the executable, provider capabilities and profile defaults. Reuse the [runtime manager](runtime-update-manager.md) and [dynamic provider options](../requirements/dynamic-provider-options.md). Existing settings and task consumers keep their provider-neutral contracts.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| REQ-AGENTS-GROK-001 | [Runtime selection](#runtime-selection) |
| REQ-AGENTS-GROK-002 | [Profile transition](#profile-transition) |
| REQ-AGENTS-GROK-003 | [Transport and permissions](#transport-and-permissions) |

## Runtime selection

Keep GrokACP and CursorACP registered under their current IDs. Resolve grok on the executor for discovery, checks, inference and launches. Never register the generic agent alias. Match the unified channel and leading 2.x semantic version in grok version --json, ignoring the embedded public version. Retain the old Grok launch path for recognized 1.x. Only a distinct verified Cursor executable qualifies for legacy launch. Unknown binaries get setup guidance.

On supported Unix prepare targets download the [unified installer](https://docs.grok.com/build/whats-new) from https://x.ai/cli/unified/install.sh to a temporary file, check failures, clean up, export the installed path and verify the resulting version. Keep externally owned installs manual. Replace Grok's npm release lookup with the existing native check runner and a Grok parser for grok update --check --json. Reuse bounded output, isolated environment, binary identity, timeout and cache invalidation. Do not start a second background loop.

Require successful exit, one complete JSON object, matching running and installed versions, valid latest version and consistent updateAvailable boolean. Return unknown on mismatch, unsupported checks or failure. Refresh on explicit retry. Show grok update for manual use. Document grok update --version VERSION and the two channel transitions (cursor-agent update --channel grok and grok update --channel unified) only for clients supporting them. Offer fresh setup if unsupported. Never execute migration during discovery.

### Identity, installation and version evidence

Swap GrokACP and CursorACP DisplayOrder values to 13 and 20. Use backend ordering for onboarding and Settings. Compare resolved file identity and checked version output. Suppress the legacy entry when cursor-agent points at grok or reports unified Grok even through a distinct wrapper. Require a separate date-and-build Cursor version for legacy detection. Keep existing profile records accessible if binaries disappear. Never invoke an unknown candidate as a chat agent.

Use LocalInstallAgent for the trusted Unix local job, with a fixed installer URL, private temporary download, checked exit, cleanup on cancellation and post-install verification. Keep InstallScript a single copyable shell line for onboarding and remote prepare, using a subshell with a cleanup trap and checked download, then export PATH and verify unified Grok. Reject unsupported hosts without falling through to a Unix script.

In Adapter.Initialize and both host utility buildInitProbeFields call paths pass the provider identity to a shared acpcompat helper. Prefer nonempty AgentInfo.Version. Only for grok-acp accept a valid semantic version from initialize result _meta.agentVersion when standard info is absent or blank. Propagate it through probe storage to observedRuntimeVersion and EffectiveVersion. For host CLI details use HostCLIAgent with a version-only grok version --json parser. Keep installed CLI and observed running versions distinct. A missing observation cannot establish that an active process matches the executable.

### Read-only status and retry

Declare NativeUpdateCheckAgent on GrokACP. Remove the npm source from RuntimeReleaseSource and use https://docs.grok.com/build/whats-new for guidance. NativeUpdateCheckContext.EnvKeys includes HOME, PATH and XDG_CONFIG_HOME. Sources fingerprints the resolved home .grok/config.toml and .grok/bin/grok symlink alongside the existing launcher and target identity. Include the observed channel in the cache identity, invalidate on channel or install changes and exclude auth files. Bound the version probe like the check. Compare the observed ACP version with native JSON in normalizeNativeUpdateCheck, including a stale process after an upgrade.

For manual runtimes show Retry in RuntimeUpdateGuidanceSurface via the manager and runtime policies. Do not rely on the managed update control. An explicit authorized Grok retry invokes InvalidateNativeUpdateCheck for grok-acp then requests fresh status, bypassing the failure TTL. Disable while pending and ignore stale completions. Passive reads retain caching. Preserve existing runner cancellation and coalescing, including when a waiting caller disconnects.

## Profile transition

In Settings > Agents and onboarding label Cursor legacy. No agent carries a recommended label. Open the concrete profile editor with an unsaved Grok draft from a Cursor row. Resolve model variants through existing Cursor normalization. Match only exact advertised base IDs and supported option values, mapping effort to reasoning_effort where valid. Display dropped settings and require an explicit choice on ambiguity. Start with fresh Grok auth, server and permission defaults. Copy no flags, secrets, executable overrides or global defaults. Cancel discards the draft. Save once through normal profile creation with a distinct ID. Retain input on validation or network failure. No schema change or session reassignment.

Use grok login --device-auth or existing Grok credential delivery. Refresh the executor and profile scoped catalog after authentication or binary change. Ignore stale responses after switching profiles. Keep grok --no-auto-update agent stdio for chat and inference. Prefer session/new configOptions and models, falling back to acpcompat.NormalizeSessionConfig for missing options. Apply changes via session/set_config_option, replace dependent controls from the response and reconcile legacy metadata through ConfigAfterModelChange. Never retain a hidden effort setting across models. Preserve session/set_mode and session/load. A rejected switch keeps the last confirmed state visible.

### Concrete editor and migration rules

Use installed-agent-card and agent-profiles-section to navigate from a selected Cursor profile to /settings/agents/grok-acp?mode=create with only the source profile ID as additional navigation context. Resolve it against accessible saved Cursor profiles. Reject missing or cross-provider sources and offer a blank draft. Use the concrete agent profile page, profile-form-fields, SettingsSaveProvider and agent-save-helpers. Leave the virtual dynamic router untouched.

Add a tested TypeScript helper with parity fixtures for ParseVariantModelID and MigrateCursorModel from acpcompat/cursor.go. Accept only the supported grammar and exact catalog values. Never guess on conflicting, duplicate or unrecognized parameters. List omitted field names without values for cursor_force, --force, cli_flags, env_vars, cursor_mcp_auth_enabled, cursor_plugins_mcp_enabled, mcp_selection_mode, mcp_selected_servers, command_prefix, provider_kind, fallback_model, require_exact_model and elevated permissions. Never copy a source ID into a write.

On sign-in completion invalidate discovery and model/config caches for grok-acp on the selected executor and issue a fresh provider capability probe without a saved profile ID. Bind results to the current draft generation. Keep the draft unsaved and offer retry on failure. Repeat after binary replacement.

### ACP model switching

Record typed option IDs before normalization at session creation and reload. In dialect_grok.go bypass grokModelChangeRequest and grokConfigChangeRequest legacy RPCs for advertised typed options. Use applySessionModelWithConfigOptions for the typed model and session/set_config_option for advertised fast or reasoning_effort. On 1.x without typed options or method-not-found (-32601) use session/set_model for model and validated legacy effort metadata only. Never emulate fast. Mark unsupported options unavailable. Never retry invalid values, auth errors or MODEL_SWITCH_INCOMPATIBLE_AGENT via the legacy path. Use formatGrokSetModelError on both paths. Commit model and returned option set together after success. Drop missing fast and reasoning_effort including cached selections. Only synthesize metadata options on the legacy path.

## Transport and permissions

In acpdbg parseInitResult read v1 agentCapabilities.mcpCapabilities with legacy capabilities fallback. Prefer agentInfo.version, then Grok _meta.agentVersion. Preserve v2 parsing. Include headers as an empty array in the HTTP sentinel. Record delivery, initialize, tools/list and tool calls independently.

Follow [ADR 0014](../../../decisions/0014-passthrough-mcp-injection-strategies.md) with StandardPassthrough and a Grok strategy for unified CLI. Launch grok with --model and only add --always-approve for the dedicated explicit toggle. Never translate Cursor --force or duplicate agentctl approval. Use project .grok/config.toml in isolated worktrees with scoped server references. Refuse collisions, symlinks, shared unsafe paths or unsupported transports before writing. Do not persist literal secrets in tracked files. Use environment references for sensitive values. Remove only unchanged session-owned artifacts on exit or failed launch. Preserve existing files and global configuration. Keep chat MCP on the ACP wire.

### Exclusive local materialization

Restrict terminal support to local unified Grok. Reject SSH and remote PreparePassthrough before file or environment delivery, with a return to chat. Derive isolation in the lifecycle manager from the execution's verified managed worktree record, canonical root equal to WorkspacePath, and exclusive session ownership. A UseWorktree request alone is insufficient. Refuse reused shared roots, missing proof and competing claims. Carry verified isolation into PassthroughPaths. Hold the workspace claim through cleanup.

Add an exclusive-create policy to PassthroughConfigFile for Grok. In manager_passthrough.go handle it before generic skip, JSON merge and overwrite. Under the ownership lock open beneath the verified root without following symlinks, create a private .grok directory if absent and create config.toml exclusively with mode 0600. Treat any existing target, escaping path, symlink component, unsupported transport or failed write as a launch error. Support stdio and HTTP only. Record ownership, identity and content digest and roll back partial writes. Cleanup under the same lock only when identity and content still match. Leave replacements untouched. Offer a fresh isolated worktree or chat.

Use TOML basic strings containing literal `${KANDEV_GROK_MCP_0_HEADER_0}` and `${KANDEV_GROK_MCP_0_ENV_0}` in header and environment values, respectively. Allocate distinct names by server and field index, provide values only through PassthroughArtifacts.Env and reject name collisions. Use equivalent references for sensitive URLs and arguments or reject unrepresentable values. Confirm actual CLI expansion using synthetic credentials. Never write secrets to disk or logs.

Declare PermissionKeyGrokAlwaysApprove (grok_always_approve) with PermissionApplyMethodCLIFlag, CLIFlag --always-approve, Default false, PassthroughOnly true and ACPEquivalent pointing users to the ACP auto-approve control. Filter saved flags on mode changes and enforce the restriction at launch. Verify neither inference nor chat receives this flag.

## Failure and recovery

Use localized inline errors with retry or a return to chat. Keep focus on the affected field and restore the trigger after cancellation. Reuse stacked settings controls and a scrollable body with reachable actions on phones. Refresh status after external upgrades. Log only provider ID, version, check reason and protocol stage. Keep credentials, raw frames and command output out of product logs.
