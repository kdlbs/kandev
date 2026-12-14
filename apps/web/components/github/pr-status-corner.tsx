"use client";

import { IconAlertTriangleFilled, IconLockFilled, IconX } from "@tabler/icons-react";
import type { PRCIState } from "@/lib/types/github";
import { cn } from "@/lib/utils";

const AMBER = "text-[#D97706] dark:text-[#FBBF24]";
const RED = "text-red-500";

const STATIC_BADGE_CLASS =
  "absolute -right-1 -top-[3px] inline-flex size-2 items-center justify-center rounded-full bg-background";
const PROGRESS_BADGE_CLASS =
  "absolute -right-[7px] -top-1 inline-flex size-2.5 items-center justify-center rounded-full bg-background";
const COMBINED_BADGE_BASE =
  "absolute -top-1 inline-flex size-3.5 items-center justify-center rounded-full bg-background";
const STATIC_ICON_SIZE = "size-1.5";
const COMBINED_ICON_SIZE = "size-[7px]";

function combinedBadgeClass(size: "task" | "topbar"): string {
  return cn(COMBINED_BADGE_BASE, size === "topbar" ? "-right-[12px]" : "-right-[13px]");
}

const FAILED_BADGE_TEST_ID = "pr-ci-bubble-failed";
const FAILED_COMBINED_TEST_ID = "pr-ci-bubble-failed-in-progress";
const APPROVAL_BADGE_TEST_ID = "pr-ci-bubble-approval-required";
const ATTENTION_BADGE_TEST_ID = "pr-ci-bubble-attention";
const IN_PROGRESS_BADGE_TEST_ID = "pr-ci-bubble-in-progress";
const CONFLICT_BADGE_TEST_ID = "pr-merge-conflict-warning";
const APPROVAL_LEGACY_TEST_ID = "pr-workflow-approval-warning";

function CIProgressRing({ className }: { className: string }) {
  return (
    <span
      data-testid="pr-ci-progress-ring"
      className={cn(
        "rounded-full border-[1.5px] border-current border-t-transparent",
        "motion-safe:animate-spin",
        AMBER,
        className,
      )}
    />
  );
}

export function PRCIMixedMark({ composer = false }: { composer?: boolean }) {
  return (
    <span
      aria-hidden="true"
      data-testid={FAILED_COMBINED_TEST_ID}
      className={cn(
        "relative inline-flex shrink-0 items-center justify-center",
        composer ? "size-3.5" : COMBINED_ICON_SIZE,
      )}
    >
      <CIProgressRing className={cn("absolute inset-0", composer && "border-[1.5px]")} />
      <IconX
        stroke={composer ? 3.25 : 4}
        className={cn("relative text-red-500", composer ? "size-2.5" : "size-1")}
      />
    </span>
  );
}

type SymbolKind = "failed" | "approval_required" | "attention" | "conflict";

function badgeSymbol(kind: SymbolKind, combined: boolean) {
  const iconSize = combined ? COMBINED_ICON_SIZE : STATIC_ICON_SIZE;
  switch (kind) {
    case "failed":
      return <IconX stroke={combined ? 3 : 4} className={cn(RED, iconSize)} />;
    case "conflict":
      return <IconAlertTriangleFilled className={cn(RED, iconSize)} />;
    case "approval_required":
      return <IconLockFilled className={cn(AMBER, iconSize)} />;
    case "attention":
      return <IconAlertTriangleFilled className={cn(AMBER, iconSize)} />;
  }
}

function staticBadge(kind: SymbolKind, testId: string, legacyTestId?: string) {
  return (
    <span
      data-testid={testId}
      {...(legacyTestId ? { "data-legacy-testid": legacyTestId } : {})}
      className={cn(STATIC_BADGE_CLASS, kind === "failed" || kind === "conflict" ? RED : AMBER)}
    >
      {badgeSymbol(kind, false)}
    </span>
  );
}

function combinedBadge(
  size: "task" | "topbar",
  kind: SymbolKind,
  testId: string,
  legacyTestId?: string,
) {
  return (
    <span
      data-testid={testId}
      data-combined="true"
      {...(legacyTestId ? { "data-legacy-testid": legacyTestId } : {})}
      className={cn(
        combinedBadgeClass(size),
        kind === "failed" || kind === "conflict" ? RED : AMBER,
      )}
    >
      <CIProgressRing className="absolute inset-[1px]" />
      <span data-testid="pr-ci-badge-symbol" className="relative inline-flex">
        {badgeSymbol(kind, true)}
      </span>
    </span>
  );
}

function standaloneProgressBadge() {
  return (
    <span data-testid={IN_PROGRESS_BADGE_TEST_ID} className={PROGRESS_BADGE_CLASS}>
      <CIProgressRing className="size-2" />
    </span>
  );
}

function combinedCIBadge(state: PRCIState, size: "task" | "topbar") {
  switch (state) {
    case "failed":
    case "failed_in_progress":
      return combinedBadge(size, "failed", FAILED_COMBINED_TEST_ID);
    case "approval_required":
      return combinedBadge(
        size,
        "approval_required",
        APPROVAL_BADGE_TEST_ID,
        APPROVAL_LEGACY_TEST_ID,
      );
    case "attention":
      return combinedBadge(size, "attention", ATTENTION_BADGE_TEST_ID);
    default:
      return standaloneProgressBadge();
  }
}

/** One upper-right corner: progress, a symbol, or both layers. */
export function PRStatusCorner({
  ciState,
  hasMergeConflicts,
  cornerHasProgress,
  size,
}: {
  ciState: PRCIState;
  hasMergeConflicts: boolean;
  cornerHasProgress: boolean;
  size: "task" | "topbar";
}) {
  if (hasMergeConflicts) {
    return cornerHasProgress
      ? combinedBadge(size, "conflict", CONFLICT_BADGE_TEST_ID)
      : staticBadge("conflict", CONFLICT_BADGE_TEST_ID);
  }
  if (ciState === "failed_in_progress") return combinedCIBadge(ciState, size);
  if (
    cornerHasProgress &&
    (ciState === "failed" || ciState === "approval_required" || ciState === "attention")
  ) {
    return combinedCIBadge(ciState, size);
  }
  switch (ciState) {
    case "failed":
      return staticBadge("failed", FAILED_BADGE_TEST_ID);
    case "approval_required":
      return staticBadge("approval_required", APPROVAL_BADGE_TEST_ID, APPROVAL_LEGACY_TEST_ID);
    case "attention":
      return staticBadge("attention", ATTENTION_BADGE_TEST_ID);
    case "in_progress":
      return standaloneProgressBadge();
    default:
      return null;
  }
}
