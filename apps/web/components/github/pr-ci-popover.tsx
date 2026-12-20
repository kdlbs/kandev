"use client";

import {
  useCallback,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type ComponentProps,
  type CSSProperties,
} from "react";
import type { TFunction } from "i18next";
import { useTranslation } from "react-i18next";
import { PopoverContent } from "@kandev/ui/popover";
import { cn } from "@/lib/utils";
import { useToast } from "@/components/toast-provider";
import { useTaskSessionId, useTaskWorkspaceId } from "@/components/task/task-workspace-context";
import { formatCompactDuration } from "@/lib/i18n/formats";
import { useCommentsStore } from "@/lib/state/slices/comments";
import type { PRFeedbackComment } from "@/lib/state/slices/comments";
import { useGitHubStatus } from "@/hooks/domains/github/use-github-status";
import { usePRCIPopover } from "@/hooks/domains/github/use-pr-ci-popover";
import {
  bucketCheck,
  bucketCheckCounts,
  groupChecksByWorkflow,
  type CheckBucket,
  type WorkflowGroup,
} from "@/lib/github/check-buckets";
import type { CheckRun, TaskPR } from "@/lib/types/github";
import { PRCIAutomationControls } from "./pr-ci-automation-controls";
import { PRMergeButton } from "./pr-merge-button";
import { PRMergeabilityRow } from "./pr-mergeability-row";
import { PRWorkflowAttentionNotice } from "./pr-workflow-attention-notice";
import {
  getDisplayChecksState,
  getPRCIState,
  hasDisplayChecksObservation,
  isAllSkippedCheckSummary,
} from "./pr-ci-state";
import {
  ChangeRequestCIPopoverFrame,
  ChangeRequestChecksSection,
  ChangeRequestCommentsRow,
  ChangeRequestPopoverFooter,
  ChangeRequestPopoverHeader,
  ChangeRequestReviewRow,
  type ChangeRequestCheckRow,
} from "@/components/integrations/change-request-ci-anatomy";

type CountsView = {
  passed: number;
  inProgress: number;
  failed: number;
};

const CHECK_GROUP_ORDER: CheckBucket[] = ["passed", "in_progress", "failed"];

function normalizedCheckState(kind: CheckBucket): ChangeRequestCheckRow["state"] {
  if (kind === "passed") return "success";
  if (kind === "failed") return "failure";
  return "pending";
}

function normalizedReviewState(pr: TaskPR): "approved" | "changes_requested" | "pending" {
  if (pr.review_state === "approved") return "approved";
  if (pr.review_state === "changes_requested") return "changes_requested";
  return "pending";
}

export const PR_CI_DESKTOP_POPOVER_CLASS =
  "max-h-[min(28rem,calc(100dvh-2rem),var(--radix-popover-content-available-height,100dvh))] max-w-[calc(100vw-1rem)] overflow-hidden motion-reduce:animate-none";

const PR_CI_DESKTOP_FALLBACK_HEIGHT = "min(28rem, calc(100dvh - 2rem))";
const PR_CI_DETAILS_LOADING_MIN_HEIGHT = "9rem";

type OpeningHeight = number | "fallback" | null;

/**
 * Sizes a desktop GitHub disclosure from its content at opening and holds that
 * height for the visible frame. Later details scroll inside the existing body;
 * the next opening measures again. The content is measured at its natural
 * height first, so a sparse card never starts at the fallback cap.
 */
