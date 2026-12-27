import { act, cleanup } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { WebSocketClient } from "@/lib/ws/client";
import { setWebSocketClient } from "@/lib/ws/connection";
import type { CumulativeDiff, SessionCommit } from "@/lib/state/slices/session-runtime/types";
import { renderSessionRead } from "./session-read-test-helpers";
import { useSessionCommits } from "./use-session-commits";
import { invalidateCumulativeDiffCache, useCumulativeDiff } from "./use-cumulative-diff";
import {
  sessionId as toSessionId,
  taskId as toTaskId,
  type RecoverySummary,
  type TaskSession,
} from "@/lib/types/http";
import { applyRecoverySummary } from "@/lib/ws/handlers/session-delivery-storage";

const COMMITS_ACTION = "session.git.commits";
const DIFF_ACTION = "session.cumulative_diff";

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

function taskSession(id: string, taskId: string): TaskSession {
  return {
    id: toSessionId(id),
    task_id: toTaskId(taskId),
    state: "WAITING_FOR_INPUT",
    started_at: "2026-10-27T10:00:00Z",
    updated_at: "2026-10-27T10:00:00Z",
  };
}

function recoverySummary(
  sessionId: string,
  taskId: string,
  overrides: Partial<RecoverySummary> = {},
): RecoverySummary {
  return {
    task_id: taskId,
    session_id: sessionId,
    generation: 1,
    revision: 1,
    workspace_lifetime: "resource",
    output_recovery: "journaled",
    offline_cancellation: "supported",
    connection: "connected",
    history_integrity: "verified",
    turn_disposition: "running",
    safe_action: "none",
    ...overrides,
  };
}

function withRecoveringSession(overrides: Partial<RecoverySummary> = {}) {
  return recoverySummary("session", "task", {
    connection: "reconnecting",
    history_integrity: "unverified",
    turn_disposition: "unknown",
    safe_action: "none",
    stage: "waking",
    recheck_allowed: true,
    ...overrides,
  });
}

function useGitReads(sessionId = "session") {
  return { commits: useSessionCommits(sessionId), diff: useCumulativeDiff(sessionId) };
}

function sessionReadCount(sessionId = "session") {
  return GitReadSocket.instance.sent.filter((request) => request.payload.session_id === sessionId)
    .length;
}

async function advance(ms: number) {
  await act(async () => {
    await vi.advanceTimersByTimeAsync(ms);
  });
}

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

