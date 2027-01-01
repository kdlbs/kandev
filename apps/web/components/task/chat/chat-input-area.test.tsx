/* eslint-disable max-lines -- shared submit-handler mocks plus recovery admission cases. */
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, renderHook, screen } from "@testing-library/react";
import type { ReactNode } from "react";
import { planCommentRecovery } from "@/lib/plan-comment-recovery";
import { QueueAdmissionError, QueueFullError } from "@/lib/api/domains/queue-api";

const toastMock = vi.fn();
const handleSendMessageMock = vi.fn();
const fetchTaskMock = vi.hoisted(() => vi.fn());
const useKeyboardShortcutMock = vi.hoisted(() => vi.fn());
const MESSAGE_NOT_SENT_TITLE = "Message not sent";
let mockProceedStepName: string | null = null;
let mockQueuePopulated = false;

const mockState = {
  auth: { mode: "disabled", authenticated: true },
  system: { metrics: null },
  connection: { status: "connected" },
  turns: { activeBySession: { "session-1": "turn-1" } },
  environmentFreshnessBySession: {},
  environmentApplyPending: {},
  prepareProgress: { bySessionId: {} },
  taskSessions: { items: {} as Record<string, unknown> },
  userSettings: { keyboardShortcuts: {}, chatSubmitKey: "enter" },
  quickChat: { sessions: [] },
  kanban: { workflowId: null, tasks: [], steps: [] },
  kanbanMulti: { snapshots: {} },
  workflows: { items: [] },
  office: { tasks: { items: [] } },
};

vi.mock("@/components/task/chat/use-composer-prompt-suggestion", () => ({
  useComposerPromptSuggestion: () => ({ promptSuggestion: null }),
}));
vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: typeof mockState) => unknown) => selector(mockState),
  useAppStoreApi: () => ({ getState: () => mockState }),
}));

vi.mock("@/components/toast-provider", () => ({
  useToast: () => ({ toast: toastMock }),
}));

vi.mock("@/components/github/pr-status-chip", () => ({
  PRStatusChip: () => null,
}));

vi.mock("@/components/gitlab/mr-status-chip", () => ({
  MRStatusChip: () => null,
}));

vi.mock("@/components/integrations/registered-change-request-status", () => ({
  RegisteredChangeRequestStatus: () => null,
}));

vi.mock("@/components/task/share/share-button", () => ({
  ShareButton: () => null,
  shareableSessionStateClient: () => false,
}));

vi.mock("@/components/task/chat/chat-input-container", () => ({
  ChatInputContainer: ({ canSendNow }: { canSendNow?: boolean }) => (
    <textarea aria-label="Draft" data-send-now={String(canSendNow)} />
  ),
}));

vi.mock("@/lib/api/domains/kanban-api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/lib/api/domains/kanban-api")>()),
  fetchTask: fetchTaskMock,
}));

vi.mock("@/components/task/chat/queued-ghost-list", () => ({
  QueueAffordance: ({
    children,
    renderStatusBar,
    autoDeliveryBlocked,
  }: {
    children: ReactNode;
    renderStatusBar?: (queueChip: ReactNode) => ReactNode;
    autoDeliveryBlocked?: boolean;
  }) => (
    <>
      {renderStatusBar?.(null)}
      {mockQueuePopulated && (
        <aside data-testid="queue" data-blocked={String(autoDeliveryBlocked)}>
          Queued messages
        </aside>
      )}
      {children}
    </>
  ),
}));

vi.mock("./composer-agent-start-hint", () => ({
  ComposerAgentStartHint: () => null,
}));

vi.mock("./dynamic-route-recovery", () => ({
  DynamicRouteRecovery: () => null,
}));

vi.mock("./chat-status-bar", () => ({
  ComposerCIStatus: () => null,
  ChatStatusBar: (props: {
    nextStepName: string | null;
    isAgentBusy: boolean;
    hasPendingClarification: boolean;
  }) =>
    props.nextStepName && !props.isAgentBusy && !props.hasPendingClarification ? (
      <button type="button" data-testid="proceed-next-step" />
    ) : null,
  resolveStatusRowTaskId: (sessionTaskId: string | null, statusTaskId: string | null) =>
    sessionTaskId ?? statusTaskId,
}));

vi.mock("@/components/task/chat/todo-indicator", () => ({
  TodoIndicator: () => null,
}));

vi.mock("./pr-archive-banners", () => ({
  PRMergedBanner: () => null,
  PRClosedBanner: () => null,
}));

