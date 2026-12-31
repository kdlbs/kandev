import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const mockAppState = vi.hoisted(() => ({
  status: { enabled: false, issueSeverity: "none", openStatusDrawer: () => {} },
  taskOverview: {
    byId: { "task-1": { workspaceId: "workspace-1" } } as Record<string, { workspaceId?: string }>,
  },
}));

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: Record<string, unknown>) => unknown) => selector(mockAppState),
}));

vi.mock("@/components/app-status-bar/app-status-surface-provider", () => ({
  useAppStatusDrawer: () => mockAppState.status,
}));

import { pluginRegistry } from "@/lib/plugins/registry";
import type { Canvas } from "@/lib/api/domains/canvas-api";
import type { PluginTaskPanelContext } from "@/lib/plugins/types";
import { MobileTaskViewSwitcher } from "./mobile-task-view-switcher";
import { PortForwardingVisibilityContextProvider } from "../port-forwarding-visibility-provider";

const PLUGIN_A = "plugin-a";
const PLUGIN_B = "plugin-b";
const WORKSPACE_ID = "workspace-1";

beforeEach(() => {
  mockAppState.status = { enabled: false, issueSeverity: "none", openStatusDrawer: vi.fn() };
  mockAppState.taskOverview.byId = { "task-1": { workspaceId: WORKSPACE_ID } };
});

afterEach(() => {
  cleanup();
  pluginRegistry.unregisterPlugin(PLUGIN_A);
  pluginRegistry.unregisterPlugin(PLUGIN_B);
});

function openViews() {
  fireEvent.click(screen.getByRole("button", { name: "Views" }));
}

describe("MobileTaskViewSwitcher", () => {
  it("offers a touch-sized review route for linked merge requests", () => {
    const onPanelChange = vi.fn();
    render(
      <MobileTaskViewSwitcher
        taskId={null}
        activePanel="chat"
        onPanelChange={onPanelChange}
        hasReview
      />,
    );

    openViews();
    const review = screen.getByRole("button", { name: "Review" });
    expect(review.className).toContain("min-h-11");
    fireEvent.click(review);
    expect(onPanelChange).toHaveBeenCalledWith("review");
  });

  it("does not consume navigation space without a linked merge request", () => {
    render(<MobileTaskViewSwitcher taskId={null} activePanel="chat" onPanelChange={vi.fn()} />);
    openViews();
    expect(screen.queryByRole("button", { name: "Review" })).toBeNull();
  });

  it("opens Status as an action without changing the selected mobile panel", async () => {
    const onPanelChange = vi.fn();
    const onOpenStatus = vi.fn();
    mockAppState.status = { enabled: true, issueSeverity: "none", openStatusDrawer: onOpenStatus };

    render(
      <MobileTaskViewSwitcher taskId={null} activePanel="chat" onPanelChange={onPanelChange} />,
    );

    openViews();
    fireEvent.click(screen.getByRole("button", { name: "Status" }));

    await waitFor(() => expect(onOpenStatus).toHaveBeenCalledOnce());
    expect(onPanelChange).not.toHaveBeenCalled();
  });

  it("describes an active connectivity warning on Views and Status", () => {
    mockAppState.status = { enabled: true, issueSeverity: "lost", openStatusDrawer: vi.fn() };
    render(<MobileTaskViewSwitcher taskId={null} activePanel="chat" onPanelChange={vi.fn()} />);

    expect(
      screen.getByRole("button", { name: "Views" }).getAttribute("data-connection-severity"),
    ).toBe("lost");
    openViews();
    const status = screen.getByRole("button", { name: "Status" });
    expect(status.getAttribute("aria-description")).toContain("Connection lost");
  });

  it("does not reserve navigation space when Status is disabled", () => {
    render(<MobileTaskViewSwitcher taskId={null} activePanel="chat" onPanelChange={vi.fn()} />);

    openViews();
    expect(screen.queryByRole("button", { name: "Status" })).toBeNull();
  });
});

