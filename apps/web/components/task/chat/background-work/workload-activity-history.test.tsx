import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { useStore } from "zustand";
import * as api from "@/lib/api/domains/session-api";
import { createAppStore, type AppState } from "@/lib/state/store";
import type { MessageAddedPayload } from "@/lib/types/backend";
import type { GroupRow, TimelineWindow } from "@/lib/types/session-timeline";
import type { WorkloadRunObservation } from "@/lib/types/background-work";
import { sessionId, taskId, type ListMessagesResponse, type Message } from "@/lib/types/http";
import { SessionTimeline } from "@/hooks/domains/session/use-session-timeline";
import { WebSocketClient } from "@/lib/ws/client";
import { FakeWebSocket } from "@/lib/ws/client-test-socket";
import type { ConversationChangedOperation } from "@/lib/types/session-events";
import { useNativeHistory } from "../projected-chat";
import { WorkloadActivity } from "./workload-activity";

const sid = sessionId("job-session");
const callId = "job-call";
const olderCursor = "recent-tool";
const LEGACY_SUBSCRIBE = "session.subscribe";
const CONVERSATION_SUBSCRIBE = "session.conversation.subscribe";
const ready = Promise.resolve();
const ws = vi.hoisted(() => ({
  request: vi.fn(),
  getSessionSubscriptionReadiness: vi.fn(),
  subscribeSessionWithReady: vi.fn(),
  resubscribeSession: vi.fn(async () => {}),
  registerCoreSessionRecovery: vi.fn((_sessionId: string, _handler: () => Promise<boolean>) =>
    vi.fn(),
  ),
  on: vi.fn((_action: string, _handler: (event: { payload: MessageAddedPayload }) => void) =>
    vi.fn(),
  ),
}));
let store: ReturnType<typeof createAppStore>;
let liveClient: WebSocketClient | undefined;

vi.mock("@/components/state-provider", () => ({
  useAppStore: (select: (state: AppState) => unknown) => useStore(store, select),
  useAppStoreApi: () => store,
}));
vi.mock("@/lib/ws/connection", () => ({ getWebSocketClient: () => liveClient ?? ws }));
vi.mock("../message-renderer", () => ({
  MessageRenderer: ({ comment }: { comment: Message }) => <span>{comment.content}</span>,
}));

const workload: WorkloadRunObservation = {
  work_id: "work",
  kind: "subagent",
  state: "running",
  title: "Check",
  source_call_id: callId,
  capabilities: {
    discovery: "events_only",
    output: "stream",
    transcript: true,
    parentage: false,
    reasoning_summary: false,
    attributable_usage: false,
  },
  revision: 1,
};

function message(id: string, time: string, overrides: Partial<Message> = {}): Message {
  return {
    id,
    content: id,
    type: "message",
    author_type: "agent",
    session_id: sid,
    task_id: taskId("task"),
    turn_id: "turn",
    created_at: `2026-12-27T${time}:00Z`,
    ...overrides,
  };
}

const source = message("source", "10:00", {
  type: "tool_call",
  metadata: { tool_call_id: callId },
});
const recentTool = message(olderCursor, "10:04", {
  type: "tool_call",
  metadata: { parent_tool_call_id: callId, tool_call_id: "recent" },
});

function page(messages: Message[], cursor = ""): ListMessagesResponse {
  return { messages, cursor, has_more: Boolean(cursor), total: messages.length };
}

function windowFor(...rows: TimelineWindow["rows"]): TimelineWindow {
  return {
    projection: "timeline_v1",
    rows,
    turns: [],
    context: {},
    pending_actions: [],
    has_more: false,
  };
}

function ChatHistory({ active }: { active: boolean }) {
  const history = useNativeHistory(sid, active, null);
  return <div data-testid="chat-history">{history.timeline?.projection ?? "waiting"}</div>;
}

