import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import * as React from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type {
  PluginDataOpenTask,
  PluginDataOpenTasks,
  PluginDataOpenTasksResource,
  PluginDataResult,
  PluginDataSnapshot,
} from "@kdlbs/plugin-sdk";
import { TasksFrame } from "@/components/plugins/recipe-tasks-frame";
import { Column, Columns, TaskList, TaskRow } from "@/components/plugins/recipe-tasks-layout";

const MODULE_SOURCE = readFileSync(
  resolve(process.cwd(), "lib/plugins/__fixtures__/recipe-tasks-module.js"),
  "utf8",
);
const PLUGIN_ID = "kandev-plugin-demo";

type RegisteredPlugin = { initialize(registry: unknown, host: unknown): void };
type TasksSnapshot = PluginDataSnapshot<PluginDataOpenTasks>;
type RegisterWindow = Window & {
  registerKandevPlugin?: (id: string, plugin: RegisteredPlugin, moduleUrl?: string) => void;
};
let moduleInstance = 0;

async function loadRegisteredPlugin(): Promise<RegisteredPlugin> {
  let registered: RegisteredPlugin | undefined;
  let registeredUrl = "";
  const target = window as RegisterWindow;
  const previous = target.registerKandevPlugin;
  const source = `${MODULE_SOURCE}\n// evaluation ${++moduleInstance}`;
  const url = `data:text/javascript;base64,${Buffer.from(source, "utf8").toString("base64")}`;
  target.registerKandevPlugin = (id, plugin, moduleUrl) => {
    expect(id).toBe(PLUGIN_ID);
    registeredUrl = moduleUrl ?? "";
    registered = plugin;
  };
  try {
    await import(/* @vite-ignore */ url);
  } finally {
    target.registerKandevPlugin = previous;
  }
  expect(registeredUrl).toBe(url);
  if (!registered) throw new Error("module did not register a plugin");
  return registered;
}

function makeResource(snapshot: TasksSnapshot): PluginDataOpenTasksResource {
  return {
    getSnapshot: () => snapshot,
    subscribe: () => () => {},
    refetch: async () => {},
    loadMore: async () => {},
  };
}

function makeTask(
  id: string,
  stepName: string,
  stepOrder: number,
  overrides: Partial<PluginDataOpenTask> = {},
): PluginDataOpenTask {
  return {
    id,
    title: `Task ${id}`,
    workflowId: "workflow-1",
    stepId: `step-${stepOrder}`,
    version: "2026-12-01T00:00:00Z",
    state: "TODO",
    stepName,
    stepOrder,
    activity: "",
    ...overrides,
  };
}

function stubHost(snapshot: TasksSnapshot) {
  const openChat = vi.fn(async (): Promise<PluginDataResult> => "ok");
  const openTask = vi.fn(async (): Promise<PluginDataResult> => "ok");
  const openTasks = vi.fn(() => makeResource(snapshot));
  const host = {
    React,
    ui: {
      Card: ({ children }: { children?: React.ReactNode }) => (
        <div data-testid="card">{children}</div>
      ),
      CardHeader: ({ children }: { children?: React.ReactNode }) => <div>{children}</div>,
      CardTitle: ({ children }: { children?: React.ReactNode }) => <div>{children}</div>,
      CardContent: ({ children }: { children?: React.ReactNode }) => <div>{children}</div>,
      Badge: ({ children }: { children?: React.ReactNode }) => <span>{children}</span>,
      Action: ({ label, onClick }: { label: string; onClick?: () => void }) => (
        <button onClick={onClick}>{label}</button>
      ),
      TasksFrame,
      TaskList,
      TaskRow,
      Columns,
      Column,
    },
    dataV1: { openTasks, openTask, openChat },
  };
  return { host, openChat, openTask, openTasks };
}

async function mountGeneratedRoute(snapshot: TasksSnapshot) {
  const plugin = await loadRegisteredPlugin();
  const { host, openChat, openTask, openTasks } = stubHost(snapshot);
  const registerRoute = vi.fn();
  plugin.initialize({ registerRoute }, host);
  expect(registerRoute).toHaveBeenCalledTimes(1);
  const [path, Component] = registerRoute.mock.calls[0] as [string, React.ComponentType];
  expect(path).toBe(`/plugins/${PLUGIN_ID}`);
  expect(openTasks).toHaveBeenCalledTimes(1);
  return { Component, openChat, openTask, openTasks };
}

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe("generated tasks recipe module", () => {
  it("renders the board columns by step and opens a task from its row", async () => {
    const { Component, openTask, openTasks } = await mountGeneratedRoute({
      kind: "ready",
      value: {
        items: [
          makeTask("task-a", "Todo", 0, { title: "Write the plan" }),
          makeTask("task-b", "Doing", 1, {
            title: "Build the board",
            state: "IN_PROGRESS",
            activity: "working",
          }),
          makeTask("task-c", "Todo", 0, { title: "Review the copy" }),
        ],
        total: 3,
      },
    });
    const view = render(<Component />);

    expect(screen.getByRole("region", { name: "Open tasks" })).not.toBeNull();
    const region = screen.getByRole("region", { name: "Task steps" });
    const columns = within(region).getAllByRole("heading", { level: 3 });
    expect(columns.map((node) => node.textContent)).toEqual(["Todo", "Doing"]);
    expect(screen.getByText("Write the plan")).not.toBeNull();
    expect(screen.getByText("Build the board")).not.toBeNull();
    expect(screen.getByText("Working")).not.toBeNull();
    expect(screen.getByRole("status").textContent).toBe("3 open tasks");

    fireEvent.click(screen.getByRole("button", { name: /Write the plan/ }));
    expect(openTask).toHaveBeenCalledWith("task-a");
    expect(openTask).toHaveBeenCalledTimes(1);

    view.rerender(<Component />);
    expect(openTasks).toHaveBeenCalledTimes(1);
  });

  it("shows the empty state through the generated frame and opens chat", async () => {
    const { Component, openChat } = await mountGeneratedRoute({
      kind: "ready",
      value: { items: [], total: 0 },
    });
    render(<Component />);

    expect(screen.getByText("No open tasks")).not.toBeNull();
    expect(screen.queryByRole("region", { name: "Task steps" })).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Open chat" }));
    expect(openChat).toHaveBeenCalledTimes(1);
  });

  it("shows the open failure alert when the host refuses the task", async () => {
    const { Component, openTask } = await mountGeneratedRoute({
      kind: "ready",
      value: {
        items: [makeTask("task-a", "Todo", 0, { title: "Write the plan" })],
        total: 1,
      },
    });
    openTask.mockResolvedValueOnce("denied");
    render(<Component />);

    fireEvent.click(screen.getByRole("button", { name: /Write the plan/ }));
    const alert = await screen.findByRole("alert");
    expect(alert.textContent).toContain("This task could not be opened.");
  });
});
