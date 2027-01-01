"use client";

import { memo, useState } from "react";
import { AgentLogo } from "@/components/agent-logo";
import { useAppStore } from "@/components/state-provider";
import { MobilePillButton } from "./mobile-pill-button";
import { MobilePickerSheet } from "./mobile-picker-sheet";
import {
  MobileSessionsList,
  MobileSessionRowStatus,
  useSessionRows,
  type SessionRow,
} from "./mobile-sessions-section";
import {
  SessionRecoveryIndicator,
  useSessionRecoveryIndicator,
} from "../session-recovery-indicator";
import type { RecoveryIndicator } from "@/lib/session-recovery-flow";
import { useTranslation } from "react-i18next";

function activeSessionCount(total: number, index: number | undefined): string | undefined {
  if (total <= 1) return undefined;
  return index ? `${index}/${total}` : `${total}`;
}

function activeSessionAriaLabel(
  t: ReturnType<typeof useTranslation>["t"],
  row: SessionRow | undefined,
  agentLabel: string,
  recoveryIndicator: RecoveryIndicator | null,
): string {
  const repositoryLabel = row?.repositoryLabel;
  const base = repositoryLabel
    ? t("task:activeSessionRepositoryTapToSwitch", { agentLabel, repositoryLabel })
    : t("task:activeSessionTapToSwitch", { agentLabel });
  if (!recoveryIndicator) return base;
  const statusKey =
    recoveryIndicator === "progress"
      ? "task:recoverySessionProgress"
      : "task:recoverySessionAttention";
  return `${base} ${t(statusKey)}`;
}

function useActiveSessionPillLabel(
  taskId: string | null,
  sessionId: string | null | undefined,
): {
  label: string;
  count: string | undefined;
  agentName: string | null;
  effectiveSessionId: string | null;
  ariaLabel: string;
  recoveryIndicator: RecoveryIndicator | null;
} {
  const { t } = useTranslation();
  const storedActiveSessionId = useAppStore((s) => s.tasks.activeSessionId);
  const { rows } = useSessionRows(taskId);
  const effectiveSessionId = sessionId === undefined ? storedActiveSessionId : sessionId;
  const activeRow = rows.find((row) => row.id === effectiveSessionId);
  const recoveryIndicator = useSessionRecoveryIndicator(activeRow?.session);
  const agentLabel = activeRow?.agentLabel ?? t("task:sessionFallbackLabel");
  const repositoryLabel = activeRow?.repositoryLabel;
  return {
    label: repositoryLabel ? `${agentLabel} · ${repositoryLabel}` : agentLabel,
    count: activeSessionCount(rows.length, activeRow?.index),
    agentName: activeRow?.agentName ?? null,
    effectiveSessionId,
    ariaLabel: activeSessionAriaLabel(t, activeRow, agentLabel, recoveryIndicator),
    recoveryIndicator,
  };
}

export function MobileSessionHeaderSummary({
  taskId,
  sessionId,
}: {
  taskId: string | null;
  sessionId: string | null;
}) {
  const { t } = useTranslation();
  const { rows } = useSessionRows(taskId);
  const row = rows.find((item) => item.id === sessionId);
  if (!row) {
    return (
      <span className="truncate text-xs text-muted-foreground">
        {t("task:sessionFallbackLabel")}
      </span>
    );
  }
  return (
    <span
      className="flex min-w-0 items-center gap-1 text-xs text-muted-foreground"
      data-testid="mobile-task-session-summary"
    >
      <span className="min-w-0 truncate">{row.agentLabel}</span>
      {row.session.name && row.modelLabel && row.agentLabel.trim() !== row.modelLabel.trim() && (
        <span className="min-w-0 truncate">{row.modelLabel}</span>
      )}
      <MobileSessionRowStatus row={row} hideReady />
    </span>
  );
}

export const MobileSessionsPicker = memo(function MobileSessionsPicker({
  taskId,
  sessionId,
  compact,
  fullWidth,
}: {
  taskId: string | null;
  sessionId?: string | null;
  compact?: boolean;
  fullWidth?: boolean;
}) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const { label, count, agentName, effectiveSessionId, ariaLabel, recoveryIndicator } =
    useActiveSessionPillLabel(taskId, sessionId);
  if (!taskId) return null;
  return (
    <>
      <MobilePillButton
        icon={
          agentName || recoveryIndicator ? (
            <span
              className="flex shrink-0 items-center gap-1"
              data-testid="mobile-session-agent-icon"
              data-agent-name={agentName ?? undefined}
            >
              {agentName && <AgentLogo agentName={agentName} size={16} className="shrink-0" />}
              <SessionRecoveryIndicator
                indicator={recoveryIndicator}
                sessionName={label}
                testId={
                  effectiveSessionId
                    ? `mobile-sessions-pill-recovery-${effectiveSessionId}`
                    : undefined
                }
              />
            </span>
          ) : undefined
        }
        label={label}
        count={count}
        compact={compact}
        fullWidth={fullWidth}
        isOpen={open}
        onClick={() => setOpen(true)}
        data-testid="mobile-sessions-pill"
        ariaLabel={ariaLabel}
      />
      <MobilePickerSheet
        key={taskId}
        open={open}
        onOpenChange={setOpen}
        title={t("task:sessions")}
        confirmationHost
      >
        <MobileSessionsList
          taskId={taskId}
          activeSessionId={effectiveSessionId}
          open={open}
          onClose={() => setOpen(false)}
        />
      </MobilePickerSheet>
    </>
  );
});
