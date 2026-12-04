"use client";

import { useCallback, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { executorProfileSettingsPath } from "@/lib/settings/executor-settings-routes";
import { useRouter } from "@/lib/routing/client-router";
import { Badge } from "@kandev/ui/badge";
import { Button } from "@kandev/ui/button";
import { Separator } from "@kandev/ui/separator";
import { IconTerminal2 } from "@tabler/icons-react";
import { ExecutorOwnerChoice } from "@/components/settings/executor-ownership";
import { useAppStoreApi } from "@/components/state-provider";
import { useSecrets } from "@/hooks/domains/settings/use-secrets";
import {
  createExecutor,
  createExecutorProfile,
  deleteExecutor,
  updateExecutor,
} from "@/lib/api/domains/settings-api";
import { SSHConnectionCard } from "@/components/settings/ssh-connection-card";
import type { SSHExecutorConfig } from "@/components/settings/ssh-connection-card";
import { RemoteCredentialsCard } from "@/components/settings/profile-edit/remote-credentials-card";
import { buildRemoteProfileConfig } from "@/components/settings/profile-edit/build-create-profile-config";
import {
  remoteCredentialsCardProps,
  useCreateRemoteCredentials,
} from "@/components/settings/profile-edit/use-create-remote-credentials";
import { getExecutorLabel } from "@/lib/executor-icons";
import { settingsActionClassName } from "@/components/settings/settings-control";
import { buildSSHExecutorConfig } from "./ssh-config";
import type { Executor } from "@/lib/types/http";

const EXECUTORS_ROUTE = "/settings/executors";

type CreatedExecutor = Awaited<ReturnType<typeof createExecutor>>;

/**
 * SSH-specific "new executor" flow. Renders just the SSHConnectionCard;
 * Save POSTs to /api/v1/executors with type=ssh and the freshly-pinned
 * fingerprint, then immediately creates a default profile under it (the
 * /settings/executors index lists profiles, so an executor with no
 * profile would otherwise be invisible). Routes to the profile-edit page
 * after both writes succeed — that's where the user picks the shell,
 * probes for installed agents, and tunes per-task config (workdir,
 * prepare script, credentials). The host-level executor page
 * (/settings/executors/ssh/:id) remains reachable for re-trust and
 * sessions inspection.
 */
export function SSHCreatePage() {
  const router = useRouter();
  const store = useAppStoreApi();
  const { items: secrets } = useSecrets();
  const remote = useCreateRemoteCredentials("ssh");
  const [owner, setOwner] = useState("");
  // A profile failure deletes its parent. If that rollback is not confirmed,
  // keep the parent so the next Save reconciles it instead of creating an
  // invisible duplicate executor.
  const retainedParent = useRef<CreatedExecutor | null>(null);

  const handleSave = useCallback(
    async (cfg: SSHExecutorConfig) => {
      // Snapshot the credentials draft when Save starts so a late edit cannot
      // split the two writes.
      const profileConfig = buildRemoteProfileConfig({
        authMode: remote.authMode,
        remoteCredentials: remote.remoteCredentials,
        configBundleIds: remote.configBundleIds,
        agentEnvVars: remote.agentEnvVars,
        gitIdentityMode: remote.gitIdentityMode,
        localGitIdentity: remote.localGitIdentity,
        gitUserName: remote.gitUserName,
        gitUserEmail: remote.gitUserEmail,
      });
      const executorConfig = buildSSHExecutorConfig(cfg);
      const retained = retainedParent.current;
      let created: CreatedExecutor;
      if (retained) {
        await updateExecutor(retained.id, { name: cfg.name, config: executorConfig });
        created = { ...retained, name: cfg.name, config: executorConfig };
      } else {
        created = await createExecutor({
          name: cfg.name,
          ...(owner ? { owner_user_id: owner } : {}),
          type: "ssh",
          config: executorConfig,
        });
      }
      // Auto-create a default profile so the executor shows up in the
      // /settings/executors list (which flattens by profile). The profile
      // carries the same name as the executor and inherits the connection
      // config; users can add more profiles later if they want different
      // workdir roots / prepare scripts / env vars on the same host.
      let profile;
      try {
        profile = await createExecutorProfile(created.id, {
          name: cfg.name,
          config: profileConfig,
        });
      } catch (cause) {
        // The hub lists profiles, not bare executors. Roll back the parent so
        // a retry reuses one pair instead of an invisible duplicate. A failed
        // delete keeps the parent id for the next Save to reconcile.
        const rollback = await deleteExecutor(created.id).catch(() => ({ success: false }));
        retainedParent.current = rollback.success ? null : created;
        throw cause;
      }
      retainedParent.current = null;
      const next: Executor = {
        id: created.id,
        name: created.name,
        type: "ssh",
        status: "active",
        is_system: false,
        config: created.config,
        ...(owner ? { owner_user_id: owner } : {}),
        profiles: [profile],
        created_at: new Date().toISOString(),
        updated_at: new Date().toISOString(),
      };
      // Read the latest store snapshot at write time so a concurrent
      // updater (another fetch, a WS event, etc.) that landed while
      // createExecutor was in-flight doesn't get overwritten. Dedupe
      // on id so a WS event that already inserted this executor doesn't
      // double-list it after our append.
      const current = store.getState().executors.items;
      const merged = current.some((e) => e.id === next.id) ? current : [...current, next];
      store.getState().setExecutors(merged);
      router.push(executorProfileSettingsPath(profile.id));
    },
    [router, store, owner, remote],
  );

  return (
    <div className="space-y-8">
      <SSHCreateHeader />
      <ExecutorOwnerChoice value={owner} onChange={setOwner} creating baseline="" />
      <RemoteCredentialsCard {...remoteCredentialsCardProps("ssh", remote)} secrets={secrets} />
      <SSHConnectionCard onSave={handleSave} />
    </div>
  );
}

function SSHCreateHeader() {
  const { t } = useTranslation();
  const router = useRouter();
  return (
    <>
      <div className="flex flex-col gap-3 md:flex-row md:items-start md:justify-between">
        <div className="min-w-0">
          <div className="flex min-w-0 flex-wrap items-center gap-2">
            <IconTerminal2 className="h-5 w-5 text-muted-foreground" />
            <h2 className="min-w-0 break-words text-2xl font-bold">
              {t("executors:newSshExecutor")}
            </h2>
            <Badge variant="outline" className="text-[10px]">
              {getExecutorLabel("ssh")}
            </Badge>
          </div>
          <p className="mt-1 text-sm text-muted-foreground">
            {t("executors:sshCreateDescription")}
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
