import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";

let mockActiveTaskId: string | null = "task_1";
let mockActiveSessionId: string | null = "session_1";
const PLUGIN_ID = "plugin-a";
const WORKSPACE_A = "workspace-a";
const WORKSPACE_B = "workspace-b";
const GLOBAL_WORKSPACE = "global-workspace";
const NOTES_TEST_ID = "notes-workspace";
const WORKSPACE_PANEL_TEXT = "workspace panel";
const UNAVAILABLE_TEXT = "This panel is no longer available.";
let mockTaskOverview: Record<string, { workspaceId?: string }> = {
  task_1: { workspaceId: WORKSPACE_A },
};

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: Record<string, unknown>) => unknown) =>
    selector({
      tasks: { activeTaskId: mockActiveTaskId, activeSessionId: mockActiveSessionId },
      workspaces: { activeId: GLOBAL_WORKSPACE },
      taskOverview: { byId: mockTaskOverview },
      taskSessions: {
        items: {
          session_1: { id: "session_1", is_passthrough: false, name: "Session" },
        },
      },
    }),
}));

import { pluginRegistry } from "@/lib/plugins/registry";
import type { PluginTaskPanelContext } from "@/lib/plugins/types";
import { PluginTaskPanel } from "./plugin-task-panel";
import { TaskPanelLayoutProvider } from "./task-panel-context";

afterEach(() => {
  cleanup();
  pluginRegistry.unregisterPlugin(PLUGIN_ID);
  mockActiveTaskId = "task_1";
  mockActiveSessionId = "session_1";
  mockTaskOverview = { task_1: { workspaceId: WORKSPACE_A } };
});

describe("PluginTaskPanel", () => {
  it("renders the registered Component with PluginTaskPanelProps (AC2)", () => {
    function Notes(props: {
      panelId: string;
      taskId: string;
      sessionId: string | null;
      presentation: string;
    }) {
      return (
        <div data-testid="notes-body">
          {props.panelId}|{props.taskId}|{props.sessionId}|{props.presentation}
        </div>
      );
    }
    pluginRegistry
      .forPlugin(PLUGIN_ID)
      .registerTaskPanel({ id: "notes", title: "Notes", Component: Notes });

    render(
      <PluginTaskPanel
        pluginId={PLUGIN_ID}
        panelKey="notes"
        panelId="plugin:plugin-a:notes"
        presentation="desktop"
      />,
    );

    expect(screen.getByTestId("notes-body").textContent).toBe(
      "plugin:plugin-a:notes|task_1|session_1|desktop",
    );
  });

  it("passes session kind and a presentation-scoped navigation facade", () => {
    const onOpenMessage = vi.fn(() => ({ status: "accepted" as const }));
    function Notes(props: {
      sessionKind: string | null;
      conversation: { openMessage: (messageId: string) => { status: string } };
    }) {
      return (
        <button type="button" onClick={() => props.conversation.openMessage("message-1")}>
          {props.sessionKind}
        </button>
      );
    }
    pluginRegistry
      .forPlugin(PLUGIN_ID)
      .registerTaskPanel({ id: "notes", title: "Notes", Component: Notes, mobileEnabled: true });

    render(
      <PluginTaskPanel
        pluginId={PLUGIN_ID}
        panelKey="notes"
        panelId="plugin:plugin-a:notes"
        presentation="mobile"
        onOpenMessage={onOpenMessage}
      />,
    );

    screen.getByRole("button", { name: "managed" }).click();
    expect(onOpenMessage).toHaveBeenCalledWith("message-1");
  });

  it("reports unavailable for invalid or rejected mobile navigation", () => {
    let emptyResult = "";
    let rejectedResult = "";
    const onOpenMessage = vi.fn(() => ({ status: "unavailable" as const }));
    function Notes(props: {
      conversation: { openMessage: (messageId: string) => { status: string } };
    }) {
      return (
        <>
          <button
            type="button"
            onClick={() => (emptyResult = props.conversation.openMessage(" ").status)}
          >
            empty
          </button>
          <button
            type="button"
            onClick={() => (rejectedResult = props.conversation.openMessage("message-1").status)}
          >
            rejected
          </button>
        </>
      );
    }
    pluginRegistry
      .forPlugin(PLUGIN_ID)
      .registerTaskPanel({ id: "notes", title: "Notes", Component: Notes, mobileEnabled: true });

    render(
      <PluginTaskPanel
        pluginId={PLUGIN_ID}
        panelKey="notes"
        panelId="plugin:plugin-a:notes"
        presentation="mobile"
        onOpenMessage={onOpenMessage}
      />,
    );

    screen.getByRole("button", { name: "empty" }).click();
    expect(emptyResult).toBe("unavailable");
    expect(onOpenMessage).not.toHaveBeenCalled();

    screen.getByRole("button", { name: "rejected" }).click();
    expect(rejectedResult).toBe("unavailable");
    expect(onOpenMessage).toHaveBeenCalledWith("message-1");
  });
});
describe("PluginTaskPanel session lifecycle", () => {
  it("keeps the panel bound to a deleted active session", () => {
    function Notes(props: { sessionId: string | null }) {
      return <div data-testid="notes-session">{props.sessionId}</div>;
    }
    pluginRegistry
      .forPlugin(PLUGIN_ID)
      .registerTaskPanel({ id: "notes", title: "Notes", Component: Notes });

    const view = render(
      <PluginTaskPanel
        pluginId={PLUGIN_ID}
        panelKey="notes"
        panelId="plugin:plugin-a:notes"
        presentation="desktop"
      />,
    );
    expect(screen.getByTestId("notes-session").textContent).toBe("session_1");

    mockActiveSessionId = null;
    view.rerender(
      <PluginTaskPanel
        pluginId={PLUGIN_ID}
        panelKey="notes"
        panelId="plugin:plugin-a:notes"
        presentation="desktop"
      />,
    );
    expect(screen.getByTestId("notes-session").textContent).toBe("session_1");
  });
});

