"use client";

import { useState } from "react";
import { useTranslation } from "react-i18next";
import { useFeature } from "@/hooks/domains/features/use-feature";
import { useSecrets } from "@/hooks/domains/settings/use-secrets";
import { useToast } from "@/components/toast-provider";
import { Badge } from "@kandev/ui/badge";
import { Button } from "@kandev/ui/button";
import Link from "@/components/routing/app-link";
import { PanelBody, PanelRoot, PanelToolbar } from "@/components/task/panel-primitives";
import { executorProfileSettingsPath } from "@/lib/settings/executor-settings-routes";
import { IconChevronDown, IconLoader2, IconPlayerStop, IconRefresh } from "@tabler/icons-react";
import { useEnvironmentSetup } from "@/components/settings/environment-setup/use-environment-setup";
import type {
  EnvironmentSetupCheck,
  EnvironmentSetupRevision,
  EnvironmentSetupSnapshot,
} from "@/lib/api/domains/environment-setup-api";
import type { SecretListItem } from "@/lib/types/http-secrets";
import { ProposalReview } from "./proposal-review";
import { CleanCheckProgress } from "./clean-check-progress";
import { SetupStageProgress, type SetupStage } from "./setup-stage-progress";
import { useTaskEnvironmentSetup } from "./use-environment-setup-task";

type SetupActions = ReturnType<typeof useEnvironmentSetup>["actions"];
type SetupToast = ReturnType<typeof useToast>["toast"];
type SetupTranslator = ReturnType<typeof useTranslation>["t"];

function deriveSetupState(snapshot: EnvironmentSetupSnapshot, taskId: string) {
  const run = snapshot.active_run ?? snapshot.latest_run;
  const runMatches = Boolean(
    run && run.task_id === taskId && (run.status === "starting" || run.status === "active"),
  );
  const active = snapshot.active_revision;
  const open = snapshot.open_revision;
  const latestCheck = snapshot.latest_check;
  const openRunningCheck =
    open && latestCheck?.status === "running" && latestCheck.revision_id === open.id
      ? latestCheck
      : undefined;
  const openFinishedCheck =
    open && latestCheck && latestCheck.revision_id === open.id && latestCheck.status !== "running"
      ? latestCheck
      : undefined;
  const failedOpenCheck =
    openFinishedCheck && isFailedCheck(openFinishedCheck) ? openFinishedCheck : undefined;
  return { run, runMatches, active, open, latestCheck, openRunningCheck, failedOpenCheck };
}

type DerivedSetupState = ReturnType<typeof deriveSetupState>;

function isFailedCheck(check: EnvironmentSetupCheck): boolean {
  return (
    check.status === "failed" || check.status === "cancelled" || check.status === "interrupted"
  );
}

function deriveStage(state: DerivedSetupState): SetupStage {
  if (state.open) {
    return state.openRunningCheck || state.failedOpenCheck?.status === "failed"
      ? "check"
      : "review";
  }
  if (state.runMatches) return "agent";
  return state.active ? "saved" : "review";
}

function hasActiveOpenRun(open: EnvironmentSetupRevision | undefined, run: SetupSnapshotRun) {
  return Boolean(open?.run_id && run && run.id === open.run_id && run.status === "active");
}

type SetupSnapshotRun = EnvironmentSetupSnapshot["active_run"];

function buildCheckAgain(open: EnvironmentSetupRevision | undefined, actions: SetupActions) {
  if (!open) return undefined;
  return async () => {
    try {
      await actions.approve(open.id, open.digest, open.secret_bindings);
    } catch {
      // The hook stores the localized error in the profile read model.
    }
  };
}

function buildRequestChanges(
  revision: EnvironmentSetupRevision,
  actions: SetupActions,
  toast: SetupToast,
  t: SetupTranslator,
) {
  return async (message: string) => {
    await actions.requestChanges(revision.id, message);
    toast({ title: t("task:environmentSetupChangesSent"), variant: "success" });
  };
}

function SetupPanelHeader({
  stage,
  failed,
  run,
  runMatches,
  runningCheck,
  onStop,
}: {
  stage: SetupStage;
  failed: boolean;
  run: SetupSnapshotRun;
  runMatches: boolean;
  runningCheck: boolean;
  onStop: (runId: string) => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="flex flex-wrap items-center justify-between gap-2">
      <SetupStageProgress stage={stage} checkFailed={failed} />
      {runMatches && run && !runningCheck && (
        <Button
          type="button"
          size="sm"
          variant="outline"
          className="cursor-pointer max-md:min-h-11"
          onClick={() => onStop(run.id)}
          data-testid="environment-setup-panel-stop-run"
        >
          <IconPlayerStop className="mr-1 size-3.5" />
          {t("task:environmentSetupStopSetup")}
        </Button>
      )}
    </div>
  );
}

