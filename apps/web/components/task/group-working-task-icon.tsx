import { IconCircleDashed } from "@tabler/icons-react";
import { CompositorSpin } from "@kandev/ui/compositor-spin";
import { Tooltip, TooltipContent, TooltipTrigger } from "@kandev/ui/tooltip";
import { useTranslation } from "react-i18next";

type GroupWorkingTaskIconProps = {
  /** Label key for the parent's own state. */
  stateLabelKey: string;
  runningSubtaskCount: number;
  /** Whether the parent's own indicator is a check. */
  showCheck: boolean;
};

/** A resting parent whose subtasks are running: its own check inside a slow activity ring. */
export function GroupWorkingTaskIcon({
  stateLabelKey,
  runningSubtaskCount,
  showCheck,
}: GroupWorkingTaskIconProps) {
  const { t } = useTranslation();
  const label = t("task:groupWorking", { state: t(stateLabelKey), count: runningSubtaskCount });
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <span
          role="img"
          aria-label={label}
          tabIndex={0}
          data-testid="task-state-group-working"
          className="relative mt-[1px] flex h-3.5 w-3.5 shrink-0 rounded-sm focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-1"
        >
          <CompositorSpin
            aria-hidden="true"
            className="size-full text-yellow-500 [animation-duration:3s]"
          >
            <IconCircleDashed className="size-full" />
          </CompositorSpin>
          {showCheck && (
            <svg
              aria-hidden="true"
              data-testid="task-state-group-check"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              strokeWidth={2}
              strokeLinecap="round"
              strokeLinejoin="round"
              className="absolute inset-0 size-full text-green-500"
            >
              <path d="M9 12l2 2l4 -4" />
            </svg>
          )}
        </span>
      </TooltipTrigger>
      <TooltipContent side="right">{label}</TooltipContent>
    </Tooltip>
  );
}
