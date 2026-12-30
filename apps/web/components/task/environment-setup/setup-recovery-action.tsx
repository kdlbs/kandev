"use client";

import { useTranslation } from "react-i18next";
import { IconSettings } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import Link from "@/components/routing/app-link";
import { executorProfileSettingsPath } from "@/lib/settings/executor-settings-routes";
import { useTaskEnvironmentSetup } from "./use-environment-setup-task";

/**
 * Session recovery choices, except on a failed environment setup. Only a new
 * setup from the profile can submit a proposal, so that task links there.
 */
export function SetupRecoveryAction({
  taskId,
  children,
}: {
  taskId: string | null | undefined;
  children: React.ReactNode;
}) {
  const { t } = useTranslation();
  const { available, profileId, snapshot } = useTaskEnvironmentSetup(taskId ?? null);
  const run = snapshot?.active_run ?? snapshot?.latest_run;
  if (!available || !profileId || run?.status !== "failed") return children;
  return (
    <Button asChild size="sm" variant="outline" className="mt-3 cursor-pointer max-md:min-h-11">
      <Link href={executorProfileSettingsPath(profileId)} data-testid="setup-recovery-open-profile">
        <IconSettings className="mr-1 size-3.5" />
        {t("task:environmentSetupOpenProfile")}
      </Link>
    </Button>
  );
}
