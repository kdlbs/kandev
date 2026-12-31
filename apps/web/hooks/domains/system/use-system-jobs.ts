"use client";

import { useCallback, useEffect, useRef } from "react";
import { useShallow } from "zustand/react/shallow";
import { useAppStore } from "@/components/state-provider";
import { useReconnectRefresh } from "@/hooks/use-reconnect-refresh";
import { fetchSystemJob } from "@/lib/api/domains/system-api";
import type { SystemJob } from "@/lib/types/system";

/** Bounds one job read, so a stalled request cannot block later reads. */
const JOB_READ_TIMEOUT_MS = 15_000;

/**
 * Reads the system-job map from the store. The map is kept in sync with the
 * backend by the central `system.job.update` WS handler in
 * `lib/ws/handlers/system-events.ts`, so this hook is purely a selector.
 *
 * When `kind` is provided, only jobs with that kind are returned.
 *
 * Uses `useShallow` so the derived array reference is reused when its element
 * identities haven't changed — without it, the inline selector returns a
 * fresh array on every render and triggers "Maximum update depth" in any
 * consumer that renders a `JobProgressIndicator`.
 */
export function useSystemJobs(kind?: SystemJob["kind"]): SystemJob[] {
  return useAppStore(
    useShallow((s) => {
      const all = Object.values(s.system.jobs);
      if (!kind) return all;
      return all.filter((j) => j.kind === kind);
    }),
  );
}

const CONNECTED_POLL_INTERVAL_MS = 5_000;
const DISCONNECTED_POLL_INTERVAL_MS = 800;
const TERMINAL_JOB_STATES = new Set<SystemJob["state"]>(["succeeded", "failed", "cancelled"]);

function isTerminalJob(job: SystemJob | undefined): boolean {
  return Boolean(job && TERMINAL_JOB_STATES.has(job.state));
}

/**
 * Returns a tracked job by id without reading or polling. A view that only
 * displays a pinned job uses this, and the caller that owns the job calls
 * `useSystemJob` so the job has exactly one poller.
 */
export function useTrackedSystemJob(jobId: string | null | undefined): SystemJob | undefined {
  return useAppStore((s) => (jobId ? s.system.jobs[jobId] : undefined));
}

/**
 * Returns a single job by id, or undefined if not tracked. Call it once per job
 * id: it owns the polling for that job.
 *
 * Polling fallback: tracking reads once immediately and once after each
 * reconnect. While the job is not terminal it reads every 5s when connected
 * and every 800ms when disconnected, without overlapping reads. The primary
 * signal (`system.job.update`) normally ends polling first; the faster offline
 * cadence covers factory-reset, which tears down the orchestrator before the
 * job can finish.
 */
export function useSystemJob(jobId: string | null | undefined): SystemJob | undefined {
  const job = useTrackedSystemJob(jobId);
  const connectionStatus = useAppStore((s) => s.connection.status);
  const upsertSystemJob = useAppStore((s) => s.upsertSystemJob);
  const terminal = isTerminalJob(job);
  const inFlightRef = useRef<{ jobId: string; promise: Promise<void> } | null>(null);
  const jobIdRef = useRef(jobId);
  jobIdRef.current = jobId;
  const mountedRef = useRef(true);

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
    };
  }, []);

  const read = useCallback((): Promise<void> => {
    if (!jobId) return Promise.resolve();
    const existing = inFlightRef.current;
    if (existing && existing.jobId === jobId) return existing.promise;
    const controller = new AbortController();
    const timer = setTimeout(() => controller.abort(), JOB_READ_TIMEOUT_MS);
    const request = fetchSystemJob(jobId, { init: { signal: controller.signal } })
      .then((fresh) => {
        if (!mountedRef.current || jobIdRef.current !== jobId) return;
        upsertSystemJob(fresh);
      })
      .catch(() => undefined)
      .finally(() => {
        clearTimeout(timer);
        if (inFlightRef.current?.promise === request) inFlightRef.current = null;
      });
    inFlightRef.current = { jobId, promise: request };
    return request;
  }, [jobId, upsertSystemJob]);

  useEffect(() => {
    if (!jobId || terminal) return;
    void read();
  }, [jobId, read, terminal]);

  useEffect(() => {
    if (!jobId || terminal) return;
    const interval =
      connectionStatus === "connected" ? CONNECTED_POLL_INTERVAL_MS : DISCONNECTED_POLL_INTERVAL_MS;
    const id = setInterval(() => {
      void read();
    }, interval);
    return () => clearInterval(id);
  }, [connectionStatus, jobId, read, terminal]);

  useReconnectRefresh(read, Boolean(jobId) && !terminal);

  return job;
}
