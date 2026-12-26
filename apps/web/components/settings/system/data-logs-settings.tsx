"use client";

import { useEffect, useState } from "react";
import { Separator } from "@kandev/ui/separator";
import { useTranslation } from "react-i18next";
import { SettingsGroup } from "@/components/settings/settings-group";
import {
  SettingsTabs,
  SettingsTabsList,
  SettingsTabsPanel,
  type SettingsTabOption,
} from "@/components/settings/settings-tabs";
import { BackupsTable } from "@/components/settings/system/backups-table";
import { DatabaseStatsCard } from "@/components/settings/system/database-stats-card";
import { DatabaseCleanup } from "@/components/settings/system/database-cleanup";
import { LogViewer } from "@/components/settings/system/log-viewer";
import { useSettingsTab } from "@/hooks/domains/settings/use-settings-tab";
import { useIsAdmin } from "@/hooks/domains/auth/use-is-admin";
import { useDatabaseStats } from "@/hooks/domains/system/use-database-stats";
import { useRouter } from "@/lib/routing/client-router";
import { settingsTargetFromHash } from "@/lib/settings-discovery/target";
import { SYSTEM_SETTINGS_TARGETS } from "@/lib/settings-discovery/catalog/system";
import { SystemRouteShell } from "./system-route-shell";

const DATA_LOGS_TARGET_TO_TAB = {
  [SYSTEM_SETTINGS_TARGETS.database]: "database",
  [SYSTEM_SETTINGS_TARGETS.databaseCleanup]: "database",
  [SYSTEM_SETTINGS_TARGETS.toolPayloadRetention]: "database",
  [SYSTEM_SETTINGS_TARGETS.archivedDataRetention]: "database",
  [SYSTEM_SETTINGS_TARGETS.backups]: "backups",
  [SYSTEM_SETTINGS_TARGETS.logs]: "logs",
} as const;

function DatabasePanel() {
  const stats = useDatabaseStats();
  const isAdmin = useIsAdmin();
  return (
    <div className="space-y-8">
      <DatabaseCleanup />
      <Separator />
      <DatabaseStatsCard stats={stats} isAdmin={isAdmin} />
    </div>
  );
}

function BackupsPanel() {
  const stats = useDatabaseStats();
  const backupDirectory = stats.database?.backup_directory || undefined;
  return (
    <div className="space-y-8" data-testid="settings-data-storage-backups-panel">
      <BackupsTable backupDirectory={backupDirectory} />
    </div>
  );
}

function LogsPanel() {
  const { t } = useTranslation();
  return (
    <SettingsGroup
      title={t("system:navLogs")}
      description={t("settings:logsPageDescription")}
      discoveryTargetId={SYSTEM_SETTINGS_TARGETS.logs}
      contentClassName="divide-y-0"
    >
      <LogViewer />
    </SettingsGroup>
  );
}

export function DataLogsSettings() {
  const { t } = useTranslation();
  const router = useRouter();
  const [locationHash, setLocationHash] = useState(() =>
    typeof window === "undefined" ? "" : window.location.hash,
  );
  const tabs: SettingsTabOption[] = [
    { id: "database", label: t("system:navDatabase") },
    { id: "backups", label: t("system:navBackups") },
    { id: "logs", label: t("system:navLogs") },
  ];
  const { value, selectTab } = useSettingsTab({
    tabs: tabs.map((tab) => tab.id),
    defaultTab: "database",
    targetToTab: DATA_LOGS_TARGET_TO_TAB,
  });

  useEffect(() => {
    const updateHash = () => setLocationHash(window.location.hash);
    window.addEventListener("hashchange", updateHash);
    window.addEventListener("popstate", updateHash);
    return () => {
      window.removeEventListener("hashchange", updateHash);
      window.removeEventListener("popstate", updateHash);
    };
  }, []);

  useEffect(() => {
    const targetId = settingsTargetFromHash(locationHash);
    if (targetId !== SYSTEM_SETTINGS_TARGETS.retention) return;
    const params = new URLSearchParams(window.location.search);
    params.set("tab", "office-retention");
    router.replace(`/settings/system/storage?${params.toString()}${locationHash}`, {
      scroll: false,
    });
  }, [locationHash, router]);

  useEffect(() => {
    const targetId = settingsTargetFromHash(locationHash);
    if (targetId !== SYSTEM_SETTINGS_TARGETS.backups) return;
    const params = new URLSearchParams(window.location.search);
    if (params.get("tab") === "backups") return;
    params.set("tab", "backups");
    router.replace(`/settings/system/data-storage?${params.toString()}${locationHash}`, {
      scroll: false,
    });
  }, [locationHash, router]);

  return (
    <SettingsTabs tabs={tabs} value={value} onValueChange={selectTab}>
      <SystemRouteShell
        titleKey="system:navDataStorage"
        descriptionKey="system:dataStoragePageDescription"
        tabs={<SettingsTabsList ariaLabel={t("system:navDataStorage")} />}
      >
        <SettingsTabsPanel value="database" testId="settings-data-storage-database">
          <DatabasePanel />
        </SettingsTabsPanel>
        <SettingsTabsPanel value="backups" testId="settings-data-storage-backups">
          <BackupsPanel />
        </SettingsTabsPanel>
        <SettingsTabsPanel value="logs" testId="settings-data-storage-logs">
          <LogsPanel />
        </SettingsTabsPanel>
      </SystemRouteShell>
    </SettingsTabs>
  );
}
