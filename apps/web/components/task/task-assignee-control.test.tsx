import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { afterEach, describe, expect, it, vi } from "vitest";
import { StateProvider, useAppStoreApi } from "@/components/state-provider";
import { TaskAssigneeControl } from "./task-assignee-control";
import type { ListDirectoryUsersResponse } from "@/lib/types/team-access";

const CONTROL = "task-assignee-control";
const ARIA_LABEL = "aria-label";
const UNASSIGNED_LABEL = "Unassigned";
const ASSIGN_TO_ME_LABEL = "Assign to me";
const GRACE_NAME = "Grace Hopper";
const BRUNO_NAME = "Bruno Costa";
const ADA_NAME = "Ada Lovelace";
const GRACE_ID = "user-2";
const BRUNO_ID = "user-3";
const ADA_ID = "user-1";
const VIEWER = {
  id: GRACE_ID,
  email: "grace@example.com",
  display_name: GRACE_NAME,
  role: "member",
  status: "active",
};

vi.mock("@/lib/api/domains/kanban-api", async () => {
  const actual = await vi.importActual<typeof import("@/lib/api/domains/kanban-api")>(
    "@/lib/api/domains/kanban-api",
  );
  return { ...actual, updateTask: vi.fn().mockResolvedValue({}) };
});

vi.mock("@/lib/api/domains/team-access-api", () => ({
  listTaskAssignees: vi.fn(),
  listWorkspaceMembers: vi.fn().mockResolvedValue({ members: [], total: 0 }),
  listDirectoryUsers: vi.fn().mockResolvedValue({ users: [], total: 0 }),
}));

vi.mock("@/lib/toast/sonner", () => ({
  toast: { error: vi.fn(), success: vi.fn() },
}));

import { updateTask } from "@/lib/api/domains/kanban-api";
import { listTaskAssignees } from "@/lib/api/domains/team-access-api";
import { toast } from "@/lib/toast/sonner";

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason?: unknown) => void;
  const promise = new Promise<T>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

function users(...accounts: Array<[string, string]>): ListDirectoryUsersResponse {
  return {
    users: accounts.map(([id, display_name]) => ({ id, display_name })),
    total: accounts.length,
  };
}

const TEAM = users([GRACE_ID, GRACE_NAME], [BRUNO_ID, BRUNO_NAME]);
const SOLO = users([GRACE_ID, GRACE_NAME]);
const WITH_ADA = users([ADA_ID, ADA_NAME], [GRACE_ID, GRACE_NAME], [BRUNO_ID, BRUNO_NAME]);

function stateWith(assigneeUserId?: string, authenticated = true) {
  return {
    auth: {
      mode: authenticated ? ("enabled" as const) : ("disabled" as const),
      authenticated: true,
      user: authenticated ? VIEWER : null,
      ssoProviders: [],
    },
    workspaces: { activeId: "ws-1", items: [] },
    kanban: {
      workflowId: "wf-1",
      steps: [],
      tasks: [
        {
          id: "t-1",
          title: "First task",
          workflowId: "wf-1",
          workflowStepId: "step-1",
          position: 0,
          assigneeUserId,
        },
      ],
    },
  };
}

function controlTree(options: {
  assigneeUserId?: string;
  workspaceId?: string;
  taskId?: string;
  authenticated?: boolean;
  holder?: { store: ReturnType<typeof useAppStoreApi> | null };
}) {
  const {
    assigneeUserId,
    workspaceId = "ws-1",
    taskId = "t-1",
    authenticated = true,
    holder,
  } = options;
  function StoreCapture() {
    if (holder) holder.store = useAppStoreApi();
    return null;
  }
  return (
    <TooltipProvider>
      <StateProvider initialState={stateWith(assigneeUserId, authenticated)}>
        <StoreCapture />
        <TaskAssigneeControl taskId={taskId} workspaceId={workspaceId} />
      </StateProvider>
    </TooltipProvider>
  );
}

function renderControl(options: Parameters<typeof controlTree>[0] = {}) {
  return render(controlTree(options));
}

async function settle() {
  await act(async () => {
    await Promise.resolve();
  });
}

