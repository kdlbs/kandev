"use client";

import { SpriteFocusContext } from "./sprite-focus-context";
import { useRecoveryProgressClock } from "@/hooks/domains/session/use-recovery-progress-clock";
import { deriveRecoveryProgressFlow } from "@/lib/session-recovery-flow";
import { summaryForSession } from "@/lib/session-recovery-summary";
import { useContext, forwardRef, useCallback, useState } from "react";
import { IconBox, IconLoader2 } from "@tabler/icons-react";
import { Popover, PopoverContent, PopoverTrigger } from "@kandev/ui/popover";
import { Button } from "@kandev/ui/button";
import {
  Drawer,
  DrawerClose,
  DrawerContent,
  DrawerDescription,
  DrawerHeader,
  DrawerTitle,
  DrawerTrigger,
} from "@kandev/ui/drawer";

import { getExecutorStatusIcon } from "@/lib/executor-icons";
import { TaskResetEnvConfirmDialog } from "./task-reset-env-confirm-dialog";
import type { StatusTone } from "./executor-environment-status";
import { usePrepareSummary } from "@/hooks/domains/session/use-prepare-summary";
import { useRemoteExecutorStatus } from "@/hooks/domains/session/use-remote-executor-status";
import { spriteState, spriteLabels } from "@/hooks/domains/session/sprite-status";
import { useTaskEnvironment } from "@/hooks/domains/session/use-task-environment";
import { isPreparingPhase } from "@/lib/prepare/summarize";
import { useTouchDrawer } from "@/hooks/use-compact-task-chrome";
import { PrepareStatusSection } from "./executor-prepare-status";
import { ExecutorEnvironmentDisclosure } from "./executor-environment-disclosure";
import { useTranslation } from "react-i18next";
import { t } from "@/lib/i18n";
import { useAppStore } from "@/components/state-provider";
import { useResetGitSummary } from "@/hooks/domains/session/use-reset-git-summary";
import type { AppState } from "@/lib/state/store";
import type { TaskSession } from "@/lib/types/http";

type ExecutorSettingsButtonProps = {
  taskId?: string | null;
  sessionId?: string | null;
  disabled?: boolean;
  remoteExecutorType?: string | null;
};

function executorProfileLabel(state: AppState, session: TaskSession): string | null {
  const profileId = session.execution_profile_id ?? session.agent_profile_id;
  if (!profileId) return null;
  const profile = state.agentProfiles?.items?.find((candidate) => candidate.id === profileId);
  if (!profile?.label) return null;
  const parts = profile.label.split(" \u2022 ");
  return parts[1] ?? parts[0] ?? profile.label;
}

function executorSessionName(state: AppState, sessionId: string | null | undefined): string | null {
  const session = sessionId ? state.taskSessions.items[sessionId] : null;
  if (!session) return null;
  return session.name?.trim() || executorProfileLabel(state, session);
}

function useExecutorSessionName(sessionId: string | null | undefined): string | null {
  return useAppStore((state) => executorSessionName(state, sessionId));
}

function useExecutorResetAction(
  reset: ReturnType<typeof useTaskEnvironment>["reset"],
  close: () => void,
) {
  return useCallback(
    async (opts: { pushBranch: boolean }) => {
      const ok = await reset(opts);
      if (ok) close();
    },
    [close, reset],
  );
}

function spriteTone(state: ReturnType<typeof spriteState>): StatusTone {
  if (state === "running") return "running";
  if (state === "stopped") return "stopped";
  return state === "unknown" ? "neutral" : "warn";
}

function useSpriteStatus({ taskId, sessionId }: ExecutorSettingsButtonProps, enabled: boolean) {
  const { t } = useTranslation();
  const { status } = useRemoteExecutorStatus(
    { executorType: "sprites", taskId: taskId ?? "", sessionId: sessionId ?? "" },
    enabled,
  );
  const state = spriteState(status);
  return enabled ? { label: t(spriteLabels[state]), tone: spriteTone(state) } : null;
}

function useFocusProgress(sessionId: ExecutorSettingsButtonProps["sessionId"]) {
  const focus = useContext(SpriteFocusContext);
  const session = useAppStore((state) =>
    sessionId ? state.taskSessions.items[sessionId] : undefined,
  );
  const summary = session ? summaryForSession(session) : null;
  const { now, anchorMs } = useRecoveryProgressClock(session, summary);
  const flow = deriveRecoveryProgressFlow(summary, { now, progressStartedAt: anchorMs });
  if (flow.active)
    return {
      message: flow.showSpinner && flow.messageKey ? t(flow.messageKey) : null,
      retry: null,
    };
  if (!focus || focus.sessionId !== sessionId) return { message: null, retry: null };
  return {
    message: focus.phase === "waking" ? t("task:spriteWaking") : t("task:recoverySessionProgress"),
    retry: focus.phase === "pending" ? focus.retry : null,
  };
}

