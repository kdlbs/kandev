import { TooltipProvider } from "@kandev/ui/tooltip";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { useEffect, useMemo, useState } from "react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { StateProvider, useAppStore, useAppStoreApi } from "@/components/state-provider";
import { ToastProvider } from "@/components/toast-provider";
import { ApiError } from "@/lib/api/client";
import { HOME_REPLY_TIMEOUT_MS } from "./quick-chat-creation";
import type { QuickChatStore } from "./use-quick-chat-modal";
import { useAgentSelection } from "./use-quick-chat-agent-selection";
import { QuickChatHomeSetup } from "./quick-chat-home-setup";

const startQuickChatMock = vi.hoisted(() => vi.fn());
const getQuickChatCreationMock = vi.hoisted(() => vi.fn());
const listRemoteCredentialsMock = vi.hoisted(() => vi.fn());
const fetchExecutorAvailabilityMock = vi.hoisted(() => vi.fn());

vi.mock("@/lib/api/domains/workspace-api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/lib/api/domains/workspace-api")>()),
  startQuickChat: (...args: unknown[]) => startQuickChatMock(...args),
  getQuickChatCreation: (...args: unknown[]) => getQuickChatCreationMock(...args),
}));

vi.mock("@/lib/api/domains/settings-api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/lib/api/domains/settings-api")>()),
  listRemoteCredentials: (...args: unknown[]) => listRemoteCredentialsMock(...args),
}));

vi.mock("@/lib/api/domains/executor-policy-api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/lib/api/domains/executor-policy-api")>()),
  fetchExecutorAvailability: (...args: unknown[]) => fetchExecutorAvailabilityMock(...args),
}));

const WORKSPACE_ID = "workspace-home";
const USER_ID = "user-home";
const AGENT_ID = "agent-home";
const EXECUTOR_ID = "executor-home";
const PROFILE_ID = "profile-home";
const MESSAGE = "Home message";
const EDITED_MESSAGE = "Edited home message";
const HOME_NOTICE = "We couldn't confirm that your message was sent. Your draft is saved.";
const TRY_AGAIN = "Try again";
const SECOND_AGENT_ID = "agent-second";
const CREATION_STORAGE_KEY = `quick-chat-creation:home:${USER_ID}:${WORKSPACE_ID}`;
const ABANDONED_STORAGE_KEY = `quick-chat-creation-abandoned:home:${USER_ID}:${WORKSPACE_ID}`;
const DRAFT_TEXT_STORAGE_KEY = `kandev.chatDraft.text.quick-chat-setup-draft:home:${USER_ID}:${WORKSPACE_ID}`;
const SESSION_ID = "session-accepted";
const TASK_ID = "task-accepted";
const SEND_TEST_ID = "quick-chat-send";
const DESCRIPTION_TEST_ID = "task-description-input";
const RETRY_TEST_ID = "quick-chat-creation-retry";
const CHECK_TEST_ID = "quick-chat-creation-check";
const STATUS_TEST_ID = "quick-chat-creation-status";

const INITIAL_STATE = {
  auth: {
    mode: "enabled" as const,
    authenticated: true,
    user: {
      id: USER_ID,
      email: "home@example.com",
      display_name: "Home User",
      role: "admin",
      status: "active",
    },
  },
  workspaces: {
    activeId: WORKSPACE_ID,
    items: [
      {
        id: WORKSPACE_ID,
        default_agent_profile_id: AGENT_ID,
        default_executor_id: EXECUTOR_ID,
      },
    ],
  },
  agentProfiles: {
    items: [
      { id: AGENT_ID, label: "Home Agent", enabled: true },
      { id: SECOND_AGENT_ID, label: "Second Agent", enabled: true },
    ],
  },
  executors: {
    items: [
      {
        id: EXECUTOR_ID,
        type: "local",
        name: "Local",
        status: "active",
        profiles: [
          {
            id: PROFILE_ID,
            name: "Local",
            executor_id: EXECUTOR_ID,
            executor_type: "local",
            executor_name: "Local",
          },
        ],
      },
    ],
  },
  settingsData: { executorsLoaded: true },
} as never;

