import { areEnvVarsEqual } from "@/components/settings/profile-edit/profile-env-vars-section";
import { removedWorkspaceSlotIDs } from "@/lib/profile-env-slots";
import {
  createAgentAction,
  createAgentProfileAction,
  deleteAgentProfileAction,
  updateAgentAction,
  updateAgentProfileAction,
  updateAgentProfileMcpConfigAction,
} from "@/app/actions/agents";
import type {
  Agent,
  AgentProfile,
  McpServerDef,
  PermissionSetting,
  ModelConfig,
} from "@/lib/types/http";
import { arePermissionsDirty, permissionsToProfilePatch } from "@/lib/agent-permissions";
import { isProviderConfigDirty } from "@/components/settings/agent-profile-dirty";
import { areCLIFlagsEqual } from "@/lib/cli-flags";
import { areConfigOptionsEqual } from "@/lib/config-options";
import { t } from "@/lib/i18n";
import { toAgentProfilePayload } from "@/lib/api/domains/agent-profile-normalize";
import { areStringSetsEqual } from "@/lib/string-set-equality";
import type { ProfileFormData } from "@/components/settings/profile-form-fields";
import type { AgentCreationPublication } from "@/hooks/domains/settings/use-agent-creation-store-sync";

// The JSON key the MCP editor validates against — an identifier, interpolated
// into the parse error rather than written into the catalog.
const MCP_SERVERS_KEY = "mcpServers";

const profilePatchFieldMap: Array<[keyof ProfileFormData, keyof AgentProfile]> = [
  ["name", "name"],
  ["model", "model"],
  ["fallback_model", "fallbackModel"],
  ["auto_fallback", "autoFallback"],
  ["require_exact_model", "requireExactModel"],
  ["mode", "mode"],
  ["config_options", "configOptions"],
  ["allow_indexing", "allowIndexing"],
  ["auto_approve", "autoApprove"],
  ["cli_passthrough", "cliPassthrough"],
  ["cursor_mcp_auth_enabled", "cursorMcpAuthEnabled"],
  ["cursor_plugins_mcp_enabled", "cursorPluginsMcpEnabled"],
  ["mcp_selection_mode", "mcpSelectionMode"],
  ["mcp_selected_servers", "mcpSelectedServers"],
  ["copilot_selected_plugins", "copilotSelectedPlugins"],
  ["cli_flags", "cliFlags"],
  ["env_vars", "envVars"],
  ["command_prefix", "commandPrefix"],
  ["provider_kind", "providerKind"],
];

/**
 * Translates a ProfileFormData patch (snake_case form keys) into a
 * Partial<AgentProfile> (camelCase). Profiles in client state use the
 * canonical camelCase AgentProfile shape, so without this translation
 * patches like { cli_passthrough: true } would land as a new snake_case
 * key and the camelCase reader would never see them.
 */
export function toAgentProfilePatch(patch: Partial<ProfileFormData>): Partial<DraftProfile> {
  const next: Partial<DraftProfile> = {};
  for (const [formKey, profileKey] of profilePatchFieldMap) {
    if (patch[formKey] !== undefined) {
      (next as Record<string, unknown>)[profileKey] = patch[formKey];
    }
  }
  if (patch.devin_sandbox_inherited !== undefined) {
    next.devinSandboxInherited = patch.devin_sandbox_inherited;
  }
  return next;
}

/** Provider fields for a new profile; the backend creates its workspace slot. */
function providerPayloadFields(profile: DraftProfile) {
  const isOpenAI = (profile.providerKind ?? "") === "openai_compatible";
  const workspaceProvided =
    isOpenAI &&
    Boolean(profile.providerApiKeyWorkspaceProvided ?? profile.providerApiKeyWorkspaceSlotId);
  return {
    provider_kind: profile.providerKind ?? "",
    provider_base_url: isOpenAI ? (profile.providerBaseUrl ?? "") : "",
    provider_api_key_secret_id:
      isOpenAI && !workspaceProvided ? (profile.providerApiKeySecretId ?? "") : "",
    provider_api_key_workspace_provided: workspaceProvided,
  };
}

type DraftMcpConfig = {
  enabled: boolean;
  servers: string;
  dirty: boolean;
  error: string | null;
};

/**
 * Editable in-memory shape for an agent profile being created or edited
 * in the settings UI. Mirrors the canonical (camelCase) `AgentProfile`
 * with form-state extras. The save helpers translate this back to
 * snake_case at the API boundary.
 *
 * `allow_indexing` is kept as a snake_case form key so the permissions
 * map (which is keyed by snake_case agent metadata) flows through the
 * draft unchanged.
 */
