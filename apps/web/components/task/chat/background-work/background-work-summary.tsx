"use client";

import { useEffect, useRef, useState } from "react";
import { IconArrowUpRight, IconX } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import { GridSpinner } from "@/components/grid-spinner";
import type { WorkloadRunObservation } from "@/lib/types/background-work";
import { parseStrictRfc3339Timestamp } from "@/lib/utils/strict-timestamp";
import { formatPromptDuration } from "@/lib/turn-duration";
import { workloadDisplayLabel, workloadKindLabelKey } from "./presentation";

type RunningWorkSummaryProps = {
  workloads: WorkloadRunObservation[];
  onOpenWorkload: (workId: string, title: string) => void;
  onOpenAll: () => void;
  onClose: () => void;
  onFocus: () => void;
  onBlur: () => void;
};

const action =
  "inline-flex h-7 shrink-0 cursor-pointer items-center justify-center gap-1 rounded px-1.5 hover:bg-muted hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring max-md:min-h-11 max-md:min-w-11 [@media(pointer:coarse)]:min-h-11 [@media(pointer:coarse)]:min-w-11";

export function RunningWorkSummary({
  workloads,
  onOpenWorkload,
  onOpenAll,
  onClose,
  onFocus,
  onBlur,
}: RunningWorkSummaryProps) {
  const { t } = useTranslation();
  const close = useRef<HTMLButtonElement>(null);
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    close.current?.focus();
    const timer = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(timer);
  }, []);
  return (
    <section
      data-background-summary=""
      data-testid="background-work-summary-list"
      aria-label={t("task:backgroundJobs", { count: workloads.length })}
      className="order-last [@media(max-height:30rem)]:order-first [@media(max-height:30rem)]:py-0 flex w-full min-w-0 basis-full flex-col rounded-xl border border-foreground/15 bg-background p-1.5 text-xs text-muted-foreground"
      onFocus={onFocus}
      onBlur={onBlur}
      onKeyDown={(event) => {
        if (event.key === "Escape") {
          event.stopPropagation();
          onClose();
        }
      }}
    >
      <div className="flex items-center gap-1 pl-2">
        <span className="min-w-0 flex-1 truncate">{t("task:backgroundActivity")}</span>
        <button
          type="button"
          className={action}
          onClick={onOpenAll}
          data-testid="background-work-view-all-button"
        >
          {t("task:viewAllBackgroundWork")} <IconArrowUpRight aria-hidden size={14} />
        </button>
        <button
          type="button"
          ref={close}
          className={action}
          onClick={onClose}
          aria-label={t("task:backgroundWorkClose")}
          data-testid="background-work-summary-close"
        >
          <IconX aria-hidden size={15} />
        </button>
      </div>
      <div className="max-h-[min(14rem,25dvh)] overflow-y-auto overscroll-contain [@media(max-height:30rem)]:max-h-none">
        {workloads.map((workload) => (
          <RunningRow
            key={workload.work_id}
            workload={workload}
            now={now}
            onOpen={onOpenWorkload}
          />
        ))}
      </div>
    </section>
  );
}

function RunningRow({
  workload,
  now,
  onOpen,
}: {
  workload: WorkloadRunObservation;
  now: number;
  onOpen: RunningWorkSummaryProps["onOpenWorkload"];
}) {
  const { t } = useTranslation();
  const label = workloadDisplayLabel(workload.title, workload.kind);
  const title = label.kind === "text" ? label.text : t(label.key, label.values ?? {});
  const kind = t(workloadKindLabelKey(workload.kind));
  const startNs = parseStrictRfc3339Timestamp(workload.started_at ?? undefined);
  const started = startNs === null ? null : Number(startNs / BigInt(1_000_000));
  const elapsed =
    started !== null && started <= now
      ? formatPromptDuration((now - started) / 1000, {
          s: t("task:durationUnitSeconds"),
          m: t("task:durationUnitMinutes"),
          h: t("task:durationUnitHours"),
        })
      : null;
  return (
    <div data-testid={`background-work-summary-item-${workload.work_id}`}>
      <button
        type="button"
        className="flex min-h-8 w-full min-w-0 cursor-pointer items-center gap-2.5 rounded-md px-2 text-left text-foreground hover:bg-muted focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
        onClick={() => onOpen(workload.work_id, workload.title)}
        aria-label={`${t("task:openBackgroundWork")} ${kind} ${workload.title || title}`}
        title={workload.title}
        data-testid={`background-work-open-button-${workload.work_id}`}
        data-workload-summary-action="true"
      >
        <span
          className="flex size-3.5 shrink-0 items-center justify-center text-muted-foreground"
          aria-hidden
        >
          <GridSpinner />
        </span>
        {workload.kind === "monitor" && <span className="text-muted-foreground">{kind}</span>}
        <span
          className="min-w-0 flex-1 truncate text-[13px]"
          data-testid={`background-work-summary-title-${workload.work_id}`}
        >
          {title}
        </span>
        {elapsed && <span className="shrink-0 tabular-nums text-muted-foreground">{elapsed}</span>}
      </button>
    </div>
  );
}