function FocusProgress({ progress }: { progress: ReturnType<typeof useFocusProgress> }) {
  if (!progress.message) return null;
  return (
    <div className="flex items-center justify-between gap-2 px-3 py-2 text-xs text-muted-foreground">
      {progress.message}
      {progress.retry && (
        <Button
          variant="outline"
          size="sm"
          className="pointer-coarse:min-h-11"
          onClick={() => void progress.retry?.()}
        >
          {t("task:retry")}
        </Button>
      )}
    </div>
  );
}

export function ExecutorSettingsButton({
  taskId,
  sessionId,
  disabled,
  remoteExecutorType,
}: ExecutorSettingsButtonProps) {
  const usesTouchDrawer = useTouchDrawer();
  const [open, setOpen] = useState(false);
  const [resetDialogOpen, setResetDialogOpen] = useState(false);
  const prepare = usePrepareSummary(sessionId ?? null);
  const isPreparing = isPreparingPhase(prepare.phase);
  const recoverySummary = useAppStore((state) =>
    sessionId ? (state.taskSessions.items[sessionId]?.recovery_summary ?? null) : null,
  );
  const sessionName = useExecutorSessionName(sessionId);
  const taskEnvironment = useTaskEnvironment(taskId, sessionId, open || isPreparing);
  const {
    env,
    container,
    ssh,
    pluginExecutor,
    remoteMetrics,
    kubernetes,
    kubernetesLoaded,
    kubernetesError,
    loading,
    refreshing,
    isResetting,
    refresh,
    status: environmentStatus,
  } = taskEnvironment;
  const spriteStatus = useSpriteStatus({ taskId, sessionId }, env?.executor_type === "sprites");
  const status = spriteStatus ?? environmentStatus;
  const hasWorktreePath = Boolean(env?.worktree_path);
  const gitSummary = useResetGitSummary(sessionId, resetDialogOpen);
  const closeDisclosure = useCallback(() => {
    setResetDialogOpen(false);
    setOpen(false);
  }, []);
  const handleReset = useExecutorResetAction(taskEnvironment.reset, closeDisclosure);

  const progress = useFocusProgress(sessionId);
  if (!taskId) return null;

  const executorType = env?.executor_type || remoteExecutorType || null;
  const ariaLabel = computeAriaLabel(isPreparing, status);
  const content = (
    <>
      <PrepareStatusSection summary={prepare} />
      <FocusProgress progress={progress} />
      <ExecutorEnvironmentDisclosure
        spriteStatus={spriteStatus}
        taskId={taskId}
        sessionId={sessionId}
        recoverySummary={recoverySummary}
        sessionName={sessionName}
        env={env}
        container={container}
        ssh={ssh}
        pluginExecutor={pluginExecutor}
        remoteMetrics={remoteMetrics}
        kubernetes={kubernetes}
        kubernetesLoaded={kubernetesLoaded}
        kubernetesError={kubernetesError}
        loading={loading}
        refreshing={refreshing}
        isResetting={isResetting}
        touch={usesTouchDrawer}
        onRefresh={refresh}
        onReset={() => setResetDialogOpen(true)}
      />
    </>
  );

  return (
    <>
      <span role="status" data-testid="executor-recovery-progress" className="sr-only">
        {progress.message}
      </span>
      <ExecutorDisclosureSurface
        touch={usesTouchDrawer}
        open={open}
        onOpenChange={setOpen}
        content={content}
        trigger={{
          ariaLabel,
          disabled,
          executorType,
          loading,
          preparing: isPreparing || !!progress.message,
          status,
        }}
        resetDialog={{
          open: resetDialogOpen,
          onOpenChange: setResetDialogOpen,
          hasWorktreePath,
          gitSummary,
          isResetting,
          onConfirm: handleReset,
        }}
      />
    </>
  );
}

type ExecutorDisclosureSurfaceProps = {
  touch: boolean;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  content: React.ReactNode;
  trigger: Omit<ExecutorTriggerProps, "expanded" | "touch">;
  resetDialog: React.ComponentProps<typeof TaskResetEnvConfirmDialog>;
};