function JobAndChat({ chatActive }: { chatActive: boolean }) {
  return (
    <>
      <WorkloadActivity sessionId={sid} workload={workload} />
      <ChatHistory active={chatActive} />
    </>
  );
}

function mockPages(initial: ListMessagesResponse, timeline = windowFor()) {
  ws.request.mockImplementation(async (_method, params) =>
    params?.projection === "timeline_v1" ? timeline : initial,
  );
  return vi.spyOn(api, "listTaskSessionMessages").mockResolvedValue(initial);
}

beforeEach(() => {
  store = createAppStore();
  store.getState().setConnectionStatus("connected");
  ws.request.mockReset();
  ws.on.mockClear();
  ws.registerCoreSessionRecovery.mockClear();
  ws.getSessionSubscriptionReadiness.mockReturnValue(ready);
  ws.subscribeSessionWithReady.mockReturnValue({ ready, unsubscribe: vi.fn() });
});

afterEach(() => {
  cleanup();
  liveClient?.disconnect();
  liveClient = undefined;
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

it("keeps compact chat eligible when job detail is the first history reader", async () => {
  mockPages(page([recentTool, source]));
  const { rerender } = render(<JobAndChat chatActive={false} />);

  await screen.findByText(olderCursor);
  expect(store.getState().messages.metaBySession[sid]?.historyInitialized).not.toBe(true);
  expect(store.getState().messages.timelineBySession?.[sid]).toBeUndefined();
  rerender(<JobAndChat chatActive />);

  await waitFor(() => expect(screen.getByTestId("chat-history").textContent).toBe("timeline_v1"));
});

it("keeps older Activity pages outside a partial compact timeline that starts with a group", async () => {
  const answer = message("answer", "10:03");
  const group: GroupRow = {
    type: "activity_group",
    id: "group",
    turn_id: "turn",
    count: 2,
    tool_count: 2,
    running: false,
    failed: false,
    cancelled: false,
    fold_eligible: true,
    latest_action: "read",
    last_id: "group-last",
    epoch: "epoch",
    revision: "1",
  };
  const earlierText = message("earlier-text", "10:01");
  const earlierTool = message("earlier-tool", "10:02", {
    type: "tool_call",
    metadata: { parent_tool_call_id: callId, tool_call_id: "earlier" },
  });
  const loadPage = mockPages(page([recentTool], olderCursor));
  const view = new SessionTimeline(store, sid);
  try {
    await view.refresh(async () => ({
      ...windowFor(group, { type: "message", id: answer.id, turn_id: "turn", message: answer }),
      before: group.id,
      has_more: true,
    }));
    render(<WorkloadActivity sessionId={sid} workload={workload} />);
    const loadOlder = await screen.findByRole("button", { name: "Load older messages" });
    loadPage.mockRejectedValueOnce(new Error("offline"));
    fireEvent.click(loadOlder);
    const retry = await screen.findByRole("button", { name: "Retry" });
    loadPage.mockResolvedValueOnce(page([earlierTool, earlierText, source]));
    fireEvent.click(retry);
    await screen.findByText(earlierTool.content);
    expect(loadPage.mock.calls.map((call) => call[1]?.before)).toEqual([
      undefined,
      olderCursor,
      olderCursor,
    ]);
    expect(view.current()?.rows.map((row) => row.id)).toEqual([group.id, answer.id]);
  } finally {
    act(() => view.close());
  }
});

it("keeps a live tool update over an older snapshot without seeding raw chat history", async () => {
  const snapshot = Promise.withResolvers<ListMessagesResponse>();
  mockPages(page([])).mockReturnValueOnce(snapshot.promise);
  const storedTool = {
    ...recentTool,
    content: "Stored status",
    updated_at: "2026-12-27T10:04:00Z",
  };
  const completedTool = {
    ...storedTool,
    content: "Completed status",
    updated_at: "2026-12-27T10:05:00Z",
  };
  render(<WorkloadActivity sessionId={sid} workload={workload} />);

  expect(ws.on).toHaveBeenCalledWith("session.message.updated", expect.any(Function));
  const onUpdate = ws.on.mock.calls[0][1];
  act(() => onUpdate({ payload: { ...completedTool, message_id: completedTool.id } }));
  await act(async () => snapshot.resolve(page([storedTool, source])));

  expect(screen.getAllByText(completedTool.content)).toHaveLength(1);
  expect(screen.queryByText(storedTool.content)).toBeNull();
  expect(store.getState().messages.bySession[sid]).toBeUndefined();
});

it("recovers a gap in live tool delivery without activating chat history", async () => {
  const firstPage = Promise.withResolvers<ListMessagesResponse>();
  const loadPage = mockPages(page([source])).mockReturnValueOnce(firstPage.promise);
  render(<WorkloadActivity sessionId={sid} workload={workload} />);
  await waitFor(() => expect(loadPage).toHaveBeenCalledOnce());

  expect(ws.registerCoreSessionRecovery).toHaveBeenCalledWith(sid, expect.any(Function));
  loadPage.mockResolvedValueOnce(page([recentTool, source]));
  const recover = ws.registerCoreSessionRecovery.mock.calls[0][1];
  await act(async () => expect(await recover()).toBe(true));
  await act(async () => firstPage.resolve(page([source])));

  expect(screen.getByText(recentTool.content)).toBeTruthy();
  expect(store.getState().messages.bySession[sid]).toBeUndefined();
});

async function connectConversation() {
  vi.stubGlobal("WebSocket", FakeWebSocket);
  FakeWebSocket.reset();
  const client = new WebSocketClient("ws://test", undefined, {
    enabled: false,
    conversationProtocol: "v2",
  });
  liveClient = client;
  client.connect();
  const socket = FakeWebSocket.latest();
  socket.open();
  // Keep the other consumer's subscription alive if Activity closes.
  const subscription = client.subscribeSessionWithReady(sid);
  const legacy = socket.sent.find((request) => request.action === LEGACY_SUBSCRIBE);
  const sourceRequest = socket.sent.find((request) => request.action === CONVERSATION_SUBSCRIBE);
  if (!legacy || !sourceRequest) throw new Error("Missing session subscription requests");
  const scope = (sourceRequest.payload as { scope_id: string }).scope_id;
  const identity = { protocol_version: 2, scope_id: scope, session_id: sid, epoch: "epoch" };
  socket.receive({ id: legacy.id, type: "response", payload: { success: true } });
  socket.receive({
    id: sourceRequest.id,
    type: "response",
    payload: { ...identity, success: true, revision: "0" },
  });
  await subscription.ready;
  const chatRecovery = vi.fn(async () => true);
  const liveMessage = vi.fn();
  client.registerCoreSessionRecovery(sid, chatRecovery);
  client.on("session.message.added", liveMessage);

  const receive = (base: number, revision: number, operations: ConversationChangedOperation[]) => {
    socket.receive({
      type: "notification",
      action: "session.conversation.changed",
      payload: { ...identity, base_revision: String(base), revision: String(revision), operations },
    });
  };
  return { client, recoverGap: () => receive(1, 2, []), receive, chatRecovery, liveMessage };
}

async function connectWithoutSessionSubscription() {
  vi.stubGlobal("WebSocket", FakeWebSocket);
  FakeWebSocket.reset();
  const client = new WebSocketClient("ws://test", undefined, {
    enabled: false,
    conversationProtocol: "v2",
  });
  liveClient = client;
  client.connect();
  const socket = FakeWebSocket.latest();
  socket.open();
  const chatRecovery = vi.fn(async () => true);
  client.registerCoreSessionRecovery(sid, chatRecovery);
  return { client, socket, chatRecovery };
}

function acknowledgeConversationSubscription(socket: FakeWebSocket, index: number) {
  const request = socket.sent.filter((item) => item.action === CONVERSATION_SUBSCRIBE)[index];
  if (!request) throw new Error("Missing conversation subscription request");
  const scope = (request.payload as { scope_id: string }).scope_id;
  socket.receive({
    id: request.id,
    type: "response",
    payload: {
      success: true,
      protocol_version: 2,
      scope_id: scope,
      session_id: sid,
      epoch: "epoch",
      revision: "0",
    },
  });
}

function failLegacySubscription(socket: FakeWebSocket, index: number) {
  const request = socket.sent.filter((item) => item.action === LEGACY_SUBSCRIBE)[index];
  if (!request) throw new Error("Missing legacy subscription request");
  socket.receive({ id: request.id, type: "error", payload: { message: "session is not ready" } });
}

async function startActivityRecovery() {
  const conversation = await connectConversation();
  const pendingRead = Promise.withResolvers<ListMessagesResponse>();
  const loadPage = vi.spyOn(api, "listTaskSessionMessages").mockResolvedValueOnce(page([source]));
  loadPage.mockImplementationOnce((_session, _params, options) => {
    options?.init?.signal?.addEventListener(
      "abort",
      () => pendingRead.reject(new Error("aborted")),
      {
        once: true,
      },
    );
    return pendingRead.promise;
  });
  const { unmount } = render(<WorkloadActivity sessionId={sid} workload={workload} />);
  await waitFor(() => expect(loadPage).toHaveBeenCalledOnce());

  act(() => conversation.recoverGap());
  await waitFor(() => expect(loadPage).toHaveBeenCalledTimes(2));
  expect(conversation.chatRecovery).toHaveBeenCalledOnce();
  const recovery = conversation.client.retryCoreSessionRecovery(sid);
  expect(recovery).toBeInstanceOf(Promise);
  const next = message("chat-live", "10:06");
  act(() =>
    conversation.receive(2, 3, [{ kind: "upsert", entity: "message", id: next.id, message: next }]),
  );
  expect(conversation.liveMessage).not.toHaveBeenCalled();
  return { ...conversation, unmount, pendingRead, recovery, loadPage };
}

it("resumes live delivery for chat if Activity closes during recovery", async () => {
  const { unmount, recovery, liveMessage } = await startActivityRecovery();

  unmount();
  await act(async () => {
    await recovery;
  });

  expect(liveMessage).toHaveBeenCalledWith(
    expect.objectContaining({
      payload: expect.objectContaining({ message_id: "chat-live" }),
    }),
  );
});

it("resumes live delivery after an Activity read fails and lets the detail retry", async () => {
  const { pendingRead, recovery, liveMessage, loadPage } = await startActivityRecovery();

  await act(async () => {
    pendingRead.reject(new Error("offline"));
    await recovery;
  });

  const retry = await screen.findByRole("button", { name: "Retry" });
  expect(liveMessage).toHaveBeenCalledWith(
    expect.objectContaining({
      payload: expect.objectContaining({ message_id: "chat-live" }),
    }),
  );
  loadPage.mockResolvedValueOnce(page([recentTool, source]));
  fireEvent.click(retry);
  expect(await screen.findByText(recentTool.content)).toBeTruthy();
  expect(screen.queryByRole("button", { name: "Retry" })).toBeNull();
});

it("resubscribes before retrying Activity after initial session registration fails", async () => {
  const { socket } = await connectWithoutSessionSubscription();
  const loadPage = vi.spyOn(api, "listTaskSessionMessages").mockResolvedValue(page([source]));
  render(<WorkloadActivity sessionId={sid} workload={workload} />);
  await waitFor(() =>
    expect(socket.sent.filter((item) => item.action === LEGACY_SUBSCRIBE)).toHaveLength(1),
  );
  await waitFor(() =>
    expect(socket.sent.filter((item) => item.action === CONVERSATION_SUBSCRIBE)).toHaveLength(1),
  );

  failLegacySubscription(socket, 0);
  acknowledgeConversationSubscription(socket, 0);
  const retry = await screen.findByRole("button", { name: "Retry" });
  fireEvent.click(retry);

  await waitFor(() =>
    expect(socket.sent.filter((item) => item.action === LEGACY_SUBSCRIBE)).toHaveLength(2),
  );
  expect(socket.sent.filter((item) => item.action === CONVERSATION_SUBSCRIBE)).toHaveLength(2);
  expect(loadPage).not.toHaveBeenCalled();

  const retryLegacy = socket.sent.filter((item) => item.action === LEGACY_SUBSCRIBE)[1];
  if (!retryLegacy) throw new Error("Missing retried legacy subscription request");
  socket.receive({ id: retryLegacy.id, type: "response", payload: { success: true } });
  acknowledgeConversationSubscription(socket, 1);
  await waitFor(() => expect(loadPage).toHaveBeenCalledOnce());
  expect(loadPage).toHaveBeenCalledWith(
    sid,
    { before: undefined, limit: 50, sort: "desc" },
    expect.objectContaining({ cache: "no-store" }),
  );

  loadPage.mockResolvedValueOnce(page([recentTool, source]));
  const secondConversationRequest = socket.sent.filter(
    (item) => item.action === CONVERSATION_SUBSCRIBE,
  )[1];
  if (!secondConversationRequest) throw new Error("Missing retried conversation request");
  const scope = (secondConversationRequest.payload as { scope_id: string }).scope_id;
  socket.receive({
    type: "notification",
    action: "session.conversation.changed",
    payload: {
      protocol_version: 2,
      scope_id: scope,
      session_id: sid,
      epoch: "epoch",
      base_revision: "1",
      revision: "2",
      operations: [],
    },
  });
  await waitFor(() => expect(loadPage).toHaveBeenCalledTimes(2));
});

it("invalidates older Activity rows during recovery so stale statuses can be loaded again", async () => {
  await connectConversation();
  const staleTool = message("stale-tool", "09:58", {
    type: "tool_call",
    content: "Still running",
    metadata: { parent_tool_call_id: callId, tool_call_id: "old-tool" },
  });
  const completedTool = { ...staleTool, content: "Completed", updated_at: "2026-12-27T10:06:00Z" };
  const loadPage = vi
    .spyOn(api, "listTaskSessionMessages")
    .mockResolvedValueOnce(page([recentTool], olderCursor))
    .mockResolvedValueOnce(page([source, staleTool]))
    .mockResolvedValueOnce(page([recentTool], olderCursor))
    .mockResolvedValueOnce(page([source, completedTool]));

  render(<WorkloadActivity sessionId={sid} workload={workload} />);
  fireEvent.click(await screen.findByRole("button", { name: "Load older messages" }));
  expect(await screen.findByText(staleTool.content)).toBeTruthy();

  const socket = FakeWebSocket.latest();
  socket.receive({
    type: "notification",
    action: "session.message.updated",
    payload: { ...staleTool, message_id: staleTool.id },
  });
  const sourceRequest = socket.sent.find((item) => item.action === CONVERSATION_SUBSCRIBE);
  if (!sourceRequest) throw new Error("Missing source conversation request");
  const scope = (sourceRequest.payload as { scope_id: string }).scope_id;
  socket.receive({
    type: "notification",
    action: "session.conversation.changed",
    payload: {
      protocol_version: 2,
      scope_id: scope,
      session_id: sid,
      epoch: "epoch",
      base_revision: "1",
      revision: "2",
      operations: [],
    },
  });

  await waitFor(() => expect(screen.queryByText(staleTool.content)).toBeNull());
  const loadOlder = await screen.findByRole("button", { name: "Load older messages" });
  fireEvent.click(loadOlder);
  expect(await screen.findByText(completedTool.content)).toBeTruthy();
  expect(loadPage).toHaveBeenCalledTimes(4);
});
