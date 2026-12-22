"use client";

import { useCallback, useState } from "react";
import { useTranslation } from "react-i18next";
import { IconAlertTriangle, IconLoader2 } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { cn } from "@/lib/utils";
import { useAppStore } from "@/components/state-provider";
import { useSessionRestart } from "@/hooks/domains/session/use-session-restart";
import { useEnvironmentReset } from "@/hooks/domains/session/use-task-environment";
import { TaskResetEnvConfirmDialog } from "@/components/task/task-reset-env-confirm-dialog";

type ReloadFix = "restart" | "reset";

const FIX_BY_REASON: Record<string, ReloadFix> = {
  mcp_applied: "restart",
  cannot_restore: "reset",
  passthrough: "reset",
  unsupported_executor: "reset",
};

/** Reasons a session cannot reload in place, keyed by eligibility code. */
export const UNAVAILABLE_KEYS: Record<string, string> = {
  not_running: "task:envReloadUnavailableNotRunning",
  passthrough: "task:envReloadUnavailablePassthrough",
  unsupported_executor: "task:envReloadUnavailableUnsupportedExecutor",
  cannot_restore: "task:envReloadUnavailableCannotRestore",
  mcp_applied: "task:envReloadUnavailableMcpApplied",
};

/** Localization key for why a session cannot reload in place. */
export function environmentReloadUnavailableKey(reason: string): string {
  return UNAVAILABLE_KEYS[reason] ?? UNAVAILABLE_KEYS.not_running;
}

/** The action that applies the new values when reload is unavailable, if one exists. */
export function environmentReloadFix(reason: string): ReloadFix | undefined {
  return FIX_BY_REASON[reason];
}

const FIX_BUTTON_CLASS =
  "min-h-7 cursor-pointer gap-1.5 px-2 max-md:min-h-11 max-md:w-full pointer-coarse:min-h-11";

function RestartAgentButton({ sessionId, testId }: { sessionId: string; testId: string }) {
  const { t } = useTranslation();
  const taskId = useAppStore((state) => state.taskSessions.items[sessionId]?.task_id ?? null);
  const { restart, isRestarting } = useSessionRestart(sessionId, taskId);
  return (
    <Button
      type="button"
      variant="outline"
      size="sm"
      className={FIX_BUTTON_CLASS}
      disabled={isRestarting}
      aria-busy={isRestarting}
      data-testid={testId}
      data-fix="restart"
      onClick={() => void restart()}
    >
      {isRestarting && <IconLoader2 className="size-3.5 animate-spin" aria-hidden />}
      {t(isRestarting ? "task:envReloadFixRestarting" : "task:envReloadFixRestart")}
    </Button>
  );
}

const noop = () => {};

function ResetEnvironmentButton({ sessionId, testId }: { sessionId: string; testId: string }) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const session = useAppStore((state) => state.taskSessions.items[sessionId]);
  const { reset, isResetting } = useEnvironmentReset(session?.task_id, noop);
  const confirm = useCallback(
    async (opts: { pushBranch: boolean }) => {
      if (await reset(opts)) setOpen(false);
    },
    [reset],
  );
  return (
    <>
      <Button
        type="button"
        variant="outline"
        size="sm"
        className={FIX_BUTTON_CLASS}
        disabled={isResetting || !session?.task_id}
        data-testid={testId}
        data-fix="reset"
        onClick={() => setOpen(true)}
      >
        {t("task:envReloadFixReset")}
      </Button>
      <TaskResetEnvConfirmDialog
        open={open}
        onOpenChange={setOpen}
        hasWorktreePath={Boolean(session?.worktree_path)}
        isResetting={isResetting}
        onConfirm={(opts) => void confirm(opts)}
      />
    </>
  );
}

/** The action for an unavailable reload: Restart agent, Reset environment, or nothing. */
export function EnvironmentReloadFixButton({
  sessionId,
  reason,
  testId,
}: {
  sessionId: string;
  reason: string;
  testId: string;
}) {
  const fix = environmentReloadFix(reason);
  if (fix === "restart") return <RestartAgentButton sessionId={sessionId} testId={testId} />;
  if (fix === "reset") return <ResetEnvironmentButton sessionId={sessionId} testId={testId} />;
  return null;
}

/** States why reload is unavailable with the same weight as the action it replaces. */
export function EnvironmentReloadUnavailableReason({
  reason,
  testId,
  className,
}: {
  reason: string;
  testId: string;
  className?: string;
}) {
  const { t } = useTranslation();
  return (
    <p
      className={cn("flex min-w-0 flex-1 gap-1.5 font-medium text-foreground", className)}
      data-testid={testId}
      data-reason={reason}
    >
      <IconAlertTriangle className="mt-0.5 size-3.5 shrink-0 text-warning" aria-hidden />
      <span className="min-w-0">{t(environmentReloadUnavailableKey(reason))}</span>
    </p>
  );
}
