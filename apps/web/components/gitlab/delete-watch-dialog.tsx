"use client";

import { useTranslation } from "react-i18next";
import { SettingsConfirmDialog } from "@/components/settings/settings-dialog";

export function DeleteWatchDialog({
  open,
  onOpenChange,
  watchLabel,
  onConfirm,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  watchLabel: string;
  onConfirm: () => Promise<void>;
}) {
  const { t } = useTranslation();
  return (
    <SettingsConfirmDialog
      open={open}
      onOpenChange={onOpenChange}
      title={t("gitlab:deleteWatchTitle", { label: watchLabel })}
      description={t("gitlab:thisWillDeleteEveryTaskCreated")}
      destructive
      contentTestId="delete-watch-dialog"
      confirmLabel={t("gitlab:deleteWatch")}
      onConfirm={onConfirm}
    />
  );
}
