import { useMemo, useState } from "react";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { afterEach, describe, expect, it, vi } from "vitest";
import { StateProvider } from "@/components/state-provider";
import {
  TaskOptimisticContextProvider,
  type TaskOptimisticContextValue,
} from "@/hooks/use-optimistic-task-mutation";
import { HumanAssigneePicker } from "./human-assignee-picker";
import type { Task } from "@/app/office/tasks/[id]/types";
import type { Person } from "@/hooks/domains/users/use-assignable-people";

vi.mock("@/lib/api/domains/office-extended-api", async () => {
  const actual = await vi.importActual<typeof import("@/lib/api/domains/office-extended-api")>(
    "@/lib/api/domains/office-extended-api",
  );
  return { ...actual, updateTask: vi.fn().mockResolvedValue({ ok: true }) };
});

vi.mock("@/lib/toast/sonner", () => ({
  toast: { error: vi.fn(), success: vi.fn() },
}));

import { updateTask } from "@/lib/api/domains/office-extended-api";
import { toast } from "@/lib/toast/sonner";

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

const TRIGGER = "human-assignee-picker-trigger";
const ADA_NAME = "Ada Lovelace";
const GRACE_NAME = "Grace Hopper";
const BRUNO_NAME = "Bruno Costa";
const PEOPLE: Person[] = [
  { id: "user-1", name: ADA_NAME },
  { id: "user-2", name: GRACE_NAME },
  { id: "user-3", name: BRUNO_NAME },
];

const baseTask: Task = {
  id: "t-1",
  workspaceId: "ws-1",
  identifier: "TASK-1",
  title: "First task",
  status: "todo",
  priority: "medium",
  labels: [],
  blockedBy: [],
  blocking: [],
  children: [],
  reviewers: [],
  approvers: [],
  decisions: [],
  createdBy: "user",
  createdAt: "2026-05-01T00:00:00Z",
  updatedAt: "2026-05-01T00:00:00Z",
};

const initialState = {
  auth: {
    mode: "enabled" as const,
    authenticated: true,
    user: {
      id: "user-2",
      email: "grace@example.com",
      display_name: GRACE_NAME,
      role: "member",
      status: "active",
    },
    ssoProviders: [],
  },
  workspaces: { activeId: "ws-1", items: [] },
};

function pickerHarness(options: {
  initialTask: Task;
  people?: Person[];
  ready?: boolean;
  refresh?: () => void;
}) {
  const { initialTask, people = PEOPLE, ready = true, refresh = vi.fn() } = options;
  const nameFor = (userId: string) => people.find((person) => person.id === userId)?.name ?? userId;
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
        <StateProvider initialState={initialState}>
          <TaskOptimisticContextProvider value={ctx}>
            <HumanAssigneePicker
              task={task}
              people={people}
              ready={ready}
              nameFor={nameFor}
              refresh={refresh}
            />
          </TaskOptimisticContextProvider>
        </StateProvider>
      </TooltipProvider>
    );
  }
  return { Harness, refresh };
}

