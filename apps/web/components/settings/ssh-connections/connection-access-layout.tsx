"use client";
import { useTranslation } from "react-i18next";
import { SettingsGroup } from "../settings-group";
import type { ReactNode } from "react";

export function ConnectionAccessLayout({
  children,
  checks,
  reviewing = false,
}: {
  children: ReactNode;
  checks?: ReactNode;
  reviewing?: boolean;
}) {
  const { t } = useTranslation();
  return (
    <SettingsGroup title={t("settings:sshManager.setup.access")}>
      {children}
      {checks && (
        <fieldset disabled={reviewing} className="min-w-0">
          {checks}
        </fieldset>
      )}
    </SettingsGroup>
  );
}
