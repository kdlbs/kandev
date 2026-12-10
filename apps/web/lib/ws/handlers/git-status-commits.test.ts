import { describe, it, expect, vi } from "vitest";
import { create, type StoreApi } from "zustand";
import { immer } from "zustand/middleware/immer";
import { createSessionRuntimeSlice } from "@/lib/state/slices/session-runtime/session-runtime-slice";
import type {
  GitStatusEntry,
  SessionCommit,
  SessionRuntimeSlice,
} from "@/lib/state/slices/session-runtime/types";
import type { AppState } from "@/lib/state/store";
import type { GitCommitCreatedEvent, GitStatusUpdateEvent } from "@/lib/types/git-events";
import { registerGitStatusHandlers, shouldReconcileCommits } from "./git-status";

vi.mock("@/hooks/domains/session/use-cumulative-diff", () => ({
  invalidateCumulativeDiffCache: vi.fn(),
}));

const SESSION = "sess-1";
const ENVIRONMENT = "env-1";
const STATUS_TIME_1 = "2026-05-28T00:00:01Z";
const STATUS_TIME_2 = "2026-05-28T00:00:02Z";
const STATUS_TIME_3 = "2026-05-28T00:00:03Z";
const STATUS_TIME_4 = "2026-05-28T00:00:04Z";
const MISSING_HANDLER_MESSAGE = "session.git.event handler is missing";

type StatusOptions = {
  repositoryName?: string;
  statusState?: GitStatusEntry["status_state"];
  filesComplete?: boolean;
};

function makeStore() {
  return create<SessionRuntimeSlice>()(
    immer((set, get) => createSessionRuntimeSlice(set, get)),
  ) as unknown as StoreApi<AppState>;
}

function commit(sha: string): SessionCommit {
  return {
    id: sha,
    session_id: SESSION,
    commit_sha: sha,
    parent_sha: "parent",
    commit_message: sha,
    author_name: "Test",
    author_email: "test@example.test",
    files_changed: 0,
    insertions: 0,
    deletions: 0,
    committed_at: "2026-05-28T00:00:00Z",
    created_at: "2026-05-28T00:00:00Z",
  };
}

function storeWithCommits(commits: SessionCommit[] | undefined) {
  const store = makeStore();
  store.getState().registerSessionEnvironment(SESSION, ENVIRONMENT);
  if (commits) store.getState().setSessionCommits(SESSION, commits, { allowEmpty: true });
  return store;
}

function statusEvent(
  timestamp: string,
  head: string | undefined,
  options: StatusOptions = {},
): GitStatusUpdateEvent {
  const repositoryName = options.repositoryName ?? "";
  return {
    type: "status_update",
    session_id: SESSION,
    task_environment_id: ENVIRONMENT,
    timestamp,
    status: {
      status_state: options.statusState,
      files_complete: options.filesComplete,
      branch: "main",
      remote_branch: null,
      head_commit: head,
      modified: ["a.ts"],
      added: [],
      deleted: [],
      untracked: [],
      renamed: [],
      ahead: 0,
      behind: 0,
      remote_ahead: 0,
      remote_behind: 0,
      repository_name: repositoryName || undefined,
      files: {
        "a.ts": {
          path: "a.ts",
          status: "modified",
          staged: false,
          additions: 1,
          deletions: 0,
        },
      },
    },
  };
}

function commitCreatedEvent(sha: string): GitCommitCreatedEvent {
  return {
    type: "commit_created",
    session_id: SESSION,
    timestamp: STATUS_TIME_2,
    commit: {
      id: sha,
      commit_sha: sha,
      parent_sha: "parent",
      commit_message: sha,
      author_name: "Test",
      author_email: "test@example.test",
      files_changed: 0,
      insertions: 0,
      deletions: 0,
      committed_at: STATUS_TIME_2,
      created_at: STATUS_TIME_2,
    },
  };
}

function emit(store: StoreApi<AppState>, payload: GitStatusUpdateEvent | GitCommitCreatedEvent) {
  const handler = registerGitStatusHandlers(store)["session.git.event"];
  if (!handler) throw new Error(MISSING_HANDLER_MESSAGE);
  handler({
    id: "msg",
    type: "notification",
    action: "session.git.event",
    timestamp: payload.timestamp,
    payload,
  });
}

function refetchTrigger(store: StoreApi<AppState>) {
  return store.getState().sessionCommits.refetchTrigger[ENVIRONMENT];
}

