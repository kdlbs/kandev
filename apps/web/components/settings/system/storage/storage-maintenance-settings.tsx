"use client";

import { useState } from "react";
import { Card, CardContent } from "@kandev/ui/card";
import { Spinner } from "@kandev/ui/spinner";
import { useTranslation } from "react-i18next";
import { useStorageMaintenance } from "@/hooks/domains/system/use-storage-maintenance";
import { useIsAdmin } from "@/hooks/domains/auth/use-is-admin";
import type {
  StorageCapabilities,
  StorageMaintenanceSettings as Settings,
} from "@/lib/types/system";
import { policyControlsPending, storageActionDisabledReason } from "./storage-gating";
import { StorageDiskCapacityCard } from "./storage-disk-capacity-card";
import { StorageOverviewCard } from "./storage-overview-card";
import {
  latestCleanupRun,
  latestGoCacheRun,
  StorageCleanupOutcome,
  StorageRunHistory,
  type StorageHistoryFocusRequest,
} from "./storage-run-history";
import { StoragePolicyCard } from "./storage-policy-card-root";
import { StorageQuarantineCard } from "./storage-quarantine-card";
import { StorageCleanupReview } from "./storage-cleanup-review";
import { cleanupJobRunID } from "./storage-review-evidence";
import type { StorageRuleSizes } from "./storage-policy-card";
import { StorageActions, StorageActionFeedback } from "./storage-actions";
import type { StorageMaintenanceController } from "./storage-maintenance-controller";
import { useStoragePolicyDraft } from "./use-storage-policy-draft";
import { useStorageReview } from "./use-storage-review";

function summarySizes(controller: StorageMaintenanceController): StorageRuleSizes | undefined {
  const summary = controller.overview?.summary;
  if (!summary) return undefined;
  const docker = summary.docker;
  const dockerParts = [
    docker?.build_cache_bytes,
    docker?.unused_image_bytes,
    docker?.managed_container_bytes,
  ].filter((value): value is number => typeof value === "number");
  const quarantine = summary.quarantine;
  return {
    goCache: summary.go_cache?.size_bytes,
    workspaces: summary.workspaces?.total_bytes,
    docker:
      dockerParts.length > 0 ? dockerParts.reduce((total, value) => total + value, 0) : undefined,
    temporaryArtifacts: summary.temporary_artifacts?.total_bytes,
    quarantine: quarantine && "size_bytes" in quarantine ? quarantine.size_bytes : undefined,
  };
}

const noopAsync = async () => {};

function withFallback<T>(value: T | undefined | null, fallback: T): T {
  return value ?? fallback;
}

function StorageQuarantineSection({
  controller,
  disabledReason,
  savedSettings,
}: {
  controller: StorageMaintenanceController;
  disabledReason?: string;
  savedSettings: Settings | null;
}) {
  const deleteJob = controller.deleteJob;
  const deleteJobActive = deleteJob?.state === "queued" || deleteJob?.state === "running";
  return (
    <StorageQuarantineCard
      entries={withFallback(controller.quarantine, [])}
      loading={controller.loading?.quarantine}
      error={controller.sectionErrors?.quarantine}
      deleteJobId={deleteJob?.id}
      deleteJobActive={deleteJobActive}
      disabledReason={disabledReason}
      schedulingEnabled={Boolean(savedSettings?.enabled)}
      checkIntervalHours={withFallback(savedSettings?.check_interval_hours, 24)}
      onRestore={withFallback(controller.restore, noopAsync)}
      onDelete={withFallback(controller.permanentlyDelete, noopAsync)}
      onClearEligible={withFallback(controller.clearEligible, noopAsync)}
      onForceClearAll={withFallback(controller.forceClearAll, noopAsync)}
    />
  );
}

function StoragePolicyState({ loading, error }: { loading: boolean; error?: string | null }) {
  const { t } = useTranslation();
  if (!loading && !error) return null;
  return (
    <Card data-testid="storage-policy-state">
      <CardContent className="flex items-center gap-2 py-8 text-sm text-muted-foreground">
        {loading && <Spinner className="size-4" data-testid="storage-policy-spinner" />}
        <span>{loading ? t("settings:loading") : t("system:storageSectionUnavailable")}</span>
        {error && <span className="break-words text-destructive">{error}</span>}
      </CardContent>
    </Card>
  );
}

