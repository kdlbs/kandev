"use client";

import { IconAlertTriangle } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import { useAppStore } from "@/components/state-provider";
import { findCIAutomationStateForPR, forkCIApprovalErrorMatch } from "@/lib/github/ci-automation";
import type { TaskPR, WorkflowAttention } from "@/lib/types/github";
import {
  getWorkflowAttentionForDisplay,
  isWorkflowApprovalRequired,
  workflowAttentionReasonKey,
} from "./pr-workflow-attention";

export function PRWorkflowAttentionNotice({
  pr,
  attention: suppliedAttention,
}: {
  pr: TaskPR;
  attention?: WorkflowAttention | null;
}) {
  const { t } = useTranslation();
  const options = useAppStore((state) =>
    pr.task_id ? (state.taskCIAutomation.byTaskId[pr.task_id] ?? null) : null,
  );
  const attention = getWorkflowAttentionForDisplay(pr, suppliedAttention);
  if (!attention) return null;
  const automationState = findCIAutomationStateForPR(options?.pr_states, pr);
  const approvalError = forkCIApprovalErrorMatch(attention, automationState);

  return (
    <section
      data-testid="pr-workflow-attention"
      role="status"
      className="rounded-md border border-amber-500/30 bg-amber-500/10 px-3 py-2 text-xs"
    >
      <div className="flex items-start gap-2">
        <IconAlertTriangle
          className="mt-0.5 size-4 shrink-0 text-amber-600 dark:text-amber-400"
          aria-hidden="true"
        />
        <div className="min-w-0 flex-1 space-y-2">
          <p className="font-medium text-foreground">
            {attention.state === "unknown"
              ? t("github:workflowStatusUnavailable")
              : t(
                  isWorkflowApprovalRequired(attention)
                    ? "github:workflowAwaitingApproval"
                    : "github:workflowNeedsAttention",
                )}
          </p>
          {isWorkflowApprovalRequired(attention) ? (
            <p data-testid="pr-workflow-approval-explanation" className="text-muted-foreground">
              {t("github:workflowApprovalExplanation")}
            </p>
          ) : null}
          {attention.runs.map((run) => {
            const approvalErrorKey =
              approvalError?.runID === run.run_id && approvalError.runAttempt === run.run_attempt
                ? approvalError.key
                : null;
            return (
              <div
                key={`${run.run_id}-${run.run_attempt}`}
                data-testid="pr-workflow-attention-run"
                className="flex flex-col gap-1"
              >
                <div className="flex min-w-0 flex-wrap items-baseline gap-x-2 gap-y-0.5">
                  <span className="min-w-0 break-words font-medium text-foreground">
                    {run.name || t("github:workflow")}
                  </span>
                  <span className="text-muted-foreground">
                    {t(workflowAttentionReasonKey(run.reason))}
                  </span>
                </div>
                {run.url ? (
                  <a
                    data-testid="pr-workflow-attention-link"
                    href={run.url}
                    target="_blank"
                    rel="noreferrer"
                    className="inline-flex min-h-11 cursor-pointer items-center self-start text-primary hover:underline [@media(pointer:fine)]:min-h-0"
                  >
                    {t("github:viewWorkflowOnGithub")}
                  </a>
                ) : null}
                {approvalErrorKey ? (
                  <p
                    data-testid="pr-fork-ci-approval-error"
                    className="break-words text-destructive"
                  >
                    {t(approvalErrorKey)}
                  </p>
                ) : null}
              </div>
            );
          })}
          {attention.stale ? (
            <p className="text-muted-foreground">{t("github:workflowAttentionStale")}</p>
          ) : null}
        </div>
      </div>
    </section>
  );
}
