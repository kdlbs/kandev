import { afterEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import type { ComponentProps, ReactNode } from "react";
import { StateProvider } from "@/components/state-provider";
import {
  sessionId as toSessionId,
  taskId as toTaskId,
  type Message,
  type TaskSession,
} from "@/lib/types/http";
import { continueTurnErrorMessageID } from "@/hooks/use-continue-turn-error";
import type { TaskStatusSummary } from "@/lib/types/task-status-summary";
import { ActionMessage } from "./action-message";
import { TransientRetryNotice } from "./transient-retry-notice";
import { STORAGE_FAILURE_CODE } from "./interruption-recovery-feedback";
import {
  StoreFailureNotice,
  latestStorageFailureRowId,
  type StoreFailureState,
} from "./store-failure-notice";
import type { ActionMeta } from "./action-message-details";

const sendMessageRequestMock = vi.hoisted(() => vi.fn());
const dismissTaskTurnErrorMock = vi.hoisted(() => vi.fn());
const copyToClipboardMock = vi.hoisted(() => vi.fn());
const requestMock = vi.hoisted(() => vi.fn());

vi.mock("@/hooks/message-request", () => ({
  sendMessageRequest: sendMessageRequestMock,
}));
vi.mock("@/lib/api/domains/task-turn-error-api", () => ({
  dismissTaskTurnError: dismissTaskTurnErrorMock,
}));
vi.mock("@/lib/utils/copy-to-clipboard", () => ({
  copyToClipboard: copyToClipboardMock,
}));
vi.mock("@/lib/ws/connection", () => ({
  getWebSocketClient: () => ({ request: requestMock }),
}));
vi.mock("@/components/toast-provider", () => ({
  useToast: () => ({ toast: vi.fn() }),
}));

const TASK_ID = "task-1";
const SESSION_ID = "session-1";
const STAMP = "failure-store-1";
const TIME = "2026-12-30T12:00:00Z";
const DIAGNOSTIC = "Internal error: Failed to execute statement";
const NOTICE_TEST_ID = "store-failure-notice";
const PAUSED_TEXT = "The agent paused unexpectedly.";
const CONTINUE_NAME = "Continue";
const RETRYING_STATE: StoreFailureState = "retrying";
const DATA_STATE_ATTR = "data-state";

function session(overrides: Partial<TaskSession> = {}): TaskSession {
  return {
    id: toSessionId(SESSION_ID),
    task_id: toTaskId(TASK_ID),
    state: "WAITING_FOR_INPUT",
    started_at: TIME,
    updated_at: TIME,
    ...overrides,
  };
}

function retryingMessage(overrides: Partial<Message> = {}): Message {
  return {
    id: "retry-store-1",
    session_id: toSessionId(SESSION_ID),
    task_id: toTaskId(TASK_ID),
    author_type: "system",
    content: "Provider temporarily unavailable. Retrying in 5s (attempt 1/5)",
    type: "status",
    created_at: "2026-12-30T11:59:00Z",
    metadata: {
      variant: "warning",
      retrying: true,
      failure_code: STORAGE_FAILURE_CODE,
      attempt: 1,
      max_attempts: 5,
      retry_in_seconds: 5,
      actions: [
        {
          type: "ws_request",
          label: "Cancel",
          icon: "x",
          test_id: "recovery-cancel-retry-button",
          params: {
            method: "session.recover",
            payload: { task_id: TASK_ID, session_id: SESSION_ID, action: "cancel_retry" },
          },
        },
      ],
    },
    ...overrides,
  } as Message;
}

function stoppedMetadata(overrides: Partial<ActionMeta> = {}): ActionMeta {
  return {
    variant: "error",
    failure_code: STORAGE_FAILURE_CODE,
    failure_scope: "turn",
    runtime_retained: true,
    recovery_actions: false,
    provider_error: {
      source: "acp_prompt",
      provider_id: "opencode-acp",
      error_kind: "opencode.session_store_failure",
      rpc_code: -32603,
      message: DIAGNOSTIC,
    },
    ...overrides,
  };
}

function stoppedMessage(overrides: Partial<Message> = {}): Message {
  return {
    id: STAMP,
    session_id: toSessionId(SESSION_ID),
    task_id: toTaskId(TASK_ID),
    author_type: "agent",
    content: DIAGNOSTIC,
    type: "status",
    created_at: "2026-12-30T12:00:00Z",
    metadata: stoppedMetadata(),
    ...overrides,
  } as Message;
}

function wrapper({
  sessionOverride = session(),
  messages = [] as Message[],
}: {
  sessionOverride?: TaskSession;
  messages?: Message[];
} = {}) {
  return function Wrapper({ children }: { children: ReactNode }) {
    return (
      <StateProvider
        initialState={{
          taskSessions: { items: { [SESSION_ID]: sessionOverride } },
          messages: { bySession: { [SESSION_ID]: messages }, metaBySession: {} },
          queue: {
            bySessionId: {},
            metaBySessionId: {},
            activeOperationBySessionId: {},
            nextOperationGeneration: 0,
          },
        }}
      >
        {children}
      </StateProvider>
    );
  };
}

function renderNotice(
  state: StoreFailureState,
  metadata: ActionMeta,
  options: Parameters<typeof wrapper>[0] & { messageId?: string; stamp?: string } = {},
) {
  const messages = options.messages ?? [
    state === RETRYING_STATE ? retryingMessage() : stoppedMessage(),
  ];
  return render(
    <StoreFailureNotice
      state={state}
      metadata={metadata}
      taskId={TASK_ID}
      sessionId={SESSION_ID}
      messageId={options.messageId ?? (state === RETRYING_STATE ? "retry-store-1" : STAMP)}
      stamp={options.stamp ?? (state === "stopped" ? STAMP : undefined)}
      diagnosticFallback={DIAGNOSTIC}
    />,
    { wrapper: wrapper({ ...options, messages }) },
  );
}

function actionWrapper(messages: Message[], sessionOverride = session()) {
  const summary = {
    turn_error: {
      session_id: SESSION_ID,
      message_id: STAMP,
      stamp: STAMP,
      occurred_at: TIME,
      preview: DIAGNOSTIC,
    },
  } as unknown as TaskStatusSummary;
  const initialState = {
    taskSessions: { items: { [SESSION_ID]: sessionOverride } },
    messages: { bySession: { [SESSION_ID]: messages }, metaBySession: {} },
    queue: {
      bySessionId: {},
      metaBySessionId: {},
      activeOperationBySessionId: {},
      nextOperationGeneration: 0,
    },
    kanban: { workflowId: null, steps: [], tasks: [{ id: TASK_ID, statusSummary: summary }] },
  } as unknown as ComponentProps<typeof StateProvider>["initialState"];
  return function Wrapper({ children }: { children: ReactNode }) {
    return <StateProvider initialState={initialState}>{children}</StateProvider>;
  };
}

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  sendMessageRequestMock.mockResolvedValue(undefined);
  dismissTaskTurnErrorMock.mockResolvedValue({ dismissed: true });
  copyToClipboardMock.mockResolvedValue(true);
  requestMock.mockResolvedValue({});
});

