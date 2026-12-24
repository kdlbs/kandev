import { afterEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, renderHook } from "@testing-library/react";
import type { PropsWithChildren } from "react";
import type { StoreApi } from "zustand";
import { StateProvider, useAppStoreApi } from "@/components/state-provider";
import type { AppState } from "@/lib/state/store";
import { ApiError } from "@/lib/api/client";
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

let currentStore: StoreApi<AppState> | null = null;

function StoreCapture() {
  currentStore = useAppStoreApi();
  return null;
}

function wrapper({ children }: PropsWithChildren) {
  return (
    <StateProvider>
      <StoreCapture />
      {children}
    </StateProvider>
  );
}

function renderTaskHook(taskId: string) {
  return renderHook(() => useTaskInterruption(taskId), { wrapper });
}

function getCurrentStore(): StoreApi<AppState> {
  if (!currentStore) throw new Error("app store was not captured");
  return currentStore;
}

function seedInterruptedTask(taskId: string, stamp: string) {
  const store = getCurrentStore();
  const task = {
    id: taskId,
    workflowId: "workflow-1",
    workflowStepId: "step-1",
    title: "Interrupted task",
    position: 0,
    interrupted: true,
    interruptionStamp: stamp,
    interruptedGeneration: 1,
  };
  store.setState((state) => ({
    ...state,
    kanban: { ...state.kanban, workflowId: "workflow-1", tasks: [task] },
    kanbanMulti: {
      ...state.kanbanMulti,
      snapshots: {
        ...state.kanbanMulti.snapshots,
        "workflow-1": {
          workflowId: "workflow-1",
          workflowName: "Workflow",
          steps: [],
          tasks: [task],
        },
      },
    },
    taskOverview: {
      ...state.taskOverview,
      byId: { ...state.taskOverview.byId, [taskId]: task },
    },
  }));
}

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  currentStore = null;
});

describe("useTaskInterruption", () => {
  it("dismisses the observed stamp without hiding the warning optimistically", async () => {
    dismissMock.mockResolvedValue({ dismissed: true });
    const { result } = renderTaskHook("task-1");
    await act(async () => {
      await result.current.dismiss("warning-1");
    });
    expect(dismissMock).toHaveBeenCalledWith("task-1", "warning-1");
    expect(result.current.pendingStamp).toBeNull();
    expect(toastMock).not.toHaveBeenCalled();
  });

  it("keeps the warning visible and reports a localized failure", async () => {
    dismissMock.mockRejectedValue(new Error("network"));
    const { result } = renderTaskHook("task-1");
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
    const { result } = renderTaskHook("task-1");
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
    const { result: emptyTask } = renderTaskHook("");
    const { result } = renderTaskHook("task-1");
    await act(async () => {
      await emptyTask.current.dismiss("warning-1");
      await result.current.dismiss("");
    });
    expect(dismissMock).not.toHaveBeenCalled();
  });
});

describe("useTaskInterruption pending lifecycle", () => {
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

    const firstMenu = renderTaskHook("task-remount");
    let firstRequest!: Promise<void>;
    act(() => {
      firstRequest = firstMenu.result.current.dismiss("warning-1");
    });
    expect(firstMenu.result.current.pendingStamp).toBe("warning-1");
    firstMenu.unmount();

    const reopenedMenu = renderTaskHook("task-remount");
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

describe("useTaskInterruption cache reconciliation", () => {
  it("applies the confirmed dismissal to every local task projection", async () => {
    dismissMock.mockResolvedValue({ dismissed: true });
    const { result } = renderTaskHook("task-1");
    seedInterruptedTask("task-1", "warning-1");

    await act(async () => {
      await result.current.dismiss("warning-1");
    });

    const state = getCurrentStore().getState();
    expect(state.kanban.tasks[0]).toMatchObject({ interrupted: false, interruptionStamp: "" });
    expect(state.kanbanMulti.snapshots["workflow-1"].tasks[0]).toMatchObject({
      interrupted: false,
      interruptionStamp: "",
    });
    expect(state.taskOverview.byId["task-1"]).toMatchObject({
      interrupted: false,
      interruptionStamp: "",
    });
  });

  it("repairs stale local projections when the server confirms the warning is absent", async () => {
    dismissMock.mockRejectedValue(
      new ApiError("task interruption not found", 404, { error: "task interruption not found" }),
    );
    const { result } = renderTaskHook("task-1");
    seedInterruptedTask("task-1", "warning-1");

    await act(async () => {
      await result.current.dismiss("warning-1");
    });

    const state = getCurrentStore().getState();
    expect(state.kanban.tasks[0]).toMatchObject({
      interrupted: false,
      interruptionStamp: "",
    });
    expect(state.kanbanMulti.snapshots["workflow-1"].tasks[0]).toMatchObject({
      interrupted: false,
      interruptionStamp: "",
    });
    expect(toastMock).not.toHaveBeenCalled();
  });

  it("keeps a replacement warning when an older dismissal request settles", async () => {
    let resolveRequest!: (value: { dismissed: boolean }) => void;
    dismissMock.mockReturnValue(
      new Promise<{ dismissed: boolean }>((resolve) => {
        resolveRequest = resolve;
      }),
    );
    const { result } = renderTaskHook("task-1");
    seedInterruptedTask("task-1", "warning-1");

    let request!: Promise<void>;
    act(() => {
      request = result.current.dismiss("warning-1");
    });
    seedInterruptedTask("task-1", "warning-2");
    await act(async () => {
      resolveRequest({ dismissed: true });
      await request;
    });

    const state = getCurrentStore().getState();
    expect(state.kanban.tasks[0]).toMatchObject({
      interrupted: true,
      interruptionStamp: "warning-2",
    });
  });
});
