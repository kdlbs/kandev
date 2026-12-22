import { getSessionReadScope } from "@/lib/state/session-read-coordinator";
import { act, cleanup } from "@testing-library/react";
import type { StoreApi } from "zustand";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { WebSocketClient } from "@/lib/ws/client";
import { setWebSocketClient } from "@/lib/ws/connection";
import type { CumulativeDiff, SessionCommit } from "@/lib/state/slices/session-runtime/types";
import { renderSessionRead } from "./session-read-test-helpers";
import { useSessionCommits } from "./use-session-commits";
import { invalidateCumulativeDiffCache, useCumulativeDiff } from "./use-cumulative-diff";
import type { AppState } from "@/lib/state/store";
import { registerTasksHandlers } from "@/lib/ws/handlers/tasks";
import { sessionId as toSessionId, taskId as toTaskId, type TaskSession } from "@/lib/types/http";

const COMMITS_ACTION = "session.git.commits";
const DIFF_ACTION = "session.cumulative_diff";
const DELETED_TASK = "deleted-task";
const TASK_DELETED = "task.deleted";

function taskSession(id: string, taskId: string): TaskSession {
  return {
    id: toSessionId(id),
    task_id: toTaskId(taskId),
    state: "WAITING_FOR_INPUT",
    started_at: "2026-10-27T10:00:00Z",
    updated_at: "2026-10-27T10:00:00Z",
  };
}

type Request = { id: string; action: string; payload: { session_id: string } };

class GitReadSocket {
  static instance: GitReadSocket;
  onopen: (() => void) | null = null;
  onmessage: ((event: { data: string }) => void) | null = null;
  readonly sent: Request[] = [];

  constructor() {
    GitReadSocket.instance = this;
  }

  send(data: string) {
    this.sent.push(JSON.parse(data));
  }

  respond(action: string, payload: unknown, type = "response") {
    const request = this.sent.findLast((entry) => entry.action === action);
    if (!request) throw new Error(`No request for ${action}`);
    this.onmessage?.({ data: JSON.stringify({ type, id: request.id, payload }) });
  }

  respondFor(action: string, sessionId: string, payload: unknown, type = "response") {
    const request = this.sent.findLast(
      (entry) => entry.action === action && entry.payload.session_id === sessionId,
    );
    if (!request) throw new Error(`No request for ${action} and ${sessionId}`);
    this.onmessage?.({ data: JSON.stringify({ type, id: request.id, payload }) });
  }

  close() {}
}

const commit: SessionCommit = {
  id: "commit",
  session_id: "session",
  commit_sha: "head",
  parent_sha: "base",
  author_name: "Test",
  author_email: "test@example.test",
  commit_message: "A committed change",
  committed_at: "2026-10-17T00:00:00Z",
  created_at: "2026-10-17T00:00:00Z",
  files_changed: 1,
  insertions: 1,
  deletions: 0,
};
const diff: CumulativeDiff = {
  session_id: "session",
  base_commit: "base",
  head_commit: "head",
  total_commits: 1,
  files: { "change.txt": { path: "change.txt", status: "added", staged: false, additions: 1 } },
};

