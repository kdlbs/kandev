import type { NetworkPolicyRule } from "@/lib/api/domains/settings-api";
import type { ExecutorType } from "@/lib/types/http";
import type { AdditionalNetworkRow } from "@/components/settings/profile-edit/use-docker-networks-form-state";
import { serializeAdditionalNetworks } from "@/components/settings/profile-edit/build-docker-network-config";
import {
  splitSpriteLogin,
  AUTH_MODE_CONFIG_KEY,
  type AgentAuthMode,
} from "./executor-profile-baselines";
import {
  LLM_PROXY_BINDINGS_CONFIG_KEY,
  hasLLMProxyBindings,
  llmProxyBindingsEqual,
  serializeLLMProxyBindings,
  type LLMProxyBindingsDraft,
} from "./llm-proxy-binding-draft";

export function getExecutorProfileRuntimeFlags(executorType: ExecutorType) {
  const isRemote =
    executorType === "local_docker" ||
    executorType === "remote_docker" ||
    executorType === "sprites" ||
    executorType === "ssh" ||
    executorType === "k8s";
  return {
    isRemote,
    isDocker: executorType === "local_docker" || executorType === "remote_docker",
    isSprites: executorType === "sprites",
    isKubernetes: executorType === "k8s",
  };
}

export type ExecutorProfileConfigForm = {
  isSprites: boolean;
  networkPolicyRules: NetworkPolicyRule[];
  isRemote: boolean;
  remoteCredentials: string[];
  configBundleIds: string[];
  agentEnvVars: Record<string, string | null>;
  gitIdentityMode: "local" | "override";
  localGitIdentity: { userName: string; userEmail: string };
  gitUserName: string;
  gitUserEmail: string;
  isDocker: boolean;
  isLocalDocker: boolean;
  dockerfile: string;
  imageTag: string;
  allowUserNamespaces: boolean;
  useDevcontainer: boolean;
  devcontainerRebuild: string;
  isSSH: boolean;
  sshShell: string;
  sshReclaimTaskDir: boolean;
  primaryNetwork: string;
  primaryGwPriority: string;
  additionalNetworks: AdditionalNetworkRow[];
  dockerMemoryLimit: string;
  dockerMemoryLimitDirty: boolean;
  dockerTmpSize: string;
  dockerTmpSizeDirty: boolean;
  dockerLogMaxSize: string;
  dockerLogMaxSizeDirty: boolean;
  dockerLogMaxFiles: string;
  dockerLogMaxFilesDirty: boolean;
};

/**
 * The edit form's pending auth-mode intent. `draft` is null for automatic mode.
 * The key is sent only for a valid changed choice; an untouched mode is omitted
 * so the backend preserves a stored value and legacy profiles stay implicit.
 */
export type AuthModeWriteIntent = {
  baseline: AgentAuthMode | null;
  draft: AgentAuthMode | null;
};

/**
 * The pending per-agent proxy document. `stored` describes what the profile
 * arrived with so an unchanged save can carry its exact string and a clear can
 * write the explicit empty document.
 */
export type LLMProxyBindingsWriteIntent = {
  storedRaw: string;
  storedPresent: boolean;
  baseline: LLMProxyBindingsDraft;
  draft: LLMProxyBindingsDraft;
};

function applyRemoteCredentials(config: Record<string, string>, form: ExecutorProfileConfigForm) {
  const { login, methods } = splitSpriteLogin(form.remoteCredentials);
  setTextConfig(config, "sprites_github_login", form.isSprites ? (login ?? "") : "");
  setJsonConfig(config, "remote_credentials", form.isRemote, methods);
}

function applyDockerImageConfig(config: Record<string, string>, form: ExecutorProfileConfigForm) {
  setTextConfig(config, "dockerfile", form.isDocker ? form.dockerfile : "");
  setTextConfig(config, "image_tag", form.isDocker ? form.imageTag.trim() : "");
  setTextConfig(
    config,
    "allow_user_namespaces",
    form.isLocalDocker && form.allowUserNamespaces ? "true" : "",
  );
  const useDevcontainer = form.isDocker && form.useDevcontainer;
  setTextConfig(config, "devcontainer", useDevcontainer ? "true" : "");
  setTextConfig(config, "devcontainer_rebuild", useDevcontainer ? form.devcontainerRebuild : "");
}

export function buildSaveConfig(
  form: ExecutorProfileConfigForm,
  baseConfig: Record<string, string> = {},
  authMode?: AuthModeWriteIntent,
  llmProxy?: LLMProxyBindingsWriteIntent,
): Record<string, string> {
  const config = { ...baseConfig };
  if (form.isRemote) applyAuthModeConfig(config, authMode);
  if (form.isRemote && llmProxy) applyLLMProxyBindingsConfig(config, llmProxy);
  setJsonConfig(config, "sprites_network_policy_rules", form.isSprites, form.networkPolicyRules);
  applyRemoteCredentials(config, form);
  setJsonConfig(config, "agent_config_bundles", form.isRemote, form.configBundleIds);
  const envVars = Object.fromEntries(
    Object.entries(form.agentEnvVars).filter(([, v]) => v != null),
  );
  setJsonConfig(config, "remote_auth_secrets", form.isRemote, envVars);

  const gitName =
    form.gitIdentityMode === "local" ? form.localGitIdentity.userName : form.gitUserName;
  const gitEmail =
    form.gitIdentityMode === "local" ? form.localGitIdentity.userEmail : form.gitUserEmail;
  setTextConfig(config, "git_user_name", form.isRemote ? gitName.trim() : "");
  setTextConfig(config, "git_user_email", form.isRemote ? gitEmail.trim() : "");
  applyDockerImageConfig(config, form);
  setTextConfig(config, "ssh_shell", form.isSSH ? form.sshShell.trim() : "");
  setBoolConfig(config, "ssh_reclaim_task_dir", form.isSSH, form.sshReclaimTaskDir);
  applyDockerNetworkConfig(config, form);
  applyDockerStorageConfig(config, form);
  return config;
}

