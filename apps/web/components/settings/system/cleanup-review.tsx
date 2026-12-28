"use client";

import { useEffect, useRef, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { Checkbox } from "@kandev/ui/checkbox";
import { IconAlertTriangle, IconChevronRight } from "@tabler/icons-react";
import { generateUUID } from "@/lib/uuid";
import {
  CLEANUP_CATEGORY_ORDER,
  type CleanupCategoryId,
  type CleanupRunRequest,
  type CleanupSelection,
  type CleanupStorageStatus,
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
import { RetentionSkippedItems, skippedTotal } from "./retention-shared";

const TOOL_SKIP_LABEL = "system:toolPayload.skipReason";
const ROW_CLASS =
  "flex min-h-7 min-w-0 cursor-pointer items-start gap-2 text-sm max-md:min-h-11 [@media(pointer:coarse)]:min-h-11";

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
  return (
    <ul className="space-y-1" data-testid="cleanup-review-losses">
      {draft.categories
        .filter((category) => category.enabled && outcome.estimates[category.id]?.rows !== 0)
        .map((category) => (
          <li
            key={category.id}
            className="flex items-baseline justify-between gap-3 text-sm"
            data-testid={`cleanup-review-loss-${category.id}`}
          >
            <span className="min-w-0 break-words">{categoryLabel(category.id, t)}</span>
            <span className="shrink-0 tabular-nums">
              {formatBytes(outcome.estimates[category.id]?.logical_removal_bytes ?? 0)}
            </span>
          </li>
        ))}
    </ul>
  );
}

function EstimateDetailRow({
  id,
  outcome,
}: {
  id: CleanupCategoryId;
  outcome: CleanupAnalysisOutcome;
}) {
  const { t } = useTranslation();
  const estimate = outcome.estimates[id];
  if (!estimate) return null;
  const skipped = skippedTotal(estimate.skipped);
  return (
    <div data-testid={`database-cleanup-estimate-${id}`}>
      <p className="font-medium text-foreground">{categoryLabel(id, t)}</p>
      <p>
        {t("system:databaseCleanup.categoryEstimateDetails", {
          age: formatCleanupAge(estimate.age, t),
          cutoff: formatCutoff(estimate.cutoff) || t("system:databaseCleanup.updatedUnknown"),
          rows: estimate.rows,
          logical: formatBytes(estimate.logical_removal_bytes),
          allocated: formatBytes(estimate.allocated_bytes),
          external: formatBytes(estimate.external_storage_bytes),
        })}
      </p>
      {!estimate.complete && <p>{t("system:databaseCleanup.categoryIncomplete")}</p>}
      {skipped > 0 && estimate.skipped && (
        <RetentionSkippedItems skipped={estimate.skipped} labelKey={TOOL_SKIP_LABEL} />
      )}
    </div>
  );
}

function ReviewDetails({
  draft,
  outcome,
  backup,
  shrink,
  backupPath,
}: {
  draft: CleanupSelection;
  outcome: CleanupAnalysisOutcome;
  backup: boolean;
  shrink: boolean;
  backupPath?: string;
}) {
  const { t } = useTranslation();
  const skipped = skippedTotal(outcome.operation?.skipped);
  return (
    <details className="group text-xs text-muted-foreground" data-testid="cleanup-review-details">
      <summary
        className="flex min-h-7 cursor-pointer list-none items-center gap-1 text-sm marker:hidden max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
        data-testid="cleanup-review-details-summary"
      >
        <IconChevronRight
          className="h-4 w-4 transition-transform group-open:rotate-90"
          aria-hidden="true"
        />
        {t("system:databaseCleanup.analysisDetails")}
      </summary>
      <div className="space-y-2 break-words pl-5">
        <p data-testid="cleanup-review-impact-count">
          {t("system:databaseCleanup.reviewScope")}: {scopeLabel(draft.scope, t)} ·{" "}
          {t("system:databaseCleanup.selectedItems", { count: outcome.totalRows })}
        </p>
        {CLEANUP_CATEGORY_ORDER.filter((id) => outcome.estimates[id]?.enabled).map((id) => (
          <EstimateDetailRow key={id} id={id} outcome={outcome} />
        ))}
        {skipped > 0 && outcome.operation?.skipped && (
          <div>
            <p>{t("system:databaseCleanup.skipped", { count: skipped })}</p>
            <RetentionSkippedItems skipped={outcome.operation.skipped} labelKey={TOOL_SKIP_LABEL} />
          </div>
        )}
        {backup && (
          <p data-testid="cleanup-review-backup-destination">
            {backupPath
              ? t("system:databaseCleanup.reviewBackupDestination", { path: backupPath })
              : t("system:databaseCleanup.reviewBackupDestinationUnknown")}
          </p>
        )}
        <p data-testid="cleanup-review-warning">
          {t(
            backup
              ? "system:databaseCleanup.reviewRecoveryWithBackup"
              : "system:databaseCleanup.reviewRecoveryWithoutBackup",
          )}
        </p>
        {shrink && <p>{t("system:databaseCleanup.reviewShrinkHelp")}</p>}
      </div>
    </details>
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

function Warning({
  tone,
  testId,
  children,
}: {
  tone: "amber" | "destructive";
  testId: string;
  children: ReactNode;
}) {
  return (
    <p
      className={`flex items-start gap-1.5 pl-6 text-xs ${tone === "amber" ? "text-amber-600" : "text-destructive"}`}
      data-testid={testId}
    >
      <IconAlertTriangle className="mt-0.5 h-3.5 w-3.5 shrink-0" aria-hidden="true" />
      <span className="min-w-0 break-words">{children}</span>
    </p>
  );
}

function ChoiceRow({
  id,
  label,
  checked,
  disabled,
  onChange,
  space,
}: {
  id: "backup" | "shrink";
  label: string;
  checked: boolean;
  disabled: boolean;
  onChange: (checked: boolean) => void;
  space?: string | null;
}) {
  return (
    <label className={ROW_CLASS} data-testid={`cleanup-review-${id}-row`}>
      <Checkbox
        className="mt-0.5"
        checked={checked}
        disabled={disabled}
        onCheckedChange={(value) => onChange(value === true)}
        data-testid={`cleanup-review-${id}`}
      />
      <span className="flex min-w-0 flex-1 flex-col sm:flex-row sm:justify-between sm:gap-3">
        <span className="min-w-0 break-words">{label}</span>
        {space && (
          <span
            className="text-xs tabular-nums text-muted-foreground sm:text-right"
            data-testid={`cleanup-review-space-${id}`}
          >
            {space}
          </span>
        )}
      </span>
    </label>
  );
}

/** Shrink runs after the backup, so the backup's space is no longer free. */
export function shrinkSpaceLeft(
  storage: CleanupStorageStatus | null | undefined,
  backup: boolean,
): number | undefined {
  const { freeBytes, backupNeed } = reviewCapacity(storage);
  if (!knownBytes(freeBytes)) return undefined;
  if (!backup || !knownBytes(backupNeed)) return freeBytes;
  return Math.max(0, freeBytes - backupNeed);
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
  const { freeBytes, backupNeed, shrinkNeed } = reviewCapacity(storage);
  const left = shrinkSpaceLeft(storage, backup);
  const unknown = t("system:databaseCleanup.reviewSpaceUnknown");
  const backupSpace =
    knownBytes(freeBytes) && knownBytes(backupNeed)
      ? t("system:databaseCleanup.reviewSpaceNeed", {
          need: formatBytes(backupNeed),
          available: formatBytes(freeBytes),
        })
      : unknown;
  const shrinkSpace =
    knownBytes(left) && knownBytes(shrinkNeed)
      ? t(
          backup
            ? "system:databaseCleanup.reviewSpaceLeft"
            : "system:databaseCleanup.reviewSpaceNeed",
          { need: formatBytes(shrinkNeed), available: formatBytes(left) },
        )
      : unknown;
  const shrinkShort = shrink && knownBytes(left) && knownBytes(shrinkNeed) && left < shrinkNeed;
  return (
    <div className="space-y-2 border-t pt-3" data-testid="cleanup-review-options">
      <ChoiceRow
        id="backup"
        label={t("system:databaseCleanup.reviewBackup")}
        checked={backup}
        disabled={pending}
        onChange={onBackupChange}
        space={backup ? backupSpace : null}
      />
      {reviewBackupBlocked(storage, backup) && (
        <Warning tone="destructive" testId="cleanup-review-backup-blocked">
          {t("system:databaseCleanup.reviewSpaceBackupInsufficient")}
        </Warning>
      )}
      {!backup && (
        <label className={`${ROW_CLASS} pl-6`} data-testid="cleanup-review-skip-ack-row">
          <Checkbox
            className="mt-0.5"
            checked={skipAck}
            disabled={pending}
            onCheckedChange={(checked) => onSkipAckChange(checked === true)}
            data-testid="cleanup-review-skip-ack"
          />
          <span>{t("system:databaseCleanup.reviewSkipAcknowledgement")}</span>
        </label>
      )}
      <ChoiceRow
        id="shrink"
        label={t("system:databaseCleanup.reviewShrink")}
        checked={shrink}
        disabled={pending}
        onChange={onShrinkChange}
        space={shrinkSpace}
      />
      {shrinkShort && (
        <Warning tone="amber" testId="cleanup-review-shrink-warning">
          {t(
            backup
              ? "system:databaseCleanup.reviewShrinkAfterBackup"
              : "system:databaseCleanup.reviewShrinkNoSpace",
          )}
        </Warning>
      )}
    </div>
  );
}

function ReviewContent(props: {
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
  const { draft, outcome, errorText, storage } = props;
  return (
    <div className="space-y-3">
      <ReviewLosses draft={draft} outcome={outcome} />
      <p className="text-xs text-muted-foreground" data-testid="cleanup-review-protected">
        {t("system:databaseCleanup.reviewAlwaysKept")}
      </p>
      {draft.scope === "inactive" && (
        <p className="text-xs text-amber-600" data-testid="cleanup-review-wider-scope">
          {t("system:databaseCleanup.reviewWiderScope")}
        </p>
      )}
      <ReviewOptions {...props} />
      {errorText && (
        <p
          role="alert"
          className="break-words text-sm text-destructive"
          data-testid="cleanup-review-error"
        >
          {errorText}
        </p>
      )}
      <ReviewDetails
        draft={draft}
        outcome={outcome}
        backup={props.backup}
        shrink={props.shrink}
        backupPath={reviewCapacity(storage).backupPath}
      />
    </div>
  );
}

function ReviewFooter({
  pending,
  canConfirm,
  size,
  onBack,
  onConfirm,
}: {
  pending: boolean;
  canConfirm: boolean;
  size: string;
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
        {t("system:databaseCleanup.reviewConfirm", { size })}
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
  const size = formatBytes(outcome.selectedBytes);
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
      title={t("system:databaseCleanup.reviewTitle", { size })}
      description={t("system:databaseCleanup.reviewDescription")}
      testIdBase="cleanup-review"
      footer={
        <ReviewFooter
          pending={pending}
          canConfirm={canConfirm}
          size={size}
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
