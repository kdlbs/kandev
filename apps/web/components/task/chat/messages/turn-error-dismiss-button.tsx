"use client";

import { Button } from "@kandev/ui/button";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import { useTranslation } from "react-i18next";

/**
 * Current failed-turn dismissal. The owning action group supplies the callback
 * and shared busy state so continuation and dismissal cannot overlap.
 */
export function TaskTurnErrorDismissButton({
  disabled = false,
  onClick,
}: {
  disabled?: boolean;
  onClick: () => void;
}) {
  const { t } = useTranslation();
  return (
    <Button
      variant="ghost"
      size="default"
      className={controlSizingClassName(
        "standard",
        "cursor-pointer whitespace-normal break-words px-2 text-xs text-muted-foreground",
      )}
      disabled={disabled}
      onClick={onClick}
      data-testid="turn-error-dismiss-button"
    >
      {t("task:dismiss")}
    </Button>
  );
}
