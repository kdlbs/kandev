"use client";

import { useCallback, useRef, useState, type ReactNode } from "react";
import { IconGitMerge, IconGitPullRequestClosed, IconX } from "@tabler/icons-react";
import { TaskArchiveConfirmation } from "@/components/task/task-archive-confirmation";
import { useTaskPREntryStatus, type PREntryStatus } from "@/components/github/pr-entry-status";
import { useTaskPR } from "@/hooks/domains/github/use-task-pr";
import type { TaskPR } from "@/lib/types/github";
import { useTaskArchiveConfirm } from "@/hooks/use-task-archive-confirm";
import {
  markPRClosedBannerDismissed,
  markPRMergedBannerDismissed,
  wasPRClosedBannerDismissed,
  wasPRMergedBannerDismissed,
} from "@/lib/local-storage";
import { useTranslation } from "react-i18next";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { cn } from "@/lib/utils";
import { COMPOSER_STATUS_ITEM_CLASS } from "./composer-status-item";

// Content width, wrapping only when one full line cannot hold it. The leading
// rule appears on desktop only when a non-empty status item precedes the notice.
const NOTICE_LAYOUT_CLASS = cn(
  "h-auto min-h-6 min-w-0 max-w-full shrink justify-start whitespace-normal leading-normal",
  "md:[*:not(:empty)~&]:before:h-3.5 md:[*:not(:empty)~&]:before:w-px md:[*:not(:empty)~&]:before:shrink-0",
  "md:[*:not(:empty)~&]:before:bg-border md:[*:not(:empty)~&]:before:content-['']",
);

// Presentational banner shared by PRMergedBanner / PRClosedBanner — an icon, a
// message, and Archive + Dismiss controls. Colors/icon/testIds are supplied by
// the caller so the two variants stay visually distinct. The Archive control
// routes through the shared preference-aware archive flow.
function ArchiveDismissBanner({
  testIdPrefix,
  icon,
  text,
  toneClass,
  archiveClass,
  dismissClass,
  taskId,
  onDismiss,
  readOnly = false,
}: {
  testIdPrefix: string;
  icon: ReactNode;
  text: string;
  toneClass: string;
  archiveClass: string;
  dismissClass: string;
  taskId: string;
  onDismiss: () => void;
  readOnly?: boolean;
}) {
  const { t } = useTranslation();
  const archive = useTaskArchiveConfirm(taskId);
  const archiveAnchorRef = useRef<HTMLButtonElement>(null);
  const { isFinePointer } = useResponsiveBreakpoint();
  return (
    <>
      <div
        data-testid={`${testIdPrefix}-banner`}
        data-terminal-notice=""
        data-terminal-notice-readonly={readOnly ? "true" : undefined}
        className={cn(
          COMPOSER_STATUS_ITEM_CLASS,
          NOTICE_LAYOUT_CLASS,
          toneClass,
          archive.target && !isFinePointer && "basis-full flex-wrap",
        )}
      >
        {icon}
        <span className="min-w-0 [overflow-wrap:anywhere]">{text}</span>
        {!readOnly && (!archive.target || isFinePointer) && (
          <button
            ref={archiveAnchorRef}
            type="button"
            data-testid={`${testIdPrefix}-archive-button`}
            onClick={archive.requestArchive}
            className={cn(
              "h-6 shrink-0 rounded px-1 max-md:min-h-11 max-md:min-w-11 [@media(pointer:coarse)]:min-h-11 [@media(pointer:coarse)]:min-w-11",
              archiveClass,
            )}
          >
            {t("task:archive")}
          </button>
        )}
        {!readOnly && (
          <button
            type="button"
            aria-label={t("task:dismiss")}
            data-testid={`${testIdPrefix}-dismiss-button`}
            onClick={onDismiss}
            className={cn(
              "flex size-6 shrink-0 items-center justify-center max-md:size-11 [@media(pointer:coarse)]:size-11",
              dismissClass,
            )}
          >
            <IconX className="h-3 w-3" />
          </button>
        )}
        {!readOnly && (
          <TaskArchiveConfirmation
            open={archive.target !== null}
            anchorRef={archiveAnchorRef}
            taskId={taskId}
            taskTitle={archive.target?.title}
            executorType={archive.target?.executorType}
            isArchiving={archive.isPending}
            onOpenChange={(open) => {
              if (!open) archive.closeConfirm();
            }}
            onConfirm={archive.confirmArchive}
            confirmTestId={`${testIdPrefix}-archive-confirm`}
          />
        )}
      </div>
    </>
  );
}