vi.mock("@/hooks/use-keyboard-shortcut", () => ({
  useKeyboardShortcut: useKeyboardShortcutMock,
}));

vi.mock("@/hooks/use-message-handler", () => ({
  buildTaskMentionsContext: vi.fn(),
  useMessageHandler: () => ({ handleSendMessage: handleSendMessageMock }),
}));

vi.mock("@/hooks/domains/kanban/use-plan-actions", () => ({
  usePlanActions: () => ({
    implementPlanHandler: vi.fn(),
    proceedStepName: mockProceedStepName,
    proceed: vi.fn(),
    isMoving: false,
  }),
}));

vi.mock("@/hooks/domains/session/use-executor-environment-availability", () => ({
  useExecutorEnvironmentAvailability: () => ({
    unavailable: false,
    status: null,
  }),
}));

vi.mock("@/lib/ws/connection", () => ({
  getWebSocketClient: () => ({ send: vi.fn() }),
  useWebSocketClient: () => ({ subscribeSystemMetrics: () => () => {} }),
}));

import { environmentLiveResource } from "@/hooks/domains/session/environment-live-resource";
import {
  ChatInputArea,
  resolveInputPlaceholder,
  useChatPanelHandlers,
  useSubmitHandler,
} from "./chat-input-area";

beforeEach(() => {
  handleSendMessageMock.mockReset();
  handleSendMessageMock.mockResolvedValue(undefined);
  useKeyboardShortcutMock.mockReset();
  fetchTaskMock.mockReset().mockResolvedValue({ workspace_id: "task-workspace" });
});

afterEach(() => {
  cleanup();
  mockProceedStepName = null;
  mockQueuePopulated = false;
  vi.restoreAllMocks();
  vi.clearAllMocks();
});

function panelState(overrides = {}) {
  return {
    resolvedSessionId: "session-1",
    taskId: "task-1",
    sessionModel: null,
    activeModel: null,
    isAgentBusy: false,
    activeDocument: null,
    planComments: [],
    previewFeedback: [],
    pendingPRFeedback: [],
    walkthroughComments: [],
    messageComments: [],
    contextFiles: [],
    prompts: [],
    markCommentsSent: vi.fn(),
    clearSessionPlanComments: vi.fn(),
    handleClearPRFeedback: vi.fn(),
    handleClearWalkthroughComments: vi.fn(),
    clearEphemeral: vi.fn(),
    consumeSubmittedEphemeral: vi.fn(),
    addContextFile: vi.fn(),
    planModeEnabled: false,
    planCommentMigration: {
      status: "complete",
      pendingCount: 0,
      failure: null,
      needsAttention: false,
      isReady: true,
      isBlocking: false,
      retry: vi.fn(),
    },
    ...overrides,
  } as never;
}

function composerPanelState(overrides = {}) {
  return {
    ...panelState(),
    hasPendingClarification: true,
    session: { id: "session-1", state: "WAITING_FOR_INPUT", pending_action: "clarification" },
    task: { id: "task-1", title: "Task" },
    taskDescription: "Task description",
    needsRecovery: false,
    planModeAvailable: true,
    mcpServers: [],
    mcpAttachmentHistory: [],
    isStarting: false,
    isQueueReady: true,
    inputMode: "direct",
    isPreparingEnvironment: false,
    isFailed: false,
    isCompleted: false,
    agentCommands: [],
    todoItems: [],
    pendingCommentsByFile: {},
    handleToggleContextFile: vi.fn(),
    handleAddContextFile: vi.fn(),
    contextItems: [],
    planContextEnabled: false,
    handlePlanModeChange: vi.fn(),
    ...overrides,
  } as never;
}

function composerElement(panelStateOverride = {}, hostOwnsDelivery = false) {
  mockProceedStepName = "Review";
  return (
    <ChatInputArea
      hostOwnsDelivery={hostOwnsDelivery}
      chatInputRef={{ current: null }}
      clarificationKey={0}
      onClarificationResolved={vi.fn()}
      handleSubmit={vi.fn()}
      handleCancelTurn={vi.fn().mockResolvedValue(undefined)}
      showRequestChangesTooltip={false}
      panelState={composerPanelState(panelStateOverride)}
      isSending={false}
    />
  );
}

function renderComposer(panelStateOverride = {}) {
  return render(composerElement(panelStateOverride));
}

