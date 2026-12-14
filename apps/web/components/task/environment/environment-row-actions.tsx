"use client";

import { useTranslation } from "react-i18next";
import { IconPencil, IconPlus } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";

/** Touch-sized icon action that opens a row editor. */
export function EditRowButton({
  name,
  onClick,
  testId,
}: {
  name: string;
  onClick: () => void;
  testId?: string;
}) {
  const { t } = useTranslation();
  return (
    <Button
      type="button"
      variant="ghost"
      size="icon"
      onClick={onClick}
      aria-label={t("task:envPanelEditNamed", { name })}
      data-testid={testId}
    >
      <IconPencil aria-hidden />
    </Button>
  );
}

export function AddRowButton({
  label,
  onClick,
  testId,
}: {
  label: string;
  onClick: () => void;
  testId?: string;
}) {
  return (
    <Button
      type="button"
      variant="outline"
      size="sm"
      onClick={onClick}
      className="pointer-coarse:min-h-11"
      data-testid={testId}
    >
      <IconPlus aria-hidden />
      {label}
    </Button>
  );
}