describe("MobileTaskViewSwitcher plugin panels", () => {
  it("groups multiple mobile plugin panels behind Views", () => {
    function Notes() {
      return null;
    }
    pluginRegistry
      .forPlugin(PLUGIN_A)
      .registerTaskPanel({ id: "notes", title: "Notes", Component: Notes, mobileEnabled: true });
    pluginRegistry
      .forPlugin(PLUGIN_B)
      .registerTaskPanel({ id: "notes", title: "Notes", Component: Notes, mobileEnabled: true });
    const onPanelChange = vi.fn();

    render(
      <MobileTaskViewSwitcher activePanel="chat" taskId="task-1" onPanelChange={onPanelChange} />,
    );

    expect(screen.getAllByRole("button", { name: "Views" })).toHaveLength(1);
    expect(screen.queryAllByRole("button", { name: "Notes" })).toHaveLength(0);

    openViews();

    const options = screen.getAllByTestId(/^mobile-plugin-panel-option-/);
    expect(options).toHaveLength(2);
    expect(options[0]?.className).toContain("min-h-11");
    expect(options[1]?.className).toContain("min-h-11");

    fireEvent.click(options[1]!);
    expect(onPanelChange).toHaveBeenLastCalledWith("plugin:plugin-b:notes");
    expect(screen.getByTestId("mobile-task-views-trigger").getAttribute("aria-expanded")).toBe(
      "false",
    );
  });

  it("keeps the grouped Panels action active for a selected plugin panel", () => {
    function Notes() {
      return null;
    }
    pluginRegistry
      .forPlugin(PLUGIN_A)
      .registerTaskPanel({ id: "notes", title: "Notes", Component: Notes, mobileEnabled: true });

    render(
      <MobileTaskViewSwitcher
        activePanel="plugin:plugin-a:notes"
        taskId="task-1"
        onPanelChange={vi.fn()}
      />,
    );

    openViews();
    expect(
      screen.getByTestId("mobile-plugin-panel-option-plugin-a-notes").getAttribute("aria-current"),
    ).toBe("true");
  });

  it("does not evaluate task-panel visibility without a task", () => {
    function Notes() {
      return null;
    }
    const visible = vi.fn(() => true);
    pluginRegistry.forPlugin(PLUGIN_A).registerTaskPanel({
      id: "notes",
      title: "Notes",
      Component: Notes,
      mobileEnabled: true,
      visible,
    });

    render(<MobileTaskViewSwitcher taskId={null} activePanel="chat" onPanelChange={vi.fn()} />);

    expect(visible).not.toHaveBeenCalled();
    openViews();
    expect(screen.queryByTestId(`mobile-plugin-panel-option-${PLUGIN_A}-notes`)).toBeNull();
  });
});

