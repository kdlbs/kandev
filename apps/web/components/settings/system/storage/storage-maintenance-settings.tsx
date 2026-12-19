"use client";

import { useState } from "react";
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
  StorageCleanupOutcome,
  StorageRunHistory,
  type StorageHistoryFocusRequest,
} from "./storage-run-history";
import { StoragePolicyCard } from "./storage-policy-card-root";
import { StorageQuarantineCard } from "./storage-quarantine-card";
import { StorageCleanupReview } from "./storage-cleanup-review";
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
  overviewExpanded,
  onToggleOverview,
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
  overviewExpanded: boolean;
  onToggleOverview: () => void;
  reviewState: ReturnType<typeof useStorageReview>;
  actionDisabledReason?: string;
  setDraft: ReturnType<typeof useStoragePolicyDraft>["setDraft"];
}) {
  const latestCleanup = latestCleanupRun(controller.runs ?? []);
  return (
    <>
      {draft && savedSettings && capabilities && (
        <StoragePolicyCard
          settings={draft}
          savedSettings={savedSettings}
          capabilities={capabilities}
          pending={controlsPending}
          pendingReason={readOnlyReason}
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
          disabledReason={actionDisabledReason}
          latestGoCacheRun={latestCleanup ?? undefined}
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
  cleanupJobId,
  latestRunId,
  onOpenHistory,
}: {
  controller: StorageMaintenanceController;
  reviewState: ReturnType<typeof useStorageReview>;
  policyDirty: boolean;
  isAdmin: boolean;
  cleanupJobId?: string;
  latestRunId?: string;
  onOpenHistory: (runId: string | null) => void;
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
      busy={controller.busy ?? null}
      isAdmin={isAdmin}
      onCancel={reviewState.closeReview}
      onConfirm={() => void reviewState.submitReview()}
      onForceConfirm={() => void reviewState.submitForce()}
      onViewHistory={() => {
        const runId = cleanupJobId ?? latestRunId ?? null;
        reviewState.closeReview();
        onOpenHistory(runId);
      }}
      onClose={reviewState.closeReview}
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
  return { cleanupJobId: controller.cleanupJob?.id, latestRunId: latestCleanup?.id };
}

function resolveController(
  provided: StorageMaintenanceController | undefined,
  hookController: StorageMaintenanceController,
): StorageMaintenanceController {
  return provided ?? hookController;
}

function useOverviewExpansion() {
  const [overviewExpanded, setOverviewExpanded] = useState(false);
  const toggleOverview = () => setOverviewExpanded((current) => !current);
  const onViewTemporary = () => {
    setOverviewExpanded(true);
    window.setTimeout(() => {
      document
        .querySelector('[data-storage-focus-id="trigger"][data-testid$="system-temporary-trigger"]')
        ?.scrollIntoView({ block: "nearest" });
    }, 0);
  };
  return { overviewExpanded, toggleOverview, onViewTemporary };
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

export function StorageMaintenanceSettings({
  active = true,
  controller: providedController,
}: {
  active?: boolean;
  controller?: StorageMaintenanceController;
}) {
  const { t } = useTranslation();
  const hookController = useStorageMaintenance(providedController ? false : active);
  const controller = resolveController(providedController, hookController);
  const isAdmin = useIsAdmin();
  const readOnlyReason = isAdmin ? undefined : t("system:storageAdminOnly");
  const actionDisabledReason = storageActionDisabledReason(t, controller.pendingAction, isAdmin);
  const draftState = useStoragePolicyDraft(controller, isAdmin);
  const { overviewExpanded, toggleOverview, onViewTemporary } = useOverviewExpansion();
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
  const sizes = summarySizes(controller);
  return (
    <div
      className="@container/storage min-w-0 space-y-3 max-md:space-y-2"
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
        overviewExpanded={overviewExpanded}
        onToggleOverview={toggleOverview}
        reviewState={reviewState}
        actionDisabledReason={actionDisabledReason}
        setDraft={draftState.setDraft}
      />
      <StorageRunHistory {...runsState} focusRequest={historyFocus} />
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
        cleanupJobId={reviewRunIds.cleanupJobId}
        latestRunId={reviewRunIds.latestRunId}
        onOpenHistory={openHistory}
      />
    </div>
  );
}
