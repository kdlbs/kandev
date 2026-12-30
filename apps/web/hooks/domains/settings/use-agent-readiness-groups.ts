"use client";

import { useEffect, useMemo, useState } from "react";
import {
  isTransientReadiness,
  retainSettledGroup,
  type AgentReadiness,
  type ReadinessGroup,
} from "@/lib/agent-readiness";

type SettledGroups = Record<string, ReadinessGroup>;

/** Records every settled result and reports which agents just moved to Ready. */
function settleGroups(
  settled: SettledGroups,
  readiness: ReadonlyMap<string, AgentReadiness>,
): { next: SettledGroups; movedToReady: string[] } {
  let next = settled;
  const movedToReady: string[] = [];
  for (const [name, result] of readiness) {
    if (isTransientReadiness(result) || settled[name] === result.group) continue;
    if (next === settled) next = { ...settled };
    if (settled[name] === "sign-in" && result.group === "ready") movedToReady.push(name);
    next[name] = result.group;
  }
  return { next, movedToReady };
}

/**
 * Resolves each agent's group for rendering. A transient result keeps the last
 * settled group, so rows hold their place during checks and rescans. `moved`
 * names the most recent agent that went from sign-in to Ready. Its sequence
 * changes on every move, so a repeat move to the same agent is announced too.
 */
export function useAgentReadinessGroups(readiness: ReadonlyMap<string, AgentReadiness>) {
  const [settled, setSettled] = useState<SettledGroups>({});
  const [moved, setMoved] = useState<{ name: string; sequence: number } | null>(null);

  useEffect(() => {
    const result = settleGroups(settled, readiness);
    if (result.next === settled) return;
    setSettled(result.next);
    const name = result.movedToReady.at(-1);
    if (name !== undefined)
      setMoved((current) => ({ name, sequence: (current?.sequence ?? 0) + 1 }));
  }, [settled, readiness]);

  const groups = useMemo(() => {
    const resolved = new Map<string, AgentReadiness>();
    for (const [name, result] of readiness) {
      resolved.set(name, retainSettledGroup(result, settled[name]));
    }
    return resolved;
  }, [readiness, settled]);

  return { groups, moved };
}