function StorageMaintenancePolicySection({
  controller,
  draft,
  savedSettings,
  capabilities,
  controlsPending,
  readOnlyReason,
  sizes,
  validationIssues,
  revealIssue,
  reviewDisabledReason,
  resetRevision,
  overviewExpanded,
  onToggleOverview,
  temporaryEntriesRequest,
  reviewState,
  actionDisabledReason,
  setDraft,
}: {
  controller: StorageMaintenanceController;
  draft: Settings | null;
  savedSettings: Settings | null;
  capabilities: StorageCapabilities | null;
  controlsPending: boolean;
  readOnlyReason?: string;
  sizes?: StorageRuleSizes;
  validationIssues: ReturnType<typeof useStoragePolicyDraft>["validationIssues"];
  revealIssue: ReturnType<typeof useStoragePolicyDraft>["revealIssue"];
  reviewDisabledReason?: string;
  resetRevision: number;
  overviewExpanded: boolean;
  onToggleOverview: () => void;
  temporaryEntriesRequest: number;
  reviewState: ReturnType<typeof useStorageReview>;
  actionDisabledReason?: string;
  setDraft: ReturnType<typeof useStoragePolicyDraft>["setDraft"];
}) {
  return (
    <>
      {draft && savedSettings && capabilities && (
        <StoragePolicyCard
          settings={draft}
          savedSettings={savedSettings}
          capabilities={capabilities}
          pending={controlsPending}
          pendingReason={readOnlyReason}
          reviewDisabledReason={reviewDisabledReason}
          resetRevision={resetRevision}
          onChange={setDraft}
          onAdopt={controller.adopt}
          onCleanDependencies={() => reviewState.openReview(["workspace_dependencies"])}
          onCleanTemporaryArtifacts={() => reviewState.openReview(["temporary_artifacts"])}
          onReviewCleanup={(resources) => reviewState.openReview(resources)}
          sizes={sizes}
          validationIssues={validationIssues}
          revealIssue={revealIssue}
          allDiskUsageExpanded={overviewExpanded}
          onToggleAllDiskUsage={onToggleOverview}
        />
      )}
      {overviewExpanded && (
        <StorageOverviewCard
          overview={controller.overview}
          settings={savedSettings ?? undefined}
          loading={controller.loading?.overview}
          error={controller.sectionErrors?.overview}
          disabledReason={actionDisabledReason ?? reviewDisabledReason}
          latestGoCacheRun={latestGoCacheRun(controller.runs ?? []) ?? undefined}
          focusTemporaryEntries={temporaryEntriesRequest}
          onRunGoCache={() => reviewState.openReview(["go_cache"])}
          onRunTemporaryArtifacts={() => reviewState.openReview(["temporary_artifacts"])}
          onReviewTemporaryArtifacts={() => reviewState.openReview(["temporary_artifacts"])}
        />
      )}
    </>
  );
}

function StorageReviewSection({
  controller,
  reviewState,
  policyDirty,
  isAdmin,
  outcomeResult,
  outcomeMessage,
  outcomeSettingsSnapshot,
  outcomeBusyPolicyEnabled,
  outcomeCanContinue,
  cleanupRunId,
  latestRunId,
  onOpenHistory,
  onAnalyze,
  onContinue,
}: {
  controller: StorageMaintenanceController;
  reviewState: ReturnType<typeof useStorageReview>;
  policyDirty: boolean;
  isAdmin: boolean;
  outcomeResult: Record<string, unknown> | null;
  outcomeMessage: string;
  outcomeSettingsSnapshot?: unknown;
  outcomeBusyPolicyEnabled: boolean;
  outcomeCanContinue: boolean;
  cleanupRunId?: string;
  latestRunId?: string;
  onOpenHistory: (runId: string | null) => void;
  onAnalyze: () => void;
  onContinue: () => void;
}) {
  const reviewCleanupActive =
    controller.cleanupJob?.state === "queued" || controller.cleanupJob?.state === "running";
  return (
    <StorageCleanupReview
      open={reviewState.review.open}
      onOpenChange={(open) => {
        if (!open) reviewState.closeReview();
      }}
      options={reviewState.reviewOptions}
      selected={reviewState.review.selected}
      onSelectionChange={reviewState.onSelectionChange}
      policyDirty={policyDirty}
      invalidated={reviewState.review.invalidated}
      pending={reviewState.review.pending || reviewCleanupActive}
      outcome={reviewState.review.outcome}
      outcomeResult={outcomeResult}
      outcomeMessage={outcomeMessage}
      outcomeSettingsSnapshot={outcomeSettingsSnapshot}
      outcomeBusyPolicyEnabled={outcomeBusyPolicyEnabled}
      outcomeCanContinue={outcomeCanContinue}
      busy={controller.busy ?? null}
      isAdmin={isAdmin}
      onCancel={() => reviewState.closeReview()}
      onConfirm={() => void reviewState.submitReview()}
      onForceConfirm={() => void reviewState.submitForce()}
      onAnalyze={onAnalyze}
      onContinue={onContinue}
      onViewHistory={() => {
        const runId = cleanupRunId ?? latestRunId ?? null;
        reviewState.closeReview({ restoreFocus: false });
        onOpenHistory(runId);
      }}
      onClose={() => reviewState.closeReview()}
    />
  );
}

