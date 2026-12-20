import { afterEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, renderHook } from "@testing-library/react";
import { useTaskInterruption } from "./use-task-interruption";

const dismissMock = vi.hoisted(() => vi.fn());
const toastMock = vi.hoisted(() => vi.fn());

vi.mock("@/lib/api/domains/task-interruption-api", () => ({
  dismissTaskInterruption: dismissMock,
}));
vi.mock("@/components/toast-provider", () => ({
  useToast: () => ({ toast: toastMock }),
}));
vi.mock("react-i18next", () => ({
  useTranslation: () => ({ t: (key: string) => key }),
}));

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe("useTaskInterruption", () => {
  it("dismisses the observed stamp without hiding the warning optimistically", async () => {
    dismissMock.mockResolvedValue({ dismissed: true });
    const { result } = renderHook(() => useTaskInterruption("task-1"));
    await act(async () => {
      await result.current.dismiss("warning-1");
    });
    expect(dismissMock).toHaveBeenCalledWith("task-1", "warning-1");
    expect(result.current.pendingStamp).toBeNull();
    expect(toastMock).not.toHaveBeenCalled();
  });

  it("keeps the warning visible and reports a localized failure", async () => {
    dismissMock.mockRejectedValue(new Error("network"));
    const { result } = renderHook(() => useTaskInterruption("task-1"));
    await act(async () => {
      await result.current.dismiss("warning-1");
    });
    expect(toastMock).toHaveBeenCalledTimes(1);
    expect(toastMock.mock.calls[0][0]).toMatchObject({
      title: "task:failedToDismissInterruptionWarning",
      variant: "error",
    });
  });

  it("blocks a repeated dismissal while the request is in flight", async () => {
    let resolveRequest!: (value: { dismissed: boolean }) => void;
    dismissMock.mockReturnValue(
      new Promise<{ dismissed: boolean }>((resolve) => {
        resolveRequest = resolve;
      }),
    );
    const { result } = renderHook(() => useTaskInterruption("task-1"));
    let first!: Promise<void>;
    act(() => {
      first = result.current.dismiss("warning-1");
      void result.current.dismiss("warning-1");
    });
    expect(dismissMock).toHaveBeenCalledTimes(1);
    await act(async () => {
      resolveRequest({ dismissed: true });
      await first;
    });
  });

  it("ignores an empty task or stamp", async () => {
    const { result: emptyTask } = renderHook(() => useTaskInterruption(""));
    const { result } = renderHook(() => useTaskInterruption("task-1"));
    await act(async () => {
      await emptyTask.current.dismiss("warning-1");
      await result.current.dismiss("");
    });
    expect(dismissMock).not.toHaveBeenCalled();
  });

  it("keeps pending state visible across remount and allows retry after failure", async () => {
    let rejectRequest!: (error: Error) => void;
    dismissMock
      .mockImplementationOnce(
        () =>
          new Promise<void>((_resolve, reject) => {
            rejectRequest = reject;
          }),
      )
      .mockResolvedValueOnce({ dismissed: true });

    const firstMenu = renderHook(() => useTaskInterruption("task-remount"));
    let firstRequest!: Promise<void>;
    act(() => {
      firstRequest = firstMenu.result.current.dismiss("warning-1");
    });
    expect(firstMenu.result.current.pendingStamp).toBe("warning-1");
    firstMenu.unmount();

    const reopenedMenu = renderHook(() => useTaskInterruption("task-remount"));
    expect(reopenedMenu.result.current.pendingStamp).toBe("warning-1");
    await act(async () => {
      await reopenedMenu.result.current.dismiss("warning-1");
    });
    expect(dismissMock).toHaveBeenCalledTimes(1);

    await act(async () => {
      rejectRequest(new Error("temporary failure"));
      await firstRequest;
    });
    expect(reopenedMenu.result.current.pendingStamp).toBeNull();
    expect(toastMock).toHaveBeenCalledTimes(1);

    await act(async () => {
      await reopenedMenu.result.current.dismiss("warning-1");
    });
    expect(dismissMock).toHaveBeenCalledTimes(2);
    expect(dismissMock).toHaveBeenLastCalledWith("task-remount", "warning-1");
    expect(reopenedMenu.result.current.pendingStamp).toBeNull();
  });
});
