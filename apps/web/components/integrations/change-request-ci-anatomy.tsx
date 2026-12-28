"use client";

import { useEffect, useState, type ReactNode } from "react";
import {
  IconCheck,
  IconCircleDot,
  IconCircleX,
  IconExternalLink,
  IconLoader2,
  IconMessageCircle,
  IconPlus,
} from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { cn } from "@/lib/utils";
import { openExternalLink } from "@/lib/desktop/external-links";
import { t } from "@/lib/i18n";
import { formatCompactDuration } from "@/lib/i18n/formats";
import type { IntegrationChangeRequestPipelineState } from "./integration-change-request-status-types";

export type ChangeRequestCheckCounts = {
  passed: number;
  pending: number;
  failed: number;
};

export const CHANGE_REQUEST_CI_DESKTOP_SCROLL_CLASS =
  "max-h-[min(28rem,calc(100vh-8rem))] overflow-y-auto overscroll-contain";

export type ChangeRequestCheckRow = {
  id: string;
  label: string;
  state: IntegrationChangeRequestPipelineState;
  detail?: string;
  url?: string;
  onAddAsContext?: () => void;
};

function checkBucketName(state: IntegrationChangeRequestPipelineState): string {
  if (state === "success") return "passed";
  if (state === "pending") return "in_progress";
  if (state === "failure") return "failed";
  return "neutral";
}

export function ChangeRequestCheckRowItem({ row }: { row: ChangeRequestCheckRow }) {
  const bucket = checkBucketName(row.state);
  const url = row.url;
  return (
    <div
      data-testid="pr-workflow-row"
      data-workflow={row.label}
      data-bucket={bucket}
      className="flex cursor-pointer items-center gap-2 rounded-sm px-2 py-1 hover:bg-accent/50"
      onClick={() => url && void openExternalLink(url).catch(() => undefined)}
    >
      <span className="min-w-0 flex-1 truncate text-xs font-medium" title={row.label}>
        {row.label}
      </span>
      {row.detail ? (
        <span className="shrink-0 text-[10px] text-muted-foreground">{row.detail}</span>
      ) : null}
      {url ? (
        <Button
          data-testid="pr-workflow-open"
          type="button"
          size="sm"
          variant="ghost"
          className="h-5 w-5 shrink-0 cursor-pointer p-0"
          aria-label={t("integrations:openDetails", { title: row.label })}
          onClick={(event) => {
            event.stopPropagation();
            void openExternalLink(url).catch(() => undefined);
          }}
        >
          <IconExternalLink className="h-3 w-3" />
        </Button>
      ) : null}
      {row.state === "failure" && row.onAddAsContext ? (
        <Button
          data-testid="pr-workflow-add-context"
          type="button"
          size="sm"
          variant="ghost"
          className="h-5 w-5 cursor-pointer p-0"
          aria-label={t("integrations:addFailuresToChatContext", { name: row.label })}
          onClick={(event) => {
            event.stopPropagation();
            row.onAddAsContext?.();
          }}
        >
          <IconPlus className="h-3 w-3" />
        </Button>
      ) : null}
    </div>
  );
}

export function ChangeRequestReviewRow({
  state,
  approved,
  required,
  requested,
}: {
  state: "approved" | "changes_requested" | "pending";
  approved: number;
  required?: number;
  requested?: number;
}) {
  const { label, icon } = reviewPresentation(state);
  const count = `${approved}${required == null ? "" : ` / ${required}`}${requested ? ` · ${t("integrations:requestedCount", { count: requested })}` : ""}`;
  return (
    <div
      data-testid="pr-review-row"
      className="flex items-center justify-between gap-2 px-1 py-1 text-xs"
    >
      <div className="flex min-w-0 items-center gap-1.5">
        {icon}
        <span className="truncate">{label}</span>
      </div>
      <span className="shrink-0 tabular-nums text-muted-foreground">{count}</span>
    </div>
  );
}

function reviewPresentation(state: "approved" | "changes_requested" | "pending") {
  if (state === "approved") {
    return {
      label: t("integrations:approved"),
      icon: <IconCheck className="h-3.5 w-3.5 text-emerald-500" />,
    };
  }
  if (state === "changes_requested") {
    return {
      label: t("integrations:changesRequested"),
      icon: <IconCircleX className="h-3.5 w-3.5 text-red-500" />,
    };
  }
  return {
    label: t("integrations:awaitingReview"),
    icon: <IconCircleDot className="h-3.5 w-3.5 text-muted-foreground" />,
  };
}

export function ChangeRequestCommentsRow({ count, label }: { count: number; label?: string }) {
  if (count <= 0) return null;
  return (
    <div data-testid="pr-comments-row" className="flex items-center gap-1.5 px-1 py-1 text-xs">
      <IconMessageCircle className="h-3.5 w-3.5 text-muted-foreground" />
      <span>{label ?? t("integrations:unresolvedComments", { count })}</span>
    </div>
  );
}

export function ChangeRequestPopoverFooter({
  updatedAt,
  formatElapsed,
  isRefreshing = false,
  updatingLabel = t("integrations:loading"),
}: {
  updatedAt?: number;
  formatElapsed?: (seconds: number) => string;
  isRefreshing?: boolean;
  updatingLabel?: string;
}) {
  const [now, setNow] = useState(updatedAt);
  useEffect(() => {
    if (updatedAt == null) return;
    const timer = setInterval(() => setNow(Date.now()), 10_000);
    return () => clearInterval(timer);
  }, [updatedAt]);
  if (updatedAt == null && !isRefreshing) return null;
  const seconds =
    updatedAt == null ? 0 : Math.max(0, Math.floor(((now ?? updatedAt) - updatedAt) / 1000));
  const elapsed = formatElapsed ? formatElapsed(seconds) : defaultElapsed(seconds);
  return (
    <div
      data-testid="pr-popover-footer"
      className="flex items-center justify-end border-t border-border/50 pt-1.5"
    >
      {isRefreshing ? (
        <span
          data-testid="pr-popover-updating"
          role="status"
          className="flex items-center gap-1.5 text-[10px] text-muted-foreground"
        >
          <IconLoader2 className="h-3 w-3 animate-spin" aria-hidden="true" />
          {updatingLabel}
        </span>
      ) : (
        <span
          data-testid="pr-popover-updated-at"
          className="text-[10px] tabular-nums text-muted-foreground"
        >
          {elapsed}
        </span>
      )}
    </div>
  );
}

function defaultElapsed(seconds: number): string {
  if (seconds === 0) return t("integrations:updatedJustNow");
  const elapsed =
    seconds < 60
      ? formatCompactDuration(seconds, "second")
      : formatCompactDuration(Math.floor(seconds / 60), "minute");
  return t("integrations:updatedAgo", { elapsed });
}

export function ChangeRequestCIPopoverFrame({
  children,
  className,
}: {
  children: ReactNode;
  className?: string;
}) {
  return (
    <div
      data-testid="pr-topbar-popover-inner"
      className={cn("flex flex-col gap-2", className)}
      onClick={(event) => event.stopPropagation()}
    >
      {children}
    </div>
  );
}
