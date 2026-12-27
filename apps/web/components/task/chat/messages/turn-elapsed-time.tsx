"use client";

import { useEffect, useMemo, useState } from "react";
import { useAppStore } from "@/components/state-provider";
import { useTranslation } from "react-i18next";

/**
 * Format duration in seconds to a human-readable string.
 */
export function formatDuration(seconds: number): string {
  if (seconds < 0) return "0s";
  const hours = Math.floor(seconds / 3600);
  const minutes = Math.floor((seconds % 3600) / 60);
  const secs = Math.floor(seconds % 60);
  if (hours > 0) return `${hours}h ${minutes}m ${secs}s`;
  if (minutes > 0) return `${minutes}m ${secs}s`;
  return `${secs}s`;
}

function secondsSince(startedAt: string) {
  return Math.floor((Date.now() - new Date(startedAt).getTime()) / 1000);
}

/** Counts from the turn's started_at, so remounting or reloading never restarts it. */
function useElapsedSeconds(turnStartedAt: string | null) {
  const [elapsedSeconds, setElapsedSeconds] = useState(() =>
    turnStartedAt ? secondsSince(turnStartedAt) : 0,
  );

  // Without a start time, keep the last value instead of dropping to zero.
  useEffect(() => {
    if (!turnStartedAt) return;
    const updateElapsed = () => setElapsedSeconds(secondsSince(turnStartedAt));
    const interval = setInterval(updateElapsed, 1000);
    // Next tick, to avoid a synchronous update inside the effect.
    const timeoutId = setTimeout(updateElapsed, 0);
    return () => {
      clearInterval(interval);
      clearTimeout(timeoutId);
    };
  }, [turnStartedAt]);

  return elapsedSeconds;
}

function useActiveTurn(sessionId: string | null) {
  const turns = useAppStore((state) => (sessionId ? state.turns.bySession[sessionId] : undefined));
  const activeTurnId = useAppStore((state) =>
    sessionId ? state.turns.activeBySession[sessionId] : null,
  );
  return useMemo(() => {
    if (!turns || !activeTurnId) return null;
    return turns.find((t) => t.id === activeTurnId) ?? null;
  }, [turns, activeTurnId]);
}

/** Ticking time of the active turn, exposed as a timer without a live announcement. */
export function TurnElapsedTime({ sessionId }: { sessionId: string | null }) {
  const { t } = useTranslation();
  const activeTurn = useActiveTurn(sessionId);
  const seconds = useElapsedSeconds(activeTurn?.started_at ?? null);
  if (seconds <= 0) return null;
  return (
    <span
      role="timer"
      aria-label={t("task:duration")}
      aria-live="off"
      data-testid="turn-elapsed-time"
      className="shrink-0 whitespace-nowrap text-xs text-muted-foreground/60 tabular-nums"
    >
      {formatDuration(seconds)}
    </span>
  );
}