function usePRCIDesktopOpeningHeight(open: boolean) {
  const [node, setNode] = useState<HTMLDivElement | null>(null);
  const [height, setHeight] = useState<OpeningHeight>(null);
  const attachedNodeRef = useRef<HTMLDivElement | null>(null);
  // Radix composes the forwarded ref and reattaches it on floating-ui updates.
  // Ignore those detach/attach pairs so a pinned opening is not measured again.
  const attachNode = useCallback((next: HTMLDivElement | null) => {
    if (!next || attachedNodeRef.current === next) return;
    attachedNodeRef.current = next;
    setNode(next);
  }, []);
  useLayoutEffect(() => {
    if (!open || !node) return;
    // The cold loading reserve belongs only to the desktop opening measurement.
    // The scroll body itself must stay shrinkable inside short drawers and a
    // frame that was already sized from another PR's cached content.
    const loadingBody = node.querySelector<HTMLElement>(
      '[data-testid="pr-popover-scroll-body"][data-feedback="loading"]',
    );
    const previousMinHeight = loadingBody?.style.minHeight ?? "";
    if (loadingBody) loadingBody.style.minHeight = PR_CI_DETAILS_LOADING_MIN_HEIGHT;
    const previous = node.style.height;
    node.style.height = "auto";
    // offsetHeight ignores the opening scale transform, unlike a rect.
    const natural = node.offsetHeight;
    node.style.height = previous;
    if (loadingBody) loadingBody.style.minHeight = previousMinHeight;
    if (natural <= 0) {
      setHeight("fallback");
      return;
    }
    // Apply the pinned height before the state-driven render so the first
    // frame never paints the fallback size.
    node.style.height = `${natural}px`;
    setHeight(natural);
  }, [node, open]);
  const style: CSSProperties | undefined =
    height == null
      ? undefined
      : { height: height === "fallback" ? PR_CI_DESKTOP_FALLBACK_HEIGHT : `${height}px` };
  return { contentRef: attachNode, style };
}

/** Desktop `PopoverContent` shared by the GitHub PR status disclosure entry points. */
export function PRCIDesktopPopoverContent({
  open,
  className,
  style,
  ...props
}: ComponentProps<typeof PopoverContent> & { open: boolean }) {
  const opening = usePRCIDesktopOpeningHeight(open);
  return (
    <PopoverContent
      ref={opening.contentRef}
      className={cn(PR_CI_DESKTOP_POPOVER_CLASS, className)}
      style={{ ...style, ...opening.style }}
      {...props}
    />
  );
}

export function deriveAggregateCounts(pr: TaskPR): CountsView {
  // A display observation without selected detail rows has no job counts.
  // Do not infer a running or failed job from the state or older totals.
  if (hasDisplayChecksObservation(pr)) {
    return { passed: 0, failed: 0, inProgress: 0 };
  }
  // Pre-load coarse split from aggregate fields; lazy PRFeedback fetch replaces it.
  const total = Math.max(0, pr.checks_total);
  const passing = Math.min(Math.max(0, pr.checks_passing), total);
  const remaining = Math.max(0, total - passing);
  if (pr.checks_state === "failure") {
    const failed = remaining > 0 ? remaining : 1;
    const passed = total > 0 ? Math.max(0, total - failed) : 0;
    return { passed, failed, inProgress: 0 };
  }
  if (pr.checks_state === "pending") {
    const inProgress = remaining > 0 ? remaining : 1;
    const passed = total > 0 ? Math.max(0, total - inProgress) : 0;
    return { passed, failed: 0, inProgress };
  }
  if (pr.checks_state === "success") {
    return { passed: total, failed: 0, inProgress: 0 };
  }
  return { passed: passing, failed: 0, inProgress: remaining };
}

export function hasNoChecksAtAll(
  pr: TaskPR,
  feedback: { checks?: CheckRun[] } | null,
  isFetching: boolean,
): boolean {
  if (isFetching) return false;
  const checksState = getDisplayChecksState(pr);
  if (checksState !== "") return false;
  const authoritative = hasDisplayChecksObservation(pr);
  if (!authoritative && pr.checks_total > 0) return false;
  return !feedback || (feedback.checks?.length ?? 0) === 0;
}

function PRCIPopoverHeader({
  pr,
  onOpenDetailPanel,
  onRemovePR,
  removing,
  removeTestId,
  removeLabel,
}: {
  pr: TaskPR;
  onOpenDetailPanel?: () => void;
  onRemovePR?: () => Promise<void>;
  removing?: boolean;
  removeTestId?: string;
  removeLabel?: string;
}) {
  const { t } = useTranslation();
  const title = pr.pr_title || t("github:untitledPr");
  return (
    <ChangeRequestPopoverHeader
      number={pr.pr_number}
      title={title}
      author={pr.author_login}
      url={pr.pr_url}
      onOpenReview={onOpenDetailPanel}
      onUnlink={onRemovePR}
      unlinking={removing}
      unlinkTestId={removeTestId}
      unlinkLabel={removeLabel}
      openDetailsLabel={t("github:openDetails", { title: `#${pr.pr_number} ${title}` })}
      externalLabel={t("github:openPr")}
      externalActionLabel={t("github:openPr")}
      className="h-14 shrink-0 [@media(pointer:coarse)]:h-16 [@media(max-width:767px)]:h-16"
    />
  );
}

