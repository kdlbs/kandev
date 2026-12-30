import type { KubernetesProfileConfigForm } from "@/components/settings/kubernetes-config";
import { kubernetesProfileInvalidReason } from "@/components/settings/kubernetes-validation";
import type { ProfileEnvVar } from "@/lib/types/http";
import { hasDockerStorageError, type DockerStorageValues } from "./docker-storage-validation";
import { rowsToEnvVars, type EnvVarRow } from "./env-vars-card";
import {
  dockerNetworksInvalidReasonKey,
  type DockerNetworkFormValues,
} from "./build-docker-network-config";

import { hasSpriteGitHubToken, splitSpriteLogin } from "./executor-profile-baselines";

const SPRITES_TOKEN_KEY = "SPRITES_API_TOKEN";

export function buildProfileEnvVars(
  rows: EnvVarRow[],
  isSprites: boolean,
  spritesSecretId: string | null,
): ProfileEnvVar[] {
  const vars = rowsToEnvVars(rows).filter(
    (envVar) => !isSprites || envVar.key !== SPRITES_TOKEN_KEY,
  );
  if (isSprites && spritesSecretId) {
    vars.push({ key: SPRITES_TOKEN_KEY, secret_id: spritesSecretId });
  }
  return vars;
}

type ProfileValidationState = DockerNetworkFormValues &
  DockerStorageValues & {
    isDocker: boolean;
    isKubernetes: boolean;
    name: string;
    authModeInvalid?: boolean;
    mcpPolicyErrorKey: string | null;
    isSprites: boolean;
    spritesSecretId: string | null;
    remoteCredentials?: string[];
    envVarRows?: EnvVarRow[];
    kubernetesProfile: KubernetesProfileConfigForm;
  };

export function profileSaveInvalidReason(
  form: ProfileValidationState,
  canManageKubernetes: boolean,
  t: (key: string) => string,
): string | undefined {
  if (form.isKubernetes && !canManageKubernetes) {
    return t("executors:kubernetesAdminSaveOnly");
  }
  if (!form.name.trim()) return t("executors:profileNameIsRequired");
  if (form.authModeInvalid) return t("executors:selectAValidAuthMode");
  if (form.mcpPolicyErrorKey) return t(form.mcpPolicyErrorKey);
  if (form.isSprites && !form.spritesSecretId) return t("executors:spritesTokenIsRequired");
  if (hasSpriteLoginConflict(form)) return t("executors:spriteLoginConflict");
  if (form.isDocker && hasDockerStorageError(form)) {
    return t("executors:dockerStorageInvalid");
  }
  const networkReasonKey = dockerNetworksInvalidReasonKey(form);
  if (networkReasonKey) return t(networkReasonKey);
  return form.isKubernetes ? kubernetesProfileInvalidReason(form.kubernetesProfile, t) : undefined;
}

function hasSpriteLoginConflict(form: ProfileValidationState) {
  return Boolean(
    form.isSprites &&
    splitSpriteLogin(form.remoteCredentials ?? []).login &&
    hasSpriteGitHubToken(form.envVarRows ?? []),
  );
}
