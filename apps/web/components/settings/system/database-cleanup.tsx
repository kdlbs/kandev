"use client";

import { useCallback, useEffect } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { CardContent } from "@kandev/ui/card";
import { useIsAdmin } from "@/hooks/domains/auth/use-is-admin";
import { useDatabaseStats } from "@/hooks/domains/system/use-database-stats";
import {
  useDatabaseCleanup,
  type DatabaseCleanupController,
} from "@/hooks/domains/system/use-database-cleanup";
import { usePathname, useRouter, useSearchParams } from "@/lib/routing/client-router";
import { SYSTEM_SETTINGS_TARGETS } from "@/lib/settings-discovery/catalog/system";
import { SettingsCard } from "@/components/settings/settings-card";
import { useSettingsTargetAlias } from "@/components/settings/settings-target-provider";
import { settingsActionClassName } from "@/components/settings/settings-control";
import type { DatabaseStatsQueryResult } from "@/hooks/domains/system/use-database-stats";
import type { DatabaseCleanupStatus } from "@/lib/types/database-cleanup";
import { CleanupAnalysisPanel } from "./cleanup-analysis-panel";
import { CleanupReview } from "./cleanup-review";
import { CleanupRunPanel } from "./cleanup-run-panel";
import { CleanupScheduleSection } from "./cleanup-schedule";
import { CleanupStorageSummary } from "./cleanup-storage-summary";
import { DatabaseDetailsDialog } from "./database-details";
import { MaintenanceProgressSection } from "./maintenance-progress-section";
import { canAnalyzeDraft } from "./cleanup-model";
import {
  cleanupCancelId,
  useCleanupWorkspace,
  type CleanupWorkspace,
} from "./cleanup-workspace-hooks";

type Workspace = CleanupWorkspace;

function MemberSections({ status }: { status: DatabaseCleanupStatus | null }) {
  const { t } = useTranslation();
  const active = status?.active;
  return (
    <>
      <p
        role="note"
        className="rounded-md border px-3 py-2 text-xs text-muted-foreground"
        data-testid="database-cleanup-member-note"
      >
        {t("system:databaseCleanup.memberOnly")}
      </p>
      {active?.state === "running" && (
        <p
          role="status"
          className="rounded-md border px-3 py-2 text-sm"
          data-testid="database-cleanup-member-progress"
        >
          {t("system:databaseCleanup.memberActive", { phase: active.phase })}
        </p>
      )}
    </>
  );
}

function ActionError({ message, onRefresh }: { message: string; onRefresh: () => void }) {
  const { t } = useTranslation();
  return (
    <div
      role="alert"
      className="flex flex-wrap items-center gap-2 rounded-md border border-destructive/40 px-3 py-2 text-sm text-destructive"
      data-testid="database-cleanup-action-error"
    >
      <span className="min-w-0 break-words">{message}</span>
      <Button
        size="sm"
        variant="outline"
        className={settingsActionClassName("cursor-pointer")}
        onClick={onRefresh}
        data-testid="database-cleanup-refresh"
      >
        {t("system:databaseCleanup.refresh")}
      </Button>
    </div>
  );
}

type AdminSectionsProps = {
  cleanup: DatabaseCleanupController;
  workspace: Workspace;
};

function isAwaitingAcceptedRun(
  cleanup: DatabaseCleanupController,
  status: DatabaseCleanupStatus | null,
) {
  if (cleanup.acceptedKind !== "run" || cleanup.acceptedOperationId === null) return false;
  if (
    status?.run_lookup?.run_id === cleanup.acceptedOperationId &&
    status.run_lookup.retained === false
  ) {
    return false;
  }
  return (
    status?.run?.id !== cleanup.acceptedOperationId &&
    status?.active?.id !== cleanup.acceptedOperationId
  );
}

function retryAnalysisIsDisabled(cleanup: DatabaseCleanupController, workspace: Workspace) {
  const { status, offline, outcome, draft } = workspace;
  if (!status?.supported) return true;
  return (
    offline ||
    cleanup.pending ||
    outcome.kind === "running" ||
    outcome.kind === "awaiting" ||
    status.active?.state === "running" ||
    !canAnalyzeDraft(draft, status.capabilities)
  );
}

