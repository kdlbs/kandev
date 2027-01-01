import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { StateProvider } from "@/components/state-provider";
import { pluginRegistry } from "@/lib/plugins/registry";
import { defaultFeatureFlags } from "@/lib/state/slices/features/types";
import { resolveSpaRoute, SpaRoutes } from "./spa-routes";

const loading = vi.hoisted(() => vi.fn(() => false));
vi.mock("@/lib/plugins/use-plugin-task-creation-context", () => ({
  usePluginTaskCreationContextLoading: loading,
}));
vi.mock("./task-detail-route", () => ({ TaskDetailRoute: () => <div>Task detail</div> }));

const PLUGIN_ID = "plugin-a";
const PLUGIN_PATH = "/plugins/hello";

function cleanupPlugins(...pluginIds: string[]) {
  pluginIds.forEach((id) => pluginRegistry.unregisterPlugin(id));
}

describe("resolveSpaRoute — plugin fallthrough", () => {
  afterEach(() => cleanupPlugins(PLUGIN_ID));

  it("falls back to the kanban route when no plugin owns the path", () => {
    expect(resolveSpaRoute("/plugins/hello", new URLSearchParams())).toEqual({
      kind: "kanban",
      workspaceId: undefined,
      workflowId: undefined,
      taskId: undefined,
      sessionId: undefined,
    });
  });

  // @covers AC-UI-WORKSPACE-APPS-001.1
  it("carries explicit board hints through the unknown-path fallback", () => {
    const query = new URLSearchParams(
      "workspaceId=ws%2F1&workflowId=wf&taskId=task&sessionId=session",
    );
    expect(resolveSpaRoute(PLUGIN_PATH, query)).toEqual({
      kind: "kanban",
      workspaceId: "ws/1",
      workflowId: "wf",
      taskId: "task",
      sessionId: "session",
    });
  });

  it("resolves to the plugin route once a plugin registers the path", () => {
    function HelloPage() {
      return null;
    }
    pluginRegistry.forPlugin(PLUGIN_ID).registerRoute(PLUGIN_PATH, HelloPage);

    expect(resolveSpaRoute(PLUGIN_PATH, new URLSearchParams())).toEqual({
      kind: "plugin",
      path: PLUGIN_PATH,
    });
  });

  it("does not shadow a first-class static route with the same-looking plugin path", () => {
    function TasksOverride() {
      return null;
    }
    pluginRegistry.forPlugin(PLUGIN_ID).registerRoute("/tasks", TasksOverride);

    expect(resolveSpaRoute("/tasks", new URLSearchParams())).toEqual({ kind: "tasks" });
  });

  it("resolves and decodes card page ids before plugin routes", () => {
    function PluginPage() {
      return null;
    }
    pluginRegistry.forPlugin(PLUGIN_ID).registerRoute("/pages/chat%2Fboard", PluginPage);

    const resolve = (workbenchEnabled: boolean) =>
      resolveSpaRoute("/pages/chat%2Fboard", new URLSearchParams(), { workbenchEnabled });
    expect(resolve(true)).toEqual({ kind: "chatCardPage", id: "chat/board" });
    expect(resolve(false)).toEqual({ kind: "plugin", path: "/pages/chat%2Fboard" });
  });
});

