"use client";

import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { IconDatabase } from "@tabler/icons-react";
import type { MaintenanceShrink } from "@/lib/types/system";
import { formatBytes } from "@/lib/utils/format-bytes";
import { AppNoticeBar } from "./app-notice-bar";
import { DatabaseSectionLink } from "./maintenance-progress-notice";

type ShrinkSuggestionNoticeProps = {
  shrink: MaintenanceShrink;
  toggle?: ReactNode;
  onClose: () => void;
};

/**
 * Suggests a shrink after a long run finished. The link opens the database
 * section, and nothing here starts the shrink.
 */
export function ShrinkSuggestionNotice({ shrink, toggle, onClose }: ShrinkSuggestionNoticeProps) {
  const { t } = useTranslation();
  return (
    <AppNoticeBar
      tone="neutral"
      icon={IconDatabase}
      title={t("system:maintenance.shrink.noticeTitle")}
      body={t("system:maintenance.shrink.noticeBody", {
        size: formatBytes(shrink.reusable_bytes),
      })}
      onClose={onClose}
      closeLabel={t("system:close")}
      testId="shrink-suggestion-notice"
    >
      <DatabaseSectionLink label={t("system:maintenance.shrink.action")} />
      {toggle}
    </AppNoticeBar>
  );
}
