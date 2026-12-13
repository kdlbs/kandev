"use client";

import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import {
  IconCircleCheckFilled,
  IconCircleXFilled,
  IconChecklist,
  IconClock,
  IconLoader2,
  IconPointFilled,
  IconAlertTriangleFilled,
  IconShield,
} from "@tabler/icons-react";
import { Drawer, DrawerTrigger } from "@kandev/ui/drawer";
import { Popover, PopoverAnchor } from "@kandev/ui/popover";
import { useTaskPR } from "@/hooks/domains/github/use-task-pr";
import { useHoverPopover } from "@/hooks/domains/github/use-hover-popover";
import { usePRFeedbackBackgroundSync } from "@/hooks/domains/github/use-pr-ci-popover";
import { PRCIDesktopPopoverContent, PRCIPopover } from "@/components/github/pr-ci-popover";
import { useTaskCIAutomationOptions } from "@/hooks/domains/github/use-task-ci-options";
import { MultiPRCIPopover } from "@/components/github/multi-pr-ci-popover";
import { useTaskWorkspaceId } from "@/components/task/task-workspace-context";
import {
  hasPRChecksInProgressForDisplay,
  hasPRChecksPassedForDisplay,
  isPRDraft,
  isPRAwaitingReview,
  isPRReadyToMerge,
  isPRQueued,
  isPRWaitingOnBranchProtection,
  pickDefaultPR,
  hasAnyPRMergeConflict,
  hasPRMergeConflict,
  getPRStatusColor,
} from "@/components/github/pr-task-icon";
import { useTouchDrawer } from "@/hooks/use-compact-task-chrome";
import { PRCIMixedMark, PRStatusGlyph } from "@/components/github/pr-status-glyph";
import { PRComposerEntryChip, useTaskPREntryStatus } from "@/components/github/pr-entry-status";
import {
  aggregatePRCIState,
  getDisplayChecksState,
  getTaskPRCornerProgress,
} from "@/components/github/pr-ci-state";
import {
  ChangeRequestStatusChip,
  ChangeRequestStatusChipHoverArea,
  ChangeRequestStatusDrawerContent,
  useChangeRequestStatusChipTriggerGuard,
} from "@/components/integrations/change-request-status-chrome";
import {
  AutomationFlagBadges,
  automationAriaSuffix,
  automationForPR,
  automationForPRs,
} from "@/components/github/pr-status-automation-badges";
import type { AutomationFlags } from "@/components/github/pr-status-automation-badges";
import type { TaskPR } from "@/lib/types/github";
import type { TFunction } from "i18next";
import { getTaskPRWorkflowAttention } from "./pr-workflow-attention";

const HOVER_OPEN_DELAY_MS = 150;
const HOVER_CLOSE_DELAY_MS = 150;

// Terminal states (merged / closed) never reach here — PRStatusChip returns
// null for them before rendering — so the chip status union omits them.
type ChipStatus =
  | "passed"
  | "failed"
  | "conflict"
  | "blocked"
  | "behind"
  | "draft"
  | "waiting"
  | "queued"
  | "in_progress"
  | "attention"
  | "neutral";
type TriggerRef = { current: HTMLButtonElement | null };
type SingleChipProps = {
  pr: TaskPR;
  automation: AutomationFlags;
  refreshTaskPR: () => void | Promise<void>;
  triggerRef?: TriggerRef;
};
type MultiChipProps = {
  prs: TaskPR[];
  statusPrs?: TaskPR[];
  automation: AutomationFlags;
  refreshTaskPR: () => void | Promise<void>;
  onRemovePR?: (pr: TaskPR) => Promise<void>;
  triggerRef?: TriggerRef;
};

function isPRFailureForChip(pr: TaskPR): boolean {
  return pr.review_state === "changes_requested" || getDisplayChecksState(pr) === "failure";
}

function chipDraftStatus(pr: TaskPR): ChipStatus | null {
  if (!isPRDraft(pr)) return null;
  return isPRFailureForChip(pr) ? "failed" : "draft";
}