function buildWorkflowMessage(group: WorkflowGroup): string {
  const failed = group.jobs.filter((j) => bucketCheck(j) === "failed");
  const lines: string[] = [
    `### Workflow **${group.workflow}** has ${failed.length} failing job${failed.length !== 1 ? "s" : ""}.`,
    "",
  ];
  for (const job of failed) {
    lines.push(`- **${job.name}** - ${job.conclusion || job.status}`);
    if (job.output) lines.push(`  ${job.output}`);
    if (job.html_url) lines.push(`  ${job.html_url}`);
  }
  lines.push("", "Please investigate and fix.");
  return lines.join("\n");
}

function emptyChecksLabel({
  loadedAllSkipped,
  persistedAllSkipped,
  checks,
  displayState,
  hasDisplayObservation,
  hasMixedCI,
  t,
}: {
  loadedAllSkipped: boolean;
  persistedAllSkipped: boolean;
  checks: CheckRun[] | undefined;
  displayState: string;
  hasDisplayObservation: boolean;
  hasMixedCI: boolean;
  t: TFunction;
}): string {
  if (loadedAllSkipped) return t("github:allChecksSkipped");
  if (!checks && hasDisplayObservation) {
    switch (displayState) {
      case "failure":
        return hasMixedCI ? t("github:checksFailedWhileRunning") : t("github:checksFailed");
      case "pending":
        return t("github:checksRunning");
      case "success":
        return t("github:checksPassed");
      case "unstable":
        return t("github:checksNotSuccessful");
    }
  }
  if (persistedAllSkipped) return t("github:allChecksSkipped");
  if (checks?.some((check) => check.conclusion === "cancelled")) {
    return t("github:checksNotSuccessful");
  }
  return t("github:noChecksHaveStarted");
}

type PreciseCheckView = {
  precise: CountsView | null;
  byBucket: Record<CheckBucket, WorkflowGroup[]> | null;
};

function preciseCheckView(feedback: { checks?: CheckRun[] } | null): PreciseCheckView {
  // A loaded empty list is authoritative. The selected workflow may be active
  // before its dependent jobs exist, so aggregate counts would invent checks.
  if (!feedback?.checks) return { precise: null, byBucket: null };
  const counts = bucketCheckCounts(feedback.checks);
  const groups = groupChecksByWorkflow(feedback.checks);
  return {
    precise: { passed: counts.passed, inProgress: counts.inProgress, failed: counts.failed },
    byBucket: {
      passed: groups.filter((g) => g.bucket === "passed"),
      in_progress: groups.filter((g) => g.bucket === "in_progress"),
      failed: groups.filter((g) => g.bucket === "failed"),
    },
  };
}

function checkRows(
  byBucket: Record<CheckBucket, WorkflowGroup[]> | null,
  onAddAsContext: ((message: string) => void) | null,
): ChangeRequestCheckRow[] {
  if (!byBucket) return [];
  return CHECK_GROUP_ORDER.flatMap((kind) =>
    byBucket[kind].map((group) => ({
      id: `${kind}:${group.id}`,
      label: group.workflow,
      state: normalizedCheckState(kind),
      detail:
        kind === "in_progress"
          ? `${group.inProgress} running`
          : `${group.passed}/${group.total} passed`,
      ...(group.htmlUrl ? { url: group.htmlUrl } : {}),
      ...(kind === "failed" && onAddAsContext
        ? { onAddAsContext: () => onAddAsContext(buildWorkflowMessage(group)) }
        : {}),
    })),
  );
}

function skippedCheckView(pr: TaskPR, feedback: { checks?: CheckRun[] } | null) {
  const loadedSkipped = feedback?.checks
    ? feedback.checks.filter(
        (check) => check.status === "completed" && check.conclusion === "skipped",
      ).length
    : 0;
  return {
    skippedCount: feedback?.checks ? loadedSkipped : 0,
    loadedAllSkipped:
      feedback?.checks != null &&
      feedback.checks.length > 0 &&
      loadedSkipped === feedback.checks.length,
    persistedAllSkipped: feedback?.checks == null && isAllSkippedCheckSummary(pr),
  };
}