export type DraftProfile = AgentProfile & {
  devinSandboxInherited?: boolean;
  allow_indexing?: boolean;
  auto_approve?: boolean;
  isNew?: boolean;
  mcp_config?: DraftMcpConfig;
};

export type DraftAgent = Omit<Agent, "profiles"> & { profiles: DraftProfile[]; isNew?: boolean };

function dynamicProfilePayload(profile: DraftProfile) {
  if (profile.kind !== "dynamic" && !profile.dynamic) return undefined;
  return toAgentProfilePayload(profile).dynamic;
}

export const parseProfileMcpServers = (raw: string): Record<string, McpServerDef> => {
  if (!raw.trim()) return {};
  const parsed = JSON.parse(raw) as unknown;
  if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) {
    throw new Error(t("agents:mcpConfigMustBeJsonObject"));
  }
  if (MCP_SERVERS_KEY in parsed) {
    const nested = (parsed as { mcpServers?: unknown }).mcpServers;
    if (!nested || typeof nested !== "object" || Array.isArray(nested)) {
      throw new Error(t("agents:mcpKeyMustBeJsonObject", { key: MCP_SERVERS_KEY }));
    }
    return nested as Record<string, McpServerDef>;
  }
  return parsed as Record<string, McpServerDef>;
};

type SaveMcpForProfileParams = {
  draftProfile: DraftProfile;
  targetProfileId: string;
  onToastError: (error: unknown) => void;
};

async function saveMcpForProfile({
  draftProfile,
  targetProfileId,
  onToastError,
}: SaveMcpForProfileParams) {
  if (!draftProfile.mcp_config?.dirty || !draftProfile.mcp_config.servers.trim()) return;
  try {
    const servers = parseProfileMcpServers(draftProfile.mcp_config.servers);
    await updateAgentProfileMcpConfigAction(targetProfileId, {
      enabled: draftProfile.mcp_config.enabled,
      mcpServers: servers,
    });
  } catch (error) {
    onToastError(error);
    throw error;
  }
}

function correlateCreatedProfiles(
  submitted: DraftProfile[],
  created: AgentProfile[],
): Map<string, string> {
  const mappings = new Map<string, string>();
  if (submitted.length === created.length) {
    submitted.forEach((profile, index) => mappings.set(profile.id, created[index].id));
    return mappings;
  }
  for (const profile of submitted) {
    const match = created.find((candidate) => candidate.name === profile.name);
    if (match) mappings.set(profile.id, match.id);
  }
  return mappings;
}

async function saveMcpForCreatedProfiles(
  draftAgent: DraftAgent,
  created: Agent,
  onToastError: (error: unknown) => void,
) {
  if (created.profiles.length === draftAgent.profiles.length) {
    for (let index = 0; index < draftAgent.profiles.length; index += 1) {
      await saveMcpForProfile({
        draftProfile: draftAgent.profiles[index],
        targetProfileId: created.profiles[index].id,
        onToastError,
      });
    }
    return;
  }
  for (const draftProfile of draftAgent.profiles) {
    const createdProfile = created.profiles.find((profile) => profile.name === draftProfile.name);
    if (!createdProfile) continue;
    await saveMcpForProfile({
      draftProfile,
      targetProfileId: createdProfile.id,
      onToastError,
    });
  }
}

function preservePendingMcpDrafts(draftAgent: DraftAgent, created: Agent): Agent {
  const submittedById = new Map<string, DraftProfile>(
    draftAgent.profiles.map((profile) => [profile.id, profile]),
  );
  const profileIds = correlateCreatedProfiles(draftAgent.profiles, created.profiles);
  const submittedByCreatedId = new Map(
    [...profileIds].map(([submittedId, createdId]) => [createdId, submittedById.get(submittedId)]),
  );
  return {
    ...created,
    profiles: created.profiles.map((profile) => {
      const pending = submittedByCreatedId.get(profile.id)?.mcp_config;
      return pending ? { ...profile, mcp_config: pending } : profile;
    }),
  };
}

export type EnsureProfilesFn = (
  agent: DraftAgent,
  displayName: string,
  defaultModel: string,
  permissions?: Record<string, PermissionSetting>,
) => DraftAgent;

export type CloneAgentFn = (agent: Agent) => DraftAgent;

