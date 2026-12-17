"use client";

import { useTranslation } from "react-i18next";
import type { RecoveryEstimate } from "@/lib/types/http";
import { recoveryEstimateOutputText, recoveryWorkspaceLifetimeText } from "@/lib/recovery-display";

export function ExecutorRecoveryEstimate({ estimate }: { estimate?: RecoveryEstimate | null }) {
  const { t } = useTranslation();
  const workspace = recoveryWorkspaceLifetimeText(estimate?.workspace_lifetime, t);
  const output = recoveryEstimateOutputText(estimate?.output_recovery, t);
  return (
    <div
      className="mt-1.5 min-w-0 space-y-1 text-[11px] text-muted-foreground"
      data-testid="executor-recovery-estimate"
    >
      <p className="min-w-0 break-words [overflow-wrap:anywhere]">{workspace}</p>
      <p className="min-w-0 break-words [overflow-wrap:anywhere]">{output}</p>
    </div>
  );
}
