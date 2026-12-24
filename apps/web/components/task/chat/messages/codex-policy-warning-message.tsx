"use client";

import type { ReactElement, ReactNode } from "react";
import { IconAlertTriangle } from "@tabler/icons-react";
import { MemoizedMarkdown } from "@/components/shared/memoized-markdown";
import { CODEX_CYBERSECURITY_POLICY_NOTICE } from "@/lib/codex-policy-warning";
import { cn } from "@/lib/utils";

/**
 * One accessible warning for the exact Codex policy notice paired with its
 * retained foreground failure. The provider notice renders through the shared
 * safe Markdown link renderer; actions remain the existing failed-turn controls.
 */
export function CodexPolicyWarningMessage({
  isHistorical,
  actionControls,
  details,
  feedback,
  taskId,
}: {
  isHistorical: boolean;
  actionControls: ReactNode;
  details: ReactNode;
  feedback: ReactNode;
  taskId?: string;
}): ReactElement {
  return (
    <div className="w-full" data-testid="session-recovery-action-message">
      <div
        role="alert"
        data-testid="codex-policy-warning"
        className={cn(
          "flex min-w-0 items-start gap-3 rounded-md border px-2 py-1.5 -mx-2",
          isHistorical ? "border-border/60" : "border-warning/40 bg-warning/5",
        )}
      >
        <div className="mt-0.5 flex-shrink-0">
          <IconAlertTriangle
            className={cn("h-4 w-4", isHistorical ? "text-muted-foreground/60" : "text-warning")}
            aria-hidden="true"
          />
        </div>
        <div className="min-w-0 flex-1 pt-0.5">
          <div
            className={cn(
              "markdown-body min-w-0 max-w-none text-xs leading-relaxed wrap-anywhere [&_a]:break-all [&_p]:my-0",
              isHistorical ? "text-muted-foreground" : "text-foreground",
            )}
          >
            <MemoizedMarkdown content={CODEX_CYBERSECURITY_POLICY_NOTICE} taskId={taskId} />
          </div>
          {feedback}
          {actionControls}
          {details}
        </div>
      </div>
    </div>
  );
}
