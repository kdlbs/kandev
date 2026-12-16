"use client";

import { IconGitPullRequest } from "@tabler/icons-react";
import type { PRCIState } from "@/lib/types/github";
import { cn } from "@/lib/utils";
import { PRStatusCorner } from "./pr-status-corner";

export { PRCIMixedMark } from "./pr-status-corner";

export function AutomationIndicatorDots({
  autoFixEnabled,
  autoMergeEnabled,
}: {
  autoFixEnabled: boolean;
  autoMergeEnabled: boolean;
}) {
  return (
    <>
      {autoFixEnabled && (
        <span
          data-testid="pr-task-automation-auto-fix"
          className="absolute -left-0.5 -top-0.5 size-1 rounded-full bg-yellow-400 ring-1 ring-background"
          aria-hidden="true"
        />
      )}
      {autoMergeEnabled && (
        <span
          data-testid="pr-task-automation-auto-merge"
          className="absolute left-1/2 -translate-x-1/2 -bottom-[3px] size-1 rounded-full bg-purple-500 ring-1 ring-background"
          aria-hidden="true"
        />
      )}
    </>
  );
}

export function PRStatusGlyph({
  count,
  colorClassName,
  hasMergeConflicts = false,
  ciState = "none",
  cornerHasProgress = false,
  cornerHasFailure = false,
  autoFixEnabled = false,
  autoMergeEnabled = false,
  size = "task",
  className,
}: {
  count?: number;
  colorClassName?: string;
  hasMergeConflicts?: boolean;
  ciState?: PRCIState;
  cornerHasProgress?: boolean;
  cornerHasFailure?: boolean;
  autoFixEnabled?: boolean;
  autoMergeEnabled?: boolean;
  size?: "task" | "topbar";
  className?: string;
}) {
  // Explicit size classes keep button and menu defaults from resizing the SVGs.
  const dimension = size === "topbar" ? "size-4" : "size-3.5";
  return (
    <span
      className={cn(
        "inline-flex shrink-0 items-center",
        size === "task" ? "w-[21px]" : "w-[23px]",
        className,
      )}
      aria-hidden="true"
    >
      <span className={cn("relative inline-flex shrink-0", dimension, colorClassName)}>
        <IconGitPullRequest className={cn(dimension, colorClassName)} />
        <AutomationIndicatorDots
          autoFixEnabled={autoFixEnabled}
          autoMergeEnabled={autoMergeEnabled}
        />
        <PRStatusCorner
          count={count}
          ciState={ciState}
          hasMergeConflicts={hasMergeConflicts}
          cornerHasProgress={cornerHasProgress}
          cornerHasFailure={cornerHasFailure}
        />
      </span>
    </span>
  );
}
