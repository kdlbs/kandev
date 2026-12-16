"use client";

import { useTranslation } from "react-i18next";
import type { RecoveryEstimate } from "@/lib/types/http";
import {
  recoveryCancellationText,
  recoveryEstimateButtonLabel,
  recoveryEstimateOutputText,
  recoveryOfflineLimitText,
  recoveryWorkspaceLifetimeText,
} from "@/lib/recovery-display";
import { RecoveryDetailsControl } from "./recovery-details-control";

export function ExecutorRecoveryEstimate({
  profileName,
  estimate,
}: {
  profileName: string;
  estimate?: RecoveryEstimate | null;
}) {
  const { t } = useTranslation();
  const workspace = recoveryWorkspaceLifetimeText(estimate?.workspace_lifetime, t);
  const output = recoveryEstimateOutputText(estimate?.output_recovery, t);
  const limit = recoveryOfflineLimitText(estimate?.offline_budget_minutes, t);
  const cancellation = recoveryCancellationText(estimate?.offline_cancellation, t);
  return (
    <div
      className="mt-1.5 min-w-0 space-y-1 text-[11px] text-muted-foreground"
      data-testid="executor-recovery-estimate"
    >
      <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-0.5">
        <span className="min-w-0 break-words">{workspace}</span>
        <span className="min-w-0 break-words">{output}</span>
        <RecoveryDetailsControl
          testId="executor-recovery-estimate-details"
          panelTestId="executor-recovery-estimate-details-panel"
          title={t("task:recoveryDetailsTitle")}
          label={recoveryEstimateButtonLabel(profileName, t)}
        >
          <dl className="grid min-w-0 gap-2 text-xs">
            <div className="grid min-w-0 gap-0.5">
              <dt className="text-muted-foreground">{t("task:recoveryFieldWorkspace")}</dt>
              <dd className="min-w-0 break-words [overflow-wrap:anywhere]">{workspace}</dd>
            </div>
            <div className="grid min-w-0 gap-0.5">
              <dt className="text-muted-foreground">{t("task:recoveryFieldOutput")}</dt>
              <dd className="min-w-0 break-words [overflow-wrap:anywhere]">{output}</dd>
            </div>
            <div className="grid min-w-0 gap-0.5">
              <dt className="text-muted-foreground">{t("task:recoveryFieldOfflineLimit")}</dt>
              <dd className="min-w-0 break-words [overflow-wrap:anywhere]">{limit}</dd>
            </div>
            <div className="grid min-w-0 gap-0.5">
              <dt className="text-muted-foreground">{t("task:recoveryFieldCancellation")}</dt>
              <dd className="min-w-0 break-words [overflow-wrap:anywhere]">{cancellation}</dd>
            </div>
          </dl>
        </RecoveryDetailsControl>
      </div>
      <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-0.5">
        <span className="min-w-0 break-words">{limit}</span>
        <span className="min-w-0 break-words">{cancellation}</span>
      </div>
    </div>
  );
}
