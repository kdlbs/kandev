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
      bodyClassName="min-h-0 overflow-y-auto overscroll-contain px-4 py-4 pb-[max(1rem,env(safe-area-inset-bottom))]"
      onCloseAutoFocus={(event) => {
        event.preventDefault();
        onRestoreFocus();
      }}
    >
      {children}
    </SettingsDialog>
  );
}
