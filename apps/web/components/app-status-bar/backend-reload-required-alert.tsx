"use client";

import { useSyncExternalStore, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { IconRefresh } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { backendReloadCoordinator } from "@/lib/platform/backend-reload-coordinator";
import { AppNoticeBar } from "./app-notice-bar";

export function useBackendReloadNoticeActive(): boolean {
  const snapshot = useSyncExternalStore(
    backendReloadCoordinator.subscribe,
    backendReloadCoordinator.getSnapshot,
    backendReloadCoordinator.getSnapshot,
  );
  return snapshot.reloadRequired && snapshot.ownerCount === 0 && !snapshot.automaticReloadStarted;
}

export function BackendReloadRequiredNotice({ toggle }: { toggle?: ReactNode }) {
  const { t } = useTranslation();
  return (
    <AppNoticeBar
      tone="info"
      icon={IconRefresh}
      title={t("system:backendReloadRequiredTitle")}
      body={
        <>
          <span className="max-md:hidden">{t("system:backendReloadRequiredBody")} </span>
          {t("system:backendReloadRequiredWarning")}
        </>
      }
      testId="backend-reload-required-alert"
    >
      {toggle}
      <Button type="button" onClick={() => window.location.reload()}>
        {t("common:reload")}
      </Button>
    </AppNoticeBar>
  );
}
