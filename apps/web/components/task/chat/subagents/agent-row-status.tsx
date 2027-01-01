"use client";

import { useEffect, useSyncExternalStore } from "react";
import {
  IconArrowUpRight,
  IconCheck,
  IconClock,
  IconPlayerStop,
  IconQuestionMark,
  IconX,
} from "@tabler/icons-react";
import type { TFunction } from "i18next";
import { useTranslation } from "react-i18next";
import { GridSpinner } from "@/components/grid-spinner";
import type { AgentState } from "@/lib/subagents/subagent-views";
import { parseStrictRfc3339Timestamp } from "@/lib/utils/strict-timestamp";
import { formatPromptDuration } from "@/lib/turn-duration";

const ICON_CLASS = "h-3.5 w-3.5";
const MUTED_CLASS = "text-muted-foreground";

export function agentStateLabelKey(state: AgentState): string {
  switch (state) {
    case "running":
      return "task:backgroundStateRunning";
    case "waiting":
      return "task:workflowUsage.waitingForYou";
    case "completed":
      return "task:completed";
    case "failed":
      return "task:failed";
    case "stopped":
      return "task:recoveryTurnStopped";
    case "started":
      return "task:started";
    case "unknown":
    default:
      return "task:unknown";
  }
}

function AgentStateGlyph({ state }: { state: AgentState }) {
  switch (state) {
    case "running":
      return <GridSpinner className={MUTED_CLASS} />;
    case "waiting":
      return <IconClock className={`${ICON_CLASS} text-amber-600 dark:text-amber-400`} />;
    case "completed":
      return <IconCheck className={`${ICON_CLASS} ${MUTED_CLASS}`} />;
    case "failed":
      return <IconX className={`${ICON_CLASS} text-destructive`} />;
    case "stopped":
      return <IconPlayerStop className={`${ICON_CLASS} ${MUTED_CLASS}`} />;
    case "started":
      return <IconArrowUpRight className={`${ICON_CLASS} ${MUTED_CLASS}`} />;
    case "unknown":
    default:
      return <IconQuestionMark className={`${ICON_CLASS} ${MUTED_CLASS}`} />;
  }
}

export function AgentStateIcon({ state }: { state: AgentState }) {
  const { t } = useTranslation();
  const label = t(agentStateLabelKey(state));
  return (
    <span
      role={state === "running" ? "status" : "img"}
      aria-label={label}
      title={label}
      className="flex size-3.5 shrink-0 items-center justify-center"
    >
      <span aria-hidden="true" className="flex size-3.5 items-center justify-center">
        <AgentStateGlyph state={state} />
      </span>
    </span>
  );
}

function timestampMs(value: string | null | undefined): number | null {
  const ns = parseStrictRfc3339Timestamp(value ?? undefined);
  if (ns === null) return null;
  return Number(ns / BigInt(1_000_000));
}

export function computeAgentDurationMs({
  durationMs,
  startedAt,
  finishedAt,
  now,
  live = false,
}: {
  durationMs?: number;
  startedAt?: string | null;
  finishedAt?: string | null;
  now: number;
  live?: boolean;
}): number | undefined {
  if (durationMs !== undefined) {
    return durationMs > 0 ? durationMs : undefined;
  }
  const start = timestampMs(startedAt);
  if (start === null) return undefined;
  let end: number | null = null;
  if (finishedAt) end = timestampMs(finishedAt);
  else if (live) end = now;
  if (end === null || end < start) return undefined;
  return end - start;
}

export function formatAgentDuration(
  durationMs: number | undefined,
  t: TFunction,
): string | undefined {
  if (durationMs === undefined || durationMs < 1000) return undefined;
  return formatPromptDuration(durationMs / 1000, {
    s: t("task:durationUnitSeconds"),
    m: t("task:durationUnitMinutes"),
    h: t("task:durationUnitHours"),
  });
}

/** An agent that has not settled keeps counting, including while it waits for the user. */
export function isAgentLive(state: AgentState | undefined): boolean {
  return state === "running" || state === "waiting";
}

const clockListeners = new Set<() => void>();
let clockNow = Date.now();
let clockTimer: ReturnType<typeof setInterval> | null = null;
let clockUsers = 0;

function subscribeClock(listener: () => void): () => void {
  clockListeners.add(listener);
  return () => clockListeners.delete(listener);
}

function subscribeNothing(): () => void {
  return () => {};
}

function getClockSnapshot(): number {
  return clockNow;
}

function tickClock(): void {
  clockNow = Date.now();
  for (const listener of clockListeners) listener();
}

function acquireClock(): () => void {
  clockUsers += 1;
  tickClock();
  if (clockTimer === null) {
    clockTimer = setInterval(tickClock, 1000);
  }
  return () => {
    clockUsers -= 1;
    if (clockUsers === 0 && clockTimer !== null) {
      clearInterval(clockTimer);
      clockTimer = null;
    }
  };
}

/** One shared clock for every active row; at most one interval exists at once. */
export function useAgentClock(active: boolean): number {
  const now = useSyncExternalStore(
    active ? subscribeClock : subscribeNothing,
    getClockSnapshot,
    getClockSnapshot,
  );
  useEffect(() => {
    if (!active) return;
    return acquireClock();
  }, [active]);
  return now;
}
