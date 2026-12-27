"use client";

import {
  IconAlertTriangle,
  IconCircleCheck,
  IconLoader2,
  IconPlugConnected,
} from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import type { RecoverySummary } from "@/lib/types/http";
import {
  hasRecoveryWarning,
  isCompactConnectedSummary,
  normalizeRecoverySummary,
} from "@/lib/session-recovery-summary";
import {
  recoveryConnectionText,
  recoveryHistoryText,
  recoveryOutputText,
  recoveryTurnText,
  recoveryWorkspaceLifetimeText,
  recoveryStageText,
} from "@/lib/recovery-display";
import { formatDateTime } from "@/lib/i18n/formats";
import { cn } from "@/lib/utils";

export function recoverySummaryLastSyncText(
  summary: RecoverySummary | null,
  t: ReturnType<typeof useTranslation>["t"],
) {
  if (!summary?.last_confirmed_sync_at) return t("task:recoveryLastSyncUnknown");
  const parsed = new Date(summary.last_confirmed_sync_at);
  if (Number.isNaN(parsed.getTime())) return t("task:recoveryLastSyncUnknown");
  return t("task:recoveryLastSync", { time: formatDateTime(parsed) });
}

function connectionIsActive(summary: RecoverySummary | null, connection: string): boolean {
  return (
    connection === "preparing" ||
    connection === "reconnecting" ||
    connection === "catching_up" ||
    !summary
  );
}

export function recoveryConnectionVisualState(
  summary: RecoverySummary | null,
  compact: boolean,
  warningOverride?: boolean,
) {
  const connection = summary?.connection ?? "unknown";
  const active = connectionIsActive(summary, connection);
  const warning = warningOverride ?? (!compact && hasRecoveryWarning(summary));
  if (active) return { active, warning, Icon: IconLoader2 };
  if (warning) return { active, warning, Icon: IconAlertTriangle };
  if (compact) return { active, warning, Icon: IconCircleCheck };
  return { active, warning, Icon: IconPlugConnected };
}

export function SummaryConnectionBadge({
  summary,
  compact,
}: {
  summary: RecoverySummary | null;
  compact: boolean;
}) {
  const { t } = useTranslation();
  const connection = summary?.connection ?? "unknown";
  const label = recoveryConnectionText(connection, t);
  const { active, warning, Icon } = recoveryConnectionVisualState(summary, compact);
  return (
    <span
      className={cn(
        "inline-flex min-w-0 items-center gap-1.5 text-xs font-medium",
        warning && "text-amber-700 dark:text-amber-500",
        !warning && !compact && "text-muted-foreground",
      )}
    >
      <Icon
        aria-hidden="true"
        className={cn(
          "size-3.5 shrink-0",
          active && "animate-spin",
          compact && "text-emerald-600 dark:text-emerald-400",
        )}
      />
      <span className="min-w-0 break-words [overflow-wrap:anywhere]">{label}</span>
    </span>
  );
}

export function RecoveryDetailRows({
  summary,
  includeConnection = true,
}: {
  summary: RecoverySummary | null;
  includeConnection?: boolean;
}) {
  const { t } = useTranslation();
  const rows: Array<{ key: string; label: string; value: string }> = [
    ...(includeConnection
      ? [
          {
            key: "connection",
            label: t("task:recoveryFieldConnection"),
            value: recoveryConnectionText(summary?.connection, t),
          },
        ]
      : []),
    ...(summary?.stage
      ? [
          {
            key: "stage",
            label: t("task:recoveryFieldStage"),
            value: recoveryStageText(summary.stage, t),
          },
        ]
      : []),
    {
      key: "last-sync",
      label: t("task:recoveryFieldLastSync"),
      value: recoverySummaryLastSyncText(summary, t),
    },
    {
      key: "workspace",
      label: t("task:recoveryFieldWorkspace"),
      value: recoveryWorkspaceLifetimeText(summary?.workspace_lifetime, t),
    },
    {
      key: "output",
      label: t("task:recoveryFieldOutput"),
      value: recoveryOutputText(summary?.output_recovery, t),
    },
    {
      key: "history",
      label: t("task:recoveryFieldHistory"),
      value: recoveryHistoryText(summary?.history_integrity, t),
    },
    {
      key: "turn",
      label: t("task:recoveryFieldTurn"),
      value: recoveryTurnText(summary?.turn_disposition, t),
    },
  ];
  return (
    <dl className="grid min-w-0 gap-1 text-xs">
      {rows.map((row) => (
        <div key={row.key} className="grid min-w-0 grid-cols-[minmax(0,6rem)_minmax(0,1fr)] gap-2">
          <dt className="min-w-0 text-muted-foreground">{row.label}</dt>
          <dd
            className="min-w-0 break-words [overflow-wrap:anywhere]"
            data-testid={`remote-continuity-detail-${row.key}`}
          >
            {row.value}
          </dd>
        </div>
      ))}
    </dl>
  );
}

export function RemoteContinuityFacts({
  taskId,
  sessionId,
  summary,
  sessionName,
}: {
  taskId: string | null | undefined;
  sessionId: string | null | undefined;
  summary: RecoverySummary | null | undefined;
  sessionName?: string | null;
}) {
  const { t } = useTranslation();
  const normalized = summary ? normalizeRecoverySummary(summary) : null;
  if (!normalized || normalized.task_id !== taskId || normalized.session_id !== sessionId) {
    return null;
  }
  return (
    <section className="space-y-1.5 px-3 py-2" data-testid="remote-continuity-facts">
      <h3 className="text-xs font-medium text-muted-foreground">
        {t("task:recoveryDetailsTitle")}
      </h3>
      <p
        className="min-w-0 break-words text-xs text-muted-foreground [overflow-wrap:anywhere]"
        data-testid="remote-continuity-selected-session"
      >
        {t("task:recoveryFactsSession", {
          session: sessionName?.trim() || t("task:sessionFallbackLabel"),
        })}
      </p>
      <SummaryConnectionBadge
        summary={normalized}
        compact={isCompactConnectedSummary(normalized)}
      />
      <RecoveryDetailRows summary={normalized} includeConnection={false} />
    </section>
  );
}
