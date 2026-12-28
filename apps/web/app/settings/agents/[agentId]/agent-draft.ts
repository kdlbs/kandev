import { buildDefaultPermissions } from "@/lib/agent-permissions";
import { seedDefaultCLIFlags } from "@/lib/cli-flags";
import { generateUUID } from "@/lib/utils";
import { DEVIN_AGENT_ID, newDevinProfileDefaults } from "@/lib/devin-profile-settings";
import { agentProfileId as toAgentProfileId } from "@/lib/types/ids";
import type { AgentProfileKind } from "@/lib/types/agent-profile";
import type { Agent, AgentDiscovery, AvailableAgent, PermissionSetting } from "@/lib/types/http";
import type { DraftAgent, DraftProfile } from "./agent-save-helpers";

export const defaultMcpConfig: NonNullable<DraftProfile["mcp_config"]> = {
  enabled: false,
  servers: '{\n  "mcpServers": {}\n}',
  dirty: false,
  error: null,
};

export const createDraftProfile = (
  agentId: string,
  agentName: string,
  agentDisplayName: string,
  defaultModel: string,
  permissionSettings?: Record<string, PermissionSetting>,
): DraftProfile => {
  const kind: AgentProfileKind = agentName === "dynamic" ? "dynamic" : "concrete";
  const devinDefaults = agentName === DEVIN_AGENT_ID ? newDevinProfileDefaults({}) : undefined;
  return {
    id: toAgentProfileId(`draft-${generateUUID()}`),
    kind,
    dynamic:
      kind === "dynamic"
        ? {
            version: 1,
            candidates: [],
            midTurnFailoverEnabled: false,
            failedRouteAutoRetryEnabled: false,
            failedRouteAutoRetryMax: 1,
          }
        : undefined,
    agentId,
    name: "",
    agentDisplayName,
    model: defaultModel,
    mode: devinDefaults?.mode ?? "",
    envVars: devinDefaults?.envVars ?? [],
    ...buildDefaultPermissions(permissionSettings ?? {}),
    cliPassthrough: false,
    cursorMcpAuthEnabled: true,
    cursorPluginsMcpEnabled: true,
    cliFlags: seedDefaultCLIFlags(permissionSettings ?? {}),
    createdAt: new Date().toISOString(),
    updatedAt: new Date().toISOString(),
    isNew: true,
    mcp_config: { ...defaultMcpConfig },
  };
};

export const cloneAgent = (agent: Agent): DraftAgent => ({
  ...agent,
  workspace_id: agent.workspace_id ?? null,
  mcp_config_path: agent.mcp_config_path ?? "",
  profiles: agent.profiles.map((profile) => ({ ...profile })) as DraftProfile[],
});

export const ensureProfiles = (
  agent: DraftAgent,
  agentDisplayName: string,
  defaultModel: string,
  permissionSettings?: Record<string, PermissionSetting>,
): DraftAgent => {
  if (agent.profiles.length > 0) return agent;
  return {
    ...agent,
    profiles: [
      createDraftProfile(agent.id, agent.name, agentDisplayName, defaultModel, permissionSettings),
    ],
  };
};

export function buildInitialAgent(
  decodedKey: string,
  savedAgent: Agent | null,
  discoveryAgent: AgentDiscovery | undefined,
  availableAgents: AvailableAgent[],
  isCreateMode: boolean,
): DraftAgent | null {
  if (!decodedKey) return null;
  const resolve = (name: string) => availableAgents.find((item) => item.name === name);
  const displayName = (name: string) => resolve(name)?.display_name ?? "";
  const defaultModel = (name: string) => resolve(name)?.model_config?.default_model ?? "";
  const permissions = (name: string) => resolve(name)?.permission_settings;

  if (savedAgent) {
    const agentDraft = isCreateMode
      ? {
          ...savedAgent,
          workspace_id: savedAgent.workspace_id ?? null,
          mcp_config_path: savedAgent.mcp_config_path ?? "",
          profiles: [],
          isNew: false,
        }
      : cloneAgent(savedAgent);
    return ensureProfiles(
      agentDraft,
      displayName(savedAgent.name),
      defaultModel(savedAgent.name),
      permissions(savedAgent.name),
    );
  }
  if (!discoveryAgent) return null;

  const draft: DraftAgent = {
    id: `draft-${generateUUID()}`,
    name: discoveryAgent.name,
    workspace_id: null,
    supports_mcp: discoveryAgent.supports_mcp,
    mcp_config_path: discoveryAgent.mcp_config_path ?? "",
    profiles: [],
    created_at: new Date().toISOString(),
    updated_at: new Date().toISOString(),
    isNew: true,
  };
  return ensureProfiles(
    draft,
    displayName(draft.name),
    defaultModel(draft.name),
    permissions(draft.name),
  );
}