describe("MobileTaskViewSwitcher plugin workspace", () => {
  it("filters plugin panels with the displayed task workspace", () => {
    function Notes() {
      return null;
    }
    const visible = vi.fn(
      (context: PluginTaskPanelContext) => context.workspaceId === WORKSPACE_ID,
    );
    pluginRegistry.forPlugin(PLUGIN_A).registerTaskPanel({
      id: "notes",
      title: "Notes",
      Component: Notes,
      mobileEnabled: true,
      visible,
    });

    render(<MobileTaskViewSwitcher activePanel="chat" taskId="task-1" onPanelChange={vi.fn()} />);

    openViews();
    expect(visible).toHaveBeenCalledWith(
      expect.objectContaining({
        taskId: "task-1",
        workspaceId: WORKSPACE_ID,
        presentation: "mobile",
      }),
    );
    expect(screen.getByTestId(`mobile-plugin-panel-option-${PLUGIN_A}-notes`)).toBeTruthy();
  });

  it("omits a plugin panel whose predicate rejects the task workspace", () => {
    function Notes() {
      return null;
    }
    pluginRegistry.forPlugin(PLUGIN_A).registerTaskPanel({
      id: "notes",
      title: "Notes",
      Component: Notes,
      mobileEnabled: true,
      visible: (context: PluginTaskPanelContext) => context.workspaceId === "workspace-2",
    });

    render(
      <MobileTaskViewSwitcher
        activePanel="chat"
        taskId="task-1"
        taskCanvases={[]}
        onPanelChange={vi.fn()}
      />,
    );

    openViews();
    expect(screen.queryByTestId(`mobile-plugin-panel-option-${PLUGIN_A}-notes`)).toBeNull();
  });

  it("does not evaluate plugin visibility while the task workspace is unknown", () => {
    mockAppState.taskOverview.byId = {};
    function Notes() {
      return null;
    }
    const visible = vi.fn(() => true);
    pluginRegistry.forPlugin(PLUGIN_A).registerTaskPanel({
      id: "notes",
      title: "Notes",
      Component: Notes,
      mobileEnabled: true,
      visible,
    });

    render(<MobileTaskViewSwitcher activePanel="chat" taskId="task-1" onPanelChange={vi.fn()} />);

    expect(visible).not.toHaveBeenCalled();
    openViews();
    expect(screen.queryByTestId(`mobile-plugin-panel-option-${PLUGIN_A}-notes`)).toBeNull();
  });
});

describe("MobileTaskViewSwitcher panel picker", () => {
  // @covers AC-UI-PORT-FORWARDING-DISCOVERY-001.2, .3, .9
  it.each([false, true])(
    "opens ports without toggling shortcut preference (enabled=%s)",
    (enabled) => {
      const setDialogOpen = vi.fn();
      const togglePortForwarding = vi.fn();
      const onPanelChange = vi.fn();
      render(
        <PortForwardingVisibilityContextProvider
          value={{
            enabled,
            canToggle: true,
            isUpdating: false,
            dialogOpen: false,
            setDialogOpen,
            togglePortForwarding,
          }}
        >
          <MobileTaskViewSwitcher
            taskId="task-1"
            sessionId="session-1"
            activePanel="chat"
            onPanelChange={onPanelChange}
          />
        </PortForwardingVisibilityContextProvider>,
      );
      expect(screen.queryByRole("button", { name: "Views" })).not.toBeNull();
      openViews();
      fireEvent.click(screen.getByRole("button", { name: "Port Forwarding" }));
      expect(setDialogOpen).toHaveBeenCalledWith(true);
      expect(togglePortForwarding).not.toHaveBeenCalled();
      expect(onPanelChange).not.toHaveBeenCalled();
    },
  );

  it.each([
    {
      canToggle: false,
      isUpdating: false,
      description:
        "Port forwarding requires an active, unarchived task session with a ready runtime.",
    },
    { canToggle: true, isUpdating: true, description: "Saving..." },
  ])("explains disabled management ($description)", ({ canToggle, isUpdating, description }) => {
    const setDialogOpen = vi.fn();
    render(
      <PortForwardingVisibilityContextProvider
        value={{
          enabled: false,
          canToggle,
          isUpdating,
          dialogOpen: false,
          setDialogOpen,
          togglePortForwarding: vi.fn(),
        }}
      >
        <MobileTaskViewSwitcher taskId="task-1" activePanel="chat" onPanelChange={vi.fn()} />
      </PortForwardingVisibilityContextProvider>,
    );
    openViews();
    const action = screen.getByRole("button", { name: "Port Forwarding" });
    expect((action as HTMLButtonElement).disabled).toBe(true);
    const descriptionId = action.getAttribute("aria-describedby")!;
    expect(document.getElementById(descriptionId)?.textContent).toBe(description);
    fireEvent.click(action);
    expect(setDialogOpen).not.toHaveBeenCalled();
  });
});

