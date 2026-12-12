"use client";

import { useTranslation } from "react-i18next";
import type { ReactNode } from "react";
import { IconLoader2 } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Checkbox } from "@kandev/ui/checkbox";
import type {
  RuntimeBatchTarget,
  RuntimePreviewFailure,
  RuntimeUpdateBatchState,
} from "@/lib/agents/runtime-update-batch";
import type { RuntimeUpdateManagerRow } from "@/lib/agents/runtime-update-manager";
import { nativeCheckReasonKey } from "@/lib/agent-runtime-update";
import { RuntimeGuidanceAction } from "./agent-runtime-policies";

export type RuntimeUpdateBulkProps = {
  batch: RuntimeUpdateBatchState;
  reviewRows: RuntimeBatchTarget[];
  reviewKeys: ReadonlySet<string>;
  previewFailures: Record<string, RuntimePreviewFailure>;
  reviewLoading: boolean;
  selection: ReadonlySet<string>;
  allSelected: boolean;
  onToggleSelected: (key: string, selected: boolean) => void;
  onSelectAll: (selected: boolean) => void;
  onStart: (eligibleKeys: ReadonlySet<string>) => void;
  onRetryFailed: () => void;
  onRefreshStatus: () => void;
  onRetryPreviews: () => void;
};

export type RuntimeRowListProps = {
  rows: RuntimeUpdateManagerRow[];
  isMobile: boolean;
  onOpenRuntime: (agentName: string, opener?: HTMLElement) => void;
  individualErrors: Record<string, string | undefined>;
  bulk?: RuntimeUpdateBulkProps;
  /** Failed previews among the rows visible in this list. */
  previewFailureCount?: number;
  /** Inventory refresh or status load that blocks another check. */
  previewCheckPending?: boolean;
};

function GuidanceRowActions({
  row,
  manage,
  onOpenRuntime,
}: {
  row: RuntimeUpdateManagerRow;
  manage: ReactNode;
  onOpenRuntime: (agentName: string, opener?: HTMLElement) => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="flex flex-wrap items-center gap-2">
      {row.individualActionable && manage}
      <RuntimeGuidanceAction status={row.status} />
      <Button
        type="button"
        variant="ghost"
        className="min-h-7 cursor-pointer max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
        onClick={(event) =>
          onOpenRuntime(row.status.agent_name, event.currentTarget as HTMLElement)
        }
        data-testid={`runtime-details-${row.status.agent_name}`}
      >
        {t("agents:runtimeReviewDetails")}
      </Button>
    </div>
  );
}

function ManageVersionsButton({
  row,
  onOpenRuntime,
  variant = "outline",
}: {
  row: RuntimeUpdateManagerRow;
  onOpenRuntime: (agentName: string, opener?: HTMLElement) => void;
  variant?: "outline" | "default";
}) {
  const { t } = useTranslation();
  const { status } = row;
  return (
    <Button
      type="button"
      variant={variant}
      className="min-h-7 cursor-pointer max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
      onClick={(event) => onOpenRuntime(status.agent_name, event.currentTarget as HTMLElement)}
      data-testid={`runtime-manage-versions-${status.agent_name}`}
    >
      {t(status.managed_fallback ? "agents:runtimeFallbackManage" : "agents:runtimeManage")}
    </Button>
  );
}

function RuntimeRowStartError({ error }: { error?: string }) {
  const { t } = useTranslation();
  if (!error) return null;
  return (
    <p className="w-full text-xs text-destructive" role="alert">
      {t("agents:unableToStartUpdate", { error })}
    </p>
  );
}

function RuntimeRowActions({
  row,
  error,
  previewFailed,
  onOpenRuntime,
}: {
  row: RuntimeUpdateManagerRow;
  error?: string;
  previewFailed: boolean;
  onOpenRuntime: (agentName: string, opener?: HTMLElement) => void;
}) {
  const { t } = useTranslation();
  const { status } = row;
  const manage = <ManageVersionsButton row={row} onOpenRuntime={onOpenRuntime} />;
  if (row.group === "external" || row.group === "unavailable") {
    return <GuidanceRowActions row={row} manage={manage} onOpenRuntime={onOpenRuntime} />;
  }
  return (
    <div className="flex flex-wrap items-center gap-2">
      {row.group === "available" && !previewFailed && (
        <Button
          type="button"
          className="min-h-7 cursor-pointer max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
          disabled={row.busy || row.dirtyPolicy}
          onClick={(event) => onOpenRuntime(status.agent_name, event.currentTarget as HTMLElement)}
          data-testid={`runtime-update-${status.agent_name}`}
        >
          {status.update_mode === "self_update"
            ? t("agents:runtimeReviewRuntimeUpdate")
            : t("agents:updateRuntime")}
        </Button>
      )}
      {manage}
      <RuntimeRowStartError error={error} />
    </div>
  );
}