function SavedSetupNotice({
  active,
  profileId,
  cleanupRun,
  onRetryCleanup,
}: {
  active?: EnvironmentSetupRevision;
  profileId?: string;
  cleanupRun?: SetupSnapshotRun;
  onRetryCleanup: (runId: string) => void | Promise<unknown>;
}) {
  const { t } = useTranslation();
  if (!active) return null;
  return (
    <div className="space-y-2" data-testid="environment-setup-panel-saved">
      <div className="text-sm font-medium">{t("task:environmentSetupSavedNotice")}</div>
      <p className="text-xs text-muted-foreground">{t("task:environmentSetupTaskCompleteHint")}</p>
      {cleanupRun?.cleanup_error && (
        <div
          className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-destructive/30 bg-destructive/5 p-2 text-xs"
          role="alert"
          data-testid="environment-setup-panel-cleanup-error"
        >
          <p className="min-w-0 text-destructive">{t("task:environmentSetupRunCleanupFailed")}</p>
          <Button
            type="button"
            size="sm"
            variant="outline"
            className="cursor-pointer max-md:min-h-11"
            onClick={() => void onRetryCleanup(cleanupRun.id)}
            data-testid="environment-setup-panel-retry-cleanup"
          >
            <IconRefresh className="mr-1 size-3.5" />
            {t("task:environmentSetupRetryRunCleanup")}
          </Button>
        </div>
      )}
      <div className="divide-y divide-border/70 pt-1 text-xs">
        {active.repositories.map((repository, index) => (
          <div
            key={`${repository.repository_id}-${index}`}
            className="flex min-w-0 items-center justify-between gap-2 py-1.5"
          >
            <span className="truncate font-medium">
              {repository.repository_name || repository.repository_id}
            </span>
            <span className="font-mono text-[11px] text-muted-foreground">
              {repository.base_branch}
            </span>
          </div>
        ))}
      </div>
      {profileId && (
        <Button asChild size="sm" variant="outline" className="cursor-pointer max-md:min-h-11">
          <Link
            href={executorProfileSettingsPath(profileId)}
            data-testid="environment-setup-open-profile"
          >
            {t("task:environmentSetupOpenProfile")}
          </Link>
        </Button>
      )}
    </div>
  );
}

function AgentWorkingNotice({ run }: { run?: SetupSnapshotRun }) {
  const { t } = useTranslation();
  return (
    <div
      className="flex items-start gap-2 rounded-md border border-primary/30 bg-primary/5 p-3 text-xs"
      data-testid="environment-setup-panel-agent"
    >
      <IconLoader2 className="mt-0.5 size-4 shrink-0 animate-spin text-primary" />
      <div className="space-y-1">
        <div className="font-medium">
          {run?.status === "starting"
            ? t("task:agentIsStarting")
            : t("task:environmentSetupAgentWorking")}
        </div>
        {run?.status === "active" && (
          <p className="text-muted-foreground">
            {t("task:environmentSetupAgentWorkingDescription")}
          </p>
        )}
      </div>
    </div>
  );
}

function NonOpenSetupArea({ state, actions }: { state: DerivedSetupState; actions: SetupActions }) {
  if (state.open) return null;
  if (state.runMatches) return <AgentWorkingNotice run={state.run} />;
  if (state.active) {
    return (
      <SavedSetupNotice
        active={state.active}
        profileId={state.active.executor_profile_id}
        cleanupRun={state.run}
        onRetryCleanup={(runId) => actions.retryRunCleanup(runId)}
      />
    );
  }
  if (!state.latestCheck) return null;
  return (
    <CleanCheckProgress
      check={state.latestCheck}
      onCancel={(checkId) => actions.cancelCheck(checkId).catch(() => undefined)}
      onRetryCleanup={(checkId) => actions.retryCleanup(checkId).catch(() => undefined)}
    />
  );
}