describe("session recovery Git read pause", () => {
  it("pauses only the unavailable session, keeps cached data and refreshes once after recovery", async () => {
    const { result } = renderSessionRead(
      () => ({ blocked: useGitReads("session"), sibling: useGitReads("other") }),
      undefined,
      (store) => {
        store.setState((state) => ({
          environmentIdBySessionId: { session: "environment", other: "other-environment" },
          taskSessions: {
            ...state.taskSessions,
            items: {
              session: taskSession("session", "task"),
              other: taskSession("other", "other-task"),
            },
          },
        }));
      },
    );
    await act(async () => {
      GitReadSocket.instance.respondFor(COMMITS_ACTION, "session", { commits: [commit] });
      GitReadSocket.instance.respondFor(COMMITS_ACTION, "other", { commits: [commit] });
      GitReadSocket.instance.respondFor(DIFF_ACTION, "session", { cumulative_diff: diff });
      GitReadSocket.instance.respondFor(DIFF_ACTION, "other", { cumulative_diff: null });
    });
    expect(result.current.value.blocked.commits.commits).toEqual([commit]);
    expect(result.current.value.blocked.diff.diff).toEqual(diff);
    const initialSessionReads = sessionReadCount();
    const initialOtherReads = sessionReadCount("other");

    act(() => {
      applyRecoverySummary(result.current.store, withRecoveringSession());
    });
    expect(result.current.value.blocked.commits.paused).toBe(true);
    expect(result.current.value.blocked.commits.stale).toBe(true);
    expect(result.current.value.blocked.diff.paused).toBe(true);
    expect(result.current.value.blocked.diff.stale).toBe(true);
    expect(result.current.value.blocked.commits.commits).toEqual([commit]);
    expect(result.current.value.blocked.diff.diff).toEqual(diff);

    act(() => {
      result.current.store.getState().bumpSessionCommitsRefetch("session");
      result.current.store.getState().bumpSessionCommitsRefetch("other");
      invalidateCumulativeDiffCache(result.current.store, "environment");
    });
    await act(async () => {
      GitReadSocket.instance.respondFor(COMMITS_ACTION, "other", { commits: [commit] });
      GitReadSocket.instance.respondFor(DIFF_ACTION, "other", { cumulative_diff: null });
      await vi.advanceTimersByTimeAsync(60_000);
    });
    expect(sessionReadCount()).toBe(initialSessionReads);
    expect(sessionReadCount("other")).toBeGreaterThan(initialOtherReads);

    let commitsRefresh: Promise<void> | undefined;
    let diffRefresh: Promise<void> | undefined;
    act(() => {
      commitsRefresh = result.current.value.blocked.commits.refetch();
      diffRefresh = result.current.value.blocked.diff.refetch();
    });
    await act(async () => {
      GitReadSocket.instance.respondFor(COMMITS_ACTION, "session", { commits: [commit] });
      GitReadSocket.instance.respondFor(DIFF_ACTION, "session", { cumulative_diff: diff });
      await commitsRefresh;
      await diffRefresh;
    });
    const afterExplicit = sessionReadCount();
    expect(afterExplicit).toBe(initialSessionReads + 2);

    act(() => {
      applyRecoverySummary(
        result.current.store,
        recoverySummary("session", "task", {
          revision: 2,
          connection: "connected",
          history_integrity: "verified",
          turn_disposition: "running",
        }),
      );
    });
    await advance(0);
    expect(result.current.value.blocked.commits.paused).toBe(false);
    expect(result.current.value.blocked.diff.paused).toBe(false);
    await act(async () => {
      GitReadSocket.instance.respondFor(COMMITS_ACTION, "session", { commits: [commit] });
      GitReadSocket.instance.respondFor(DIFF_ACTION, "session", { cumulative_diff: diff });
    });
    expect(sessionReadCount()).toBe(afterExplicit + 2);
    await advance(60_000);
    expect(sessionReadCount()).toBe(afterExplicit + 2);
  });
});

describe("session recovery Git initial attachment", () => {
  it("does not start automatic reads on an initially unavailable session and refreshes once on attachment", async () => {
    const { result } = renderSessionRead(
      () => ({ blocked: useGitReads("session"), sibling: useGitReads("other") }),
      undefined,
      (store) => {
        store.setState((state) => ({
          environmentIdBySessionId: { session: "environment", other: "other-environment" },
          taskSessions: {
            ...state.taskSessions,
            items: {
              session: {
                ...taskSession("session", "task"),
                recovery_summary: withRecoveringSession(),
              },
              other: taskSession("other", "other-task"),
            },
          },
        }));
      },
    );
    expect(result.current.value.blocked.commits.paused).toBe(true);
    expect(sessionReadCount()).toBe(0);
    expect(sessionReadCount("other")).toBe(2);
    await act(async () => {
      GitReadSocket.instance.respondFor(COMMITS_ACTION, "other", { commits: [] });
      GitReadSocket.instance.respondFor(DIFF_ACTION, "other", { cumulative_diff: null });
      await vi.advanceTimersByTimeAsync(60_000);
    });
    expect(sessionReadCount()).toBe(0);

    act(() => {
      applyRecoverySummary(
        result.current.store,
        recoverySummary("session", "task", {
          revision: 2,
          connection: "connected",
          history_integrity: "verified",
          turn_disposition: "running",
        }),
      );
    });
    expect(result.current.value.blocked.commits.paused).toBe(false);
    expect(result.current.value.blocked.diff.paused).toBe(false);
    await advance(0);
    expect(sessionReadCount()).toBe(2);
    await act(async () => {
      GitReadSocket.instance.respondFor(COMMITS_ACTION, "session", { commits: [commit] });
      GitReadSocket.instance.respondFor(DIFF_ACTION, "session", { cumulative_diff: diff });
    });
    expect(result.current.value.blocked.commits.commits).toEqual([commit]);
    expect(result.current.value.blocked.diff.diff).toEqual(diff);
    expect(sessionReadCount()).toBe(2);
    await advance(60_000);
    expect(sessionReadCount()).toBe(2);
  });
});
