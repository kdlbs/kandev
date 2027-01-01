"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { useWebSocketClient } from "@/lib/ws/connection";
import type { ResourceSessionRow, TaskManagerTab } from "@/lib/types/session-resources";

/** Tracks browser visibility so Task Manager cancels recovery while hidden. */
export function useDocumentVisible() {
  const [visible, setVisible] = useState(() =>
    typeof document === "undefined" ? true : document.visibilityState === "visible",
  );
  useEffect(() => {
    const onChange = () => setVisible(document.visibilityState === "visible");
    document.addEventListener("visibilitychange", onChange);
    return () => document.removeEventListener("visibilitychange", onChange);
  }, []);
  return visible;
}

function taskDetailSessionIds(
  sessions: ResourceSessionRow[],
  expandedSessionId: string | null,
  query: string,
) {
  if (query.trim().length > 0) return new Set(sessions.map((row) => row.session_id));
  return new Set(expandedSessionId ? [expandedSessionId] : []);
}

type TabLeaseOptions = {
  selectedSessionId: string | null;
  expandedSessionId: string | null;
  query: string;
};

function useTabLeases(
  client: ReturnType<typeof useWebSocketClient>,
  active: boolean,
  tab: TaskManagerTab,
  sessions: ResourceSessionRow[],
  options: TabLeaseOptions,
) {
  const { selectedSessionId, expandedSessionId, query } = options;
  useEffect(() => {
    if (!client || !active || sessions.length === 0) return;
    const releases: Array<() => void> = [];
    if (tab === "tasks") {
      const detailIds = taskDetailSessionIds(sessions, expandedSessionId, query);
      for (const row of sessions) {
        const detail = detailIds.has(row.session_id);
        releases.push(
          client.resources.acquire({
            sessionId: row.session_id,
            ...(detail ? { detail: true } : {}),
            active: true,
          }),
        );
      }
    } else if (selectedSessionId) {
      releases.push(
        client.resources.acquire({
          sessionId: selectedSessionId,
          detail: tab === "processes",
          active: true,
        }),
      );
    }
    return () => releases.forEach((release) => release());
  }, [client, active, tab, sessions, selectedSessionId, expandedSessionId, query]);
}

async function loadAllSessionPages(
  client: NonNullable<ReturnType<typeof useWebSocketClient>>,
  current: () => boolean,
): Promise<ResourceSessionRow[] | null> {
  const rows: ResourceSessionRow[] = [];
  const seenCursors = new Set<string>();
  let cursor: string | undefined;
  for (;;) {
    const page = await client.listResourceSessions(cursor);
    if (!current()) return null;
    rows.push(...(page?.sessions ?? []));
    const next = page?.next_cursor;
    if (!next || seenCursors.has(next)) return rows;
    seenCursors.add(next);
    cursor = next;
  }
}

/**
 * Loads the authorized running-session page for the open manager tab, acquires
 * the tab's sampling leases and recovers once from an access denial.
 */
export function useResourceDemand({
  open,
  visible,
  tab,
  selectedSessionId,
  expandedSessionId = null,
  query = "",
  onSelectionInvalid,
}: {
  open: boolean;
  visible: boolean;
  tab: TaskManagerTab;
  selectedSessionId: string | null;
  expandedSessionId?: string | null;
  query?: string;
  onSelectionInvalid: () => void;
}) {
  const client = useWebSocketClient();
  const [sessions, setSessions] = useState<ResourceSessionRow[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState(false);
  const requestRef = useRef(0);
  const recoveryUsed = useRef(false);
  const active = open && visible;
  const activeRef = useRef(active);
  activeRef.current = active;
  const selectedRef = useRef(selectedSessionId);
  selectedRef.current = selectedSessionId;
  const invalidRef = useRef(onSelectionInvalid);
  invalidRef.current = onSelectionInvalid;

  const fetchPage = useCallback(
    (recovery = false) => {
      if (!client || !activeRef.current) return;
      const requestId = ++requestRef.current;
      if (!recovery) {
        recoveryUsed.current = false;
        setError(false);
      }
      setLoading(true);
      const current = () => requestId === requestRef.current && activeRef.current;
      void loadAllSessionPages(client, current)
        .then((rows) => {
          if (!rows) return;
          setSessions(rows);
          setLoading(false);
          setError(false);
          if (selectedRef.current && !rows.some((row) => row.session_id === selectedRef.current)) {
            invalidRef.current();
          }
        })
        .catch(() => {
          if (!current()) return;
          setSessions([]);
          setLoading(false);
          setError(true);
        });
    },
    [client],
  );

  useEffect(() => {
    if (!active) {
      requestRef.current += 1;
      setSessions([]);
      setLoading(false);
      setError(false);
      return;
    }
    fetchPage();
    return () => {
      requestRef.current += 1;
    };
  }, [active, tab, fetchPage]);

  useEffect(() => {
    if (!client?.onResourceDemandRejected) return;
    return client.onResourceDemandRejected(() => {
      if (!activeRef.current) return;
      requestRef.current += 1;
      if (recoveryUsed.current) {
        setSessions([]);
        setLoading(false);
        setError(true);
        return;
      }
      recoveryUsed.current = true;
      setSessions([]);
      if (selectedRef.current) invalidRef.current();
      fetchPage(true);
    });
  }, [client, fetchPage]);

  useTabLeases(client, active, tab, sessions, { selectedSessionId, expandedSessionId, query });

  const retry = useCallback(() => fetchPage(), [fetchPage]);
  return { sessions, loading, error, retry };
}