type Deferred<T> = {
  promise: Promise<T>;
  resolve: (value: T) => void;
  reject: (error: unknown) => void;
};

function deferred<T>(): Deferred<T> {
  let resolve!: (value: T) => void;
  let reject!: (error: unknown) => void;
  const promise = new Promise<T>((onResolve, onReject) => {
    resolve = onResolve;
    reject = onReject;
  });
  return { promise, resolve, reject };
}

function never<T>(): Promise<T> {
  return new Promise<T>(() => undefined);
}

function completeResponse(creationId: string, suffix = "accepted") {
  return {
    task_id: `${TASK_ID}-${suffix}`,
    session_id: `${SESSION_ID}-${suffix}`,
    creation_id: creationId,
    creation_complete: true,
    agent_profile_id: AGENT_ID,
    session_state: "WAITING_FOR_INPUT",
    archived: false,
  };
}

function postedCreationId(index = 0): string {
  const request = startQuickChatMock.mock.calls[index]?.[1] as { creation_id?: string };
  return request?.creation_id ?? "";
}

function makeQuickChatStore(store: ReturnType<typeof useAppStoreApi>): QuickChatStore {
  const state = store.getState();
  return {
    ...state,
    isOpen: state.quickChat.isOpen,
    sessions: state.quickChat.sessions.filter((s) => s.workspaceId === WORKSPACE_ID),
    activeSessionId: state.quickChat.activeSessionId,
    activeKind: state.quickChat.activeKind,
    activeTerminalTabId: state.quickChat.activeTerminalTabId,
    pendingQuickChatOpen: state.quickChat.pendingOpen,
    terminalTabs: state.quickChat.terminalTabs.filter((t) => t.workspaceId === WORKSPACE_ID),
    agentProfiles: state.agentProfiles.items ?? [],
    agentGeneratedTaskTitles: state.userSettings.agentGeneratedTaskTitles,
    taskSessions: state.taskSessions.items ?? {},
  } as unknown as QuickChatStore;
}

let activeStore: ReturnType<typeof useAppStoreApi> | null = null;

function StoreCapture() {
  activeStore = useAppStoreApi();
  return null;
}

function HomeHost({ showHome }: { showHome: boolean }) {
  const store = useAppStoreApi();
  const isOpen = useAppStore((s) => s.quickChat.isOpen);
  const activeSessionId = useAppStore((s) => s.quickChat.activeSessionId);
  const sessions = useAppStore((s) => s.quickChat.sessions);
  const chatStore = useMemo(() => makeQuickChatStore(store), [store]);
  const selection = useAgentSelection(WORKSPACE_ID, chatStore, USER_ID);
  const [target] = useState(() => {
    const element = document.createElement("div");
    element.dataset.testid = "home-target";
    document.body.appendChild(element);
    return element;
  });
  useEffect(() => () => target.remove(), [target]);
  const quickChat = useMemo(
    () => ({
      isOpen,
      activeSessionId,
      setupKey: 0,
      sessions,
      pendingAgentId: selection.pendingAgentId,
      setupError: selection.setupError,
      reportSetupError: selection.reportSetupError,
      resetAgentSelection: selection.reset,
      handleSelectAgent: selection.handleSelectAgent,
    }),
    [
      activeSessionId,
      isOpen,
      selection.handleSelectAgent,
      selection.pendingAgentId,
      selection.reportSetupError,
      selection.reset,
      selection.setupError,
      sessions,
    ],
  );
  if (!showHome) return null;
  return (
    <QuickChatHomeSetup
      workspaceId={WORKSPACE_ID}
      userId={USER_ID}
      target={target}
      quickChat={quickChat as unknown as Parameters<typeof QuickChatHomeSetup>[0]["quickChat"]}
    />
  );
}

