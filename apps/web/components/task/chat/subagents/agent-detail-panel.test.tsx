import type { ReactElement } from "react";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ToastProvider } from "@/components/toast-provider";
import { StateProvider } from "@/components/state-provider";
import { useDockviewStore } from "@/lib/state/dockview-store";
import { CENTER_GROUP } from "@/lib/state/layout-manager";
import { makeApi } from "@/lib/state/dockview-panel-actions.test-utils";
import type { WorkloadRunObservation } from "@/lib/types/background-work";
import type { AgentState, AgentView } from "@/lib/subagents/subagent-views";
import { sessionId as toSessionId, taskId as toTaskId, type Message } from "@/lib/types/http";
import type { ToolCallMetadata } from "@/components/task/chat/types";
import { AgentDetailPanel } from "./agent-detail-panel";
import { OpenAgentProvider } from "./open-agent";

const mocks = vi.hoisted(() => ({
  useSubagents: vi.fn(),
  useSubagentMessages: vi.fn(),
  useBackgroundWork: vi.fn(),
  reloadRoster: vi.fn(),
  reloadMessages: vi.fn(),
  loadOlder: vi.fn(),
  retryMessages: vi.fn(),
  executeAction: vi.fn(),
}));

vi.mock("@/hooks/domains/session/use-subagents", () => ({
  useSubagents: (...args: unknown[]) => mocks.useSubagents(...args),
}));
vi.mock("@/hooks/domains/session/use-subagent-messages", () => ({
  useSubagentMessages: (...args: unknown[]) => mocks.useSubagentMessages(...args),
}));
vi.mock("@/hooks/domains/session/use-background-work", () => ({
  useBackgroundWork: (...args: unknown[]) => mocks.useBackgroundWork(...args),
}));

const SESSION_ID = "session-1";
const CALL_ID = "call-1";
const BASE_TIME = "2026-12-30T10:00:00Z";
const TITLE = "Review auth changes";
const NESTED_TITLE = "Nested agent";
const CARD_MESSAGE_ID = "card-message";
const SHOW_IN_CHAT = "Show in chat";
const LOAD_FAILED = "Could not load this agent.";
const RETRY = "Retry";
const ALL_CHECKS = "All checks passed";
const NEWEST_CHILD = "Newest child";
const OLDER_CHILD = "Older child";

function agentView(overrides: Partial<AgentView> = {}): AgentView {
  return {
    id: CALL_ID,
    title: TITLE,
    state: "running",
    hasDetails: true,
    depth: 0,
    ...overrides,
  };
}

function workload(overrides: Partial<WorkloadRunObservation> = {}): WorkloadRunObservation {
  return {
    work_id: "work-1",
    kind: "subagent",
    title: TITLE,
    state: "running",
    source_call_id: CALL_ID,
    capabilities: {
      discovery: "events_only",
      output: "none",
      transcript: true,
      parentage: false,
      reasoning_summary: false,
      attributable_usage: false,
      actions: {
        stop: { supported: true, available: true },
      },
    },
    revision: 1,
    ...overrides,
  };
}

function cardMessage({
  prompt,
  result,
  resumeCount,
  taskId = toTaskId("task-1"),
}: {
  prompt?: string;
  result?: string;
  resumeCount?: number;
  taskId?: string;
} = {}): Message {
  return {
    id: CARD_MESSAGE_ID,
    session_id: toSessionId(SESSION_ID),
    task_id: taskId as Message["task_id"],
    author_type: "agent",
    type: "tool_call",
    content: TITLE,
    created_at: BASE_TIME,
    metadata: {
      tool_call_id: CALL_ID,
      status: "in_progress",
      normalized: {
        kind: "subagent_task",
        subagent_task: {
          description: TITLE,
          subagent_type: "explore",
          status: "running",
          ...(prompt ? { prompt } : {}),
          ...(result ? { result_text: result } : {}),
          ...(resumeCount ? { resume_count: resumeCount } : {}),
        },
      },
    } as ToolCallMetadata,
  };
}

function message(id: string, content: string, overrides: Partial<Message> = {}): Message {
  return {
    id,
    session_id: toSessionId(SESSION_ID),
    task_id: toTaskId("task-1"),
    author_type: "agent",
    type: "message",
    content,
    created_at: BASE_TIME,
    ...overrides,
  };
}

