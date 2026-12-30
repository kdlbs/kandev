"use client";

import { useEffect, useId, useRef, useState } from "react";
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
import type { ChangeRequestUnlinkAction } from "@/components/integrations/change-request-link-menu";
import {
  ChangeRequestTabs,
  changeRequestTabDomId,
  type ChangeRequestTab,
} from "@/components/integrations/change-request-tabs";
import { prLink } from "./pr-link";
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

function usePRTabs(
  prs: TaskPR[],
  unlinkAction: (pr: TaskPR) => ChangeRequestUnlinkAction | undefined,
): ChangeRequestTab[] {
  const { t } = useTranslation();
  return prs.map((pr) => {
    const identity = `${pr.owner ? `${pr.owner}/` : ""}${pr.repo} #${pr.pr_number}`;
    const singlePR = [pr];
    return {
      key: prIdentitySlug(pr),
      label: `#${pr.pr_number}`,
      accessibleName: [
        identity,
        ...getPRStatusAccessibleLabels(pr, t),
        ...(hasPRMergeConflict(pr) ? [t("github:conflicts")] : []),
      ].join(", "),
      title: identity,
      testId: `pr-popover-tab-${prIdentitySlug(pr)}`,
      link: prLink(pr, t),
      unlink: unlinkAction(pr),
      icon: (
        <PRStatusGlyph
          size="task"
          colorClassName={getPRMultiStatusColor(pr)}
          hasMergeConflicts={hasPRMergeConflict(pr)}
          ciState={getPRCIState(pr)}
          cornerHasProgress={getTaskPRCornerProgress(singlePR)}
          cornerHasFailure={conflictHasFailure(singlePR)}
        />
      ),
    };
  });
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
        document.getElementById(changeRequestTabDomId(uid, prIdentitySlug(next)))?.focus();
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
  const canRemovePR = prs.length > 1 && Boolean(onRemovePR);
  const tabs = usePRTabs(prs, (pr) =>
    canRemovePR
      ? {
          run: () => void removePR(pr),
          pending: removingId !== null,
          testId: `pr-popover-remove-${prIdentitySlug(pr)}`,
        }
      : undefined,
  );
  if (!selected) return null;

  return (
    <div data-testid="pr-multi-popover" className="flex min-h-0 flex-1 flex-col gap-2">
      {prs
        .filter((p) => p.state === "open")
        .map((pr) => (
          <PRFeedbackWarmer key={pr.id} pr={pr} />
        ))}
      <ChangeRequestTabs
        tabs={tabs}
        selectedKey={prIdentitySlug(selected)}
        onSelect={(key) => {
          const next = prs.find((pr) => prIdentitySlug(pr) === key);
          if (next) selectPR(next.id);
        }}
        uid={uid}
        panelId={panelId}
        ariaLabel={t("github:pullRequests")}
        testId="pr-multi-popover-tabs"
      />
      <div
        role="tabpanel"
        id={panelId}
        aria-labelledby={changeRequestTabDomId(uid, prIdentitySlug(selected))}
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
        />
      </div>
    </div>
  );
}
