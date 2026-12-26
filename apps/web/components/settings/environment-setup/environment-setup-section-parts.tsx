"use client";

import { useState } from "react";
import { useTranslation } from "react-i18next";
import Link from "@/components/routing/app-link";
import { linkToTask } from "@/lib/links";
import { SettingsCard } from "@/components/settings/settings-card";
import { SettingsCardHeader } from "@/components/settings/settings-card-header";
import { Badge } from "@kandev/ui/badge";
import { Button } from "@kandev/ui/button";
import {
  IconChevronDown,
  IconFolder,
  IconHistory,
  IconPlayerStop,
  IconRefresh,
  IconTrash,
} from "@tabler/icons-react";
import { formatRelative } from "@/lib/i18n/formats";
import type {
  EnvironmentSetupRevision,
  EnvironmentSetupRevisionRepository,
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
      <p className="min-w-0 text-destructive">
        {launchFailed
          ? t("executors:environmentSetupRunLaunchFailed", { message: run.error_message ?? "" })
          : t("executors:environmentSetupRunCleanupFailed")}
      </p>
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

function SavedScriptTabs({
  tabs,
  tab,
  onSelect,
}: {
  tabs: Array<{ value: string; label: string }>;
  tab: string;
  onSelect: (value: string) => void;
}) {
  const { t } = useTranslation();
  return (
    <div
      role="tablist"
      className="flex max-w-full gap-1 overflow-x-auto border-b border-border/70"
      aria-label={t("executors:environmentSetupReviewTabsLabel")}
    >
      {tabs.map((item) => (
        <button
          key={item.value}
          type="button"
          role="tab"
          aria-selected={tab === item.value}
          className={`min-h-8 max-w-48 shrink-0 cursor-pointer truncate rounded-t-md px-3 text-xs max-md:min-h-11 ${
            tab === item.value
              ? "bg-muted font-medium text-foreground"
              : "text-muted-foreground hover:bg-muted/50"
          }`}
          onClick={() => onSelect(item.value)}
          data-testid={`environment-setup-script-tab-${item.value}`}
        >
          {item.label}
        </button>
      ))}
    </div>
  );
}

function SavedScriptPreview({ script, checkCommand }: { script: string; checkCommand?: string }) {
  const { t } = useTranslation();
  return (
    <>
      {checkCommand && (
        <div className="text-[11px] text-muted-foreground">
          {t("executors:environmentSetupRepositoryCheck")}:{" "}
          <code className="font-mono">{checkCommand}</code>
        </div>
      )}
      {script.trim() ? (
        <pre className="max-h-72 overflow-auto rounded-md border border-border/70 bg-muted/30 p-3 font-mono text-[11px] leading-5 whitespace-pre-wrap break-words">
          {script}
        </pre>
      ) : (
        <Badge variant="outline">{t("executors:environmentSetupNoScript")}</Badge>
      )}
    </>
  );
}

export function SavedScriptCard({
  revision,
  onEdit,
  editingBlocked = false,
  historyOpen,
  onToggleHistory,
  historyCount,
  historyContent,
}: {
  revision: EnvironmentSetupRevision;
  onEdit: () => void;
  editingBlocked?: boolean;
  historyOpen: boolean;
  onToggleHistory: () => void;
  historyCount: number;
  historyContent: React.ReactNode;
}) {
  const { t } = useTranslation();
  const [tab, setTab] = useState("shared");
  const tabs = [
    { value: "shared", label: t("executors:environmentSetupSharedScript") },
    ...revision.repositories.map((repository, index) => ({
      value: `repo-${index}`,
      label: repository.repository_name || repository.repository_id,
    })),
  ];
  const activeRepo: EnvironmentSetupRevisionRepository | undefined = tab.startsWith("repo-")
    ? revision.repositories[Number(tab.replace("repo-", ""))]
    : undefined;
  const script = activeRepo ? (activeRepo.script ?? "") : revision.shared_script;
  return (
    <SettingsCard data-testid="environment-setup-script-card">
      <SettingsCardHeader
        title={t("executors:environmentSetupScriptTitle")}
        description={t("executors:environmentSetupScriptDescription")}
        actions={
          <div className="flex flex-wrap gap-2">
            {historyCount > 0 && (
              <Button
                type="button"
                size="sm"
                variant="ghost"
                className="cursor-pointer max-md:min-h-11"
                onClick={onToggleHistory}
                aria-expanded={historyOpen}
                data-testid="environment-setup-history-toggle"
              >
                <IconHistory className="mr-1 size-3.5" />
                {t("executors:environmentSetupHistory")}
              </Button>
            )}
            <Button
              type="button"
              size="sm"
              variant="outline"
              className="cursor-pointer max-md:min-h-11"
              disabled={editingBlocked}
              onClick={onEdit}
              data-testid="environment-setup-write-manually"
            >
              {t("executors:environmentSetupEditManually")}
            </Button>
          </div>
        }
      />
      <div className="space-y-3 px-4 pb-4">
        {editingBlocked && (
          <p
            className="text-[11px] text-muted-foreground"
            data-testid="environment-setup-edit-blocked"
          >
            {t("executors:environmentSetupStopSetupToEdit")}
          </p>
        )}
        {historyOpen && <div>{historyContent}</div>}
        <SavedScriptTabs tabs={tabs} tab={tab} onSelect={setTab} />
        <SavedScriptPreview script={script} checkCommand={activeRepo?.check_command} />
      </div>
    </SettingsCard>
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
      <SetupStageProgress stage={stage} checkFailed={checkFailed} />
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

function ActiveRepositoryList({
  repositories,
}: {
  repositories: EnvironmentSetupRevisionRepository[];
}) {
  const { t } = useTranslation();
  if (repositories.length === 0) {
    return <Badge variant="outline">{t("executors:environmentSetupNoRepositoriesSaved")}</Badge>;
  }
  return (
    <div className="divide-y divide-border/70 text-xs">
      {repositories.map((repository, index) => (
        <div
          key={`${repository.repository_id}-${index}`}
          className="flex min-w-0 flex-wrap items-center justify-between gap-2 py-2"
        >
          <span className="flex min-w-0 items-center gap-2">
            <IconFolder className="size-4 shrink-0 text-muted-foreground" />
            <span className="truncate font-medium">
              {repository.repository_name || repository.repository_id}
            </span>
            {repository.base_branch && (
              <span className="font-mono text-[11px] text-muted-foreground">
                {repository.base_branch}
              </span>
            )}
          </span>
          <span className="min-w-0 truncate font-mono text-[11px] text-muted-foreground">
            {repository.check_command || t("executors:environmentSetupNoCheck")}
          </span>
        </div>
      ))}
    </div>
  );
}

function RemoveSetupActions({
  busy,
  confirmRemove,
  onCancel,
  onConfirm,
  onRemove,
}: {
  busy: boolean;
  confirmRemove: boolean;
  onCancel: () => void;
  onConfirm: () => void;
  onRemove: () => void;
}) {
  const { t } = useTranslation();
  if (!confirmRemove) {
    return (
      <Button
        type="button"
        size="sm"
        variant="outline"
        className="cursor-pointer text-destructive max-md:min-h-11"
        onClick={onRemove}
        data-testid="environment-setup-remove"
      >
        <IconTrash className="mr-1 size-3.5" />
        {t("executors:environmentSetupRemove")}
      </Button>
    );
  }
  return (
    <>
      <Button
        type="button"
        size="sm"
        variant="ghost"
        className="cursor-pointer max-md:min-h-11"
        onClick={onCancel}
        disabled={busy}
      >
        {t("common:cancel")}
      </Button>
      <Button
        type="button"
        size="sm"
        variant="destructive"
        className="cursor-pointer max-md:min-h-11"
        disabled={busy}
        onClick={onConfirm}
        data-testid="environment-setup-remove-confirm"
      >
        {t("executors:environmentSetupRemoveSetup")}
      </Button>
    </>
  );
}

export function ActiveSetupSummary({
  active,
  busy,
  runningCheck,
  confirmRemove,
  onCancelRemove,
  onVerifyAgain,
  onRemoveConfirm,
  onRemove,
}: {
  active: EnvironmentSetupRevision;
  busy: boolean;
  runningCheck: boolean;
  confirmRemove: boolean;
  onCancelRemove: () => void;
  onVerifyAgain: () => void;
  onRemoveConfirm: () => void;
  onRemove: () => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="space-y-3" data-testid="environment-setup-active">
      <ActiveRepositoryList repositories={active.repositories} />
      {active.summary && <p className="text-xs text-muted-foreground">{active.summary}</p>}
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="text-[11px] text-muted-foreground">
          {t("executors:environmentSetupCheckedAt", {
            time: formatRelative(active.approved_at ?? active.updated_at),
          })}
        </span>
        <div className="flex flex-wrap gap-2">
          <Button
            type="button"
            size="sm"
            variant="outline"
            className="cursor-pointer max-md:min-h-11"
            disabled={busy || runningCheck}
            onClick={onVerifyAgain}
            data-testid="environment-setup-verify-again"
          >
            <IconRefresh className="mr-1 size-3.5" />
            {t("executors:environmentSetupVerifyAgain")}
          </Button>
          <RemoveSetupActions
            busy={busy}
            confirmRemove={confirmRemove}
            onCancel={onCancelRemove}
            onConfirm={onRemoveConfirm}
            onRemove={onRemove}
          />
        </div>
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