function nestedCardMessage(): Message {
  return {
    id: "nested-card",
    session_id: toSessionId(SESSION_ID),
    task_id: toTaskId("task-1"),
    author_type: "agent",
    type: "tool_call",
    content: NESTED_TITLE,
    created_at: BASE_TIME,
    metadata: {
      tool_call_id: "nested-call",
      parent_tool_call_id: CALL_ID,
      status: "in_progress",
      normalized: {
        kind: "subagent_task",
        subagent_task: {
          description: NESTED_TITLE,
          subagent_type: "explore",
          status: "running",
          prompt: "Inspect the nested path",
        },
      },
    } as ToolCallMetadata,
  };
}

function setRoster(agents: AgentView[], options: { loading?: boolean; error?: boolean } = {}) {
  mocks.useSubagents.mockReturnValue({
    agents,
    counts: { running: agents.filter((a) => a.state === "running").length, failed: 0 },
    isInitialLoading: options.loading ?? false,
    loadError: options.error ?? false,
    reload: mocks.reloadRoster,
  });
}

function setMessages(
  options: {
    card?: Message | null;
    messages?: Message[];
    hasMore?: boolean;
    isLoading?: boolean;
    isLoadingOlder?: boolean;
    loadError?: boolean;
    notFound?: boolean;
  } = {},
) {
  mocks.useSubagentMessages.mockReturnValue({
    card: options.card === undefined ? cardMessage() : options.card,
    messages: options.messages ?? [],
    hasMore: options.hasMore ?? false,
    isLoading: options.isLoading ?? false,
    isLoadingOlder: options.isLoadingOlder ?? false,
    loadError: options.loadError ?? false,
    notFound: options.notFound ?? false,
    loadOlder: mocks.loadOlder,
    reload: mocks.reloadMessages,
    retry: mocks.retryMessages,
  });
}

function renderPanel(props: Partial<Parameters<typeof AgentDetailPanel>[0]> = {}) {
  return render(
    <StateProvider>
      <ToastProvider>
        <OpenAgentProvider>
          <AgentDetailPanel sessionId={SESSION_ID} callId={CALL_ID} {...props} />
        </OpenAgentProvider>
      </ToastProvider>
    </StateProvider>,
  );
}

beforeEach(() => {
  vi.clearAllMocks();
  setRoster([agentView()]);
  setMessages();
  mocks.executeAction.mockResolvedValue({ success: true, work_id: "work-1", action: "stop" });
  mocks.useBackgroundWork.mockReturnValue({ executeAction: mocks.executeAction });
});

afterEach(() => {
  cleanup();
  useDockviewStore.setState({ api: null });
  vi.restoreAllMocks();
});

describe("AgentDetailPanel states", () => {
  it("shows loading while the roster is unresolved", () => {
    setRoster([], { loading: true });
    setMessages({ card: null });
    renderPanel();
    expect(screen.getByRole("status").textContent).toContain("Loading...");
    expect(screen.queryByText("This agent is no longer available.")).toBeNull();
  });

  it("shows the not-found state for a missing agent", () => {
    setRoster([]);
    setMessages({ card: null, loadError: true, notFound: true });
    renderPanel();
    expect(screen.getByText("This agent is no longer available.")).toBeTruthy();
  });

  it("offers Retry when the roster read fails", () => {
    setRoster([], { error: true });
    setMessages({ card: null });
    renderPanel();
    fireEvent.click(screen.getByRole("button", { name: RETRY }));
    expect(mocks.reloadRoster).toHaveBeenCalledOnce();
  });

  it("opens a launch that the roster no longer lists from its card", () => {
    setRoster([]);
    setMessages({ messages: [message("m1", NEWEST_CHILD)] });
    renderPanel();
    expect(screen.getByText(NEWEST_CHILD)).toBeTruthy();
    expect(screen.queryByText("This agent is no longer available.")).toBeNull();
  });

  it("offers Retry when the message read of an unlisted agent fails", () => {
    setRoster([]);
    setMessages({ card: null, loadError: true });
    renderPanel();
    fireEvent.click(screen.getByRole("button", { name: RETRY }));
    expect(mocks.retryMessages).toHaveBeenCalledOnce();
  });

  it.each<[AgentState, string]>([
    ["running", "Running"],
    ["waiting", "Waiting for you"],
    ["completed", "Completed"],
    ["failed", "Failed"],
    ["stopped", "Stopped"],
    ["started", "Started"],
    ["unknown", "Unknown"],
  ])("renders state %s with its accessible icon label and empty state", (state, label) => {
    setRoster([agentView({ state })]);
    renderPanel();

    expect(screen.getByLabelText(label)).toBeTruthy();
    let emptyText = "This agent did not report any messages.";
    if (state === "started") {
      emptyText = "This agent runs in the background. Its provider does not report progress.";
    } else if (state === "running" || state === "waiting") {
      emptyText = "No messages yet";
    }
    expect(screen.getByText(emptyText)).toBeTruthy();
  });

  it("shows reported metadata only, separated by middle dots", () => {
    setRoster([
      agentView({
        state: "completed",
        durationMs: 2500,
        subagentType: "explore",
        model: "gpt-5",
        tokens: 420,
        toolUses: 3,
        sourceMessageId: CARD_MESSAGE_ID,
      }),
    ]);
    renderPanel();

    expect(screen.getByTestId("agent-detail-meta").textContent).toBe(
      "Completed · 2s · explore · gpt-5 · 420 tokens · 3 tools",
    );
    expect(screen.getByRole("button", { name: SHOW_IN_CHAT })).toBeTruthy();
  });

  it("shows how often the agent was resumed", () => {
    setRoster([agentView({ state: "completed", toolUses: 3 })]);
    setMessages({ card: cardMessage({ resumeCount: 2 }) });
    renderPanel();

    expect(screen.getByTestId("agent-detail-meta").textContent).toBe(
      "Completed · 3 tools · Resumed x2",
    );
  });

  it("omits unreported metadata fields and hides Show in chat without a source message", () => {
    setRoster([agentView({ state: "completed" })]);
    renderPanel();

    expect(screen.getByTestId("agent-detail-meta").textContent).toBe("Completed");
    expect(screen.queryByRole("button", { name: SHOW_IN_CHAT })).toBeNull();
  });
});

