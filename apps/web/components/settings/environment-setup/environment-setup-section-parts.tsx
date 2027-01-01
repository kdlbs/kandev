"use client";

import { useTranslation } from "react-i18next";
import Link from "@/components/routing/app-link";
import { linkToTask } from "@/lib/links";
import { Badge } from "@kandev/ui/badge";
import { Button } from "@kandev/ui/button";
import { IconChevronDown, IconHistory, IconPlayerStop } from "@tabler/icons-react";
import { settingsActionClassName } from "@/components/settings/settings-control";
import { formatRelative } from "@/lib/i18n/formats";
import type {
  EnvironmentSetupRevision,
  EnvironmentSetupRun,
} from "@/lib/api/domains/environment-setup-api";
import type { SetupStage } from "@/components/task/environment-setup/setup-stage-progress";
import { SetupStageProgress } from "@/components/task/environment-setup/setup-stage-progress";

const MUTED_TEXT_CLASS = "text-muted-foreground";
const HELP_TEXT_CLASS = "text-xs text-muted-foreground";
const SETUP_ACTION_CLASS = settingsActionClassName("cursor-pointer");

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
    <div className="flex min-w-0 flex-col gap-3 sm:flex-row sm:gap-6">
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

function OpenSetupTaskButton({ taskId, quiet = false }: { taskId: string; quiet?: boolean }) {
  const { t } = useTranslation();
  return (
    <Button asChild variant={quiet ? "ghost" : "outline"} className={SETUP_ACTION_CLASS}>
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
          variant="outline"
          className={SETUP_ACTION_CLASS}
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

const RUN_NOTICE_CLASS = "space-y-3 rounded-lg border border-warning/40 bg-warning/10 p-4 text-xs";

type SetupRunIssueProps = {
  run: EnvironmentSetupRun;
  busy: boolean;
  onRetry: (runId: string) => void;
};

export function SetupRunLaunchIssue({
  run,
  busy,
  onRetry,
  onManual,
}: SetupRunIssueProps & { onManual?: () => void }) {
  const { t } = useTranslation();
  if (run.status !== "failed") return null;
  return (
    <div className={RUN_NOTICE_CLASS} role="alert" data-testid="environment-setup-run-launch-error">
      <div>
        <p className="text-sm font-medium">{t("executors:environmentSetupLastRunFailed")}</p>
        <p className={MUTED_TEXT_CLASS}>
          {t("executors:environmentSetupLastRunFailedDescription")}
        </p>
      </div>
      {run.error_message && (
        <pre className="max-h-48 overflow-auto rounded-md border bg-background p-3 font-mono text-[11px] leading-5 whitespace-pre-wrap break-words">
          {run.error_message}
        </pre>
      )}
      <div className="flex flex-wrap gap-2">
        <Button
          type="button"
          className={SETUP_ACTION_CLASS}
          disabled={busy}
          onClick={() => onRetry(run.id)}
          data-testid="environment-setup-run-retry"
        >
          {t("executors:environmentSetupSetUpWithAgent")}
        </Button>
        {onManual && (
          <Button
            type="button"
            variant="outline"
            className={SETUP_ACTION_CLASS}
            onClick={onManual}
            data-testid="environment-setup-write-manually"
          >
            {t("executors:environmentSetupWriteManually")}
          </Button>
        )}
        {run.task_id && <OpenSetupTaskButton taskId={run.task_id} quiet />}
      </div>
    </div>
  );
}

export function SetupRunCleanupIssue({ run, busy, onRetry }: SetupRunIssueProps) {
  const { t } = useTranslation();
  if (!run.cleanup_error) return null;
  return (
    <div
      className={RUN_NOTICE_CLASS}
      role="alert"
      data-testid="environment-setup-run-cleanup-error"
    >
      <p className="text-sm font-medium">{t("executors:environmentSetupRunCleanupFailed")}</p>
      <Button
        type="button"
        variant="outline"
        className={SETUP_ACTION_CLASS}
        disabled={busy}
        onClick={() => onRetry(run.id)}
        data-testid="environment-setup-run-retry-cleanup"
      >
        {t("executors:environmentSetupRetryRunCleanup")}
      </Button>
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
      <p className={HELP_TEXT_CLASS} data-testid="environment-setup-history-empty">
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
              variant="outline"
              className={SETUP_ACTION_CLASS}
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
            variant="outline"
            className={SETUP_ACTION_CLASS}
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
        className={SETUP_ACTION_CLASS}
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