let client: WebSocketClient;
beforeEach(() => {
  vi.useFakeTimers();
  vi.stubGlobal("WebSocket", GitReadSocket);
  client = new WebSocketClient("ws://test", undefined, { enabled: false });
  client.connect();
  GitReadSocket.instance.onopen?.();
  setWebSocketClient(client);
});
afterEach(() => {
  cleanup();
  setWebSocketClient(null);
  client.disconnect();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

describe("deleted task Git reads", () => {
  it("does not restart reads when a deleted session is mounted again", async () => {
    const { result, rerender } = renderSessionRead(
      (sessionId: string | null) => useCumulativeDiff(sessionId),
      "session" as string | null,
      (store) => {
        store.setState((state) => ({
          taskSessions: {
            ...state.taskSessions,
            items: { session: taskSession("session", DELETED_TASK) },
          },
        }));
      },
    );
    act(() => {
      const handler = registerTasksHandlers(result.current.store)[TASK_DELETED]!;
      handler({
        type: "notification",
        action: TASK_DELETED,
        payload: { task_id: DELETED_TASK },
      } as Parameters<typeof handler>[0]);
    });
    rerender(null);
    rerender("session");
    await act(async () => vi.advanceTimersByTimeAsync(60_000));
    expect(
      GitReadSocket.instance.sent.filter((request) => request.payload.session_id === "session"),
    ).toHaveLength(1);
  });

  it("preserves a sibling commit read when the deleted session owned the shared environment", async () => {
    const { result } = renderSessionRead(
      () => ({ kept: useSessionCommits("other"), deleted: useSessionCommits("session") }),
      undefined,
      (store) => {
        store.setState((state) => ({
          environmentIdBySessionId: { session: "environment", other: "environment" },
          taskSessions: {
            ...state.taskSessions,
            items: { session: taskSession("session", DELETED_TASK) },
          },
        }));
      },
    );
    act(() => {
      const handler = registerTasksHandlers(result.current.store)[TASK_DELETED]!;
      handler({
        type: "notification",
        action: TASK_DELETED,
        payload: { task_id: DELETED_TASK },
      } as Parameters<typeof handler>[0]);
    });
    await act(async () => {
      GitReadSocket.instance.respondFor(COMMITS_ACTION, "other", { commits: [commit] });
      GitReadSocket.instance.respondFor(COMMITS_ACTION, "session", { commits: [] });
    });
    expect(result.current.value.kept.commits).toEqual([commit]);
  });
});

describe("deleted task Git read recovery", () => {
  it("discards a deleted session's late result while a shared-environment session continues", async () => {
    const { result } = renderSessionRead(
      () => ({ deleted: useCumulativeDiff("session"), kept: useCumulativeDiff("other") }),
      undefined,
      (store) => {
        store.setState((state) => ({
          environmentIdBySessionId: { session: "environment", other: "environment" },
          taskSessions: {
            ...state.taskSessions,
            items: {
              session: taskSession("session", DELETED_TASK),
              other: taskSession("other", "kept-task"),
            },
          },
        }));
      },
    );
    act(() => {
      const handler = registerTasksHandlers(result.current.store)[TASK_DELETED]!;
      handler({
        type: "notification",
        action: TASK_DELETED,
        payload: { task_id: DELETED_TASK },
      } as Parameters<typeof handler>[0]);
    });
    await act(async () => {
      GitReadSocket.instance.respondFor(DIFF_ACTION, "session", { cumulative_diff: diff });
      GitReadSocket.instance.respondFor(DIFF_ACTION, "other", { cumulative_diff: diff });
    });
    expect(result.current.value.deleted.diff).toBeNull();
    expect(result.current.value.kept.diff).toEqual(diff);
    await act(async () => vi.advanceTimersByTimeAsync(60_000));
    expect(
      GitReadSocket.instance.sent.filter((request) => request.payload.session_id === "session"),
    ).toHaveLength(1);
  });

  it.each(["mapped", "fallback"])(
    "stops retries when a task is deleted with a %s session binding",
    async (binding) => {
      const { result } = renderSessionRead(
        () => useGitReads(),
        undefined,
        (store) => {
          store.setState((state) => ({
            taskSessions: {
              ...state.taskSessions,
              items: { session: taskSession("session", DELETED_TASK) },
            },
            ...(binding === "fallback" ? { environmentIdBySessionId: {} } : {}),
          }));
        },
      );
      await act(async () => rejectReads("INTERNAL_ERROR"));
      act(() => {
        const handler = registerTasksHandlers(result.current.store)[TASK_DELETED]!;
        handler({
          type: "notification",
          action: TASK_DELETED,
          payload: { task_id: DELETED_TASK },
        } as Parameters<typeof handler>[0]);
      });
      await act(async () => vi.advanceTimersByTimeAsync(60_000));
      expect(
        GitReadSocket.instance.sent.filter((request) => request.payload.session_id === "session"),
      ).toHaveLength(2);
    },
  );
});

type PressureReadState = {
  store: StoreApi<AppState>;
  value: {
    pressured: ReturnType<typeof useGitReads>;
    idle: ReturnType<typeof useGitReads>;
  };
};
type ReadRequestCount = (action: string, sessionId: string) => number;

function readRequestCount(action: string, sessionId: string) {
  return GitReadSocket.instance.sent.filter(
    (request) => request.action === action && request.payload.session_id === sessionId,
  ).length;
}

async function verifyInitialPressureSchedule(readCount: ReadRequestCount) {
  expect(
    GitReadSocket.instance.sent.map((request) => [request.action, request.payload.session_id]),
  ).toEqual([
    [COMMITS_ACTION, "session"],
    [DIFF_ACTION, "session"],
    [COMMITS_ACTION, "other"],
    [DIFF_ACTION, "other"],
  ]);
  await act(async () => {
    GitReadSocket.instance.respondFor(COMMITS_ACTION, "other", { commits: [] });
    GitReadSocket.instance.respondFor(COMMITS_ACTION, "session", {
      ready: false,
      reason: "agent_not_ready",
    });
    GitReadSocket.instance.respondFor(DIFF_ACTION, "other", { cumulative_diff: null });
    GitReadSocket.instance.respondFor(DIFF_ACTION, "session", { cumulative_diff: null });
  });
  await act(async () => vi.advanceTimersByTimeAsync(1999));
  expect(readCount(COMMITS_ACTION, "session")).toBe(1);
  await act(async () => vi.advanceTimersByTimeAsync(1));
  expect(readCount(COMMITS_ACTION, "session")).toBe(2);
  await act(async () =>
    GitReadSocket.instance.respondFor(COMMITS_ACTION, "session", { commits: [] }),
  );
}

async function verifyPressureBackgroundRefreshes(
  state: PressureReadState,
  readCount: ReadRequestCount,
) {
  act(() => setMemoryPressureSnapshot(state.store, ["session"]));
  act(() => {
    state.store.getState().bumpSessionCommitsRefetch("session");
    state.store.getState().bumpSessionCommitsRefetch("other");
    invalidateCumulativeDiffCache(state.store, "environment");
  });
  expect(readCount(COMMITS_ACTION, "other")).toBe(2);
  expect(readCount(DIFF_ACTION, "other")).toBe(1);
  expect(readCount(COMMITS_ACTION, "session")).toBe(2);
  expect(readCount(DIFF_ACTION, "session")).toBe(1);

  await act(async () => vi.advanceTimersByTimeAsync(5000));
  expect(readCount(COMMITS_ACTION, "session")).toBe(2);
  expect(readCount(DIFF_ACTION, "session")).toBe(1);
  await act(async () => {
    GitReadSocket.instance.respondFor(COMMITS_ACTION, "other", { commits: [] });
    GitReadSocket.instance.respondFor(DIFF_ACTION, "other", { cumulative_diff: null });
  });
  await act(async () => vi.advanceTimersByTimeAsync(25_000));
  expect(readCount(COMMITS_ACTION, "session")).toBe(3);
  expect(readCount(DIFF_ACTION, "session")).toBe(2);
  await act(async () => {
    GitReadSocket.instance.respondFor(COMMITS_ACTION, "session", { commits: [] });
    GitReadSocket.instance.respondFor(DIFF_ACTION, "session", { cumulative_diff: null });
  });
}

async function verifyPressureRecoveryAndManualRefresh(
  state: PressureReadState,
  readCount: ReadRequestCount,
) {
  act(() => {
    setMemoryPressureSnapshot(state.store, []);
    state.store.getState().bumpSessionCommitsRefetch("session");
    invalidateCumulativeDiffCache(state.store, "environment");
  });
  await act(async () => vi.advanceTimersByTimeAsync(200));
  expect(readCount(COMMITS_ACTION, "session")).toBe(4);
  expect(readCount(DIFF_ACTION, "session")).toBe(3);
  await act(async () => {
    GitReadSocket.instance.respondFor(COMMITS_ACTION, "session", { commits: [] });
    GitReadSocket.instance.respondFor(DIFF_ACTION, "session", { cumulative_diff: null });
  });

  act(() => setMemoryPressureSnapshot(state.store, ["session"]));
  let manualRefresh: Promise<void> | undefined;
  let manualDiffRefresh: Promise<void> | undefined;
  act(() => {
    manualRefresh = state.value.pressured.commits.refetch();
    manualDiffRefresh = state.value.pressured.diff.refetch();
  });
  expect(readCount(COMMITS_ACTION, "session")).toBe(5);
  expect(readCount(DIFF_ACTION, "session")).toBe(4);
  await act(async () => {
    GitReadSocket.instance.respondFor(COMMITS_ACTION, "session", { commits: [] });
    GitReadSocket.instance.respondFor(DIFF_ACTION, "session", { cumulative_diff: null });
    await manualRefresh;
    await manualDiffRefresh;
  });
}

describe("slow Changes panel Git reads", () => {
  it("throttles only a pressured session's background reads and keeps refresh and recovery immediate", async () => {
    const { result } = renderSessionRead(
      () => ({ pressured: useGitReads("session"), idle: useGitReads("other") }),
      undefined,
      (store) => setMemoryPressureSnapshot(store, ["session"]),
    );
    const readCount = readRequestCount;
    await verifyInitialPressureSchedule(readCount);
    await verifyPressureBackgroundRefreshes(result.current, readCount);
    await verifyPressureRecoveryAndManualRefresh(result.current, readCount);
  });
});

describe("slow Changes panel Git read recovery", () => {
  it("refreshes both comparison reads once immediately under pressure", async () => {
    const { result } = renderSessionRead(
      () => useGitReads(),
      undefined,
      (store) => setMemoryPressureSnapshot(store, ["session"]),
    );
    await act(async () => respondWithData());
    act(() => getSessionReadScope(result.current.store).refreshComparison("environment"));
    expect(GitReadSocket.instance.sent.slice(2).map((request) => request.action)).toEqual([
      COMMITS_ACTION,
      DIFF_ACTION,
    ]);
    await act(async () => respondWithData());
    await act(async () => vi.advanceTimersByTimeAsync(30_000));
    expect(GitReadSocket.instance.sent).toHaveLength(4);
  });

  it("releases delayed reads when a sample expires without another notification", async () => {
    const { result } = renderSessionRead(
      () => useSessionCommits("session"),
      undefined,
      (store) => setMemoryPressureSnapshot(store, ["session"]),
    );
    await act(async () => GitReadSocket.instance.respond(COMMITS_ACTION, { commits: [] }));
    act(() => result.current.store.getState().bumpSessionCommitsRefetch("session"));
    await act(async () => vi.advanceTimersByTimeAsync(15_000));
    expect(GitReadSocket.instance.sent).toHaveLength(1);
    await act(async () => vi.advanceTimersByTimeAsync(1));
    expect(GitReadSocket.instance.sent).toHaveLength(2);
  });

  it("ignores stale pressure samples and cancels delayed work across disconnect", async () => {
    const { result } = renderSessionRead(
      () => useSessionCommits("session"),
      undefined,
      (store) => setMemoryPressureSnapshot(store, ["session"], Date.now() - 60_000),
    );
    expect(GitReadSocket.instance.sent).toHaveLength(1);
    await act(async () => GitReadSocket.instance.respond(COMMITS_ACTION, { commits: [] }));

    act(() => result.current.store.getState().bumpSessionCommitsRefetch("session"));
    expect(GitReadSocket.instance.sent).toHaveLength(2);
    await act(async () => GitReadSocket.instance.respond(COMMITS_ACTION, { commits: [] }));

    act(() => {
      setMemoryPressureSnapshot(result.current.store, ["session"]);
      result.current.store.getState().bumpSessionCommitsRefetch("session");
    });
    expect(GitReadSocket.instance.sent).toHaveLength(2);
    act(() => result.current.store.getState().setConnectionStatus("disconnected"));
    await act(async () => vi.advanceTimersByTimeAsync(60_000));
    expect(GitReadSocket.instance.sent).toHaveLength(2);

    act(() => {
      setMemoryPressureSnapshot(result.current.store, []);
      result.current.store.getState().setConnectionStatus("connected");
    });
    expect(GitReadSocket.instance.sent).toHaveLength(3);
  });

  it.each([6500, 29_000])("publishes commits and diff arriving after %i ms", async (delay) => {
    const { result } = renderSessionRead(
      () => ({ commits: useSessionCommits("session"), diff: useCumulativeDiff("session") }),
      undefined,
    );

    await act(async () => vi.advanceTimersByTimeAsync(delay));
    await act(async () => {
      GitReadSocket.instance.respond(COMMITS_ACTION, { success: true, commits: [commit] });
      GitReadSocket.instance.respond(DIFF_ACTION, { cumulative_diff: diff });
    });
    expect(result.current.value.commits.commits).toEqual([commit]);
    expect(result.current.value.diff.diff).toEqual(diff);
    expect(result.current.value.commits.loading).toBe(false);
    expect(result.current.value.diff).toMatchObject({ loading: false, error: null });
    expect(GitReadSocket.instance.sent.map((request) => request.action)).toEqual([
      COMMITS_ACTION,
      DIFF_ACTION,
    ]);
  });

  it("automatically retries timed-out reads once for all consumers and stops after success", async () => {
    const { result } = renderSessionRead(() => [useGitReads(), useGitReads()], undefined);
    await act(async () => vi.advanceTimersByTimeAsync(30_000));
    for (const consumer of result.current.value) {
      expect(consumer.commits.loading).toBe(true);
      expect(consumer.diff).toMatchObject({ loading: true, error: null });
    }
    await act(async () => vi.advanceTimersByTimeAsync(4999));
    expect(GitReadSocket.instance.sent).toHaveLength(2);
    await act(async () => vi.advanceTimersByTimeAsync(1));
    expect(GitReadSocket.instance.sent).toHaveLength(4);
    await act(async () => respondWithData());
    for (const consumer of result.current.value) {
      expect(consumer.commits).toMatchObject({ commits: [commit], loading: false });
      expect(consumer.diff).toMatchObject({ diff, loading: false, error: null });
    }
    await act(async () => vi.advanceTimersByTimeAsync(60_000));
    expect(GitReadSocket.instance.sent).toHaveLength(4);
  });
});

describe("slow Changes panel Git retry and error behavior", () => {
  it.each(["INTERNAL_ERROR", "UNAVAILABLE", "timeout"])(
    "retains the last data through a failed refresh (%s) and accepts an empty recovery",
    async (failure) => {
      const observed: { commits: SessionCommit[]; diff: CumulativeDiff | null }[] = [];
      const { result } = renderSessionRead(() => {
        const value = useGitReads();
        observed.push({ commits: value.commits.commits, diff: value.diff.diff });
        return value;
      }, undefined);
      await act(async () => respondWithData());
      observed.length = 0;
      act(() => {
        result.current.store.getState().bumpSessionCommitsRefetch("session");
        invalidateCumulativeDiffCache(result.current.store, "environment");
      });
      await act(async () => vi.advanceTimersByTimeAsync(200));
      if (failure === "timeout") {
        await act(async () => vi.advanceTimersByTimeAsync(30_000));
      } else {
        await act(async () => rejectReads(failure));
      }
      await act(async () => vi.advanceTimersByTimeAsync(5000));
      expect(GitReadSocket.instance.sent).toHaveLength(6);
      expect(observed.length).toBeGreaterThan(0);
      for (const snapshot of observed) expect(snapshot).toEqual({ commits: [commit], diff });
      await act(async () => {
        GitReadSocket.instance.respond(COMMITS_ACTION, { commits: [] });
        GitReadSocket.instance.respond(DIFF_ACTION, { cumulative_diff: null });
      });
      expect(result.current.value.commits).toMatchObject({ commits: [], loading: false });
      expect(result.current.value.diff).toMatchObject({ diff: null, loading: false, error: null });
    },
  );

  it.each(["FORBIDDEN", "NOT_FOUND"])("does not retry a permanent %s error", async (code) => {
    const { result } = renderSessionRead(() => useGitReads(), undefined);
    await act(async () => rejectReads(code));
    await act(async () => vi.advanceTimersByTimeAsync(60_000));
    expect(GitReadSocket.instance.sent).toHaveLength(2);
    expect(result.current.value.commits.loading).toBe(false);
    expect(result.current.value.diff).toMatchObject({ loading: false, error: code });
  });

  it.each(["unmount", "session switch", "disconnect"])(
    "cancels scheduled recovery on %s",
    async (change) => {
      const { result, unmount, rerender } = renderSessionRead(useGitReads, "session" as string);
      await act(async () => rejectReads("UNAVAILABLE"));
      expect(result.current.value.diff.loading).toBe(true);
      if (change === "unmount") unmount();
      if (change === "session switch") rerender("other");
      if (change === "disconnect") {
        act(() => result.current.store.getState().setConnectionStatus("disconnected"));
      }
      await act(async () => vi.advanceTimersByTimeAsync(60_000));
      expect(
        GitReadSocket.instance.sent.filter((request) => request.payload.session_id === "session"),
      ).toHaveLength(2);
    },
  );
});

function setMemoryPressureSnapshot(
  store: StoreApi<AppState>,
  pressuredSessions: string[],
  sampleTime = Date.now(),
) {
  const timestamp = new Date(sampleTime).toISOString();
  const pressured = new Set(pressuredSessions);
  store.setState((state) => ({
    system: {
      ...state.system,
      metrics: {
        timestamp,
        interval_seconds: 5,
        sources: ["session", "other"].map((sessionId) => ({
          id: "execution-" + sessionId,
          label: "Execution",
          kind: "execution",
          session_id: sessionId,
          metrics: [],
          memory_pressure: {
            observed_at: timestamp,
            assessment_available: true,
            sustained: pressured.has(sessionId),
          },
        })),
      } as never,
    },
  }));
}

function useGitReads(sessionId = "session") {
  return { commits: useSessionCommits(sessionId), diff: useCumulativeDiff(sessionId) };
}

function respondWithData() {
  GitReadSocket.instance.respond(COMMITS_ACTION, { commits: [commit] });
  GitReadSocket.instance.respond(DIFF_ACTION, { cumulative_diff: diff });
}

function rejectReads(code: string) {
  GitReadSocket.instance.respond(COMMITS_ACTION, { code, message: code }, "error");
  GitReadSocket.instance.respond(DIFF_ACTION, { code, message: code }, "error");
}
