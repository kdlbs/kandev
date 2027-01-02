"use client";

import { SecretOptionsStatus } from "@/components/settings/secret-options-status";

import { useCallback, useState } from "react";
import { useTranslation } from "react-i18next";
import { useRouter } from "@/lib/routing/client-router";
import { runWithNavigationBlockerBypassed } from "@/lib/routing/navigation-guard";
import { Badge } from "@kandev/ui/badge";
import { Button } from "@kandev/ui/button";
import { KubernetesConnectionCard } from "@/components/settings/kubernetes-connection-card";
import { kubernetesCreateErrorMessage } from "@/components/settings/kubernetes-create-error";
import { KubernetesDiagnosticsCard } from "@/components/settings/kubernetes-diagnostics-card";
import { KubernetesReadOnlyNotice } from "@/components/settings/kubernetes-read-only-notice";
import { KubernetesWorkloadCard } from "@/components/settings/kubernetes-workload-card";
import { KubernetesWorkspaceCard } from "@/components/settings/kubernetes-workspace-card";
import { ExecutorOwnerChoice } from "@/components/settings/executor-ownership";
import { useSecrets } from "@/hooks/domains/settings/use-secrets";
import { ProfileDetailsCard } from "@/components/settings/profile-edit/profile-details-card";
import { RemoteCredentialsCard } from "@/components/settings/profile-edit/remote-credentials-card";
import { buildRemoteProfileConfig } from "@/components/settings/profile-edit/build-create-profile-config";
import {
  remoteCredentialsCardProps,
  useCreateRemoteCredentials,
  type CreateRemoteCredentialsState,
} from "@/components/settings/profile-edit/use-create-remote-credentials";
import { useSettingsSaveContributor } from "@/components/settings/settings-save-provider";
import { settingsActionClassName } from "@/components/settings/settings-control";
import { serializeSettingsRevision } from "@/components/settings/settings-save-revision";
import {
  createDefaultKubernetesExecutorForm,
  createDefaultKubernetesProfileConfig,
  serializeKubernetesExecutorConfig,
  serializeKubernetesProfileConfig,
  type KubernetesExecutorForm,
  type KubernetesProfileConfigForm,
} from "@/components/settings/kubernetes-config";
import {
  getKubernetesCreateContributorState,
  kubernetesExecutorInvalidFields,
  kubernetesProfileInvalidFields,
  kubernetesProfileInvalidReason,
} from "@/components/settings/kubernetes-validation";
import type { SettingsInvalidField } from "@/components/settings/settings-save-provider";
import {
  useKubernetesAdminAccess,
  useKubernetesDiagnostics,
  useKubernetesExecutorResource,
} from "@/hooks/domains/settings/use-kubernetes-settings";
import { getExecutorIcon, getExecutorLabel } from "@/lib/executor-icons";
import { SettingsPageHeader } from "@/components/settings/settings-typography";
import { executorProfileSettingsPath } from "@/lib/settings/executor-settings-routes";

const EXECUTORS_ROUTE = "/settings/executors";
const KubernetesIcon = getExecutorIcon("k8s");

function buildKubernetesCreatePayload(
  executor: KubernetesExecutorForm,
  profile: KubernetesProfileConfigForm,
  profileName: string,
  owner: string,
  remote: CreateRemoteCredentialsState,
) {
  return {
    name: executor.name.trim(),
    ...(owner ? { owner_user_id: owner } : {}),
    config: serializeKubernetesExecutorConfig(executor),
    profileName: profileName.trim(),
    profileConfig: {
      ...buildRemoteProfileConfig({
        authMode: remote.authMode,
        remoteCredentials: remote.remoteCredentials,
        configBundleIds: remote.configBundleIds,
        agentEnvVars: remote.agentEnvVars,
        llmProxyBindings: remote.llmProxyBindings,
        gitIdentityMode: remote.gitIdentityMode,
        localGitIdentity: remote.localGitIdentity,
        gitUserName: remote.gitUserName,
        gitUserEmail: remote.gitUserEmail,
      }),
      ...serializeKubernetesProfileConfig(profile),
    },
  };
}

function useKubernetesCreateSave({
  payload,
  remote,
  resource,
  router,
  t,
}: {
  payload: ReturnType<typeof buildKubernetesCreatePayload>;
  remote: CreateRemoteCredentialsState;
  resource: ReturnType<typeof useKubernetesExecutorResource>;
  router: ReturnType<typeof useRouter>;
  t: (key: string) => string;
}) {
  const [error, setError] = useState<unknown>(null);
  const save = useCallback(async () => {
    setError(null);
    const failure = llmProxySaveFailure(remote.llmProxyValidation, t);
    if (failure) {
      setError(failure);
      throw failure;
    }
    try {
      const created = await resource.create(payload);
      runWithNavigationBlockerBypassed(() =>
        router.push(executorProfileSettingsPath(created.profile.id)),
      );
    } catch (cause) {
      setError(cause);
      throw cause;
    }
  }, [payload, remote.llmProxyValidation, resource, router, t]);
  return { error, setError, save };
}

