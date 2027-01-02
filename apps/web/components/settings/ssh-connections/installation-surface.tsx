"use client";

import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { SettingsDialog } from "@/components/settings/settings-dialog";

export function InstallationSurface({
  account,
  children,
  onClose,
  onRestoreFocus,
}: {
  account: string;
  children: ReactNode;
  onClose: () => void;
  onRestoreFocus: () => void;
}) {
  const { t } = useTranslation();
  return (
    <SettingsDialog
      open
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
      title={t("settings:sshManager.ui.installKey")}
      description={account}
      contentTestId="ssh-installation-surface"
      onCloseAutoFocus={(event) => {
        event.preventDefault();
        onRestoreFocus();
      }}
    >
      {children}
    </SettingsDialog>
  );
}
