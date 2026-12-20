"use client";

import { useEffect, useId, useRef, useState, type KeyboardEvent } from "react";
import { cn } from "@/lib/utils";
import { PRCIPopover } from "@/components/github/pr-ci-popover";
import {
  getPRStatusAccessibleLabels,
  getPRMultiStatusColor,
  hasPRMergeConflict,
  pickDefaultPR,
} from "@/components/github/pr-task-icon";
import {
  conflictHasFailure,
  getPRCIState,
  getTaskPRCornerProgress,
} from "@/components/github/pr-ci-state";
import { PRStatusGlyph } from "@/components/github/pr-status-glyph";
import { prIdentitySlug } from "@/components/github/pr-utils";
import { usePRFeedbackBackgroundSync } from "@/hooks/domains/github/use-pr-ci-popover";
import { taskPRUnlinkErrorDescription } from "@/hooks/domains/github/task-pr-mutations";
import { useTaskWorkspaceId } from "@/components/task/task-workspace-context";
import { useToast } from "@/components/toast-provider";
import type { TaskPR } from "@/lib/types/github";
import { useTranslation } from "react-i18next";

/**
 * Renders nothing — just keeps one PR's feedback cache warm while the popover
 * is mounted, so switching tabs shows fresh data immediately. One instance per
 * PR (keyed by id) so the hook count stays stable as the list changes.
 */
function PRFeedbackWarmer({ pr }: { pr: TaskPR }) {
  const workspaceId = useTaskWorkspaceId(pr.task_id);
  usePRFeedbackBackgroundSync(workspaceId, pr);
  return null;
}

/**
 * DOM id for a PR tab's roving-tabindex button.
 *
 * @param uid - The popover instance's `useId()` value, so ids stay unique
 *   across multiple popovers mounted at once.
 * @param pr - The PR the tab renders; identity-scoped so two PRs never
 *   collide within one popover.
 */
function prTabDomId(uid: string, pr: TaskPR): string {
  return `${uid}-pr-tab-${prIdentitySlug(pr)}`;
}

function PRTab({
  pr,
  uid,
  panelId,
  active,
  onSelect,
}: {
  pr: TaskPR;
  uid: string;
  panelId: string;
  active: boolean;
  onSelect: (pr: TaskPR) => void;
}) {
  const { t } = useTranslation();
  const identity = `${pr.owner ? `${pr.owner}/` : ""}${pr.repo} #${pr.pr_number}`;
  const accessibleName = [
    identity,
    ...getPRStatusAccessibleLabels(pr, t),
    ...(hasPRMergeConflict(pr) ? [t("github:conflicts")] : []),
  ].join(", ");
  const singlePR = [pr];
  return (
    <button
      type="button"
      role="tab"
      id={prTabDomId(uid, pr)}
      // Roving tabindex (WAI-ARIA tabs pattern): only the active tab is in the
      // page tab order; ArrowLeft/ArrowRight move between tabs.
      tabIndex={active ? 0 : -1}
      aria-label={accessibleName}
      aria-selected={active}
      aria-controls={panelId}
      title={identity}
      data-testid={`pr-popover-tab-${prIdentitySlug(pr)}`}
      data-active={active ? "true" : "false"}
      onClick={() => onSelect(pr)}
      className={cn(
        "flex min-w-0 max-w-full cursor-pointer items-center gap-1 rounded-md border border-transparent px-2 py-1 text-xs whitespace-nowrap transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset [@media(pointer:coarse)]:min-h-12 [@media(max-width:767px)]:min-h-12 max-md:flex-1 max-md:basis-32",
        active
          ? "border-primary/50 bg-card text-foreground"
          : "text-muted-foreground hover:border-border/70 hover:bg-muted",
      )}
    >
      <PRStatusGlyph
        size="task"
        colorClassName={getPRMultiStatusColor(pr)}
        hasMergeConflicts={hasPRMergeConflict(pr)}
        ciState={getPRCIState(pr)}
        cornerHasProgress={getTaskPRCornerProgress(singlePR)}
        cornerHasFailure={conflictHasFailure(singlePR)}
      />
      <span className="flex min-w-0 gap-1 font-medium">
        <span className="min-w-0 max-w-[11rem] truncate max-md:max-w-full">{pr.repo}</span>
        <span className="shrink-0">#{pr.pr_number}</span>
      </span>
    </button>
  );
}

type MultiPRCIPopoverProps = {
  prs: TaskPR[];
  enabled: boolean;
  onOpenDetailPanel?: (pr: TaskPR) => void;
  refreshTaskPR?: () => void | Promise<void>;
  onRemovePR?: (pr: TaskPR) => Promise<void>;
  onCollapseFocus?: (remainingPR: TaskPR) => void;
};

type MultiPRUnlinkOptions = {
  prs: TaskPR[];
  selected: TaskPR | null;
  uid: string;
  setSelectedPR: (id: string) => void;
  onRemovePR?: (pr: TaskPR) => Promise<void>;
  onCollapseFocus?: (remainingPR: TaskPR) => void;
};

