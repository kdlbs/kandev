import type { AgentProfile } from "@/lib/types/agent-profile";
import type {
  Agent,
  AvailableAgent,
  Executor,
  ExecutorProfile,
  Repository,
} from "@/lib/types/http";
import type { AgentProfileOption } from "@/lib/state/slices/settings/types";
import { isHostSetupAgent } from "@/lib/host-setup-agent";

const HOST_EXECUTOR_TYPES = new Set(["local", "local_pc", "worktree"]);
const CREDENTIAL_SCOPE_ENV_VARS = new Set([
  "HOME",
  "USERPROFILE",
  "CLAUDE_CONFIG_DIR",
  "CLAUDE_CODE_OAUTH_TOKEN",
  "ANTHROPIC_API_KEY",
  "ANTHROPIC_AUTH_TOKEN",
  "ANTHROPIC_BASE_URL",
  "ANTHROPIC_BEDROCK_BASE_URL",
  "CLAUDE_CODE_USE_BEDROCK",
  "CLAUDE_CODE_USE_VERTEX",
  "CLAUDE_CODE_USE_FOUNDRY",
  "AWS_PROFILE",
  "AWS_ACCESS_KEY_ID",
  "AWS_SECRET_ACCESS_KEY",
  "CODEX_HOME",
  "CODEX_PATH",
  "CODEX_API_KEY",
  "OPENAI_API_KEY",
  "OPENAI_BASE_URL",
  "OPENAI_ORG_ID",
  "OPENAI_PROJECT_ID",
]);

// Other agents have no fixed list, so any credential-shaped key counts.
const CREDENTIAL_SCOPE_KEY = /(_API_KEY|_TOKEN|_SECRET|_BASE_URL|_HOME|_CONFIG_DIR)$/;

type HostSetupProfile = Pick<
  AgentProfile,
  | "id"
  | "kind"
  | "cliPassthrough"
  | "cliFlags"
  | "commandPrefix"
  | "providerKind"
  | "providerBaseUrl"
  | "providerApiKeySecretId"
  | "envVars"
>;

/**
 * A task setup result is valid only for the concrete profile and executor
 * settings that share the default credentials checked on the Kandev host.
 */
export function matchesTaskHostSetupContext({
  profileId,
  executorProfileId,
  profiles,
  configuredAgents,
  executors,
  availableAgents,
  selectedRepositories,
  repositories,
}: {
  profileId: string;
  executorProfileId: string;
  profiles: AgentProfileOption[];
  configuredAgents: Agent[];
  executors: Executor[];
  availableAgents: AvailableAgent[];
  selectedRepositories?: Array<{ repositoryId?: string; localPath?: string }>;
  repositories?: Repository[];
}): boolean {
  if (!profileId || !executorProfileId) return false;
  const match = resolveHostSetupProfile(profileId, profiles, configuredAgents);
  if (!match) return false;

  const executorMatch = findExecutorProfile(executors, executorProfileId);
  if (
    !executorMatch ||
    !HOST_EXECUTOR_TYPES.has(executorMatch.profile.executor_type ?? executorMatch.executor.type)
  ) {
    return false;
  }
  if (hasCredentialScopeOverride(match.name, executorMatch.profile.env_vars)) return false;
  if (hasSelectedRepositoryCredentialBindings(selectedRepositories ?? [], repositories ?? [])) {
    return false;
  }

  return availableAgents.some((agent) => agent.name === match.name && agent.available);
}

function hasSelectedRepositoryCredentialBindings(
  selections: Array<{ repositoryId?: string; localPath?: string }>,
  repositories: Repository[],
): boolean {
  return selections.some((selection) => {
    let repository: Repository | undefined;
    if (selection.repositoryId) {
      repository = repositories.find((candidate) => candidate.id === selection.repositoryId);
    } else if (selection.localPath) {
      repository = repositories.find((candidate) => candidate.local_path === selection.localPath);
    }

    // A selected workspace repository must be present in the resolved launch
    // context before host credentials can be claimed as the task's credentials.
    if ((selection.repositoryId || selection.localPath) && !repository) {
      return true;
    }
    return Boolean(repository?.secret_bindings?.length);
  });
}

function resolveHostSetupProfile(
  profileId: string,
  profiles: AgentProfileOption[],
  configuredAgents: Agent[],
): Agent | undefined {
  const option = profiles.find((profile) => profile.id === profileId);
  if (!option) return undefined;

  const agent = configuredAgents.find((candidate) => candidate.id === option.agent_id);
  if (!agent || agent.name !== option.agent_name) return undefined;

  const profile = agent.profiles.find((candidate) => candidate.id === profileId) as
    | HostSetupProfile
    | undefined;
  if (
    !profile ||
    profile.kind === "dynamic" ||
    !usesDefaultProfileCredentials(agent.name, profile)
  ) {
    return undefined;
  }
  return agent;
}

function usesDefaultProfileCredentials(agentName: string, profile: HostSetupProfile): boolean {
  return (
    !profile.cliPassthrough &&
    profile.cliFlags.length === 0 &&
    !profile.commandPrefix?.trim() &&
    (!profile.providerKind || profile.providerKind === "native") &&
    !profile.providerBaseUrl?.trim() &&
    !profile.providerApiKeySecretId &&
    !hasCredentialScopeOverride(agentName, profile.envVars)
  );
}

function hasCredentialScopeOverride(
  agentName: string,
  envVars: Array<{ key: string }> | undefined,
): boolean {
  const host = isHostSetupAgent(agentName);
  return Boolean(
    envVars?.some((envVar) => {
      const key = envVar.key.toUpperCase();
      return CREDENTIAL_SCOPE_ENV_VARS.has(key) || (!host && CREDENTIAL_SCOPE_KEY.test(key));
    }),
  );
}

function findExecutorProfile(
  executors: Executor[],
  executorProfileId: string,
): { executor: Executor; profile: ExecutorProfile } | undefined {
  for (const executor of executors) {
    const profile = executor.profiles?.find((candidate) => candidate.id === executorProfileId);
    if (profile) return { executor, profile };
  }
  return undefined;
}
