import { act, renderHook, waitFor } from "@testing-library/react";
import { beforeEach, expect, it, vi } from "vitest";
import type { BuiltinMCPSessionView } from "@/lib/types/builtin-mcp";
const fixture = vi.hoisted(() => ({
  read: vi.fn(),
  base: "http://first.test",
  state: {
    auth: { mode: "local", authenticated: true, user: { id: "human" } },
    sessionMcpStatus: { bySessionId: {} },
  },
}));
vi.mock("@/components/state-provider", () => ({
  useAppStore: (select: (state: typeof fixture.state) => unknown) => select(fixture.state),
}));
vi.mock("@/lib/api/domains/builtin-mcp-api", () => ({ getBuiltinMCPSession: fixture.read }));
vi.mock("@/lib/config", () => ({ getBackendConfig: () => ({ apiBaseUrl: fixture.base }) }));
import { useBuiltinMCPSession } from "./use-builtin-mcp-session";
const view = (session = "session"): BuiltinMCPSessionView => ({
  workspace_id: "ws",
  task_id: "task",
  session_id: session,
  binding_state: "unknown",
  walkthrough_availability: "unknown",
});
beforeEach(() => {
  vi.resetAllMocks();
  fixture.base = "http://first.test";
  fixture.read.mockResolvedValue(view());
});
it("does not load a closed explorer and refreshes when reopened", async () => {
  const { result, rerender } = renderHook(
    ({ open }) => useBuiltinMCPSession("task", "session", "ws", open),
    { initialProps: { open: false } },
  );
  expect(fixture.read).not.toHaveBeenCalled();
  rerender({ open: true });
  await waitFor(() => expect(result.current.view).toEqual(view()));
  rerender({ open: false });
  expect(result.current.view).toBeUndefined();
  rerender({ open: true });
  await waitFor(() => expect(fixture.read).toHaveBeenCalledTimes(2));
});
it("does not accept a late response after the backend changes", async () => {
  let resolve!: (value: BuiltinMCPSessionView) => void;
  fixture.read.mockReturnValueOnce(
    new Promise((done) => {
      resolve = done;
    }),
  );
  const { result, rerender } = renderHook(() =>
    useBuiltinMCPSession("task", "session", "ws", true),
  );
  fixture.base = "http://second.test";
  fixture.read.mockResolvedValue({ ...view(), execution_id: "new" });
  rerender();
  await act(async () => resolve({ ...view(), execution_id: "old" }));
  await waitFor(() => expect(result.current.view?.execution_id).toBe("new"));
});
it("does not display another task's response", async () => {
  fixture.read.mockResolvedValue({ ...view(), task_id: "foreign" });
  const { result } = renderHook(() => useBuiltinMCPSession("task", "session", "ws", true));
  await act(async () => {});
  expect(result.current.view).toBeUndefined();
});

it("refreshes open evidence when activity polling returns a new snapshot", async () => {
  const { result, rerender } = renderHook(
    ({ activity }) => useBuiltinMCPSession("task", "session", "ws", true, activity),
    { initialProps: { activity: {} } },
  );
  await waitFor(() => expect(result.current.view).toEqual(view()));
  fixture.read.mockResolvedValue({ ...view(), execution_id: "replacement" });
  rerender({ activity: {} });
  await waitFor(() => expect(result.current.view?.execution_id).toBe("replacement"));
});

it("does not reload the session binding for tool traffic on the same attachment", async () => {
  const current = {
    execution_id: "execution",
    attachment_attempt_id: "attempt",
    updated_at: "first",
  };
  const histories = fixture.state.sessionMcpStatus.bySessionId;
  Object.assign(histories, { session: { current } });
  try {
    const { rerender } = renderHook(() => useBuiltinMCPSession("task", "session", "ws", true));
    await waitFor(() => expect(fixture.read).toHaveBeenCalledTimes(1));
    Object.assign(histories, { session: { current: { ...current, updated_at: "second" } } });
    rerender();
    expect(fixture.read).toHaveBeenCalledTimes(1);
    Object.assign(histories, {
      session: { current: { ...current, attachment_attempt_id: "next" } },
    });
    rerender();
    await waitFor(() => expect(fixture.read).toHaveBeenCalledTimes(2));
  } finally {
    Reflect.deleteProperty(histories, "session");
  }
});

