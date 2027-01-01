import type { NetworkPolicyRule } from "@/lib/api/domains/settings-api";
import type {
  GitIdentityMode,
  GitIdentityState,
} from "@/components/settings/profile-edit/remote-credentials-card";
import type { AdditionalNetworkRow } from "@/components/settings/profile-edit/use-docker-networks-form-state";
import { applyDockerNetworks } from "@/components/settings/profile-edit/build-docker-network-config";
import {
  applySpriteResources,
  type SpriteResources,
} from "@/components/settings/profile-edit/sprite-resources";
import {
  splitSpriteLogin,
  AUTH_MODE_CONFIG_KEY,
  type AgentAuthMode,
} from "@/components/settings/profile-edit/executor-profile-baselines";
import {
  LLM_PROXY_BINDINGS_CONFIG_KEY,
  hasLLMProxyBindings,
  serializeLLMProxyBindings,
  type LLMProxyBindingsDraft,
} from "@/components/settings/profile-edit/llm-proxy-binding-draft";

export type BuildProfileConfigInput = {
  isRemote: boolean;
  isSprites: boolean;
  isDocker: boolean;
  isLocalDocker: boolean;
  authMode: AgentAuthMode;
  networkPolicyRules: NetworkPolicyRule[];
  spriteResources: SpriteResources;
  remoteCredentials: string[];
  configBundleIds: string[];
  agentEnvVars: Record<string, string | null>;
  /** Applied proxy bindings; absent or empty omits the profile key. */
  llmProxyBindings?: LLMProxyBindingsDraft;
  gitIdentityMode: GitIdentityMode;
  localGitIdentity: GitIdentityState;
  gitUserName: string;
  gitUserEmail: string;
  dockerfile: string;
  imageTag: string;
  allowUserNamespaces: boolean;
  primaryNetwork: string;
  primaryGwPriority: string;
  additionalNetworks: AdditionalNetworkRow[];
};

/** Configuration owned by the create form's Remote Credentials card. */
export type BuildRemoteProfileConfigInput = Pick<
  BuildProfileConfigInput,
  | "authMode"
  | "remoteCredentials"
  | "configBundleIds"
  | "agentEnvVars"
  | "llmProxyBindings"
  | "gitIdentityMode"
  | "localGitIdentity"
  | "gitUserName"
  | "gitUserEmail"
>;

export function buildProfileConfig(
  input: BuildProfileConfigInput,
): Record<string, string> | undefined {
  const { isRemote, isSprites, networkPolicyRules } = input;
  const config: Record<string, string> = isRemote ? buildRemoteProfileConfig(input) : {};
  if (isSprites && networkPolicyRules.length > 0) {
    config.sprites_network_policy_rules = JSON.stringify(networkPolicyRules);
  }
  applySpriteResources(config, isSprites, input.spriteResources);
  applyDockerCreateConfig(config, input);
  return Object.keys(config).length > 0 ? config : undefined;
}

/**
 * Builds the profile configuration owned by the Remote Credentials card.
 * Creation always records the displayed mode, including the default choice.
 */
export function buildRemoteProfileConfig(
  input: BuildRemoteProfileConfigInput,
): Record<string, string> {
  const config: Record<string, string> = { [AUTH_MODE_CONFIG_KEY]: input.authMode };
  const { login, methods } = splitSpriteLogin(input.remoteCredentials);
  if (login) config.sprites_github_login = login;
  if (methods.length > 0) {
    config.remote_credentials = JSON.stringify(methods);
  }
  if (input.configBundleIds.length > 0) {
    config.agent_config_bundles = JSON.stringify(input.configBundleIds);
  }
  const nonNullEnvVars = Object.fromEntries(
    Object.entries(input.agentEnvVars).filter(([, value]) => value != null),
  );
  if (Object.keys(nonNullEnvVars).length > 0) {
    config.remote_auth_secrets = JSON.stringify(nonNullEnvVars);
  }
  if (input.llmProxyBindings && hasLLMProxyBindings(input.llmProxyBindings)) {
    config[LLM_PROXY_BINDINGS_CONFIG_KEY] = serializeLLMProxyBindings(input.llmProxyBindings);
    config[AUTH_MODE_CONFIG_KEY] = "managed";
  }
  const effectiveName =
    input.gitIdentityMode === "local"
      ? input.localGitIdentity.userName.trim()
      : input.gitUserName.trim();
  const effectiveEmail =
    input.gitIdentityMode === "local"
      ? input.localGitIdentity.userEmail.trim()
      : input.gitUserEmail.trim();
  if (effectiveName) config.git_user_name = effectiveName;
  if (effectiveEmail) config.git_user_email = effectiveEmail;
  return config;
}

function applyDockerCreateConfig(
  config: Record<string, string>,
  input: BuildProfileConfigInput,
): void {
  if (input.isDocker && input.dockerfile.trim()) {
    config.dockerfile = input.dockerfile;
  }
  if (input.isDocker && input.imageTag.trim()) {
    config.image_tag = input.imageTag.trim();
  }
  if (input.isLocalDocker && input.allowUserNamespaces) {
    config.allow_user_namespaces = "true";
  }
  applyDockerNetworks(config, input);
}
