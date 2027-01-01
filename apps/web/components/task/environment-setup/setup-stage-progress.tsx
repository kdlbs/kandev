"use client";

import { useTranslation } from "react-i18next";
import { IconAlertTriangle, IconCheck, IconCircleDashed, IconLoader2 } from "@tabler/icons-react";
import { cn } from "@/lib/utils";

export type SetupStage = "agent" | "review" | "check" | "saved";

const STAGES: Array<{ key: SetupStage; labelKey: string }> = [
  { key: "agent", labelKey: "task:environmentSetupStageAgent" },
  { key: "review", labelKey: "task:environmentSetupStageReview" },
  { key: "check", labelKey: "task:environmentSetupStageCheck" },
  { key: "saved", labelKey: "task:environmentSetupStageSaved" },
];

function stageDotState(done: boolean, current: boolean): "done" | "current" | "upcoming" {
  if (done) return "done";
  if (current) return "current";
  return "upcoming";
}

function StageDot({ state, failed }: { state: "done" | "current" | "upcoming"; failed?: boolean }) {
  if (state === "done") return <IconCheck className="size-3.5 shrink-0 text-emerald-600" />;
  if (state === "current" && failed) {
    return <IconAlertTriangle className="size-3.5 shrink-0 text-amber-600" />;
  }
  if (state === "current") {
    return <IconLoader2 className="size-3.5 shrink-0 animate-spin text-primary" />;
  }
  return <IconCircleDashed className="size-3.5 shrink-0 text-muted-foreground" />;
}

export function SetupStageProgress({
  stage,
  failed = false,
}: {
  stage: SetupStage;
  /** Marks the current stage as failed. */
  failed?: boolean;
}) {
  const { t } = useTranslation();
  const activeIndex = STAGES.findIndex((item) => item.key === stage);
  return (
    <ol
      className="flex min-w-0 flex-nowrap items-center gap-x-1.5 gap-y-1 text-[10px] text-muted-foreground sm:gap-x-2 sm:text-[11px]"
      aria-label={t("task:environmentSetupStagesLabel")}
      data-testid="environment-setup-stage-progress"
    >
      {STAGES.map((item, index) => {
        const done = index < activeIndex || stage === "saved";
        const current = index === activeIndex && stage !== "saved";
        const dotState = stageDotState(done, current);
        return (
          <li key={item.key} className="flex min-w-0 items-center gap-1 sm:gap-1.5">
            {index > 0 && (
              <span className="hidden h-px w-3 shrink-0 bg-border sm:block" aria-hidden="true" />
            )}
            <StageDot state={dotState} failed={failed} />
            <span
              className={cn("whitespace-nowrap", current && "font-medium text-foreground")}
              aria-current={current ? "step" : undefined}
            >
              {t(item.labelKey)}
            </span>
          </li>
        );
      })}
    </ol>
  );
}