function ExecutorDisclosureSurface({
  touch,
  open,
  onOpenChange,
  content,
  trigger,
  resetDialog,
}: ExecutorDisclosureSurfaceProps) {
  const { t } = useTranslation();
  if (touch) {
    return (
      <>
        <Drawer open={open} onOpenChange={onOpenChange}>
          <DrawerTrigger asChild>
            <ExecutorTrigger {...trigger} touch expanded={open} />
          </DrawerTrigger>
          <DrawerContent
            data-testid="executor-settings-drawer"
            className="max-h-[78dvh] overflow-hidden pb-[env(safe-area-inset-bottom)]"
          >
            <DrawerHeader className="flex flex-row items-center justify-between border-b px-4 py-3">
              <div className="min-w-0 text-left">
                <DrawerTitle className="text-sm">{t("task:executorSettings")}</DrawerTitle>
                <DrawerDescription className="truncate text-xs">
                  {trigger.status
                    ? t("task:environmentStateCurrent", { state: trigger.status.label })
                    : t("task:executorEnvironmentIsUnavailable")}
                </DrawerDescription>
              </div>
              <DrawerClose asChild>
                <Button variant="ghost" size="sm" className="min-h-12 cursor-pointer">
                  {t("common:close")}
                </Button>
              </DrawerClose>
            </DrawerHeader>
            <div className="min-h-0 overflow-y-auto overscroll-contain">{content}</div>
          </DrawerContent>
        </Drawer>
        <TaskResetEnvConfirmDialog {...resetDialog} />
      </>
    );
  }
  return (
    <>
      <Popover open={open} onOpenChange={onOpenChange}>
        <PopoverTrigger asChild>
          <ExecutorTrigger {...trigger} expanded={open} />
        </PopoverTrigger>
        <PopoverContent
          aria-label={t("task:executorSettings")}
          onOpenAutoFocus={(event) => {
            if (!(event.target instanceof HTMLElement)) return;
            event.preventDefault();
            event.target.focus();
          }}
          align="start"
          className="max-h-[70vh] w-[348px] max-w-[calc(100vw-2rem)] overflow-y-auto overscroll-contain rounded-xl border-border/80 p-0 text-sm shadow-xl"
          data-testid="executor-settings-popover"
        >
          {content}
        </PopoverContent>
      </Popover>
      <TaskResetEnvConfirmDialog {...resetDialog} />
    </>
  );
}

type ExecutorTriggerProps = {
  ariaLabel: string;
  disabled?: boolean;
  executorType: string | null;
  loading: boolean;
  preparing: boolean;
  status: { label: string; tone: StatusTone } | null;
  touch?: boolean;
  expanded: boolean;
} & Omit<React.ComponentPropsWithoutRef<typeof Button>, "children">;

const ExecutorTrigger = forwardRef<HTMLButtonElement, ExecutorTriggerProps>(
  function ExecutorTrigger(
    {
      ariaLabel,
      disabled,
      executorType,
      loading,
      preparing,
      status,
      touch = false,
      expanded,
      ...triggerProps
    },
    ref,
  ) {
    return (
      <Button
        {...triggerProps}
        ref={ref}
        type="button"
        variant="ghost"
        size="sm"
        disabled={disabled}
        aria-haspopup="dialog"
        aria-expanded={expanded}
        aria-label={ariaLabel}
        title={ariaLabel}
        data-testid="executor-settings-button"
        className={
          touch
            ? "relative h-12 w-12 cursor-pointer p-0 text-muted-foreground hover:text-foreground"
            : "relative h-7 cursor-pointer gap-1 px-1.5 text-muted-foreground hover:text-foreground"
        }
      >
        <ExecutorButtonIcon
          executorType={executorType}
          preparing={preparing}
          hasError={status?.tone === "error"}
        />
        {!preparing && <ExecutorStatusDot status={status} loading={loading} />}
      </Button>
    );
  },
);

function computeAriaLabel(
  preparing: boolean,
  status: { label: string; tone: StatusTone } | null,
): string {
  if (preparing) return t("task:executorSettingsPreparing");
  if (status) return t("task:executorSettingsWithStatus", { status: status.label });
  return t("task:executorSettings");
}

function ExecutorButtonIcon({
  executorType,
  preparing,
  hasError,
}: {
  executorType: string | null;
  preparing: boolean;
  hasError: boolean;
}) {
  if (preparing) {
    return (
      <IconLoader2
        className="h-4 w-4 animate-spin"
        data-testid="executor-settings-button-spinner"
      />
    );
  }
  if (!executorType) {
    return <IconBox className="h-4 w-4" data-testid="executor-status-box-icon" />;
  }
  const { Icon, testId } = getExecutorStatusIcon(executorType, hasError);
  return <Icon className="h-4 w-4" data-testid={testId} />;
}

const DOT_CLASSES: Record<StatusTone, string> = {
  running: "bg-green-500",
  stopped: "bg-zinc-500",
  warn: "bg-amber-500",
  error: "bg-red-500",
  neutral: "bg-muted-foreground",
};

function ExecutorStatusDot({
  status,
  loading,
}: {
  status: { label: string; tone: StatusTone } | null;
  loading: boolean;
}) {
  const { t } = useTranslation();
  const tone = status?.tone ?? "neutral";
  const label = status?.label ?? "not created";
  return (
    <span
      aria-hidden="true"
      title={t("task:environment", { label })}
      data-testid="executor-status-indicator"
      className={`absolute right-1 top-1 h-2.5 w-2.5 rounded-full border border-background ${DOT_CLASSES[tone]} ${
        loading && !status ? "animate-pulse" : ""
      }`}
    />
  );
}