describe("StoreFailureNotice retrying", () => {
  it("renders the quiet reconnecting row with only Cancel", async () => {
    renderNotice(RETRYING_STATE, retryingMessage().metadata as ActionMeta);
    const row = screen.getByTestId(NOTICE_TEST_ID);
    expect(row.getAttribute(DATA_STATE_ATTR)).toBe(RETRYING_STATE);
    expect(row.textContent).toContain("Reconnecting…");
    expect(row.textContent).not.toContain("attempt");
    expect(row.textContent).not.toContain("5s");
    expect(row.textContent).not.toContain("Provider temporarily unavailable");
    expect(screen.getByTestId("store-failure-spinner")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Cancel" })).toBeTruthy();

    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
    });
    await waitFor(() =>
      expect(requestMock).toHaveBeenCalledWith("session.recover", {
        task_id: TASK_ID,
        session_id: SESSION_ID,
        action: "cancel_retry",
      }),
    );
  });
});

describe("StoreFailureNotice stopped", () => {
  it("reveals the raw diagnostic, Copy, and Dismiss from Details", async () => {
    renderNotice("stopped", stoppedMetadata());
    const row = screen.getByTestId(NOTICE_TEST_ID);
    expect(row.textContent).toContain(PAUSED_TEXT);
    expect(screen.getByRole("button", { name: "Details" })).toBeTruthy();
    expect(screen.getByRole("button", { name: CONTINUE_NAME })).toBeTruthy();
    expect(screen.queryByTestId("store-failure-details")).toBeNull();

    fireEvent.click(screen.getByRole("button", { name: "Details" }));
    expect(screen.getByTestId("store-failure-diagnostic").textContent).toBe(DIAGNOSTIC);
    expect(screen.getByRole("button", { name: "Copy" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Dismiss" })).toBeTruthy();

    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: "Copy" }));
    });
    expect(copyToClipboardMock).toHaveBeenCalledWith(DIAGNOSTIC);
    await waitFor(() => expect(screen.getByRole("status").textContent).toContain("Details copied"));

    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: "Dismiss" }));
    });
    await waitFor(() => expect(dismissTaskTurnErrorMock).toHaveBeenCalledWith(TASK_ID, STAMP));
  });

  it("sends one visible continue from the stopped row", async () => {
    const accepted = stoppedMessage({
      id: continueTurnErrorMessageID(SESSION_ID, STAMP),
      author_type: "user",
      content: "continue",
    });
    sendMessageRequestMock.mockResolvedValue(accepted);
    renderNotice("stopped", stoppedMetadata());
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: CONTINUE_NAME }));
    });
    expect(sendMessageRequestMock).toHaveBeenCalledWith({
      taskId: TASK_ID,
      resolvedSessionId: SESSION_ID,
      clientMessageId: continueTurnErrorMessageID(SESSION_ID, STAMP),
      finalMessage: "continue",
      modelToSend: undefined,
      planMode: false,
      observedTurnErrorStamp: STAMP,
    });
    await waitFor(() => expect(screen.queryByRole("button", { name: CONTINUE_NAME })).toBeNull());
  });

  it("hides Continue when the session cannot accept a prompt", () => {
    renderNotice("stopped", stoppedMetadata(), {
      sessionOverride: session({ state: "RUNNING" }),
    });
    expect(screen.getByText(PAUSED_TEXT)).toBeTruthy();
    expect(screen.queryByRole("button", { name: CONTINUE_NAME })).toBeNull();
  });

  it("renders only the latest storage failure row after reload", () => {
    const olderRetrying = retryingMessage();
    const newerStopped = stoppedMessage();
    const messages = [olderRetrying, newerStopped];
    render(
      <>
        <StoreFailureNotice
          state={RETRYING_STATE}
          metadata={olderRetrying.metadata as ActionMeta}
          taskId={TASK_ID}
          sessionId={SESSION_ID}
          messageId={olderRetrying.id}
        />
        <StoreFailureNotice
          state="stopped"
          metadata={newerStopped.metadata as ActionMeta}
          taskId={TASK_ID}
          sessionId={SESSION_ID}
          messageId={newerStopped.id}
          stamp={STAMP}
        />
      </>,
      { wrapper: wrapper({ messages }) },
    );
    const rows = screen.getAllByTestId(NOTICE_TEST_ID);
    expect(rows).toHaveLength(1);
    expect(rows[0].getAttribute(DATA_STATE_ATTR)).toBe("stopped");
    expect(latestStorageFailureRowId(messages)).toBe(newerStopped.id);
  });

  it("ignores impossible calendar timestamps when selecting the latest row", () => {
    const valid = stoppedMessage({
      id: "valid-row",
      updated_at: "2026-12-30T11:00:00Z",
    });
    const malformed = stoppedMessage({
      id: "malformed-row",
      updated_at: "2027-02-30T00:00:00Z",
    });
    expect(latestStorageFailureRowId([valid, malformed])).toBe(valid.id);
    expect(latestStorageFailureRowId([malformed, valid])).toBe(valid.id);
  });
});

