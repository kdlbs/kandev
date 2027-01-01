"use client";

import type { ExecutorProfile } from "@/lib/types/http";
import {
  DockerfileBuildCard,
  DockerContainersCard,
  UserNamespacesCard,
} from "@/components/settings/profile-edit/docker-sections";
import { DockerNetworkCard } from "@/components/settings/profile-edit/docker-network-card";
import { DockerStorageLimitsCard } from "@/components/settings/profile-edit/docker-storage-limits-card";
import type { AdditionalNetworkRow } from "@/components/settings/profile-edit/use-docker-networks-form-state";

type DockerSectionsProps = {
  section: "general" | "advanced";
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
  section,
  profile,
  dockerfile,
  onDockerfileChange,
  imageTag,
  onImageTagChange,
  allowsUserNamespaces,
  allowUserNamespaces,
  onAllowUserNamespacesChange,
  remoteExecutorId,
  networks,
  storage,
}: DockerSectionsProps) {
  const showGeneral = section === "general";
  const showAdvanced = section === "advanced";
  return (
    <>
      {showGeneral && (
        <>
          <DockerfileBuildCard
            dockerfile={dockerfile}
            baselineDockerfile={profile.config?.dockerfile ?? ""}
            onDockerfileChange={onDockerfileChange}
            imageTag={imageTag}
            baselineImageTag={profile.config?.image_tag ?? ""}
            onImageTagChange={onImageTagChange}
            remoteExecutorId={remoteExecutorId}
          />
          {allowsUserNamespaces && (
            <UserNamespacesCard
              enabled={allowUserNamespaces}
              baselineEnabled={profile.config?.allow_user_namespaces === "true"}
              onChange={onAllowUserNamespacesChange}
            />
          )}
          {!remoteExecutorId && <DockerContainersCard profileId={profile.id} />}
        </>
      )}
      {showAdvanced && (
        <>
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
        </>
      )}
    </>
  );
}