function chipConflictOrFailureStatus(pr: TaskPR): ChipStatus | null {
  if (hasPRMergeConflict(pr)) return "conflict";
  return isPRFailureForChip(pr) ? "failed" : null;
}

function chipStatus(pr: TaskPR): ChipStatus {
  // Terminal PRs are filtered before this helper. For active PRs, queue
  // membership is the authoritative non-terminal state, so stale failure,
  // draft, or mergeability fields cannot override the queue indicator.
  if (isPRQueued(pr)) return "queued";
  const draft = chipDraftStatus(pr);
  if (draft) return draft;
  // A conflict owns the corner ahead of failure so a dirty PR with failed and
  // running checks keeps the triangle and its combined progress. The
  // independent flag counts even when mergeability still says clean.
  const blocking = chipConflictOrFailureStatus(pr);
  if (blocking) return blocking;
  if (pr.mergeable_state === "behind") return "behind";
  if (getTaskPRWorkflowAttention(pr)) return "attention";
  // Pending checks / pending review must beat checks_state === "success" so a
  // PR with all checks green but reviewers still outstanding renders as
  // in-progress, not passed. Without this order, the chip flips to green the
  // moment CI finishes and ignores the human gate. isPRAwaitingReview also
  // covers approved PRs where branch protection requires more reviewers.
  if (hasPRChecksInProgressForDisplay(pr) || pr.review_state === "pending") {
    return "in_progress";
  }
  // Mirror getPRStatusColor priority: ready-to-merge beats awaiting-review so
  // the chip and icon never disagree on a (theoretical) clean+approved+pending PR.
  if (isPRAwaitingReview(pr) && !isPRReadyToMerge(pr)) return "in_progress";
  if (isPRWaitingOnBranchProtection(pr)) return "waiting";
  if (pr.mergeable_state === "blocked") return "blocked";
  if (hasPRChecksPassedForDisplay(pr)) return "passed";
  return "neutral";
}

// Higher = more attention-worthy. Drives the aggregate glyph when a task has
// multiple open PRs — one failing/conflicting PR colours the whole chip.
const CHIP_STATUS_RANK: Record<ChipStatus, number> = {
  failed: 6,
  conflict: 5,
  blocked: 4,
  behind: 3,
  queued: 2.5,
  attention: 2.25,
  draft: 0.5,
  in_progress: 2,
  waiting: 1.5,
  passed: 1,
  neutral: 0,
};

export function aggregateChipStatus(prs: TaskPR[]): ChipStatus {
  let worst: ChipStatus = "neutral";
  for (const pr of prs) {
    const status = chipStatus(pr);
    if (CHIP_STATUS_RANK[status] > CHIP_STATUS_RANK[worst]) worst = status;
  }
  return worst;
}

/**
 * Radix HoverCard treats the trigger as outside the content's bounding box, so
 * a click on the chip would auto-close the popover. This guard filters out
 * trigger clicks so clicking the chip is a no-op while the popover stays open
 * via hover. Returns the trigger ref plus a memoised handler that reads the ref
 * lazily (inside the callback, never during render).
 */
// Hover-bridge lifecycle for the chip's desktop popover. Delegates to the
// shared hook so the chip and the top-bar PR button keep identical
// trigger->content bridge behavior (the popover must survive the cursor
// crossing the sideOffset gap). The chip's mobile surface is a Drawer, so no
// mobile guard is needed here.
function useChipPopoverInteractions() {
  return useHoverPopover({
    openDelayMs: HOVER_OPEN_DELAY_MS,
    closeDelayMs: HOVER_CLOSE_DELAY_MS,
  });
}

/**
 * Compact CI indicator for the chat status bar — a "CI" prefix icon plus a
 * status glyph that mirrors the popover's bucket colors:
 *   passed  → green check
 *   failed  → red X
 *   in progress → yellow spinner
 *   neutral → muted dot
 *
 * Desktop: hovering opens the full PRCIPopover anchored to the top edge so the
 * card expands upward (the chip sits just above the chat input).
 *
 * Mobile: tapping opens the same popover content inside a bottom-sheet Drawer
 * — hover is unreachable on touch devices.
 *
 * Returns null when the task has no PR yet, or once the PR reaches a terminal
 * state (merged / closed) — the chat-input banner already conveys that, so the
 * CI chip would be redundant.
 */
