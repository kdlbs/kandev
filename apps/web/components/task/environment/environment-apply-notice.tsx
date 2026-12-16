"use client";

import { useCallback, useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { IconHourglass, IconRestore, IconX } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { useAppStore } from "@/components/state-provider";
import { useTaskEnvironment } from "@/hooks/domains/session/use-task-environment";
import { isEnvironmentApplyPending } from "@/lib/state/slices/ui/environment-apply-actions";
import type { TaskEnvironmentKeyChange } from "@/lib/types/task-environment";
import { isTerminalSessionState } from "@/lib/ws/handlers/session-selection";
import { TaskResetEnvConfirmDialog } from "../task-reset-env-confirm-dialog";
import {
  applyNoticeMode,
  isDismissalStale,
  pendingSignature,
  type ApplyNoticeMode,
  type PendingState,
} from "./environment-pending";
import { IconAction } from "./environment-row-actions";

type ApplyNoticeProps = {
  sessionId: string;
  taskId: string | null;
  taskEnvironmentId: string | null;
  pending: PendingState;
  /** Re-reads the sources after a successful reset, which clears the launch record. */
  onReset: () => void;
};

function useNoticeMode(
  sessionId: string,
  taskEnvironmentId: string | null,
  pending: PendingState,
): ApplyNoticeMode {
  const entry = useAppStore((state) => state.environmentApplyPending[sessionId]);
  const dismissed = useAppStore((state) => state.environmentApplyDismissed[sessionId]);
  const sessionState = useAppStore((state) => state.taskSessions.items[sessionId]?.state);
  const clearDismissal = useAppStore((state) => state.clearEnvironmentApplyDismissal);
  const stale = isDismissalStale(pending, dismissed);
  useEffect(() => {
    if (stale) clearDismissal(sessionId);
  }, [clearDismissal, sessionId, stale]);
  const fallback = isEnvironmentApplyPending(
    entry,
    taskEnvironmentId,
    !isTerminalSessionState(sessionState),
  );
  return applyNoticeMode(pending, dismissed, fallback);
}

function PendingKeyList({ keys }: { keys: TaskEnvironmentKeyChange[] }) {
  const { t } = useTranslation();
  return (
    <p>
      <span className="font-semibold">
        {t("task:envPanelPendingNotice", { count: keys.length })}
      </span>{" "}
      {keys.map((key, index) => (
        <span key={key.key}>
          {index > 0 && ", "}
          <code className="font-mono text-[11.5px]" data-testid="env-apply-notice-key">
            {key.key}
          </code>
          {key.change === "removed" && ` ${t("task:envPanelPendingRemoved")}`}
        </span>
      ))}
    </p>
  );
}

/**
 * The only outlined element of the panel: which keys the running session lacks,
 * and the single Reset environment action.
 */
export function EnvironmentApplyNotice({
  sessionId,
  taskId,
  taskEnvironmentId,
  pending,
  onReset,
}: ApplyNoticeProps) {
  const { t } = useTranslation();
  const mode = useNoticeMode(sessionId, taskEnvironmentId, pending);
  const dismissFallback = useAppStore((state) => state.dismissEnvironmentApplyPending);
  const dismissKeys = useAppStore((state) => state.dismissEnvironmentApplyKeys);
  const [resetOpen, setResetOpen] = useState(false);
  const { env, isResetting, reset } = useTaskEnvironment(taskId, sessionId, resetOpen);
  const handleReset = useCallback(
    async (opts: { pushBranch: boolean }) => {
      if (await reset(opts)) {
        setResetOpen(false);
        dismissFallback(sessionId);
        onReset();
      }
    },
    [dismissFallback, onReset, reset, sessionId],
  );
  if (mode.kind === "none") return null;
  if (mode.kind === "fresh") {
    return (
      <p
        className="px-3 py-2 text-xs text-muted-foreground"
        role="status"
        data-testid="env-fresh-environment"
      >
        {t("task:envPanelFreshEnvironment")}
      </p>
    );
  }
  const dismiss = () => {
    if (mode.kind === "keys") dismissKeys(sessionId, pendingSignature(mode.keys));
    else dismissFallback(sessionId);
  };
  return (
    <div
      className="mx-2 mt-2 mb-1 space-y-1.5 rounded-md border border-warning/40 bg-warning/9 py-2 pr-1 pl-2.5 text-xs leading-relaxed"
      role="status"
      data-testid="env-apply-notice"
    >
      <div className="flex gap-2">
        <IconHourglass className="mt-0.5 size-3.5 shrink-0 text-warning" aria-hidden />
        <div className="min-w-0 flex-1 space-y-1">
          {mode.kind === "keys" ? (
            <PendingKeyList keys={mode.keys} />
          ) : (
            <p className="font-semibold">{t("task:envPanelApplyNotice")}</p>
          )}
          <p className="text-muted-foreground">{t("task:envPanelApplyResetWarning")}</p>
        </div>
        <IconAction label={t("task:envPanelDismiss")} onClick={dismiss} testId="env-apply-dismiss">
          <IconX aria-hidden />
        </IconAction>
      </div>
      <div className="flex justify-end pr-1">
        <Button
          type="button"
          variant="outline"
          size="sm"
          onClick={() => setResetOpen(true)}
          className="pointer-coarse:min-h-11"
          data-testid="env-apply-reset"
        >
          <IconRestore aria-hidden />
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
