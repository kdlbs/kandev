"use client";

import type { MouseEvent, ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { IconPencil, IconPlus } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";

/** Icon action in a row or group header, with a localized accessible name. */
export function IconAction({
  label,
  onClick,
  testId,
  disabled,
  children,
}: {
  label: string;
  onClick: (event: MouseEvent<HTMLButtonElement>) => void;
  testId?: string;
  disabled?: boolean;
  children: ReactNode;
}) {
  return (
    <Button
      type="button"
      variant="ghost"
      size="icon"
      onClick={onClick}
      disabled={disabled}
      aria-label={label}
      title={label}
      className="size-6 text-muted-foreground hover:text-foreground pointer-coarse:size-11 [&_svg]:size-3.5"
      data-testid={testId}
    >
      {children}
    </Button>
  );
}

export function EditRowButton({
  name,
  onClick,
  testId,
}: {
  name: string;
  onClick: (event: MouseEvent<HTMLButtonElement>) => void;
  testId?: string;
}) {
  const { t } = useTranslation();
  return (
    <IconAction label={t("task:envPanelEditNamed", { name })} onClick={onClick} testId={testId}>
      <IconPencil aria-hidden />
    </IconAction>
  );
}

export function AddRowButton({
  label,
  onClick,
  testId,
}: {
  label: string;
  onClick: (event: MouseEvent<HTMLButtonElement>) => void;
  testId?: string;
}) {
  return (
    <IconAction label={label} onClick={onClick} testId={testId}>
      <IconPlus aria-hidden />
    </IconAction>
  );
}
