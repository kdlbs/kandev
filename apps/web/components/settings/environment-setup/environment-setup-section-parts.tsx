"use client";

import { useTranslation } from "react-i18next";
import Link from "@/components/routing/app-link";
import { linkToTask } from "@/lib/links";
import { Badge } from "@kandev/ui/badge";
import { Button } from "@kandev/ui/button";
import { IconChevronDown, IconHistory, IconPlayerStop, IconRefresh } from "@tabler/icons-react";
import { formatRelative } from "@/lib/i18n/formats";
import type {
  EnvironmentSetupRevision,
  EnvironmentSetupRun,
} from "@/lib/api/domains/environment-setup-api";
import type { SetupStage } from "@/components/task/environment-setup/setup-stage-progress";
import { SetupStageProgress } from "@/components/task/environment-setup/setup-stage-progress";

export function OnboardingSteps() {
  const { t } = useTranslation();
  const steps = [
    {
      number: "1",
      title: t("executors:environmentSetupStepChooseRepositories"),
      desc: t("executors:environmentSetupStepChooseRepositoriesDesc"),
    },
    {
      number: "2",
      title: t("executors:environmentSetupStepAgentPrepares"),
      desc: t("executors:environmentSetupStepAgentPreparesDesc"),
    },
    {
      number: "3",
      title: t("executors:environmentSetupStepYouApprove"),
      desc: t("executors:environmentSetupStepYouApproveDesc"),
    },
  ];
  return (
    <div className="flex min-w-0 flex-col gap-3 rounded-md border border-border/70 p-3 sm:flex-row sm:gap-6">
      {steps.map((step) => (
        <div key={step.number} className="flex min-w-0 gap-2">
          <span className="flex size-5 shrink-0 items-center justify-center rounded-full bg-muted text-[10px] font-medium">
            {step.number}
          </span>
          <div className="min-w-0">
            <div className="text-xs font-medium">{step.title}</div>
            <div className="text-[11px] text-muted-foreground">{step.desc}</div>
          </div>
        </div>
      ))}
    </div>
  );
}

function OpenSetupTaskButton({ taskId }: { taskId: string }) {
  const { t } = useTranslation();
  return (
    <Button asChild size="sm" variant="outline" className="cursor-pointer max-md:min-h-11">
      <Link href={linkToTask(taskId)} data-testid="environment-setup-open-run-task">
        {t("executors:environmentSetupOpenSetupTask")}
      </Link>
    </Button>
  );
}

export function ActiveRunNotice({
  run,
  onCancel,
  cancelling,
}: {
  run: EnvironmentSetupRun;
  onCancel: (runId: string) => void;
  cancelling: boolean;
}) {
  const { t } = useTranslation();
  return (
    <div
      className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-primary/30 bg-primary/5 p-2.5 text-xs"
      data-testid="environment-setup-active-run"
    >
      <div className="min-w-0">
        <div className="font-medium">
          {run.status === "starting"
            ? t("task:agentIsStarting")
            : t("executors:environmentSetupAgentWorking")}
        </div>
        {run.status === "active" && (
          <p className="text-[11px] text-muted-foreground">
            {t("executors:environmentSetupAgentWorkingDescription")}
          </p>
        )}
      </div>
      <div className="flex flex-wrap gap-2">
        <OpenSetupTaskButton taskId={run.task_id} />
        <Button
          type="button"
          size="sm"
          variant="outline"
          className="cursor-pointer max-md:min-h-11"
          disabled={cancelling}
          onClick={() => onCancel(run.id)}
        >
          <IconPlayerStop className="mr-1 size-3.5" />
          {t("executors:environmentSetupStopSetup")}
        </Button>
      </div>
    </div>
  );
}

export function SetupRunIssueNotice({
  run,
  mode,
  busy,
  onRetry,
}: {
  run: EnvironmentSetupRun;
  mode: "launch" | "cleanup";
  busy: boolean;
  onRetry: (runId: string) => void;
}) {
  const { t } = useTranslation();
  const launchFailed = mode === "launch" && run.status === "failed";
  const cleanupFailed = mode === "cleanup" && Boolean(run.cleanup_error);
  if (!launchFailed && !cleanupFailed) return null;
  return (
    <div
      className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-destructive/30 bg-destructive/5 p-2.5 text-xs"
      role="alert"
      data-testid={
        launchFailed ? "environment-setup-run-launch-error" : "environment-setup-run-cleanup-error"
      }
    >
      <p className="min-w-0 flex-1 basis-60 break-words text-destructive">
        {launchFailed
          ? t("executors:environmentSetupRunLaunchFailed", { message: run.error_message ?? "" })
          : t("executors:environmentSetupRunCleanupFailed")}
      </p>
      <div className="flex flex-wrap gap-2">
        {launchFailed && run.task_id && <OpenSetupTaskButton taskId={run.task_id} />}
        <Button
          type="button"
          size="sm"
          variant="outline"
          className="cursor-pointer max-md:min-h-11"
          disabled={busy}
          onClick={() => onRetry(run.id)}
          data-testid={
            launchFailed ? "environment-setup-run-retry" : "environment-setup-run-retry-cleanup"
          }
        >
          <IconRefresh className="mr-1 size-3.5" />
          {t(
            launchFailed
              ? "executors:environmentSetupRetryRun"
              : "executors:environmentSetupRetryRunCleanup",
          )}
        </Button>
      </div>
    </div>
  );
}