function PRChecksSection({
  pr,
  feedback,
  isFetching,
  onAddAsContext,
}: {
  pr: TaskPR;
  feedback: { checks?: CheckRun[] } | null;
  isFetching: boolean;
  onAddAsContext: ((message: string) => void) | null;
}) {
  const { t } = useTranslation();
  const aggregateCounts = useMemo(() => deriveAggregateCounts(pr), [pr]);
  const { precise, byBucket } = useMemo(() => preciseCheckView(feedback), [feedback]);
  const counts = precise ?? aggregateCounts;
  const rows = checkRows(byBucket, onAddAsContext);
  const { skippedCount, loadedAllSkipped, persistedAllSkipped } = skippedCheckView(pr, feedback);
  if (isFetching && !feedback) {
    return (
      <div data-testid="pr-checks-loading" aria-hidden="true" className="space-y-3 p-1">
        {["w-3/4", "w-full", "w-2/3"].map((width) => (
          <div key={width} className={`h-4 rounded bg-muted motion-safe:animate-pulse ${width}`} />
        ))}
      </div>
    );
  }
  return (
    <ChangeRequestChecksSection
      counts={{ passed: counts.passed, pending: counts.inProgress, failed: counts.failed }}
      rows={rows}
      loading={isFetching && !byBucket}
      emptyLabel={emptyChecksLabel({
        loadedAllSkipped,
        persistedAllSkipped,
        checks: feedback?.checks,
        displayState: getDisplayChecksState(pr),
        hasDisplayObservation: hasDisplayChecksObservation(pr),
        hasMixedCI: getPRCIState(pr) === "failed_in_progress",
        t,
      })}
      skippedCount={skippedCount}
      skippedLabel={
        skippedCount > 0 ? t("github:checksSkippedCount", { count: skippedCount }) : undefined
      }
      passRateLabel={t("github:passRate")}
      groupLabels={{
        success: t("github:checkBucketPassed"),
        pending: t("github:checkBucketInProgress"),
        failure: t("github:checkBucketFailed"),
      }}
    />
  );
}

function PRReviewRow({ pr }: { pr: TaskPR }) {
  const required = pr.required_reviews ?? null;
  const approved = pr.review_count;
  const requested = pr.pending_review_count;

  return (
    <ChangeRequestReviewRow
      state={normalizedReviewState(pr)}
      approved={approved}
      required={required ?? undefined}
      requested={requested}
    />
  );
}

function PRCommentsRow({ pr }: { pr: TaskPR }) {
  const { t } = useTranslation();
  const count = pr.unresolved_review_threads ?? 0;
  return (
    <ChangeRequestCommentsRow count={count} label={t("github:unresolvedComments", { count })} />
  );
}

function PRPopoverFooter({
  lastUpdatedAt,
  isRefreshing,
}: {
  lastUpdatedAt: number | null;
  isRefreshing: boolean;
}) {
  const { t } = useTranslation();
  return (
    <ChangeRequestPopoverFooter
      updatedAt={lastUpdatedAt ?? undefined}
      isRefreshing={isRefreshing}
      updatingLabel={t("github:updatingStatus")}
      formatElapsed={(seconds) =>
        seconds === 0
          ? t("github:updatedJustNow")
          : t("github:updatedAgo", { elapsed: formatElapsedShort(seconds) })
      }
    />
  );
}

function formatElapsedShort(seconds: number): string {
  if (seconds < 60) return formatCompactDuration(seconds, "second");
  const minutes = Math.floor(seconds / 60);
  if (minutes < 60) return formatCompactDuration(minutes, "minute");
  return formatCompactDuration(Math.floor(minutes / 60), "hour");
}

function ReconnectGitHubBlock() {
  const { t } = useTranslation();
  return (
    <div
      data-testid="pr-popover-auth-error"
      className="flex flex-col items-start gap-1 px-1 py-2 text-xs"
    >
      <span className="text-foreground">{t("github:githubAuthenticationLost")}</span>
      <a
        data-testid="pr-popover-reconnect-link"
        href="/settings#github"
        className="cursor-pointer text-primary hover:underline"
      >
        {t("github:reconnectGithub")}
      </a>
    </div>
  );
}