export function PRStatusChip({ taskId }: { taskId: string | null }) {
  const workspaceId = useTaskWorkspaceId(taskId);
  const { prs, refresh, unlink, loaded } = useTaskPR(taskId);
  const entryStatus = useTaskPREntryStatus(taskId, prs, loaded);
  const { options: automationOptions } = useTaskCIAutomationOptions(taskId);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const [restoreFocusAfterCollapse, setRestoreFocusAfterCollapse] = useState(false);
  // Defensive Array.isArray: a partial hydration can briefly seed the store
  // with a non-array value (same guard as PRTaskIcon).
  // Only open PRs are worth a CI chip — terminal PRs (merged/closed) are
  // already conveyed by the chat-input banner. With multiple PRs the chip
  // stays visible as long as at least one is still open.
  const allPRs = Array.isArray(prs) ? prs : [];
  const openPRs = allPRs.filter((p) => p.state !== "merged" && p.state !== "closed");
  useEffect(() => {
    if (!restoreFocusAfterCollapse || allPRs.length !== 1) return;
    const frame = requestAnimationFrame(() => {
      triggerRef.current?.focus();
      setRestoreFocusAfterCollapse(false);
    });
    return () => cancelAnimationFrame(frame);
  }, [allPRs.length, restoreFocusAfterCollapse]);
  // Subscribe at the chip level so the cache warms even when the top-bar PR
  // button isn't mounted (e.g. small viewport that hides it). Warm the PR the
  // popover will actually open first (worst-status via pickDefaultPR — for a
  // single PR that's just the PR itself); the remaining PRs in a multi-PR
  // task warm when the popover opens.
  usePRFeedbackBackgroundSync(workspaceId, pickDefaultPR(openPRs));
  if (allPRs.length === 0) {
    return entryStatus?.showComposerChip ? <PRComposerEntryChip status={entryStatus} /> : null;
  }
  if (allPRs.length === 1 && openPRs.length === 0) return null;
  const removePR = async (pr: TaskPR) => {
    const collapsesToSinglePR = allPRs.length === 2;
    if (collapsesToSinglePR) setRestoreFocusAfterCollapse(true);
    try {
      await unlink(pr.id);
    } catch (error) {
      if (collapsesToSinglePR) setRestoreFocusAfterCollapse(false);
      throw error;
    }
  };
  if (allPRs.length === 1)
    return (
      <PRStatusChipInner
        pr={openPRs[0]}
        automation={automationForPR(automationOptions, openPRs[0])}
        refreshTaskPR={refresh}
        triggerRef={triggerRef}
      />
    );
  return (
    <PRStatusChipMultiInner
      prs={allPRs}
      statusPrs={openPRs}
      automation={automationForPRs(automationOptions, openPRs)}
      refreshTaskPR={refresh}
      onRemovePR={removePR}
      triggerRef={triggerRef}
    />
  );
}

type ChipButtonAttrs = {
  "data-testid": "pr-status-chip";
  "data-pr-number": number;
  "data-pr-state": string;
  "data-status": ChipStatus;
  "data-pr-ready-to-merge": "true" | "false";
  "aria-label": string;
};

function appendMixedCIStatus(label: string, prs: TaskPR[], t: TFunction): string {
  const ciState = aggregatePRCIState(prs).state;
  const progress = getTaskPRCornerProgress(prs);
  const labels: string[] = [];
  if (hasAnyPRMergeConflict(prs)) labels.push(t("github:conflicts"));
  if (ciState === "failed_in_progress") {
    labels.push(t("github:checksFailedWhileRunning"));
  } else if (progress) {
    if (ciState === "approval_required") labels.push(t("github:workflowAwaitingApproval"));
    if (ciState === "attention") labels.push(t("github:workflowNeedsAttention"));
    labels.push(t("github:checksRunning"));
  }
  return labels.length > 0 ? `${label}, ${labels.join(", ")}` : label;
}

