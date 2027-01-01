"use client";

import { useState } from "react";
import { useTranslation } from "react-i18next";
import { stripAnsi } from "@/lib/utils/ansi";
import type { PrepareStepInfo } from "@/lib/state/slices/session-runtime/types";

export function StepDetails({
  step,
  blockCommand,
}: {
  step: PrepareStepInfo;
  blockCommand?: string;
}) {
  return (
    <div className="border-muted-foreground/20 mt-1 ml-0.5 border-l pl-3">
      {blockCommand && (
        <pre className="bg-muted/50 text-muted-foreground/60 mb-1 max-h-24 overflow-auto rounded px-2 py-1 font-mono text-[10px] whitespace-pre-wrap">
          {blockCommand}
        </pre>
      )}
      {step.output && (
        <pre className="text-muted-foreground/60 max-h-48 max-w-full overflow-y-auto whitespace-pre-wrap break-words text-xs">
          {stripAnsi(step.output)}
        </pre>
      )}
    </div>
  );
}

function StepWarning({ warning, warningDetail }: { warning: string; warningDetail?: string }) {
  const { t } = useTranslation();
  const [detailExpanded, setDetailExpanded] = useState(false);
  return (
    <div data-testid="prepare-warning-banner">
      <span className="text-amber-500 mt-0.5 block text-xs">{warning}</span>
      {warningDetail && (
        <>
          <button
            type="button"
            className="phone-hit-area text-amber-500/70 hover:text-amber-500 mt-0.5 flex w-fit cursor-pointer items-center gap-0.5 text-xs"
            onClick={() => setDetailExpanded(!detailExpanded)}
          >
            {t("task:details")}
          </button>
          {detailExpanded && (
            <pre className="text-amber-500/60 mt-0.5 max-w-full whitespace-pre-wrap break-words text-xs">
              {stripAnsi(warningDetail)}
            </pre>
          )}
        </>
      )}
    </div>
  );
}

export function StepMessages({ step }: { step: PrepareStepInfo }) {
  const { t } = useTranslation();
  const remoteHelperDownload = step.kind === "remote_helper_download";
  return (
    <>
      {step.warning && <StepWarning warning={step.warning} warningDetail={step.warningDetail} />}
      {remoteHelperDownload && step.status === "failed" && (
        <span className="text-muted-foreground mt-0.5 block text-xs">
          {t("task:remoteHelperDownloadRecovery")}
        </span>
      )}
      {step.error && (
        <pre className="text-destructive mt-0.5 max-w-full whitespace-pre-wrap break-words text-xs">
          {stripAnsi(step.error)}
        </pre>
      )}
    </>
  );
}
