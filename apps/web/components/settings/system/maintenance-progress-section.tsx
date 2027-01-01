"use client";

import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Progress } from "@kandev/ui/progress";
import { useMaintenanceProgress } from "@/hooks/domains/system/use-maintenance-progress";
import { useMaintenanceText } from "@/hooks/domains/system/use-maintenance-text";
import { maintenanceOperationCopy } from "@/lib/system/maintenance-operation-copy";
import type { MaintenanceOperation } from "@/lib/types/system";
import type { CleanupStorageStatus } from "@/lib/types/database-cleanup";
import {
  ShrinkDialog,
  ShrinkStatus,
  ShrinkSuggestion,
  useDatabaseShrink,
  type DatabaseShrinkView,
} from "./database-shrink";

type MaintenanceProgressSectionProps = {
  storage: CleanupStorageStatus | null | undefined;
  onRefreshed: () => void;
};

/**
 * Shows the progress of each database maintenance operation inside the database card.
 * A shrink suggestion replaces the state line of the only operation when it is idle.
 * Otherwise the suggestion is its own block after the operations.
 */
export function MaintenanceProgressSection({
  storage,
  onRefreshed,
}: MaintenanceProgressSectionProps) {
  const { t } = useTranslation();
  const { operations, error, shrink } = useMaintenanceProgress();
  const suggestion = useDatabaseShrink({ storage, onRefreshed, finished: shrink });
  const inline =
    suggestion.offered && !error && operations.length === 1 && operations[0].state === "idle";
  if (!error && operations.length === 0 && !suggestion.offered && !suggestion.hasStatus) {
    return null;
  }
  return (
    <div className="space-y-6" data-testid="maintenance-progress-section">
      {error ? (
        <MaintenanceBlock title={t("system:maintenance.general.title")}>
          <StatusLine>{t("system:maintenance.state.unavailable")}</StatusLine>
        </MaintenanceBlock>
      ) : (
        operations.map((operation) => (
          <OperationBlock
            key={operation.kind}
            operation={operation}
            shrink={inline ? suggestion : null}
          />
        ))
      )}
      {suggestion.offered && !inline && <ShrinkSuggestion view={suggestion} />}
      <ShrinkStatus view={suggestion} />
      <ShrinkDialog view={suggestion} />
    </div>
  );
}

function OperationBlock({
  operation,
  shrink,
}: {
  operation: MaintenanceOperation;
  shrink: DatabaseShrinkView | null;
}) {
  const { t } = useTranslation();
  const copy = maintenanceOperationCopy(operation.kind);
  return (
    <MaintenanceBlock
      title={t(copy.sectionTitle)}
      description={copy.sectionDescription ? t(copy.sectionDescription) : null}
    >
      {shrink ? (
        <div className="pt-2">
          <ShrinkSuggestion view={shrink} />
        </div>
      ) : (
        <OperationStatus operation={operation} />
      )}
    </MaintenanceBlock>
  );
}

function MaintenanceBlock({
  title,
  description = null,
  children,
}: {
  title: string;
  description?: string | null;
  children: ReactNode;
}) {
  return (
    <div className="space-y-1">
      <div className="text-sm font-semibold">{title}</div>
      {description && <div className="text-sm text-muted-foreground">{description}</div>}
      {children}
    </div>
  );
}

function StatusLine({ children }: { children: ReactNode }) {
  return <p className="pt-2 text-sm">{children}</p>;
}

function OperationStatus({ operation }: { operation: MaintenanceOperation }) {
  const { t } = useTranslation();
  if (operation.state === "checking") {
    return <StatusLine>{t("system:maintenance.state.checking")}</StatusLine>;
  }
  if (operation.state === "idle") {
    return <StatusLine>{t("system:maintenance.state.upToDate")}</StatusLine>;
  }
  return <ActiveProgress operation={operation} />;
}

function ActiveProgress({ operation }: { operation: MaintenanceOperation }) {
  const { t } = useTranslation();
  const text = useMaintenanceText();
  const paused = operation.state === "waiting";
  const label = paused
    ? t("system:maintenance.state.paused")
    : operation.started_at && text.runningSince(operation.started_at);
  const percent = operation.percent;
  return (
    <div className="space-y-2 pt-2">
      <div className="flex flex-wrap justify-between gap-x-4 text-sm tabular-nums">
        <span>{label}</span>
        {percent !== null && (
          <span>{text.percentAndTime(percent, operation.estimated_seconds_remaining)}</span>
        )}
      </div>
      {percent !== null && <Progress value={percent} className="h-1.5" />}
      <div className="flex flex-wrap justify-between gap-x-4 text-xs tabular-nums text-muted-foreground">
        <span>{text.processed(operation.processed)}</span>
        {operation.remaining !== null && <span>{text.remaining(operation.remaining)}</span>}
      </div>
    </div>
  );
}