function chipButtonAttrs(
  pr: TaskPR,
  status: ChipStatus,
  automation: AutomationFlags,
  t: TFunction,
): ChipButtonAttrs {
  return {
    "data-testid": "pr-status-chip",
    "data-pr-number": pr.pr_number,
    "data-pr-state": pr.state,
    "data-status": status,
    "data-pr-ready-to-merge": isPRReadyToMerge(pr) ? "true" : "false",
    "aria-label": appendMixedCIStatus(
      t("github:pullRequestCiStatusAria", {
        number: pr.pr_number,
        automation: automationAriaSuffix(automation, t),
      }),
      [pr],
      t,
    ),
  };
}

function PRStatusChipInner(props: SingleChipProps) {
  const usesMobileDrawer = useTouchDrawer();
  if (usesMobileDrawer) return <PRStatusChipDrawer {...props} />;
  return <PRStatusChipHoverCard {...props} />;
}

function PRStatusChipHoverCard({ pr, automation, refreshTaskPR, triggerRef }: SingleChipProps) {
  const { t } = useTranslation();
  const status = chipStatus(pr);
  const { ref, onPointerDownOutside } = useChangeRequestStatusChipTriggerGuard(triggerRef);
  const { open, onOpenChange, onTriggerEnter, onTriggerLeave, onContentEnter, onContentLeave } =
    useChipPopoverInteractions();
  return (
    <Popover open={open} onOpenChange={onOpenChange}>
      <ChangeRequestStatusChipHoverArea handlers={{ onTriggerEnter, onTriggerLeave }}>
        <PopoverAnchor asChild>
          <ChangeRequestStatusChip ref={ref} {...chipButtonAttrs(pr, status, automation, t)}>
            <IconChecklist className="h-3.5 w-3.5 text-muted-foreground" aria-hidden="true" />
            <ChipStatusGlyph status={status} prs={[pr]} />
            <AutomationFlagBadges automation={automation} />
          </ChangeRequestStatusChip>
        </PopoverAnchor>
      </ChangeRequestStatusChipHoverArea>
      <PRCIDesktopPopoverContent
        open={open}
        side="top"
        align="start"
        sideOffset={8}
        className="w-80 p-2.5"
        onMouseEnter={onContentEnter}
        onMouseMove={onContentEnter}
        onMouseLeave={onContentLeave}
        onFocus={onContentEnter}
        onBlur={onContentLeave}
        onPointerDownOutside={onPointerDownOutside}
        onOpenAutoFocus={(e) => e.preventDefault()}
      >
        <PRCIPopover pr={pr} enabled={open} refreshTaskPR={refreshTaskPR} />
      </PRCIDesktopPopoverContent>
    </Popover>
  );
}

function PRStatusChipMultiInner(props: MultiChipProps) {
  const usesMobileDrawer = useTouchDrawer();
  if (usesMobileDrawer) return <PRStatusChipMultiDrawer {...props} />;
  return <PRStatusChipMultiHoverCard {...props} />;
}

type MultiChipButtonAttrs = {
  "data-testid": "pr-status-chip";
  "data-pr-count": number;
  "data-status": ChipStatus;
  "aria-label": string;
};

function multiChipButtonAttrs(
  prs: TaskPR[],
  status: ChipStatus,
  automation: AutomationFlags,
  t: TFunction,
): MultiChipButtonAttrs {
  return {
    "data-testid": "pr-status-chip",
    "data-pr-count": prs.length,
    "data-status": status,
    "aria-label": appendMixedCIStatus(
      t("github:pullRequestCountCiStatusAria", {
        count: prs.length,
        automation: automationAriaSuffix(automation, t),
      }),
      prs,
      t,
    ),
  };
}

function MultiChipGlyph({
  prs,
  status,
  automation,
}: {
  prs: TaskPR[];
  status: ChipStatus;
  automation: AutomationFlags;
}) {
  return (
    <>
      <IconChecklist className="h-3.5 w-3.5 text-muted-foreground" aria-hidden="true" />
      <ChipStatusGlyph status={status} prs={prs} />
      <span className="text-[9px] font-semibold leading-none tabular-nums">{prs.length}</span>
      <AutomationFlagBadges automation={automation} />
    </>
  );
}

