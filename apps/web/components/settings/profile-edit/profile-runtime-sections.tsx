"use client";

import type { ExecutorProfile } from "@/lib/types/http";
import type { SecretListItem } from "@/lib/types/http-secrets";
import type { NetworkPolicyRule } from "@/lib/api/domains/settings-api";
import {
  RemoteCredentialsCard,
  type AgentAuthMode,
  type GitIdentityMode,
  type GitIdentityState,
} from "@/components/settings/profile-edit/remote-credentials-card";
import type { ExecutorType } from "@/lib/types/http";
import {
  DockerfileBuildCard,
  DockerContainersCard,
  UserNamespacesCard,
} from "@/components/settings/profile-edit/docker-sections";
import { DevcontainerCard } from "@/components/settings/profile-edit/devcontainer-card";
import type { useDevcontainerFormState } from "@/components/settings/profile-edit/use-devcontainer-form-state";
import { DockerNetworkCard } from "@/components/settings/profile-edit/docker-network-card";
import { DockerStorageLimitsCard } from "@/components/settings/profile-edit/docker-storage-limits-card";
import type { AdditionalNetworkRow } from "@/components/settings/profile-edit/use-docker-networks-form-state";
import { NetworkPoliciesCard } from "@/components/settings/profile-edit/sprites-sections";
import type { LLMProxyCredentialsConfig } from "@/components/settings/profile-edit/llm-proxy-credentials-context";
import { SpritesInstancesCard } from "@/components/settings/sprites-settings";

type DockerSectionsProps = {
  // Present for a remote Docker profile: the daemon the build targets.
  remoteExecutorId?: string;
  profile: ExecutorProfile;
  dockerfile: string;
  onDockerfileChange: (v: string) => void;
  imageTag: string;
  onImageTagChange: (v: string) => void;
  allowsUserNamespaces: boolean;
  allowUserNamespaces: boolean;
  onAllowUserNamespacesChange: (v: boolean) => void;
  devcontainer: Omit<ReturnType<typeof useDevcontainerFormState>, "resetDevcontainer">;
  networks: DockerNetworksFormSlice;
  storage: DockerStorageFormSlice;
};

/** The network form slice the card needs, as the profile form exposes it. */
type DockerNetworksFormSlice = {
  primaryNetwork: string;
  setPrimaryNetwork: (v: string) => void;
  primaryGwPriority: string;
  setPrimaryGwPriority: (v: string) => void;
  additionalNetworks: AdditionalNetworkRow[];
  addAdditionalNetwork: () => void;
  updateAdditionalNetwork: (index: number, patch: Partial<AdditionalNetworkRow>) => void;
  removeAdditionalNetwork: (index: number) => void;
  baselinePrimaryNetwork: string;
  baselinePrimaryGwPriority: string;
  baselineAdditionalNetworks: AdditionalNetworkRow[];
};

type DockerStorageFormSlice = {
  dockerMemoryLimit: string;
  setDockerMemoryLimit: (value: string) => void;
  baselineDockerMemoryLimit: string;
  dockerTmpSize: string;
  setDockerTmpSize: (value: string) => void;
  baselineDockerTmpSize: string;
  dockerLogMaxSize: string;
  setDockerLogMaxSize: (value: string) => void;
  baselineDockerLogMaxSize: string;
  dockerLogMaxFiles: string;
  setDockerLogMaxFiles: (value: string) => void;
  baselineDockerLogMaxFiles: string;
};

export function DockerSections({
  profile,
  dockerfile,
  onDockerfileChange,
  imageTag,
  onImageTagChange,
  allowsUserNamespaces,
  allowUserNamespaces,
  onAllowUserNamespacesChange,
  devcontainer,
  remoteExecutorId,
  networks,
  storage,
}: DockerSectionsProps) {
  return (
    <>
      <DevcontainerCard
        enabled={devcontainer.useDevcontainer}
        baselineEnabled={profile.config?.devcontainer === "true"}
        onChange={devcontainer.setUseDevcontainer}
        rebuildRequested={
          devcontainer.devcontainerRebuild !== (profile.config?.devcontainer_rebuild ?? "")
        }
        onRebuild={devcontainer.requestDevcontainerRebuild}
      />
      {!devcontainer.useDevcontainer && (
        <DockerfileBuildCard
          dockerfile={dockerfile}
          baselineDockerfile={profile.config?.dockerfile ?? ""}
          onDockerfileChange={onDockerfileChange}
          imageTag={imageTag}
          baselineImageTag={profile.config?.image_tag ?? ""}
          onImageTagChange={onImageTagChange}
          remoteExecutorId={remoteExecutorId}
        />
      )}
      <DockerNetworkCard
        primaryNetwork={networks.primaryNetwork}
        onPrimaryNetworkChange={networks.setPrimaryNetwork}
        primaryGwPriority={networks.primaryGwPriority}
        onPrimaryGwPriorityChange={networks.setPrimaryGwPriority}
        additionalNetworks={networks.additionalNetworks}
        onAddAdditionalNetwork={networks.addAdditionalNetwork}
        onUpdateAdditionalNetwork={networks.updateAdditionalNetwork}
        onRemoveAdditionalNetwork={networks.removeAdditionalNetwork}
        baselinePrimaryNetwork={networks.baselinePrimaryNetwork}
        baselinePrimaryGwPriority={networks.baselinePrimaryGwPriority}
        baselineAdditionalNetworks={networks.baselineAdditionalNetworks}
      />
      <DockerStorageLimitsCard {...storage} />
      {allowsUserNamespaces && (
        <UserNamespacesCard
          enabled={allowUserNamespaces}
          baselineEnabled={profile.config?.allow_user_namespaces === "true"}
          onChange={onAllowUserNamespacesChange}
        />
      )}
      {!remoteExecutorId && <DockerContainersCard profileId={profile.id} />}
    </>
  );
}

