"use client";

import { IconChevronRight, IconX } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { useTranslation } from "react-i18next";
import type { WorkloadRunObservation } from "@/lib/types/background-work";
import { cn } from "@/lib/utils";
import { workloadDisplayLabel, workloadKindLabelKey } from "./presentation";

type RunningWorkSummaryProps = {
  workloads: WorkloadRunObservation[];
  onOpenWorkload: (workId: string, title: string) => void;
  onOpenAll: () => void;
  onClose?: () => void;
  drawer?: boolean;
};

/**
 * Composer summary for accepted workloads. Membership is the running subset
 * only; terminal, waiting, and unknown records stay in the overview history.
 */
export function RunningWorkSummary({
  workloads,
  onOpenWorkload,
  onOpenAll,
  onClose,
  drawer = false,
}: RunningWorkSummaryProps) {
  const { t } = useTranslation();
  return (
    <div
      data-testid="background-work-summary-list"
      className={cn("flex min-w-0 flex-col gap-2", drawer && "min-h-0 overflow-y-auto p-3")}
      data-vaul-no-drag={drawer ? true : undefined}
    >
      <div className="flex min-w-0 items-center justify-between gap-2 border-b border-border pb-2">
        <span className="min-w-0 truncate text-xs font-semibold text-foreground">
          {t("task:backgroundRunningTitle", { count: workloads.length })}
        </span>
        {onClose && (
          <Button
            type="button"
            variant="ghost"
            size="icon-sm"
            onClick={onClose}
            aria-label={t("task:backgroundWorkClose")}
            className={cn("shrink-0 cursor-pointer", drawer && "min-h-11 min-w-11")}
            data-testid="background-work-summary-close"
          >
            <IconX aria-hidden="true" />
          </Button>
        )}
      </div>
      <div className="flex max-h-56 min-w-0 flex-col gap-1.5 overflow-y-auto">
        {workloads.map((workload) => {
          const label = workloadDisplayLabel(workload.title, workload.kind);
          const displayTitle =
            label.kind === "text" ? label.text : t(label.key, label.values ?? {});
          const kind = t(workloadKindLabelKey(workload.kind));

          return (
            <div
              key={workload.work_id}
              data-testid={`background-work-summary-item-${workload.work_id}`}
            >
              <Button
                type="button"
                variant="ghost"
                size="sm"
                className={cn(
                  "h-auto min-h-8 w-full min-w-0 cursor-pointer justify-start gap-2 rounded border border-border/60 bg-muted/30 px-2 py-2 text-left text-xs hover:bg-muted/60",
                  drawer && "min-h-11",
                )}
                onClick={() => onOpenWorkload(workload.work_id, workload.title)}
                aria-label={`${t("task:openBackgroundWork")} ${kind} ${workload.title}`}
                title={workload.title}
                data-testid={`background-work-open-button-${workload.work_id}`}
                data-workload-summary-action="true"
              >
                <span
                  className="shrink-0 rounded border border-border/70 bg-background/70 px-1.5 py-0.5 text-[10px] font-medium text-muted-foreground"
                  aria-hidden="true"
                >
                  {kind}
                </span>
                <span
                  className="min-w-0 flex-1 truncate font-medium text-foreground"
                  data-testid={`background-work-summary-title-${workload.work_id}`}
                >
                  {displayTitle}
                </span>
                <IconChevronRight
                  className="h-4 w-4 shrink-0 text-muted-foreground"
                  aria-hidden="true"
                />
              </Button>
            </div>
          );
        })}
      </div>
      <div className="pt-1">
        <Button
          type="button"
          variant="outline"
          size="sm"
          className={cn("w-full cursor-pointer justify-center text-xs", drawer && "min-h-11")}
          onClick={onOpenAll}
          data-testid="background-work-view-all-button"
        >
          {t("task:viewAllBackgroundWork")}
        </Button>
      </div>
    </div>
  );
}