describe("AgentDetailPanel prompt, messages and result", () => {
  it("keeps the Prompt disclosure collapsed and toggles it", () => {
    setMessages({ card: cardMessage({ prompt: "Inspect the auth middleware" }) });
    renderPanel();

    expect(screen.queryByText("Inspect the auth middleware")).toBeNull();
    const toggle = screen.getByRole("button", { name: "Prompt" });
    expect(toggle.getAttribute("aria-expanded")).toBe("false");
    fireEvent.click(toggle);
    expect(toggle.getAttribute("aria-expanded")).toBe("true");
    expect(screen.getByText("Inspect the auth middleware")).toBeTruthy();
  });

  it("loads earlier pages, keeps loaded messages on failure, and retries", () => {
    const newest = message("m2", NEWEST_CHILD);
    const older = message("m1", OLDER_CHILD);
    setRoster([agentView({ state: "running" })]);
    setMessages({ messages: [newest], hasMore: true });
    const { rerender } = renderPanel();

    fireEvent.click(screen.getByRole("button", { name: "Load earlier" }));
    expect(mocks.loadOlder).toHaveBeenCalledOnce();
    expect(screen.getByText(NEWEST_CHILD)).toBeTruthy();

    setMessages({ messages: [newest], hasMore: true, loadError: true });
    rerender(
      <StateProvider>
        <ToastProvider>
          <OpenAgentProvider>
            <AgentDetailPanel sessionId={SESSION_ID} callId={CALL_ID} />
          </OpenAgentProvider>
        </ToastProvider>
      </StateProvider>,
    );
    expect(screen.getByText(NEWEST_CHILD)).toBeTruthy();
    expect(screen.getByText(LOAD_FAILED)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: RETRY }));
    expect(mocks.retryMessages).toHaveBeenCalledOnce();

    setMessages({ messages: [older, newest], hasMore: false });
    rerender(
      <StateProvider>
        <ToastProvider>
          <OpenAgentProvider>
            <AgentDetailPanel sessionId={SESSION_ID} callId={CALL_ID} />
          </OpenAgentProvider>
        </ToastProvider>
      </StateProvider>,
    );
    const rendered = screen.getAllByText(/child$/).map((node) => node.textContent);
    expect(rendered).toEqual([OLDER_CHILD, NEWEST_CHILD]);
  });

  it("renders the result only when the last message does not already contain it", () => {
    setMessages({
      card: cardMessage({ result: ALL_CHECKS }),
      messages: [message("m1", ALL_CHECKS)],
    });
    const { unmount } = renderPanel();
    expect(screen.getAllByText(ALL_CHECKS)).toHaveLength(1);
    unmount();

    setMessages({
      card: cardMessage({ result: ALL_CHECKS }),
      messages: [message("m1", "Finished the work")],
    });
    renderPanel();
    expect(screen.getByText("Finished the work")).toBeTruthy();
    expect(screen.getByText(ALL_CHECKS)).toBeTruthy();
  });

  it("renders OpenCode workload output as markdown prose instead of a terminal viewer", () => {
    setRoster([
      agentView({
        state: "running",
        workload: workload({ output: "## Findings\n\nFixed the auth bug." }),
      }),
    ]);
    setMessages({ messages: [] });
    renderPanel();

    expect(screen.getByRole("heading", { name: "Findings" })).toBeTruthy();
    expect(screen.getByText("Fixed the auth bug.")).toBeTruthy();
    expect(screen.queryByText("No messages yet")).toBeNull();
    expect(screen.queryByText("Output")).toBeNull();
  });

  it("falls back to Retry for an initial message load failure", () => {
    setMessages({ messages: [], loadError: true });
    renderPanel();
    expect(screen.getByText(LOAD_FAILED)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: RETRY }));
    expect(mocks.retryMessages).toHaveBeenCalledOnce();
  });
});

