import { act, renderHook, waitFor } from "@testing-library/react";
import { createElement, type ReactNode } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { StoreApi } from "zustand";
import { StateProvider, useAppStoreApi } from "@/components/state-provider";
import type { AppState } from "@/lib/state/store";
import type { TaskPR } from "@/lib/types/github";
import { useActiveTaskPRsWithFiles } from "./use-active-task-pr-files";
import { usePRDiff } from "./use-pr-diff";

const GITHUB_HOST = "github.com";
const RECOVERED_FILE = "recovered.ts";
const { requestMock, getWebSocketClientMock } = vi.hoisted(() => ({
  requestMock: vi.fn(),
  getWebSocketClientMock: vi.fn(),
}));

vi.mock("@/lib/ws/connection", () => ({
  getWebSocketClient: getWebSocketClientMock,
  useWebSocketClient: () => getWebSocketClientMock(),
}));

type Deferred<T> = {
  promise: Promise<T>;
  resolve: (value: T) => void;
  reject: (reason: Error) => void;
};

function deferred<T>(): Deferred<T> {
  let resolve!: (value: T) => void;
  let reject!: (reason: Error) => void;
  const promise = new Promise<T>((resolvePromise, rejectPromise) => {
    resolve = resolvePromise;
    reject = rejectPromise;
  });
  return { promise, resolve, reject };
}

function files(filename: string) {
  return [{ filename, status: "modified", patch: "@@", additions: 1, deletions: 1 }];
}

function taskPR(host: string | undefined, syncedAt = "sync-1"): TaskPR {
  return {
    id: "pr-1",
    workspace_id: "ws-1",
    task_id: "task-1",
    github_host: host,
    owner: "acme",
    repo: "app",
    pr_number: 1,
    last_synced_at: syncedAt,
  } as TaskPR;
}

let store: StoreApi<AppState>;
function StoreBridge() {
  store = useAppStoreApi();
  return null;
}

function wrapper({ children }: { children: ReactNode }) {
  const initialState = {
    workspaces: { activeId: "ws-1" },
    tasks: { activeTaskId: "task-1" },
    auth: { mode: "enabled", authenticated: true, user: { id: "user-a" } },
    connection: { status: "connected" },
  } as unknown as Partial<AppState>;
  return createElement(StateProvider, {
    initialState,
    children: createElement("div", null, createElement(StoreBridge), children),
  });
}

beforeEach(() => {
  requestMock.mockReset();
  getWebSocketClientMock.mockReset();
  getWebSocketClientMock.mockReturnValue({
    request: requestMock,
    getConnectionGeneration: () => 1,
  });
});

describe("PR file authority in the active-task hook", () => {
  it("refetches on a host-only switch and does not publish the old host's patches", async () => {
    const oldReply = deferred<{ files: ReturnType<typeof files> }>();
    const newReply = deferred<{ files: ReturnType<typeof files> }>();
    requestMock.mockReturnValueOnce(oldReply.promise).mockReturnValueOnce(newReply.promise);

    const { result, rerender } = renderHook(
      ({ prs }: { prs: TaskPR[] }) => useActiveTaskPRsWithFiles(prs),
      { initialProps: { prs: [taskPR(GITHUB_HOST)] }, wrapper },
    );
    await waitFor(() => expect(requestMock).toHaveBeenCalledTimes(1));
    expect(requestMock).toHaveBeenLastCalledWith("github.pr_files.get", {
      workspace_id: "ws-1",
      expected_host: GITHUB_HOST,
      owner: "acme",
      repo: "app",
      number: 1,
    });

    rerender({ prs: [taskPR("github.enterprise")] });
    await waitFor(() => expect(requestMock).toHaveBeenCalledTimes(2));
    expect(requestMock).toHaveBeenLastCalledWith("github.pr_files.get", {
      workspace_id: "ws-1",
      expected_host: "github.enterprise",
      owner: "acme",
      repo: "app",
      number: 1,
    });
    // The old host's reply is still pending; the new host must show nothing.
    expect(result.current.filesByPRKey).toEqual({});

    await act(async () => {
      oldReply.resolve({ files: files("old-host.ts") });
      await oldReply.promise;
    });
    expect(result.current.filesByPRKey).toEqual({});

    await act(async () => {
      newReply.resolve({ files: files("new-host.ts") });
      await newReply.promise;
    });
    expect(Object.values(result.current.filesByPRKey)[0]?.[0]?.filename).toBe("new-host.ts");
  });

  it("recovers on reconnect with the same revision", async () => {
    requestMock.mockResolvedValue({ files: files("first.ts") });
    const { result } = renderHook(() => useActiveTaskPRsWithFiles([taskPR(GITHUB_HOST)]), {
      wrapper,
    });
    await waitFor(() => expect(requestMock).toHaveBeenCalledTimes(1));

    act(() => store.getState().setConnectionStatus("connecting"));
    expect(requestMock.mock.calls.length).toBe(1);
    expect(Object.values(result.current.filesByPRKey)[0]?.[0]?.filename).toBe("first.ts");

    act(() => store.getState().setConnectionStatus("connected"));
    await waitFor(() => expect(requestMock.mock.calls.length).toBe(2));
    await waitFor(() =>
      expect(Object.values(result.current.filesByPRKey)[0]?.[0]?.filename).toBe("first.ts"),
    );
  });
});

