"use client";

import { useTranslation } from "react-i18next";
import type { WorkloadRunObservation } from "@/lib/types/background-work";
import { WorkloadActivity } from "./workload-activity";
import { WorkloadCommandCopy } from "./workload-command-copy";
import { workloadOutputUnavailableKey } from "./presentation";

export function WorkloadOutputViewer({
  sessionId,
  workload,
  displayOutput,
  outputEndRef,
  unreportedProcessGroup,
  touchTargets,
}: {
  sessionId: string;
  workload: WorkloadRunObservation;
  displayOutput: string;
  outputEndRef: React.RefObject<HTMLDivElement | null>;
  unreportedProcessGroup: boolean;
  touchTargets: boolean;
}) {
  const { t } = useTranslation();
  const unavailableKey = workloadOutputUnavailableKey(workload);
  return (
    <div
      className="min-h-0 flex-1 overflow-y-auto overflow-x-hidden"
      data-testid="background-work-detail-scroll"
    >
      {workload.kind === "shell" ? (
        <WorkloadCommandCopy
          command={workload.command}
          title={workload.title}
          runId={workload.run_id}
          variant="desktop"
        />
      ) : (
        <div className="border-b border-border bg-background p-3">
          <p
            className="whitespace-pre-wrap break-words font-mono text-[11px] text-foreground [overflow-wrap:anywhere]"
            data-testid="background-work-detail-command"
          >
            {workload.title}
          </p>
        </div>
      )}
      <WorkloadActivity sessionId={sessionId} workload={workload} touchTargets={touchTargets} />
      <div className="bg-black/95 p-3 font-mono text-xs text-green-400">
        {workload.output_truncated && (
          <div className="mb-2 text-[10px] text-amber-400">
            [{t("task:earlierOutputTruncated")}]
          </div>
        )}
        <pre className="whitespace-pre-wrap break-all">
          {displayOutput ||
            t(unreportedProcessGroup ? "task:turnProcessGroupUnreported" : unavailableKey)}
        </pre>
        <div ref={outputEndRef} />
      </div>
    </div>
  );
}