function renderHome() {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false, gcTime: Infinity } },
  });
  const view = render(
    <QueryClientProvider client={queryClient}>
      <TooltipProvider>
        <ToastProvider>
          <StateProvider initialState={INITIAL_STATE}>
            <StoreCapture />
            <HomeHost showHome />
          </StateProvider>
        </ToastProvider>
      </TooltipProvider>
    </QueryClientProvider>,
  );
  const rerenderHome = (showHome: boolean) => {
    view.rerender(
      <QueryClientProvider client={queryClient}>
        <TooltipProvider>
          <ToastProvider>
            <StateProvider initialState={INITIAL_STATE}>
              <StoreCapture />
              <HomeHost showHome={showHome} />
            </StateProvider>
          </ToastProvider>
        </TooltipProvider>
      </QueryClientProvider>,
    );
  };
  return { ...view, rerenderHome };
}

function store() {
  if (!activeStore) throw new Error("store is not mounted");
  return activeStore;
}

function editor() {
  return screen.getByTestId(DESCRIPTION_TEST_ID) as HTMLTextAreaElement;
}

function sendButton() {
  return screen.getByTestId(SEND_TEST_ID) as HTMLButtonElement;
}

function retryButton() {
  return screen.getByTestId(RETRY_TEST_ID) as HTMLButtonElement;
}

function storedReceipt() {
  const raw = window.sessionStorage.getItem(CREATION_STORAGE_KEY);
  return raw ? (JSON.parse(raw) as Record<string, unknown>) : null;
}

function storedDraftText() {
  const raw = window.sessionStorage.getItem(DRAFT_TEXT_STORAGE_KEY);
  return raw ? (JSON.parse(raw) as string) : "";
}

async function flush() {
  for (let round = 0; round < 3; round += 1) {
    await act(async () => {
      await Promise.resolve();
      await vi.advanceTimersByTimeAsync(0);
    });
  }
}

async function typeAndSend() {
  fireEvent.change(editor(), { target: { value: MESSAGE } });
  for (let attempt = 0; attempt < 20 && sendButton().disabled; attempt += 1) {
    await flush();
  }
  expect(sendButton().disabled).toBe(false);
  fireEvent.click(sendButton());
  await flush();
}

async function advance(ms: number) {
  await act(async () => {
    await vi.advanceTimersByTimeAsync(ms);
  });
}

async function sendAndTimeOut(stillHome: boolean) {
  startQuickChatMock.mockImplementation(() => never());
  const view = renderHome();
  await flush();
  await typeAndSend();
  const creationId = postedCreationId();
  if (!stillHome) {
    view.rerenderHome(false);
    view.rerenderHome(true);
  }
  await advance(HOME_REPLY_TIMEOUT_MS + 1_000);
  return { view, creationId };
}

