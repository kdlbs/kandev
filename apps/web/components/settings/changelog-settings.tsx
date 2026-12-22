"use client";

import { useTranslation } from "react-i18next";
import { ChangelogNotificationCard } from "@/components/settings/changelog-notification-card";
import { ChangelogList } from "@/components/settings/changelog-list";

export function ChangelogSettings() {
  const { t } = useTranslation();
  return (
    <div className="max-w-3xl space-y-6">
      <h2 data-testid="system-page-title" className="text-2xl font-bold">
        {t("common:changelog")}
      </h2>
      <ChangelogList />
      <ChangelogNotificationCard />
    </div>
  );
}