function maintenanceDiskState(controller: StorageMaintenanceController) {
  return {
    disk: controller.disk ?? null,
    loading: controller.loading?.disk,
    error: controller.sectionErrors?.disk,
  };
}

function maintenanceRunsState(controller: StorageMaintenanceController) {
  return {
    runs: controller.runs ?? [],
    loading: controller.loading?.runs,
    error: controller.sectionErrors?.runs,
  };
}

function maintenanceReviewRunIds(
  controller: StorageMaintenanceController,
  latestCleanup: ReturnType<typeof latestCleanupRun>,
) {
  return {
    cleanupRunId: controller.cleanupJob ? cleanupJobRunID(controller.cleanupJob) : undefined,
    latestRunId: latestCleanup?.id,
  };
}

function resolveController(
  provided: StorageMaintenanceController | undefined,
  hookController: StorageMaintenanceController,
): StorageMaintenanceController {
  return provided ?? hookController;
}

function useOverviewExpansion() {
  const [overviewExpanded, setOverviewExpanded] = useState(false);
  const [temporaryEntriesRequest, setTemporaryEntriesRequest] = useState(0);
  const toggleOverview = () => setOverviewExpanded((current) => !current);
  const onViewTemporary = () => {
    setOverviewExpanded(true);
    setTemporaryEntriesRequest((current) => current + 1);
  };
  return { overviewExpanded, toggleOverview, onViewTemporary, temporaryEntriesRequest };
}

function useHistoryFocus() {
  const [historyFocus, setHistoryFocus] = useState<StorageHistoryFocusRequest | undefined>(
    undefined,
  );
  const openHistory = (runId: string | null) => {
    setHistoryFocus((current) => ({ runId, revision: (current?.revision ?? 0) + 1 }));
  };
  return { historyFocus, openHistory };
}

function useStorageMaintenancePageState(
  active: boolean,
  providedController: StorageMaintenanceController | undefined,
) {
  const { t } = useTranslation();
  const hookController = useStorageMaintenance(providedController ? false : active);
  const controller = resolveController(providedController, hookController);
  const isAdmin = useIsAdmin();
  const readOnlyReason = isAdmin ? undefined : t("system:storageAdminOnly");
  const actionDisabledReason = storageActionDisabledReason(t, controller.pendingAction, isAdmin);
  const draftState = useStoragePolicyDraft(controller, isAdmin);
  const { overviewExpanded, toggleOverview, onViewTemporary, temporaryEntriesRequest } =
    useOverviewExpansion();
  const { historyFocus, openHistory } = useHistoryFocus();
  const reviewState = useStorageReview({
    controller,
    savedSettings: draftState.savedSettings,
    capabilities: draftState.capabilities as StorageCapabilities | null,
    policyDirty: draftState.dirty,
    validationIssues: draftState.validationIssues,
    isAdmin,
  });
  const controlsPending = policyControlsPending(controller.pendingAction, readOnlyReason);
  const diskState = maintenanceDiskState(controller);
  const runsState = maintenanceRunsState(controller);
  const latestCleanup = latestCleanupRun(runsState.runs);
  const reviewRunIds = maintenanceReviewRunIds(controller, latestCleanup);
  return {
    controller,
    isAdmin,
    readOnlyReason,
    actionDisabledReason,
    draftState,
    overviewExpanded,
    toggleOverview,
    onViewTemporary,
    temporaryEntriesRequest,
    historyFocus,
    openHistory,
    reviewState,
    controlsPending,
    diskState,
    runsState,
    latestCleanup,
    reviewRunIds,
    sizes: summarySizes(controller),
    policyLoading: controller.loading?.policy ?? !draftState.savedSettings,
    policyError:
      controller.sectionErrors?.policy ??
      (!draftState.savedSettings ? controller.sectionErrors?.overview : null),
  };
}

