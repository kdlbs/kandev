"use client";

import { useTranslation } from "react-i18next";
import { SettingsConfirmDialog } from "@/components/settings/settings-dialog";

type AutomationDeleteConfirmDialogProps = {
  open: boolean;
  automationName: string;
  isDeleting?: boolean;
  onOpenChange: (open: boolean) => void;
  onConfirm: () => Promise<boolean | void> | boolean | void;
};

export function AutomationDeleteConfirmDialog({
  open,
  automationName,
  isDeleting = false,
  onOpenChange,
  onConfirm,
}: AutomationDeleteConfirmDialogProps) {
  const { t } = useTranslation();
  return (
    <SettingsConfirmDialog
      open={open}
      onOpenChange={onOpenChange}
      title={t("automations:deleteAutomationTitle")}
      description={t("automations:deleteAutomationDescription", { name: automationName })}
      destructive
      pending={isDeleting}
      contentTestId="automation-delete-confirm-dialog"
      confirmTestId="automation-delete-confirm"
      confirmLabel={t("automations:delete")}
      onConfirm={onConfirm}
    />
  );
}