function useKubernetesCreatePageState() {
  const { t } = useTranslation();
  const router = useRouter();
  const {
    items: secrets,
    loading: secretsLoading,
    failed: secretsFailed,
  } = useSecrets("global", undefined, undefined, true);
  const canManage = useKubernetesAdminAccess();
  const resource = useKubernetesExecutorResource();
  const diagnostics = useKubernetesDiagnostics();
  const remote = useCreateRemoteCredentials("k8s");
  const [executorBaseline] = useState(createDefaultKubernetesExecutorForm);
  const [profileBaseline] = useState(createDefaultKubernetesProfileConfig);
  const [executor, setExecutor] = useState<KubernetesExecutorForm>(executorBaseline);
  const [profileName, setProfileName] = useState("");
  const [owner, setOwner] = useState("");
  const [profile, setProfile] = useState<KubernetesProfileConfigForm>(profileBaseline);
  const payload = buildKubernetesCreatePayload(executor, profile, profileName, owner, remote);
  const { invalidFields, invalidReason } = kubernetesCreateValidation({
    remote,
    executor,
    profileName,
    profile,
    canManage,
    t,
  });
  const contributorState = getKubernetesCreateContributorState(
    canManage,
    invalidReason || (invalidFields.length ? "invalid" : undefined),
  );
  const revision = serializeSettingsRevision(payload);
  const { error, setError, save } = useKubernetesCreateSave({
    payload,
    remote,
    resource,
    router,
    t,
  });
  const discard = useCallback(() => {
    setExecutor({ ...executorBaseline });
    setProfileName("");
    setOwner("");
    setProfile({ ...profileBaseline, accessModes: [...profileBaseline.accessModes] });
    remote.reset();
    diagnostics.clear();
    setError(null);
  }, [diagnostics, executorBaseline, profileBaseline, remote]);
  useSettingsSaveContributor({
    ownsSaveError: true,
    id: "kubernetes-executor:create",
    revision,
    isDirty: contributorState.isDirty,
    canSave: contributorState.canSave && invalidFields.length === 0,
    invalidReason: invalidFields.length ? undefined : invalidReason,
    invalidFields,
    save,
    discard,
  });
  return {
    t,
    router,
    secrets,
    secretsLoading,
    secretsFailed,
    canManage,
    diagnostics,
    remote,
    executorBaseline,
    executor,
    setExecutor,
    profileName,
    setProfileName,
    owner,
    setOwner,
    profile,
    setProfile,
    profileBaseline,
    payload,
    error,
  };
}

export function KubernetesCreatePage() {
  const state = useKubernetesCreatePageState();
  const {
    t,
    secrets,
    secretsLoading,
    secretsFailed,
    canManage,
    diagnostics,
    remote,
    executorBaseline,
    executor,
    setExecutor,
    profileName,
    setProfileName,
    owner,
    setOwner,
    profile,
    profileBaseline,
    setProfile,
    payload,
    error,
  } = state;
  const runTest = () => {
    void diagnostics
      .run({
        config: payload.config,
        profile_config: serializeKubernetesProfileConfig(profile),
      })
      .catch(() => undefined);
  };
  const errorMessage = error ? kubernetesCreateErrorMessage(error, t) : null;
  return (
    <div className="min-w-0 space-y-6 overflow-x-clip">
      <KubernetesCreateHeader />
      {!canManage && <KubernetesReadOnlyNotice />}
      <ExecutorOwnerChoice value={owner} onChange={setOwner} creating baseline="" />
      <KubernetesConnectionCard
        form={executor}
        baseline={executorBaseline}
        onChange={setExecutor}
        readOnly={!canManage}
      />
      <SecretOptionsStatus loading={secretsLoading} failed={secretsFailed} />
      <KubernetesCreateFields
        canManage={canManage}
        profileName={profileName}
        onProfileNameChange={setProfileName}
        remote={remote}
        secrets={secrets}
        profile={profile}
        profileBaseline={profileBaseline}
        onProfileChange={setProfile}
      />
      <KubernetesDiagnosticsCard
        testing={diagnostics.testing}
        result={diagnostics.result}
        error={diagnostics.error}
        onTest={runTest}
        canManage={canManage}
        includesProfile
      />
      {errorMessage && <KubernetesCreateError message={errorMessage} />}
    </div>
  );
}

function llmProxySaveFailure(
  validation: string | null | undefined,
  t: (key: string) => string,
): Error | null {
  if (!validation) return null;
  return new Error(t(`executors:llmProxyError_${validation}`));
}