describe("TaskAssigneeControl visibility and selection", () => {
  it("stays absent in a solo workspace once the eligible roster settles", async () => {
    const pending = deferred<ListDirectoryUsersResponse>();
    vi.mocked(listTaskAssignees).mockReturnValue(pending.promise);
    renderControl();

    expect(screen.queryByTestId(CONTROL)).toBeNull();
    await act(async () => {
      pending.resolve(SOLO);
      await pending.promise;
    });
    expect(screen.queryByTestId(CONTROL)).toBeNull();
    expect(listTaskAssignees).toHaveBeenCalledWith("ws-1");
  });

  it("shows a person-plus trigger for a team and offers each person once", async () => {
    vi.mocked(listTaskAssignees).mockResolvedValue(TEAM);
    renderControl();

    const trigger = await screen.findByTestId(CONTROL);
    expect(trigger.getAttribute(ARIA_LABEL)).toBe(UNASSIGNED_LABEL);
    expect(screen.getByTestId("task-assignee-add-icon")).toBeTruthy();
    fireEvent.click(trigger);

    expect(screen.getByPlaceholderText("Search people")).toBeTruthy();
    expect(screen.getAllByRole("option")).toHaveLength(3);
    expect(screen.getByRole("option", { name: UNASSIGNED_LABEL })).toBeTruthy();
    expect(screen.getByRole("option", { name: ASSIGN_TO_ME_LABEL })).toBeTruthy();
    expect(screen.getByRole("option", { name: BRUNO_NAME })).toBeTruthy();
    expect(screen.queryByRole("option", { name: GRACE_NAME })).toBeNull();

    fireEvent.change(screen.getByPlaceholderText("Search people"), {
      target: { value: "Grace" },
    });
    const selfOption = await screen.findByRole("option", { name: ASSIGN_TO_ME_LABEL });
    expect(screen.queryByRole("option", { name: BRUNO_NAME })).toBeNull();
    fireEvent.click(selfOption);
    await waitFor(() =>
      expect(updateTask).toHaveBeenCalledWith("t-1", { assignee_user_id: GRACE_ID }),
    );
  });

  it("assigns a colleague from the menu", async () => {
    vi.mocked(listTaskAssignees).mockResolvedValue(TEAM);
    renderControl();

    fireEvent.click(await screen.findByTestId(CONTROL));
    fireEvent.click(await screen.findByRole("option", { name: BRUNO_NAME }));
    await waitFor(() =>
      expect(updateTask).toHaveBeenCalledWith("t-1", { assignee_user_id: BRUNO_ID }),
    );
  });

  it("shows the assigned owner's avatar and accessible name", async () => {
    vi.mocked(listTaskAssignees).mockResolvedValue(TEAM);
    renderControl({ assigneeUserId: GRACE_ID });

    const trigger = await screen.findByTestId(CONTROL);
    expect(trigger.getAttribute(ARIA_LABEL)).toBe("Assigned to Grace Hopper");
    expect(screen.getByTestId("task-assignee-avatar").textContent).toBe("GH");
    fireEvent.click(trigger);
    expect(await screen.findByRole("option", { name: GRACE_NAME })).toBeTruthy();
    expect(screen.queryByRole("option", { name: ASSIGN_TO_ME_LABEL })).toBeNull();
  });
});

describe("TaskAssigneeControl clear and recovery", () => {
  it("clears a saved owner and hides after task.updated removes the assignment", async () => {
    const holder: { store: ReturnType<typeof useAppStoreApi> | null } = { store: null };
    vi.mocked(listTaskAssignees).mockResolvedValue(SOLO);
    renderControl({ assigneeUserId: ADA_ID, holder });

    const trigger = await screen.findByTestId(CONTROL);
    expect(trigger.getAttribute(ARIA_LABEL)).toBe("Assigned to user-1");
    fireEvent.click(trigger);
    fireEvent.click(await screen.findByRole("option", { name: UNASSIGNED_LABEL }));
    await waitFor(() => expect(updateTask).toHaveBeenCalledWith("t-1", { assignee_user_id: "" }));

    act(() => {
      holder.store?.getState().hydrate({ kanban: stateWith().kanban });
    });
    await waitFor(() => expect(screen.queryByTestId(CONTROL)).toBeNull());
  });

  it("keeps a saved owner clearable during failed reads and refetches on reopen", async () => {
    vi.mocked(listTaskAssignees)
      .mockRejectedValueOnce(new Error("roster unavailable"))
      .mockResolvedValueOnce(TEAM);
    const first = renderControl({ assigneeUserId: ADA_ID });
    expect((await screen.findByTestId(CONTROL)).getAttribute(ARIA_LABEL)).toBe(
      "Assigned to user-1",
    );
    await settle();
    fireEvent.click(screen.getByTestId(CONTROL));
    expect(screen.queryByRole("option", { name: ASSIGN_TO_ME_LABEL })).toBeNull();
    expect(screen.queryByRole("option", { name: BRUNO_NAME })).toBeNull();
    expect(screen.getByRole("option", { name: UNASSIGNED_LABEL })).toBeTruthy();
    expect(listTaskAssignees).toHaveBeenCalledTimes(1);

    first.unmount();
    renderControl({ assigneeUserId: ADA_ID });
    await waitFor(() => expect(listTaskAssignees).toHaveBeenCalledTimes(2));
    fireEvent.click(await screen.findByTestId(CONTROL));
    expect(await screen.findByRole("option", { name: BRUNO_NAME })).toBeTruthy();
  });

  it("does not flash a stale team roster after switching to a solo workspace", async () => {
    const shared = deferred<ListDirectoryUsersResponse>();
    const solo = deferred<ListDirectoryUsersResponse>();
    vi.mocked(listTaskAssignees).mockImplementation((workspaceId: string) =>
      workspaceId === "ws-shared" ? shared.promise : solo.promise,
    );
    const view = render(controlTree({ workspaceId: "ws-shared" }));
    expect(listTaskAssignees).toHaveBeenCalledWith("ws-shared");

    view.rerender(controlTree({ workspaceId: "ws-solo" }));
    expect(listTaskAssignees).toHaveBeenCalledWith("ws-solo");
    await act(async () => {
      shared.resolve(TEAM);
      await shared.promise;
    });
    expect(screen.queryByTestId(CONTROL)).toBeNull();
    await act(async () => {
      solo.resolve(SOLO);
      await solo.promise;
    });
    expect(screen.queryByTestId(CONTROL)).toBeNull();
  });

  it("keeps the saved owner, shows the server error, and refreshes after a rejected save", async () => {
    vi.mocked(listTaskAssignees).mockResolvedValue(WITH_ADA);
    vi.mocked(updateTask).mockRejectedValueOnce(new Error("that person cannot see this workspace"));
    renderControl({ assigneeUserId: ADA_ID });

    const trigger = await screen.findByTestId(CONTROL);
    await waitFor(() => expect(trigger.getAttribute(ARIA_LABEL)).toBe("Assigned to Ada Lovelace"));
    fireEvent.click(trigger);
    fireEvent.click(await screen.findByRole("option", { name: BRUNO_NAME }));
    await waitFor(() =>
      expect(toast.error).toHaveBeenCalledWith("that person cannot see this workspace"),
    );
    expect(screen.getByTestId(CONTROL).getAttribute(ARIA_LABEL)).toBe("Assigned to Ada Lovelace");
    await waitFor(() => expect(listTaskAssignees).toHaveBeenCalledTimes(2));
  });

  it("renders nothing for the synthetic user when authentication is disabled", () => {
    renderControl({ assigneeUserId: "default-user", authenticated: false });
    expect(screen.queryByTestId(CONTROL)).toBeNull();
    expect(listTaskAssignees).not.toHaveBeenCalled();
  });
});