export type SaveAgentCallbacks = {
  onToastError: (error: unknown) => void;
  currentAgentModelConfig: ModelConfig;
  permissionSettings: Record<string, PermissionSetting>;
  resolveDisplayName: (name: string) => string;
  upsertAgent: (
    agent: Agent,
    creation?: AgentCreationPublication,
    allowMissingAgent?: boolean,
  ) => Agent | void;
  setDraftAgent: (agent: DraftAgent | ((current: DraftAgent) => DraftAgent)) => void;
  ensureProfiles: EnsureProfilesFn;
  cloneAgent: CloneAgentFn;
  replaceRoute: (path: string) => void;
};

function buildCreateProfilePayload(profile: DraftProfile) {
  return {
    name: profile.name,
    model: profile.model,
    kind: profile.kind,
    fallback_model: profile.fallbackModel ?? "",
    auto_fallback: profile.autoFallback ?? false,
    mode: profile.mode,
    config_options: profile.configOptions ?? {},
    ...permissionsToProfilePatch(profile),
    cli_passthrough: profile.cliPassthrough ?? false,
    cursor_mcp_auth_enabled: profile.cursorMcpAuthEnabled ?? true,
    cursor_plugins_mcp_enabled: profile.cursorPluginsMcpEnabled ?? true,
    mcp_selection_mode: profile.mcpSelectionMode ?? "inherit",
    mcp_selected_servers: profile.mcpSelectedServers ?? [],
    copilot_selected_plugins: [...(profile.copilotSelectedPlugins ?? [])].sort(),
    cli_flags: profile.cliFlags ?? [],
    command_prefix: profile.commandPrefix ?? "",
    ...providerPayloadFields(profile),
    env_vars: profile.envVars ?? [],
    devin_sandbox_inherited: profile.devinSandboxInherited ?? false,
    dynamic: dynamicProfilePayload(profile),
  };
}

function changedCursorPreferences(profile: DraftProfile, savedProfile: AgentProfile) {
  const mcpAuth =
    (profile.cursorMcpAuthEnabled ?? true) === (savedProfile.cursorMcpAuthEnabled ?? true)
      ? undefined
      : (profile.cursorMcpAuthEnabled ?? true);
  const pluginsMcp =
    (profile.cursorPluginsMcpEnabled ?? true) === (savedProfile.cursorPluginsMcpEnabled ?? true)
      ? undefined
      : (profile.cursorPluginsMcpEnabled ?? true);
  const selectionMode =
    (profile.mcpSelectionMode ?? "inherit") === (savedProfile.mcpSelectionMode ?? "inherit")
      ? undefined
      : (profile.mcpSelectionMode ?? "inherit");
  const selectedServers = areStringSetsEqual(
    profile.mcpSelectedServers,
    savedProfile.mcpSelectedServers,
  )
    ? undefined
    : (profile.mcpSelectedServers ?? []);
  return {
    cursor_mcp_auth_enabled: mcpAuth,
    cursor_plugins_mcp_enabled: pluginsMcp,
    mcp_selection_mode: selectionMode,
    mcp_selected_servers: selectedServers,
  };
}

function buildUpdateProfilePayload(profile: DraftProfile, savedProfile: AgentProfile) {
  return {
    name: profile.name,
    model: profile.model,
    kind: profile.kind,
    fallback_model: profile.fallbackModel ?? "",
    auto_fallback: profile.autoFallback ?? false,
    mode: profile.mode,
    config_options: profile.configOptions ?? {},
    ...permissionsToProfilePatch(profile),
    cli_passthrough: profile.cliPassthrough ?? false,
    ...changedCursorPreferences(profile, savedProfile),
    copilot_selected_plugins: areStringSetsEqual(
      profile.copilotSelectedPlugins,
      savedProfile.copilotSelectedPlugins,
    )
      ? undefined
      : [...(profile.copilotSelectedPlugins ?? [])].sort(),
    cli_flags: profile.cliFlags ?? [],
    command_prefix: profile.commandPrefix ?? "",
    ...providerPayloadFields(profile),
    env_vars: profile.envVars ?? [],
    removed_workspace_secret_slot_ids: removedWorkspaceSlotIDs(
      savedProfile.envVars,
      profile.envVars ?? [],
    ),
    devin_sandbox_inherited: profile.devinSandboxInherited ?? false,
    dynamic: dynamicProfilePayload(profile),
  };
}

