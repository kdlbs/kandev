/* eslint-disable max-lines-per-function -- Lease lifecycle assertions share one render. */
import { act, renderHook, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { ResourceSessionPage, TaskManagerTab } from "@/lib/types/session-resources";
import { useResourceDemand } from "./use-resource-demand";

const mocks = vi.hoisted(() => ({
  client: null as unknown as {
    listResourceSessions: ReturnType<typeof vi.fn>;
    resources: { acquire: ReturnType<typeof vi.fn> };
    onResourceDemandRejected: ReturnType<typeof vi.fn>;
  },
  rejected: null as null | (() => void),
}));

vi.mock("@/lib/ws/connection", () => ({
  useWebSocketClient: () => mocks.client,
}));

const page = (ids: string[], nextCursor?: string): ResourceSessionPage => ({
  sessions: ids.map((id) => ({
    session_id: id,
    task_id: `task-${id}`,
    task_title: `Task ${id}`,
    executor_label: "SSH",
  })),
  ...(nextCursor ? { next_cursor: nextCursor } : {}),
});

function makeClient() {
  const releases: string[] = [];
  const leases: Array<Record<string, unknown>> = [];
  const client = {
    listResourceSessions: vi.fn(),
    resources: {
      acquire: vi.fn((lease: Record<string, unknown>) => {
        leases.push(lease);
        return () => releases.push(String(lease.sessionId));
      }),
    },
    onResourceDemandRejected: vi.fn((listener: () => void) => {
      mocks.rejected = listener;
      return () => {
        mocks.rejected = null;
      };
    }),
  };
  mocks.client = client;
  return { client, leases, releases };
}

beforeEach(() => {
  mocks.rejected = null;
});

// @covers AC-PLATFORM-RESOURCES-001.5
describe("useResourceDemand", () => {
  it("leases the visible tasks page and the selected inspection tab", async () => {
    const { client, leases, releases } = makeClient();
    client.listResourceSessions.mockResolvedValue(page(["s1", "s2"]));
    const onInvalid = vi.fn();
    const { rerender, unmount } = renderHook<
      ReturnType<typeof useResourceDemand>,
      { tab: TaskManagerTab; selected: string | null }
    >(
      ({ tab, selected }) =>
        useResourceDemand({
          open: true,
          visible: true,
          tab,
          selectedSessionId: selected,
          onSelectionInvalid: onInvalid,
        }),
      {
        initialProps: { tab: "tasks", selected: null },
      },
    );
    await waitFor(() => expect(client.listResourceSessions).toHaveBeenCalledTimes(1));
    await waitFor(() =>
      expect(leases.filter((lease) => lease.active)).toEqual([
        { sessionId: "s1", active: true },
        { sessionId: "s2", active: true },
      ]),
    );

    rerender({ tab: "processes", selected: "s2" });
    await waitFor(() =>
      expect(leases.at(-1)).toEqual({ sessionId: "s2", detail: true, active: true }),
    );
    rerender({ tab: "performance", selected: "s1" });
    await waitFor(() =>
      expect(leases.at(-1)).toEqual({ sessionId: "s1", detail: false, active: true }),
    );
    rerender({ tab: "processes", selected: "missing" });
    expect(onInvalid).not.toHaveBeenCalled();
    unmount();
    expect(releases.length).toBeGreaterThan(0);
  });

  it("requests detail for the expanded task and all listed sessions while searching", async () => {
    const { client, leases } = makeClient();
    client.listResourceSessions.mockResolvedValue(page(["s1", "s2"]));
    const { rerender, unmount } = renderHook(
      ({ expanded, query }: { expanded: string | null; query: string }) =>
        useResourceDemand({
          open: true,
          visible: true,
          tab: "tasks",
          selectedSessionId: null,
          expandedSessionId: expanded,
          query,
          onSelectionInvalid: vi.fn(),
        }),
      { initialProps: { expanded: null as string | null, query: "" } },
    );
    await waitFor(() => expect(leases).toHaveLength(2));
    expect(leases.every((lease) => lease.detail === undefined)).toBe(true);

    rerender({ expanded: "s2", query: "" });
    await waitFor(() =>
      expect(leases.slice(-2)).toEqual([
        { sessionId: "s1", active: true },
        { sessionId: "s2", detail: true, active: true },
      ]),
    );

    rerender({ expanded: null, query: "vit" });
    await waitFor(() =>
      expect(leases.slice(-2)).toEqual([
        { sessionId: "s1", detail: true, active: true },
        { sessionId: "s2", detail: true, active: true },
      ]),
    );
    unmount();
  });

  it("follows next_cursor so sessions after the first page are reachable", async () => {
    const { client, leases } = makeClient();
    const first = Array.from({ length: 50 }, (_, index) => `s${index + 1}`);
    client.listResourceSessions
      .mockResolvedValueOnce(page(first, "s50"))
      .mockResolvedValueOnce(page(["s51"]));
    const { result, unmount } = renderHook(() =>
      useResourceDemand({
        open: true,
        visible: true,
        tab: "tasks",
        selectedSessionId: null,
        onSelectionInvalid: vi.fn(),
      }),
    );
    await waitFor(() => expect(result.current.sessions).toHaveLength(51));
    expect(result.current.sessions.at(-1)?.session_id).toBe("s51");
    expect(client.listResourceSessions).toHaveBeenNthCalledWith(1, undefined);
    expect(client.listResourceSessions).toHaveBeenNthCalledWith(2, "s50");
    expect(leases.some((lease) => lease.sessionId === "s51")).toBe(true);
    unmount();
  });

  it("refreshes once after denial and then exposes Retry when recovery fails", async () => {
    const { client, leases } = makeClient();
    client.listResourceSessions
      .mockResolvedValueOnce(page(["s1"]))
      .mockResolvedValueOnce(page(["s2"]))
      .mockResolvedValueOnce(page(["s3"]));
    const onInvalid = vi.fn();
    const { result, unmount } = renderHook(() =>
      useResourceDemand({
        open: true,
        visible: true,
        tab: "tasks",
        selectedSessionId: "s1",
        onSelectionInvalid: onInvalid,
      }),
    );
    await waitFor(() => expect(result.current.sessions).toHaveLength(1));
    expect(mocks.rejected).toBeTypeOf("function");

    act(() => mocks.rejected?.());
    expect(onInvalid).toHaveBeenCalledTimes(1);
    await waitFor(() => expect(result.current.sessions[0]?.session_id).toBe("s2"));
    expect(leases.filter((lease) => lease.sessionId === "s2")).toHaveLength(1);

    act(() => mocks.rejected?.());
    await waitFor(() => expect(result.current.error).toBe(true));
    expect(result.current.sessions).toEqual([]);
    expect(client.listResourceSessions).toHaveBeenCalledTimes(2);

    act(() => result.current.retry());
    await waitFor(() => expect(result.current.sessions[0]?.session_id).toBe("s3"));
    expect(client.listResourceSessions).toHaveBeenCalledTimes(3);
    expect(result.current.error).toBe(false);
    unmount();
  });

  it("cancels a pending recovery when the manager closes", async () => {
    const { client } = makeClient();
    let resolveRecovery: ((value: ResourceSessionPage) => void) | undefined;
    client.listResourceSessions.mockResolvedValueOnce(page(["s1"])).mockImplementationOnce(
      () =>
        new Promise<ResourceSessionPage>((resolve) => {
          resolveRecovery = resolve;
        }),
    );
    const { result, rerender } = renderHook(
      ({ open }: { open: boolean }) =>
        useResourceDemand({
          open,
          visible: true,
          tab: "tasks",
          selectedSessionId: null,
          onSelectionInvalid: vi.fn(),
        }),
      { initialProps: { open: true } },
    );
    await waitFor(() => expect(result.current.sessions).toHaveLength(1));
    act(() => mocks.rejected?.());
    rerender({ open: false });
    await act(async () => {
      resolveRecovery?.(page(["s2"]));
    });
    expect(result.current.sessions).toEqual([]);
    expect(result.current.loading).toBe(false);
  });
});
