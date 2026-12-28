"use client";

import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { Checkbox } from "@kandev/ui/checkbox";
import { generateUUID } from "@/lib/uuid";
import type {
  CleanupRunRequest,
  CleanupSelection,
  CleanupStorageStatus,
} from "@/lib/types/database-cleanup";
import { formatBytes } from "@/lib/utils/format-bytes";
import { formatDateTime } from "@/lib/i18n/formats";
import { settingsActionClassName } from "@/components/settings/settings-control";
import { CleanupDialogShell } from "./cleanup-dialog-shell";
import {
  categoryLabel,
  formatCleanupAge,
  scopeLabel,
  type CleanupAnalysisOutcome,
} from "./cleanup-model";

function formatCutoff(value: string | undefined): string {
  if (!value) return "";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  return formatDateTime(date, { dateStyle: "short", timeStyle: "short" });
}

function ReviewLosses({
  draft,
  outcome,
}: {
  draft: CleanupSelection;
  outcome: CleanupAnalysisOutcome;
}) {
  const { t } = useTranslation();
  const enabled = draft.categories.filter((category) => category.enabled);
  return (
    <div className="space-y-2" data-testid="cleanup-review-losses">
      <p className="text-sm font-medium">{t("system:databaseCleanup.reviewLosses")}</p>
      <ul className="space-y-1">
        {enabled.map((category) => {
          const estimate = outcome.estimates[category.id];
          const age = category.age ?? draft.age;
          const cutoff = formatCutoff(estimate?.cutoff);
          return (
            <li
              key={category.id}
              className="grid grid-cols-[minmax(0,1fr)_auto_auto] items-center gap-x-3 py-1 text-sm"
              data-testid={`cleanup-review-loss-${category.id}`}
            >
              <div className="min-w-0">
                <p className="break-words font-medium">{categoryLabel(category.id, t)}</p>
                <p className="break-words text-xs text-muted-foreground">
                  {formatCleanupAge(age, t)}
                  {cutoff ? ` · ${t("system:databaseCleanup.reviewCutoff", { cutoff })}` : ""}
                </p>
              </div>
              <span className="min-w-0 text-right text-xs text-muted-foreground tabular-nums">
                {t("system:databaseCleanup.selectedItems", { count: estimate?.rows ?? 0 })}
              </span>
              <span className="w-16 shrink-0 text-right font-mono text-xs tabular-nums">
                {formatBytes(estimate?.logical_removal_bytes ?? 0)}
              </span>
            </li>
          );
        })}
      </ul>
    </div>
  );
}

function ReviewImpact({ outcome }: { outcome: CleanupAnalysisOutcome }) {
  const { t } = useTranslation();
  return (
    <div className="border-b pb-3" data-testid="cleanup-review-impact">
      <p className="text-base font-semibold" data-testid="cleanup-review-impact-size">
        {t("system:databaseCleanup.selectedEstimate", { size: formatBytes(outcome.selectedBytes) })}
      </p>
      <p className="text-sm text-muted-foreground" data-testid="cleanup-review-impact-count">
        {t("system:databaseCleanup.selectedItems", { count: outcome.totalRows })}
      </p>
    </div>
  );
}

type ReviewCapacity = {
  backupPath?: string;
  freeBytes?: number;
  backupNeed?: number;
  shrinkNeed?: number;
};

function reviewCapacity(storage: CleanupStorageStatus | null | undefined): ReviewCapacity {
  return {
    backupPath: storage?.backup_directory ?? storage?.database?.backup_directory,
    freeBytes: storage?.free_bytes,
    backupNeed: storage?.backup_requirement_bytes,
    shrinkNeed: storage?.shrink_requirement_bytes,
  };
}

function knownBytes(value: number | undefined): value is number {
  return typeof value === "number" && Number.isFinite(value);
}

export function reviewBackupBlocked(
  storage: CleanupStorageStatus | null | undefined,
  backup: boolean,
): boolean {
  if (!backup) return false;
  const capacity = reviewCapacity(storage);
  return (
    knownBytes(capacity.freeBytes) &&
    knownBytes(capacity.backupNeed) &&
    capacity.freeBytes < capacity.backupNeed
  );
}