export async function saveNewAgent(draftAgent: DraftAgent, callbacks: SaveAgentCallbacks) {
  let created = await createAgentAction({
    name: draftAgent.name,
    workspace_id: draftAgent.workspace_id,
    profiles: draftAgent.profiles.map(buildCreateProfilePayload),
  });

  try {
    await saveMcpForCreatedProfiles(draftAgent, created, callbacks.onToastError);
  } catch (error) {
    const reconciled = preservePendingMcpDrafts(draftAgent, created);
    callbacks.upsertAgent(reconciled, { profiles: reconciled.profiles, ownerCreated: true });
    const savedDraft = callbacks.ensureProfiles(
      callbacks.cloneAgent(reconciled),
      callbacks.resolveDisplayName(reconciled.name),
      callbacks.currentAgentModelConfig.default_model,
      callbacks.permissionSettings,
    );
    const profileIds = correlateCreatedProfiles(draftAgent.profiles, reconciled.profiles);
    callbacks.setDraftAgent((current) =>
      mergeSavedAgentDraft(current, draftAgent, savedDraft, profileIds),
    );
    callbacks.replaceRoute(`/settings/agents/${encodeURIComponent(reconciled.name)}`);
    throw error;
  }

  if ((draftAgent.mcp_config_path ?? "") !== (created.mcp_config_path ?? "")) {
    created = await updateAgentAction(created.id, {
      mcp_config_path: draftAgent.mcp_config_path ?? "",
    });
  }
  callbacks.upsertAgent(created, { profiles: created.profiles, ownerCreated: true });
  const savedDraft = callbacks.ensureProfiles(
    callbacks.cloneAgent(created),
    callbacks.resolveDisplayName(created.name),
    callbacks.currentAgentModelConfig.default_model,
    callbacks.permissionSettings,
  );
  const profileIds = correlateCreatedProfiles(draftAgent.profiles, created.profiles);
  callbacks.setDraftAgent((current) =>
    mergeSavedAgentDraft(current, draftAgent, savedDraft, profileIds),
  );
  callbacks.replaceRoute(`/settings/agents/${encodeURIComponent(created.name)}`);
  return savedDraft;
}

async function saveExistingAgentPatch(draftAgent: DraftAgent, savedAgent: Agent) {
  const agentPatch: { workspace_id?: string | null; mcp_config_path?: string | null } = {};
  if ((draftAgent.workspace_id ?? null) !== (savedAgent.workspace_id ?? null)) {
    agentPatch.workspace_id = draftAgent.workspace_id ?? null;
  }
  if ((draftAgent.mcp_config_path ?? "") !== (savedAgent.mcp_config_path ?? "")) {
    agentPatch.mcp_config_path = draftAgent.mcp_config_path ?? "";
  }
  if (Object.keys(agentPatch).length > 0) {
    await updateAgentAction(savedAgent.id, agentPatch);
  }
  return agentPatch;
}

async function savePersistedProfile(
  profile: DraftProfile,
  savedProfile: AgentProfile,
  onToastError: (error: unknown) => void,
): Promise<AgentProfile> {
  await saveMcpForProfile({
    draftProfile: profile,
    targetProfileId: savedProfile.id,
    onToastError,
  });
  if (isProfileDirty(profile, savedProfile)) {
    return updateAgentProfileAction(profile.id, buildUpdateProfilePayload(profile, savedProfile));
  }
  const { mcp_config: _pendingMcp, ...persistedProfile } = savedProfile as DraftProfile;
  return persistedProfile;
}

async function saveExistingProfiles(
  draftAgent: DraftAgent,
  savedAgent: Agent,
  isCreateMode: boolean,
  onToastError: (error: unknown) => void,
): Promise<{
  profiles: AgentProfile[];
  persistedProfiles: DraftProfile[];
  profileIds: Map<string, string>;
}> {
  const savedProfilesById = new Map(savedAgent.profiles.map((p) => [p.id, p]));
  const nextProfiles: AgentProfile[] = isCreateMode ? [...savedAgent.profiles] : [];
  const profileIds = new Map<string, string>();
  const persistedProfiles: DraftProfile[] = [];
  const persistedSubmittedIds = new Set<string>();

  try {
    for (const profile of draftAgent.profiles) {
      const savedProfile = savedProfilesById.get(profile.id);
      if (!savedProfile) {
        const createdProfile = await createAgentProfileAction(
          savedAgent.id,
          buildCreateProfilePayload(profile),
        );
        profileIds.set(profile.id, createdProfile.id);
        persistedSubmittedIds.add(profile.id);
        persistedProfiles.push(
          profile.mcp_config
            ? { ...createdProfile, mcp_config: profile.mcp_config }
            : createdProfile,
        );
        await saveMcpForProfile({
          draftProfile: profile,
          targetProfileId: createdProfile.id,
          onToastError,
        });
        persistedProfiles[persistedProfiles.length - 1] = createdProfile;
        nextProfiles.push(createdProfile);
        continue;
      }
      profileIds.set(profile.id, savedProfile.id);
      const persistedProfile = await savePersistedProfile(profile, savedProfile, onToastError);
      persistedSubmittedIds.add(profile.id);
      persistedProfiles.push(persistedProfile);
      if (isCreateMode) {
        const index = nextProfiles.findIndex((item) => item.id === savedProfile.id);
        nextProfiles[index] = persistedProfile;
      } else {
        nextProfiles.push(persistedProfile);
      }
    }
  } catch (error) {
    if (persistedProfiles.length > 0) {
      throw new PartialProfileSaveError(
        error,
        persistedProfiles,
        persistedSubmittedIds,
        profileIds,
      );
    }
    throw error;
  }
  return { profiles: nextProfiles, persistedProfiles, profileIds };
}

