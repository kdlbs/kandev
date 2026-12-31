import { cleanup, render } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ChatCardBridge } from "./chat-card-bridge";

const bridge = vi.hoisted(() => ({
  state: {
    auth: { mode: "enabled", authenticated: true, user: { id: "account-a" } },
    workspaces: { activeId: "workspace-a" },
    connection: { status: "connected" },
  },
  store: {},
  client: {},
  setConnected: vi.fn(),
  start: vi.fn(() => vi.fn()),
  stop: vi.fn(),
}));

vi.mock("@/components/state-provider", () => ({
  useAppStoreApi: () => bridge.store,
  useAppStore: (selector: (value: typeof bridge.state) => unknown) => selector(bridge.state),
}));
vi.mock("@/lib/ws/connection", () => ({ useWebSocketClient: () => bridge.client }));
vi.mock("./chat-card", () => ({
  setChatCardConnected: bridge.setConnected,
  startChatCard: bridge.start,
  stopChatCard: bridge.stop,
  useChatCard: () => ({ cards: [], workspaceId: "workspace-a" }),
}));
vi.mock("./chat-card-page-nav", () => ({ updateChatCardPageNav: vi.fn() }));

function renderBridge() {
  return render(<ChatCardBridge />);
}

beforeEach(() => {
  bridge.state.auth.user.id = "account-a";
  bridge.state.workspaces.activeId = "workspace-a";
  bridge.state.connection.status = "connected";
  vi.clearAllMocks();
});

afterEach(cleanup);

describe("ChatCardBridge connection lifecycle", () => {
  it("reapplies the connected state after starting a different workspace", () => {
    const view = renderBridge();
    expect(bridge.setConnected).toHaveBeenNthCalledWith(1, true);

    bridge.state.workspaces.activeId = "workspace-b";
    view.rerender(<ChatCardBridge />);

    expect(bridge.start).toHaveBeenCalledTimes(2);
    expect(bridge.setConnected).toHaveBeenNthCalledWith(2, true);
  });

  it("reapplies the connected state after starting a different account", () => {
    const view = renderBridge();
    expect(bridge.setConnected).toHaveBeenNthCalledWith(1, true);

    bridge.state.auth.user.id = "account-b";
    view.rerender(<ChatCardBridge />);

    expect(bridge.start).toHaveBeenCalledTimes(2);
    expect(bridge.setConnected).toHaveBeenNthCalledWith(2, true);
  });
});
