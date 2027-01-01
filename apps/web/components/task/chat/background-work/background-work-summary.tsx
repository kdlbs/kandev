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
import type { AgentView } from "@/lib/subagents/subagent-views";
import { AgentList } from "../subagents/agent-list";
import { commandWaitFooter } from "./command-wait-summary";
import { workloadDisplayLabel, workloadKindLabelKey } from "./presentation";

type RunningWorkSummaryProps = {
  sessionId: string;
  agents: AgentView[];
  onOpenAgent: (agent: AgentView) => void;
  onOpenAllAgents: () => void;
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

function sectionHeaderClass(touchTargets: boolean) {
  return cn(
    "flex shrink-0 items-center gap-1 border-b border-border/60",
    touchTargets ? "-mx-1.5 px-3 py-1" : "-mx-1 py-1.5 pr-1.5 pl-3",
  );
}

function ResourcesButton({ actionClass, onClick }: { actionClass: string; onClick: () => void }) {
  const { t } = useTranslation();
  return (
    <button
      type="button"
      className={actionClass}
      onClick={onClick}
      data-testid="background-work-resources-button"
    >
      {t("task:backgroundResources")}
    </button>
  );
}

function SectionHeader({
  title,
  onOpenAll,
  viewAllTestId,
  showClose,
  onClose,
  touchTargets,
  actionClass,
  onOpenResources,
}: {
  title: string;
  onOpenResources?: () => void;
  onOpenAll: () => void;
  viewAllTestId: string;
  showClose: boolean;
  onClose?: () => void;
  touchTargets: boolean;
  actionClass: string;
}) {
  const { t } = useTranslation();
  return (
    <div className={sectionHeaderClass(touchTargets)}>
      <span className="min-w-0 flex-1 truncate font-medium text-foreground/80">{title}</span>
      <button type="button" className={actionClass} onClick={onOpenAll} data-testid={viewAllTestId}>
        {t("task:viewAllBackgroundWork")} <IconArrowUpRight aria-hidden size={14} />
      </button>
      {onOpenResources && <ResourcesButton actionClass={actionClass} onClick={onOpenResources} />}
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

function SummarySections({
  listRef,
  scrollClass,
  sessionId,
  agents,
  onOpenAgent,
  onOpenAllAgents,
  workloads,
  onOpenWorkload,
  onOpenAll,
  commandWait,
  now,
  touchTargets,
  showClose,
  onClose,
  actionClass,
  onOpenResources,
}: {
  onOpenResources?: () => void;
  listRef: React.RefObject<HTMLDivElement | null>;
  scrollClass: string;
  sessionId: string;
  agents: AgentView[];
  onOpenAgent: (agent: AgentView) => void;
  onOpenAllAgents: () => void;
  workloads: WorkloadRunObservation[];
  onOpenWorkload: (workId: string, title: string) => void;
  onOpenAll: () => void;
  commandWait?: CommandWait | null;
  now: number;
  touchTargets: boolean;
  showClose: boolean;
  onClose?: () => void;
  actionClass: string;
}) {
  const { t } = useTranslation();
  const hasAgents = agents.length > 0;
  return (
    <div ref={listRef} data-testid="background-work-summary-scroll" className={scrollClass}>
      {hasAgents && (
        <section data-testid="background-work-agents-section" className="min-w-0">
          <SectionHeader
            title={t("common:agents")}
            onOpenAll={onOpenAllAgents}
            viewAllTestId="background-work-view-all-agents-button"
            showClose={showClose}
            onClose={onClose}
            touchTargets={touchTargets}
            actionClass={actionClass}
            onOpenResources={workloads.length === 0 ? onOpenResources : undefined}
          />
          <AgentList
            sessionId={sessionId}
            agents={agents}
            touchTargets={touchTargets}
            onOpen={onOpenAgent}
            testId="background-work-agents-list"
          />
        </section>
      )}
      {workloads.length > 0 && (
        <section data-testid="background-work-background-section" className="min-w-0">
          <SectionHeader
            title={t("task:backgroundJobsSection")}
            onOpenAll={onOpenAll}
            viewAllTestId="background-work-view-all-button"
            showClose={showClose && !hasAgents}
            onClose={onClose}
            touchTargets={touchTargets}
            actionClass={actionClass}
            onOpenResources={onOpenResources}
          />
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
        </section>
      )}
    </div>
  );
}

export function RunningWorkSummary({
  sessionId,
  agents,
  onOpenAgent,
  onOpenAllAgents,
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
  const hasSections = agents.length > 0 || workloads.length > 0;
  const showCloseButton = showClose && Boolean(onClose);
  const scrollClass = cn(
    "min-h-0 overflow-y-auto overscroll-contain",
    touchTargets
      ? "max-h-[60dvh] flex-1 p-1.5 pb-[calc(0.5rem+env(safe-area-inset-bottom,0px))]"
      : "max-h-[min(24rem,50dvh)] p-1",
  );
  return (
    <section
      data-testid="background-work-summary-list"
      aria-label={t("task:backgroundJobs", { count: workloads.length })}
      className="flex min-h-0 min-w-0 flex-1 flex-col text-xs text-muted-foreground"
    >
      {hasSections && (
        <SummarySections
          listRef={listRef}
          scrollClass={scrollClass}
          sessionId={sessionId}
          agents={agents}
          onOpenAgent={onOpenAgent}
          onOpenAllAgents={onOpenAllAgents}
          workloads={workloads}
          onOpenWorkload={onOpenWorkload}
          onOpenAll={onOpenAll}
          commandWait={commandWait}
          now={now}
          touchTargets={touchTargets}
          showClose={showCloseButton}
          onClose={onClose}
          actionClass={actionClass}
          onOpenResources={onOpenResources}
        />
      )}
      {!hasSections && (showCloseButton || onOpenResources) && (
        <div className={cn(sectionHeaderClass(touchTargets), "justify-end")}>
          {onOpenResources && (
            <ResourcesButton actionClass={actionClass} onClick={onOpenResources} />
          )}
          {showCloseButton && (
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
      )}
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