it("keeps the composer mounted and focused as the queue fills and drains", () => {
  const view = renderComposer();
  const editor = screen.getByRole("textbox", { name: "Draft" });
  fireEvent.change(editor, { target: { value: "next draft" } });
  act(() => editor.focus());

  for (const populated of [true, false]) {
    mockQueuePopulated = populated;
    view.rerender(composerElement());
    expect(screen.getByRole("textbox", { name: "Draft" })).toBe(editor);
    expect((editor as HTMLTextAreaElement).value).toBe("next draft");
    expect(document.activeElement).toBe(editor);
  }
});

it.each(["direct", "queue"] as const)(
  "projects the derived %s input mode on the composer surface",
  (inputMode) => {
    renderComposer({ inputMode });

    expect(screen.getByTestId("chat-input-area").getAttribute("data-input-mode")).toBe(inputMode);
  },
);

describe("resolveInputPlaceholder", () => {
  it("invites queueing while a clarification remains pending", () => {
    expect(resolveInputPlaceholder(false, undefined, false, true, false)).toBe(
      "Queue instructions while the question is pending...",
    );
  });
});

it.each([
  ["a provider wait", { incarnation_id: "one", scope: "credential", code: "quota_limited" }, true],
  ["a cleared wait", null, false],
])("blocks automatic queue delivery during %s", (_name, wait, blocked) => {
  mockQueuePopulated = true;
  renderComposer({
    hasPendingClarification: false,
    session: { state: "WAITING_FOR_INPUT", metadata: { fixed_profile_resource_wait: wait } },
  });

  expect(screen.getByTestId("queue").getAttribute("data-blocked")).toBe(String(blocked));
});

// @covers AC-UI-COMPOSER-SEND-NOW-001.6
it.each([
  { name: "a running turn", session: { id: "session-1", state: "RUNNING" }, expected: true },
  { name: "an idle session", session: { state: "WAITING_FOR_INPUT" }, expected: false },
  { name: "a pending question", pending: true, expected: false },
  { name: "a host with its own delivery", hostOwnsDelivery: true, expected: false },
])(
  "offers Send now for $name: $expected",
  ({
    session = { id: "session-1", state: "RUNNING" },
    pending = false,
    hostOwnsDelivery = false,
    expected,
  }) => {
    render(composerElement({ session, hasPendingClarification: pending }, hostOwnsDelivery));

    expect(screen.getByRole("textbox", { name: "Draft" }).dataset.sendNow).toBe(String(expected));
  },
);

describe("ChatInputArea proceed visibility", () => {
  it("keeps proceed hidden until durable clarification hydration clears", () => {
    const { rerender } = renderComposer();

    expect(screen.queryByTestId("proceed-next-step")).toBeNull();

    rerender(
      <ChatInputArea
        chatInputRef={{ current: null }}
        clarificationKey={0}
        onClarificationResolved={vi.fn()}
        handleSubmit={vi.fn()}
        handleCancelTurn={vi.fn().mockResolvedValue(undefined)}
        showRequestChangesTooltip={false}
        panelState={composerPanelState({
          hasPendingClarification: false,
          session: { state: "WAITING_FOR_INPUT", pending_action: null },
        })}
        isSending={false}
      />,
    );

    expect(screen.getByTestId("proceed-next-step")).toBeTruthy();
  });
});

describe("useSubmitHandler", () => {
  it("reports accepted delivery", async () => {
    const { result } = renderHook(() => useSubmitHandler(panelState()));

    await expect(result.current.handleSubmit({ message: "hello" })).resolves.toBe(true);
  });

  it("shows a toast when sending fails", async () => {
    vi.spyOn(console, "error").mockImplementation(() => undefined);
    handleSendMessageMock.mockRejectedValueOnce(new Error("WebSocket request timed out"));
    const { result } = renderHook(() => useSubmitHandler(panelState()));

    await act(async () => {
      await result.current.handleSubmit({ message: "hello" });
    });

    expect(toastMock).toHaveBeenCalledWith({
      title: "Message send status unknown",
      description:
        "The connection dropped or timed out. Refresh the task to confirm whether it went through.",
      variant: "error",
    });
  });
});

describe("useChatPanelHandlers", () => {
  it("can disable the global focus shortcut for embedded panels", () => {
    renderHook(() =>
      useChatPanelHandlers("session-1", { current: null }, { enableFocusShortcut: false }),
    );

    expect(useKeyboardShortcutMock).toHaveBeenCalledWith(
      expect.anything(),
      expect.anything(),
      expect.objectContaining({ enabled: false }),
    );
  });
});

