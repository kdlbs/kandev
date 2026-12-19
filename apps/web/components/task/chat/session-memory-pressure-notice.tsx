"use client";

import { IconAlertTriangle } from "@tabler/icons-react";
import { Trans } from "react-i18next";
import { useAppStore } from "@/components/state-provider";
import { formatDateTime } from "@/lib/i18n/formats";
import { getSessionMemoryPressureNotice } from "@/hooks/domains/session/session-git-pressure";
import { useSystemMetricsSubscription } from "@/hooks/use-system-metrics-subscription";
import { isRemoteExecutionRuntime } from "@/lib/remote-runtime";
import { cn } from "@/lib/utils";

export function SessionMemoryPressureNotice({ sessionId }: { sessionId: string | null }) {
  const isRemoteSession = useAppStore((state) =>
    isRemoteExecutionRuntime(
      sessionId ? state.taskSessions.items[sessionId]?.execution_runtime : null,
    ),
  );
  useSystemMetricsSubscription(isRemoteSession);
  const metrics = useAppStore((state) => state.system.metrics);
  const connected = useAppStore((state) => state.connection.status === "connected");
  const notice = getSessionMemoryPressureNotice(metrics, sessionId, connected, Date.now());
  if (!isRemoteSession || !notice) return null;

  const stale = notice.state === "stale";
  return (
    <p
      role="status"
      aria-live="polite"
      data-testid="session-memory-pressure-notice"
      data-state={notice.state}
      className={cn(
        "flex min-w-0 items-start gap-2 rounded-md border px-3 py-2 text-xs leading-5",
        stale
          ? "border-border bg-muted/50 text-muted-foreground"
          : "border-amber-500/25 bg-amber-500/5 text-amber-800 dark:text-amber-400",
      )}
    >
      <IconAlertTriangle aria-hidden="true" className="mt-0.5 size-3.5 shrink-0" />
      <span className="min-w-0 break-words [overflow-wrap:anywhere]">
        <Trans
          i18nKey={stale ? "task:sessionMemoryPressureStale" : "task:sessionMemoryPressureActive"}
          values={{ time: formatDateTime(notice.observedAt) }}
          components={{
            time: (
              <time
                dateTime={notice.observedAt.toISOString()}
                data-testid="session-memory-pressure-time"
                className="tabular-nums"
              />
            ),
          }}
        />
      </span>
    </p>
  );
}
