import { cleanup, renderHook } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { create } from "zustand";
import { immer } from "zustand/middleware/immer";
import { createSessionSlice } from "@/lib/state/slices/session/session-slice";
import { createSessionRuntimeSlice } from "@/lib/state/slices/session-runtime/session-runtime-slice";
import type { SessionSlice } from "@/lib/state/slices/session/types";
import type { SessionRuntimeSlice } from "@/lib/state/slices/session-runtime/types";
import { sessionId as toSessionId, taskId as toTaskId, type TaskSession } from "@/lib/types/http";
import { useProcessedMessages } from "@/hooks/use-processed-messages";
import { useTaskDescriptionEligibility } from "./use-task-description-eligibility";

type CombinedSlice = SessionSlice & SessionRuntimeSlice;

function makeStore() {
  return create<CombinedSlice>()(
    immer((set) => ({
      // eslint-disable-next-line @typescript-eslint/no-explicit-any
      ...(createSessionSlice as any)(set),
      // eslint-disable-next-line @typescript-eslint/no-explicit-any
      ...(createSessionRuntimeSlice as any)(set),
    })),
  );
}

let reviewStore: ReturnType<typeof makeStore>;

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: CombinedSlice) => unknown) => selector(reviewStore.getState()),
}));

const TASK_ID = toTaskId("task-1");
const SOURCE_DESCRIPTION = "SOURCE ONLY";

function makeSession(overrides: Partial<Omit<TaskSession, "id">> & { id: string }): TaskSession {
  const { id, ...rest } = overrides;
  return {
    id: toSessionId(id),
    task_id: TASK_ID,
    state: "WAITING_FOR_INPUT",
    started_at: "2026-04-20T00:00:00Z",
    updated_at: "2026-04-20T00:00:00Z",
    ...rest,
  };
}

function fetched(...ids: string[]): ReadonlySet<string> {
  return new Set(ids);
}

function visibleRowIds(session: string): string[] {
  const id = toSessionId(session);
  const { result, unmount } = renderHook(() => {
    const state = reviewStore.getState();
    const selected = state.taskSessions.items[id];
    const taskDescriptionEligible = useTaskDescriptionEligibility(selected, TASK_ID);
    return useProcessedMessages([], TASK_ID, id, SOURCE_DESCRIPTION, {
      historyInitialized: true,
      hasOlderMessages: false,
      taskDescriptionEligible,
    }).allMessages.map((message) => message.id);
  });
  const rows = result.current;
  unmount();
  return rows;
}

function visibleContents(session: string): string[] {
  const id = toSessionId(session);
  const { result, unmount } = renderHook(() => {
    const state = reviewStore.getState();
    const selected = state.taskSessions.items[id];
    const taskDescriptionEligible = useTaskDescriptionEligibility(selected, TASK_ID);
    return useProcessedMessages(
      [
        {
          id: "progress",
          type: "message",
          author_type: "agent",
          content: "boot",
          task_id: TASK_ID,
          session_id: id,
          created_at: "",
        },
      ],
      TASK_ID,
      id,
      SOURCE_DESCRIPTION,
      {
        historyInitialized: true,
        hasOlderMessages: false,
        taskDescriptionEligible,
      },
    ).allMessages.map((message) => message.content);
  });
  const rows = result.current;
  unmount();
  return rows;
}

afterEach(() => {
  cleanup();
});

describe("useTaskDescriptionEligibility", () => {
  it("withholds live partial rows until a full snapshot resolves them", () => {
    reviewStore = makeStore();
    const api = reviewStore.getState();

    api.setTaskSessionsForTask(TASK_ID, [makeSession({ id: "source" })], {}, fetched("source"));
    expect(visibleRowIds("source")).toEqual(["task-description"]);

    api.upsertTaskSessionFromEvent(TASK_ID, makeSession({ id: "destination", state: "STARTING" }));
    expect(visibleRowIds("destination")).toEqual([]);

    const pendingDestination =
      reviewStore.getState().taskSessions.items[toSessionId("destination")];
    // A list response appends the live partial row without fetched provenance.
    api.setTaskSessionsForTask(
      TASK_ID,
      [makeSession({ id: "source" }), pendingDestination],
      {},
      fetched("source"),
    );
    expect(visibleRowIds("destination")).toEqual([]);
    expect(
      reviewStore.getState().taskSessions.authoritativeBySessionId?.[toSessionId("destination")],
    ).toBeUndefined();

    // Failed-read reconciliation carries live rows with empty fetched provenance.
    api.setTaskSessionsForTask(
      TASK_ID,
      reviewStore.getState().taskSessionsByTask.itemsByTaskId[TASK_ID],
      {},
      fetched(),
    );
    expect(visibleRowIds("destination")).toEqual([]);

    api.upsertTaskSessionFromEvent(TASK_ID, makeSession({ id: "legacy", state: "STARTING" }));
    expect(visibleRowIds("legacy")).toEqual([]);
    api.setTaskSessionsForTask(
      TASK_ID,
      [makeSession({ id: "legacy", state: "WAITING_FOR_INPUT" })],
      {},
      fetched("legacy"),
    );
    expect(visibleRowIds("legacy")).toEqual(["task-description"]);

    api.setTaskSessionsForTask(
      TASK_ID,
      [
        makeSession({
          id: "destination",
          state: "FAILED",
          metadata: { workflow_replacement: true },
        }),
      ],
      {},
      fetched("destination"),
    );
    expect(visibleRowIds("destination")).toEqual([]);
  });

  it("keeps a partial row unresolved across a read cursor update and failed read", () => {
    reviewStore = makeStore();
    const api = reviewStore.getState();
    const destination = toSessionId("session-1");

    api.setTaskSessionsForTask(TASK_ID, [makeSession({ id: "source" })], {}, fetched("source"));
    api.upsertTaskSessionFromEvent(TASK_ID, makeSession({ id: "session-1", state: "STARTING" }));
    expect(visibleContents("session-1")).toEqual(["boot"]);

    api.updateSessionReadCursor(destination, "progress");
    api.setTaskSessionsForTask(
      TASK_ID,
      reviewStore.getState().taskSessionsByTask.itemsByTaskId[TASK_ID],
      {},
      fetched(),
    );
    expect(visibleContents("session-1")).toEqual(["boot"]);
    expect(
      reviewStore.getState().taskSessions.authoritativeBySessionId?.[destination],
    ).toBeUndefined();

    api.setTaskSessionsForTask(
      TASK_ID,
      [makeSession({ id: "session-1", metadata: { workflow_replacement: true } })],
      {},
      fetched("session-1"),
    );
    expect(visibleContents("session-1")).toEqual(["boot"]);
  });

  it("clears authority when a session is removed and keeps a recreated partial row withheld", () => {
    reviewStore = makeStore();
    const api = reviewStore.getState();
    const legacy = toSessionId("legacy");

    api.setTaskSessionsForTask(TASK_ID, [makeSession({ id: "legacy" })], {}, fetched("legacy"));
    expect(visibleRowIds("legacy")).toEqual(["task-description"]);

    api.removeTaskSession(TASK_ID, legacy);
    expect(reviewStore.getState().taskSessions.authoritativeBySessionId?.[legacy]).toBeUndefined();

    api.upsertTaskSessionFromEvent(TASK_ID, makeSession({ id: "legacy", state: "STARTING" }));
    expect(visibleRowIds("legacy")).toEqual([]);
  });
});