function kubernetesCreateValidation(args: {
  remote: CreateRemoteCredentialsState;
  executor: KubernetesExecutorForm;
  profileName: string;
  profile: KubernetesProfileConfigForm;
  canManage: boolean;
  t: (key: string) => string;
}) {
  const invalidFields = kubernetesCreateInvalidFields(args);
  const invalidReason = kubernetesCreateInvalidReason(args);
  return { invalidFields, invalidReason };
}

function kubernetesCreateInvalidFields({
  remote,
  executor,
  profileName,
  profile,
  canManage,
  t,
}: {
  remote: CreateRemoteCredentialsState;
  executor: KubernetesExecutorForm;
  profileName: string;
  profile: KubernetesProfileConfigForm;
  canManage: boolean;
  t: (key: string) => string;
}): SettingsInvalidField[] {
  if (!canManage || !remote.gitIdentityLoaded || remote.llmProxyValidation) return [];
  const executorFields = kubernetesExecutorInvalidFields(executor, canManage, t);
  if (executorFields.length) return executorFields;
  if (!profileName.trim()) {
    return [{ elementId: "profile-name", message: t("executors:profileNameIsRequired") }];
  }
  return kubernetesProfileInvalidFields(profile, t);
}

function kubernetesCreateInvalidReason({
  remote,
  executor,
  profileName,
  profile,
  canManage,
  t,
}: {
  remote: CreateRemoteCredentialsState;
  executor: KubernetesExecutorForm;
  profileName: string;
  profile: KubernetesProfileConfigForm;
  canManage: boolean;
  t: (key: string) => string;
}): string | undefined {
  if (!remote.gitIdentityLoaded) return t("executors:loadingExecutor");
  if (remote.llmProxyValidation) {
    return t(`executors:llmProxyError_${remote.llmProxyValidation}`);
  }
  return createInvalidReason(executor, profileName, profile, canManage, t);
}

function KubernetesCreateFields({
  canManage,
  profileName,
  onProfileNameChange,
  remote,
  secrets,
  profile,
  profileBaseline,
  onProfileChange,
}: {
  canManage: boolean;
  profileName: string;
  onProfileNameChange: (name: string) => void;
  remote: CreateRemoteCredentialsState;
  secrets: ReturnType<typeof useSecrets>["items"];
  profile: KubernetesProfileConfigForm;
  profileBaseline: KubernetesProfileConfigForm;
  onProfileChange: (profile: KubernetesProfileConfigForm) => void;
}) {
  return (
    <fieldset disabled={!canManage} className="min-w-0 space-y-8">
      <ProfileDetailsCard name={profileName} baselineName="" onNameChange={onProfileNameChange} />
      <RemoteCredentialsCard {...remoteCredentialsCardProps("k8s", remote)} secrets={secrets} />
      <KubernetesWorkloadCard
        form={profile}
        baseline={profileBaseline}
        onChange={onProfileChange}
      />
      <KubernetesWorkspaceCard
        form={profile}
        baseline={profileBaseline}
        onChange={onProfileChange}
      />
    </fieldset>
  );
}

function KubernetesCreateError({ message }: { message: string }) {
  if (!message) return null;
  return (
    <p role="alert" className="break-words text-sm text-destructive">
      {message}
    </p>
  );
}

function KubernetesCreateHeader() {
  const { t } = useTranslation();
  const router = useRouter();
  return (
    <SettingsPageHeader
      title={
        <span className="flex min-w-0 flex-wrap items-center gap-2">
          <KubernetesIcon className="h-5 w-5 text-muted-foreground" />
          <span className="min-w-0 break-words">{t("executors:kubernetesCreateTitle")}</span>
          <Badge variant="outline" className="text-[10px]">
            {getExecutorLabel("k8s")}
          </Badge>
        </span>
      }
      description={t("executors:kubernetesCreateDescription")}
      actions={
        <Button
          variant="outline"
          onClick={() => router.push(EXECUTORS_ROUTE)}
          className={settingsActionClassName("w-full cursor-pointer md:w-auto")}
        >
          {t("executors:backToExecutors")}
        </Button>
      }
    />
  );
}

function createInvalidReason(
  executor: KubernetesExecutorForm,
  profileName: string,
  profile: KubernetesProfileConfigForm,
  canManage: boolean,
  t: (key: string) => string,
): string | undefined {
  if (!canManage) return t("executors:kubernetesAdminSaveOnly");
  if (!executor.name.trim()) return t("executors:kubernetesExecutorNameRequired");
  if (!executor.namespace.trim()) return t("executors:kubernetesNamespaceRequired");
  if (executor.authMode === "kubeconfig" && !executor.kubeconfigPath.trim()) {
    return t("executors:kubernetesKubeconfigPathRequired");
  }
  const timeout = Number(executor.requestTimeoutSeconds);
  if (!Number.isInteger(timeout) || timeout < 1 || timeout > 300) {
    return t("executors:kubernetesTimeoutInvalid");
  }
  if (!profileName.trim()) return t("executors:profileNameIsRequired");
  return kubernetesProfileInvalidReason(profile, t);
}
