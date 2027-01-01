"use client";

import { SecretOptionsStatus } from "@/components/settings/secret-options-status";

import { useCallback, useState } from "react";
import { useTranslation } from "react-i18next";
import { useRouter } from "@/lib/routing/client-router";
import { runWithNavigationBlockerBypassed } from "@/lib/routing/navigation-guard";
import { Badge } from "@kandev/ui/badge";
import { Button } from "@kandev/ui/button";
import { Separator } from "@kandev/ui/separator";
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
  kubernetesProfileInvalidReason,
} from "@/components/settings/kubernetes-validation";
import {
  useKubernetesAdminAccess,
  useKubernetesDiagnostics,
  useKubernetesExecutorResource,
} from "@/hooks/domains/settings/use-kubernetes-settings";
import { getExecutorIcon, getExecutorLabel } from "@/lib/executor-icons";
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

export function KubernetesCreatePage() {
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
  const invalidReason = kubernetesCreateInvalidReason({
    remote,
    executor,
    profileName,
    profile,
    canManage,
    t,
  });
  const contributorState = getKubernetesCreateContributorState(canManage, invalidReason);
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
    canSave: contributorState.canSave,
    invalidReason,
    save,
    discard,
  });

  const runTest = () => {
    // Diagnostic scope excludes the Remote Credentials draft; only connection
    // and workload settings are validated by the cluster probe.
    void diagnostics
      .run({
        config: payload.config,
        profile_config: serializeKubernetesProfileConfig(profile),
      })
      .catch(() => undefined);
  };
  const errorMessage = kubernetesCreateErrorMessage(error, t);
  return (
    <div className="min-w-0 space-y-8 overflow-x-clip">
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
      <fieldset disabled={!canManage} className="min-w-0 space-y-8">
        <ProfileDetailsCard name={profileName} baselineName="" onNameChange={setProfileName} />
        <RemoteCredentialsCard {...remoteCredentialsCardProps("k8s", remote)} secrets={secrets} />
        <KubernetesWorkloadCard form={profile} baseline={profileBaseline} onChange={setProfile} />
        <KubernetesWorkspaceCard form={profile} baseline={profileBaseline} onChange={setProfile} />
      </fieldset>
      <KubernetesDiagnosticsCard
        testing={diagnostics.testing}
        result={diagnostics.result}
        error={diagnostics.error}
        onTest={runTest}
        canManage={canManage}
        includesProfile
      />
      {Boolean(error) && (
        <p role="alert" className="break-words text-sm text-destructive">
          {errorMessage}
        </p>
      )}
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

function KubernetesCreateHeader() {
  const { t } = useTranslation();
  const router = useRouter();
  return (
    <>
      <div className="flex flex-col gap-3 md:flex-row md:items-start md:justify-between">
        <div className="min-w-0">
          <div className="flex min-w-0 flex-wrap items-center gap-2">
            <KubernetesIcon className="h-5 w-5 text-muted-foreground" />
            <h2 className="min-w-0 break-words text-2xl font-bold">
              {t("executors:kubernetesCreateTitle")}
            </h2>
            <Badge variant="outline" className="text-[10px]">
              {getExecutorLabel("k8s")}
            </Badge>
          </div>
          <p className="mt-1 text-sm text-muted-foreground">
            {t("executors:kubernetesCreateDescription")}
          </p>
        </div>
        <Button
          variant="outline"
          onClick={() => router.push(EXECUTORS_ROUTE)}
          className={settingsActionClassName("w-full cursor-pointer text-sm md:w-auto md:text-xs")}
        >
          {t("executors:backToExecutors")}
        </Button>
      </div>
      <Separator />
    </>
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