class PartialProfileSaveError extends Error {
  constructor(
    readonly original: unknown,
    readonly persistedProfiles: DraftProfile[],
    readonly persistedSubmittedIds: Set<string>,
    readonly profileIds: Map<string, string>,
  ) {
    super("Profile creation only partially completed");
  }
}

function reconcilePartialProfileSave(
  draftAgent: DraftAgent,
  savedAgent: Agent,
  partial: PartialProfileSaveError,
  callbacks: SaveAgentCallbacks,
  isCreateMode: boolean,
) {
  const profilesById = new Map(savedAgent.profiles.map((profile) => [profile.id, profile]));
  for (const profile of partial.persistedProfiles) profilesById.set(profile.id, profile);
  const reconciled = {
    ...savedAgent,
    profiles: [...profilesById.values()],
  };
  const published = callbacks.upsertAgent(
    reconciled,
    isCreateMode ? { profiles: partial.persistedProfiles } : undefined,
  );
  const submitted = {
    ...draftAgent,
    profiles: draftAgent.profiles.filter((profile) =>
      partial.persistedSubmittedIds.has(profile.id),
    ),
  };
  const persistedIds = new Set(partial.persistedProfiles.map((profile) => profile.id));
  const draftSource = isCreateMode && published ? published : reconciled;
  const savedDraft = callbacks.ensureProfiles(
    {
      ...callbacks.cloneAgent(draftSource),
      profiles: draftSource.profiles.filter((profile) => persistedIds.has(profile.id)),
    },
    callbacks.resolveDisplayName(reconciled.name),
    callbacks.currentAgentModelConfig.default_model,
    callbacks.permissionSettings,
  );
  callbacks.setDraftAgent((current) =>
    mergeSavedAgentDraft(current, submitted, savedDraft, partial.profileIds, isCreateMode),
  );
}

async function deleteRemovedProfiles(draftAgent: DraftAgent, savedAgent: Agent) {
  for (const savedProfile of savedAgent.profiles) {
    const stillExists = draftAgent.profiles.some((p) => p.id === savedProfile.id);
    if (!stillExists) {
      await deleteAgentProfileAction(savedProfile.id);
    }
  }
}

export async function saveExistingAgent(
  draftAgent: DraftAgent,
  savedAgent: Agent,
  isCreateMode: boolean,
  callbacks: SaveAgentCallbacks,
) {
  const agentPatch = await saveExistingAgentPatch(draftAgent, savedAgent);

  let savedProfiles: Awaited<ReturnType<typeof saveExistingProfiles>>;
  try {
    savedProfiles = await saveExistingProfiles(
      draftAgent,
      savedAgent,
      isCreateMode,
      callbacks.onToastError,
    );
  } catch (error) {
    if (error instanceof PartialProfileSaveError) {
      reconcilePartialProfileSave(draftAgent, savedAgent, error, callbacks, isCreateMode);
      throw error.original;
    }
    throw error;
  }

  if (!isCreateMode) {
    await deleteRemovedProfiles(draftAgent, savedAgent);
  }

  const nextAgent = {
    ...savedAgent,
    workspace_id: draftAgent.workspace_id ?? null,
    mcp_config_path: draftAgent.mcp_config_path ?? "",
    profiles: savedProfiles.profiles,
  };
  callbacks.upsertAgent(
    nextAgent,
    isCreateMode ? { profiles: savedProfiles.persistedProfiles, agentPatch } : undefined,
  );
  const savedDraft = callbacks.ensureProfiles(
    callbacks.cloneAgent(nextAgent),
    callbacks.resolveDisplayName(nextAgent.name),
    callbacks.currentAgentModelConfig.default_model,
    callbacks.permissionSettings,
  );
  callbacks.setDraftAgent((current) =>
    mergeSavedAgentDraft(current, draftAgent, savedDraft, savedProfiles.profileIds),
  );
  if (isCreateMode) {
    callbacks.replaceRoute(`/settings/agents/${encodeURIComponent(savedAgent.name)}`);
  }
  return savedDraft;
}