/**
 * An accepted run that has not reported yet must not show the previous result.
 * A finished run hidden by the user stays hidden until another run reports.
 */
function reportedRunStatus(
  status: Workspace["status"],
  awaiting: boolean,
  dismissedRunId: string | null,
) {
  if (!status) return status;
  if (awaiting && status.run?.state !== "running") {
    return { ...status, run: undefined, run_lookup: undefined };
  }
  if (status.run?.id && status.run.state !== "running" && status.run.id === dismissedRunId) {
    return { ...status, run: undefined, run_lookup: undefined };
  }
  return status;
}

function focusCleanupPeriod() {
  document.querySelector<HTMLElement>('[data-testid="database-cleanup-period"]')?.focus();
}

function AdminRunSections({ cleanup, workspace }: AdminSectionsProps) {
  const { status, offline, outcome } = workspace;
  const awaiting = isAwaitingAcceptedRun(cleanup, status);
  const shown = reportedRunStatus(status, awaiting, workspace.dismissedRun.dismissedRunId);
  const hasRun = Boolean(shown?.run || (shown?.run_lookup && !shown.run_lookup.retained));
  return (
    <>
      {workspace.actionError && !workspace.reviewOpen && (
        <ActionError message={workspace.actionError} onRefresh={() => void workspace.refresh()} />
      )}
      {(awaiting || hasRun) && (
        <CleanupRunPanel
          status={shown}
          awaiting={awaiting}
          pending={cleanup.pending}
          offline={offline}
          busy={outcome.kind === "running" || outcome.kind === "awaiting" || awaiting}
          retryAnalysisDisabled={retryAnalysisIsDisabled(cleanup, workspace)}
          showRetryAction={outcome.kind !== "ready"}
          onCancel={(id) => void cleanup.cancel(id).catch(() => undefined)}
          onRetryShrink={(id) => void cleanup.shrink(id).catch(() => undefined)}
          onAnalyzeAgain={workspace.analyze}
          onDismiss={(runId) => {
            workspace.dismissedRun.dismiss(runId);
            focusCleanupPeriod();
          }}
        />
      )}
    </>
  );
}

function AdminCleanupControls({ cleanup, workspace }: AdminSectionsProps) {
  const { status, draft, outcome, offline, reviewButtonRef } = workspace;
  const supported = status?.supported === true;
  return (
    <>
      {status && supported && (
        <CleanupAnalysisPanel
          status={status}
          draft={draft}
          onDraftChange={workspace.changeDraft}
          outcome={outcome}
          admin
          offline={offline}
          pending={cleanup.pending}
          runAccepted={isAwaitingAcceptedRun(cleanup, status)}
          analysisCancelId={cleanupCancelId(
            outcome,
            status,
            cleanup.acceptedKind,
            cleanup.acceptedOperationId,
          )}
          onAnalyze={workspace.analyze}
          onCancelAnalysis={workspace.cancelAnalysis}
          onOpenReview={() => workspace.setReviewOpen(true)}
          reviewButtonRef={reviewButtonRef}
        />
      )}
      {status && supported && (
        <CleanupScheduleSection
          status={status}
          cleanup={cleanup}
          currentDraft={draft}
          offline={offline}
        />
      )}
    </>
  );
}

function useCleanupAliases() {
  const registerTool = useSettingsTargetAlias(SYSTEM_SETTINGS_TARGETS.toolPayloadRetention);
  const registerArchived = useSettingsTargetAlias(SYSTEM_SETTINGS_TARGETS.archivedDataRetention);
  return useCallback(
    (element: HTMLDivElement | null) => {
      registerTool(element);
      registerArchived(element);
    },
    [registerArchived, registerTool],
  );
}