function backupSpaceKey(capacity: ReviewCapacity, backup: boolean): string {
  if (!backup) return "system:databaseCleanup.reviewSpaceBackupSkipped";
  if (!knownBytes(capacity.freeBytes) || !knownBytes(capacity.backupNeed)) {
    return "system:databaseCleanup.reviewSpaceBackupUnknown";
  }
  if (capacity.freeBytes < capacity.backupNeed) {
    return "system:databaseCleanup.reviewSpaceBackupInsufficient";
  }
  return "system:databaseCleanup.reviewSpaceBackupNeed";
}

function shrinkSpaceKey(capacity: ReviewCapacity, shrink: boolean): string {
  if (!shrink) return "system:databaseCleanup.reviewSpaceShrinkSkipped";
  if (!knownBytes(capacity.freeBytes) || !knownBytes(capacity.shrinkNeed)) {
    return "system:databaseCleanup.reviewSpaceShrinkUnknown";
  }
  if (capacity.freeBytes < capacity.shrinkNeed) {
    return "system:databaseCleanup.reviewSpaceShrinkInsufficient";
  }
  return "system:databaseCleanup.reviewSpaceShrinkNeed";
}

function BackupSpaceStatus({
  backup,
  storage,
}: {
  backup: boolean;
  storage?: CleanupStorageStatus | null;
}) {
  const { t } = useTranslation();
  const capacity = reviewCapacity(storage);
  const values = { need: "", available: "" };
  if (knownBytes(capacity.freeBytes)) values.available = formatBytes(capacity.freeBytes);
  if (knownBytes(capacity.backupNeed)) values.need = formatBytes(capacity.backupNeed);
  return (
    <p
      className={
        capacity.freeBytes !== undefined &&
        capacity.backupNeed !== undefined &&
        backup &&
        capacity.freeBytes < capacity.backupNeed
          ? "text-xs text-destructive"
          : "text-xs text-muted-foreground"
      }
      data-testid="cleanup-review-space-backup"
    >
      {t(backupSpaceKey(capacity, backup), values)}
    </p>
  );
}

function ShrinkSpaceStatus({
  shrink,
  storage,
}: {
  shrink: boolean;
  storage?: CleanupStorageStatus | null;
}) {
  const { t } = useTranslation();
  const capacity = reviewCapacity(storage);
  const values = {
    need: knownBytes(capacity.shrinkNeed) ? formatBytes(capacity.shrinkNeed) : "",
    available: knownBytes(capacity.freeBytes) ? formatBytes(capacity.freeBytes) : "",
  };
  return (
    <p
      className={
        knownBytes(capacity.freeBytes) &&
        knownBytes(capacity.shrinkNeed) &&
        shrink &&
        capacity.freeBytes < capacity.shrinkNeed
          ? "text-xs text-amber-600"
          : "text-xs text-muted-foreground"
      }
      data-testid="cleanup-review-space-shrink"
    >
      {t(shrinkSpaceKey(capacity, shrink), values)}
    </p>
  );
}

