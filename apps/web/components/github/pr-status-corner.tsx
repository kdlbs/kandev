"use client";

import { IconAlertTriangleFilled, IconLockFilled, IconX } from "@tabler/icons-react";
import type { PRCIState } from "@/lib/types/github";
import { cn } from "@/lib/utils";

const AMBER = "text-[#D97706] dark:text-[#FBBF24]";
const RED = "text-red-500";
const MIXED_ID = "pr-ci-bubble-failed-in-progress";

function CIProgressRing({ failed, composer = false }: { failed: boolean; composer?: boolean }) {
  return (
    <span
      data-testid="pr-ci-progress-ring"
      className={cn(
        "rounded-full border-[1.5px] border-current border-t-transparent motion-safe:animate-spin motion-safe:[animation-duration:1.39s]",
        composer ? "size-3.5" : "size-2",
        failed ? RED : AMBER,
      )}
    />
  );
}

export function PRCIMixedMark() {
  return (
    <span aria-hidden="true" data-testid={MIXED_ID} className="inline-flex shrink-0">
      <CIProgressRing failed composer />
    </span>
  );
}

const symbols = {
  failed: { id: "pr-ci-bubble-failed", Icon: IconX, color: RED },
  conflict: { id: "pr-merge-conflict-warning", Icon: IconAlertTriangleFilled, color: RED },
  approval_required: { id: "pr-ci-bubble-approval-required", Icon: IconLockFilled, color: AMBER },
  attention: { id: "pr-ci-bubble-attention", Icon: IconAlertTriangleFilled, color: AMBER },
};

function statusSymbol(state: PRCIState, conflict: boolean, running: boolean) {
  if (conflict) return symbols.conflict;
  if (state === "failed" && !running) return symbols.failed;
  if (state === "approval_required" || state === "attention") return symbols[state];
  return null;
}

function isRunning(state: PRCIState, conflict: boolean, progress: boolean) {
  if (conflict) return progress;
  return (
    state === "in_progress" || state === "failed_in_progress" || (state !== "none" && progress)
  );
}

function renderTaskCount(count: number | undefined, running: boolean, hasSymbol: boolean) {
  if (!count || count < 2 || count > 9 || (running && hasSymbol)) return null;
  return (
    <span
      className={cn(
        "absolute -right-[7px] w-2.5 text-center text-[9px] font-semibold leading-none tabular-nums",
        running || hasSymbol ? "top-[7px]" : "-top-[3px]",
      )}
    >
      {count}
    </span>
  );
}

export function PRStatusCorner({
  count,
  ciState,
  hasMergeConflicts,
  cornerHasProgress,
  cornerHasFailure,
}: {
  count?: number;
  ciState: PRCIState;
  hasMergeConflicts: boolean;
  cornerHasProgress: boolean;
  cornerHasFailure: boolean;
}) {
  const running = isRunning(ciState, hasMergeConflicts, cornerHasProgress);
  const failed = hasMergeConflicts
    ? cornerHasFailure
    : ["failed", "failed_in_progress"].includes(ciState);
  const symbol = statusSymbol(ciState, hasMergeConflicts, running);
  const digit = renderTaskCount(count, running, Boolean(symbol));
  if (!running && !symbol) return digit;
  const progressId = failed ? MIXED_ID : "pr-ci-bubble-in-progress";
  return (
    <>
      {digit}
      <span
        data-testid={symbol?.id ?? progressId}
        data-combined={running && symbol ? "true" : undefined}
        data-legacy-testid={
          symbol === symbols.approval_required ? "pr-workflow-approval-warning" : undefined
        }
        className={cn(
          "absolute inline-flex items-center justify-center rounded-full bg-background",
          running ? "-right-[7px] -top-1 size-2.5" : "-right-1 -top-[3px] size-2",
          symbol?.color,
        )}
      >
        {running && <CIProgressRing failed={failed} />}
        {symbol && (
          <span
            data-testid="pr-ci-badge-symbol"
            className={cn(
              "inline-flex items-center justify-center",
              running && "absolute top-[11px] size-2 rounded-full bg-background",
            )}
          >
            <symbol.Icon stroke={4} className="size-1.5" />
          </span>
        )}
      </span>
    </>
  );
}