// `auth_mode` belongs to the profile config of the five built-in remote types.
// The serializer removes an inherited value so an unrelated save omits it,
// then writes only a valid changed draft.
function applyAuthModeConfig(config: Record<string, string>, authMode?: AuthModeWriteIntent): void {
  delete config[AUTH_MODE_CONFIG_KEY];
  if (!authMode || authMode.draft === authMode.baseline) return;
  if (authMode.draft === "managed" || authMode.draft === "executor") {
    config[AUTH_MODE_CONFIG_KEY] = authMode.draft;
  }
}

// A nonempty proxy document requires an explicit managed mode on the wire.
// An unchanged document keeps its exact stored string; clearing a stored
// selection writes the explicit empty document so the backend removes it.
function applyLLMProxyBindingsConfig(
  config: Record<string, string>,
  llmProxy: LLMProxyBindingsWriteIntent,
): void {
  delete config[LLM_PROXY_BINDINGS_CONFIG_KEY];
  if (hasLLMProxyBindings(llmProxy.draft)) {
    const unchanged = llmProxyBindingsEqual(llmProxy.draft, llmProxy.baseline);
    config[LLM_PROXY_BINDINGS_CONFIG_KEY] =
      unchanged && llmProxy.storedRaw
        ? llmProxy.storedRaw
        : serializeLLMProxyBindings(llmProxy.draft);
    config[AUTH_MODE_CONFIG_KEY] = "managed";
    return;
  }
  const storedHadEntries = hasLLMProxyBindings(llmProxy.baseline) || Boolean(llmProxy.storedRaw);
  if (llmProxy.storedPresent && storedHadEntries) {
    config[LLM_PROXY_BINDINGS_CONFIG_KEY] = "{}";
  }
}

// applyDockerNetworkConfig writes the three network keys, or clears them.
//
// A gateway priority without a primary network is refused by the backend at
// launch, so the editor drops it rather than saving a profile whose only
// symptom is a failed launch.
function applyDockerNetworkConfig(
  config: Record<string, string>,
  form: ExecutorProfileConfigForm,
): void {
  const primary = form.isDocker ? form.primaryNetwork.trim() : "";
  setTextConfig(config, "docker_network", primary);
  setTextConfig(config, "docker_network_gw_priority", primary ? form.primaryGwPriority.trim() : "");

  const additional = form.isDocker ? serializeAdditionalNetworks(form.additionalNetworks) : [];
  setJsonConfig(config, "docker_additional_networks", form.isDocker, additional);
}

function applyDockerStorageConfig(
  config: Record<string, string>,
  form: ExecutorProfileConfigForm,
): void {
  if (!form.isDocker) {
    delete config.docker_memory_limit;
    delete config.docker_tmp_size;
    delete config.docker_log_max_size;
    delete config.docker_log_max_files;
    return;
  }

  if (form.dockerMemoryLimitDirty) {
    setTextConfig(config, "docker_memory_limit", form.dockerMemoryLimit.trim());
  }
  if (form.dockerTmpSizeDirty) {
    setTextConfig(config, "docker_tmp_size", form.dockerTmpSize.trim());
  }
  if (form.dockerLogMaxSizeDirty) {
    setTextConfig(config, "docker_log_max_size", form.dockerLogMaxSize.trim());
  }
  if (form.dockerLogMaxFilesDirty) {
    setTextConfig(config, "docker_log_max_files", form.dockerLogMaxFiles.trim());
  }
}

function setJsonConfig(
  config: Record<string, string>,
  key: string,
  enabled: boolean,
  value: unknown,
): void {
  const hasValue = Array.isArray(value)
    ? value.length > 0
    : value !== null && typeof value === "object" && Object.keys(value).length > 0;
  if (enabled && hasValue) config[key] = JSON.stringify(value);
  else delete config[key];
}

// setBoolConfig writes an explicit "true"/"false" rather than deleting the key
// when off, so a profile records that reclamation was considered and declined.
// The backend treats anything other than "true" as disabled, so both the
// absent and the "false" case keep the pre-existing keep-forever behavior.
function setBoolConfig(
  config: Record<string, string>,
  key: string,
  enabled: boolean,
  value: boolean,
): void {
  if (!enabled) {
    delete config[key];
    return;
  }
  config[key] = value ? "true" : "false";
}

function setTextConfig(config: Record<string, string>, key: string, value: string): void {
  if (value && value.trim()) config[key] = value;
  else delete config[key];
}
