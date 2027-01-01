import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, render } from "@testing-library/react";
import { PluginBootBridge } from "./plugin-boot-bridge";

const mocks = vi.hoisted(() => ({
  state: {
    features: { workbench: false },
    connection: { status: "connected" },
    auth: { mode: "enabled", authenticated: true, user: { id: "alice" } },
  },
  store: {},
  client: { on: vi.fn() },
  startUI: vi.fn(),
  stopUI: vi.fn(),
  refreshUI: vi.fn(),
}));

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: typeof mocks.state) => unknown) => selector(mocks.state),
  useAppStoreApi: () => mocks.store,
}));
vi.mock("@/hooks/domains/features/use-feature", () => ({
  useFeature: (name: "workbench") => mocks.state.features[name],
}));
vi.mock("@/hooks/domains/auth/use-is-admin", () => ({ useIsAdmin: () => true }));
vi.mock("@/lib/ws/connection", () => ({ useWebSocketClient: () => mocks.client }));
vi.mock("@/lib/sidebar/sidebar-task-page-cache", () => ({ sidebarTaskPageScope: () => "scope" }));
vi.mock("./ui-only", () => ({
  startUI: mocks.startUI,
  stopUI: mocks.stopUI,
  refreshUI: mocks.refreshUI,
}));
vi.mock("./host-api", () => ({ buildHostApi: vi.fn() }));
vi.mock("./boot", () => ({ bootPlugins: vi.fn() }));
vi.mock("./chat-card-bridge", () => ({ ChatCardBridge: () => null }));
vi.mock("./sidebar-grouping-catalog", () => ({
  reconcileSidebarGroupingCatalogScope: vi.fn(),
  refreshSidebarGroupingCatalog: vi.fn(),
}));
vi.mock("./registry", () => ({ pluginRegistry: { invalidateSidebarGroupings: vi.fn() } }));

beforeEach(() => {
  mocks.state.features.workbench = false;
  mocks.state.connection.status = "connected";
  mocks.state.auth.authenticated = true;
});

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe("PluginBootBridge UI-only lifecycle", () => {
  it("does not start UI-only inventory while workbench is off", () => {
    render(<PluginBootBridge />);

    expect(mocks.startUI).not.toHaveBeenCalled();
  });

  it("starts UI-only inventory while workbench is on", () => {
    mocks.state.features.workbench = true;

    render(<PluginBootBridge />);

    expect(mocks.startUI).toHaveBeenCalledOnce();
  });
});
