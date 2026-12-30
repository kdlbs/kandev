"use client";

import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import type { TFunction } from "i18next";
import { useQueryClient } from "@tanstack/react-query";
import { Button } from "@kandev/ui/button";
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@kandev/ui/alert-dialog";
import {
  Drawer,
  DrawerContent,
  DrawerDescription,
  DrawerHeader,
  DrawerTitle,
} from "@kandev/ui/drawer";
import { useIsAdmin } from "@/hooks/domains/auth/use-is-admin";
import { MAINTENANCE_PROGRESS_QUERY_KEY_PREFIX } from "@/hooks/domains/system/system-info-query";
import { useSystemJob } from "@/hooks/domains/system/use-system-jobs";
import { useActionFeedback } from "@/hooks/use-action-feedback";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { vacuumDatabase } from "@/lib/api/domains/system-api";
import { shrinkLimitsMet } from "@/lib/system/maintenance-shrink";
import type { CleanupStorageStatus } from "@/lib/types/database-cleanup";
import type { MaintenanceShrink } from "@/lib/types/system";
import { formatBytes } from "@/lib/utils/format-bytes";
import { JobProgressIndicator } from "./job-progress-indicator";

type DatabaseShrinkOptions = {
  storage: CleanupStorageStatus | null | undefined;
  onRefreshed: () => void;
  /** The finished-run suggestion from the maintenance status, when one is present. */
  finished: MaintenanceShrink | null | undefined;
};

export type DatabaseShrinkView = ReturnType<typeof useDatabaseShrink>;

/** The file size from the cleanup status, which the suggestion uses after a restart. */
function databaseSizeBytes(storage: CleanupStorageStatus): number | undefined {
  return (
    storage.database?.size_bytes ??
    storage.sources.find((source) => source.key === "database")?.size_bytes
  );
}

function isKnown(value: number | undefined): value is number {
  return typeof value === "number" && Number.isFinite(value);
}

const TERMINAL_JOB_STATES = new Set<string>(["succeeded", "failed", "cancelled"]);

/** Whether the file is SQLite and its unused space passes both limits. */
function offersShrink(storage: CleanupStorageStatus): boolean {
  const sqlite = (storage.driver ?? storage.database?.driver) === "sqlite";
  return sqlite && shrinkLimitsMet(databaseSizeBytes(storage), storage.reusable_bytes);
}

/** The reason the shrink cannot start, or null when the free space covers it. */
function capacityReason(storage: CleanupStorageStatus, t: TFunction): string | null {
  const free = storage.free_bytes;
  const need = storage.shrink_requirement_bytes;
  if (!isKnown(free) || !isKnown(need)) return t("system:maintenance.shrink.reasonUnknown");
  if (free < need) {
    return t("system:maintenance.shrink.reasonShort", {
      need: formatBytes(need),
      free: formatBytes(free),
    });
  }
  return null;
}

/**
 * The shrink state of one settings page. It offers a shrink to administrators
 * when both limits are met, and it keeps the job this page started on screen
 * after the limits stop being met. The shrink runs only after confirmation,
 * through the existing vacuum job.
 */
export function useDatabaseShrink({ storage, onRefreshed, finished }: DatabaseShrinkOptions) {
  const { t } = useTranslation();
  const isAdmin = useIsAdmin();
  const queryClient = useQueryClient();
  const [open, setOpen] = useState(false);
  const [jobId, setJobId] = useState<string | null>(null);
  const [startFailed, setStartFailed] = useState(false);
  const start = useActionFeedback();
  const job = useSystemJob(jobId);
  const refreshedJob = useRef<string | null>(null);

  useEffect(() => {
    if (!jobId || job?.state !== "succeeded" || refreshedJob.current === jobId) return;
    refreshedJob.current = jobId;
    void queryClient.invalidateQueries({ queryKey: MAINTENANCE_PROGRESS_QUERY_KEY_PREFIX });
    onRefreshed();
  }, [job?.state, jobId, onRefreshed, queryClient]);

  // The finished run carries a newer measurement than a status read before it ended.
  const offered = isAdmin && Boolean(storage && (finished || offersShrink(storage)));
  const reason = offered && storage ? capacityReason(storage, t) : null;
  // A started job that has not reached a terminal state still owns the database.
  const running = jobId !== null && !TERMINAL_JOB_STATES.has(job?.state ?? "queued");
  const pending = start.state === "pending";

  const confirm = async () => {
    if (pending || running) return;
    setStartFailed(false);
    const result = await start.run(() => vacuumDatabase());
    if (!result.ok) {
      setOpen(false);
      setStartFailed(true);
      return;
    }
    setJobId(result.value.job_id);
    setOpen(false);
  };

  return {
    offered,
    reason,
    reusable: formatBytes(finished?.reusable_bytes ?? storage?.reusable_bytes),
    finished: Boolean(finished),
    open,
    setOpen,
    jobId,
    job,
    startFailed,
    hasStatus: startFailed || jobId !== null,
    pending,
    running,
    confirm: () => void confirm(),
  };
}

