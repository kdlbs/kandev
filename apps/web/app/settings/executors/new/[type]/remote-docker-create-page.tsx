"use client";

import { SecretOptionsStatus } from "@/components/settings/secret-options-status";

import { useCallback, useState } from "react";
import { useTranslation } from "react-i18next";
import { useRouter } from "@/lib/routing/client-router";
import { Badge } from "@kandev/ui/badge";
import { Button } from "@kandev/ui/button";
import { Separator } from "@kandev/ui/separator";
import { IconBrandDocker } from "@tabler/icons-react";
import { ExecutorOwnerChoice } from "@/components/settings/executor-ownership";
import { useAppStoreApi } from "@/components/state-provider";
import { useSecrets } from "@/hooks/domains/settings/use-secrets";
import {
  createExecutor,
  createExecutorProfile,
  deleteExecutor,
} from "@/lib/api/domains/settings-api";
import { SSHConnectionCard } from "@/components/settings/ssh-connection-card";
import type { SSHExecutorConfig } from "@/components/settings/ssh-connection-card";
import { RemoteCredentialsCard } from "@/components/settings/profile-edit/remote-credentials-card";
import { buildRemoteProfileConfig } from "@/components/settings/profile-edit/build-create-profile-config";
import {
  remoteCredentialsCardProps,
  useCreateRemoteCredentials,
} from "@/components/settings/profile-edit/use-create-remote-credentials";
import { testRemoteDockerConnection } from "@/lib/api/domains/remote-docker-api";
import { settingsActionClassName } from "@/components/settings/settings-control";
import { buildInlineSSHExecutorConfig } from "./ssh-config";
import type { Executor } from "@/lib/types/http";

const EXECUTORS_ROUTE = "/settings/executors";

/**
 * Remote Docker "new executor" flow.
 *
 * The connection is an SSH target, so this reuses the SSH connection card and
 * only swaps the endpoint: the remote Docker test adds the daemon and
 * API-version steps on the same connection. Save stores the pinned
 * fingerprint, then creates a default profile so the executor appears in the
 * hub, which lists profiles rather than executors.
 */
export function RemoteDockerCreatePage() {
  const { t } = useTranslation();
  const router = useRouter();
  const store = useAppStoreApi();
  const {
    items: secrets,
    loading: secretsLoading,
    failed: secretsFailed,
  } = useSecrets("global", undefined, undefined, true);
  const remote = useCreateRemoteCredentials("remote_docker");
  const [owner, setOwner] = useState("");
  const [saving, setSaving] = useState(false);

  const handleSave = useCallback(
    async (cfg: SSHExecutorConfig) => {
      setSaving(true);
      try {
        await remote.ensureGitIdentityLoaded();
        if (remote.llmProxyValidation) {
          throw new Error(t(`executors:llmProxyError_${remote.llmProxyValidation}`));
        }
        const profileConfig = buildRemoteProfileConfig({
          authMode: remote.authMode,
          remoteCredentials: remote.remoteCredentials,
          configBundleIds: remote.configBundleIds,
          agentEnvVars: remote.agentEnvVars,
          llmProxyBindings: remote.llmProxyBindings,
          gitIdentityMode: remote.gitIdentityMode,
          localGitIdentity: remote.localGitIdentity,
          gitUserName: remote.gitUserName,
          gitUserEmail: remote.gitUserEmail,
        });
        const created = await createExecutor({
          name: cfg.name,
          ...(owner ? { owner_user_id: owner } : {}),
          type: "remote_docker",
          config: buildInlineSSHExecutorConfig(cfg),
        });
        // The hub lists profiles, not bare executors, so an executor whose
        // default profile failed is stored but invisible: the administrator sees
        // only a failed save, and retrying adds a duplicate. Roll it back.
        let profile;
        try {
          profile = await createExecutorProfile(created.id, {
            name: cfg.name,
            config: profileConfig,
          });
        } catch (cause) {
          await deleteExecutor(created.id).catch(() => undefined);
          throw cause;
        }
        const next: Executor = {
          id: created.id,
          name: created.name,
          type: "remote_docker",
          status: "active",
          is_system: false,
          config: created.config,
          ...(owner ? { owner_user_id: owner } : {}),
          profiles: [profile],
          created_at: new Date().toISOString(),
          updated_at: new Date().toISOString(),
        };
        const current = store.getState().executors.items;
        const merged = current.some((e) => e.id === next.id) ? current : [...current, next];
        store.getState().setExecutors(merged);
        router.push(`/settings/executors/${profile.id}`);
      } finally {
        setSaving(false);
      }
    },
    [router, store, owner, remote, t],
  );

  return (
    <div className="space-y-8">
      <RemoteDockerCreateHeader />
      <RemoteDockerAuthorityNotice />
      <ExecutorOwnerChoice value={owner} onChange={setOwner} creating baseline="" />
      <SecretOptionsStatus loading={secretsLoading} failed={secretsFailed} />
      <fieldset disabled={saving}>
        <RemoteCredentialsCard
          {...remoteCredentialsCardProps("remote_docker", remote)}
          secrets={secrets}
        />
      </fieldset>
      <SSHConnectionCard onSave={handleSave} testConnection={testRemoteDockerConnection} />
    </div>
  );
}

/**
 * States the trust boundary where the profile is configured, not only in the
 * docs: the SSH user must reach the remote Docker socket, and Dockerfile
 * instructions execute with the daemon's authority.
 */
function RemoteDockerAuthorityNotice() {
  const { t } = useTranslation();
  return (
    <div
      className="rounded-md border border-amber-500/40 bg-amber-500/10 p-3 text-sm"
      data-testid="remote-docker-authority-notice"
    >
      {t("executors:remoteDockerAuthorityNotice")}
    </div>
  );
}

function RemoteDockerCreateHeader() {
  const { t } = useTranslation();
  const router = useRouter();
  return (
    <>
      <div className="flex flex-col gap-3 md:flex-row md:items-start md:justify-between">
        <div className="min-w-0">
          <div className="flex min-w-0 flex-wrap items-center gap-2">
            <IconBrandDocker className="h-5 w-5 text-muted-foreground" />
            <h2 className="min-w-0 break-words text-2xl font-bold">
              {t("executors:newRemoteDockerExecutor")}
            </h2>
            <Badge variant="outline" className="text-[10px]">
              {t("executors:remoteDocker")}
            </Badge>
          </div>
          <p className="mt-1 text-sm text-muted-foreground">
            {t("executors:remoteDockerCreateDescription")}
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