describe("SpaRoutes — plugin route rendering", () => {
  afterEach(() => {
    cleanup();
    loading.mockReset();
    cleanupPlugins(PLUGIN_ID);
    window.history.pushState({}, "", "/");
  });

  it("loads creation metadata for task plugin slots without blocking the task", () => {
    window.history.pushState({}, "", "/t/task-1");
    loading.mockReturnValue(true);
    render(
      <StateProvider initialState={{ features: { ...defaultFeatureFlags, workbench: true } }}>
        <SpaRoutes />
      </StateProvider>,
    );
    expect(screen.getByText("Task detail")).toBeTruthy();
    expect(loading).toHaveBeenCalled();
  });

  it("gates first entry but preserves typed plugin input during workflow refresh", () => {
    pluginRegistry
      .forPlugin(PLUGIN_ID)
      .registerRoute(PLUGIN_PATH, () => <input aria-label="Draft" />);
    window.history.pushState({}, "", PLUGIN_PATH);
    const page = () => (
      <StateProvider initialState={{ features: { ...defaultFeatureFlags, workbench: true } }}>
        <SpaRoutes />
      </StateProvider>
    );
    loading.mockReturnValue(true);
    const view = render(page());
    expect(screen.queryByLabelText("Draft")).toBeNull();
    loading.mockReturnValue(false);
    view.rerender(page());
    fireEvent.change(screen.getByLabelText("Draft"), { target: { value: "work in progress" } });
    loading.mockReturnValue(true);
    view.rerender(page());
    loading.mockReturnValue(false);
    view.rerender(page());
    expect(screen.getByDisplayValue("work in progress")).toBeTruthy();
  });

  it("renders the registered plugin component inside the app shell for a matching path", () => {
    function HelloPage() {
      return <div data-testid="plugin-hello-page">Hello from plugin</div>;
    }
    pluginRegistry.forPlugin(PLUGIN_ID).registerRoute(PLUGIN_PATH, HelloPage);
    window.history.pushState({}, "", PLUGIN_PATH);

    render(
      <StateProvider initialState={{ features: { ...defaultFeatureFlags, workbench: true } }}>
        <SpaRoutes />
      </StateProvider>,
    );

    expect(screen.getByTestId("plugin-hello-page")).not.toBeNull();
  });

  it("wraps a plugin route in the kandev title bar by default", () => {
    function HelloPage() {
      return <div data-testid="plugin-hello-page" />;
    }
    pluginRegistry.forPlugin(PLUGIN_ID, "Hello Plugin").registerRoute(PLUGIN_PATH, HelloPage);
    window.history.pushState({}, "", PLUGIN_PATH);

    render(
      <StateProvider initialState={{ features: { ...defaultFeatureFlags, workbench: true } }}>
        <SpaRoutes />
      </StateProvider>,
    );

    expect(screen.getByRole("banner")).not.toBeNull();
    expect(screen.getByText("Hello Plugin")).not.toBeNull();
    expect(screen.getByTestId("plugin-hello-page")).not.toBeNull();
  });

  it("renders the route full-bleed when it opts out via topbar: false", () => {
    function HelloPage() {
      return <div data-testid="plugin-hello-page" />;
    }
    pluginRegistry
      .forPlugin(PLUGIN_ID, "Hello Plugin")
      .registerRoute(PLUGIN_PATH, HelloPage, { topbar: false });
    window.history.pushState({}, "", PLUGIN_PATH);

    render(
      <StateProvider initialState={{ features: { ...defaultFeatureFlags, workbench: true } }}>
        <SpaRoutes />
      </StateProvider>,
    );

    expect(screen.queryByRole("banner")).toBeNull();
    expect(screen.getByTestId("plugin-hello-page")).not.toBeNull();
  });

  it("renders a fallback instead of white-screening when the plugin route component throws", () => {
    const errorSpy = vi.spyOn(console, "error").mockImplementation(() => undefined);
    function ThrowingPage(): never {
      throw new Error("boom");
    }
    pluginRegistry.forPlugin(PLUGIN_ID).registerRoute(PLUGIN_PATH, ThrowingPage);
    window.history.pushState({}, "", PLUGIN_PATH);

    render(
      <StateProvider initialState={{ features: { ...defaultFeatureFlags, workbench: true } }}>
        <SpaRoutes />
      </StateProvider>,
    );

    expect(screen.getByText(/this plugin page failed to load/i)).not.toBeNull();
    errorSpy.mockRestore();
  });
});

describe("SpaRoutes — Workbench-off plugin route", () => {
  afterEach(() => {
    cleanup();
    loading.mockReset();
    cleanupPlugins(PLUGIN_ID);
    window.history.pushState({}, "", "/");
  });

  it("does not wait for workbench creation metadata", () => {
    pluginRegistry
      .forPlugin(PLUGIN_ID)
      .registerRoute(PLUGIN_PATH, () => <input aria-label="Draft" />);
    window.history.pushState({}, "", PLUGIN_PATH);
    loading.mockReturnValue(true);

    render(
      <StateProvider initialState={{ features: { ...defaultFeatureFlags, workbench: false } }}>
        <SpaRoutes />
      </StateProvider>,
    );

    expect(screen.getByLabelText("Draft")).toBeTruthy();
  });
});
