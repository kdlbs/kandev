"use client";

import { useTranslation } from "react-i18next";
import { IconGitPullRequest } from "@tabler/icons-react";
import { PRStatusChip } from "@/components/github/pr-status-chip";
import { MRStatusChip } from "@/components/gitlab/mr-status-chip";
import type { TaskPRAutomationSummary } from "@/lib/api/domains/agent-subscriptions-api";

const SWITCH_TRANSLATIONS: Record<string, Record<string, string>> = {
  github: {
    auto_fix: "github:autoFix",
    auto_merge: "github:autoMerge",
    prompt_on_review_requested: "github:yourReviewIsRequested",
    prompt_on_merged: "github:prMerged",
    prompt_on_closed: "github:prClosedWithoutMerging",
  },
  gitlab: {
    auto_fix: "gitlab:mrAutoFixCiAndAddressComments",
    auto_merge: "gitlab:mrAutoMergeWhenReady",
    prompt_on_review_requested: "gitlab:mrAutomationReviewRequestedLabel",
    prompt_on_merged: "gitlab:mrAutomationMergedLabel",
    prompt_on_closed: "gitlab:mrAutomationClosedLabel",
  },
};

export function PRAutomationList({
  rows,
  taskId,
}: {
  rows: TaskPRAutomationSummary[];
  taskId: string;
}) {
  const { t } = useTranslation();
  if (rows.length === 0) return null;
  const hasGitHub = rows.some((row) => row.provider === "github");
  const hasGitLab = rows.some((row) => row.provider === "gitlab");
  return (
    <section
      className="border-t pt-2"
      data-testid="subscriptions-pr-automation"
      aria-labelledby="subscriptions-pr-automation-title"
    >
      <div className="flex min-h-7 items-center justify-between gap-2 pr-1.5 pl-3">
        <h3
          id="subscriptions-pr-automation-title"
          className="min-w-0 truncate text-xs font-medium text-muted-foreground"
        >
          {t("task:subscriptions.prAutomation")}
        </h3>
        <div
          className="flex shrink-0 items-center gap-2"
          role="group"
          aria-label={t("task:subscriptions.openAutomationSwitches")}
        >
          {hasGitHub && <PRStatusChip taskId={taskId} />}
          {hasGitLab && <MRStatusChip taskId={taskId} />}
        </div>
      </div>
      {rows.map((row) => {
        const title = row.title || `${row.provider} #${row.number}`;
        const switches = row.switches
          .map((item) => t(SWITCH_TRANSLATIONS[row.provider]?.[item] ?? item.replaceAll("_", " ")))
          .join(", ");
        return (
          <a
            key={`${row.provider}:${row.number}`}
            href={row.url}
            target="_blank"
            rel="noreferrer"
            className="flex min-w-0 items-center gap-2.5 rounded px-3 py-1.5 hover:bg-muted/40 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring [@media(max-width:47.999rem)]:min-h-14 [@media(pointer:coarse)]:min-h-14"
            data-testid={`subscription-pr-automation-${row.provider}-${row.number}`}
          >
            <IconGitPullRequest
              size={14}
              aria-hidden="true"
              className="shrink-0 text-muted-foreground"
            />
            <span className="min-w-0 flex-1">
              <span className="block truncate text-[13px] font-medium" title={title}>
                {title}
              </span>
              <span className="block truncate text-[11.5px] text-muted-foreground" title={switches}>
                {t("task:subscriptions.automationOn", { switches })}
              </span>
            </span>
          </a>
        );
      })}
    </section>
  );
}