function PRStatusChipMultiHoverCard({
  prs,
  statusPrs,
  automation,
  refreshTaskPR,
  onRemovePR,
  triggerRef,
}: MultiChipProps) {
  const { t } = useTranslation();
  const status = aggregateChipStatus(statusPrs ?? prs);
  const { ref, onPointerDownOutside } = useChangeRequestStatusChipTriggerGuard(triggerRef);
  const { open, onOpenChange, onTriggerEnter, onTriggerLeave, onContentEnter, onContentLeave } =
    useChipPopoverInteractions();
  return (
    <Popover open={open} onOpenChange={onOpenChange}>
      <ChangeRequestStatusChipHoverArea handlers={{ onTriggerEnter, onTriggerLeave }}>
        <PopoverAnchor asChild>
          <ChangeRequestStatusChip ref={ref} {...multiChipButtonAttrs(prs, status, automation, t)}>
            <MultiChipGlyph prs={prs} status={status} automation={automation} />
          </ChangeRequestStatusChip>
        </PopoverAnchor>
      </ChangeRequestStatusChipHoverArea>
      <PRCIDesktopPopoverContent
        open={open}
        side="top"
        align="start"
        sideOffset={8}
        className="w-96 p-2.5"
        onMouseEnter={onContentEnter}
        onMouseMove={onContentEnter}
        onMouseLeave={onContentLeave}
        onFocus={onContentEnter}
        onBlur={onContentLeave}
        onPointerDownOutside={onPointerDownOutside}
        onOpenAutoFocus={(e) => e.preventDefault()}
      >
        <MultiPRCIPopover
          prs={prs}
          enabled={open}
          refreshTaskPR={refreshTaskPR}
          onRemovePR={onRemovePR}
        />
      </PRCIDesktopPopoverContent>
    </Popover>
  );
}

function PRStatusChipMultiDrawer({
  prs,
  statusPrs,
  automation,
  refreshTaskPR,
  onRemovePR,
  triggerRef,
}: MultiChipProps) {
  const { t } = useTranslation();
  const status = aggregateChipStatus(statusPrs ?? prs);
  const [open, setOpen] = useState(false);
  return (
    <Drawer open={open} onOpenChange={setOpen}>
      <DrawerTrigger asChild>
        <ChangeRequestStatusChip
          ref={triggerRef}
          aria-haspopup="dialog"
          aria-expanded={open}
          {...multiChipButtonAttrs(prs, status, automation, t)}
        >
          <MultiChipGlyph prs={prs} status={status} automation={automation} />
        </ChangeRequestStatusChip>
      </DrawerTrigger>
      <ChangeRequestStatusDrawerContent
        fixedContent
        testId="pr-status-chip-drawer"
        closeTestId="pr-status-chip-drawer-close"
        title={t("github:pullRequestCount", { count: prs.length })}
        description={t("github:pullRequestCiStatusReviewsAnd")}
        closeLabel={t("github:closePrStatus")}
      >
        <MultiPRCIPopover
          prs={prs}
          enabled={open}
          refreshTaskPR={refreshTaskPR}
          onRemovePR={onRemovePR}
        />
      </ChangeRequestStatusDrawerContent>
    </Drawer>
  );
}

function PRStatusChipDrawer({ pr, automation, refreshTaskPR, triggerRef }: SingleChipProps) {
  const { t } = useTranslation();
  const status = chipStatus(pr);
  const [open, setOpen] = useState(false);
  return (
    <Drawer open={open} onOpenChange={setOpen}>
      <DrawerTrigger asChild>
        <ChangeRequestStatusChip
          ref={triggerRef}
          aria-haspopup="dialog"
          aria-expanded={open}
          {...chipButtonAttrs(pr, status, automation, t)}
        >
          <IconChecklist className="h-3.5 w-3.5 text-muted-foreground" aria-hidden="true" />
          <ChipStatusGlyph status={status} prs={[pr]} />
          <AutomationFlagBadges automation={automation} />
        </ChangeRequestStatusChip>
      </DrawerTrigger>
      <ChangeRequestStatusDrawerContent
        fixedContent
        testId="pr-status-chip-drawer"
        closeTestId="pr-status-chip-drawer-close"
        title={`${t("github:pr")}${pr.pr_number}`}
        description={t("github:pullRequestCiStatusReviewsAnd")}
        closeLabel={t("github:closePrStatus")}
      >
        <PRCIPopover pr={pr} enabled={open} refreshTaskPR={refreshTaskPR} />
      </ChangeRequestStatusDrawerContent>
    </Drawer>
  );
}