function ReviewOptions({
  backup,
  onBackupChange,
  skipAck,
  onSkipAckChange,
  shrink,
  onShrinkChange,
  pending,
  storage,
}: {
  backup: boolean;
  onBackupChange: (checked: boolean) => void;
  skipAck: boolean;
  onSkipAckChange: (checked: boolean) => void;
  shrink: boolean;
  onShrinkChange: (checked: boolean) => void;
  pending: boolean;
  storage?: CleanupStorageStatus | null;
}) {
  const { t } = useTranslation();
  const capacity = reviewCapacity(storage);
  const rowClass =
    "flex min-h-7 cursor-pointer items-start gap-2 text-sm max-md:min-h-11 [@media(pointer:coarse)]:min-h-11";
  return (
    <div className="space-y-3" data-testid="cleanup-review-options">
      <div className="space-y-1">
        <label className={rowClass} data-testid="cleanup-review-backup-row">
          <Checkbox
            checked={backup}
            disabled={pending}
            onCheckedChange={(checked) => onBackupChange(checked === true)}
            data-testid="cleanup-review-backup"
          />
          <span>{t("system:databaseCleanup.reviewBackup")}</span>
        </label>
        <p className="pl-6 text-xs text-muted-foreground" data-testid="cleanup-review-backup-help">
          {t(
            backup
              ? "system:databaseCleanup.reviewBackupHelp"
              : "system:databaseCleanup.reviewBackupSkipHelp",
          )}
        </p>
        {backup && (
          <p
            className="pl-6 break-words text-xs text-muted-foreground"
            data-testid="cleanup-review-backup-destination"
          >
            {capacity.backupPath
              ? t("system:databaseCleanup.reviewBackupDestination", { path: capacity.backupPath })
              : t("system:databaseCleanup.reviewBackupDestinationUnknown")}
          </p>
        )}
        {!backup && (
          <label className={`${rowClass} pl-6`} data-testid="cleanup-review-skip-ack-row">
            <Checkbox
              checked={skipAck}
              disabled={pending}
              onCheckedChange={(checked) => onSkipAckChange(checked === true)}
              data-testid="cleanup-review-skip-ack"
            />
            <span>{t("system:databaseCleanup.reviewSkipAcknowledgement")}</span>
          </label>
        )}
        <div className="space-y-1 pl-6">
          <BackupSpaceStatus backup={backup} storage={storage} />
          <p
            className="break-words text-xs text-muted-foreground"
            data-testid="cleanup-review-warning"
          >
            {t(
              backup
                ? "system:databaseCleanup.reviewRecoveryWithBackup"
                : "system:databaseCleanup.reviewRecoveryWithoutBackup",
            )}
          </p>
        </div>
      </div>
      <div className="space-y-1">
        <label className={rowClass} data-testid="cleanup-review-shrink-row">
          <Checkbox
            checked={shrink}
            disabled={pending}
            onCheckedChange={(checked) => onShrinkChange(checked === true)}
            data-testid="cleanup-review-shrink"
          />
          <span>{t("system:databaseCleanup.reviewShrink")}</span>
        </label>
        <p className="pl-6 text-xs text-muted-foreground">
          {t("system:databaseCleanup.reviewShrinkHelp")}
        </p>
        <p className="pl-6">
          <ShrinkSpaceStatus shrink={shrink} storage={storage} />
        </p>
      </div>
    </div>
  );
}

function ReviewContent({
  draft,
  outcome,
  backup,
  onBackupChange,
  skipAck,
  onSkipAckChange,
  shrink,
  onShrinkChange,
  pending,
  errorText,
  storage,
}: {
  draft: CleanupSelection;
  outcome: CleanupAnalysisOutcome;
  backup: boolean;
  onBackupChange: (checked: boolean) => void;
  skipAck: boolean;
  onSkipAckChange: (checked: boolean) => void;
  shrink: boolean;
  onShrinkChange: (checked: boolean) => void;
  pending: boolean;
  errorText: string | null;
  storage?: CleanupStorageStatus | null;
}) {
  const { t } = useTranslation();
  return (
    <div className="space-y-4">
      <ReviewImpact outcome={outcome} />
      <div className="space-y-1">
        <p className="text-sm font-medium">{t("system:databaseCleanup.reviewScope")}</p>
        <p className="text-sm">{scopeLabel(draft.scope, t)}</p>
        {draft.scope === "inactive" && (
          <p className="text-xs text-amber-600" data-testid="cleanup-review-wider-scope">
            {t("system:databaseCleanup.reviewWiderScope")}
          </p>
        )}
      </div>
      <ReviewLosses draft={draft} outcome={outcome} />
      <p className="rounded-md border px-3 py-2 text-xs" data-testid="cleanup-review-protected">
        {t("system:databaseCleanup.reviewAlwaysKept")}
      </p>
      <ReviewOptions
        backup={backup}
        onBackupChange={onBackupChange}
        skipAck={skipAck}
        onSkipAckChange={onSkipAckChange}
        shrink={shrink}
        onShrinkChange={onShrinkChange}
        pending={pending}
        storage={storage}
      />
      {errorText && (
        <p
          role="alert"
          className="break-words text-sm text-destructive"
          data-testid="cleanup-review-error"
        >
          {errorText}
        </p>
      )}
    </div>
  );
}