/** The suggestion text, the reuse note, and the button that opens the confirmation. */
export function ShrinkSuggestion({ view }: { view: DatabaseShrinkView }) {
  const { t } = useTranslation();
  return (
    <div
      data-testid="database-shrink"
      className="flex flex-col gap-2 md:flex-row md:items-center md:justify-between md:gap-4"
    >
      <div className="min-w-0 space-y-1">
        <p className="text-sm">
          {view.finished
            ? t("system:maintenance.shrink.finishedLead", { size: view.reusable })
            : t("system:maintenance.shrink.unused", { size: view.reusable })}
        </p>
        <p className="text-xs text-muted-foreground">{t("system:maintenance.shrink.reuse")}</p>
      </div>
      <div className="flex shrink-0 flex-col items-start gap-1 md:items-end">
        <Button
          type="button"
          variant="outline"
          size="sm"
          className="max-md:h-11"
          disabled={view.reason !== null || view.running}
          onClick={() => view.setOpen(true)}
        >
          {t("system:maintenance.shrink.action")}
        </Button>
        {view.reason && <span className="text-xs text-muted-foreground">{view.reason}</span>}
      </div>
    </div>
  );
}

/** The outcome of a shrink this page started: a start failure, a failed job, or the job's progress. */
export function ShrinkStatus({ view }: { view: DatabaseShrinkView }) {
  const { t } = useTranslation();
  if (!view.hasStatus) return null;
  return (
    <div className="space-y-2" data-testid="database-shrink-status">
      {view.startFailed && (
        <p role="alert" className="text-sm text-destructive">
          {t("system:maintenance.shrink.startFailed")}
        </p>
      )}
      {view.job?.state === "failed" && (
        <p role="alert" className="text-sm text-destructive">
          {t("system:maintenance.shrink.jobFailed")}
        </p>
      )}
      {view.jobId && (
        <JobProgressIndicator
          kind="vacuum"
          jobId={view.jobId}
          successLabel={t("system:maintenance.shrink.succeeded")}
          testId="database-shrink-job"
        />
      )}
    </div>
  );
}

const SHEET_CLASS =
  "data-[vaul-drawer-direction=bottom]:h-auto data-[vaul-drawer-direction=bottom]:max-h-[calc(100dvh-1rem)] data-[vaul-drawer-direction=bottom]:mt-0 overflow-hidden";

/**
 * The confirmation for a two-line question: a 440px dialog on desktop and a
 * content-sized sheet with two equal buttons on phone.
 */
export function ShrinkDialog({ view }: { view: DatabaseShrinkView }) {
  const { t } = useTranslation();
  const { isMobile } = useResponsiveBreakpoint();
  const title = t("system:maintenance.shrink.dialogTitle");
  const description = t("system:maintenance.shrink.dialogDescription");
  const cancelLabel = t("system:maintenance.shrink.cancel");
  const confirm = (
    <Button
      type="button"
      className="max-md:h-11 max-md:flex-1"
      disabled={view.pending || view.running}
      onClick={view.confirm}
    >
      {t("system:maintenance.shrink.action")}
    </Button>
  );
  if (isMobile) {
    return (
      <Drawer open={view.open} onOpenChange={view.setOpen}>
        <DrawerContent data-testid="database-shrink-dialog-drawer" className={SHEET_CLASS}>
          <DrawerHeader className="px-5 pt-5 group-data-[vaul-drawer-direction=bottom]/drawer-content:text-left">
            <DrawerTitle className="text-base font-semibold">{title}</DrawerTitle>
            <DrawerDescription className="text-sm text-muted-foreground">
              {description}
            </DrawerDescription>
          </DrawerHeader>
          <div className="flex gap-2 px-5 pb-5 pt-4">
            <Button
              type="button"
              variant="outline"
              className="max-md:h-11 max-md:flex-1"
              onClick={() => view.setOpen(false)}
            >
              {cancelLabel}
            </Button>
            {confirm}
          </div>
        </DrawerContent>
      </Drawer>
    );
  }
  // Radix focuses the registered AlertDialogCancel when the dialog opens, so the
  // desktop cancel must be that control rather than a plain button.
  return (
    <AlertDialog open={view.open} onOpenChange={view.setOpen}>
      <AlertDialogContent data-testid="database-shrink-dialog" className="sm:max-w-[440px]">
        <AlertDialogHeader className="text-left sm:text-left">
          <AlertDialogTitle className="text-base">{title}</AlertDialogTitle>
          <AlertDialogDescription>{description}</AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel className="max-md:h-11 max-md:flex-1">{cancelLabel}</AlertDialogCancel>
          {confirm}
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
}