function FailedProposalSection({
  open,
  active,
  failedCheck,
  secrets,
  isSSH,
  requestChanges,
  onApprove,
  checkAgain,
  onRetryCleanup,
}: {
  open: EnvironmentSetupRevision;
  active?: EnvironmentSetupRevision;
  failedCheck: EnvironmentSetupCheck;
  secrets: SecretListItem[];
  isSSH: boolean;
  requestChanges?: (message: string) => Promise<void>;
  onApprove: (
    digest: string,
    bindings: EnvironmentSetupRevision["secret_bindings"],
  ) => Promise<void>;
  checkAgain?: () => Promise<void>;
  onRetryCleanup: (checkId: string) => void | Promise<unknown>;
}) {
  const { t } = useTranslation();
  const [proposalOpen, setProposalOpen] = useState(false);
  return (
    <>
      <CleanCheckProgress
        check={failedCheck}
        agentNotified={Boolean(open.run_id)}
        onRetryCleanup={onRetryCleanup}
        onRequestChanges={requestChanges}
        onCheckAgain={checkAgain}
      />
      <div>
        <Button
          type="button"
          variant="ghost"
          size="sm"
          className="cursor-pointer text-xs text-muted-foreground max-md:min-h-11"
          aria-expanded={proposalOpen}
          onClick={() => setProposalOpen((value) => !value)}
          data-testid="environment-setup-proposal-toggle"
        >
          <IconChevronDown
            className={`mr-1 size-3.5 transition-transform ${proposalOpen ? "rotate-180" : ""}`}
          />
          {proposalOpen
            ? t("task:environmentSetupHideProposal")
            : t("task:environmentSetupShowProposal")}
        </Button>
        {proposalOpen && (
          <div className="pt-2">
            <ProposalReview
              revision={open}
              activeRevision={active}
              secrets={secrets}
              isSSH={isSSH}
              readOnly={failedCheck.status === "failed"}
              onApprove={onApprove}
              onRequestChanges={requestChanges}
            />
          </div>
        )}
      </div>
    </>
  );
}

function ProposalArea({
  state,
  secrets,
  isSSH,
  actions,
  requestChanges,
  checkAgain,
}: {
  state: DerivedSetupState;
  secrets: SecretListItem[];
  isSSH: boolean;
  actions: SetupActions;
  requestChanges?: (message: string) => Promise<void>;
  checkAgain?: () => Promise<void>;
}) {
  const { open, active, openRunningCheck, failedOpenCheck } = state;
  if (openRunningCheck) {
    return (
      <CleanCheckProgress
        check={openRunningCheck}
        onCancel={(checkId) => actions.cancelCheck(checkId)}
        onRetryCleanup={(checkId) => actions.retryCleanup(checkId)}
      />
    );
  }
  if (!open) return null;
  if (failedOpenCheck) {
    return (
      <FailedProposalSection
        open={open}
        active={active}
        failedCheck={failedOpenCheck}
        secrets={secrets}
        isSSH={isSSH}
        requestChanges={requestChanges}
        onApprove={async (digest, bindings) => {
          await actions.approve(open.id, digest, bindings);
        }}
        checkAgain={checkAgain}
        onRetryCleanup={(checkId) => actions.retryCleanup(checkId)}
      />
    );
  }
  return (
    <ProposalReview
      revision={open}
      activeRevision={active}
      secrets={secrets}
      isSSH={isSSH}
      onApprove={async (digest, bindings) => {
        await actions.approve(open.id, digest, bindings);
      }}
      onRequestChanges={requestChanges}
    />
  );
}

function SetupPanelContent({
  snapshot,
  taskId,
  executorType,
  secrets,
  error,
  actions,
  onStopRun,
}: {
  snapshot: EnvironmentSetupSnapshot;
  taskId: string;
  executorType?: string | null;
  secrets: SecretListItem[];
  error: string | null;
  actions: SetupActions;
  onStopRun: (runId: string) => void;
}) {
  const { t } = useTranslation();
  const { toast } = useToast();
  const state = deriveSetupState(snapshot, taskId);
  const stage = deriveStage(state);
  const isSSH = executorType === "ssh";
  const requestChanges =
    state.open && hasActiveOpenRun(state.open, state.run)
      ? buildRequestChanges(state.open, actions, toast, t)
      : undefined;
  return (
    <div className="space-y-4" aria-live="polite" data-testid="environment-setup-panel-content">
      <SetupPanelHeader
        stage={stage}
        failed={state.failedOpenCheck?.status === "failed"}
        run={state.run}
        runMatches={state.runMatches}
        runningCheck={Boolean(state.openRunningCheck)}
        onStop={onStopRun}
      />
      {error && (
        <div role="alert" className="rounded-md bg-destructive/10 p-2 text-xs text-destructive">
          {error}
        </div>
      )}
      <NonOpenSetupArea state={state} actions={actions} />
      <ProposalArea
        state={state}
        secrets={secrets}
        isSSH={isSSH}
        actions={actions}
        requestChanges={requestChanges}
        checkAgain={buildCheckAgain(state.open, actions)}
      />
    </div>
  );
}