describe("TaskAssigneeControl self-owner recovery", () => {
  it("keeps the viewer's avatar and clear option while the roster is pending or fails", async () => {
    const pending = deferred<ListDirectoryUsersResponse>();
    const failed = deferred<ListDirectoryUsersResponse>();
    vi.mocked(listTaskAssignees)
      .mockReturnValueOnce(pending.promise)
      .mockReturnValueOnce(failed.promise);
    const first = renderControl({ assigneeUserId: GRACE_ID });
    const pendingTrigger = await screen.findByTestId(CONTROL);
    expect(pendingTrigger.getAttribute(ARIA_LABEL)).toBe("Assigned to Grace Hopper");
    expect(screen.getByTestId("task-assignee-avatar").textContent).toBe("GH");
    expect(screen.queryByTestId("task-assignee-add-icon")).toBeNull();
    fireEvent.click(pendingTrigger);
    expect(screen.getAllByRole("option")).toHaveLength(2);
    expect(screen.getByRole("option", { name: GRACE_NAME })).toBeTruthy();
    expect(screen.getByRole("option", { name: UNASSIGNED_LABEL })).toBeTruthy();
    expect(screen.queryByRole("option", { name: ASSIGN_TO_ME_LABEL })).toBeNull();
    first.unmount();

    renderControl({ assigneeUserId: GRACE_ID });
    await waitFor(() => expect(listTaskAssignees).toHaveBeenCalledTimes(2));
    await act(async () => {
      failed.reject(new Error("roster unavailable"));
      await failed.promise.catch(() => undefined);
    });
    const failedTrigger = await screen.findByTestId(CONTROL);
    expect(failedTrigger.getAttribute(ARIA_LABEL)).toBe("Assigned to Grace Hopper");
    expect(screen.getByTestId("task-assignee-avatar").textContent).toBe("GH");
    fireEvent.click(failedTrigger);
    expect(screen.getAllByRole("option")).toHaveLength(2);
    expect(screen.getByRole("option", { name: GRACE_NAME })).toBeTruthy();
    expect(screen.getByRole("option", { name: UNASSIGNED_LABEL })).toBeTruthy();
    expect(screen.queryByRole("option", { name: ASSIGN_TO_ME_LABEL })).toBeNull();
  });
});

describe("TaskAssigneeControl same-workspace navigation refresh", () => {
  it("refetches candidates when navigating to another task and back", async () => {
    vi.mocked(listTaskAssignees)
      .mockRejectedValueOnce(new Error("roster unavailable"))
      .mockResolvedValueOnce(TEAM)
      .mockResolvedValueOnce(TEAM);
    const view = renderControl({ taskId: "t-1" });

    await waitFor(() => expect(listTaskAssignees).toHaveBeenCalledTimes(1));
    expect(screen.queryByTestId(CONTROL)).toBeNull();

    view.rerender(controlTree({ taskId: "t-2" }));
    await waitFor(() => expect(listTaskAssignees).toHaveBeenCalledTimes(2));
    expect(await screen.findByTestId(CONTROL)).toBeTruthy();

    view.rerender(controlTree({ taskId: "t-1" }));
    await waitFor(() => expect(listTaskAssignees).toHaveBeenCalledTimes(3));
    expect(await screen.findByTestId(CONTROL)).toBeTruthy();
  });
});