type SpritesSectionsProps = {
  isRemote: boolean;
  isSprites: boolean;
  executorType: ExecutorType;
  authMode: AgentAuthMode | null;
  authModeInvalid: boolean;
  baselineAuthMode: AgentAuthMode | null;
  onAuthModeChange: (mode: AgentAuthMode) => void;
  secretId: string | null;
  networkRules: NetworkPolicyRule[];
  baselineNetworkRules?: NetworkPolicyRule[];
  onNetworkRulesChange: (rules: NetworkPolicyRule[]) => void;
  remoteCredentials: string[];
  baselineRemoteCredentials?: string[];
  onRemoteCredentialsChange: (ids: string[]) => void;
  configBundleIds: string[];
  baselineConfigBundleIds?: string[];
  onConfigBundleChange: (ids: string[]) => void;
  isSSH?: boolean;
  agentEnvVars: Record<string, string | null>;
  hasGitHubToken?: boolean;
  baselineAgentEnvVars?: Record<string, string | null>;
  onAgentEnvVarChange: (agentId: string, secretId: string | null) => void;
  gitIdentityMode: GitIdentityMode;
  baselineGitIdentityMode?: GitIdentityMode;
  onGitIdentityModeChange: (mode: GitIdentityMode) => void;
  gitUserName: string;
  gitUserEmail: string;
  baselineGitUserName?: string;
  baselineGitUserEmail?: string;
  onGitUserNameChange: (value: string) => void;
  onGitUserEmailChange: (value: string) => void;
  localGitIdentity: GitIdentityState;
  secrets: SecretListItem[];
  llmProxy?: LLMProxyCredentialsConfig;
};

export function SpritesSections({
  isRemote,
  isSprites,
  executorType,
  authMode,
  authModeInvalid,
  baselineAuthMode,
  onAuthModeChange,
  secretId,
  networkRules,
  baselineNetworkRules,
  onNetworkRulesChange,
  remoteCredentials,
  baselineRemoteCredentials,
  onRemoteCredentialsChange,
  configBundleIds,
  baselineConfigBundleIds,
  onConfigBundleChange,
  isSSH,
  agentEnvVars,
  hasGitHubToken,
  baselineAgentEnvVars,
  onAgentEnvVarChange,
  gitIdentityMode,
  baselineGitIdentityMode,
  onGitIdentityModeChange,
  gitUserName,
  gitUserEmail,
  baselineGitUserName,
  baselineGitUserEmail,
  onGitUserNameChange,
  onGitUserEmailChange,
  localGitIdentity,
  secrets,
  llmProxy,
}: SpritesSectionsProps) {
  return (
    <>
      {isSprites && secretId && <SpritesInstancesCard secretId={secretId} />}
      <RemoteCredentialsCard
        isRemote={isRemote}
        executorType={executorType}
        authMode={authMode}
        authModeInvalid={authModeInvalid}
        baselineAuthMode={baselineAuthMode}
        onAuthModeChange={onAuthModeChange}
        selectedIds={remoteCredentials}
        baselineSelectedIds={baselineRemoteCredentials}
        onChange={onRemoteCredentialsChange}
        configBundleIds={configBundleIds}
        baselineConfigBundleIds={baselineConfigBundleIds}
        onConfigBundleChange={onConfigBundleChange}
        isSSH={isSSH}
        agentEnvVars={agentEnvVars}
        hasGitHubToken={hasGitHubToken}
        baselineAgentEnvVars={baselineAgentEnvVars}
        onAgentEnvVarChange={onAgentEnvVarChange}
        secrets={secrets}
        gitIdentityMode={gitIdentityMode}
        baselineGitIdentityMode={baselineGitIdentityMode}
        onGitIdentityModeChange={onGitIdentityModeChange}
        gitUserName={gitUserName}
        gitUserEmail={gitUserEmail}
        baselineGitUserName={baselineGitUserName}
        baselineGitUserEmail={baselineGitUserEmail}
        onGitUserNameChange={onGitUserNameChange}
        onGitUserEmailChange={onGitUserEmailChange}
        localGitIdentity={localGitIdentity}
        llmProxy={llmProxy}
      />
      {isSprites && (
        <NetworkPoliciesCard
          rules={networkRules}
          baselineRules={baselineNetworkRules}
          onRulesChange={onNetworkRulesChange}
        />
      )}
    </>
  );
}
