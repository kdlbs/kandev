"use client";

import { useEffect, useRef, useState } from "react";
import {
  IconAlertCircle,
  IconArrowUpRight,
  IconChevronRight,
  IconCircleCheck,
  IconCircleX,
  IconX,
} from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import { GridSpinner } from "@/components/grid-spinner";
import type { WorkloadRunObservation } from "@/lib/types/background-work";
import { parseStrictRfc3339Timestamp } from "@/lib/utils/strict-timestamp";
import { formatPromptDuration } from "@/lib/turn-duration";
import { cn } from "@/lib/utils";
import type { CommandWait } from "@/lib/types/http";
import type { TFunction } from "i18next";
import { commandWaitFooter } from "./command-wait-summary";
import { workloadDisplayLabel, workloadKindLabelKey } from "./presentation";

type RunningWorkSummaryProps = {
  workloads: WorkloadRunObservation[];
  onOpenWorkload: (workId: string, title: string) => void;
  onOpenAll: () => void;
  onClose?: () => void;
  showClose?: boolean;
  touchTargets?: boolean;
  initialFocusWorkId?: string;
  commandWait?: CommandWait | null;
  onOpenResources?: () => void;
};

const ACTION_BASE_CLASS =
  "inline-flex shrink-0 cursor-pointer items-center justify-center gap-1 rounded px-1.5 text-muted-foreground transition-colors hover:bg-muted hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring";

export function RunningWorkSummary({
  workloads,
  onOpenWorkload,
  onOpenAll,
  onClose,
  showClose = false,
  touchTargets = false,
  initialFocusWorkId,
  commandWait,
  onOpenResources,
}: RunningWorkSummaryProps) {
  const { t } = useTranslation();
  const listRef = useRef<HTMLDivElement>(null);
  const [now, setNow] = useState(Date.now);

  useEffect(() => {
    const timer = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(timer);
  }, []);

  useEffect(() => {
    if (!initialFocusWorkId) return;
    const frame = requestAnimationFrame(() => {
      const target = listRef.current?.querySelector<HTMLButtonElement>(
        `[data-testid="background-work-open-button-${initialFocusWorkId}"]`,
      );
      target?.focus();
    });
    return () => cancelAnimationFrame(frame);
  }, [initialFocusWorkId]);

  const actionClass = cn(ACTION_BASE_CLASS, touchTargets ? "min-h-11 min-w-11 px-2" : "h-6");

  return (
    <section
      data-testid="background-work-summary-list"
      aria-label={t("task:backgroundJobs", { count: workloads.length })}
      className="flex min-h-0 min-w-0 flex-1 flex-col text-xs text-muted-foreground"
    >
      <SummaryHeader
        actionClass={actionClass}
        touchTargets={touchTargets}
        onOpenAll={onOpenAll}
        onOpenResources={onOpenResources}
        onClose={onClose}
        showClose={showClose}
      />
      <div
        ref={listRef}
        className={cn(
          "min-h-0 overflow-y-auto overscroll-contain",
          touchTargets
            ? "max-h-[min(16rem,45dvh)] flex-1 p-1.5 pb-[calc(0.5rem+env(safe-area-inset-bottom,0px))]"
            : "max-h-56 p-1",
        )}
      >
        {workloads.map((workload) => (
          <RunningRow
            key={workload.work_id}
            workload={workload}
            now={now}
            wait={commandWait}
            touchTargets={touchTargets}
            onOpen={onOpenWorkload}
          />
        ))}
      </div>
      {commandWait && (
        <p
          className="shrink-0 border-t border-border/60 px-3 py-2 text-muted-foreground"
          data-testid="command-wait-footer"
        >
          {commandWaitFooter(commandWait, t)}
        </p>
      )}
    </section>
  );
}

