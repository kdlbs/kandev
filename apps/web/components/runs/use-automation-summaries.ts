"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { listAutomationSummaries } from "@/lib/api/domains/automation-api";
import type { AutomationSummary } from "@/lib/types/automation";
import { useInFlightRefresh } from "./use-in-flight-refresh";
import { t } from "@/lib/i18n";

const EMPTY_SUMMARIES: AutomationSummary[] = [];

/**
 * Summaries are stored with the workspace they were fetched for.
 *
 * Same reasoning as the runs feed: showing one workspace's health under
 * another's automations — even for the frame between a switch and the refetch
 * — reports the wrong thing about the wrong automation.
 */
type LoadedSummaries = {
  workspaceId: string | undefined;
  summaries: AutomationSummary[];
  settled: boolean;
};

const NOTHING_LOADED: LoadedSummaries = {
  workspaceId: undefined,
  summaries: EMPTY_SUMMARIES,
  settled: true,
};

export function useAutomationSummaries(workspaceId: string | undefined) {
  const [loaded, setLoaded] = useState<LoadedSummaries>(NOTHING_LOADED);
  const [error, setError] = useState<string | null>(null);
  const requestRef = useRef(0);

  const load = useCallback((): Promise<void> => {
    const requestId = ++requestRef.current;
    if (!workspaceId) {
      setLoaded({ workspaceId: undefined, summaries: EMPTY_SUMMARIES, settled: true });
      setError(null);
      return Promise.resolve();
    }
    return listAutomationSummaries(workspaceId)
      .then((summaries) => {
        if (requestRef.current !== requestId) return;
        setLoaded({ workspaceId, summaries: summaries ?? EMPTY_SUMMARIES, settled: true });
        setError(null);
      })
      .catch((err: unknown) => {
        if (requestRef.current !== requestId) return;
        setLoaded((current) =>
          current.workspaceId === workspaceId
            ? { ...current, settled: true }
            : { workspaceId, summaries: EMPTY_SUMMARIES, settled: true },
        );
        setError(
          err instanceof Error ? err.message : t("automations:failedToLoadAutomationActivity"),
        );
      });
  }, [workspaceId]);

  const { refresh, refreshIfIdle } = useInFlightRefresh(load);

  useEffect(() => {
    void refresh();
  }, [refresh]);

  const switching = loaded.workspaceId !== workspaceId;
  const loading = Boolean(workspaceId) && (switching || !loaded.settled);
  return {
    summaries: switching ? EMPTY_SUMMARIES : loaded.summaries,
    loading,
    error: switching ? null : error,
    refresh,
    refreshIfIdle,
  };
}