function CombinedChipGlyph({
  status,
  prs,
  ciState,
  cornerHasProgress,
}: {
  status: ChipStatus;
  prs: TaskPR[];
  ciState: ReturnType<typeof aggregatePRCIState>["state"];
  cornerHasProgress: boolean;
}) {
  if (status === "draft") {
    return (
      <PRStatusGlyph
        colorClassName="text-muted-foreground"
        ciState={ciState}
        cornerHasProgress={cornerHasProgress}
        className={cornerHasProgress ? "mr-[11px]" : undefined}
        hasMergeConflicts={hasAnyPRMergeConflict(prs)}
      />
    );
  }
  const hasConflict = hasAnyPRMergeConflict(prs);
  if (!hasConflict) {
    if (!cornerHasProgress || status !== "attention") return null;
    const colorPR = pickDefaultPR(prs);
    return (
      <PRStatusGlyph
        colorClassName={colorPR ? getPRStatusColor(colorPR) : undefined}
        ciState={ciState}
        cornerHasProgress
        className="mr-[11px]"
      />
    );
  }
  if (status === "queued") return null;
  const colorPR = pickDefaultPR(prs);
  return (
    <PRStatusGlyph
      colorClassName={colorPR ? getPRStatusColor(colorPR) : "text-muted-foreground"}
      ciState={ciState}
      cornerHasProgress={cornerHasProgress}
      className={cornerHasProgress ? "mr-[11px]" : undefined}
      hasMergeConflicts
    />
  );
}

function ChipStatusGlyph({ status, prs }: { status: ChipStatus; prs: TaskPR[] }) {
  const ciState = aggregatePRCIState(prs).state;
  const combined = CombinedChipGlyph({
    status,
    prs,
    ciState,
    cornerHasProgress: getTaskPRCornerProgress(prs),
  });
  if (combined) return combined;
  switch (status) {
    case "passed":
      return <IconCircleCheckFilled className="h-3.5 w-3.5 text-green-500" aria-hidden="true" />;
    case "failed":
      if (ciState === "failed_in_progress") return <PRCIMixedMark composer />;
      return <IconCircleXFilled className="h-3.5 w-3.5 text-red-500" aria-hidden="true" />;
    case "conflict":
      return <IconAlertTriangleFilled className="h-3.5 w-3.5 text-red-500" aria-hidden="true" />;
    case "behind":
      return <IconAlertTriangleFilled className="h-3.5 w-3.5 text-yellow-500" aria-hidden="true" />;
    case "queued":
      return (
        <IconClock
          data-testid="pr-status-glyph-queued"
          className="h-3.5 w-3.5 text-[#966600]"
          aria-hidden="true"
        />
      );
    case "blocked":
      return (
        <IconShield
          data-testid="pr-status-glyph-blocked"
          className="h-3.5 w-3.5 text-yellow-500"
          aria-hidden="true"
        />
      );
    case "waiting":
      return <IconClock className="h-3.5 w-3.5 text-muted-foreground" aria-hidden="true" />;
    case "in_progress":
      // CI runs take minutes, so slow the spin to ~3s/rotation — the default
      // animate-spin (1s) feels frantic for a long-running task.
      return (
        <IconLoader2
          className="h-3.5 w-3.5 text-yellow-500 motion-safe:animate-spin [animation-duration:3s]"
          aria-hidden="true"
        />
      );
    case "attention":
      return (
        <IconAlertTriangleFilled
          data-testid="pr-status-glyph-attention"
          className="h-3.5 w-3.5 text-yellow-500"
          aria-hidden="true"
        />
      );
    default:
      return <IconPointFilled className="h-3.5 w-3.5 text-muted-foreground" aria-hidden="true" />;
  }
}