describe("AgentDetailPanel scrolling", () => {
  it("starts at the bottom, follows only while at the bottom, and preserves position on older pages", () => {
    const rerenderPanel = (rerender: (ui: ReactElement) => void) =>
      rerender(
        <StateProvider>
          <ToastProvider>
            <OpenAgentProvider>
              <AgentDetailPanel sessionId={SESSION_ID} callId={CALL_ID} />
            </OpenAgentProvider>
          </ToastProvider>
        </StateProvider>,
      );
    const M1 = "m1";
    const M2 = "m2";
    const M3 = "m3";
    const M4 = "m4";
    const NEWEST = "Newest";
    const FOLLOW_UP = "Follow-up";
    const LATEST = "Latest";
    const EARLIER = "Earlier";

    setRoster([agentView({ state: "running" })]);
    setMessages({ messages: [message(M2, NEWEST)] });
    const { rerender } = renderPanel();
    const body = screen.getByTestId("agent-detail-body");
    let scrollHeight = 200;
    Object.defineProperty(body, "scrollHeight", {
      configurable: true,
      get: () => scrollHeight,
    });
    Object.defineProperty(body, "clientHeight", { configurable: true, value: 100 });

    setMessages({ messages: [message(M2, NEWEST)] });
    rerenderPanel(rerender);
    expect(body.scrollTop).toBe(200);

    body.scrollTop = 40;
    fireEvent.scroll(body);
    scrollHeight = 260;
    setMessages({ messages: [message(M2, NEWEST), message(M3, FOLLOW_UP)] });
    rerenderPanel(rerender);
    expect(body.scrollTop).toBe(40);

    body.scrollTop = 160;
    fireEvent.scroll(body);
    scrollHeight = 320;
    setMessages({
      messages: [message(M2, NEWEST), message(M3, FOLLOW_UP), message(M4, LATEST)],
    });
    rerenderPanel(rerender);
    expect(body.scrollTop).toBe(320);

    body.scrollTop = 100;
    fireEvent.scroll(body);
    scrollHeight = 380;
    setMessages({
      messages: [
        message(M1, EARLIER),
        message(M2, NEWEST),
        message(M3, FOLLOW_UP),
        message(M4, LATEST),
      ],
    });
    rerenderPanel(rerender);
    expect(body.scrollTop).toBe(160);
  });
});

describe("AgentDetailPanel actions", () => {
  it("shows Stop only when the workload can stop and reports failures like background work", async () => {
    setRoster([
      agentView({
        state: "running",
        workload: workload(),
      }),
    ]);
    renderPanel();

    const stop = screen.getByRole("button", { name: "Stop" });
    mocks.executeAction.mockResolvedValueOnce({
      success: false,
      work_id: "work-1",
      action: "stop",
      uncertain: true,
    });
    fireEvent.click(stop);
    await waitFor(() =>
      expect(
        screen.getByText("The Stop result is uncertain. Check the job status before trying again."),
      ).toBeTruthy(),
    );
    expect(mocks.executeAction).toHaveBeenCalledWith({ action: "stop", work_id: "work-1" });

    mocks.executeAction.mockResolvedValueOnce({
      success: false,
      work_id: "work-1",
      action: "stop",
    });
    fireEvent.click(stop);
    await waitFor(() => expect(screen.getByText("Action failed")).toBeTruthy());

    mocks.executeAction.mockResolvedValueOnce({ success: true, work_id: "work-1", action: "stop" });
    fireEvent.click(stop);
    await waitFor(() => expect(screen.queryByText("Action failed")).toBeNull());
  });

  it("hides Stop when the workload does not support or allow it", () => {
    setRoster([
      agentView({
        state: "running",
        workload: workload({
          capabilities: {
            ...workload().capabilities,
            actions: { stop: { supported: false, available: false } },
          },
        }),
      }),
    ]);
    renderPanel();
    expect(screen.queryByRole("button", { name: "Stop" })).toBeNull();
  });
});

