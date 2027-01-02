"use client";

import { IconEraser } from "@tabler/icons-react";
import { Tooltip, TooltipContent, TooltipTrigger } from "@kandev/ui/tooltip";
import { useTranslation } from "react-i18next";

/**
 * Labeled desktop control that removes every selected repository and folder
 * row in one action. Rendered by the mixed picker only when the draft carries
 * two or more unlocked rows.
 */
export function ClearRepositoriesButton({ onClear }: { onClear: () => void }) {
  const { t } = useTranslation();
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <button
          type="button"
          onClick={onClear}
          data-testid="clear-all-repositories"
          className="inline-flex min-h-11 items-center justify-center gap-1.5 rounded-md px-2 text-xs text-muted-foreground hover:bg-muted hover:text-foreground cursor-pointer sm:min-h-7 sm:text-[11px]"
        >
          <IconEraser className="size-3.5" aria-hidden="true" />
          <span>{t("task:clearAll")}</span>
        </button>
      </TooltipTrigger>
      <TooltipContent>{t("task:clearAllHint")}</TooltipContent>
    </Tooltip>
  );
}
