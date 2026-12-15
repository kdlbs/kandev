"use client";

import { IconRefresh } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import { useAppStore } from "@/components/state-provider";

/** Whether a reset deleted the session's environment and no new one is mapped yet. */
export function useSessionEnvironmentReset(sessionId: string | null | undefined): boolean {
  return useAppStore((state) => Boolean(sessionId && state.environmentResetBySessionId[sessionId]));
}

/** Stands in for a workspace pane while the session's environment is reset. */
export function EnvironmentResetNotice() {
  const { t } = useTranslation();
  return (
    <div data-testid="environment-reset-notice" role="status" className="h-full w-full min-w-0 p-4">
      <div className="flex min-w-0 items-start gap-2">
        <IconRefresh
          className="mt-0.5 h-4 w-4 flex-shrink-0 text-muted-foreground"
          aria-hidden="true"
        />
        <div className="min-w-0 flex-1">
          <div className="text-sm font-medium text-foreground">{t("task:environmentReset")}</div>
          <p className="mt-1 text-xs leading-relaxed text-muted-foreground">
            {t("task:envPanelFreshEnvironment")}
          </p>
        </div>
      </div>
    </div>
  );
}
