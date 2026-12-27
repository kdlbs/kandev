import { useMemo, useState } from "react";
import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { afterEach, describe, expect, it, vi } from "vitest";
import { StateProvider } from "@/components/state-provider";
import {
  TaskOptimisticContextProvider,
  type TaskOptimisticContextValue,
} from "@/hooks/use-optimistic-task-mutation";
import type { Task } from "@/app/office/tasks/[id]/types";
import type { ListDirectoryUsersResponse } from "@/lib/types/team-access";
import { TaskProperties } from "./task-properties";

vi.mock("@/lib/api/domains/team-access-api", () => ({
  listTaskAssignees: vi.fn(),
  listWorkspaceMembers: vi.fn().mockResolvedValue({ members: [], total: 0 }),
  listDirectoryUsers: vi.fn().mockResolvedValue({ users: [], total: 0 }),
}));

vi.mock("@/lib/api/domains/office-extended-api", async () => {
  const actual = await vi.importActual<typeof import("@/lib/api/domains/office-extended-api")>(
    "@/lib/api/domains/office-extended-api",
  );
  return { ...actual, updateTask: vi.fn().mockResolvedValue({ ok: true }) };
});

vi.mock("@/lib/toast/sonner", () => ({
  toast: { error: vi.fn(), success: vi.fn() },
}));

vi.mock("./components/status-picker", () => ({ StatusPicker: () => null }));
vi.mock("./components/priority-picker", () => ({ PriorityPicker: () => null }));
vi.mock("./components/labels-picker", () => ({ LabelsPicker: () => null }));
vi.mock("./components/assignee-picker", () => ({
  AssigneePicker: () => <span data-testid="assignee-picker-trigger" />,
}));
vi.mock("./components/project-picker", () => ({ ProjectPicker: () => null }));
vi.mock("./components/parent-picker", () => ({ ParentPicker: () => null }));
vi.mock("./components/blockers-picker", () => ({ BlockersPicker: () => null }));
vi.mock("./components/reviewers-picker", () => ({ ReviewersPicker: () => null }));
vi.mock("./components/approvers-picker", () => ({ ApproversPicker: () => null }));
vi.mock("./components/pending-approval-badge", () => ({ PendingApprovalBadge: () => null }));
vi.mock("./components/quorum-status-badge", () => ({ QuorumStatusBadge: () => null }));

import { listTaskAssignees } from "@/lib/api/domains/team-access-api";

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

const ASSIGNED_TO_LABEL = "Assigned to";
const HUMAN_TRIGGER = "human-assignee-picker-trigger";
const ARIA_LABEL = "aria-label";
const ADA_NAME = "Ada Lovelace";
const BRUNO_NAME = "Bruno Costa";
const UNASSIGNED_LABEL = "Unassigned";
const ASSIGN_TO_ME_LABEL = "Assign to me";
const SOLO = users(["user-1", ADA_NAME]);
const TEAM = users(["user-1", ADA_NAME], ["user-2", BRUNO_NAME]);

const TASK = {
  id: "task-1",
  workspaceId: "workspace-1",
  identifier: "TASK-1",
  title: "Auth gate task",
  status: "todo",
  priority: "medium",
  labels: [],
  blockedBy: [],
  blocking: [],
  children: [],
  reviewers: [],
  approvers: [],
  decisions: [],
  createdBy: "user-1",
  createdAt: "2026-09-05T12:00:00Z",
  updatedAt: "2026-09-05T12:00:00Z",
} satisfies Task;

function stateWith(auth: {
  mode: "enabled" | "disabled" | "setup";
  user: { id: string; display_name?: string } | null;
}) {
  return {
    auth: {
      mode: auth.mode,
      authenticated: true,
      user: auth.user
        ? {
            id: auth.user.id,
            email: `${auth.user.id}@example.com`,
            display_name: auth.user.display_name ?? ADA_NAME,
            role: "member",
            status: "active",
          }
        : null,
      ssoProviders: [],
    },
    workspaces: { activeId: "workspace-1", items: [] },
  };
}