it("polls an open pending application and stops after application or close", async () => {
  vi.useFakeTimers();
  try {
    const pending = {
      ...view(),
      provider_available: false,
      application: {
        session_id: "session",
        task_id: "task",
        workspace_id: "ws",
        stage: "pending" as const,
        target_revision: 1,
        request_id: "saved",
        row_version: 1,
      },
    };
    fixture.read.mockResolvedValue(pending);
    const { result, rerender } = renderHook(
      ({ open }) => useBuiltinMCPSession("task", "session", "ws", open),
      { initialProps: { open: true } },
    );
    await act(async () => {});
    expect(result.current.view?.application?.stage).toBe("pending");
    fixture.read.mockResolvedValue({
      ...pending,
      application: { ...pending.application, stage: "applied" },
    });
    await act(async () => {
      await vi.advanceTimersByTimeAsync(2000);
    });
    expect(result.current.view?.application?.stage).toBe("applied");
    const calls = fixture.read.mock.calls.length;
    await act(async () => {
      await vi.advanceTimersByTimeAsync(6000);
    });
    expect(fixture.read).toHaveBeenCalledTimes(calls);
    rerender({ open: false });
    await act(async () => {
      await vi.advanceTimersByTimeAsync(6000);
    });
    expect(fixture.read).toHaveBeenCalledTimes(calls);
  } finally {
    vi.useRealTimers();
  }
});

it("continues polling pending application after a transient read failure", async () => {
  vi.useFakeTimers();
  try {
    const pending = {
      ...view(),
      provider_available: false,
      application: {
        session_id: "session",
        task_id: "task",
        workspace_id: "ws",
        stage: "pending" as const,
        target_revision: 1,
        request_id: "saved",
        row_version: 1,
      },
    };
    fixture.read
      .mockResolvedValueOnce(pending)
      .mockRejectedValueOnce(new Error("temporary connection failure"))
      .mockResolvedValue({ ...pending, application: { ...pending.application, stage: "applied" } });
    const { result } = renderHook(() => useBuiltinMCPSession("task", "session", "ws", true));
    await act(async () => {});
    await act(async () => {
      await vi.advanceTimersByTimeAsync(2000);
    });
    expect(result.current.error).toBeDefined();
    expect(result.current.view?.provider_available).toBe(false);
    expect(result.current.view?.application?.stage).toBe("pending");
    await act(async () => {
      await vi.advanceTimersByTimeAsync(2000);
    });
    expect(result.current.view?.application?.stage).toBe("applied");
    expect(fixture.read).toHaveBeenCalledTimes(3);
  } finally {
    vi.useRealTimers();
  }
});

it("keeps historical built-in tools unavailable after the initial read fails", async () => {
  fixture.read.mockRejectedValue(new Error("unavailable"));
  const { result } = renderHook(() => useBuiltinMCPSession("task", "session", "ws", true));
  await waitFor(() => expect(result.current.error).toBeDefined());
  expect(result.current.view?.provider_available).toBe(false);
});

it("follows a saved change after close without polling deferred providers or old owners", async () => {
  vi.useFakeTimers();
  try {
    const application = {
      session_id: "session",
      task_id: "task",
      workspace_id: "ws",
      stage: "pending" as const,
      target_revision: 3,
      request_id: "saved",
      row_version: 1,
    };
    fixture.read.mockResolvedValue({ ...view(), application });
    const initialProps: { mode: boolean | "background"; session: string } = {
      mode: true,
      session: "session",
    };
    const { result, rerender } = renderHook(
      ({ mode, session }: typeof initialProps) => useBuiltinMCPSession("task", session, "ws", mode),
      { initialProps },
    );
    await act(async () => {});
    rerender({ mode: "background", session: "session" });
    await act(async () => {});
    fixture.read.mockResolvedValue({
      ...view(),
      application: { ...application, reason: "unsupported_resume" },
    });
    await act(async () => vi.advanceTimersByTimeAsync(2000));
    expect(result.current.view?.application?.reason).toBe("unsupported_resume");
    const calls = fixture.read.mock.calls.length;
    await act(async () => vi.advanceTimersByTimeAsync(6000));
    expect(fixture.read).toHaveBeenCalledTimes(calls);
    rerender({ mode: false, session: "other" });
    expect(result.current.view).toBeUndefined();
  } finally {
    vi.useRealTimers();
  }
});

it("retires the previous receipt immediately on save and ignores a late read", async () => {
  let finish!: (data: BuiltinMCPSessionView) => void;
  const { result, rerender } = renderHook(
    ({ receipt }: { receipt: object }) =>
      useBuiltinMCPSession("task", "session", "ws", true, receipt),
    { initialProps: { receipt: {} } },
  );
  await waitFor(() => expect(result.current.view).toEqual(view()));
  fixture.read.mockReturnValueOnce(
    new Promise((resolve) => {
      finish = resolve;
    }),
  );
  rerender({ receipt: {} });
  expect(result.current.awaitingReceipt).toBe(true);
  expect(result.current.view?.provider_available).toBe(false);
  fixture.read.mockResolvedValue({ ...view(), execution_id: "current" });
  rerender({ receipt: {} });
  await waitFor(() => expect(result.current.view?.execution_id).toBe("current"));
  await act(async () => finish({ ...view(), execution_id: "old" }));
  expect(result.current.view?.execution_id).toBe("current");
  expect(result.current.awaitingReceipt).toBe(false);
});