describe("PR file authority in usePRDiff", () => {
  it("clears the previous account's patches when the new account is denied", async () => {
    const oldReply = deferred<{ files: ReturnType<typeof files> }>();
    const denied = deferred<{ files: ReturnType<typeof files> }>();
    requestMock.mockReturnValueOnce(oldReply.promise).mockReturnValueOnce(denied.promise);

    const { result } = renderHook(() => usePRDiff("acme", "app", 1, "sync-1", GITHUB_HOST), {
      wrapper,
    });
    await waitFor(() => expect(requestMock).toHaveBeenCalledTimes(1));
    await act(async () => {
      oldReply.resolve({ files: files("account-a.ts") });
      await oldReply.promise;
    });
    await waitFor(() => expect(result.current.files[0]?.filename).toBe("account-a.ts"));

    act(() => {
      store.getState().setAuthState({
        mode: "enabled",
        authenticated: true,
        user: { id: "user-b" } as AppState["auth"]["user"],
      });
    });
    await waitFor(() => expect(requestMock).toHaveBeenCalledTimes(2));
    expect(result.current.files).toEqual([]);

    await act(async () => {
      denied.reject(new Error("forbidden"));
      await denied.promise.catch(() => undefined);
    });
    await waitFor(() => expect(result.current.error).toContain("forbidden"));
    expect(result.current.files).toEqual([]);
  });

  it("recovers on reconnect with the same revision", async () => {
    requestMock.mockResolvedValue({ files: files(RECOVERED_FILE) });
    const { result } = renderHook(() => usePRDiff("acme", "app", 1, "sync-1", GITHUB_HOST), {
      wrapper,
    });
    await waitFor(() => expect(result.current.files[0]?.filename).toBe(RECOVERED_FILE));

    act(() => store.getState().setConnectionStatus("connecting"));
    expect(requestMock.mock.calls.length).toBe(1);
    expect(result.current.files[0]?.filename).toBe(RECOVERED_FILE);

    act(() => store.getState().setConnectionStatus("connected"));
    await waitFor(() => expect(requestMock.mock.calls.length).toBe(2));
    await waitFor(() => expect(result.current.files[0]?.filename).toBe(RECOVERED_FILE));
  });
});

describe("manual PR refresh generations", () => {
  it("keeps first retries from two mounted consumers independent", async () => {
    requestMock.mockResolvedValueOnce({ files: files("initial.ts") });
    const firstRetry = deferred<{ files: ReturnType<typeof files> }>();
    const secondRetry = deferred<{ files: ReturnType<typeof files> }>();
    requestMock.mockReturnValueOnce(firstRetry.promise).mockReturnValueOnce(secondRetry.promise);

    const { result } = renderHook(
      () => ({
        first: usePRDiff("acme", "app", 1, "sync-1", "github.com"),
        second: usePRDiff("acme", "app", 1, "sync-1", "github.com"),
      }),
      { wrapper },
    );
    await waitFor(() => expect(result.current.first.files[0]?.filename).toBe("initial.ts"));
    expect(requestMock).toHaveBeenCalledTimes(1);

    act(() => {
      result.current.first.refresh();
      result.current.second.refresh();
    });
    expect(requestMock).toHaveBeenCalledTimes(3);

    await act(async () => {
      firstRetry.resolve({ files: files("first-retry.ts") });
      secondRetry.resolve({ files: files("second-retry.ts") });
      await Promise.all([firstRetry.promise, secondRetry.promise]);
    });
  });
});