export function PRCIPopover({
  pr,
  enabled,
  onOpenDetailPanel,
  refreshTaskPR,
  onRemovePR,
  removing,
  removeTestId,
  removeLabel,
}: {
  pr: TaskPR;
  enabled: boolean;
  onOpenDetailPanel?: () => void;
  refreshTaskPR?: () => void | Promise<void>;
  onRemovePR?: () => Promise<void>;
  removing?: boolean;
  removeTestId?: string;
  removeLabel?: string;
}) {
  const { t } = useTranslation();
  const workspaceId = useTaskWorkspaceId(pr.task_id);
  const { status: ghStatus } = useGitHubStatus(workspaceId);
  const authLost = ghStatus !== null && !ghStatus.authenticated;
  const { feedback, isFetching, isRefreshing, lastUpdatedAt, refetch } = usePRCIPopover(
    workspaceId,
    pr,
    enabled && !authLost,
    refreshTaskPR,
  );
  const onAddAsContext = useAddCheckToContext(pr);

  return (
    <ChangeRequestCIPopoverFrame className="min-h-0 flex-1">
      <PRCIPopoverHeader
        pr={pr}
        onOpenDetailPanel={onOpenDetailPanel}
        onRemovePR={onRemovePR}
        removing={removing}
        removeTestId={removeTestId}
        removeLabel={removeLabel}
      />
      <div
        key={pr.id}
        data-testid="pr-popover-scroll-body"
        data-feedback={feedback || authLost ? "available" : "loading"}
        role="region"
        aria-label={t("github:pullRequestCiStatusReviewsAnd")}
        tabIndex={0}
        className="-mx-2 min-h-0 flex-1 overflow-y-auto overscroll-contain px-2 [scrollbar-gutter:stable] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset"
      >
        <div className="flex flex-col gap-2">
          <PRWorkflowAttentionNotice pr={pr} attention={feedback?.workflow_attention} />
          {authLost ? (
            <ReconnectGitHubBlock />
          ) : (
            <>
              <PRChecksSection
                pr={pr}
                feedback={feedback}
                isFetching={isFetching}
                onAddAsContext={onAddAsContext}
              />
              <div className="flex flex-col gap-0">
                <PRReviewRow pr={pr} />
                <PRCommentsRow pr={pr} />
              </div>
              <PRMergeabilityRow pr={pr} />
              <PRCIAutomationControls pr={pr} />
            </>
          )}
        </div>
      </div>
      {!authLost ? (
        <div data-testid="pr-popover-merge-action" className="shrink-0 empty:hidden">
          <PRMergeButton taskPR={pr} onMerged={refetch} compact />
        </div>
      ) : null}
      <div className="h-6 shrink-0 overflow-hidden">
        <PRPopoverFooter lastUpdatedAt={lastUpdatedAt} isRefreshing={isRefreshing} />
      </div>
    </ChangeRequestCIPopoverFrame>
  );
}

// --- Add-to-context wiring (mirrors pr-detail-panel.tsx for failed checks) ---
function useAddCheckToContext(pr: TaskPR): ((message: string) => void) | null {
  const { t } = useTranslation();
  const sessionId = useTaskSessionId(pr.task_id);
  const addComment = useCommentsStore((s) => s.addComment);
  const { toast } = useToast();
  const prNumber = pr.pr_number;
  // Always call useCallback (rules-of-hooks) before bailing out, so the
  // returned callback identity is stable across renders unless its inputs
  // change. Without memoization the popover would create a new function
  // every parent render, defeating PRWorkflowRow's cheap reference equality.
  const handler = useCallback(
    (message: string) => {
      if (!sessionId) return;
      const comment: PRFeedbackComment = {
        id: `pr-feedback-${Date.now()}-${Math.random().toString(36).slice(2, 7)}`,
        sessionId,
        text: message,
        createdAt: new Date().toISOString(),
        status: "pending",
        source: "pr-feedback",
        prNumber,
        feedbackType: "check",
        content: message,
      };
      addComment(comment);
      toast({ description: t("github:addedToChatContext") });
    },
    [sessionId, prNumber, addComment, toast, t],
  );
  return sessionId ? handler : null;
}
