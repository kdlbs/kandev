"use client";

import type { ReactElement } from "react";
import { IconActivity } from "@tabler/icons-react";
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from "@kandev/ui/tooltip";
import { cn } from "@/lib/utils";
import {
  useWorkspaceRunningTaskCount,
  useWorkspaceRunningTaskCountDescription,
} from "@/hooks/domains/workspace/use-workspace-running-task-counts";

// i18n-exempt: visual placeholder for an unknown numeric count.
const UNKNOWN_COUNT_PLACEHOLDER = "\u2013";

type BadgeProps = {
  workspaceId: string | null;
  className?: string;
  testId?: string;
};

/**
 * Compact activity icon and count. The owning control carries the localized
 * description, so the badge itself is decorative and keeps a fixed digit slot.
 */
export function WorkspaceRunningTaskCountBadge({
  workspaceId,
  className,
  testId = "workspace-running-task-count",
}: BadgeProps) {
  const count = useWorkspaceRunningTaskCount(workspaceId);
  if (!workspaceId) return null;
  const ready = count?.status === "ready";
  return (
    <span
      aria-hidden="true"
      data-testid={testId}
      data-workspace-id={workspaceId}
      className={cn(
        "inline-flex min-w-6 shrink-0 items-center justify-end gap-1 text-[11px] font-medium leading-none tabular-nums text-muted-foreground",
        className,
      )}
    >
      <IconActivity className="size-3.5 shrink-0" />
      <span className="min-w-[1.5ch] text-right">
        {ready ? count.runningTasks : UNKNOWN_COUNT_PLACEHOLDER}
      </span>
    </span>
  );
}

type TooltipProps = {
  workspaceId: string | null;
  workspaceName: string;
  children: ReactElement;
  onEscape?: () => void;
};

/**
 * Associates a row's localized running-task description with the row itself,
 * so keyboard focus and hover explain the visible count without adding a
 * nested action.
 */
export function WorkspaceRunningTaskCountTooltip({
  workspaceId,
  workspaceName,
  children,
  onEscape,
}: TooltipProps) {
  const description = useWorkspaceRunningTaskCountDescription(workspaceId, workspaceName);
  if (!workspaceId) return children;
  return (
    <TooltipProvider>
      <Tooltip>
        <TooltipTrigger asChild>{children}</TooltipTrigger>
        <TooltipContent
          onEscapeKeyDown={(event) => {
            // The tooltip's dismissable layer sits above the menu layer. Close
            // the owning menu directly so one Escape dismisses both.
            event.preventDefault();
            onEscape?.();
          }}
        >
          {description}
        </TooltipContent>
      </Tooltip>
    </TooltipProvider>
  );
}