describe("PluginTaskPanel failure containment", () => {
  it("fails closed when a managed visibility predicate throws", () => {
    function Notes() {
      return <div>secret panel</div>;
    }
    const consoleError = vi.spyOn(console, "error").mockImplementation(() => undefined);
    pluginRegistry.forPlugin(PLUGIN_ID).registerTaskPanel({
      id: "notes",
      title: "Notes",
      Component: Notes,
      visible: () => {
        throw new Error("predicate failed");
      },
    });

    render(
      <PluginTaskPanel
        pluginId={PLUGIN_ID}
        panelKey="notes"
        panelId="plugin:plugin-a:notes"
        presentation="desktop"
      />,
    );

    expect(screen.queryByText("secret panel")).toBeNull();
    expect(screen.getByText(UNAVAILABLE_TEXT)).not.toBeNull();
    expect(consoleError).toHaveBeenCalledWith(
      expect.stringContaining("plugin-a:notes"),
      expect.any(Error),
    );
    consoleError.mockRestore();
  });

  it("renders a not-available fallback when the plugin is no longer registered (AC5)", () => {
    render(
      <PluginTaskPanel
        pluginId="plugin-gone"
        panelKey="notes"
        panelId="plugin:plugin-gone:notes"
        presentation="desktop"
      />,
    );

    expect(screen.getByText(UNAVAILABLE_TEXT)).not.toBeNull();
  });

  it("renders the error boundary fallback when the plugin Component throws (AC6)", () => {
    function Throws(): never {
      throw new Error("boom");
    }
    pluginRegistry
      .forPlugin(PLUGIN_ID)
      .registerTaskPanel({ id: "notes", title: "Notes", Component: Throws });
    const originalConsoleError = console.error;
    console.error = () => {};

    render(
      <PluginTaskPanel
        pluginId={PLUGIN_ID}
        panelKey="notes"
        panelId="plugin:plugin-a:notes"
        presentation="desktop"
      />,
    );

    expect(screen.getByText("This plugin panel failed to load.")).not.toBeNull();
    console.error = originalConsoleError;
  });
});
describe("PluginTaskPanel workspace context", () => {
  it.each(["desktop", "mobile"] as const)(
    "supplies the task workspace in the %s panel",
    (presentation) => {
      let predicateContext: PluginTaskPanelContext | null = null;
      function Notes(props: { taskId: string; workspaceId: string; presentation: string }) {
        return (
          <div data-testid={NOTES_TEST_ID}>
            {props.taskId}|{props.workspaceId}|{props.presentation}
          </div>
        );
      }
      pluginRegistry.forPlugin(PLUGIN_ID).registerTaskPanel({
        id: "notes",
        title: "Notes",
        Component: Notes,
        visible: (context) => {
          predicateContext = context;
          return true;
        },
      });

      render(
        <PluginTaskPanel
          pluginId={PLUGIN_ID}
          panelKey="notes"
          panelId="plugin:plugin-a:notes"
          presentation={presentation}
        />,
      );

      expect(screen.getByTestId(NOTES_TEST_ID).textContent).toBe(
        `task_1|workspace-a|${presentation}`,
      );
      expect(predicateContext).toMatchObject({
        taskId: "task_1",
        workspaceId: WORKSPACE_A,
        presentation,
      });
    },
  );

  it("publishes a transferred workspace to visibility and a qualifying component", () => {
    const visible = vi.fn(() => true);
    function Notes(props: { workspaceId: string }) {
      return <div data-testid={NOTES_TEST_ID}>{props.workspaceId}</div>;
    }
    pluginRegistry.forPlugin(PLUGIN_ID).registerTaskPanel({
      id: "notes",
      title: "Notes",
      Component: Notes,
      visible,
    });

    const view = render(
      <PluginTaskPanel
        pluginId={PLUGIN_ID}
        panelKey="notes"
        panelId="plugin:plugin-a:notes"
        presentation="desktop"
      />,
    );
    expect(screen.getByTestId(NOTES_TEST_ID).textContent).toBe(WORKSPACE_A);
    expect(visible).toHaveBeenLastCalledWith(expect.objectContaining({ workspaceId: WORKSPACE_A }));

    mockTaskOverview = { task_1: { workspaceId: WORKSPACE_B } };
    view.rerender(
      <PluginTaskPanel
        pluginId={PLUGIN_ID}
        panelKey="notes"
        panelId="plugin:plugin-a:notes"
        presentation="desktop"
      />,
    );

    expect(screen.getByTestId(NOTES_TEST_ID).textContent).toBe(WORKSPACE_B);
    expect(visible).toHaveBeenLastCalledWith(expect.objectContaining({ workspaceId: WORKSPACE_B }));
  });
});