describe("StoreFailureNotice Continue failure", () => {
  it("says so when Continue fails and leaves it available", async () => {
    sendMessageRequestMock.mockRejectedValue(new Error("offline"));
    renderNotice("stopped", stoppedMetadata());
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: CONTINUE_NAME }));
    });
    const alert = await screen.findByTestId("store-failure-continue-error");
    expect(alert.textContent).not.toBe("");
    expect(screen.getByRole("button", { name: CONTINUE_NAME }).hasAttribute("disabled")).toBe(
      false,
    );
  });
});

describe("StoreFailureNotice other failures", () => {
  it("keeps the existing retry card for other failure codes", () => {
    const metadata = {
      ...(retryingMessage().metadata as ActionMeta),
      failure_code: "network_unavailable",
    };
    render(<TransientRetryNotice metadata={metadata} taskId={TASK_ID} />, {
      wrapper: wrapper(),
    });
    expect(screen.getByTestId("transient-retry-card")).toBeTruthy();
    expect(screen.queryByTestId(NOTICE_TEST_ID)).toBeNull();
  });
});

describe("ActionMessage storage failure integration", () => {
  it("renders the retrying row while a storage continuation is running", () => {
    const message = retryingMessage();
    message.metadata = { ...(message.metadata as ActionMeta), recovery_mode: "continue" };
    render(<ActionMessage comment={message} />, {
      wrapper: actionWrapper([message], session({ state: "RUNNING" })),
    });
    const row = screen.getByTestId(NOTICE_TEST_ID);
    expect(row.getAttribute(DATA_STATE_ATTR)).toBe(RETRYING_STATE);
    expect(row.textContent).toContain("Reconnecting…");
    expect(screen.queryByTestId("transient-retry-card")).toBeNull();
  });

  it("hides the reconnecting row while a storage replay is running", () => {
    const message = retryingMessage();
    message.metadata = { ...(message.metadata as ActionMeta), recovery_mode: "replay" };
    render(<ActionMessage comment={message} />, {
      wrapper: actionWrapper([message], session({ state: "RUNNING" })),
    });
    expect(screen.queryByTestId(NOTICE_TEST_ID)).toBeNull();
  });

  it("shows the reconnecting row while a storage replay waits", () => {
    const message = retryingMessage();
    message.metadata = { ...(message.metadata as ActionMeta), recovery_mode: "replay" };
    render(<ActionMessage comment={message} />, {
      wrapper: actionWrapper([message], session({ state: "WAITING_FOR_INPUT" })),
    });
    expect(screen.getByTestId(NOTICE_TEST_ID).getAttribute(DATA_STATE_ATTR)).toBe(RETRYING_STATE);
  });

  it("derives the stopped row stamp from the task turn error attention", async () => {
    const message = stoppedMessage();
    const accepted = {
      ...stoppedMessage({
        id: continueTurnErrorMessageID(SESSION_ID, STAMP),
        author_type: "user",
        content: "continue",
      }),
      metadata: {},
    };
    sendMessageRequestMock.mockResolvedValue(accepted);
    render(<ActionMessage comment={message} />, {
      wrapper: actionWrapper([message]),
    });
    const row = screen.getByTestId(NOTICE_TEST_ID);
    expect(row.textContent).toContain(PAUSED_TEXT);
    await act(async () => {
      fireEvent.click(within(row).getByRole("button", { name: CONTINUE_NAME }));
    });
    await waitFor(() => expect(sendMessageRequestMock).toHaveBeenCalled());
    fireEvent.click(within(row).getByRole("button", { name: "Details" }));
    expect(within(row).getByTestId("store-failure-diagnostic").textContent).toBe(DIAGNOSTIC);
    expect(within(row).getByRole("button", { name: "Dismiss" })).toBeTruthy();
  });
});