describe("shouldReconcileCommits", () => {
  const cases: Array<
    [string, string | undefined, string | undefined, SessionCommit[] | undefined, boolean]
  > = [
    ["first status", undefined, "b", [], false],
    ["empty previous head", "", "b", [], false],
    ["unchanged head", "a", "a", [], false],
    ["missing next head", "a", undefined, [], false],
    ["undefined cache", "a", "b", undefined, false],
    ["cached head", "a", "b", [commit("b")], false],
    ["unseen head", "a", "b", [commit("a")], true],
    ["empty cached history", "a", "b", [], true],
  ];

  it.each(cases)("%s", (_label, previous, next, commits, expected) => {
    expect(shouldReconcileCommits(previous, next, commits)).toBe(expected);
  });
});

describe("git-status WS handler — commit history HEAD reconciliation", () => {
  it("rereads commits when an accepted status reports an unseen HEAD", () => {
    const store = storeWithCommits([]);

    emit(store, statusEvent(STATUS_TIME_1, "head-a"));
    expect(refetchTrigger(store)).toBeUndefined();

    emit(store, statusEvent(STATUS_TIME_2, "head-b"));
    expect(refetchTrigger(store)).toBe(1);
  });

  it("does not reconcile on the first status or an unchanged HEAD", () => {
    const store = storeWithCommits([]);

    emit(store, statusEvent(STATUS_TIME_1, "head-a"));
    emit(store, statusEvent(STATUS_TIME_2, "head-a"));

    expect(refetchTrigger(store)).toBeUndefined();
  });

  it("does not reconcile when the reported HEAD is already cached", () => {
    const store = storeWithCommits([commit("head-b")]);

    emit(store, statusEvent(STATUS_TIME_1, "head-a"));
    emit(store, statusEvent(STATUS_TIME_2, "head-b"));

    expect(refetchTrigger(store)).toBeUndefined();
  });

  it("does not reconcile when no commit list is cached", () => {
    const store = storeWithCommits(undefined);

    emit(store, statusEvent(STATUS_TIME_1, "head-a"));
    emit(store, statusEvent(STATUS_TIME_2, "head-b"));

    expect(refetchTrigger(store)).toBeUndefined();
  });

  it("does not reconcile a HEAD already added by a live commit event", () => {
    const store = storeWithCommits([]);

    emit(store, statusEvent(STATUS_TIME_1, "head-a"));
    emit(store, commitCreatedEvent("head-b"));
    emit(store, statusEvent(STATUS_TIME_2, "head-b"));

    expect(refetchTrigger(store)).toBeUndefined();
  });

  const deferredStates: Array<[string, StatusOptions]> = [
    ["transient", { statusState: "loading", filesComplete: false }],
    ["incomplete", { statusState: "ready", filesComplete: false }],
  ];

  it.each(deferredStates)("defers reconciliation of a %s status", (_label, options) => {
    const store = storeWithCommits([]);

    emit(store, statusEvent(STATUS_TIME_1, "head-a"));
    emit(store, statusEvent(STATUS_TIME_2, "head-b", options));
    expect(refetchTrigger(store)).toBeUndefined();

    emit(store, statusEvent(STATUS_TIME_3, "head-b"));
    expect(refetchTrigger(store)).toBe(1);
  });

  it("does not reconcile a rejected older status", () => {
    const store = storeWithCommits([]);

    emit(store, statusEvent(STATUS_TIME_2, "head-a"));
    emit(store, statusEvent(STATUS_TIME_1, "head-b"));

    expect(refetchTrigger(store)).toBeUndefined();
    expect(store.getState().gitStatus.byEnvironmentRepo[ENVIRONMENT][""].head_commit).toBe(
      "head-a",
    );
  });

  it("reconciles per-repository HEAD changes on the shared environment trigger", () => {
    const store = storeWithCommits([]);

    emit(store, statusEvent(STATUS_TIME_1, "head-a", { repositoryName: "repo-a" }));
    emit(store, statusEvent(STATUS_TIME_2, "head-a", { repositoryName: "repo-b" }));
    emit(store, statusEvent(STATUS_TIME_3, "head-a", { repositoryName: "repo-a" }));
    expect(refetchTrigger(store)).toBeUndefined();

    emit(store, statusEvent(STATUS_TIME_4, "head-b", { repositoryName: "repo-b" }));
    expect(refetchTrigger(store)).toBe(1);
  });
});
