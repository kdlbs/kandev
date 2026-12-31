import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { CENTER_GROUP } from "@/lib/state/layout-manager";
import { useDockviewStore } from "@/lib/state/dockview-store";
import { makeApi } from "@/lib/state/dockview-panel-actions.test-utils";
import { OpenAgentProvider, useOpenAgent, type OpenAgentTarget } from "./open-agent";

type HarnessWindow = Window & { __openAgent?: (target: OpenAgentTarget) => void };

vi.mock("./agent-detail-panel", () => ({
  AgentDetailPanel: ({
    callId,
    title,
    variant,
    onBack,
    onClose,
  }: {
    callId: string;
    title?: string;
    variant?: string;
    onBack?: () => void;
    onClose?: () => void;
  }) => (
    <div data-testid={`agent-detail-${callId}`} data-variant={variant}>
      <span>{title}</span>
      <button type="button" onClick={onBack}>
        Back
      </button>
      <button type="button" onClick={onClose}>
        Close
      </button>
    </div>
  ),
}));

const SESSION_ID = "session-1";
const ROOT_TITLE = "Root agent";
const NESTED_TITLE = "Nested agent";
const ORIGIN_ROW = "origin-row";
const SUBAGENT_DRAWER = "subagent-drawer";
const ROOT_DETAIL = "agent-detail-call-root";
const NESTED_DETAIL = "agent-detail-call-nested";

const ROOT_TARGET: OpenAgentTarget = {
  sessionId: SESSION_ID,
  callId: "call-root",
  title: ROOT_TITLE,
};

const NESTED_TARGET: OpenAgentTarget = {
  sessionId: SESSION_ID,
  callId: "call-nested",
  title: NESTED_TITLE,
};

function installViewport(width: number, pointer: "fine" | "coarse") {
  Object.defineProperty(window, "innerWidth", { configurable: true, value: width });
  Object.defineProperty(window, "innerHeight", { configurable: true, value: 900 });
  Object.defineProperty(navigator, "maxTouchPoints", {
    configurable: true,
    value: pointer === "coarse" ? 1 : 0,
  });
  window.matchMedia = vi.fn((query: string) => {
    const minWidth = query.match(/min-width:\s*(\d+)px/);
    const maxWidth = query.match(/max-width:\s*(\d+)px/);
    const matches =
      (query.includes("pointer: fine") && pointer === "fine") ||
      (query.includes("hover: hover") && pointer === "fine") ||
      (minWidth ? width >= Number(minWidth[1]) : false) ||
      (maxWidth ? width <= Number(maxWidth[1]) : false);
    return {
      media: query,
      matches,
      onchange: null,
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
      addListener: vi.fn(),
      removeListener: vi.fn(),
      dispatchEvent: vi.fn(),
    } as unknown as MediaQueryList;
  });
}

function Harness() {
  return (
    <OpenAgentProvider>
      <HarnessControls />
    </OpenAgentProvider>
  );
}

function HarnessControls() {
  const open = useOpenAgent();
  return (
    <>
      <button
        type="button"
        data-testid={ORIGIN_ROW}
        onClick={(event) => open(ROOT_TARGET, event.currentTarget)}
      >
        Origin row
      </button>
      <ExposeOpen />
    </>
  );
}

function ExposeOpen() {
  const open = useOpenAgent();
  (window as HarnessWindow).__openAgent = open;
  return null;
}

beforeEach(() => {
  installViewport(1280, "fine");
  useDockviewStore.setState({ api: null });
});

afterEach(() => {
  cleanup();
  delete (window as HarnessWindow).__openAgent;
  useDockviewStore.setState({ api: null });
  vi.restoreAllMocks();
});

describe("useOpenAgent desktop", () => {
  it("opens one Dockview tab and focuses it when opened twice", () => {
    const api = makeApi();
    useDockviewStore.setState({ api, centerGroupId: CENTER_GROUP });
    render(<Harness />);

    fireEvent.click(screen.getByTestId(ORIGIN_ROW));
    fireEvent.click(screen.getByTestId(ORIGIN_ROW));

    expect(api.panels).toHaveLength(1);
    expect(api.getPanel(`subagent:${SESSION_ID}:call-root`)).toMatchObject({
      id: `subagent:${SESSION_ID}:call-root`,
      api: { component: "subagent" },
      title: ROOT_TITLE,
      params: { sessionId: SESSION_ID, callId: "call-root", title: ROOT_TITLE },
      isActive: true,
    });
    expect(screen.queryByTestId(SUBAGENT_DRAWER)).toBeNull();
  });

  it("opens the drawer when the chat has no Dockview workspace", async () => {
    render(
      <OpenAgentProvider dockviewHosted={false}>
        <HarnessControls />
      </OpenAgentProvider>,
    );
    fireEvent.click(screen.getByTestId(ORIGIN_ROW));
    expect(await screen.findByTestId(ROOT_DETAIL)).toBeTruthy();
  });

  it("opens the desktop tab without a surrounding provider", () => {
    const api = makeApi();
    useDockviewStore.setState({ api, centerGroupId: CENTER_GROUP });
    render(<HarnessControls />);

    fireEvent.click(screen.getByTestId(ORIGIN_ROW));

    expect(api.getPanel(`subagent:${SESSION_ID}:call-root`)).toMatchObject({
      api: { component: "subagent" },
      title: ROOT_TITLE,
    });
  });
});

describe("useOpenAgent phone drawer stack", () => {
  beforeEach(() => {
    installViewport(390, "coarse");
  });

  it("pushes nested agents, pops with Back, and returns focus when the first one closes", async () => {
    render(<Harness />);
    const origin = screen.getByTestId(ORIGIN_ROW);

    fireEvent.click(origin);
    expect(await screen.findByTestId(ROOT_DETAIL)).toBeTruthy();
    const drawer = screen.getByTestId(SUBAGENT_DRAWER);
    expect(drawer.className).toContain("h-dvh");
    expect(drawer.style.maxHeight).toBe("100dvh");

    act(() => (window as HarnessWindow).__openAgent?.(NESTED_TARGET));
    expect(await screen.findByTestId(NESTED_DETAIL)).toBeTruthy();
    expect(screen.queryByTestId(ROOT_DETAIL)).toBeNull();

    fireEvent.click(screen.getByRole("button", { name: "Back" }));
    expect(await screen.findByTestId(ROOT_DETAIL)).toBeTruthy();
    expect(screen.queryByTestId(NESTED_DETAIL)).toBeNull();

    fireEvent.click(screen.getByRole("button", { name: "Back" }));
    await waitFor(() => expect(screen.queryByTestId(SUBAGENT_DRAWER)).toBeNull());
    await waitFor(() => expect(document.activeElement).toBe(origin));
  });

  it("closes the whole drawer with Close and returns focus to the origin", async () => {
    render(<Harness />);
    const origin = screen.getByTestId(ORIGIN_ROW);

    fireEvent.click(origin);
    expect(await screen.findByTestId(ROOT_DETAIL)).toBeTruthy();
    act(() => (window as HarnessWindow).__openAgent?.(NESTED_TARGET));
    expect(await screen.findByTestId(NESTED_DETAIL)).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: "Close" }));
    await waitFor(() => expect(screen.queryByTestId(SUBAGENT_DRAWER)).toBeNull());
    await waitFor(() => expect(document.activeElement).toBe(origin));
  });
});
