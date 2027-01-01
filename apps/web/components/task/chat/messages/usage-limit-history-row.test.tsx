import { afterEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { StateProvider } from "@/components/state-provider";
import { i18n } from "@/lib/i18n";
import type { AppState } from "@/lib/state/store";
import {
  sessionId as toSessionId,
  taskId as toTaskId,
  type Message,
  type TaskSession,
} from "@/lib/types/http";
import { RecoveryHistory } from "./action-message-recovery-history";
import type { ActionMeta } from "./action-message-details";

const sendMessageMock = vi.hoisted(() => vi.fn());

vi.mock("@/hooks/message-request", () => ({ sendMessageRequest: sendMessageMock }));
vi.mock("@/components/toast-provider", () => ({ useToast: () => ({ toast: vi.fn() }) }));

const CONTINUE_BUTTON_TEST_ID = "turn-error-continue-button";
const FUTURE_RESET_AT = "2099-12-24T19:00:00Z";

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  sendMessageMock.mockReset().mockResolvedValue(undefined);
});

function renderUsageLimitHistory(resetAt: string) {
  const sessionId = toSessionId("usage-limit-session");
  const taskId = toTaskId("usage-limit-task");
  const failureAt = "2026-05-30T00:00:00Z";
  const resumedAt = "2026-05-30T00:01:00Z";
  const comment = {
    id: "quota-failure-message",
    session_id: sessionId,
    task_id: taskId,
    author_type: "agent",
    type: "status",
    content: "ACP v2 agent reported a foreground error",
    created_at: failureAt,
    metadata: {
      recovery_actions: true,
      error_stamp: "quota-failure",
      failure_kind: "provider_quota_limited",
      provider_name: "Claude",
      model_id: "sonnet",
      reset_at: resetAt,
      attempt_id: "resume-12",
      execution_id: "00000000-0000-4000-8000-000000000001",
      error_output: "You've hit your 5-hour limit · resets 8pm (UTC)",
    },
  } as Message;
  const boot = {
    ...comment,
    id: "resumed-agent-boot",
    type: "script_execution",
    content: "",
    created_at: resumedAt,
    metadata: { script_type: "agent_boot", is_resuming: true, status: "exited", exit_code: 0 },
  } as Message;
  const sessionMetadata = {
    last_agent_error: {
      message: "Agent encountered an error",
      stamp: "quota-failure",
      scope: "session",
      occurred_at: failureAt,
      dismissed_at: resumedAt,
    },
    recovery_resolutions: [
      { error_stamp: "quota-failure", resolved_at: resumedAt, attempt_id: "resume-12" },
    ],
  };
  const initialState: Partial<AppState> = {
    taskSessions: {
      items: {
        [sessionId]: {
          id: sessionId,
          task_id: taskId,
          state: "WAITING_FOR_INPUT",
          started_at: failureAt,
          updated_at: resumedAt,
          metadata: sessionMetadata,
        } as TaskSession,
      },
    },
    messages: { bySession: { [sessionId]: [comment, boot] }, metaBySession: {} },
  };
  const rowMetadata = comment.metadata as ActionMeta;
  render(<RecoveryHistory comment={comment} metadata={rowMetadata} />, {
    wrapper: ({ children }) => (
      <StateProvider initialState={initialState}>{children}</StateProvider>
    ),
  });
  return comment;
}

describe("usage-limit recovery history", () => {
  // @covers AC-AGENTS-CLAUDE-SESSION-LIMIT-001.16, AC-AGENTS-CLAUDE-SESSION-LIMIT-001.17
  it("names the limit, keeps details closed and shows the resumed row's details", () => {
    renderUsageLimitHistory(FUTURE_RESET_AT);

    const history = screen.getByTestId("session-recovery-history");
    expect(history.textContent).toContain("Claude usage limit reached. The turn did not finish.");
    expect(history.textContent).not.toContain("ACP v2 agent reported a foreground error");
    expect(screen.queryByTestId("session-recovery-resolved")).toBeNull();
    expect(screen.queryByTestId("session-recovery-dismissed")).toBeNull();
    expect(screen.queryByTestId("usage-limit-history-details")).toBeNull();
    expect(screen.queryByTestId("turn-error-dismiss-button")).toBeNull();
    expect(screen.getByTestId("usage-limit-history-details-summary").textContent).toBe(
      "Show details",
    );

    fireEvent.click(screen.getByTestId("usage-limit-history-details-summary"));
    const details = screen.getByTestId("usage-limit-history-details");
    expect(details.textContent).toContain("You've hit your 5-hour limit · resets 8pm (UTC)");
    expect(details.textContent).toContain("Model: sonnet");
    expect(details.textContent).toContain("Occurred: 2026-05-30T00:00:00Z");
    expect(details.textContent).toContain("Attempt: resume-12");
    expect(details.textContent).toContain("Execution: 00000000-0000-4000-8000-000000000001");
    expect(details.querySelector("button")).toBeNull();
  });

  it("keeps Japanese sentence punctuation inside the translated sentence", async () => {
    await i18n.changeLanguage("ja");
    try {
      renderUsageLimitHistory(FUTURE_RESET_AT);
      expect(screen.getByTestId("usage-limit-history-sentence").textContent).toBe(
        "Claude の使用量上限に達しました。このターンは完了しませんでした。",
      );
    } finally {
      cleanup();
      await i18n.changeLanguage("en");
    }
  });

  it.each(["2026-05-29T00:00:00Z", FUTURE_RESET_AT])(
    "offers Continue independently of reset time %s and submits one visible message",
    async (resetAt) => {
      const comment = renderUsageLimitHistory(resetAt);
      let resolveSend: (value: unknown) => void = () => {};
      sendMessageMock.mockImplementation(() => new Promise((resolve) => (resolveSend = resolve)));

      await act(async () => {
        fireEvent.click(screen.getByTestId(CONTINUE_BUTTON_TEST_ID));
        fireEvent.click(screen.getByTestId(CONTINUE_BUTTON_TEST_ID));
      });

      expect(sendMessageMock).toHaveBeenCalledTimes(1);
      expect(sendMessageMock).toHaveBeenCalledWith(
        expect.objectContaining({ finalMessage: "continue", taskId: comment.task_id }),
      );
      await act(async () => resolveSend(undefined));
    },
  );

  it("keeps Continue after a rejected send and shows feedback", async () => {
    sendMessageMock.mockRejectedValueOnce(new Error("network"));
    renderUsageLimitHistory("2099-12-24T19:00:00Z");

    fireEvent.click(screen.getByTestId(CONTINUE_BUTTON_TEST_ID));

    await waitFor(() => {
      expect(screen.getByRole("status").textContent).toContain("Could not continue the turn");
    });
    expect(screen.getByTestId(CONTINUE_BUTTON_TEST_ID)).toBeTruthy();
  });
});
