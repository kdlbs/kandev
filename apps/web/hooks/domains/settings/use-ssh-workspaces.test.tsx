import { act, cleanup, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { removeSSHWorkspace, scanSSHWorkspaces } from "@/lib/api/domains/ssh-api";
import { ApiError } from "@/lib/api/client";
import type { SSHWorkspace, SSHWorkspaceScan } from "@/lib/types/http-ssh";
import { useSSHWorkspaces } from "./use-ssh-workspaces";

vi.mock("@/lib/api/domains/ssh-api", () => ({
  scanSSHWorkspaces: vi.fn(),
  removeSSHWorkspace: vi.fn(),
}));
afterEach(cleanup);
beforeEach(() => vi.resetAllMocks());
const report: SSHWorkspaceScan = {
  connection_stamp: "workspace-route",
  scanned_at: "2026-12-27T12:00:00Z",
  roots: [],
  workspaces: [],
};
function deferred() {
  let resolve!: (value: SSHWorkspaceScan) => void;
  const promise = new Promise<SSHWorkspaceScan>((done) => {
    resolve = done;
  });
  return { resolve, promise };
}

const workspace: SSHWorkspace = {
  root: "/work",
  name: "old",
  state: "unknown",
  size_bytes: null,
  modified_at: "2026-12-27T12:00:00Z",
};

// @covers AC-EXECUTORS-SSH-WORKSPACES-002.10
it("keeps a changed connection outdated until an explicit scan and admits one removal", async () => {
  vi.mocked(scanSSHWorkspaces).mockResolvedValue({ ...report, workspaces: [workspace] });
  let reject!: (error: Error) => void;
  vi.mocked(removeSSHWorkspace).mockReturnValue(
    new Promise((_, fail) => {
      reject = fail;
    }),
  );
  const { result } = renderHook(() => useSSHWorkspaces("executor"));
  await act(async () => {
    await result.current.scan();
  });
  let pending!: Promise<void>;
  act(() => {
    pending = result.current.remove(workspace, true);
    void result.current.remove(workspace, true);
    void result.current.scan();
  });
  expect(removeSSHWorkspace).toHaveBeenCalledTimes(1);
  expect(removeSSHWorkspace).toHaveBeenCalledWith(
    "executor",
    { expected_stamp: "workspace-route", root: "/work", name: "old", acknowledge_unknown: true },
    expect.anything(),
  );
  expect(scanSSHWorkspaces).toHaveBeenCalledTimes(1);
  await act(async () => {
    reject(new ApiError("changed", 409, { code: "connection_changed" }));
    await pending;
  });
  expect(result.current.connectionChanged).toBe(true);
  expect(result.current.failed).toBe(true);
  expect(result.current.removing).toBeNull();
  expect(scanSSHWorkspaces).toHaveBeenCalledTimes(1);
  await act(async () => {
    await result.current.remove(workspace, true);
  });
  expect(removeSSHWorkspace).toHaveBeenCalledTimes(1);
  await act(async () => {
    await result.current.scan();
  });
  expect(result.current.connectionChanged).toBe(false);
});

it("rescans after a refusal and keeps its row result when the scan fails", async () => {
  const recovery: SSHWorkspace = { ...workspace, removal_id: "operation", state: "deleted" };
  vi.mocked(scanSSHWorkspaces)
    .mockResolvedValueOnce({ ...report, workspaces: [recovery] })
    .mockRejectedValueOnce(new Error("offline"));
  vi.mocked(removeSSHWorkspace).mockResolvedValue({ removed: false, reason: "unpushed_commits" });
  const { result } = renderHook(() => useSSHWorkspaces("executor"));
  await act(async () => {
    await result.current.scan();
  });
  await act(async () => {
    await result.current.remove(recovery, false);
  });
  expect(scanSSHWorkspaces).toHaveBeenCalledTimes(2);
  expect(removeSSHWorkspace).toHaveBeenCalledWith(
    "executor",
    { expected_stamp: "workspace-route", removal_id: "operation", acknowledge_unknown: false },
    expect.anything(),
  );
  expect(Object.values(result.current.results)).toEqual(["unpushed_commits"]);
  expect(result.current.data?.workspaces).toEqual([recovery]);
  expect(result.current.failed).toBe(true);
  expect(result.current.removing).toBeNull();
});

// @covers AC-EXECUTORS-SSH-WORKSPACES-001.1, AC-EXECUTORS-SSH-WORKSPACES-001.6
it("scans only on request, admits one scan and retains previous rows after a failed retry", async () => {
  const pending = deferred();
  vi.mocked(scanSSHWorkspaces).mockReturnValueOnce(pending.promise);
  const { result } = renderHook(() => useSSHWorkspaces("executor"));
  expect(scanSSHWorkspaces).not.toHaveBeenCalled();
  let first!: Promise<void>;
  act(() => {
    first = result.current.scan();
    void result.current.scan();
  });
  expect(scanSSHWorkspaces).toHaveBeenCalledTimes(1);
  expect(result.current.loading).toBe(true);
  await act(async () => {
    pending.resolve(report);
    await first;
  });
  expect(result.current.data).toEqual(report);
  expect(result.current.loading).toBe(false);
  vi.mocked(scanSSHWorkspaces).mockRejectedValueOnce(new Error("unavailable"));
  await act(async () => {
    await result.current.scan();
  });
  expect(result.current.data).toEqual(report);
  expect(result.current.failed).toBe(true);
  expect(result.current.loading).toBe(false);
  vi.mocked(scanSSHWorkspaces).mockResolvedValue(report);
  await act(async () => {
    await result.current.scan();
  });
  expect(result.current.failed).toBe(false);
});

it("isolates executor changes from late responses and does not scan the new executor automatically", async () => {
  const old = deferred();
  vi.mocked(scanSSHWorkspaces).mockReturnValueOnce(old.promise).mockResolvedValue(report);
  const { result, rerender, unmount } = renderHook(({ id }) => useSSHWorkspaces(id), {
    initialProps: { id: "old" },
  });
  let pending!: Promise<void>;
  act(() => {
    pending = result.current.scan();
  });
  rerender({ id: "new" });
  expect(result.current.loading).toBe(false);
  expect(result.current.data).toBeNull();
  expect(scanSSHWorkspaces).toHaveBeenCalledTimes(1);
  await act(async () => {
    await result.current.scan();
  });
  await act(async () => {
    old.resolve({ ...report, scanned_at: "old" });
    await pending;
  });
  expect(result.current.data).toEqual(report);
  unmount();
});

it("discards a late removal result after changing executors", async () => {
  vi.mocked(scanSSHWorkspaces).mockResolvedValue({ ...report, workspaces: [workspace] });
  let finish!: (value: { removed: boolean }) => void;
  vi.mocked(removeSSHWorkspace).mockReturnValue(
    new Promise((resolve) => {
      finish = resolve;
    }),
  );
  const { result, rerender } = renderHook(({ id }) => useSSHWorkspaces(id), {
    initialProps: { id: "old" },
  });
  await act(async () => {
    await result.current.scan();
  });
  let pending!: Promise<void>;
  act(() => {
    pending = result.current.remove(workspace, true);
  });
  rerender({ id: "new" });
  await act(async () => {
    finish({ removed: true });
    await pending;
  });
  expect(result.current.data).toBeNull();
  expect(result.current.results).toEqual({});
  expect(result.current.removing).toBeNull();
  expect(scanSSHWorkspaces).toHaveBeenCalledTimes(1);
});