export function StorageMaintenanceSettings({
  active = true,
  controller: providedController,
}: {
  active?: boolean;
  controller?: StorageMaintenanceController;
}) {
  const state = useStorageMaintenancePageState(active, providedController);
  const {
    controller,
    isAdmin,
    readOnlyReason,
    actionDisabledReason,
    draftState,
    overviewExpanded,
    toggleOverview,
    onViewTemporary,
    temporaryEntriesRequest,
    historyFocus,
    openHistory,
    reviewState,
    controlsPending,
    diskState,
    runsState,
    latestCleanup,
    reviewRunIds,
    sizes,
    policyLoading,
    policyError,
  } = state;
  return (
    <div
      className="@container/storage min-w-0 space-y-3 max-md:space-y-1.5"
      data-testid="storage-settings-page"
    >
      <StorageActions
        controller={controller}
        disabledReason={actionDisabledReason}
        reviewDisabledReason={reviewState.reviewDisabledReason}
        onReview={(invoker) => reviewState.openReview(undefined, invoker)}
      />
      <StorageActionFeedback
        controller={controller}
        isAdmin={isAdmin}
        showBusy={!reviewState.review.open}
      />
      <StorageDiskCapacityCard {...diskState} onViewTemporary={onViewTemporary} />
      <StorageCleanupOutcome
        {...runsState}
        onOpenHistory={() => openHistory(latestCleanup?.id ?? null)}
      />
      <StoragePolicyState loading={policyLoading} error={policyError} />
      <StorageMaintenancePolicySection
        controller={controller}
        draft={draftState.draft}
        savedSettings={draftState.savedSettings}
        capabilities={draftState.capabilities as StorageCapabilities | null}
        controlsPending={controlsPending}
        readOnlyReason={readOnlyReason}
        sizes={sizes}
        validationIssues={draftState.validationIssues}
        revealIssue={draftState.revealIssue}
        reviewDisabledReason={reviewState.reviewDisabledReason}
        resetRevision={draftState.resetRevision}
        overviewExpanded={overviewExpanded}
        onToggleOverview={toggleOverview}
        temporaryEntriesRequest={temporaryEntriesRequest}
        reviewState={reviewState}
        actionDisabledReason={actionDisabledReason}
        setDraft={draftState.setDraft}
      />
      <StorageRunHistory
        {...runsState}
        focusRequest={historyFocus}
        onContinue={() => reviewState.openReview(["go_cache"])}
      />
      <StorageQuarantineSection
        controller={controller}
        disabledReason={actionDisabledReason}
        savedSettings={draftState.savedSettings}
      />
      <StorageReviewSection
        controller={controller}
        reviewState={reviewState}
        policyDirty={draftState.dirty}
        isAdmin={isAdmin}
        outcomeResult={reviewState.review.outcomeResult}
        outcomeMessage={reviewState.review.outcomeMessage}
        outcomeSettingsSnapshot={reviewState.review.outcomeSettingsSnapshot}
        outcomeBusyPolicyEnabled={reviewState.review.outcomeBusyPolicyEnabled}
        outcomeCanContinue={reviewState.review.outcomeCanContinue}
        cleanupRunId={reviewRunIds.cleanupRunId}
        latestRunId={reviewRunIds.latestRunId}
        onOpenHistory={openHistory}
        onAnalyze={() => void controller.analyze()}
        onContinue={() => void reviewState.continueReview()}
      />
    </div>
  );
}