function useCleanupRunRegion(workspace: Workspace, cleanup: DatabaseCleanupController) {
  const runId = workspace.status?.run?.id;
  const runState = workspace.status?.run?.state;
  const awaiting = isAwaitingAcceptedRun(cleanup, workspace.status);
  const shown = reportedRunStatus(
    workspace.status,
    awaiting,
    workspace.dismissedRun.dismissedRunId,
  );
  const visible =
    Boolean(shown?.run) ||
    Boolean(shown?.run_lookup && !shown.run_lookup.retained) ||
    awaiting ||
    workspace.outcome.kind === "awaiting" ||
    Boolean(workspace.actionError);

  useEffect(() => {
    if (!runId || !runState) return;
    workspace.runSectionRef.current?.scrollIntoView({ block: "start", behavior: "auto" });
  }, [runId, runState, workspace.runSectionRef]);

  return visible;
}

export type DatabaseCleanupViewProps = {
  cleanup: DatabaseCleanupController;
  stats: DatabaseStatsQueryResult;
  isAdmin: boolean;
  onManageBackups: () => void;
};

export function DatabaseCleanupView({
  cleanup,
  stats,
  isAdmin,
  onManageBackups,
}: DatabaseCleanupViewProps) {
  const { t } = useTranslation();
  const workspace = useCleanupWorkspace(cleanup, stats);
  const aliasRef = useCleanupAliases();
  const loading = cleanup.isLoading || (stats.isLoading && !workspace.status && !stats.database);
  const runRegionVisible = useCleanupRunRegion(workspace, cleanup);
  return (
    <SettingsCard
      ref={aliasRef}
      discoveryTargetId={SYSTEM_SETTINGS_TARGETS.databaseCleanup}
      data-testid="database-cleanup-card"
      className="min-w-0"
    >
      <CardContent className="min-w-0 space-y-0 divide-y [&>*]:py-4 [&>*:first-child]:pt-0 [&>*:last-child]:pb-0">
        {isAdmin && runRegionVisible && (
          <div
            ref={workspace.runSectionRef}
            role="region"
            tabIndex={-1}
            aria-label={t("system:databaseCleanup.run.receipt")}
            className="scroll-mt-20 space-y-3"
          >
            <AdminRunSections cleanup={cleanup} workspace={workspace} />
          </div>
        )}
        <CleanupStorageSummary
          status={workspace.status}
          stats={stats}
          warning={workspace.warning}
          loading={loading}
          offline={workspace.offline}
          error={cleanup.error}
          onRefresh={workspace.refresh}
          onOpenDetails={() => workspace.setDetailsOpen(true)}
          onManageBackups={onManageBackups}
        />
        <MaintenanceProgressSection
          storage={workspace.status?.storage}
          onRefreshed={() => void workspace.refresh()}
        />
        {!isAdmin && <MemberSections status={workspace.status} />}
        {isAdmin && <AdminCleanupControls cleanup={cleanup} workspace={workspace} />}
      </CardContent>
      <DatabaseDetailsDialog
        open={workspace.detailsOpen}
        onOpenChange={workspace.setDetailsOpen}
        status={workspace.status}
        stats={stats}
        warning={workspace.warning}
        onRefreshStorage={cleanup.refresh}
      />
      <CleanupReview
        open={workspace.reviewOpen}
        onOpenChange={(open) => {
          workspace.setReviewOpen(open);
          if (!open) cleanup.clearActionError();
        }}
        draft={workspace.draft}
        outcome={workspace.outcome}
        pending={cleanup.pending}
        errorText={workspace.reviewOpen ? workspace.actionError : null}
        storage={workspace.status?.storage}
        onConfirm={workspace.confirmReview}
      />
    </SettingsCard>
  );
}

export function DatabaseCleanup({
  onManageBackups,
}: {
  onManageBackups?: () => void;
} = {}) {
  const cleanup = useDatabaseCleanup();
  const stats = useDatabaseStats();
  const isAdmin = useIsAdmin();
  const router = useRouter();
  const pathname = usePathname();
  const searchParams = useSearchParams();
  const defaultManageBackups = useCallback(() => {
    const params = new URLSearchParams(searchParams);
    params.set("tab", "backups");
    router.replace(`${pathname}?${params.toString()}#${SYSTEM_SETTINGS_TARGETS.backups}`, {
      scroll: false,
    });
  }, [pathname, router, searchParams]);
  return (
    <DatabaseCleanupView
      cleanup={cleanup}
      stats={stats}
      isAdmin={isAdmin}
      onManageBackups={onManageBackups ?? defaultManageBackups}
    />
  );
}
