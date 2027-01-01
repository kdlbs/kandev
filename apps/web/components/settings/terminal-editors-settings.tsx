"use client";

import { useTranslation } from "react-i18next";
import { EditorsSettings } from "@/components/settings/editors-settings";
import { TerminalSettings } from "@/components/settings/terminal-settings";
import { SettingsPageHeader } from "@/components/settings/settings-typography";

/** Terminal & Editors: the former Terminal and Editors pages as one page. */
export function TerminalEditorsSettings() {
  const { t } = useTranslation();
  return (
    <div className="space-y-6">
      <SettingsPageHeader
        title={t("settings:terminalAndEditors")}
        description={t("settings:configureTheIncludedCodeEditorAnd")}
      />
      <TerminalSettings />
      <EditorsSettings embedded />
    </div>
  );
}
