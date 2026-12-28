"use client";
import { useCallback, useEffect, useRef, useState } from "react";
import { useAppStore } from "@/components/state-provider";
import { useForegroundRefresh } from "@/hooks/use-foreground-refresh";
import * as api from "@/lib/api/domains/remote-machines-api";
import { remoteMachinesErrorKey } from "@/lib/remote-machines/presentation";

export const REMOTE_MACHINES_POLL_MS = 15_000;

/** Numbers every overview request in issue order across all consumers. */
let lastRequest = 0;

/**
 * Keeps the remote machines overview current while a consumer is mounted:
 * on mount, on every change signal, every 15 seconds while the page is
 * visible, and when the page returns to the foreground.
 */
export function useRemoteMachines(enabled: boolean) {
  const overview = useAppStore((state) => state.remoteMachines.overview);
  const revision = useAppStore((state) => state.remoteMachines.revision);
  const setOverview = useAppStore((state) => state.setRemoteMachinesOverview);
  const [errorKey, setErrorKey] = useState<string | null>(null);
  const sequence = useRef(0);

  const refresh = useCallback(async () => {
    const current = ++lastRequest;
    sequence.current = current;
    try {
      const next = await api.listRemoteMachines();
      setOverview(next, current);
      if (current === sequence.current) setErrorKey(null);
    } catch (error) {
      if (current === sequence.current) setErrorKey(remoteMachinesErrorKey(error));
    }
  }, [setOverview]);

  useEffect(() => {
    if (enabled) void refresh();
  }, [enabled, refresh, revision]);

  useEffect(() => {
    if (!enabled) return;
    const timer = window.setInterval(() => {
      if (document.visibilityState === "visible") void refresh();
    }, REMOTE_MACHINES_POLL_MS);
    return () => window.clearInterval(timer);
  }, [enabled, refresh]);

  useForegroundRefresh(refresh, enabled);

  return { overview, errorKey, refresh };
}
