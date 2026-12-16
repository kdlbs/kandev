"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import { useAppStore } from "@/components/state-provider";
import { listTaskAssignees } from "@/lib/api/domains/team-access-api";
import type { DirectoryUser } from "@/lib/types/team-access";
import type { Person } from "./use-assignable-people";

type Status = "idle" | "loading" | "ready" | "error";

type Result = {
  key: string;
  status: Status;
  users: Person[];
  names: ReadonlyMap<string, string>;
};

const EMPTY_RESULT: Result = {
  key: "",
  status: "idle",
  users: [],
  names: new Map(),
};

function emptyMap(): ReadonlyMap<string, string> {
  return new Map();
}

function toPeople(users: DirectoryUser[] | undefined): {
  people: Person[];
  names: Map<string, string>;
} {
  const names = new Map<string, string>();
  const people: Person[] = [];
  for (const user of users ?? []) {
    if (!user?.id || names.has(user.id)) continue;
    const name = user.display_name || user.id;
    names.set(user.id, name);
    people.push({ id: user.id, name });
  }
  return { people, names };
}

/**
 * Eligible people for the human-assignee pickers, scoped to the task workspace.
 *
 * The result is keyed by the current identity and workspace. A late response
 * from a previous key is discarded, and only a ready result contributes
 * choices. Known names may survive a refresh of the same key, but never cross
 * a workspace or identity change. Changing the active task refreshes the
 * roster so reopening a task retries eligibility discovery.
 */
export function useTaskAssignees(
  workspaceId?: string | null,
  options?: { enabled?: boolean; taskId?: string | null },
): {
  people: Person[];
  ready: boolean;
  nameFor: (userId: string) => string;
  refresh: () => void;
} {
  const enabled = options?.enabled ?? true;
  const taskId = options?.taskId ?? "";
  const viewerId = useAppStore((state) => state.auth.user?.id ?? "");
  const activeKey = enabled && workspaceId && viewerId ? `${viewerId}:${workspaceId}` : "";
  const [attempt, setAttempt] = useState(0);
  const [result, setResult] = useState<Result>(EMPTY_RESULT);

  useEffect(() => {
    if (!activeKey || !workspaceId) return;
    let cancelled = false;
    setResult((previous) => ({
      key: activeKey,
      status: "loading",
      users: [],
      names: previous.key === activeKey ? previous.names : emptyMap(),
    }));
    listTaskAssignees(workspaceId)
      .then((response) => {
        if (cancelled) return;
        const { people, names } = toPeople(response.users);
        setResult({ key: activeKey, status: "ready", users: people, names });
      })
      .catch(() => {
        if (cancelled) return;
        setResult((previous) => ({
          key: activeKey,
          status: "error",
          users: [],
          names: previous.key === activeKey ? previous.names : emptyMap(),
        }));
      });
    return () => {
      cancelled = true;
    };
  }, [activeKey, workspaceId, taskId, attempt]);

  const refresh = useCallback(() => setAttempt((value) => value + 1), []);
  const sameKey = activeKey !== "" && result.key === activeKey;
  const people = sameKey && result.status === "ready" ? result.users : [];
  const names = sameKey ? result.names : null;
  const nameFor = useCallback((userId: string) => names?.get(userId) ?? userId, [names]);

  return useMemo(
    () => ({
      people,
      ready: sameKey && result.status === "ready",
      nameFor,
      refresh,
    }),
    [people, sameKey, result.status, nameFor, refresh],
  );
}