function rowDescription(row: RuntimeUpdateManagerRow): string | null {
  if (row.busy) return "agents:runtimeMaintenanceInProgress";
  if (row.dirtyPolicy) return "agents:runtimePolicyDirtyBlocked";
  if (row.status.check_state === "unknown") return nativeCheckReasonKey(row.status.check_reason);
  if (row.status.check_state === "up_to_date") return "agents:runtimeUpToDate";
  return null;
}

const NO_RETRY_PREVIEWS = () => undefined;

const PREVIEW_FAILURE_KEYS: Record<RuntimePreviewFailure["code"], string> = {
  request_failed: "agents:runtimeUpdatePreviewRequestFailed",
  review_unavailable: "agents:runtimeUpdatePreviewUnavailable",
  runtime_changed: "agents:runtimeUpdatePreviewChanged",
  individual_required: "agents:runtimeUpdatePreviewIndividual",
};

function previewFailureReason(
  failure: RuntimePreviewFailure,
  t: (key: string, values?: Record<string, unknown>) => string,
): string {
  if (failure.code === "request_failed" && failure.message) {
    return t("agents:runtimeUpdatePreviewRequestError", { error: failure.message });
  }
  return t(PREVIEW_FAILURE_KEYS[failure.code]);
}

function rowBulkIssue(
  row: RuntimeUpdateManagerRow,
  bulk: RuntimeUpdateBulkProps | undefined,
  singleFailure: boolean,
  t: (key: string, values?: Record<string, unknown>) => string,
): string | undefined {
  if (!bulk || row.group !== "available" || !row.bulkEligible) return undefined;
  const failure = bulk.previewFailures[row.key];
  if (failure) return singleFailure ? undefined : previewFailureReason(failure, t);
  if (bulk.reviewLoading) return t("agents:runtimeUpdateReviewing");
  return undefined;
}

function PreviewFailureWarning({
  row,
  failure,
  retryDisabled,
  onOpenRuntime,
  onRetry,
}: {
  row: RuntimeUpdateManagerRow;
  failure: RuntimePreviewFailure;
  retryDisabled: boolean;
  onOpenRuntime: (agentName: string, opener?: HTMLElement) => void;
  onRetry: () => void;
}) {
  const { t } = useTranslation();
  return (
    <div
      className="space-y-2 rounded-md border border-amber-500/30 bg-amber-500/5 p-2"
      role="alert"
      data-testid={`runtime-preview-failure-${row.status.agent_name}`}
    >
      <p className="break-words text-xs text-amber-700 dark:text-amber-400">
        {previewFailureReason(failure, t)}
      </p>
      <div className="flex flex-wrap items-center gap-2">
        <Button
          type="button"
          variant="outline"
          className="min-h-7 cursor-pointer max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
          disabled={retryDisabled}
          onClick={onRetry}
          data-testid={`runtime-preview-retry-${row.status.agent_name}`}
        >
          {t("agents:runtimeUpdatePreviewRetryOne")}
        </Button>
        {row.individualActionable && (
          <ManageVersionsButton row={row} onOpenRuntime={onOpenRuntime} variant="default" />
        )}
      </div>
    </div>
  );
}

function rowBulkSelection(row: RuntimeUpdateManagerRow, bulk: RuntimeUpdateBulkProps | undefined) {
  if (!bulk || row.group !== "available" || !row.bulkEligible) return undefined;
  const selectable = bulk.reviewKeys.has(row.key);
  return {
    checked: bulk.selection.has(row.key),
    disabled:
      !selectable ||
      Boolean(bulk.previewFailures[row.key]) ||
      bulk.reviewLoading ||
      bulk.batch.status === "running",
    onToggle: (selected: boolean) => bulk.onToggleSelected(row.key, selected),
  };
}

function confirmedManagedAppServer(status: RuntimeUpdateManagerRow["status"]): boolean {
  return (
    status.agent_name === "codex-app-server" &&
    status.owner === "kandev" &&
    status.mechanism === "npm_candidate" &&
    status.management === "managed" &&
    !status.managed_fallback &&
    Boolean(status.package)
  );
}

type RuntimeRowSelection = {
  checked: boolean;
  disabled: boolean;
  onToggle: (selected: boolean) => void;
};

function runtimeVersions(
  row: RuntimeUpdateManagerRow,
  t: (key: string, values?: Record<string, unknown>) => string,
): string {
  const { status } = row;
  // A native check can report the installed version before the runtime does;
  // it is display-only and never changes effective_version.
  const installed =
    status.effective_version ||
    (status.check_source === "native" ? status.current_version : "") ||
    t("agents:runtimeUnknown");
  if (status.check_state !== "update_available") {
    return t("agents:runtimeEffectiveShort", { version: installed });
  }
  return `${installed} → ${status.latest_version || t("agents:runtimeUnknown")}`;
}

