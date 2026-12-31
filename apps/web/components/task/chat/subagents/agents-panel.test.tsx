import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { StateProvider, useAppStoreApi } from "@/components/state-provider";
import { defaultState } from "@/lib/state/default-state";
import type { StoreApi } from "zustand";
import type { AppState } from "@/lib/state/store";
import type { AgentView } from "@/lib/subagents/subagent-views";
import type { Message } from "@/lib/types/http";
import { AgentsPanel } from "./agents-panel";

const SESSION_A = "session-a";
const SESSION_B = "session-b";
const AGENTS_PANEL_LIST_ID = "agents-panel-list";
const ROOT_TITLE = "Review auth changes";
const CHILD_TITLE = "Verify expiry path";
const FAILED_TITLE = "Check migrations";

const mocks = vi.hoisted(() => ({
  result: {
    agents: [] as AgentView[],
    counts: { running: 0, failed: 0 },
    isInitialLoading: false,
    loadError: false,
    reload: vi.fn(),
  },
  calls: [] as Array<[string | null, { detailActive?: boolean } | undefined]>,
  openAgent: vi.fn(),
}));

vi.mock("@/hooks/domains/session/use-subagents", () => ({
  useSubagents: (sessionId: string | null, options?: { detailActive?: boolean }) => {
    mocks.calls.push([sessionId, options]);
    return mocks.result;
  },
}));

vi.mock("./open-agent", () => ({
  useOpenAgent: () => mocks.openAgent,
}));

function agent(id: string, overrides: Partial<AgentView> = {}): AgentView {
  return {
    id,
    title: id,
    state: "running",
    hasDetails: true,
    depth: 0,
    ...overrides,
  };
}

function setSubagents(overrides: Partial<typeof mocks.result> & { agents?: AgentView[] } = {}) {
  mocks.result = {
    agents: overrides.agents ?? [],
    counts: overrides.counts ?? { running: 0, failed: 0 },
    isInitialLoading: overrides.isInitialLoading ?? false,
    loadError: overrides.loadError ?? false,
    reload: overrides.reload ?? mocks.result.reload,
  };
}

let store: StoreApi<AppState>;
function CaptureStore() {
  store = useAppStoreApi();
  return null;
}

function renderPanel(
  options: {
    activeSessionId?: string | null;
    messages?: Record<string, Message[]>;
    touchTargets?: boolean;
  } = {},
) {
  const activeSessionId =
    options.activeSessionId === undefined ? SESSION_A : options.activeSessionId;
  const view = render(
    <StateProvider
      initialState={{
        ...defaultState,
        tasks: { ...defaultState.tasks, activeSessionId },
        messages: {
          ...defaultState.messages,
          bySession: options.messages ?? {},
        },
      }}
    >
      <CaptureStore />
      <AgentsPanel touchTargets={options.touchTargets} />
    </StateProvider>,
  );
  return { ...view, store: store! };
}

beforeEach(() => {
  vi.clearAllMocks();
  mocks.result = {
    agents: [],
    counts: { running: 0, failed: 0 },
    isInitialLoading: false,
    loadError: false,
    reload: vi.fn(),
  };
  mocks.calls.length = 0;
});

afterEach(cleanup);

