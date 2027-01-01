"use client";

import { useEffect, useState, type ReactNode } from "react";
import { IconCheck, IconCircleDot, IconMessageCircle, IconPlus } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import { formatCompactDuration } from "@/lib/i18n/formats";
import { useTaskWorkspaceId } from "@/components/task/task-workspace-context";
import { useMRFeedback } from "@/hooks/domains/gitlab/use-mr-feedback";
import { bucketJobCounts, groupJobsByStage, type JobBucket } from "@/lib/gitlab/pipeline-buckets";
import type { GitLabPipelineJob, TaskMR } from "@/lib/types/gitlab";
import { MRAutomationControls } from "./mr-automation-controls";
import { MRMergeButton } from "./mr-merge-button";
import { mrKey, mrLink } from "./mr-link";
import { ChangeRequestCheckRows } from "@/components/integrations/change-request-check-rows";
import { ChangeRequestPopoverHeader } from "@/components/integrations/change-request-popover-header";
import type { IntegrationChangeRequestPipelineState } from "@/components/integrations/integration-change-request-status-types";

/**
 * Gates useMRFeedback's fetch on `enabled` by nulling its identity args
 * rather than fetching and discarding — useMRFeedback (C12) has no
 * built-in enabled/lazy flag of its own.
 */
function useMRFeedbackGated(mr: TaskMR, enabled: boolean) {
  const workspaceId = useTaskWorkspaceId(mr.task_id);
  return useMRFeedback(
    enabled ? workspaceId : null,
    enabled ? mr.project_path : null,
    enabled ? mr.mr_iid : null,
    mr.host,
  );
}

function MRPopoverHeader({
  mr,
  onOpenDetailPanel,
  onUnlink,
}: {
  mr: TaskMR;
  onOpenDetailPanel?: () => void;
  onUnlink: () => void;
}) {
  const { t } = useTranslation();
  const title = `!${mr.mr_iid} ${mr.mr_title}`;
  return (
    <ChangeRequestPopoverHeader
      title={title}
      byline={mr.project_path}
      link={mrLink(mr, t)}
      unlink={{ run: onUnlink, pending: false, testId: `mr-popover-remove-${mrKey(mr)}` }}
      externalLabel={t("gitlab:mrPopoverOpenInGitlab", { mriid: mr.mr_iid })}
      onOpenDetails={onOpenDetailPanel}
      openDetailsLabel={t("integrations:openDetails", { title })}
      testIds={{
        title: "mr-popover-title",
        link: "mr-popover-open-in-gitlab",
        menu: "mr-popover-menu",
      }}
    />
  );
}

function MRPopoverLinkAnother({ canLink, onLink }: { canLink: boolean; onLink: () => void }) {
  const { t } = useTranslation();
  if (!canLink) return null;
  return (
    <button
      type="button"
      data-testid="mr-popover-link-another"
      className="flex cursor-pointer items-center gap-1.5 rounded px-1 py-1 text-xs text-muted-foreground hover:bg-muted hover:text-foreground"
      onClick={(e) => {
        e.stopPropagation();
        onLink();
      }}
    >
      <IconPlus className="h-3.5 w-3.5" />
      {t("gitlab:linkAnotherMergeRequest")}
    </button>
  );
}

const STAGE_STATE: Record<JobBucket, IntegrationChangeRequestPipelineState> = {
  failed: "failure",
  in_progress: "pending",
  passed: "success",
};

/**
 * Job counts and stage rows for the check section. Before the live jobs load,
 * the cached aggregate assigns every unpassed job to the pipeline's outcome.
 */
function pipelineChecks(mr: TaskMR, jobs: GitLabPipelineJob[]) {
  if (jobs.length === 0) {
    const passed = mr.pipeline_jobs_pass;
    const rest = Math.max(0, mr.pipeline_jobs_total - passed);
    const failed = mr.pipeline_state === "failure" ? rest : 0;
    return { counts: { passed, failed, pending: rest - failed }, rows: [] };
  }
  const { passed, inProgress, failed } = bucketJobCounts(jobs);
  const rows = groupJobsByStage(jobs).map((group) => ({
    id: group.stage,
    label: group.stage,
    state: STAGE_STATE[group.bucket],
    detail: `${group.passed}/${group.total}`,
    url: group.webUrl || undefined,
  }));
  return { counts: { passed, failed, pending: inProgress }, rows };
}

function MRPipelineEmptyState() {
  const { t } = useTranslation();
  return (
    <div data-testid="mr-pipeline-empty" className="px-1 py-2 text-xs text-muted-foreground">
      {t("gitlab:mrPopoverNoPipeline")}
    </div>
  );
}

/**
 * Approval row: reads TaskMR's own persisted aggregate fields directly
 * (approval_count / required_approvals / unapproved_reviewers), all
 * populated for free by GetMRStatus on every poll (Step 3) — no live
 * fetch needed, unlike the pipeline jobs section below. Mirrors GitHub's
 * PRReviewRow, adapted to Q2's decision (approvals + unapproved count
 * suffix rather than a three-way review-state label).
 */