function renderProperties(
  options: {
    task?: Task;
    auth?: Parameters<typeof stateWith>[0];
  } = {},
) {
  const { task: initialTask = TASK, auth = { mode: "enabled", user: { id: "user-1" } } } = options;
  function Harness() {
    const [task, setTask] = useState(initialTask);
    const ctx = useMemo<TaskOptimisticContextValue>(
      () => ({
        task,
        applyPatch: (patch) => setTask((current) => ({ ...current, ...patch })),
        restore: (snapshot) => setTask(snapshot),
      }),
      [task],
    );
    return (
      <TooltipProvider>
        <StateProvider initialState={stateWith(auth)}>
          <TaskOptimisticContextProvider value={ctx}>
            <TaskProperties task={task} />
          </TaskOptimisticContextProvider>
        </StateProvider>
      </TooltipProvider>
    );
  }
  return render(<Harness />);
}

describe("TaskProperties human assignee", () => {
  it.each(["disabled", "setup"] as const)(
    "hides the complete row in %s auth mode without requesting candidates",
    (mode) => {
      renderProperties({ auth: { mode, user: { id: "default-user" } } });

      expect(screen.queryByText(ASSIGNED_TO_LABEL, { exact: true })).toBeNull();
      expect(screen.queryByTestId(HUMAN_TRIGGER)).toBeNull();
      expect(listTaskAssignees).not.toHaveBeenCalled();
    },
  );

  it("hides the row when enabled auth has no signed-in user", () => {
    renderProperties({ auth: { mode: "enabled", user: null } });

    expect(screen.queryByText(ASSIGNED_TO_LABEL, { exact: true })).toBeNull();
    expect(listTaskAssignees).not.toHaveBeenCalled();
  });

  it("omits the row and trigger in a solo workspace while keeping agent assignment", async () => {
    const pending = deferred<ListDirectoryUsersResponse>();
    vi.mocked(listTaskAssignees).mockReturnValue(pending.promise);
    renderProperties();

    expect(screen.queryByText(ASSIGNED_TO_LABEL, { exact: true })).toBeNull();
    expect(screen.getByTestId("assignee-picker-trigger")).toBeTruthy();
    await act(async () => {
      pending.resolve(SOLO);
      await pending.promise;
    });
    expect(screen.queryByText(ASSIGNED_TO_LABEL, { exact: true })).toBeNull();
    expect(screen.queryByTestId(HUMAN_TRIGGER)).toBeNull();
    expect(screen.getByTestId("assignee-picker-trigger")).toBeTruthy();
  });

  it("shows the row with the workspace roster once a colleague is eligible", async () => {
    vi.mocked(listTaskAssignees).mockResolvedValue(TEAM);
    renderProperties();

    expect(await screen.findByText(ASSIGNED_TO_LABEL, { exact: true })).toBeTruthy();
    const trigger = await screen.findByTestId(HUMAN_TRIGGER);
    expect(trigger.getAttribute(ARIA_LABEL)).toBe(UNASSIGNED_LABEL);
    fireEvent.click(trigger);
    expect(screen.getAllByRole("option")).toHaveLength(3);
    expect(screen.getByRole("option", { name: UNASSIGNED_LABEL })).toBeTruthy();
    expect(screen.getByRole("option", { name: ASSIGN_TO_ME_LABEL })).toBeTruthy();
    expect(screen.getByRole("option", { name: BRUNO_NAME })).toBeTruthy();
  });

  it("keeps a former owner readable and removes the row after clearing", async () => {
    vi.mocked(listTaskAssignees).mockResolvedValue(SOLO);
    renderProperties({ task: { ...TASK, assigneeUserId: "user-9" } });

    const trigger = await screen.findByTestId(HUMAN_TRIGGER);
    expect(trigger.getAttribute(ARIA_LABEL)).toBe("Assigned to user-9");
    fireEvent.click(trigger);
    fireEvent.click(await screen.findByRole("option", { name: UNASSIGNED_LABEL }));
    await waitFor(() => expect(screen.queryByText(ASSIGNED_TO_LABEL, { exact: true })).toBeNull());
    expect(screen.queryByTestId(HUMAN_TRIGGER)).toBeNull();
  });

  it("hides an unassigned row during a failed lookup", async () => {
    vi.mocked(listTaskAssignees).mockRejectedValue(new Error("roster unavailable"));
    renderProperties();

    await waitFor(() => expect(listTaskAssignees).toHaveBeenCalledTimes(1));
    expect(screen.queryByText(ASSIGNED_TO_LABEL, { exact: true })).toBeNull();
    expect(screen.queryByTestId(HUMAN_TRIGGER)).toBeNull();
  });

  it("keeps a saved owner during a failed lookup and recovers on reopen", async () => {
    vi.mocked(listTaskAssignees)
      .mockRejectedValueOnce(new Error("roster unavailable"))
      .mockResolvedValueOnce(TEAM);
    const assigned = { ...TASK, assigneeUserId: "user-9" };
    const first = renderProperties({ task: assigned });
    const trigger = await screen.findByTestId(HUMAN_TRIGGER);
    expect(trigger.getAttribute(ARIA_LABEL)).toBe("Assigned to user-9");
    await waitFor(() => expect(listTaskAssignees).toHaveBeenCalledTimes(1));
    fireEvent.click(trigger);
    expect(screen.getByRole("option", { name: UNASSIGNED_LABEL })).toBeTruthy();
    expect(screen.queryByRole("option", { name: ASSIGN_TO_ME_LABEL })).toBeNull();
    expect(screen.queryByRole("option", { name: BRUNO_NAME })).toBeNull();

    first.unmount();
    renderProperties({ task: assigned });
    await waitFor(() => expect(listTaskAssignees).toHaveBeenCalledTimes(2));
    fireEvent.click(await screen.findByTestId(HUMAN_TRIGGER));
    expect(await screen.findByRole("option", { name: BRUNO_NAME })).toBeTruthy();
  });
});

