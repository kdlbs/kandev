"use client";

import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { IconWifiOff } from "@tabler/icons-react";
import { useAppStore } from "@/components/state-provider";
import { AppNoticeBar } from "./app-notice-bar";

export function ConnectionLostNotice({ toggle }: { toggle?: ReactNode }) {
  const { t } = useTranslation();
  const status = useAppStore((state) => state.connection.status);
  const retrying = status === "connecting" || status === "reconnecting";
  return (
    <AppNoticeBar
      tone="warning"
      icon={IconWifiOff}
      title={t("sidebar:connectionLost")}
      body={
        <>
          {t("system:connectionLostNoticeBody")}
          {retrying && <> {t("system:connectionLostNoticeReconnecting")}</>}
        </>
      }
      testId="connection-lost-notice"
    >
      {toggle}
    </AppNoticeBar>
  );
}
