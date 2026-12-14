"use client";

import { useCallback, useState } from "react";
import { useTranslation } from "react-i18next";
import { IconInfoCircle } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { useAppStore } from "@/components/state-provider";
import { useTaskEnvironment } from "@/hooks/domains/session/use-task-environment";
import { isEnvironmentApplyPending } from "@/lib/state/slices/ui/environment-apply-actions";
import { isTerminalSessionState } from "@/lib/ws/handlers/session-selection";
import { TaskResetEnvConfirmDialog } from "../task-reset-env-confirm-dialog";

type ApplyNoticeProps = {
  sessionId: string;
  taskId: string | null;
  taskEnvironmentId: string | null;
};

function useApplyPending(sessionId: string, taskEnvironmentId: string | null) {
  const entry = useAppStore((state) => state.environmentApplyPending[sessionId]);
  const sessionState = useAppStore((state) => state.taskSessions.items[sessionId]?.state);
  return isEnvironmentApplyPending(entry, taskEnvironmentId, !isTerminalSessionState(sessionState));
}

/** Persistent notice after a saved secret or binding change, with the reset action. */
export function EnvironmentApplyNotice({ sessionId, taskId, taskEnvironmentId }: ApplyNoticeProps) {
  const { t } = useTranslation();
  const pending = useApplyPending(sessionId, taskEnvironmentId);
  const dismiss = useAppStore((state) => state.dismissEnvironmentApplyPending);
  const [resetOpen, setResetOpen] = useState(false);
  const { env, isResetting, reset } = useTaskEnvironment(taskId, sessionId, resetOpen);
  const handleReset = useCallback(
    async (opts: { pushBranch: boolean }) => {
      if (await reset(opts)) {
        setResetOpen(false);
        dismiss(sessionId);
      }
    },
    [dismiss, reset, sessionId],
  );
  if (!pending) return null;
  return (
    <div
      className="mx-3 my-2 space-y-2 rounded-md border border-amber-500/40 bg-amber-500/10 px-2 py-2 text-xs"
      role="status"
      data-testid="env-apply-notice"
    >
      <div className="flex items-start gap-2">
        <IconInfoCircle className="mt-0.5 size-3.5 shrink-0" aria-hidden />
        <div className="space-y-1">
          <p className="font-medium">{t("task:envPanelApplyNotice")}</p>
          <p className="text-muted-foreground">{t("task:envPanelApplyResetWarning")}</p>
        </div>
      </div>
      <div className="flex flex-wrap justify-end gap-2">
        <Button type="button" variant="ghost" size="sm" onClick={() => dismiss(sessionId)}>
          {t("task:envPanelDismiss")}
        </Button>
        <Button
          type="button"
          variant="outline"
          size="sm"
          onClick={() => setResetOpen(true)}
          data-testid="env-apply-reset"
        >
          {t("task:envPanelResetEnvironment")}
        </Button>
      </div>
      <TaskResetEnvConfirmDialog
        open={resetOpen}
        onOpenChange={setResetOpen}
        hasWorktreePath={Boolean(env?.worktree_path)}
        isResetting={isResetting}
        onConfirm={(opts) => void handleReset(opts)}
      />
    </div>
  );
}