describe("MobileTaskViewSwitcher canvas picker", () => {
  it("offers applicable task canvases in the native picker", () => {
    const onOpenCanvas = vi.fn();
    const taskCanvas: Canvas = {
      id: "canvas-1",
      plugin_instance_id: "instance-1",
      plugin_id: "plugin-1",
      workspace_id: WORKSPACE_ID,
      task_id: "task-1",
      scope_kind: "task",
      title: "Release board",
      status: "active",
      active_release_id: "release-1",
      active_release_status: "valid",
    };

    render(
      <MobileTaskViewSwitcher
        taskId={null}
        activePanel="chat"
        onPanelChange={vi.fn()}
        taskCanvases={[taskCanvas]}
        onOpenCanvas={onOpenCanvas}
      />,
    );

    openViews();
    const option = screen.getByTestId("mobile-canvas-option-canvas-1");
    expect(option.className).toContain("min-h-11");
    fireEvent.click(option);

    expect(onOpenCanvas).toHaveBeenCalledWith("canvas-1");
  });
});

describe("MobileTaskViewSwitcher background work", () => {
  it("opens Background Work without plugins or canvases", () => {
    const onPanelChange = vi.fn();
    render(
      <MobileTaskViewSwitcher
        taskId="task-1"
        sessionId="session-1"
        sessionKind="managed"
        activePanel="chat"
        onPanelChange={onPanelChange}
      />,
    );

    openViews();
    fireEvent.click(screen.getByTestId("mobile-background-work-open"));

    expect(onPanelChange).toHaveBeenCalledWith("background-work");
    expect(screen.getByTestId("mobile-task-views-trigger").getAttribute("aria-expanded")).toBe(
      "false",
    );
  });

  it("keeps the Panels entry active while inspecting background work", () => {
    render(
      <MobileTaskViewSwitcher
        taskId="task-1"
        sessionId="session-1"
        sessionKind="managed"
        activePanel="background-work"
        onPanelChange={vi.fn()}
      />,
    );

    openViews();
    expect(screen.getByTestId("mobile-background-work-open").getAttribute("aria-current")).toBe(
      "true",
    );
  });

  it("opens Agents without plugins or canvases for a managed session", () => {
    const onPanelChange = vi.fn();
    render(
      <MobileTaskViewSwitcher
        taskId="task-1"
        sessionId="session-1"
        sessionKind="managed"
        activePanel="chat"
        onPanelChange={onPanelChange}
      />,
    );

    openViews();
    fireEvent.click(screen.getByTestId("mobile-agents-open"));

    expect(onPanelChange).toHaveBeenCalledWith("agents");
    expect(screen.getByTestId("mobile-task-views-trigger").getAttribute("aria-expanded")).toBe(
      "false",
    );
  });

  it("does not offer Agents for a passthrough session", () => {
    render(
      <MobileTaskViewSwitcher
        taskId="task-1"
        sessionId="session-1"
        sessionKind="passthrough"
        activePanel="chat"
        onPanelChange={vi.fn()}
      />,
    );

    openViews();
    expect(screen.queryByTestId("mobile-agents-open")).toBeNull();
  });

  it("does not offer Background Work for a passthrough session", () => {
    const taskCanvas: Canvas = {
      id: "canvas-passthrough",
      plugin_instance_id: "instance-1",
      plugin_id: "plugin-1",
      workspace_id: WORKSPACE_ID,
      task_id: "task-1",
      scope_kind: "task",
      title: "Release board",
      status: "active",
      active_release_id: "release-1",
      active_release_status: "valid",
    };
    const onOpenCanvas = vi.fn();
    render(
      <MobileTaskViewSwitcher
        taskId="task-1"
        sessionId="session-1"
        sessionKind="passthrough"
        activePanel="chat"
        onPanelChange={vi.fn()}
        taskCanvases={[taskCanvas]}
        onOpenCanvas={onOpenCanvas}
      />,
    );

    openViews();
    expect(screen.queryByTestId("mobile-background-work-open")).toBeNull();
    fireEvent.click(screen.getByTestId("mobile-canvas-option-canvas-passthrough"));
    expect(onOpenCanvas).toHaveBeenCalledWith("canvas-passthrough");
  });
});
