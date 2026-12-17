"use client";

import type { ReactElement } from "react";
import { IconActivity } from "@tabler/icons-react";
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from "@kandev/ui/tooltip";
import { cn } from "@/lib/utils";
import type { WorkspaceRunningTaskCount } from "@/lib/state/slices/workspace/workspace-running-counts";
import {
  useWorkspaceRunningTaskCount,
  useWorkspaceRunningTaskCountDescription,
} from "@/hooks/domains/workspace/use-workspace-running-task-counts";

// i18n-exempt: visual placeholder for an unknown numeric count.
const UNKNOWN_COUNT_PLACEHOLDER = "\u2013";

type BadgeVariant = "activity" | "heading";

type BadgeProps = {
  workspaceId: string | null;
  className?: string;
  testId?: string;
  variant?: BadgeVariant;
};

type HeadingContentProps = {
  count: WorkspaceRunningTaskCount | undefined;
  testId: string;
};

/**
 * The Tasks heading keeps only a breathing amber dot and the digits. The dot
 * slot matches the old icon width so the halo has room, and the digits stay
 * right-aligned in their reserved column as the count grows.
 */
function HeadingBadgeContent({ count, testId }: HeadingContentProps) {
  const runningTasks = count?.status === "ready" ? count.runningTasks : null;
  const unknown = runningTasks == null;
  return (
    <>
      <span className="relative flex size-3.5 shrink-0 items-center justify-center">
        {!unknown && (
          <>
            <span
              data-testid={`${testId}-halo`}
              className="workspace-running-task-count-halo absolute inset-0 m-auto size-1.5 rounded-full bg-amber-500 opacity-0"
            />
            <span
              data-testid={`${testId}-dot`}
              className="relative size-1.5 rounded-full bg-amber-500"
            />
          </>
        )}
      </span>
      <span className="min-w-[1.5ch] text-right">
        {unknown ? UNKNOWN_COUNT_PLACEHOLDER : runningTasks}
      </span>
    </>
  );
}

/**
 * Compact activity icon and count. The owning control carries the localized
 * description, so the badge itself is decorative and keeps a fixed digit slot.
 * The heading variant swaps the icon for the breathing dot and hides a ready
 * zero; workspace rows keep the activity icon and always show their count.
 */
export function WorkspaceRunningTaskCountBadge({
  workspaceId,
  className,
  testId = "workspace-running-task-count",
  variant = "activity",
}: BadgeProps) {
  const count = useWorkspaceRunningTaskCount(workspaceId);
  if (!workspaceId) return null;
  const runningTasks = count?.status === "ready" ? count.runningTasks : null;
  if (variant === "heading" && runningTasks === 0) return null;
  return (
    <span
      aria-hidden="true"
      data-testid={testId}
      data-workspace-id={workspaceId}
      data-variant={variant}
      className={cn(
        "inline-flex min-w-6 shrink-0 items-center justify-end gap-1 text-[11px] font-medium leading-none tabular-nums text-muted-foreground",
        className,
      )}
    >
      {variant === "heading" ? (
        <HeadingBadgeContent count={count} testId={testId} />
      ) : (
        <>
          <IconActivity className="size-3.5 shrink-0" />
          <span className="min-w-[1.5ch] text-right">
            {runningTasks ?? UNKNOWN_COUNT_PLACEHOLDER}
          </span>
        </>
      )}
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