describe("PluginTaskPanel predicate isolation", () => {
  it("keeps predicate mutations out of the component props", () => {
    function Notes(props: { taskId: string; workspaceId: string }) {
      return (
        <div data-testid={NOTES_TEST_ID}>
          {props.taskId}|{props.workspaceId}
        </div>
      );
    }
    pluginRegistry.forPlugin(PLUGIN_ID).registerTaskPanel({
      id: "notes",
      title: "Notes",
      Component: Notes,
      visible: (context) => {
        context.taskId = "mutated-task";
        context.workspaceId = "mutated-workspace";
        return true;
      },
    });

    render(
      <PluginTaskPanel
        pluginId={PLUGIN_ID}
        panelKey="notes"
        panelId="plugin:plugin-a:notes"
        presentation="desktop"
      />,
    );

    expect(screen.getByTestId(NOTES_TEST_ID).textContent).toBe(`task_1|${WORKSPACE_A}`);
  });
});

describe("PluginTaskPanel workspace fallback", () => {
  it("hides content when the predicate rejects the transferred workspace", () => {
    const visible = vi.fn((context: PluginTaskPanelContext) => context.workspaceId === WORKSPACE_A);
    function Notes() {
      return <div>workspace panel</div>;
    }
    pluginRegistry.forPlugin(PLUGIN_ID).registerTaskPanel({
      id: "notes",
      title: "Notes",
      Component: Notes,
      visible,
    });

    const view = render(
      <PluginTaskPanel
        pluginId={PLUGIN_ID}
        panelKey="notes"
        panelId="plugin:plugin-a:notes"
        presentation="desktop"
      />,
    );
    expect(screen.getByText(WORKSPACE_PANEL_TEXT)).not.toBeNull();

    mockTaskOverview = { task_1: { workspaceId: WORKSPACE_B } };
    view.rerender(
      <PluginTaskPanel
        pluginId={PLUGIN_ID}
        panelKey="notes"
        panelId="plugin:plugin-a:notes"
        presentation="desktop"
      />,
    );

    expect(screen.queryByText(WORKSPACE_PANEL_TEXT)).toBeNull();
    expect(screen.getByText(UNAVAILABLE_TEXT)).not.toBeNull();
    expect(visible).toHaveBeenLastCalledWith(expect.objectContaining({ workspaceId: WORKSPACE_B }));
  });

  it("falls back to the matching layout task while the overview is absent", () => {
    mockTaskOverview = {};
    function Notes(props: { workspaceId: string }) {
      return <div data-testid={NOTES_TEST_ID}>{props.workspaceId}</div>;
    }
    pluginRegistry
      .forPlugin(PLUGIN_ID)
      .registerTaskPanel({ id: "notes", title: "Notes", Component: Notes });

    render(
      <TaskPanelLayoutProvider taskId="task_1" workspaceId="workspace-layout">
        <PluginTaskPanel
          pluginId={PLUGIN_ID}
          panelKey="notes"
          panelId="plugin:plugin-a:notes"
          presentation="desktop"
        />
      </TaskPanelLayoutProvider>,
    );

    expect(screen.getByTestId(NOTES_TEST_ID).textContent).toBe("workspace-layout");
  });
});

