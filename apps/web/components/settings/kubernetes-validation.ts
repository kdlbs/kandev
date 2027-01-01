import type { SettingsInvalidField } from "./settings-save-provider";
import {
  getKubernetesProfileValidationError,
  type KubernetesExecutorForm,
  type KubernetesProfileConfigForm,
  type KubernetesProfileValidationError,
} from "./kubernetes-config";

export function kubernetesExecutorInvalidReason(
  form: KubernetesExecutorForm,
  canManage: boolean,
  t: (key: string) => string,
): string | undefined {
  if (!canManage) return t("executors:kubernetesAdminSaveOnly");
  if (!form.name.trim()) return t("executors:kubernetesExecutorNameRequired");
  if (!form.namespace.trim()) return t("executors:kubernetesNamespaceRequired");
  if (form.authMode === "kubeconfig" && !form.kubeconfigPath.trim().startsWith("/")) {
    return t("executors:kubernetesKubeconfigPathRequired");
  }
  const timeout = Number(form.requestTimeoutSeconds);
  return /^(?:[1-9]|[1-9][0-9]|[12][0-9]{2}|300)$/.test(form.requestTimeoutSeconds) &&
    timeout >= 1 &&
    timeout <= 300
    ? undefined
    : t("executors:kubernetesTimeoutInvalid");
}

export const PROFILE_ERROR_KEYS: Record<KubernetesProfileValidationError, string> = {
  main_container_required: "executors:kubernetesMainContainerRequired",
  main_container_invalid: "executors:kubernetesMainContainerInvalid",
  pod_template_required: "executors:kubernetesPodTemplateRequired",
  pod_template_too_large: "executors:kubernetesPodTemplateTooLarge",
  sandbox_manifest_required: "executors:kubernetesSandboxManifestRequired",
  sandbox_manifest_too_large: "executors:kubernetesSandboxManifestTooLarge",
  sandbox_name_invalid: "executors:kubernetesSandboxNameInvalid",
  sandbox_manifest_invalid: "executors:kubernetesSandboxManifestInvalid",
  sandbox_persistent_workspace_required: "executors:kubernetesSandboxWorkspaceRequired",
  sandbox_managed_workspace_required: "executors:kubernetesSandboxManagedWorkspaceRequired",
  sandbox_writable_workspace_required: "executors:kubernetesSandboxWritableWorkspaceRequired",
  sandbox_name_required: "executors:kubernetesSandboxNameRequired",
  workspace_size_required: "executors:kubernetesWorkspaceSizeRequired",
  access_mode_required: "executors:kubernetesAccessModeRequired",
  access_mode_invalid: "executors:kubernetesAccessModeInvalid",
  claim_name_required: "executors:kubernetesClaimNameRequired",
};

export function kubernetesProfileInvalidReason(
  form: KubernetesProfileConfigForm,
  t: (key: string) => string,
): string | undefined {
  const error = getKubernetesProfileValidationError(form);
  return error ? t(PROFILE_ERROR_KEYS[error]) : undefined;
}

export function getKubernetesCreateContributorState(
  canManage: boolean,
  invalidReason?: string,
): { isDirty: boolean; canSave: boolean } {
  return {
    isDirty: canManage,
    canSave: canManage && !invalidReason,
  };
}

const SANDBOX_SOURCE_VALUE_ID = "kubernetes-sandbox-source-value";

const KUBERNETES_PROFILE_FIELD_IDS: Record<KubernetesProfileValidationError, string> = {
  main_container_required: "kubernetes-main-container",
  main_container_invalid: "kubernetes-main-container",
  pod_template_required: "kubernetes-pod-template",
  pod_template_too_large: "kubernetes-pod-template",
  sandbox_manifest_required: SANDBOX_SOURCE_VALUE_ID,
  sandbox_manifest_too_large: SANDBOX_SOURCE_VALUE_ID,
  sandbox_name_invalid: SANDBOX_SOURCE_VALUE_ID,
  sandbox_manifest_invalid: SANDBOX_SOURCE_VALUE_ID,
  sandbox_persistent_workspace_required: SANDBOX_SOURCE_VALUE_ID,
  sandbox_managed_workspace_required: SANDBOX_SOURCE_VALUE_ID,
  sandbox_writable_workspace_required: SANDBOX_SOURCE_VALUE_ID,
  sandbox_name_required: SANDBOX_SOURCE_VALUE_ID,
  workspace_size_required: "kubernetes-workspace-size",
  access_mode_required: "kubernetes-access-modes-group",
  access_mode_invalid: "kubernetes-access-modes-group",
  claim_name_required: "kubernetes-claim-name",
};

export function kubernetesProfileInvalidFields(
  form: KubernetesProfileConfigForm,
  t: (key: string) => string,
): SettingsInvalidField[] {
  const error = getKubernetesProfileValidationError(form);
  if (!error) return [];
  return [
    { elementId: KUBERNETES_PROFILE_FIELD_IDS[error], message: t(PROFILE_ERROR_KEYS[error]) },
  ];
}

export function kubernetesExecutorInvalidFields(
  form: KubernetesExecutorForm,
  canManage: boolean,
  t: (key: string) => string,
): SettingsInvalidField[] {
  if (!canManage) return [];
  if (!form.name.trim()) {
    return [
      {
        elementId: "kubernetes-executor-name",
        message: t("executors:kubernetesExecutorNameRequired"),
      },
    ];
  }
  if (!form.namespace.trim()) {
    return [
      { elementId: "kubernetes-namespace", message: t("executors:kubernetesNamespaceRequired") },
    ];
  }
  if (form.authMode === "kubeconfig" && !form.kubeconfigPath.trim().startsWith("/")) {
    return [
      {
        elementId: "kubernetes-kubeconfig-path",
        message: t("executors:kubernetesKubeconfigPathRequired"),
      },
    ];
  }
  const timeout = Number(form.requestTimeoutSeconds);
  if (!Number.isInteger(timeout) || timeout < 1 || timeout > 300) {
    return [
      { elementId: "kubernetes-request-timeout", message: t("executors:kubernetesTimeoutInvalid") },
    ];
  }
  return [];
}