function RuntimeRowDetails({
  row,
  bulkIssue,
}: {
  row: RuntimeUpdateManagerRow;
  bulkIssue?: string;
}) {
  const { t } = useTranslation();
  const { status } = row;
  const description = rowDescription(row);
  return (
    <div className="min-w-0 space-y-1">
      <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
        <span className="text-sm font-semibold">{status.display_name || status.agent_name}</span>
        <span className="text-xs text-muted-foreground">{runtimeVersions(row, t)}</span>
      </div>
      {confirmedManagedAppServer(status) && (
        <p
          className="text-xs text-muted-foreground"
          data-testid={`runtime-owner-${status.agent_name}`}
        >
          {t("agents:runtimeManaged")}
        </p>
      )}
      {status.update_channel && (
        <p
          className="break-words text-xs text-muted-foreground"
          data-testid={`runtime-update-channel-${status.agent_name}`}
        >
          {t("agents:nativeUpdateChannel", { channel: status.update_channel })}
        </p>
      )}
      {description && <p className="break-words text-xs text-muted-foreground">{t(description)}</p>}
      {bulkIssue && (
        <p className="break-words text-xs text-amber-600 dark:text-amber-400">{bulkIssue}</p>
      )}
      {row.busy && (
        <p className="flex items-center gap-1.5 text-xs text-muted-foreground" role="status">
          <IconLoader2 className="size-3.5 animate-spin" />
          {t("agents:runtimeMaintenanceInProgress")}
        </p>
      )}
    </div>
  );
}

function RuntimeRowIdentity({
  row,
  selection,
  bulkIssue,
}: {
  row: RuntimeUpdateManagerRow;
  selection?: RuntimeRowSelection;
  bulkIssue?: string;
}) {
  const { t } = useTranslation();
  const { status } = row;
  return (
    <div className="flex min-w-0 items-start gap-2">
      {selection && (
        <label className="flex min-h-11 min-w-11 cursor-pointer items-center justify-center md:min-h-7 md:min-w-7 [@media(pointer:coarse)]:min-h-11 [@media(pointer:coarse)]:min-w-11">
          <Checkbox
            checked={selection.checked}
            disabled={selection.disabled}
            onCheckedChange={(checked) => selection.onToggle(checked === true)}
            aria-label={t("agents:runtimeUpdateSelectionRow", {
              agent: status.display_name || status.agent_name,
            })}
            data-testid={`runtime-bulk-select-${status.agent_name}`}
          />
        </label>
      )}
      <RuntimeRowDetails row={row} bulkIssue={bulkIssue} />
    </div>
  );
}

function RuntimeOverviewRow({
  row,
  isMobile,
  onOpenRuntime,
  error,
  bulkSelection,
  bulkIssue,
  previewFailure,
  singleFailure,
  retryDisabled,
  onRetryPreviews,
}: {
  row: RuntimeUpdateManagerRow;
  isMobile: boolean;
  onOpenRuntime: (agentName: string, opener?: HTMLElement) => void;
  error?: string;
  bulkSelection?: RuntimeRowSelection;
  bulkIssue?: string;
  previewFailure?: RuntimePreviewFailure;
  singleFailure: boolean;
  retryDisabled: boolean;
  onRetryPreviews: () => void;
}) {
  const { status } = row;
  const showFailure = singleFailure && Boolean(previewFailure);
  return (
    <li className="min-w-0 py-3" data-testid={`runtime-manager-row-${status.agent_name}`}>
      <div className="flex min-w-0 flex-col gap-2 md:flex-row md:items-center md:justify-between">
        <RuntimeRowIdentity row={row} selection={bulkSelection} bulkIssue={bulkIssue} />
        {!showFailure && (
          <div className={isMobile ? "min-w-0" : "shrink-0"}>
            <RuntimeRowActions
              row={row}
              error={error}
              previewFailed={Boolean(previewFailure)}
              onOpenRuntime={onOpenRuntime}
            />
          </div>
        )}
      </div>
      {showFailure && previewFailure && (
        <div className="mt-2 space-y-1">
          <PreviewFailureWarning
            row={row}
            failure={previewFailure}
            retryDisabled={retryDisabled}
            onOpenRuntime={onOpenRuntime}
            onRetry={onRetryPreviews}
          />
          <RuntimeRowStartError error={error} />
        </div>
      )}
    </li>
  );
}

export function RuntimeRowList({
  rows,
  bulk,
  previewFailureCount = 0,
  previewCheckPending = false,
  ...props
}: RuntimeRowListProps) {
  const { t } = useTranslation();
  const retryDisabled =
    previewCheckPending || Boolean(bulk?.reviewLoading) || bulk?.batch.status === "running";
  return (
    <ul className="divide-y">
      {rows.map((row) => {
        const previewFailure = bulk?.previewFailures[row.key];
        return (
          <RuntimeOverviewRow
            key={row.key}
            row={row}
            isMobile={props.isMobile}
            onOpenRuntime={props.onOpenRuntime}
            error={props.individualErrors[row.key]}
            bulkIssue={rowBulkIssue(row, bulk, previewFailureCount === 1, t)}
            bulkSelection={rowBulkSelection(row, bulk)}
            previewFailure={previewFailure}
            singleFailure={previewFailureCount === 1}
            retryDisabled={retryDisabled}
            onRetryPreviews={bulk?.onRetryPreviews ?? NO_RETRY_PREVIEWS}
          />
        );
      })}
    </ul>
  );
}
