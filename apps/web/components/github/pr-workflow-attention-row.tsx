"use client";

import { useState } from "react";
import {
  IconAlertTriangle,
  IconChevronDown,
  IconChevronRight,
  IconExternalLink,
  IconLock,
} from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import { useAppStore } from "@/components/state-provider";
import { findCIAutomationStateForPR, forkCIApprovalErrorMatch } from "@/lib/github/ci-automation";
import type { TaskPR, WorkflowAttention, WorkflowAttentionRun } from "@/lib/types/github";
import {
  getWorkflowAttentionForDisplay,
  isWorkflowApprovalRequired,
  workflowAttentionReasonKey,
} from "./pr-workflow-attention";

const LINK_CLASS =
  "inline-flex min-h-11 shrink-0 cursor-pointer items-center gap-1 text-xs text-primary hover:underline [@media(pointer:fine)]:min-h-0";

function titleKey(attention: WorkflowAttention): string {
  if (attention.state === "unknown") return "github:workflowStatusUnavailable";
  return isWorkflowApprovalRequired(attention)
    ? "github:workflowAwaitingApproval"
    : "github:workflowNeedsAttention";
}

function RunName({ run }: { run: WorkflowAttentionRun }) {
  const { t } = useTranslation();
  return (
    <span className="flex min-w-0 flex-wrap items-baseline gap-x-2">
      <span className="min-w-0 break-words font-medium text-foreground">
        {run.name || t("github:workflow")}
      </span>
      <span className="text-muted-foreground">{t(workflowAttentionReasonKey(run.reason))}</span>
    </span>
  );
}

function RunList({ runs }: { runs: WorkflowAttentionRun[] }) {
  const { t } = useTranslation();
  return (
    <div className="flex flex-col pl-6">
      {runs.map((run) => (
        <div
          key={`${run.run_id}-${run.run_attempt}`}
          data-testid="pr-workflow-attention-run"
          className="flex min-h-8 items-center justify-between gap-2 [@media(pointer:coarse)]:min-h-11"
        >
          <RunName run={run} />
          {run.url ? (
            <a
              data-testid="pr-workflow-attention-link"
              href={run.url}
              target="_blank"
              rel="noreferrer"
              aria-label={t("github:viewWorkflowOnGithub")}
              className={`${LINK_CLASS} min-w-11 justify-end [@media(pointer:fine)]:min-w-0`}
            >
              <IconExternalLink className="h-3.5 w-3.5" aria-hidden="true" />
            </a>
          ) : null}
        </div>
      ))}
    </div>
  );
}

function AttentionSummary({ attention }: { attention: WorkflowAttention }) {
  const { t } = useTranslation();
  const [onlyRun, ...others] = attention.runs;
  return (
    <>
      <p className="font-medium text-foreground">{t(titleKey(attention))}</p>
      {isWorkflowApprovalRequired(attention) ? (
        <p data-testid="pr-workflow-approval-explanation" className="text-muted-foreground">
          {t("github:workflowApprovalExplanation")}
        </p>
      ) : null}
      {others.length > 0 ? (
        <p className="truncate text-muted-foreground">
          {attention.runs.map((run) => run.name || t("github:workflow")).join(", ")}
        </p>
      ) : null}
      {onlyRun && others.length === 0 ? (
        <div data-testid="pr-workflow-attention-run">
          <RunName run={onlyRun} />
        </div>
      ) : null}
    </>
  );
}

function useApprovalError(pr: TaskPR, attention: WorkflowAttention | null) {
  const options = useAppStore((state) =>
    pr.task_id ? (state.taskCIAutomation.byTaskId[pr.task_id] ?? null) : null,
  );
  if (!attention) return null;
  const automationState = findCIAutomationStateForPR(options?.pr_states, pr);
  return forkCIApprovalErrorMatch(attention, automationState)?.key ?? null;
}

/** Compact popover form of the workflow attention notice. */
export function PRWorkflowAttentionRow({
  pr,
  attention: suppliedAttention,
}: {
  pr: TaskPR;
  attention?: WorkflowAttention | null;
}) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const attention = getWorkflowAttentionForDisplay(pr, suppliedAttention);
  const approvalErrorKey = useApprovalError(pr, attention);
  if (!attention) return null;
  const many = attention.runs.length > 1;
  const reviewUrl = many ? `${pr.pr_url}/checks` : attention.runs[0]?.url;
  const Icon = isWorkflowApprovalRequired(attention) ? IconLock : IconAlertTriangle;
  const Chevron = open ? IconChevronDown : IconChevronRight;

  return (
    <section data-testid="pr-workflow-attention" role="status" className="py-1.5 text-xs">
      <div className="flex items-start gap-2 px-1">
        <Icon
          className="mt-0.5 h-4 w-4 shrink-0 text-amber-600 dark:text-amber-400"
          aria-hidden="true"
        />
        <div className="min-w-0 flex-1">
          <AttentionSummary attention={attention} />
        </div>
        {reviewUrl ? (
          <a
            data-testid={many ? "pr-workflow-attention-review" : "pr-workflow-attention-link"}
            href={reviewUrl}
            target="_blank"
            rel="noreferrer"
            className={LINK_CLASS}
          >
            {t("github:review")}
          </a>
        ) : null}
        {many ? (
          <button
            type="button"
            data-testid="pr-workflow-attention-toggle"
            aria-expanded={open}
            aria-label={t("github:showDetails")}
            onClick={() => setOpen((value) => !value)}
            className="flex h-6 w-6 shrink-0 cursor-pointer items-center justify-center rounded text-muted-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring [@media(pointer:coarse)]:h-11 [@media(pointer:coarse)]:w-11"
          >
            <Chevron className="h-3.5 w-3.5" aria-hidden="true" />
          </button>
        ) : null}
      </div>
      {open && many ? <RunList runs={attention.runs} /> : null}
      {approvalErrorKey ? (
        <p data-testid="pr-fork-ci-approval-error" className="break-words pl-7 text-destructive">
          {t(approvalErrorKey)}
        </p>
      ) : null}
      {attention.stale ? (
        <p className="pl-7 text-muted-foreground">{t("github:workflowAttentionStale")}</p>
      ) : null}
    </section>
  );
}
