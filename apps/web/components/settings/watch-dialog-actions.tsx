"use client";

import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";

export function WatchDialogActions({
  onCancel,
  onSubmit,
  saving,
  submitLabel,
  savingLabel,
}: {
  onCancel: () => void;
  onSubmit: () => void;
  saving: boolean;
  submitLabel: string;
  savingLabel: string;
}) {
  const { t } = useTranslation();
  return (
    <>
      <Button type="button" variant="outline" onClick={onCancel} className="cursor-pointer">
        {t("common:cancel")}
      </Button>
      <Button type="button" onClick={onSubmit} disabled={saving} className="cursor-pointer">
        {saving ? savingLabel : submitLabel}
      </Button>
    </>
  );
}