function renderSetupPanelContent({
  enabled,
  loaded,
  loading,
  snapshot,
  taskId,
  executorType,
  secrets,
  error,
  actions,
  onStopRun,
  t,
}: {
  enabled: boolean;
  loaded: boolean;
  loading: boolean;
  snapshot: EnvironmentSetupSnapshot | null;
  taskId: string;
  executorType?: string | null;
  secrets: SecretListItem[];
  error: string | null;
  actions: SetupActions;
  onStopRun: (runId: string) => void;
  t: SetupTranslator;
}) {
  if (!enabled) return null;
  if (!loaded && loading) {
    return (
      <div className="flex items-center gap-2 text-xs text-muted-foreground" role="status">
        <IconLoader2 className="size-4 animate-spin" />
        {t("task:environmentSetupLoading")}
      </div>
    );
  }
  if (snapshot && !snapshot.enabled) {
    return <p className="text-xs text-muted-foreground">{t("task:environmentSetupUnavailable")}</p>;
  }
  if (!snapshot) return null;
  return (
    <SetupPanelContent
      snapshot={snapshot}
      taskId={taskId}
      executorType={executorType}
      secrets={secrets}
      error={error}
      actions={actions}
      onStopRun={onStopRun}
    />
  );
}

type SetupPanelProps = {
  profileId: string;
  taskId: string;
  executorType?: string | null;
  embedded?: boolean;
};

export function SetupPanel({ profileId, taskId, executorType, embedded = false }: SetupPanelProps) {
  const { t } = useTranslation();
  const enabled = useFeature("environmentSetup");
  const { toast } = useToast();
  const { items: secrets } = useSecrets("global", undefined, undefined, true);
  const { snapshot, loaded, loading, error, actions } = useEnvironmentSetup(
    profileId,
    enabled && Boolean(profileId),
  );

  const stopRun = async (runId: string) => {
    try {
      await actions.cancelRun(runId);
      toast({ title: t("task:environmentSetupRunStopped"), variant: "success" });
    } catch {
      toast({ title: t("task:environmentSetupActionFailed"), variant: "error" });
    }
  };

  const content = renderSetupPanelContent({
    enabled,
    loaded,
    loading,
    snapshot,
    taskId,
    executorType,
    secrets,
    error,
    actions,
    onStopRun: (runId) => void stopRun(runId),
    t,
  });
  if (!enabled || !content) return null;
  if (embedded) {
    return (
      <div className="space-y-3 p-3" data-testid="environment-setup-panel">
        <div className="flex items-center gap-2">
          <h3 className="text-sm font-medium">{t("task:panelEnvironmentSetup")}</h3>
          {snapshot?.open_revision && (
            <Badge variant="outline">{t("task:environmentSetupAwaitingReview")}</Badge>
          )}
        </div>
        {content}
      </div>
    );
  }
  return (
    <PanelRoot data-testid="environment-setup-panel">
      <PanelToolbar>
        <h2 className="truncate text-xs font-medium">{t("task:panelEnvironmentSetup")}</h2>
        {snapshot?.open_revision && (
          <Badge variant="outline" className="ml-auto">
            {t("task:environmentSetupAwaitingReview")}
          </Badge>
        )}
      </PanelToolbar>
      <PanelBody>{content}</PanelBody>
    </PanelRoot>
  );
}

/** Renders the setup panel only for a task that owns the active setup run. */
export function TaskEnvironmentSetupSlot({
  taskId,
  embedded = false,
}: {
  taskId: string | null;
  embedded?: boolean;
}) {
  const state = useTaskEnvironmentSetup(taskId);
  if (!state.enabled || !state.available || !state.profileId || !taskId) return null;
  return (
    <SetupPanel
      profileId={state.profileId}
      taskId={taskId}
      executorType={state.executorType}
      embedded={embedded}
    />
  );
}