describe("AgentDetailPanel navigation", () => {
  it("shows in chat through scrollTranscriptToMessage", () => {
    const scroll = vi
      .spyOn(useDockviewStore.getState(), "scrollTranscriptToMessage")
      .mockReturnValue(true);
    setRoster([agentView({ sourceMessageId: CARD_MESSAGE_ID })]);
    renderPanel();
    fireEvent.click(screen.getByRole("button", { name: SHOW_IN_CHAT }));
    expect(scroll).toHaveBeenCalledWith(SESSION_ID, CARD_MESSAGE_ID, "Chat");
  });

  it("closes a drawer before showing the source message and exposes Back and Close", () => {
    const order: string[] = [];
    const scroll = vi
      .spyOn(useDockviewStore.getState(), "scrollTranscriptToMessage")
      .mockImplementation(() => {
        order.push("scroll");
        return true;
      });
    const onBack = vi.fn();
    const onClose = vi.fn(() => order.push("close"));
    setRoster([agentView({ sourceMessageId: CARD_MESSAGE_ID })]);
    renderPanel({ variant: "drawer", onBack, onClose });

    const back = screen.getByRole("button", { name: "Back" });
    const close = screen.getByRole("button", { name: "Close" });
    const show = screen.getByRole("button", { name: SHOW_IN_CHAT });
    expect(back.className).toContain("min-h-11");
    expect(close.className).toContain("min-h-11");
    expect(show.className).toContain("min-h-11");

    fireEvent.click(show);
    expect(order).toEqual(["close", "scroll"]);
    expect(scroll).toHaveBeenCalledWith(SESSION_ID, CARD_MESSAGE_ID, "Chat");

    fireEvent.click(back);
    expect(onBack).toHaveBeenCalledOnce();
    fireEvent.click(close);
    expect(onClose).toHaveBeenCalledTimes(2);
  });

  it("shows in chat through the hosting chat when it supplies a jump", () => {
    const scroll = vi.spyOn(useDockviewStore.getState(), "scrollTranscriptToMessage");
    const onShowInChat = vi.fn();
    setRoster([agentView({ sourceMessageId: CARD_MESSAGE_ID })]);
    renderPanel({ variant: "drawer", onShowInChat });
    fireEvent.click(screen.getByRole("button", { name: SHOW_IN_CHAT }));
    expect(onShowInChat).toHaveBeenCalledWith(CARD_MESSAGE_ID);
    expect(scroll).not.toHaveBeenCalled();
  });
});

describe("AgentDetailPanel approvals", () => {
  it("hides permission requests that are already settled", () => {
    setMessages({
      messages: [
        message("m1", NEWEST_CHILD),
        message("p1", "Allow command", {
          type: "permission_request",
          metadata: { status: "approved" },
        }),
      ],
    });
    renderPanel();
    expect(screen.getByTestId("agent-detail-message-m1")).toBeTruthy();
    expect(screen.queryByTestId("agent-detail-message-p1")).toBeNull();
  });

  it.each([
    [
      "a tool call",
      message("t1", "Run command", { type: "tool_call", metadata: { tool_call_id: "t" } }),
    ],
    [
      "a nested launch",
      { ...nestedCardMessage(), metadata: { ...nestedCardMessage().metadata, tool_call_id: "t" } },
    ],
  ])("offers the pending approval of %s", (_name, target) => {
    setMessages({
      messages: [
        target,
        message("p1", "Allow command", {
          type: "permission_request",
          metadata: {
            status: "pending",
            tool_call_id: "t",
            request_id: "r",
            pending_id: "p",
            options: [],
          },
        }),
      ],
    });
    renderPanel();
    expect(screen.getByTestId("permission-approve")).toBeTruthy();
  });

  it("opens a nested agent row in a new tab from details", () => {
    const api = makeApi();
    useDockviewStore.setState({ api, centerGroupId: CENTER_GROUP });
    setRoster([
      agentView(),
      agentView({ id: "nested-call", title: NESTED_TITLE, state: "running" }),
    ]);
    setMessages({ messages: [nestedCardMessage()] });
    renderPanel();

    fireEvent.click(screen.getByRole("button", { name: /Open agent, Nested agent/ }));
    expect(api.getPanel("subagent:session-1:nested-call")).toMatchObject({
      api: { component: "subagent" },
      title: NESTED_TITLE,
    });
  });
});
