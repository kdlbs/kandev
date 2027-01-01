import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type {
  PluginDataOpenTasks,
  PluginDataOpenTasksResource,
  PluginDataSnapshot,
} from "@kdlbs/plugin-sdk";
import { TasksFrame } from "./recipe-tasks-frame";

vi.mock("@/components/state-provider", () => ({
  useOptionalAppStore: (selector: (state: { workspaces: { activeId: string } }) => unknown) =>
    selector({ workspaces: { activeId: "workspace-1" } }),
}));

vi.mock("@/lib/api/domains/kanban-api", () => ({
  listWorkflows: vi.fn(async () => ({ workflows: [] })),
}));

afterEach(cleanup);

describe("TasksFrame custom empty content", () => {
  it("renders opted-in children instead of its default empty prompt", () => {
    const snapshot: PluginDataSnapshot<PluginDataOpenTasks> = {
      kind: "ready",
      value: { items: [], total: 0 },
    };
    const resource: PluginDataOpenTasksResource = {
      getSnapshot: () => snapshot,
      subscribe: () => () => undefined,
      refetch: async () => undefined,
      loadMore: async () => undefined,
    };
    render(
      <TasksFrame resource={resource} onOpenTask={vi.fn()} onStart={vi.fn()} renderWhenEmpty>
        {({ tasks }) => <span>{tasks.length === 0 ? "No tasks in review" : "Review tasks"}</span>}
      </TasksFrame>,
    );

    expect(screen.getByText("No tasks in review")).toBeTruthy();
    expect(screen.queryByText("No open tasks")).toBeNull();
  });
});