function useMultiPRUnlink({
  prs,
  selected,
  uid,
  setSelectedPR,
  onRemovePR,
  onCollapseFocus,
}: MultiPRUnlinkOptions) {
  const [removingId, setRemovingId] = useState<string | null>(null);
  const selectedIdRef = useRef(selected?.id ?? null);
  const { toast } = useToast();
  const { t } = useTranslation();

  useEffect(() => {
    if (!removingId) selectedIdRef.current = selected?.id ?? null;
  }, [removingId, selected?.id]);

  const selectPR = (id: string) => {
    selectedIdRef.current = id;
    setSelectedPR(id);
  };

  const removePR = async (pr: TaskPR) => {
    if (!onRemovePR || removingId) return;
    setRemovingId(pr.id);
    try {
      await onRemovePR(pr);
      const removedIndex = prs.findIndex((candidate) => candidate.id === pr.id);
      const next = prs[removedIndex + 1] ?? prs[removedIndex - 1];
      if (next && prs.length > 2 && selectedIdRef.current === pr.id) {
        selectPR(next.id);
        document.getElementById(prTabDomId(uid, next))?.focus();
      } else if (next && prs.length === 2) {
        onCollapseFocus?.(next);
      }
    } catch (error) {
      toast({
        title: t("github:failedToUnlinkPullRequest"),
        description: taskPRUnlinkErrorDescription(
          error,
          t("github:selectWorkspace"),
          t("github:thePullRequestIsStillLinked"),
        ),
        variant: "error",
      });
    } finally {
      setRemovingId(null);
    }
  };

  return { removingId, removePR, selectPR };
}

/**
 * Multi-PR variant of the CI popover. A segmented header lists every PR linked
 * to the task (one chip per PR, coloured by its status); the body reuses the
 * single-PR PRCIPopover for whichever PR is selected. Defaults to the
 * worst-status open PR so problems surface first.
 */
export function MultiPRCIPopover({
  prs,
  enabled,
  onOpenDetailPanel,
  refreshTaskPR,
  onRemovePR,
  onCollapseFocus,
}: MultiPRCIPopoverProps) {
  const { t } = useTranslation();
  // `overrideId` is only set when the user activates a tab. The displayed PR is
  // derived: honour the override while it still exists, otherwise fall back to
  // the worst-status PR. This keeps the selection valid as the list changes
  // (PR closed, new PR opened, task switch) without a setState-in-effect.
  const [overrideId, setOverrideId] = useState<string | null>(null);
  // useId-scoped DOM ids so two mounted popovers (chip + topbar) can't collide.
  // The panel id is stable across tab switches so every tab's aria-controls
  // always references an element that exists in the DOM.
  const uid = useId();
  const panelId = `${uid}-pr-ci-tabpanel`;
  const selected = prs.find((p) => p.id === overrideId) ?? pickDefaultPR(prs);
  const { removingId, removePR, selectPR } = useMultiPRUnlink({
    prs,
    selected,
    uid,
    setSelectedPR: setOverrideId,
    onRemovePR,
    onCollapseFocus,
  });
  if (!selected) return null;
  const canRemovePR = prs.length > 1 && Boolean(onRemovePR);

  // ArrowLeft/ArrowRight move selection (and focus) within the tablist,
  // wrapping at the ends — selection follows focus, per the ARIA tabs pattern.
  const onTablistKeyDown = (e: KeyboardEvent<HTMLDivElement>) => {
    if (e.key !== "ArrowLeft" && e.key !== "ArrowRight") return;
    e.preventDefault();
    const idx = prs.findIndex((p) => p.id === selected.id);
    const delta = e.key === "ArrowRight" ? 1 : -1;
    const next = prs[(idx + delta + prs.length) % prs.length];
    selectPR(next.id);
    document.getElementById(prTabDomId(uid, next))?.focus();
  };

  return (
    <div data-testid="pr-multi-popover" className="flex min-h-0 flex-1 flex-col gap-2">
      {prs
        .filter((p) => p.state === "open")
        .map((pr) => (
          <PRFeedbackWarmer key={pr.id} pr={pr} />
        ))}
      <div
        role="tablist"
        aria-label={t("github:pullRequests")}
        data-testid="pr-multi-popover-tabs"
        className="flex shrink-0 flex-wrap content-start gap-1 overflow-x-hidden overflow-y-auto overscroll-contain border-b border-border/50 pb-2 max-h-24 max-md:h-[min(8rem,20dvh)] max-md:max-h-none"
        onKeyDown={onTablistKeyDown}
      >
        {prs.map((pr) => (
          <PRTab
            key={pr.id}
            pr={pr}
            uid={uid}
            panelId={panelId}
            active={pr.id === selected.id}
            onSelect={(p) => selectPR(p.id)}
          />
        ))}
      </div>
      <div
        role="tabpanel"
        id={panelId}
        aria-labelledby={prTabDomId(uid, selected)}
        className="flex min-h-0 flex-1 flex-col"
      >
        <PRCIPopover
          pr={selected}
          enabled={enabled}
          onOpenDetailPanel={onOpenDetailPanel ? () => onOpenDetailPanel(selected) : undefined}
          refreshTaskPR={refreshTaskPR}
          onRemovePR={canRemovePR ? () => removePR(selected) : undefined}
          removing={canRemovePR ? removingId !== null : undefined}
          removeTestId={canRemovePR ? `pr-popover-remove-${prIdentitySlug(selected)}` : undefined}
          removeLabel={
            canRemovePR
              ? t("github:removeFromTask", {
                  repo: selected.owner ? `${selected.owner}/${selected.repo}` : selected.repo,
                  prnumber: selected.pr_number,
                })
              : undefined
          }
        />
      </div>
    </div>
  );
}
