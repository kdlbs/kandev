import type { ProfileFormData } from "@/components/settings/profile-form-fields";
import { profilePermissionValues } from "@/lib/agent-permissions";
import type { AgentProfile, PermissionSetting } from "@/lib/types/http";

export function toProfileFormData(
  profile: AgentProfile & { devinSandboxInherited?: boolean },
  permissionSettings: Record<string, PermissionSetting>,
): ProfileFormData {
  const pv = profilePermissionValues(profile, permissionSettings);
  return {
    name: profile.name,
    model: profile.model,
    fallback_model: profile.fallbackModel ?? "",
    auto_fallback: profile.autoFallback ?? false,
    require_exact_model: profile.requireExactModel ?? false,
    mode: profile.mode ?? "",
    config_options: profile.configOptions ?? {},
    auto_approve: pv.auto_approve,
    allow_indexing: pv.allow_indexing,
    cli_passthrough: profile.cliPassthrough,
    cursor_mcp_auth_enabled: profile.cursorMcpAuthEnabled ?? true,
    cursor_plugins_mcp_enabled: profile.cursorPluginsMcpEnabled ?? true,
    mcp_selection_mode: profile.mcpSelectionMode ?? "inherit",
    mcp_selected_servers: profile.mcpSelectedServers ?? [],
    copilot_selected_plugins: profile.copilotSelectedPlugins ?? [],
    cli_flags: profile.cliFlags ?? [],
    env_vars: profile.envVars ?? [],
    devin_sandbox_inherited: profile.devinSandboxInherited,
    command_prefix: profile.commandPrefix ?? "",
    provider_kind: profile.providerKind ?? "",
  };
}