describe("HumanAssigneePicker", () => {
  it("offers one searchable self choice without a separate shortcut", async () => {
    const { Harness } = pickerHarness({ initialTask: baseTask });
    render(<Harness />);

    expect(screen.queryByTestId("assign-to-me")).toBeNull();
    fireEvent.click(screen.getByTestId(TRIGGER));
    expect(screen.getAllByRole("option")).toHaveLength(4);
    expect(screen.getByRole("option", { name: "Unassigned" })).toBeTruthy();
    expect(screen.getByRole("option", { name: "Assign to me" })).toBeTruthy();
    expect(screen.getByRole("option", { name: ADA_NAME })).toBeTruthy();
    expect(screen.getByRole("option", { name: BRUNO_NAME })).toBeTruthy();

    fireEvent.change(screen.getByPlaceholderText("Search people"), {
      target: { value: "Grace" },
    });
    const selfOption = await screen.findByRole("option", { name: "Assign to me" });
    expect(screen.queryByRole("option", { name: ADA_NAME })).toBeNull();
    fireEvent.click(selfOption);
    await waitFor(() =>
      expect(updateTask).toHaveBeenCalledWith("t-1", { assignee_user_id: "user-2" }),
    );
    await waitFor(() => expect(screen.getByTestId(TRIGGER).textContent).toContain(GRACE_NAME));
  });

  it("shows the selected name for self when already assigned", () => {
    const mine: Task = { ...baseTask, assigneeUserId: "user-2" };
    const { Harness } = pickerHarness({ initialTask: mine });
    render(<Harness />);

    const trigger = screen.getByTestId(TRIGGER);
    expect(trigger.getAttribute("aria-label")).toBe("Assigned to Grace Hopper");
    expect(trigger.textContent).toContain(GRACE_NAME);
    fireEvent.click(trigger);
    expect(screen.getByRole("option", { name: GRACE_NAME })).toBeTruthy();
    expect(screen.queryByRole("option", { name: "Assign to me" })).toBeNull();
  });

  it("assigns a peer and reflects the persisted name in the text trigger", async () => {
    const { Harness } = pickerHarness({ initialTask: baseTask });
    render(<Harness />);

    fireEvent.click(screen.getByTestId(TRIGGER));
    fireEvent.click(await screen.findByRole("option", { name: BRUNO_NAME }));
    await waitFor(() =>
      expect(updateTask).toHaveBeenCalledWith("t-1", { assignee_user_id: "user-3" }),
    );
    await waitFor(() => expect(screen.getByTestId(TRIGGER).textContent).toContain(BRUNO_NAME));
  });

  it("sends an empty string to unassign, which is distinct from omitting the field", async () => {
    const assigned: Task = { ...baseTask, assigneeUserId: "user-1" };
    const { Harness } = pickerHarness({ initialTask: assigned });
    render(<Harness />);

    fireEvent.click(screen.getByTestId(TRIGGER));
    fireEvent.click(await screen.findByRole("option", { name: "Unassigned" }));
    await waitFor(() => expect(updateTask).toHaveBeenCalledWith("t-1", { assignee_user_id: "" }));
  });

  it("rolls back optimistically and refreshes when reassignment is rejected", async () => {
    const assigned: Task = { ...baseTask, assigneeUserId: "user-1" };
    vi.mocked(updateTask).mockRejectedValueOnce(new Error("that person cannot see this workspace"));
    const refresh = vi.fn();
    const { Harness } = pickerHarness({ initialTask: assigned, refresh });
    render(<Harness />);

    fireEvent.click(screen.getByTestId(TRIGGER));
    fireEvent.click(await screen.findByRole("option", { name: BRUNO_NAME }));
    await waitFor(() =>
      expect(toast.error).toHaveBeenCalledWith("that person cannot see this workspace"),
    );
    await waitFor(() => expect(screen.getByTestId(TRIGGER).textContent).toContain(ADA_NAME));
    expect(updateTask).toHaveBeenCalledTimes(1);
    expect(refresh).toHaveBeenCalledTimes(1);
  });

  it("during a failed lookup shows only the saved owner and Unassigned", () => {
    const assigned: Task = { ...baseTask, assigneeUserId: "user-1" };
    const { Harness } = pickerHarness({
      initialTask: assigned,
      people: [],
      ready: false,
    });
    render(<Harness />);

    const trigger = screen.getByTestId(TRIGGER);
    expect(trigger.getAttribute("aria-label")).toBe("Assigned to user-1");
    fireEvent.click(trigger);
    expect(screen.getAllByRole("option")).toHaveLength(2);
    expect(screen.getByRole("option", { name: "user-1" })).toBeTruthy();
    expect(screen.getByRole("option", { name: "Unassigned" })).toBeTruthy();
  });
});