export function mergeSavedAgentDraft(
  current: DraftAgent,
  submitted: DraftAgent,
  saved: DraftAgent,
  profileIds: ReadonlyMap<string, string> = new Map(),
  preserveOnlyEditedFields = false,
): DraftAgent {
  const currentById = new Map(current.profiles.map((profile) => [profile.id, profile]));
  const submittedBySavedId = new Map(
    submitted.profiles.map((profile) => [profileIds.get(profile.id) ?? profile.id, profile]),
  );
  const profiles = saved.profiles.map((savedProfile) => {
    const submittedProfile = submittedBySavedId.get(savedProfile.id);
    if (!submittedProfile) return savedProfile;
    const currentProfile = currentById.get(submittedProfile.id);
    if (!currentProfile || JSON.stringify(currentProfile) === JSON.stringify(submittedProfile)) {
      return savedProfile;
    }
    if (preserveOnlyEditedFields) {
      const edits = Object.fromEntries(
        Object.entries(currentProfile).filter(
          ([key, value]) =>
            JSON.stringify(value) !== JSON.stringify(submittedProfile[key as keyof DraftProfile]),
        ),
      );
      return { ...savedProfile, ...edits, id: savedProfile.id };
    }
    return { ...savedProfile, ...currentProfile, id: savedProfile.id };
  });
  const submittedIds = new Set(submitted.profiles.map((profile) => profile.id));
  profiles.push(...current.profiles.filter((profile) => !submittedIds.has(profile.id)));
  return { ...saved, ...current, id: saved.id, name: saved.name, profiles };
}

function isProfileCliConfigDirty(draft: DraftProfile, saved: AgentProfile): boolean {
  return (
    draft.cliPassthrough !== saved.cliPassthrough ||
    !areCLIFlagsEqual(draft.cliFlags ?? [], saved.cliFlags ?? []) ||
    (draft.commandPrefix ?? "") !== (saved.commandPrefix ?? "") ||
    isProviderConfigDirty(draft, saved) ||
    !areEnvVarsEqual(draft.envVars, saved.envVars)
  );
}

function isProfileIdentityDirty(draft: DraftProfile, saved: AgentProfile): boolean {
  return [
    (draft.kind ?? "concrete") !== (saved.kind ?? "concrete"),
    JSON.stringify(draft.dynamic ?? null) !== JSON.stringify(saved.dynamic ?? null),
    draft.name !== saved.name,
    draft.model !== saved.model,
    (draft.mode ?? "") !== (saved.mode ?? ""),
    (draft.fallbackModel ?? "") !== (saved.fallbackModel ?? ""),
    (draft.autoFallback ?? false) !== (saved.autoFallback ?? false),
  ].some(Boolean);
}

function isProfileSettingsDirty(draft: DraftProfile, saved: AgentProfile): boolean {
  return (
    areConfigOptionsEqual(draft.configOptions, saved.configOptions) === false ||
    (draft.cursorMcpAuthEnabled ?? true) !== (saved.cursorMcpAuthEnabled ?? true) ||
    (draft.cursorPluginsMcpEnabled ?? true) !== (saved.cursorPluginsMcpEnabled ?? true) ||
    (draft.mcpSelectionMode ?? "inherit") !== (saved.mcpSelectionMode ?? "inherit") ||
    !areStringSetsEqual(draft.mcpSelectedServers, saved.mcpSelectedServers) ||
    !areStringSetsEqual(draft.copilotSelectedPlugins, saved.copilotSelectedPlugins) ||
    arePermissionsDirty(draft, saved)
  );
}

export function isProfileDirty(draft: DraftProfile, saved?: AgentProfile): boolean {
  if (!saved) return true;
  return (
    isProfileIdentityDirty(draft, saved) ||
    isProfileSettingsDirty(draft, saved) ||
    isProfileCliConfigDirty(draft, saved)
  );
}