function RunningRow({
  workload,
  now,
  wait,
  touchTargets,
  onOpen,
}: {
  workload: WorkloadRunObservation;
  now: number;
  wait?: CommandWait | null;
  touchTargets: boolean;
  onOpen: RunningWorkSummaryProps["onOpenWorkload"];
}) {
  const { t } = useTranslation();
  const label = workloadDisplayLabel(workload.title, workload.kind);
  const title = label.kind === "text" ? label.text : t(label.key, label.values ?? {});
  const kind = t(workloadKindLabelKey(workload.kind));
  const display = describeRow(workload, wait, now, t);

  return (
    <div data-testid={`background-work-summary-item-${workload.work_id}`}>
      <button
        type="button"
        className={cn(
          "group flex w-full min-w-0 cursor-pointer items-center gap-2 rounded-md text-left text-foreground transition-colors hover:bg-muted focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring",
          touchTargets ? "min-h-11 px-2.5 py-1.5" : "min-h-8 px-2 py-1",
        )}
        onClick={() => onOpen(workload.work_id, workload.title)}
        aria-label={`${t("task:openBackgroundWork")} ${kind} ${workload.title || title}${display.status ? `, ${display.status}` : ""}`}
        title={workload.title}
        data-testid={`background-work-open-button-${workload.work_id}`}
        data-workload-summary-action="true"
      >
        <span
          className="flex size-3.5 shrink-0 items-center justify-center text-muted-foreground"
          aria-hidden
        >
          {display.icon}
        </span>
        {workload.kind === "monitor" && (
          <span className="shrink-0 rounded border border-border bg-muted/60 px-1.5 py-0.5 text-[10px] font-medium leading-none text-muted-foreground">
            {kind}
          </span>
        )}
        <span
          className="min-w-0 flex-1 truncate text-[13px]"
          data-testid={`background-work-summary-title-${workload.work_id}`}
        >
          {title}
        </span>
        {display.detail && (
          <span className="shrink-0 text-[11px] tabular-nums text-muted-foreground">
            {display.detail}
          </span>
        )}
        <IconChevronRight
          aria-hidden
          size={14}
          className={cn(
            "shrink-0 text-muted-foreground transition-opacity",
            touchTargets
              ? "opacity-70"
              : "opacity-0 group-hover:opacity-100 group-focus-visible:opacity-100",
          )}
        />
      </button>
    </div>
  );
}

function durationBetween(start: string | null | undefined, end: number, t: TFunction) {
  const startNs = parseStrictRfc3339Timestamp(start ?? undefined);
  const started = startNs === null ? null : Number(startNs / BigInt(1_000_000));
  return started !== null && started <= end ? describeDuration(end - started, t) : null;
}

function describeDuration(ms: number, t: TFunction) {
  return formatPromptDuration(ms / 1000, {
    s: t("task:durationUnitSeconds"),
    m: t("task:durationUnitMinutes"),
    h: t("task:durationUnitHours"),
  });
}

function describeRow(
  work: WorkloadRunObservation,
  wait: CommandWait | null | undefined,
  now: number,
  t: TFunction,
) {
  if (wait?.unconfirmed_work_ids?.includes(work.work_id)) {
    const status = t("task:commandWaitUnconfirmedCount", { count: 1 });
    const last = wait.last_confirmed;
    const detail =
      last && last <= now
        ? t("task:commandWaitLastSeen", { duration: describeDuration(now - last, t) })
        : status;
    return {
      status,
      detail,
      icon: <IconAlertCircle className="text-amber-600 dark:text-amber-400" size={14} />,
    };
  }
  switch (work.state) {
    case "completed": {
      const end = Date.parse(work.finished_at ?? "");
      const status = t("task:backgroundStateCompleted");
      return {
        status,
        detail: durationBetween(work.started_at, end, t) ?? status,
        icon: <IconCircleCheck className="text-green-600 dark:text-green-400" size={14} />,
      };
    }
    case "failed":
    case "interrupted":
    case "ended": {
      const status = t(
        work.state === "failed" ? "task:backgroundStateFailed" : "task:backgroundStateInterrupted",
      );
      return {
        status,
        detail: status,
        icon: <IconCircleX className="text-destructive" size={14} />,
      };
    }
    default:
      return { detail: durationBetween(work.started_at, now, t), icon: <GridSpinner /> };
  }
}

function SummaryHeader({
  actionClass,
  touchTargets,
  onOpenAll,
  onOpenResources,
  onClose,
  showClose,
}: {
  actionClass: string;
  touchTargets: boolean;
  onOpenAll: () => void;
  onOpenResources?: () => void;
  onClose?: () => void;
  showClose: boolean;
}) {
  const { t } = useTranslation();
  return (
    <div
      className={cn(
        "flex shrink-0 items-center gap-1 border-b border-border/60",
        touchTargets ? "px-3 py-1" : "py-1.5 pr-1.5 pl-3",
      )}
    >
      <span className="min-w-0 flex-1 truncate font-medium text-foreground/80">
        {t("task:backgroundActivity")}
      </span>
      <button
        type="button"
        className={actionClass}
        onClick={onOpenAll}
        data-testid="background-work-view-all-button"
      >
        {t("task:viewAllBackgroundWork")} <IconArrowUpRight aria-hidden size={14} />
      </button>
      {onOpenResources && (
        <button
          type="button"
          className={actionClass}
          onClick={onOpenResources}
          data-testid="background-work-resources-button"
        >
          {t("task:backgroundResources")}
        </button>
      )}
      {showClose && onClose && (
        <button
          type="button"
          className={actionClass}
          onClick={onClose}
          aria-label={t("task:backgroundWorkClose")}
          data-testid="background-work-summary-close"
        >
          <IconX aria-hidden size={15} />
        </button>
      )}
    </div>
  );
}