describe("PluginTaskPanel workspace deferral", () => {
  it("defers when the layout names another task even with the selected task's overview", () => {
    const visible = vi.fn(() => true);
    function Notes() {
      return <div>workspace panel</div>;
    }
    pluginRegistry.forPlugin(PLUGIN_ID).registerTaskPanel({
      id: "notes",
      title: "Notes",
      Component: Notes,
      visible,
    });

    render(
      <TaskPanelLayoutProvider taskId="outgoing-task" workspaceId={WORKSPACE_B}>
        <PluginTaskPanel
          pluginId={PLUGIN_ID}
          panelKey="notes"
          panelId="plugin:plugin-a:notes"
          presentation="desktop"
        />
      </TaskPanelLayoutProvider>,
    );

    expect(visible).not.toHaveBeenCalled();
    expect(screen.queryByText(WORKSPACE_PANEL_TEXT)).toBeNull();
    expect(screen.getByText(UNAVAILABLE_TEXT)).not.toBeNull();
  });

  it("defers visibility and rendering while the task workspace is unknown", () => {
    mockTaskOverview = {};
    const visible = vi.fn(() => true);
    function Notes() {
      return <div>workspace panel</div>;
    }
    pluginRegistry.forPlugin(PLUGIN_ID).registerTaskPanel({
      id: "notes",
      title: "Notes",
      Component: Notes,
      visible,
    });

    render(
      <TaskPanelLayoutProvider taskId="another-task" workspaceId="workspace-layout">
        <PluginTaskPanel
          pluginId={PLUGIN_ID}
          panelKey="notes"
          panelId="plugin:plugin-a:notes"
          presentation="desktop"
        />
      </TaskPanelLayoutProvider>,
    );

    expect(visible).not.toHaveBeenCalled();
    expect(screen.queryByText(WORKSPACE_PANEL_TEXT)).toBeNull();
    expect(screen.getByText(UNAVAILABLE_TEXT)).not.toBeNull();
  });
});

describe("PluginTaskPanel lease", () => {
  it("revokes a panel navigation lease when visibility changes", () => {
    let visible = true;
    let openMessage: ((messageId: string) => { status: string }) | undefined;
    const onOpenMessage = vi.fn(() => ({ status: "accepted" as const }));
    function Notes(props: {
      conversation: { openMessage: (messageId: string) => { status: string } };
    }) {
      openMessage = props.conversation.openMessage;
      return <div>visible panel</div>;
    }
    pluginRegistry.forPlugin(PLUGIN_ID).registerTaskPanel({
      id: "notes",
      title: "Notes",
      Component: Notes,
      mobileEnabled: true,
      visible: () => visible,
    });

    const view = render(
      <PluginTaskPanel
        pluginId={PLUGIN_ID}
        panelKey="notes"
        panelId="plugin:plugin-a:notes"
        presentation="mobile"
        onOpenMessage={onOpenMessage}
      />,
    );
    const initialOpenMessage = openMessage;
    expect(initialOpenMessage?.("message-1").status).toBe("accepted");
    expect(onOpenMessage).toHaveBeenCalledWith("message-1");

    visible = false;
    view.rerender(
      <PluginTaskPanel
        pluginId={PLUGIN_ID}
        panelKey="notes"
        panelId="plugin:plugin-a:notes"
        presentation="mobile"
        onOpenMessage={onOpenMessage}
      />,
    );

    expect(screen.getByText(UNAVAILABLE_TEXT)).not.toBeNull();
    expect(initialOpenMessage?.("message-2").status).toBe("unavailable");
    expect(onOpenMessage).toHaveBeenCalledTimes(1);
  });
});