beforeEach(() => {
  vi.useFakeTimers();
  window.sessionStorage.clear();
  window.localStorage.clear();
  activeStore = null;
  startQuickChatMock.mockReset();
  getQuickChatCreationMock.mockReset();
  listRemoteCredentialsMock.mockReset().mockResolvedValue({ auth_specs: [] });
  fetchExecutorAvailabilityMock.mockReset().mockResolvedValue({});
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

it("ignores a rejected reply after leaving Home while the lookup confirms the chat", async () => {
  const original = deferred<never>();
  startQuickChatMock.mockReturnValue(original.promise);
  const view = renderHome();
  await flush();
  await typeAndSend();
  const creationId = postedCreationId();
  expect(creationId).toBeTruthy();

  view.rerenderHome(false);
  expect(window.sessionStorage.getItem(ABANDONED_STORAGE_KEY)).toBe(creationId);
  view.rerenderHome(true);
  expect(editor().disabled).toBe(true);

  getQuickChatCreationMock.mockResolvedValue(completeResponse(creationId, "a"));
  original.reject(new Error("network down"));
  await flush();
  await flush();

  expect(startQuickChatMock).toHaveBeenCalledTimes(1);
  expect(getQuickChatCreationMock).toHaveBeenCalledWith(WORKSPACE_ID, creationId);
  expect(store().getState().quickChat.isOpen).toBe(false);
  expect(
    store()
      .getState()
      .quickChat.sessions.find((session) => session.creationId === creationId),
  ).toMatchObject({ sessionId: `${SESSION_ID}-a`, taskId: `${TASK_ID}-a` });
  expect(storedReceipt()).toBeNull();
  expect(storedDraftText()).toBe("");
  expect(screen.queryByTestId(STATUS_TEST_ID)).toBeNull();
  expect(editor().value).toBe("");
});

it("does not open a chat whose reply was rejected while away from Home", async () => {
  const original = deferred<never>();
  startQuickChatMock.mockReturnValue(original.promise);
  const view = renderHome();
  await flush();
  await typeAndSend();
  const creationId = postedCreationId();

  view.rerenderHome(false);
  original.reject(new Error("network down"));
  await flush();
  expect(getQuickChatCreationMock).not.toHaveBeenCalled();

  getQuickChatCreationMock.mockResolvedValue(completeResponse(creationId, "b"));
  view.rerenderHome(true);
  await flush();

  expect(startQuickChatMock).toHaveBeenCalledTimes(1);
  expect(getQuickChatCreationMock).toHaveBeenCalledTimes(1);
  expect(store().getState().quickChat.isOpen).toBe(false);
  expect(
    store()
      .getState()
      .quickChat.sessions.find((session) => session.creationId === creationId),
  ).toMatchObject({ sessionId: `${SESSION_ID}-b` });
  expect(storedReceipt()).toBeNull();
  expect(storedDraftText()).toBe("");
  expect(screen.queryByTestId(STATUS_TEST_ID)).toBeNull();
  expect(editor().value).toBe("");
});

it.each([
  { label: "stays on Home", stillHome: true },
  { label: "leaves and returns", stillHome: false },
])("bounds the reply wait and keeps the draft when the user $label", async ({ stillHome }) => {
  startQuickChatMock.mockImplementation(() => never());
  const view = renderHome();
  await flush();
  await typeAndSend();
  const creationId = postedCreationId();

  if (!stillHome) {
    view.rerenderHome(false);
    view.rerenderHome(true);
  }
  await advance(HOME_REPLY_TIMEOUT_MS - 1_000);
  expect(editor().disabled).toBe(true);
  expect(screen.queryByTestId(RETRY_TEST_ID)).toBeNull();

  await advance(2_000);
  expect(editor().disabled).toBe(false);
  expect(editor().value).toBe(MESSAGE);
  const status = screen.getByTestId(STATUS_TEST_ID);
  expect(status.textContent).toContain(HOME_NOTICE);
  expect(within(status).getAllByRole("button")).toHaveLength(1);
  expect(within(status).getByRole("button", { name: TRY_AGAIN })).toBe(retryButton());
  expect(retryButton().disabled).toBe(false);
  expect(screen.queryByTestId(CHECK_TEST_ID)).toBeNull();
  expect(sendButton().disabled).toBe(false);
  expect(getQuickChatCreationMock).not.toHaveBeenCalled();
  expect(startQuickChatMock).toHaveBeenCalledTimes(1);
  expect(store().getState().quickChat.isOpen).toBe(false);
  expect(store().getState().quickChat.sessions).toHaveLength(0);
  expect(storedReceipt()).toMatchObject({
    creationId,
    state: "unknown",
    replyTimedOut: true,
  });
});

it("opens the chat on Try again when the lookup reports the creation complete", async () => {
  const { creationId } = await sendAndTimeOut(true);
  getQuickChatCreationMock.mockResolvedValue(completeResponse(creationId, "d"));
  fireEvent.click(retryButton());
  await flush();

  expect(startQuickChatMock).toHaveBeenCalledTimes(1);
  expect(getQuickChatCreationMock).toHaveBeenCalledWith(WORKSPACE_ID, creationId);
  expect(store().getState().quickChat.isOpen).toBe(true);
  expect(store().getState().quickChat.activeSessionId).toBe(`${SESSION_ID}-d`);
  expect(storedReceipt()).toBeNull();
  expect(storedDraftText()).toBe("");
});

it("retries with the same creation identity and ignores the original late reply", async () => {
  const original = deferred<never>();
  const retryPost = deferred<never>();
  startQuickChatMock.mockReturnValueOnce(original.promise).mockReturnValueOnce(retryPost.promise);
  renderHome();
  await flush();
  await typeAndSend();
  const creationId = postedCreationId();
  await advance(HOME_REPLY_TIMEOUT_MS + 1_000);
  expect(retryButton().disabled).toBe(false);

  getQuickChatCreationMock.mockRejectedValue(new ApiError("not found", 404, null));
  fireEvent.click(retryButton());
  await flush();

  expect(startQuickChatMock).toHaveBeenCalledTimes(2);
  const retryRequest = startQuickChatMock.mock.calls[1]?.[1] as {
    creation_id?: string;
    prompt?: string;
  };
  expect(retryRequest.creation_id).toBe(creationId);
  expect(retryRequest.prompt).toBe(MESSAGE);
  expect(storedReceipt()).toMatchObject({ creationId, state: "submitting" });
  const receiptBeforeLateReply = storedReceipt();

  original.resolve(completeResponse(creationId, "original") as never);
  await flush();

  expect(startQuickChatMock).toHaveBeenCalledTimes(2);
  expect(getQuickChatCreationMock).toHaveBeenCalledTimes(1);
  expect(store().getState().quickChat.isOpen).toBe(false);
  expect(store().getState().quickChat.sessions).toHaveLength(0);
  expect(storedReceipt()).toEqual(receiptBeforeLateReply);
  expect(storedDraftText()).toBe(MESSAGE);
  expect(editor().value).toBe(MESSAGE);

  retryPost.reject(new Error("retry finished"));
  await flush();
});

it("ends a Retry with a never-resolving lookup and makes Retry usable again", async () => {
  const { creationId } = await sendAndTimeOut(true);
  getQuickChatCreationMock.mockImplementation(() => never());
  startQuickChatMock.mockImplementation(() => never());

  fireEvent.click(retryButton());
  await flush();
  expect(getQuickChatCreationMock).toHaveBeenCalledTimes(1);
  expect(startQuickChatMock).toHaveBeenCalledTimes(1);

  await advance(HOME_REPLY_TIMEOUT_MS - 1_000);
  expect(retryButton().disabled).toBe(true);
  await advance(2_000);
  expect(startQuickChatMock).toHaveBeenCalledTimes(2);
  expect(screen.queryByTestId(RETRY_TEST_ID)).toBeNull();

  await advance(HOME_REPLY_TIMEOUT_MS + 1_000);
  expect(retryButton().disabled).toBe(false);
  expect(storedReceipt()).toMatchObject({
    creationId,
    state: "unknown",
    replyTimedOut: true,
  });

  getQuickChatCreationMock.mockResolvedValue(completeResponse(creationId, "f"));
  fireEvent.click(retryButton());
  await flush();
  expect(startQuickChatMock).toHaveBeenCalledTimes(2);
  expect(store().getState().quickChat.isOpen).toBe(true);
  expect(store().getState().quickChat.activeSessionId).toBe(`${SESSION_ID}-f`);
});

it("uses the same creation from Send when the timed-out draft is unchanged", async () => {
  const original = deferred<unknown>();
  const retryPost = deferred<unknown>();
  startQuickChatMock.mockReturnValueOnce(original.promise).mockReturnValueOnce(retryPost.promise);
  renderHome();
  await flush();
  await typeAndSend();
  const creationId = postedCreationId();
  await advance(HOME_REPLY_TIMEOUT_MS + 1_000);
  expect(sendButton().disabled).toBe(false);

  getQuickChatCreationMock.mockRejectedValue(new ApiError("not found", 404, null));
  fireEvent.click(sendButton());
  await flush();

  expect(startQuickChatMock).toHaveBeenCalledTimes(2);
  const retryRequest = startQuickChatMock.mock.calls[1]?.[1] as {
    creation_id?: string;
    prompt?: string;
  };
  expect(retryRequest.creation_id).toBe(creationId);
  expect(retryRequest.prompt).toBe(MESSAGE);
  expect(getQuickChatCreationMock).toHaveBeenCalledWith(WORKSPACE_ID, creationId);
  expect(storedReceipt()).toMatchObject({ creationId, state: "submitting" });

  retryPost.resolve(completeResponse(creationId, "send"));
  await flush();
  expect(store().getState().quickChat.isOpen).toBe(true);
  expect(store().getState().quickChat.activeSessionId).toBe(`${SESSION_ID}-send`);
  expect(storedReceipt()).toBeNull();
  expect(storedDraftText()).toBe("");

  original.resolve(completeResponse(creationId, "late"));
  await flush();
  expect(startQuickChatMock).toHaveBeenCalledTimes(2);
  expect(store().getState().quickChat.activeSessionId).toBe(`${SESSION_ID}-send`);
});

it("blocks Send after editing the timed-out draft and preserves the edit through Try again", async () => {
  const { creationId } = await sendAndTimeOut(true);
  fireEvent.change(editor(), { target: { value: EDITED_MESSAGE } });
  expect(sendButton().disabled).toBe(true);
  expect(startQuickChatMock).toHaveBeenCalledTimes(1);

  getQuickChatCreationMock.mockResolvedValue(completeResponse(creationId, "edited"));
  fireEvent.click(screen.getByRole("button", { name: TRY_AGAIN }));
  await flush();

  expect(startQuickChatMock).toHaveBeenCalledTimes(1);
  expect(getQuickChatCreationMock).toHaveBeenCalledWith(WORKSPACE_ID, creationId);
  expect(store().getState().quickChat.isOpen).toBe(true);
  expect(store().getState().quickChat.activeSessionId).toBe(`${SESSION_ID}-edited`);
  expect(storedReceipt()).toBeNull();
  expect(storedDraftText()).toBe(EDITED_MESSAGE);
});

it("blocks Send after changing the agent while the timeout notice shows", async () => {
  const { creationId } = await sendAndTimeOut(true);
  expect(sendButton().disabled).toBe(false);
  fireEvent.click(screen.getByTestId("agent-profile-selector"));
  fireEvent.click(screen.getByRole("option", { name: /Second Agent/ }));
  expect(sendButton().disabled).toBe(true);
  expect(startQuickChatMock).toHaveBeenCalledTimes(1);

  getQuickChatCreationMock.mockResolvedValue(completeResponse(creationId, "agent"));
  fireEvent.click(screen.getByRole("button", { name: TRY_AGAIN }));
  await flush();

  expect(startQuickChatMock).toHaveBeenCalledTimes(1);
  expect(store().getState().quickChat.isOpen).toBe(true);
  expect(store().getState().quickChat.activeSessionId).toBe(`${SESSION_ID}-agent`);
});

it("opens the chat when a reply arrives on Home before the timeout", async () => {
  startQuickChatMock.mockImplementation(async (_workspaceId: string, request: unknown) => {
    const creationId = (request as { creation_id: string }).creation_id;
    return completeResponse(creationId, "g");
  });
  renderHome();
  await flush();
  await typeAndSend();

  expect(startQuickChatMock).toHaveBeenCalledTimes(1);
  expect(store().getState().quickChat.isOpen).toBe(true);
  expect(store().getState().quickChat.activeSessionId).toBe(`${SESSION_ID}-g`);
  expect(storedReceipt()).toBeNull();
  expect(storedDraftText()).toBe("");
});