function ReviewFooter({
  pending,
  canConfirm,
  onBack,
  onConfirm,
}: {
  pending: boolean;
  canConfirm: boolean;
  onBack: () => void;
  onConfirm: () => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="flex flex-col gap-2 sm:flex-row sm:justify-end">
      <Button
        variant="outline"
        className={settingsActionClassName("cursor-pointer")}
        onClick={onBack}
        disabled={pending}
        data-testid="cleanup-review-back"
      >
        {t("common:cancel")}
      </Button>
      <Button
        className={settingsActionClassName("cursor-pointer")}
        disabled={!canConfirm || pending}
        onClick={onConfirm}
        data-testid="cleanup-review-confirm"
      >
        {t("system:databaseCleanup.reviewConfirm")}
      </Button>
      {pending && (
        <span role="status" className="self-center text-xs text-muted-foreground">
          {t("system:databaseCleanup.reviewRunning")}
        </span>
      )}
    </div>
  );
}

export type CleanupReviewProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  draft: CleanupSelection;
  outcome: CleanupAnalysisOutcome;
  pending: boolean;
  errorText: string | null;
  storage?: CleanupStorageStatus | null;
  onConfirm: (request: CleanupRunRequest) => Promise<void> | void;
};

export function CleanupReview({
  open,
  onOpenChange,
  draft,
  outcome,
  pending,
  errorText,
  storage,
  onConfirm,
}: CleanupReviewProps) {
  const { t } = useTranslation();
  const [backup, setBackup] = useState(true);
  const [skipAck, setSkipAck] = useState(false);
  const [shrink, setShrink] = useState(false);
  const requestRef = useRef<{ previewId: string; requestId: string } | null>(null);
  useEffect(() => {
    if (!open) return;
    setBackup(true);
    setSkipAck(false);
    setShrink(false);
  }, [open, outcome.previewId]);
  const previewId = outcome.previewId;
  const backupBlocked = reviewBackupBlocked(storage, backup);
  const canConfirm = Boolean(previewId) && !pending && (backup || skipAck) && !backupBlocked;
  const confirm = () => {
    if (!previewId || !canConfirm) return;
    if (requestRef.current?.previewId !== previewId) {
      requestRef.current = { previewId, requestId: generateUUID() };
    }
    void onConfirm({
      preview_id: previewId,
      request_id: requestRef.current.requestId,
      backup_choice: backup ? "backup" : "skip",
      shrink,
    });
  };
  const setBackupChoice = (checked: boolean) => {
    setBackup(checked);
    if (checked) setSkipAck(false);
    requestRef.current = null;
  };
  const setShrinkChoice = (checked: boolean) => {
    setShrink(checked);
    requestRef.current = null;
  };
  return (
    <CleanupDialogShell
      open={open}
      onOpenChange={onOpenChange}
      title={t("system:databaseCleanup.reviewTitle")}
      description={t("system:databaseCleanup.reviewDescription")}
      testIdBase="cleanup-review"
      footer={
        <ReviewFooter
          pending={pending}
          canConfirm={canConfirm}
          onBack={() => onOpenChange(false)}
          onConfirm={confirm}
        />
      }
    >
      <ReviewContent
        draft={draft}
        outcome={outcome}
        backup={backup}
        onBackupChange={setBackupChoice}
        skipAck={skipAck}
        onSkipAckChange={setSkipAck}
        shrink={shrink}
        onShrinkChange={setShrinkChoice}
        pending={pending}
        errorText={errorText}
        storage={storage}
      />
    </CleanupDialogShell>
  );
}
