"use client";

import { useCanManageOrgConfig } from "@/hooks/domains/auth/use-can-manage-org-config";
import { useIsAdmin } from "@/hooks/domains/auth/use-is-admin";
import { useMemo } from "react";
import { useTranslation } from "react-i18next";
import { useAppStore } from "@/components/state-provider";
import { useExecutorAvailability } from "@/hooks/domains/system/use-executor-policy";
import { useFeature } from "@/hooks/domains/features/use-feature";
import { usePlugins } from "@/hooks/domains/plugins/use-plugins";
import { resolveSettingsDiscovery } from "@/lib/settings-discovery/resolve";

export function useSettingsDiscovery() {
  const { t } = useTranslation();
  const authEnabled = useFeature("auth");
  const multiTenancyEnabled = useFeature("multiTenancy");
  const coordinatorEnabled = useFeature("coordinator");
  const sshEnabled = useFeature("sshConnectionManager");
  const isAdmin = useIsAdmin();
  const showSSHConnections = sshEnabled && isAdmin;
  const canManageOrgConfig = useCanManageOrgConfig();
  const showRemoteMachines = useFeature("remoteMachines") && canManageOrgConfig;
  const officeEnabled = useFeature("office");
  const authMode = useAppStore((state) => state.auth.mode);
  const role = useAppStore((state) => state.auth.user?.role);
  const workspaces = useAppStore((state) => state.workspaces.items);
  const agents = useAppStore((state) => state.settingsAgents.items);
  const executors = useAppStore((state) => state.executors.items);
  const { items: plugins } = usePlugins();
  const canManageExecutorPolicy = useExecutorAvailability()?.can_manage;
  const showAccount = authEnabled && authMode === "enabled";
  const showUsers = authEnabled && (role === undefined || role === "admin");
  // Operator-only in practice, but that answer costs a request; the feature
  // gate keeps the entry out of search on installs that never enabled it, and
  // the page turns a non-operator away.
  const showOrganizations = authEnabled && multiTenancyEnabled;
  const ssoAdmin = useAppStore((state) => state.auth.sso?.admin === true);
  const showSSO = authEnabled && ssoAdmin;

  return useMemo(
    () =>
      resolveSettingsDiscovery({
        t,
        canManageExecutorPolicy,
        showAccount,
        showUsers,
        showOrganizations,
        showSSO,
        coordinatorEnabled,
        showSSHConnections,
        showRemoteMachines,
        officeEnabled,
        workspaces,
        agents,
        executors,
        plugins,
      }),
    [
      agents,
      canManageExecutorPolicy,
      coordinatorEnabled,
      officeEnabled,
      executors,
      plugins,
      showAccount,
      showOrganizations,
      showSSO,
      showSSHConnections,
      showRemoteMachines,
      showUsers,
      t,
      workspaces,
    ],
  );
}
