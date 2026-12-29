"use client";

import { useTranslation } from "react-i18next";
import { cn } from "@/lib/utils";
import { getTaskMoveErrorMessage } from "./task-move-error-message";

/**
 * Reason a submitted move was refused, shown inside the surface that sent it.
 * Page banners can sit behind an open popover or drawer.
 */
export function WorkflowMoveError({
  error,
  isTouchSurface,
  className,
}: {
  error: unknown;
  isTouchSurface: boolean;
  className?: string;
}) {
  const { t } = useTranslation();
  if (!error) return null;
  return (
    <p
      role="alert"
      data-testid="workflow-move-error"
      className={cn("text-destructive", isTouchSurface ? "text-sm" : "text-xs", className)}
    >
      {getTaskMoveErrorMessage(error, t("task:taskMoveErrorGeneric"), t)}
    </p>
  );
}