describe("TaskProperties viewer-owned recovery", () => {
  it("keeps the viewer's saved name and clear option while the roster is pending or fails", async () => {
    const pending = deferred<ListDirectoryUsersResponse>();
    const failed = deferred<ListDirectoryUsersResponse>();
    vi.mocked(listTaskAssignees)
      .mockReturnValueOnce(pending.promise)
      .mockReturnValueOnce(failed.promise);
    const assigned = { ...TASK, assigneeUserId: "user-1" };
    const first = renderProperties({ task: assigned });
    const pendingTrigger = await screen.findByTestId(HUMAN_TRIGGER);
    expect(pendingTrigger.getAttribute(ARIA_LABEL)).toBe("Assigned to Ada Lovelace");
    expect(pendingTrigger.textContent).toContain(ADA_NAME);
    expect(pendingTrigger.textContent).not.toContain(UNASSIGNED_LABEL);
    fireEvent.click(pendingTrigger);
    expect(screen.getAllByRole("option")).toHaveLength(2);
    expect(screen.getByRole("option", { name: ADA_NAME })).toBeTruthy();
    expect(screen.getByRole("option", { name: UNASSIGNED_LABEL })).toBeTruthy();
    expect(screen.queryByRole("option", { name: ASSIGN_TO_ME_LABEL })).toBeNull();
    first.unmount();

    renderProperties({ task: assigned });
    await waitFor(() => expect(listTaskAssignees).toHaveBeenCalledTimes(2));
    await act(async () => {
      failed.reject(new Error("roster unavailable"));
      await failed.promise.catch(() => undefined);
    });
    const failedTrigger = await screen.findByTestId(HUMAN_TRIGGER);
    expect(failedTrigger.getAttribute(ARIA_LABEL)).toBe("Assigned to Ada Lovelace");
    expect(failedTrigger.textContent).toContain(ADA_NAME);
    expect(failedTrigger.textContent).not.toContain(UNASSIGNED_LABEL);
    fireEvent.click(failedTrigger);
    expect(screen.getAllByRole("option")).toHaveLength(2);
    expect(screen.getByRole("option", { name: ADA_NAME })).toBeTruthy();
    expect(screen.getByRole("option", { name: UNASSIGNED_LABEL })).toBeTruthy();
    expect(screen.queryByRole("option", { name: ASSIGN_TO_ME_LABEL })).toBeNull();
  });
});

describe("TaskProperties subtask presentation", () => {
  it("leaves the only subtask list in the task body (AC-OFFICE-TASK-WORKSPACE-001.1)", () => {
    renderProperties({
      task: {
        ...TASK,
        children: [{ id: "child-1", identifier: "TASK-2", title: "Child task", status: "todo" }],
      },
    });

    expect(screen.queryByText("Sub-issues", { exact: true })).toBeNull();
  });
});
