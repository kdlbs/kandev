"use client";

import { useTranslation } from "react-i18next";
import { SettingsPageHeader } from "@/components/settings/settings-typography";
import { ChangelogNotificationCard } from "@/components/settings/changelog-notification-card";
import { ChangelogList } from "@/components/settings/changelog-list";

export function ChangelogSettings() {
  const { t } = useTranslation();
  return (
    <div className="space-y-6">
      <SettingsPageHeader title={t("common:changelog")} titleTestId="system-page-title" />
      <ChangelogList />
      <ChangelogNotificationCard />
    </div>
  );
}