describe("useSubmitHandler environment recheck", () => {
  // @covers AC-PLATFORM-IDLE-LIVE-UPDATES-005.5
  it("sends the prompt without waiting for the environment refresh or failing on its error", async () => {
    let resolveRefresh!: () => void;
    const pendingRefresh = new Promise<void>((resolve) => {
      resolveRefresh = resolve;
    });
    const refresh = vi
      .spyOn(environmentLiveResource, "refresh")
      .mockReturnValueOnce(pendingRefresh)
      .mockRejectedValueOnce(new Error("environment read failed"));
    const { result } = renderHook(() => useSubmitHandler(panelState()));

    await expect(result.current.handleSubmit({ message: "hello" })).resolves.toBe(true);
    expect(refresh).toHaveBeenCalledWith(expect.anything(), "task-1", "session-1");
    expect(handleSendMessageMock).toHaveBeenCalledTimes(1);

    await act(async () => {
      resolveRefresh();
      await pendingRefresh;
    });
    await expect(result.current.handleSubmit({ message: "again" })).resolves.toBe(true);
    expect(refresh).toHaveBeenCalledTimes(2);
    expect(toastMock).not.toHaveBeenCalled();
  });
});

describe("useSubmitHandler routing", () => {
  it("queues through the shared handler instead of preview onSend while clarification is pending", async () => {
    const onSend = vi.fn();
    const { result } = renderHook(() =>
      useSubmitHandler(panelState({ pendingClarification: { id: "clarification-1" } }), onSend),
    );

    await act(async () => {
      await result.current.handleSubmit({ message: "queued instruction" });
    });

    expect(onSend).not.toHaveBeenCalled();
    expect(handleSendMessageMock).toHaveBeenCalledWith({ message: "queued instruction" });
  });

  it("uses preview onSend when no clarification is pending", async () => {
    const onSend = vi.fn();
    const { result } = renderHook(() => useSubmitHandler(panelState(), onSend));

    await act(async () => {
      await result.current.handleSubmit({ message: "direct preview message" });
    });

    expect(onSend).toHaveBeenCalledWith({ message: "direct preview message" });
    expect(handleSendMessageMock).not.toHaveBeenCalled();
  });

  it("does not clear composer side effects when admission reports unsuccessful", async () => {
    const consumeSubmittedEphemeral = vi.fn();
    handleSendMessageMock.mockResolvedValueOnce(false);
    const { result } = renderHook(() =>
      useSubmitHandler(
        panelState({
          contextFiles: [{ path: "src", name: "src", isDirectory: true }],
          consumeSubmittedEphemeral,
        }),
      ),
    );

    await act(async () => {
      await result.current.handleSubmit({ message: "keep this draft" });
    });

    expect(consumeSubmittedEphemeral).not.toHaveBeenCalled();
  });
});

describe("useSubmitHandler plan mode", () => {
  it("uses the normal send path in plan mode", async () => {
    const onSend = vi.fn();
    const { result } = renderHook(() =>
      useSubmitHandler(panelState({ planModeEnabled: true }), onSend),
    );

    await act(async () => {
      await result.current.handleSubmit({ message: "plan-mode instruction" });
    });

    expect(onSend).toHaveBeenCalledWith({ message: "plan-mode instruction" });
    expect(handleSendMessageMock).not.toHaveBeenCalled();
    expect(toastMock).not.toHaveBeenCalled();
  });
});

describe("useSubmitHandler task plan comments", () => {
  it.each(["idle", "retrying", "failed"] as const)(
    "accepts plain Send with no identified drafts during %s recovery",
    async (status) => {
      const { result } = renderHook(() =>
        useSubmitHandler(
          panelState({
            planCommentMigration: {
              ...planCommentRecovery({ status, pendingCount: 0, failure: "transient" }),
              retry: vi.fn(),
            },
          }),
        ),
      );
      await act(async () => {
        await expect(result.current.handleSubmit({ message: "Send my message" })).resolves.toBe(
          true,
        );
      });
      expect(handleSendMessageMock).toHaveBeenCalledWith({ message: "Send my message" });
      expect(toastMock).not.toHaveBeenCalled();
    },
  );
  it.each(["transient", "conflict", "rejected"] as const)(
    "preserves blocked delivery without promising retries for %s recovery",
    async (failure) => {
      const { result } = renderHook(() =>
        useSubmitHandler(
          panelState({
            planCommentMigration: {
              status: "failed",
              pendingCount: 1,
              failure,
              needsAttention: true,
              isReady: false,
              isBlocking: true,
              retry: vi.fn(),
            },
          }),
        ),
      );

      await act(async () => {
        await expect(result.current.handleSubmit({ message: "Keep my draft" })).resolves.toBe(
          false,
        );
      });

      expect(handleSendMessageMock).not.toHaveBeenCalled();
      expect(toastMock).toHaveBeenCalledWith({
        title: MESSAGE_NOT_SENT_TITLE,
        description: "Saved plan comments are still being restored. Your message is kept.",
        variant: "error",
      });
    },
  );
});

