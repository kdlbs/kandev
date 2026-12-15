"use client";
import { useTranslation } from "react-i18next";
import { IconPlugConnected } from "@tabler/icons-react";
import { Badge } from "@kandev/ui/badge";
import { useFeature } from "@/hooks/domains/features/use-feature";
import { useIsAdmin } from "@/hooks/domains/auth/use-is-admin";
import { useRemoteMachines } from "@/hooks/domains/settings/use-remote-machines";
import { REMOTE_MACHINES_SETTINGS_HREF } from "@/lib/settings/remote-machine-settings-routes";
import { SettingsPageEntry } from "../settings-page-entry";

export function RemoteMachinesEntry() {
  const enabled = useFeature("remoteMachines");
  const admin = useIsAdmin();
  if (!enabled || !admin) return null;
  return <RemoteMachinesEntryLink />;
}

function RemoteMachinesEntryLink() {
  const { t } = useTranslation();
  const { overview } = useRemoteMachines(true);
  const pending = (overview?.machines ?? []).filter(
    (machine) => machine.state === "pending",
  ).length;
  return (
    <SettingsPageEntry
      href={REMOTE_MACHINES_SETTINGS_HREF}
      icon={IconPlugConnected}
      title={t("executors:remoteMachinesTitle")}
      description={t("executors:remoteMachinesEntryDescription")}
      descriptionId="remote-machines-entry-description"
      testId="remote-machines-entry"
      badge={
        pending > 0 && (
          <Badge data-testid="remote-machines-pending-badge">
            {t("executors:remoteMachinesPendingCount", { count: pending })}
          </Badge>
        )
      }
    />
  );
}
