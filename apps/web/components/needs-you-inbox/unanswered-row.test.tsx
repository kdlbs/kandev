import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { Message } from "@/lib/types/http";
import type { InboxItem } from "@/lib/types/inbox";

const mocks = vi.hoisted(() => ({
  close: vi.fn(),
  lateAnswer: vi.fn(),
  list: vi.fn(),
  selectedTarget: vi.fn(),
}));

vi.mock("react-i18next", () => ({
  useTranslation: () => ({ t: (key: string) => key }),
}));

vi.mock("@/components/state-provider", () => ({
  useOptionalAppStoreApi: () => null,
  useAppStore: (selector: (state: { workspaces: { activeId: string } }) => unknown) =>
    selector({ workspaces: { activeId: "workspace-1" } }),
}));

vi.mock("@/lib/api/domains/inbox-api", () => ({
  closeUnansweredClarification: mocks.close,
  hideInboxItem: vi.fn(),
  listUnansweredClarifications: mocks.list,
  restoreInboxItem: vi.fn(),
}));

vi.mock("@/hooks/use-late-clarification-message", () => ({
  useLateClarificationMessage: (_source: Message, targetSessionId: string) => {
    mocks.selectedTarget(targetSessionId);
    return { send: mocks.lateAnswer, state: { status: "idle", snapshot: null } };
  },
}));

vi.mock("@kandev/ui/select", () => ({
  Select: ({
    value,
    onValueChange,
    disabled,
    children,
  }: {
    value: string;
    onValueChange: (value: string) => void;
    disabled?: boolean;
    children: ReactNode;
  }) => (
    <select
      aria-label="target session"
      data-testid="inbox-unanswered-target"
      value={value}
      disabled={disabled}
      onChange={(event) => onValueChange(event.currentTarget.value)}
    >
      {children}
    </select>
  ),
  SelectContent: ({ children }: { children: ReactNode }) => <>{children}</>,
  SelectItem: ({ value, children }: { value: string; children: ReactNode }) => (
    <option value={value}>{children}</option>
  ),
  SelectTrigger: ({ children }: { children: ReactNode }) => <>{children}</>,
  SelectValue: ({ placeholder }: { placeholder: string }) => (
    <option value="">{placeholder}</option>
  ),
}));

vi.mock("@/components/task/chat/clarification-panel-section", () => ({
  ClarificationPanelSection: ({
    messages,
    mode,
    onLateAnswer,
  }: {
    messages: Message[];
    mode?: "active" | "late";
    onLateAnswer?: (snapshot: { messages: Message[]; answers: [] }) => Promise<"sent">;
  }) => (
    <div data-testid="clarification-panel" data-mode={mode}>
      <button
        type="button"
        onClick={() => void onLateAnswer?.({ messages, answers: [] }).catch(() => undefined)}
      >
        Submit late answer
      </button>
    </div>
  ),
}));

import { UnansweredRow } from "./unanswered-row";

function item(): InboxItem {
  const message: Message = {
    id: "message-1",
    session_id: "session-original" as Message["session_id"],
    task_id: "task-1" as Message["task_id"],
    author_type: "agent",
    content: "",
    type: "clarification_request",
    created_at: "2026-12-31T12:00:00Z",
    metadata: {
      pending_id: "pending-1",
      question_id: "question-1",
      question_index: 0,
      question: {
        id: "question-1",
        title: "Choose a target",
        prompt: "Which target should the task use?",
        allow_custom_text: true,
        options: [{ option_id: "first", label: "The first target" }],
      },
    },
  } as Message;
  return {
    kind: "unanswered",
    key: "pending-1",
    revision: "session-original:pending-1",
    group: "waiting",
    task_id: "task-1",
    task_title: "Deploy service",
    session_id: "session-original",
    since: "2026-12-31T12:00:00Z",
    hidden: null,
    detail: [message],
  };
}

beforeEach(() => {
  mocks.close.mockReset().mockResolvedValue(undefined);
  mocks.lateAnswer.mockReset().mockResolvedValue("sent");
  mocks.selectedTarget.mockReset();
  mocks.list.mockReset().mockResolvedValue({
    bundles: [
      {
        pending_id: "pending-1",
        original_session_terminal: true,
        send_to_task_session_id: "session-current",
      },
    ],
  });
});

afterEach(() => cleanup());

describe("UnansweredRow", () => {
  it("requires and uses the available task session for a late answer", async () => {
    const onChanged = vi.fn();
    render(<UnansweredRow item={item()} onChanged={onChanged} />);

    fireEvent.click(screen.getByTestId("inbox-unanswered-answer"));
    await screen.findByTestId("inbox-unanswered-target");
    expect(screen.getByTestId("clarification-panel").getAttribute("data-mode")).toBe("late");
    expect(screen.getByRole("combobox").textContent).toContain("targetSessionPlaceholder");

    fireEvent.click(screen.getByRole("button", { name: "Submit late answer" }));
    expect(mocks.lateAnswer).not.toHaveBeenCalled();

    fireEvent.change(screen.getByRole("combobox"), { target: { value: "session-current" } });
    fireEvent.click(screen.getByRole("button", { name: "Submit late answer" }));

    await waitFor(() => expect(mocks.lateAnswer).toHaveBeenCalledTimes(1));
    expect(mocks.selectedTarget).toHaveBeenLastCalledWith("session-current");
    expect(mocks.lateAnswer).toHaveBeenCalledWith(
      expect.objectContaining({ messages: expect.any(Array) }),
      { closeUnansweredPendingId: "pending-1" },
    );
    expect(onChanged).toHaveBeenCalledTimes(1);
  });

  it("keeps the answer form unavailable until target details load", async () => {
    mocks.list.mockRejectedValueOnce(new Error("temporary read failure"));
    render(<UnansweredRow item={item()} onChanged={vi.fn()} />);

    fireEvent.click(screen.getByTestId("inbox-unanswered-answer"));
    expect((await screen.findByRole("alert")).textContent).toContain("targetSessionLoadFailed");
    expect(screen.queryByTestId("clarification-panel")).toBeNull();
  });
});