describe("useSubmitHandler task feedback references", () => {
  it("submits displayed IDs and versions without clearing the shared snapshot locally", async () => {
    const clearSessionPlanComments = vi.fn();
    const comment = {
      id: "plan-comment-1",
      taskId: "task-1",
      planId: "plan-1",
      version: 3,
      text: "Split this step.",
      selectedText: "Large step",
    };
    const { result } = renderHook(() =>
      useSubmitHandler(
        panelState({
          planComments: [comment],
          clearSessionPlanComments,
          planCommentMigration: {
            ...planCommentRecovery({ status: "failed", pendingCount: 0, failure: "transient" }),
            retry: vi.fn(),
          },
        }),
      ),
    );

    await act(async () => {
      await result.current.handleSubmit({ message: "Please continue." });
    });

    expect(handleSendMessageMock).toHaveBeenCalledWith({
      message: "Please continue.",
      planCommentRefs: [{ id: "plan-comment-1", version: 3 }],
    });
    expect(clearSessionPlanComments).not.toHaveBeenCalled();
  });

  it("freezes the displayed preview feedback versions for the shared send", async () => {
    const { result } = renderHook(() =>
      useSubmitHandler(
        panelState({
          previewFeedback: [
            {
              id: "preview-1",
              version: 6,
              kind: "text",
              comment: "Keep this runtime text",
            },
          ],
        }),
      ),
    );

    await act(async () => {
      await result.current.handleSubmit({ message: "" });
    });

    expect(handleSendMessageMock).toHaveBeenCalledWith({
      message: "",
      previewFeedbackRefs: [{ id: "preview-1", version: 6 }],
    });
  });
});

describe("useSubmitHandler recovery admission", () => {
  afterEach(() => {
    mockState.taskSessions.items = {};
  });

  async function submitDuringRecovery(recovery: Record<string, unknown>) {
    mockState.taskSessions.items = {
      "session-1": {
        id: "session-1",
        task_id: "task-1",
        state: "WAITING_FOR_INPUT",
        started_at: "2026-12-23T10:00:00Z",
        updated_at: "2026-12-23T10:00:00Z",
        recovery_summary: {
          task_id: "task-1",
          session_id: "session-1",
          generation: 1,
          revision: 1,
          workspace_lifetime: "resource",
          output_recovery: "journaled",
          offline_cancellation: "supported",
          connection: "reconnecting",
          history_integrity: "unverified",
          turn_disposition: "unknown",
          safe_action: "none",
          stage: "checking",
          recheck_allowed: true,
          ...recovery,
        },
      },
    };
    const { result } = renderHook(() => useSubmitHandler(panelState()));
    await act(async () => {
      await expect(result.current.handleSubmit({ message: "keep draft" })).resolves.toBe(false);
    });
    expect(handleSendMessageMock).not.toHaveBeenCalled();
  }

  it("blocks dispatch without clearing the draft while recovery is checking", async () => {
    await submitDuringRecovery({});
    expect(toastMock).not.toHaveBeenCalled();
  });

  // @covers AC-PLATFORM-REMOTE-CONTINUITY-005.12
  it("names the reason when recovery refuses the session", async () => {
    await submitDuringRecovery({ reason: "owner_mismatch" });
    expect(toastMock).toHaveBeenCalledWith({
      title: MESSAGE_NOT_SENT_TITLE,
      description: "The saved session belongs to a different owner.",
      variant: "error",
    });
  });
});

describe("useSubmitHandler deterministic failures", () => {
  it.each([
    ["connection-unavailable", "Connection unavailable. Reconnect and try again."],
    ["session-unavailable", "The selected session is not available for input."],
  ])("reports deterministic %s preflight failures as not sent", async (code, message) => {
    vi.spyOn(console, "error").mockImplementation(() => undefined);
    const error = Object.assign(new Error(message), {
      name: "MessageSendError",
      code,
    });
    handleSendMessageMock.mockRejectedValueOnce(error);
    const { result } = renderHook(() => useSubmitHandler(panelState()));

    await act(async () => {
      await result.current.handleSubmit({ message: "hello" });
    });

    expect(toastMock).toHaveBeenCalledWith({
      title: MESSAGE_NOT_SENT_TITLE,
      description: message,
      variant: "error",
    });
  });
});

