"use client";

import { IconX } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";

export function MobileTaskActionError({
  message,
  onDismiss,
  show = true,
}: {
  message: string | null;
  onDismiss: () => void;
  show?: boolean;
}) {
  const { t } = useTranslation();
  if (!show || !message) return null;
  return (
    <div
      role="alert"
      data-testid="mobile-task-action-error"
      className="mx-2 mb-2 flex min-h-11 items-center gap-2 rounded-md border border-destructive/40 bg-destructive/10 px-3 py-2 text-sm text-destructive"
    >
      <span className="min-w-0 flex-1">{message}</span>
      <button
        type="button"
        className="flex size-11 shrink-0 cursor-pointer items-center justify-center rounded-md hover:bg-destructive/10"
        aria-label={t("common:close")}
        onClick={onDismiss}
      >
        <IconX className="size-4" aria-hidden="true" />
      </button>
    </div>
  );
}
