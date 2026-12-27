import { afterEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import type { ComponentProps, ReactNode } from "react";
import { StateProvider } from "@/components/state-provider";
import {
  sessionId as toSessionId,
  taskId as toTaskId,
  type Message,
  type TaskSession,
} from "@/lib/types/http";
import type { TaskStatusSummary } from "@/lib/types/task-status-summary";
import { continueTurnErrorMessageID } from "@/hooks/use-continue-turn-error";
import {
  CODEX_CYBERSECURITY_POLICY_NOTICE,
  CODEX_FOREGROUND_FAILURE_TEXT,
} from "@/lib/codex-policy-warning";
import { ActionMessage } from "./action-message";

const sendMessageRequestMock = vi.hoisted(() => vi.fn());
const acknowledgementFailureMock = vi.hoisted(() => vi.fn());

vi.mock("@/hooks/message-request", () => ({
  sendMessageRequest: sendMessageRequestMock,
}));
vi.mock("@/lib/task-turn-error-feedback", () => ({
  notifyTurnErrorAcknowledgementFailure: acknowledgementFailureMock,
}));
vi.mock("@/lib/api/domains/task-turn-error-api", () => ({
  dismissTaskTurnError: vi.fn().mockResolvedValue({ dismissed: true }),
}));
vi.mock("@/components/toast-provider", () => ({
  useToast: () => ({ toast: vi.fn() }),
}));

const TASK_ID = "task-1";
const CONTINUE_TEST_ID = "turn-error-continue-button";
const DISMISS_TEST_ID = "turn-error-dismiss-button";
const TURN_ERROR_ACTIONS_TEST_ID = "turn-error-actions";
const PROVIDER_QUOTA_RECOVERY_TEST_ID = "provider-quota-recovery";
const CLAUDE_QUOTA_MESSAGE =
  "You've hit your 5-hour limit · resets 8pm (Europe/Prague) · out of usage credits";

const SESSION_ID = "session-1";
const STAMP = "failure-current";
const TIME = "2026-05-02T00:00:00Z";

function errorMessage(overrides: Partial<Message> = {}): Message {
  return {
    id: STAMP,
    session_id: toSessionId(SESSION_ID),
    task_id: toTaskId(TASK_ID),
    author_type: "agent",
    type: "error",
    content: "Selected model is at capacity. Please try a different model.",
    created_at: TIME,
    metadata: {
      variant: "error",
      failure_scope: "turn",
      runtime_retained: true,
      recovery_actions: false,
      recovery_disposition: "refused",
    },
    ...overrides,
  };
}

function turnError(message: Message, overrides: Partial<TaskStatusSummary> = {}) {
  return {
    turn_error: {
      session_id: SESSION_ID,
      message_id: message.id,
      stamp: STAMP,
      occurred_at: TIME,
      preview: "Selected model is at capacity.",
    },
    ...overrides,
  } as unknown as TaskStatusSummary;
}

function claudeQuotaError(overrides: Partial<Message> = {}): Message {
  return errorMessage({
    content: "ACP v2 agent reported a foreground error",
    metadata: {
      variant: "error",
      failure_scope: "turn",
      runtime_retained: true,
      recovery_actions: false,
      failure_kind: "provider_quota_limited",
      provider_name: "Claude",
      model_id: "claude-opus-5-6",
      reset_at: "2026-12-24T19:00:00Z",
      error_output: CLAUDE_QUOTA_MESSAGE,
      provider_error: {
        source: "acp_prompt",
        provider_id: "claude-acp",
        error_kind: "rate_limit",
        rpc_code: -32003,
      },
    },
    ...overrides,
  });
}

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

function renderMessage(
  message: Message,
  {
    sessionOverride = session(),
    summary = turnError(message),
    messages = [] as Message[],
  }: {
    sessionOverride?: TaskSession;
    summary?: TaskStatusSummary;
    messages?: Message[];
  } = {},
) {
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
  const wrapper = ({ children }: { children: ReactNode }) => (
    <StateProvider initialState={initialState}>{children}</StateProvider>
  );
  return render(<ActionMessage comment={message} />, { wrapper });
}

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe("ActionMessage Dismiss and continue", () => {
  it("offers continuation before dismissal for the current same-session error", () => {
    renderMessage(errorMessage());
    const actionGroup = screen.getByTestId(TURN_ERROR_ACTIONS_TEST_ID);
    const buttons = Array.from(actionGroup.querySelectorAll("button"));
    expect(buttons.map((button) => button.dataset.testid)).toEqual([
      CONTINUE_TEST_ID,
      DISMISS_TEST_ID,
    ]);
  });

  it("submits exact continue content, acknowledges the observed stamp, and retires the action", async () => {
    const message = errorMessage();
    const accepted = {
      ...message,
      id: continueTurnErrorMessageID(SESSION_ID, STAMP),
      author_type: "user",
      content: "continue",
    } as Message;
    sendMessageRequestMock.mockResolvedValue(accepted);
    renderMessage(message);
    await act(async () => {
      fireEvent.click(screen.getByTestId(CONTINUE_TEST_ID));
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
    expect(acknowledgementFailureMock).toHaveBeenCalledWith(undefined);
    await waitFor(() => expect(screen.queryByTestId(CONTINUE_TEST_ID)).toBeNull());
    expect(screen.getByTestId(DISMISS_TEST_ID)).toBeTruthy();
  });

  it("does not offer continuation for a historical error", () => {
    const historical = errorMessage({ id: "failure-old" });
    renderMessage(historical, {
      summary: turnError(errorMessage(), { turn_error: undefined }),
    });
    expect(screen.queryByTestId(TURN_ERROR_ACTIONS_TEST_ID)).toBeNull();
    expect(screen.queryByTestId(CONTINUE_TEST_ID)).toBeNull();
  });

  it("does not offer continuation for another session's attention", () => {
    const message = errorMessage();
    renderMessage(message, {
      summary: {
        turn_error: {
          session_id: "sibling-session",
          message_id: message.id,
          stamp: STAMP,
          occurred_at: TIME,
          preview: "Sibling failed",
        },
      } as unknown as TaskStatusSummary,
    });
    expect(screen.queryByTestId(TURN_ERROR_ACTIONS_TEST_ID)).toBeNull();
  });

  it("keeps dismissal but removes continuation while another foreground turn runs", () => {
    renderMessage(errorMessage(), { sessionOverride: session({ state: "RUNNING" }) });
    expect(screen.queryByTestId(CONTINUE_TEST_ID)).toBeNull();
    expect(screen.getByTestId(DISMISS_TEST_ID)).toBeTruthy();
  });

  it("keeps dismissal but removes continuation during automatic retry waiting", () => {
    const message = errorMessage();
    renderMessage(message, {
      messages: [
        {
          ...message,
          id: "retry-notice",
          session_id: toSessionId(SESSION_ID),
          type: "status",
          metadata: { retrying: true },
        } as Message,
      ],
    });
    expect(screen.queryByTestId(CONTINUE_TEST_ID)).toBeNull();
    expect(screen.getByTestId(DISMISS_TEST_ID)).toBeTruthy();
  });
});

describe("ActionMessage Claude quota card recovery controls", () => {
  it("keeps continuation and dismissal inside the current typed quota card", () => {
    renderMessage(claudeQuotaError());

    const card = screen.getByTestId(PROVIDER_QUOTA_RECOVERY_TEST_ID);
    expect(card.textContent).toContain("Claude usage limit reached");
    const actionGroup = screen.getByTestId(TURN_ERROR_ACTIONS_TEST_ID);
    expect(card.contains(actionGroup)).toBe(true);
    const buttons = Array.from(actionGroup.querySelectorAll("button"));
    expect(buttons.map((button) => button.dataset.testid)).toEqual([
      CONTINUE_TEST_ID,
      DISMISS_TEST_ID,
    ]);
  });

  it("keeps historical typed quota cards without live recovery controls", () => {
    const historical = claudeQuotaError({ id: "failure-old" });
    renderMessage(historical, {
      summary: turnError(claudeQuotaError(), { turn_error: undefined }),
    });

    const card = screen.getByTestId(PROVIDER_QUOTA_RECOVERY_TEST_ID);
    expect(card.className).toContain("border-border/60");
    expect(card.className).not.toContain("border-amber-500/25");
    expect(screen.queryByTestId(TURN_ERROR_ACTIONS_TEST_ID)).toBeNull();
    expect(screen.queryByTestId(CONTINUE_TEST_ID)).toBeNull();
    expect(screen.queryByTestId(DISMISS_TEST_ID)).toBeNull();
  });
});

function policyWarningMessage(overrides: Partial<Message> = {}): Message {
  return errorMessage({
    content: CODEX_FOREGROUND_FAILURE_TEXT,
    metadata: {
      variant: "error",
      failure_scope: "turn",
      runtime_retained: true,
      recovery_actions: false,
      recovery_disposition: "refused",
      agent_id: "codex-acp",
      codex_policy_warning: true,
    },
    ...overrides,
  });
}

// @covers AC-PLATFORM-TURN-CONTINUITY-005.13
describe("ActionMessage Codex policy warning", () => {
  it("renders one accessible warning, safe provider link, and manual controls", () => {
    renderMessage(policyWarningMessage());
    const warning = screen.getByTestId("codex-policy-warning");
    expect(warning.getAttribute("role")).toBe("alert");
    expect(warning.textContent).toContain(CODEX_CYBERSECURITY_POLICY_NOTICE);
    expect(warning.textContent).not.toContain(CODEX_FOREGROUND_FAILURE_TEXT);
    const link = screen.getByRole("link") as HTMLAnchorElement;
    expect(link.href).toBe("https://platform.openai.com/settings/organization/status-and-access");
    expect(link.target).toBe("_blank");
    expect(link.rel).toBe("noopener noreferrer");
    const actionGroup = screen.getByTestId(TURN_ERROR_ACTIONS_TEST_ID);
    const buttons = Array.from(actionGroup.querySelectorAll("button"));
    expect(buttons.map((button) => button.dataset.testid)).toEqual([
      CONTINUE_TEST_ID,
      DISMISS_TEST_ID,
    ]);
  });

  it("keeps exact continue behavior for the paired warning row", async () => {
    const message = policyWarningMessage();
    const accepted = {
      ...message,
      id: continueTurnErrorMessageID(SESSION_ID, STAMP),
      author_type: "user",
      content: "continue",
    } as Message;
    sendMessageRequestMock.mockResolvedValue(accepted);
    renderMessage(message);
    await act(async () => {
      fireEvent.click(screen.getByTestId(CONTINUE_TEST_ID));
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
    await waitFor(() => expect(screen.queryByTestId(CONTINUE_TEST_ID)).toBeNull());
    expect(screen.getByTestId(DISMISS_TEST_ID)).toBeTruthy();
  });

  it("retains the explanation without live controls for acknowledged history", () => {
    const message = policyWarningMessage({ id: "failure-old" });
    renderMessage(message, {
      summary: turnError(policyWarningMessage(), { turn_error: undefined }),
    });
    const warning = screen.getByTestId("codex-policy-warning");
    expect(warning.textContent).toContain(CODEX_CYBERSECURITY_POLICY_NOTICE);
    expect(screen.queryByTestId(TURN_ERROR_ACTIONS_TEST_ID)).toBeNull();
    expect(screen.queryByTestId(CONTINUE_TEST_ID)).toBeNull();
    expect(screen.queryByTestId(DISMISS_TEST_ID)).toBeNull();
  });
});
