import { produce } from "immer";
import { expect, it } from "vitest";
import { defaultState } from "@/lib/state/default-state";
import type { AppState, HydrationState } from "@/lib/state/store";
import type { RecoverySummary, TaskSession } from "@/lib/types/http";
import { hydrateState } from "./hydrator";

it.each([
  {
    name: "preserves live availability against an older snapshot",
    currentRevision: 3,
    incomingRevision: 2,
  },
  {
    name: "clears a stale block when the newer snapshot omits it",
    currentRevision: 2,
    incomingRevision: 3,
  },
])("$name", ({ currentRevision, incomingRevision }) => {
  const summary: RecoverySummary = {
    task_id: "task",
    session_id: "session",
    generation: 1,
    revision: 3,
    workspace_lifetime: "resource",
    output_recovery: "journaled",
    offline_cancellation: "supported",
    connection: "connected",
    history_integrity: "verified",
    turn_disposition: "completed",
    safe_action: "none",
  };
  const existing = structuredClone(defaultState) as AppState;
  const session = {
    id: "session",
    task_id: "task",
    state: "IDLE",
    recovery_summary: {
      ...summary,
      revision: currentRevision,
      ...(currentRevision === 2 ? { send_blocked: true } : {}),
    },
  } as TaskSession;
  existing.taskSessions.items.session = session;
  const snapshot = {
    ...summary,
    revision: incomingRevision,
    ...(incomingRevision === 2 ? { send_blocked: true } : {}),
  };
  const incoming = {
    taskSessions: { items: { session: { ...session, recovery_summary: snapshot } } },
  } as HydrationState;
  const result = produce(existing, (draft) => hydrateState(draft, incoming));
  expect(result.taskSessions.items.session.recovery_summary).toEqual(summary);
});