export function HistoryPanel({
  revisions,
  onStartFrom,
  busy,
  startBlocked = false,
}: {
  revisions: EnvironmentSetupRevision[];
  onStartFrom: (revisionId: string) => void;
  busy: boolean;
  startBlocked?: boolean;
}) {
  const { t } = useTranslation();
  if (revisions.length === 0) {
    return (
      <p className="text-xs text-muted-foreground" data-testid="environment-setup-history-empty">
        {t("executors:environmentSetupNoHistory")}
      </p>
    );
  }
  return (
    <div className="divide-y divide-border/70" data-testid="environment-setup-history">
      {revisions.map((revision) => (
        <div
          key={revision.id}
          className="flex min-w-0 flex-wrap items-center justify-between gap-2 py-2"
        >
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-1.5">
              <Badge variant="outline">
                {t(`executors:environmentSetupRevisionStatus_${revision.status}`)}
              </Badge>
              <span className="text-[11px] text-muted-foreground">
                {t(`executors:environmentSetupRevisionSource_${revision.source}`)}
              </span>
              <span className="text-[11px] text-muted-foreground">
                {formatRelative(revision.created_at)}
              </span>
            </div>
            {revision.summary && (
              <p className="mt-1 line-clamp-2 text-[11px] text-muted-foreground">
                {revision.summary}
              </p>
            )}
          </div>
          {revision.status !== "checking" && (
            <Button
              type="button"
              size="sm"
              variant="outline"
              className="cursor-pointer max-md:min-h-11"
              disabled={busy || startBlocked}
              onClick={() => onStartFrom(revision.id)}
              data-testid={`environment-setup-history-start-${revision.id}`}
            >
              {t("executors:environmentSetupStartFromVersion")}
            </Button>
          )}
        </div>
      ))}
    </div>
  );
}

export function SectionStageRow({
  stage,
  checkFailed,
  taskId,
  showStop,
  stopDisabled,
  onStop,
}: {
  stage: SetupStage | null;
  checkFailed: boolean;
  /** Setup task to link to, unless another part of the card already links to it. */
  taskId?: string;
  showStop: boolean;
  stopDisabled: boolean;
  onStop: () => void;
}) {
  const { t } = useTranslation();
  if (!stage) return null;
  return (
    <div className="flex flex-wrap items-center justify-between gap-2">
      <SetupStageProgress stage={stage} failed={checkFailed} />
      <div className="flex flex-wrap gap-2 empty:hidden">
        {taskId && <OpenSetupTaskButton taskId={taskId} />}
        {showStop && (
          <Button
            type="button"
            size="sm"
            variant="outline"
            className="cursor-pointer max-md:min-h-11"
            disabled={stopDisabled}
            onClick={onStop}
            data-testid="environment-setup-stop-run"
          >
            <IconPlayerStop className="mr-1 size-3.5" />
            {t("executors:environmentSetupStopSetup")}
          </Button>
        )}
      </div>
    </div>
  );
}

export function UntouchedHistory({
  untouched,
  historyCount,
  historyOpen,
  onToggle,
  historyContent,
}: {
  untouched: boolean;
  historyCount: number;
  historyOpen: boolean;
  onToggle: () => void;
  historyContent: React.ReactNode;
}) {
  const { t } = useTranslation();
  if (!untouched || historyCount <= 0) return null;
  return (
    <div className="border-t border-border/70 pt-3">
      <Button
        type="button"
        variant="ghost"
        size="sm"
        className="cursor-pointer max-md:min-h-11"
        onClick={onToggle}
        aria-expanded={historyOpen}
        data-testid="environment-setup-history-toggle"
      >
        <IconHistory className="mr-1.5 size-3.5" />
        {t("executors:environmentSetupHistory")}
        <IconChevronDown
          className={`ml-1 size-3.5 transition-transform ${historyOpen ? "rotate-180" : ""}`}
        />
      </Button>
      {historyOpen && <div className="mt-2">{historyContent}</div>}
    </div>
  );
}
