"use client";

import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { settingsActionClassName } from "@/components/settings/settings-control";
import { IconLoader2, IconRefresh } from "@tabler/icons-react";
import type {
  EnvironmentSetupRevision,
  EnvironmentSetupRun,
} from "@/lib/api/domains/environment-setup-api";

/** Why the setup of this task never started. The chat keeps the full output. */
export function LaunchFailedNotice({ run }: { run: EnvironmentSetupRun }) {
  const { t } = useTranslation();
  return (
    <div
      role="alert"
      className="space-y-1 rounded-md border border-destructive/30 bg-destructive/5 p-3 text-xs"
      data-testid="environment-setup-panel-launch-error"
    >
      <p className="break-words text-destructive">
        {t("executors:environmentSetupRunLaunchFailed", { message: run.error_message ?? "" })}
      </p>
      <p className="text-muted-foreground">{t("task:environmentSetupLaunchFailedHint")}</p>
    </div>
  );
}

export function SavedSetupNotice({
  active,
  cleanupRun,
  onRetryCleanup,
}: {
  active?: EnvironmentSetupRevision;
  cleanupRun?: EnvironmentSetupRun;
  onRetryCleanup: (runId: string) => void | Promise<unknown>;
}) {
  const { t } = useTranslation();
  if (!active) return null;
  return (
    <div className="space-y-2" data-testid="environment-setup-panel-saved">
      <div className="text-sm font-medium">{t("task:environmentSetupSavedNotice")}</div>
      <p className="text-xs text-muted-foreground">{t("task:environmentSetupTaskCompleteHint")}</p>
      {cleanupRun?.cleanup_error && (
        <div
          className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-destructive/30 bg-destructive/5 p-2 text-xs"
          role="alert"
          data-testid="environment-setup-panel-cleanup-error"
        >
          <p className="min-w-0 text-destructive">{t("task:environmentSetupRunCleanupFailed")}</p>
          <Button
            type="button"
            size="sm"
            variant="outline"
            className={settingsActionClassName("cursor-pointer")}
            onClick={() => void onRetryCleanup(cleanupRun.id)}
            data-testid="environment-setup-panel-retry-cleanup"
          >
            <IconRefresh className="mr-1 size-3.5" />
            {t("task:environmentSetupRetryRunCleanup")}
          </Button>
        </div>
      )}
      <div className="divide-y divide-border/70 pt-1 text-xs">
        {active.repositories.map((repository, index) => (
          <div
            key={`${repository.repository_id}-${index}`}
            className="flex min-w-0 items-center justify-between gap-2 py-1.5"
          >
            <span className="truncate font-medium">
              {repository.repository_name || repository.repository_id}
            </span>
            <span className="font-mono text-[11px] text-muted-foreground">
              {repository.base_branch}
            </span>
          </div>
        ))}
      </div>
    </div>
  );
}

export function AgentWorkingNotice({ run }: { run?: EnvironmentSetupRun }) {
  const { t } = useTranslation();
  return (
    <div
      className="flex items-start gap-2 rounded-md border border-primary/30 bg-primary/5 p-3 text-xs"
      data-testid="environment-setup-panel-agent"
    >
      <IconLoader2 className="mt-0.5 size-4 shrink-0 animate-spin text-primary" />
      <div className="space-y-1">
        <div className="font-medium">
          {run?.status === "starting"
            ? t("task:agentIsStarting")
            : t("task:environmentSetupAgentWorking")}
        </div>
        {run?.status === "active" && (
          <p className="text-muted-foreground">
            {t("task:environmentSetupAgentWorkingDescription")}
          </p>
        )}
      </div>
    </div>
  );
}
