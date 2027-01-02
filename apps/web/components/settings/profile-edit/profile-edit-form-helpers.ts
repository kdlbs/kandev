import type { KubernetesProfileConfigForm } from "@/components/settings/kubernetes-config";
import {
  kubernetesProfileInvalidFields,
  kubernetesProfileInvalidReason,
} from "@/components/settings/kubernetes-validation";
import type { SettingsInvalidField } from "@/components/settings/settings-save-provider";
import { dockerStorageFieldErrors } from "./docker-storage-validation";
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

function profileIdentityInvalidFields(
  form: ProfileValidationState,
  canManageKubernetes: boolean,
  t: (key: string) => string,
): SettingsInvalidField[] {
  if (form.isKubernetes && !canManageKubernetes) return [];
  if (!form.name.trim()) {
    return [{ elementId: "profile-name", message: t("executors:profileNameIsRequired") }];
  }
  return [];
}

function profileEnvInvalidFields(
  form: ProfileValidationState,
  t: (key: string) => string,
): SettingsInvalidField[] {
  const invalidEnvIndex = form.envVarRows?.findIndex(
    (row) => row.key.trim() !== "" && !isValidEnvironmentVariableName(row.key.trim()),
  );
  if (invalidEnvIndex === undefined || invalidEnvIndex < 0) return [];
  return [
    {
      elementId: `env-var-key-${invalidEnvIndex}`,
      message: t("executors:environmentVariableNameInvalid"),
    },
  ];
}

/** Points at the first gateway priority the backend cannot read. */
export function dockerNetworkInvalidFields(
  form: Parameters<typeof dockerNetworksInvalidReasonKey>[0],
  t: (key: string) => string,
): SettingsInvalidField[] {
  const networkReason = dockerNetworksInvalidReasonKey(form);
  if (!networkReason) return [];
  const rowIndex = form.additionalNetworks.findIndex(
    (row) =>
      row.name.trim() !== "" &&
      row.gwPriority.trim() !== "" &&
      !/^-?\d+$/.test(row.gwPriority.trim()),
  );
  const primaryInvalid =
    form.primaryNetwork.trim() !== "" &&
    form.primaryGwPriority.trim() !== "" &&
    !/^-?\d+$/.test(form.primaryGwPriority.trim());
  return [
    {
      elementId: primaryInvalid
        ? "docker-primary-gw-priority"
        : `docker-additional-priority-${rowIndex}`,
      message: t(networkReason),
    },
  ];
}

function profileDockerInvalidFields(
  form: ProfileValidationState,
  t: (key: string) => string,
): SettingsInvalidField[] {
  if (!form.isDocker) return [];
  const storageErrors = dockerStorageFieldErrors(form);
  const storageEntry = Object.entries(storageErrors).find(([, invalid]) => invalid);
  if (storageEntry) {
    const fieldId = {
      dockerMemoryLimit: "docker-memory-limit",
      dockerTmpSize: "docker-tmp-size",
      dockerLogMaxSize: "docker-log-max-size",
      dockerLogMaxFiles: "docker-log-max-files",
    }[storageEntry[0] as keyof typeof storageErrors];
    return [{ elementId: fieldId, message: t("executors:dockerStorageInvalid") }];
  }
  return dockerNetworkInvalidFields(form, t);
}

export function profileSaveInvalidFields(
  form: ProfileValidationState,
  canManageKubernetes: boolean,
  t: (key: string) => string,
): SettingsInvalidField[] {
  const identity = profileIdentityInvalidFields(form, canManageKubernetes, t);
  if (identity.length) return identity;
  const env = profileEnvInvalidFields(form, t);
  if (env.length) return env;
  if (form.authModeInvalid) {
    return [
      { elementId: "profile-credentials-auth-mode", message: t("executors:selectAValidAuthMode") },
    ];
  }
  if (form.mcpPolicyErrorKey) {
    return [{ elementId: "mcp-policy", message: t(form.mcpPolicyErrorKey) }];
  }
  if (form.isSprites && !form.spritesSecretId) {
    return [
      { elementId: "profile-sprites-api-key", message: t("executors:spritesTokenIsRequired") },
    ];
  }
  const docker = profileDockerInvalidFields(form, t);
  if (docker.length) return docker;
  return form.isKubernetes ? kubernetesProfileInvalidFields(form.kubernetesProfile, t) : [];
}