function MRApprovalRow({ mr }: { mr: TaskMR }) {
  const { t } = useTranslation();
  const required = mr.required_approvals;
  const approved = mr.approval_count;
  // required === 0 still counts as approved once someone has approved —
  // matches the backend's summarizeApprovals, which returns "approved" for
  // required==0 && have>0. Requiring `required > 0` here contradicted that
  // and mislabeled optional-review projects as "Awaiting review".
  const isApproved = required > 0 ? approved >= required : approved > 0;
  const icon = isApproved ? (
    <IconCheck className="h-3.5 w-3.5 text-emerald-500" />
  ) : (
    <IconCircleDot className="h-3.5 w-3.5 text-muted-foreground" />
  );
  const label = isApproved ? t("gitlab:mrPopoverApproved") : t("gitlab:mrPopoverAwaitingReview");
  let countText = required > 0 ? `${approved} / ${required}` : `${approved}`;
  if (mr.unapproved_reviewers > 0) {
    countText += ` · ${t("gitlab:mrPopoverAwaitingCount", { count: mr.unapproved_reviewers })}`;
  }
  return (
    <div
      data-testid="mr-approval-row"
      className="flex items-center justify-between gap-2 px-1 py-1 text-xs"
    >
      <div className="flex min-w-0 items-center gap-1.5">
        {icon}
        <span className="truncate">{label}</span>
      </div>
      <span className="shrink-0 tabular-nums text-muted-foreground">{countText}</span>
    </div>
  );
}

/**
 * Discussions row: uses the live discussion fetch (unlike TaskMR's own
 * unresolved_discussions field, which is only populated for
 * automation-subscribed MRs — see Step 4's design note). Every linked MR
 * gets this summary regardless of automation state, so it must come from
 * the popover's own fetch.
 */
function MRDiscussionsRow({ unresolvedCount }: { unresolvedCount: number }) {
  const { t } = useTranslation();
  if (unresolvedCount <= 0) return null;
  return (
    <div data-testid="mr-discussions-row" className="flex items-center gap-1.5 px-1 py-1 text-xs">
      <IconMessageCircle className="h-3.5 w-3.5 text-muted-foreground" />
      <span>{t("gitlab:mrPopoverUnresolvedComments", { count: unresolvedCount })}</span>
    </div>
  );
}

function elapsedShort(seconds: number): string {
  if (seconds < 60) return formatCompactDuration(seconds, "second");
  const minutes = Math.floor(seconds / 60);
  if (minutes < 60) return formatCompactDuration(minutes, "minute");
  return formatCompactDuration(Math.floor(minutes / 60), "hour");
}

function MRPopoverFooter({ lastUpdatedAt }: { lastUpdatedAt: number | null }) {
  const { t } = useTranslation();
  const [now, setNow] = useState<number | null>(null);
  useEffect(() => {
    if (lastUpdatedAt == null) return;
    const id = setInterval(() => setNow(Date.now()), 10_000);
    return () => clearInterval(id);
  }, [lastUpdatedAt]);
  if (lastUpdatedAt == null) return null;
  const elapsed = Math.max(0, Math.floor(((now ?? lastUpdatedAt) - lastUpdatedAt) / 1000));
  const label =
    elapsed === 0
      ? t("gitlab:mrPopoverUpdatedJustNow")
      : t("gitlab:mrPopoverUpdatedAgo", { elapsed: elapsedShort(elapsed) });
  return (
    <div
      data-testid="mr-popover-footer"
      className="flex items-center justify-end border-t border-border/50 pt-1.5"
    >
      <span
        data-testid="mr-popover-updated-at"
        className="tabular-nums text-[10px] text-muted-foreground"
      >
        {label}
      </span>
    </div>
  );
}

export function MRCIPopover({
  mr,
  taskId,
  enabled,
  canLink,
  onOpenDetailPanel,
  onLink,
  onUnlink,
}: {
  mr: TaskMR;
  taskId: string;
  enabled: boolean;
  canLink: boolean;
  onOpenDetailPanel?: () => void;
  onLink: () => void;
  onUnlink: () => void;
}): ReactNode {
  const { t } = useTranslation();
  const { feedback, loading, revision } = useMRFeedbackGated(mr, enabled);
  const [lastUpdatedAt, setLastUpdatedAt] = useState<number | null>(null);
  useEffect(() => {
    if (feedback && !loading) setLastUpdatedAt(Date.now());
    // Only the feedback identity/revision should re-stamp "updated at" —
    // a re-render from an unrelated prop change must not reset the clock.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [revision, loading]);

  const { counts, rows } = pipelineChecks(mr, feedback?.pipelines?.[0]?.jobs ?? []);
  const total = counts.passed + counts.pending + counts.failed;
  const unresolvedDiscussions =
    feedback?.discussions?.filter((d) => d.resolvable && !d.resolved).length ?? 0;

  return (
    <div
      data-testid="mr-topbar-popover-inner"
      className="flex flex-col gap-2"
      onClick={(e) => e.stopPropagation()}
    >
      <MRPopoverHeader mr={mr} onOpenDetailPanel={onOpenDetailPanel} onUnlink={onUnlink} />
      <div className="flex flex-col divide-y divide-border/50">
        {total > 0 ? (
          <ChangeRequestCheckRows
            listPassed
            counts={counts}
            rows={rows}
            emptyLabel={t("gitlab:mrPopoverNoPipeline")}
          />
        ) : (
          <MRPipelineEmptyState />
        )}
        <MRApprovalRow mr={mr} />
        <MRDiscussionsRow unresolvedCount={unresolvedDiscussions} />
      </div>
      <MRAutomationControls taskId={taskId} mr={mr} />
      <MRMergeButton mr={mr} />
      <MRPopoverLinkAnother canLink={canLink} onLink={onLink} />
      <MRPopoverFooter lastUpdatedAt={lastUpdatedAt} />
    </div>
  );
}
