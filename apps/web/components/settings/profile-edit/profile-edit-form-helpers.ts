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

export function prepareScriptSaveField(value: string, baseline: string): string | undefined {
  return value === baseline ? undefined : value;
}

export function prepareScriptSaveFields(value: string, baseline: string) {
  return { revision: value, request: prepareScriptSaveField(value, baseline) };
}

export function isValidEnvironmentVariableName(value: string): boolean {
  return /^[A-Za-z_][A-Za-z0-9_]*$/.test(value);
}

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

export type ProfileValidationTab = "general" | "environment" | "credentials" | "advanced";

export type ProfileValidationResult = {
  message: string;
  tab: ProfileValidationTab;
};

function advancedProfileValidation(
  form: ProfileValidationState,
  t: (key: string) => string,
): ProfileValidationResult | undefined {
  if (form.isDocker && hasDockerStorageError(form)) {
    return { message: t("executors:dockerStorageInvalid"), tab: "advanced" };
  }
  const networkReasonKey = dockerNetworksInvalidReasonKey(form);
  return networkReasonKey ? { message: t(networkReasonKey), tab: "advanced" } : undefined;
}

export function profileSaveValidation(
  form: ProfileValidationState,
  canManageKubernetes: boolean,
  t: (key: string) => string,
): ProfileValidationResult | undefined {
  if (form.isKubernetes && !canManageKubernetes) {
    return { message: t("executors:kubernetesAdminSaveOnly"), tab: "general" };
  }
  if (!form.name.trim()) return { message: t("executors:profileNameIsRequired"), tab: "general" };
  if (
    form.envVarRows?.some(
      (row) => row.key.trim() !== "" && !isValidEnvironmentVariableName(row.key.trim()),
    )
  ) {
    return { message: t("executors:environmentVariableNameInvalid"), tab: "environment" };
  }
  if (form.authModeInvalid)
    return { message: t("executors:selectAValidAuthMode"), tab: "credentials" };
  if (form.mcpPolicyErrorKey) return { message: t(form.mcpPolicyErrorKey), tab: "advanced" };
  if (form.isSprites && !form.spritesSecretId) {
    return { message: t("executors:spritesTokenIsRequired"), tab: "general" };
  }
  if (hasSpriteLoginConflict(form))
    return { message: t("executors:spriteLoginConflict"), tab: "credentials" };
  const advancedError = advancedProfileValidation(form, t);
  if (advancedError) return advancedError;
  const kubernetesReason = form.isKubernetes
    ? kubernetesProfileInvalidReason(form.kubernetesProfile, t)
    : undefined;
  return kubernetesReason ? { message: kubernetesReason, tab: "general" } : undefined;
}

export function profileSaveInvalidReason(
  form: ProfileValidationState,
  canManageKubernetes: boolean,
  t: (key: string) => string,
): string | undefined {
  return profileSaveValidation(form, canManageKubernetes, t)?.message;
}

function hasSpriteLoginConflict(form: ProfileValidationState) {
  return Boolean(
    form.isSprites &&
    splitSpriteLogin(form.remoteCredentials ?? []).login &&
    hasSpriteGitHubToken(form.envVarRows ?? []),
  );
}