describe("AgentsPanel states", () => {
  it("shows loading while the initial roster read is unresolved", () => {
    setSubagents({ isInitialLoading: true });
    renderPanel();

    expect(screen.getByTestId("agents-panel")).toBeTruthy();
    expect(screen.getByTestId("agents-panel-loading").textContent).toBe("Loading...");
    expect(screen.queryByTestId(AGENTS_PANEL_LIST_ID)).toBeNull();
  });

  it("shows an empty state when the loaded roster has no agents", () => {
    renderPanel();

    expect(screen.getByTestId("agents-panel-empty").textContent).toBe("No agents yet");
    expect(screen.queryByTestId(AGENTS_PANEL_LIST_ID)).toBeNull();
  });

  it("offers Retry for a failed read without agents", () => {
    const reload = vi.fn();
    setSubagents({ loadError: true, reload });
    renderPanel();

    expect(screen.getByTestId("agents-panel-error").textContent).toContain(
      "Could not load agents.",
    );
    fireEvent.click(screen.getByRole("button", { name: "Retry" }));
    expect(reload).toHaveBeenCalledOnce();
    expect(screen.queryByTestId("agents-panel-empty")).toBeNull();
  });

  it("keeps previous rows while showing a failed-refresh Retry", () => {
    const reload = vi.fn();
    setSubagents({
      agents: [agent("call-1", { title: ROOT_TITLE })],
      counts: { running: 1, failed: 0 },
      loadError: true,
      reload,
    });
    renderPanel({ touchTargets: true });

    expect(screen.getByTestId("agents-panel-error").textContent).toContain(
      "Could not load agents.",
    );
    expect(screen.getByRole("button", { name: /Open agent, Review auth changes/ })).toBeTruthy();
    const row = screen.getByRole("button", { name: /Open agent, Review auth changes/ });
    expect(row.className).toContain("min-h-11");
    expect(screen.getByTestId(AGENTS_PANEL_LIST_ID)).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: "Retry" }));
    expect(reload).toHaveBeenCalledOnce();
  });
});

describe("AgentsPanel list and navigation", () => {
  beforeEach(() => {
    setSubagents({
      agents: [
        agent("root", { title: ROOT_TITLE, state: "running", depth: 0 }),
        agent("child", {
          title: CHILD_TITLE,
          state: "completed",
          depth: 1,
          parentId: "root",
          finishedAt: "2026-12-30T10:01:00Z",
        }),
        agent("failed", { title: FAILED_TITLE, state: "failed", depth: 0 }),
      ],
      counts: { running: 1, failed: 1 },
    });
  });

  it("renders all agents in order with nesting and opens the selected agent", () => {
    renderPanel();

    const list = screen.getByTestId(AGENTS_PANEL_LIST_ID);
    expect(list).toBeTruthy();
    expect(screen.getByTestId("agent-list-item-root").style.paddingLeft).toBe("0px");
    expect(screen.getByTestId("agent-list-item-child").style.paddingLeft).toBe("16px");
    expect(screen.getByTestId("agent-list-item-failed").style.paddingLeft).toBe("0px");
    expect(screen.getByText(ROOT_TITLE)).toBeTruthy();
    expect(screen.getByText(CHILD_TITLE)).toBeTruthy();
    expect(screen.getByText(FAILED_TITLE)).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: /Open agent, Review auth changes/ }));
    expect(mocks.openAgent).toHaveBeenCalledWith({
      sessionId: SESSION_A,
      callId: "root",
      title: ROOT_TITLE,
    });
  });

  it("renders an agent without details as a non-actionable row", () => {
    setSubagents({
      agents: [agent("plain", { title: "Launch only", hasDetails: false })],
      counts: { running: 1, failed: 0 },
    });
    renderPanel();

    expect(screen.queryByRole("button", { name: /Open agent/ })).toBeNull();
    expect(screen.getByTestId("agent-list-row-plain").tagName).toBe("DIV");
  });

  it("follows the active store session and opens agents for the new session", async () => {
    const { store: stateStore } = renderPanel();

    expect(mocks.calls.at(-1)?.[0]).toBe(SESSION_A);

    act(() => {
      stateStore.setState((state) => ({
        tasks: { ...state.tasks, activeSessionId: SESSION_B },
      }));
    });

    await waitFor(() => expect(mocks.calls.at(-1)?.[0]).toBe(SESSION_B));
    fireEvent.click(screen.getByRole("button", { name: /Open agent, Review auth changes/ }));
    expect(mocks.openAgent).toHaveBeenCalledWith({
      sessionId: SESSION_B,
      callId: "root",
      title: ROOT_TITLE,
    });
  });
});
