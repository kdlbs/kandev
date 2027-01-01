"use client";

import type { ComponentProps, ReactNode } from "react";
import { Alert, AlertDescription, AlertTitle } from "@kandev/ui/alert";
import { Spinner } from "@kandev/ui/spinner";
import { IconAlertTriangle, IconCheck, IconRefresh, IconTrash } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import type { StorageBusyState } from "@/hooks/domains/system/use-storage-maintenance";
import type { SystemJob } from "@/lib/types/system";
import { SettingsTarget } from "../../settings-target";
import { SYSTEM_SETTINGS_TARGETS } from "@/lib/settings-discovery/catalog/system";
import { StorageActionButton } from "./storage-action-button";
import type { StorageMaintenanceController } from "./storage-maintenance-controller";

/** Keeps one live job status outside a button with a stable accessible name. */
function StorageJobButton({
  job,
  idleLabel,
  activeLabel,
  successLabel,
  failedLabel,
  idleIcon,
  ...buttonProps
}: {
  job?: SystemJob;
  idleLabel: string;
  activeLabel: string;
  successLabel: string;
  failedLabel: string;
  idleIcon: ReactNode;
} & ComponentProps<typeof StorageActionButton>) {
  let icon = idleIcon;
  let label = idleLabel;
  if (job?.state === "queued" || job?.state === "running") {
    icon = <Spinner className="size-4" aria-hidden="true" />;
    label = activeLabel;
  } else if (job?.state === "succeeded") {
    icon = <IconCheck className="size-4" />;
    label = successLabel;
  } else if (job?.state === "failed") {
    icon = <IconAlertTriangle className="size-4" />;
    label = failedLabel;
  }
  return (
    <>
      <StorageActionButton {...buttonProps} aria-label={idleLabel} data-job-state={job?.state}>
        {icon}
        <span className="min-w-0 [overflow-wrap:anywhere]">{label}</span>
      </StorageActionButton>
      <span role="status" className="sr-only">
        {job ? label : null}
      </span>
    </>
  );
}

export function StorageActions({
  controller,
  disabledReason,
  reviewDisabledReason,
  onReview,
}: {
  controller: StorageMaintenanceController;
  disabledReason?: string;
  reviewDisabledReason?: string;
  onReview: (invoker: HTMLElement | null) => void;
}) {
  const { t } = useTranslation();
  const analysisActive =
    controller.analysisJob?.state === "queued" || controller.analysisJob?.state === "running";
  return (
    <SettingsTarget
      targetId={SYSTEM_SETTINGS_TARGETS.storageActions}
      className="flex min-w-0 flex-col gap-2"
      data-testid="storage-actions"
    >
      <div
        className="grid min-w-0 grid-cols-2 gap-2 @[32rem]/storage:flex @[32rem]/storage:justify-end"
        data-testid="storage-actions-buttons"
      >
        <div className="flex min-w-0" data-testid="storage-analyze-control">
          <StorageJobButton
            variant="outline"
            fullWidth
            className="h-auto min-h-7 whitespace-normal py-1 max-md:h-auto max-md:min-h-11 [@media(pointer:coarse)]:h-auto [@media(pointer:coarse)]:min-h-11"
            disabledReason={
              disabledReason ?? (analysisActive ? t("system:storageAnalysisRunning") : undefined)
            }
            onClick={() => void controller.analyze()}
            data-testid="storage-analyze"
            job={controller.analysisJob}
            idleLabel={t("system:storageAnalyze")}
            activeLabel={t("system:storageAnalyzing")}
            successLabel={t("system:storageAnalysisComplete")}
            failedLabel={t("system:storageAnalysisFailed")}
            idleIcon={<IconRefresh className="size-4" />}
          />
        </div>
        <div className="flex min-w-0" data-testid="storage-review-control">
          <StorageActionButton
            fullWidth
            className="h-auto min-h-7 whitespace-normal py-1 max-md:h-auto max-md:min-h-11 [@media(pointer:coarse)]:h-auto [@media(pointer:coarse)]:min-h-11"
            focusId="storage-review-open"
            disabledReason={disabledReason ?? reviewDisabledReason}
            onClick={(event) => onReview(event.currentTarget)}
            data-testid="storage-review-open"
          >
            <IconTrash className="size-4" />{" "}
            <span className="min-w-0 [overflow-wrap:anywhere]">
              {t("system:storageReviewCleanup")}
            </span>
          </StorageActionButton>
        </div>
      </div>
      {reviewDisabledReason && !disabledReason && (
        <p
          className="text-right text-xs text-muted-foreground"
          data-testid="storage-review-dirty-hint"
        >
          {reviewDisabledReason}
        </p>
      )}
    </SettingsTarget>
  );
}

function StorageBusyFeedback({
  busy,
  isAdmin,
  onRunAnyway,
}: {
  busy: StorageBusyState;
  isAdmin: boolean;
  onRunAnyway: () => void;
}) {
  const { t } = useTranslation();
  return (
    <Alert variant="destructive" data-testid="storage-busy">
      <IconAlertTriangle className="size-4" />
      <AlertTitle>{t("system:storageBusyTitle")}</AlertTitle>
      <AlertDescription className="break-words">
        <p>{t("system:storageBusyIntro")}</p>
        <ul className="mt-2 list-disc space-y-1 pl-5">
          {busy.resources.map((resource) => (
            <li key={resource.kind}>{resource.label}</li>
          ))}
        </ul>
        {busy.forceAvailable && isAdmin && (
          <>
            <p className="mt-3">{t("system:storageBusyForceHint")}</p>
            <StorageActionButton
              variant="outline"
              className="mt-3 w-full sm:w-auto"
              onClick={onRunAnyway}
              data-testid="storage-run-anyway"
            >
              {t("system:storageRunAnyway")}
            </StorageActionButton>
          </>
        )}
      </AlertDescription>
    </Alert>
  );
}

export function StorageActionFeedback({
  controller,
  isAdmin,
  showBusy,
}: {
  controller: StorageMaintenanceController;
  isAdmin: boolean;
  showBusy: boolean;
}) {
  const { t } = useTranslation();
  // The save bar reports policy saves next to the draft they belong to.
  if (controller.pendingAction === "save" || controller.persistenceSaveFailed) return null;
  if (controller.pendingAction === "adopt") {
    return (
      <Alert role="status" aria-live="polite" data-testid="storage-policy-save-status">
        <Spinner className="size-4" aria-hidden="true" />
        <AlertDescription>
          {controller.persistenceRetrying
            ? t("system:storagePersistenceRetrying")
            : t("system:storagePersistenceSaving")}
        </AlertDescription>
      </Alert>
    );
  }
  if (controller.busy && showBusy) {
    return (
      <StorageBusyFeedback
        busy={controller.busy}
        isAdmin={isAdmin}
        onRunAnyway={() => void controller.runAnyway()}
      />
    );
  }
  if (!controller.error) return null;
  return (
    <Alert variant="destructive" data-testid="storage-error">
      <IconAlertTriangle className="size-4" />
      <AlertTitle>{t("system:storageActionFailed")}</AlertTitle>
      <AlertDescription className="break-words">{controller.error}</AlertDescription>
    </Alert>
  );
}