/**
 * The full list owns eligibility once it exists; while the detail request is
 * pending, the bounded summary supplies the same single-PR notice in place.
 */
function terminalBannerIdentity(
  taskPRs: TaskPR[],
  entry: PREntryStatus | undefined,
  state: "merged" | "closed",
): { count: number; number: number } | null {
  if (taskPRs.length > 0) {
    if (!taskPRs.every((pr) => pr.state === state)) return null;
    return { count: taskPRs.length, number: taskPRs[0].pr_number };
  }
  if (entry?.state === state && entry.count === 1) {
    return { count: 1, number: entry.info.number };
  }
  return null;
}

export function PRMergedBanner({ taskId }: { taskId: string }) {
  const { t } = useTranslation();
  const { prs: taskPRs, loaded } = useTaskPR(taskId);
  const entry = useTaskPREntryStatus(taskId, taskPRs, loaded);
  const [dismissed, setDismissed] = useState(() => wasPRMergedBannerDismissed(taskId));

  const handleDismiss = useCallback(() => {
    markPRMergedBannerDismissed(taskId);
    setDismissed(true);
  }, [taskId]);

  // Multi-repo: only show "ready to archive" once every PR is merged. A
  // single merged repo with others still open means the task isn't done yet.
  const identity = terminalBannerIdentity(taskPRs, entry, "merged");
  if (!identity || dismissed) return null;

  const bannerText =
    identity.count === 1
      ? t("task:prMergedNotice", {
          number: identity.number,
        })
      : t("task:allPRsMergedNotice", {
          count: identity.count,
        });

  return (
    <ArchiveDismissBanner
      testIdPrefix="pr-merged"
      icon={<IconGitMerge />}
      text={bannerText}
      toneClass="text-purple-600 dark:text-purple-400"
      archiveClass="underline underline-offset-2 hover:text-purple-700 dark:hover:text-purple-300 cursor-pointer"
      dismissClass="p-0.5 hover:bg-purple-500/10 rounded cursor-pointer"
      taskId={taskId}
      onDismiss={handleDismiss}
      readOnly={taskPRs.length === 0}
    />
  );
}

export function PRClosedBanner({ taskId }: { taskId: string }) {
  const { t } = useTranslation();
  const { prs: taskPRs, loaded } = useTaskPR(taskId);
  const entry = useTaskPREntryStatus(taskId, taskPRs, loaded);
  const [dismissed, setDismissed] = useState(() => wasPRClosedBannerDismissed(taskId));

  const handleDismiss = useCallback(() => {
    markPRClosedBannerDismissed(taskId);
    setDismissed(true);
  }, [taskId]);

  // Mirror the merged banner's all-or-nothing rule: show only once every PR is
  // closed-without-merging. A mix of merged + closed shows neither banner.
  const identity = terminalBannerIdentity(taskPRs, entry, "closed");
  if (!identity || dismissed) return null;

  const bannerText =
    identity.count === 1
      ? t("task:prClosedNotice", {
          number: identity.number,
        })
      : t("task:allPRsClosedNotice", {
          count: identity.count,
        });

  return (
    <ArchiveDismissBanner
      testIdPrefix="pr-closed"
      icon={<IconGitPullRequestClosed />}
      text={bannerText}
      toneClass="text-red-600 dark:text-red-400"
      archiveClass="underline underline-offset-2 hover:text-red-700 dark:hover:text-red-300 cursor-pointer"
      dismissClass="p-0.5 hover:bg-red-500/10 rounded cursor-pointer"
      taskId={taskId}
      onDismiss={handleDismiss}
      readOnly={taskPRs.length === 0}
    />
  );
}
