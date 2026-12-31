import { renderHook } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { useFollowedTaskStep } from "./use-followed-task-step";

const state = vi.hoisted(() => ({
  mobileKanban: { followedTask: null as null | Record<string, string> },
  setMobileKanbanFollowedTask: vi.fn(),
  setMobileKanbanActiveStep: vi.fn(),
}));

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (value: typeof state) => unknown) => selector(state),
}));

const task = (workflowStepId: string) => [{ id: "task-1", workflowStepId }];

describe("useFollowedTaskStep", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    state.mobileKanban.followedTask = { taskId: "task-1", workflowId: "wf", stepId: "todo" };
  });

  it("follows the first step change and then stops", () => {
    const view = renderHook(({ tasks }) => useFollowedTaskStep("wf", tasks), {
      initialProps: { tasks: task("todo") },
    });
    expect(state.setMobileKanbanActiveStep).not.toHaveBeenCalled();

    view.rerender({ tasks: task("doing") });

    expect(state.setMobileKanbanActiveStep).toHaveBeenCalledExactlyOnceWith("wf", "doing");
    expect(state.setMobileKanbanFollowedTask).toHaveBeenCalledExactlyOnceWith(null);
  });

  it("ignores a task followed on another workflow", () => {
    renderHook(() => useFollowedTaskStep("other", task("doing")));

    expect(state.setMobileKanbanActiveStep).not.toHaveBeenCalled();
  });
});
