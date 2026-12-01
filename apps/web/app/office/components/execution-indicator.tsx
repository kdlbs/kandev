"use client";

import { IconPointFilled } from "@tabler/icons-react";
import { Tooltip, TooltipContent, TooltipTrigger } from "@kandev/ui/tooltip";
import { CompositorPulse } from "@kandev/ui/compositor-pulse";
import { cn } from "@/lib/utils";
import { useTranslation } from "react-i18next";

type ExecutionIndicatorProps = {
  status: string;
  isRunning: boolean;
  className?: string;
};

export function ExecutionIndicator({ status, isRunning, className }: ExecutionIndicatorProps) {
  const { t } = useTranslation();

  if (isRunning) {
    return (
      <Tooltip>
        <TooltipTrigger asChild>
          <span
            className={cn(
              "inline-flex shrink-0 items-center gap-1 whitespace-nowrap text-xs text-emerald-500",
              className,
            )}
          >
            <CompositorPulse className="inline-flex animate-pulse">
              <IconPointFilled className="h-3 w-3" />
            </CompositorPulse>
            {t("office:live")}
          </span>
        </TooltipTrigger>
        <TooltipContent>{t("office:agentIsActivelyWorkingOnThis")}</TooltipContent>
      </Tooltip>
    );
  }

  if (status === "in_review") {
    return (
      <span
        className={cn(
          "inline-flex shrink-0 items-center gap-1 whitespace-nowrap text-xs text-amber-500",
          className,
        )}
      >
        <IconPointFilled className="h-3 w-3" />
        {t("office:inReview")}
      </span>
    );
  }

  return null;
}