describe("useSubmitHandler queue admission failures", () => {
  it("shows localized capacity feedback for a rejected queue admission", async () => {
    vi.spyOn(console, "error").mockImplementation(() => undefined);
    handleSendMessageMock.mockRejectedValueOnce(new QueueFullError(10, 10));
    const { result } = renderHook(() => useSubmitHandler(panelState()));

    await act(async () => {
      await result.current.handleSubmit({ message: "keep this draft" });
    });

    expect(toastMock).toHaveBeenCalledWith({
      title: MESSAGE_NOT_SENT_TITLE,
      description: "The message queue is full. Wait for the next turn to drain.",
      variant: "error",
    });
  });

  it("shows localized identity feedback without exposing the server diagnostic", async () => {
    vi.spyOn(console, "error").mockImplementation(() => undefined);
    handleSendMessageMock.mockRejectedValueOnce(new QueueAdmissionError("identity-conflict"));
    const { result } = renderHook(() => useSubmitHandler(panelState()));

    await act(async () => {
      await result.current.handleSubmit({ message: "keep this draft" });
    });

    expect(toastMock).toHaveBeenCalledWith({
      title: MESSAGE_NOT_SENT_TITLE,
      description: "This draft was already submitted with different content.",
      variant: "error",
    });
  });
});

describe("useSubmitHandler message comments", () => {
  it("keeps agent message comments pending when sending fails", async () => {
    vi.spyOn(console, "error").mockImplementation(() => undefined);
    const markCommentsSent = vi.fn();
    handleSendMessageMock.mockRejectedValueOnce(new Error("send failed"));
    const { result } = renderHook(() =>
      useSubmitHandler(
        panelState({
          messageComments: [{ id: "comment-1" }],
          markCommentsSent,
        }),
      ),
    );

    await act(async () => {
      await result.current.handleSubmit({ message: "hello" });
    });

    expect(markCommentsSent).not.toHaveBeenCalled();
  });

  it("includes each agent message comment once and marks it sent after success", async () => {
    const markCommentsSent = vi.fn();
    const comment = {
      id: "comment-1",
      selectedText: "settled answer",
      text: "Please expand this.",
    };
    const { result } = renderHook(() =>
      useSubmitHandler(
        panelState({
          messageComments: [comment],
          markCommentsSent,
        }),
      ),
    );

    await act(async () => {
      await result.current.handleSubmit({ message: "hello" });
    });

    const [{ message: sentMessage }] = handleSendMessageMock.mock.calls[0] as [{ message: string }];
    expect(sentMessage.match(/### Agent Message Comments/g)).toHaveLength(1);
    expect(sentMessage).toContain("> settled answer");
    expect(sentMessage).toContain("> Please expand this.");
    expect(markCommentsSent).toHaveBeenCalledWith(["comment-1"]);
  });
});

describe("context file send retention", () => {
  it("keeps ephemeral context files when sending fails", async () => {
    vi.spyOn(console, "error").mockImplementation(() => undefined);
    const consumeSubmittedEphemeral = vi.fn();
    handleSendMessageMock.mockRejectedValueOnce(new Error("send failed"));
    const { result } = renderHook(() =>
      useSubmitHandler(
        panelState({
          contextFiles: [{ path: "src", name: "src", isDirectory: true }],
          consumeSubmittedEphemeral,
        }),
      ),
    );

    await act(async () => {
      await result.current.handleSubmit({ message: "hello" });
    });

    expect(consumeSubmittedEphemeral).not.toHaveBeenCalled();
  });

  it("clears ephemeral context files after a successful send", async () => {
    const consumeSubmittedEphemeral = vi.fn();
    handleSendMessageMock.mockResolvedValueOnce(undefined);
    const { result } = renderHook(() =>
      useSubmitHandler(
        panelState({
          contextFiles: [{ path: "src", name: "src", isDirectory: true }],
          consumeSubmittedEphemeral,
        }),
      ),
    );

    await act(async () => {
      await result.current.handleSubmit({ message: "hello" });
    });

    expect(consumeSubmittedEphemeral).toHaveBeenCalledWith("session-1", [
      { path: "src", name: "src", isDirectory: true },
    ]);
  });
});
