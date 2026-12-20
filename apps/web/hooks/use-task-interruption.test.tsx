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
    const { result } = renderHook(() => useTaskInterruption());
    await act(async () => {
      await result.current.dismiss("task-1", "warning-1");
    });
    expect(dismissMock).toHaveBeenCalledWith("task-1", "warning-1");
    expect(result.current.pendingStamp).toBeNull();
    expect(toastMock).not.toHaveBeenCalled();
  });

  it("keeps the warning visible and reports a localized failure", async () => {
    dismissMock.mockRejectedValue(new Error("network"));
    const { result } = renderHook(() => useTaskInterruption());
    await act(async () => {
      await result.current.dismiss("task-1", "warning-1");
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
    const { result } = renderHook(() => useTaskInterruption());
    let first!: Promise<void>;
    act(() => {
      first = result.current.dismiss("task-1", "warning-1");
      void result.current.dismiss("task-1", "warning-1");
    });
    expect(dismissMock).toHaveBeenCalledTimes(1);
    await act(async () => {
      resolveRequest({ dismissed: true });
      await first;
    });
  });

  it("ignores an empty task or stamp", async () => {
    const { result } = renderHook(() => useTaskInterruption());
    await act(async () => {
      await result.current.dismiss("", "warning-1");
      await result.current.dismiss("task-1", "");
    });
    expect(dismissMock).not.toHaveBeenCalled();
  });
});
