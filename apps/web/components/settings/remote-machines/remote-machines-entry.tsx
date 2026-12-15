"use client";
import { useTranslation } from "react-i18next";
import { IconChevronRight, IconPlugConnected } from "@tabler/icons-react";
import { Badge } from "@kandev/ui/badge";
import Link from "@/components/routing/app-link";
import { useFeature } from "@/hooks/domains/features/use-feature";
import { useIsAdmin } from "@/hooks/domains/auth/use-is-admin";
import { useRemoteMachines } from "@/hooks/domains/settings/use-remote-machines";
import { REMOTE_MACHINES_SETTINGS_HREF } from "@/lib/settings/remote-machine-settings-routes";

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
    <Link
      href={REMOTE_MACHINES_SETTINGS_HREF}
      aria-describedby="remote-machines-entry-description"
      data-testid="remote-machines-entry"
      className="group flex w-full min-w-0 items-center gap-4 rounded-lg border border-border bg-card p-4 hover:bg-muted/40 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring cursor-pointer transition-colors duration-150 motion-reduce:transition-none"
    >
      <span className="shrink-0 rounded-md bg-muted p-2 text-muted-foreground">
        <IconPlugConnected className="size-5" aria-hidden />
      </span>
      <span className="min-w-0 flex-1">
        <span className="flex flex-wrap items-center gap-2 text-sm font-medium">
          {t("executors:remoteMachinesTitle")}
          {pending > 0 && (
            <Badge data-testid="remote-machines-pending-badge">
              {t("executors:remoteMachinesPendingCount", { count: pending })}
            </Badge>
          )}
        </span>
        <span
          id="remote-machines-entry-description"
          className="mt-1 block text-sm text-muted-foreground"
        >
          {t("executors:remoteMachinesEntryDescription")}
        </span>
      </span>
      <IconChevronRight className="size-4 shrink-0 text-muted-foreground" aria-hidden />
    </Link>
  );
}
