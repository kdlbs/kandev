import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { MessageSendError } from "@/lib/chat/message-send-error";
import type { Message } from "@/lib/types/http";
import type { InboxItem } from "@/lib/types/inbox";

const mocks = vi.hoisted(() => ({
  recordAnswer: vi.fn(),
  submitCollected: vi.fn(),
  sendLateAnswer: vi.fn(),
  closeUnanswered: vi.fn(),
  listUnanswered: vi.fn(),
  admissionSend: vi.fn(),
  admissionState: { status: "idle", context: null } as {
    status: "idle" | "sending" | "sent" | "queued" | "error";
    context: unknown;
  },
  clarificationState: {
    submitState: "idle" as "idle" | "submitting" | "ok" | "error" | "expired",
    lastResult: null as null | { state: "error"; errorCode?: string },
  },
}));

vi.mock("@/components/state-provider", () => ({
  useOptionalAppStoreApi: () => null,
  useAppStore: (selector: (state: { workspaces: { activeId: string } }) => unknown) =>
    selector({ workspaces: { activeId: "workspace-1" } }),
}));

vi.mock("@/hooks/use-late-clarification-message", () => ({
  useLateClarificationMessage: () => ({ send: mocks.sendLateAnswer, state: "idle" }),
}));

vi.mock("@/hooks/use-message-handler", () => ({
  useMessageHandler: () => ({ handleSendMessageWithOutcome: vi.fn() }),
}));

vi.mock("@/hooks/use-session-message-admission", () => ({
  useSessionMessageAdmission: () => ({
    send: mocks.admissionSend,
    state: mocks.admissionState,
  }),
}));

vi.mock("@/hooks/domains/session/use-clarification-group", () => ({
  useClarificationGroup: () => ({
    submitState: mocks.clarificationState.submitState,
    lastResult: mocks.clarificationState.lastResult,
    lateAnswerState: "idle",
    recordAnswer: mocks.recordAnswer,
    submitCollected: mocks.submitCollected,
    retry: vi.fn(),
  }),
}));

vi.mock("@/lib/api/domains/inbox-api", () => ({
  closeUnansweredClarification: mocks.closeUnanswered,
  hideInboxItem: vi.fn(),
  listUnansweredClarifications: mocks.listUnanswered,
  restoreInboxItem: vi.fn(),
}));

vi.mock("@/components/task/chat/clarification-panel-section", () => ({
  ClarificationPanelSection: ({
    messages,
    anchorRef,
    mode,
  }: {
    messages: Message[];
    anchorRef?: { current: HTMLElement | null };
    mode?: "active" | "late";
  }) => (
    <div
      data-testid="shared-clarification-panel"
      data-question-count={messages.length}
      data-anchor-testid={anchorRef?.current?.getAttribute("data-testid") ?? ""}
      data-mode={mode ?? "active"}
    />
  ),
}));

import { InboxRow, type InboxPRTask } from "./inbox-row";

const TASK_TITLE = "Deploy service";
const ASK_TEST_ID = "inbox-ask-agent";
const PR_NAME = "acme/app #21";
const OPEN_TASK = "Open task";
const CREATED_AT = "2026-12-31T12:00:00Z";

function message(id: string, index: number, allowCustomText = false): Message {
  return {
    id,
    session_id: "session-1" as Message["session_id"],
    task_id: "task-1" as Message["task_id"],
    author_type: "agent",
    content: "",
    type: "clarification_request",
    created_at: CREATED_AT,
    metadata: {
      pending_id: "pending-1",
      question_id: `question-${index + 1}`,
      question_index: index,
      question: {
        id: `question-${index + 1}`,
        title: `Question ${index + 1}`,
        prompt: `Choose for question ${index + 1}`,
        allow_custom_text: allowCustomText,
        options: [{ option_id: `option-${index + 1}`, label: `Option ${index + 1}` }],
      },
    },
  } as Message;
}

function questionItem(messages: Message[]): InboxItem {
  return {
    kind: "question",
    key: "pending-1",
    revision: "session-1:revision-1",
    group: "blocking",
    task_id: "task-1",
    task_title: TASK_TITLE,
    session_id: "session-1",
    since: CREATED_AT,
    hidden: null,
    detail: messages,
  };
}

function recoveryItem(reason: string): InboxItem {
  return {
    kind: "recovery",
    key: "recovery-1",
    revision: "session-1:recovery-1",
    group: "blocking",
    task_id: "task-1",
    task_title: TASK_TITLE,
    session_id: "session-1",
    since: CREATED_AT,
    hidden: null,
    detail: { reason },
  };
}

function permissionItem(): InboxItem {
  return {
    kind: "permission",
    key: "session-1:request-1",
    revision: "session-1:request-1",
    group: "blocking",
    task_id: "task-1",
    task_title: TASK_TITLE,
    session_id: "session-1",
    since: CREATED_AT,
    hidden: null,
    detail: {
      id: "pending-1",
      kind: "permission",
      task_id: "task-1",
      session_id: "session-1",
      request_id: "request-1",
      title: "Run the requested command?",
      tool_call_id: "tool-call-1",
      action_type: "command",
      options: [{ option_id: "allow-once", label: "Allow once", kind: "allow_once" }],
    },
  };
}

function unansweredItem(messages: Message[]): InboxItem {
  return {
    kind: "unanswered",
    key: "pending-1",
    revision: "session-1:pending-1",
    group: "waiting",
    task_id: "task-1",
    task_title: TASK_TITLE,
    session_id: "session-1",
    since: CREATED_AT,
    hidden: null,
    detail: messages,
  };
}

beforeEach(() => {
  mocks.recordAnswer.mockReset();
  mocks.submitCollected.mockReset().mockResolvedValue(undefined);
  mocks.sendLateAnswer.mockReset();
  mocks.closeUnanswered.mockReset().mockResolvedValue(undefined);
  mocks.listUnanswered.mockReset().mockResolvedValue({
    bundles: [
      { pending_id: "pending-1", original_session_terminal: false, send_to_task_session_id: null },
    ],
  });
  mocks.admissionSend
    .mockReset()
    .mockResolvedValue({ outcome: "sent", clientMessageId: "message-1" });
  mocks.admissionState = { status: "idle", context: null };
  mocks.clarificationState = { submitState: "idle", lastResult: null };
});

afterEach(() => cleanup());

describe("InboxRow clarification answers", () => {
  it("submits a simple choice through the shared clarification group", () => {
    render(<InboxRow item={questionItem([message("message-1", 0)])} onChanged={vi.fn()} />);

    fireEvent.click(screen.getByTestId("inbox-quick-answer"));

    const answer = { question_id: "question-1", selected_options: ["option-1"] };
    expect(mocks.recordAnswer).toHaveBeenCalledWith("question-1", answer);
    expect(mocks.submitCollected).toHaveBeenCalledWith({ "question-1": answer });
    expect(screen.queryByText("Write an answer")).toBeNull();
  });

  it("opens the shared panel for a multi-question bundle and anchors it to the row", () => {
    render(
      <InboxRow
        item={questionItem([message("message-1", 0), message("message-2", 1)])}
        onChanged={vi.fn()}
      />,
    );

    expect(screen.queryByTestId("inbox-quick-answer")).toBeNull();
    fireEvent.click(screen.getByTestId("needs-you-inbox-row-toggle"));

    const panel = screen.getByTestId("shared-clarification-panel");
    expect(panel.getAttribute("data-question-count")).toBe("2");
    expect(panel.getAttribute("data-anchor-testid")).toBe("needs-you-inbox-row");
  });

  it("keeps quick choices when custom text is disabled", () => {
    render(<InboxRow item={questionItem([message("message-1", 0, false)])} onChanged={vi.fn()} />);

    expect(screen.getByTestId("inbox-quick-answer")).not.toBeNull();
    expect(screen.queryByText("Write an answer")).toBeNull();
  });

  it("shows restore guidance on a collapsed row and hides its duplicate when expanded", () => {
    mocks.clarificationState = {
      submitState: "error",
      lastResult: { state: "error", errorCode: "session_resuming" },
    };
    render(<InboxRow item={questionItem([message("message-1", 0)])} onChanged={vi.fn()} />);

    expect(
      screen.getByText(
        "The session is still resuming. Your answer is kept. Try again in a moment.",
      ),
    ).toBeTruthy();
    const retry = screen.getByRole("button", { name: "Retry" });
    expect(retry.className).toContain("min-h-11");

    fireEvent.click(screen.getByTestId("needs-you-inbox-row-toggle"));
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("keeps the Inbox message for a failure without restore guidance", () => {
    mocks.clarificationState = { submitState: "error", lastResult: { state: "error" } };
    render(<InboxRow item={questionItem([message("message-1", 0)])} onChanged={vi.fn()} />);

    expect(screen.getByRole("alert").textContent).toContain("Could not send this answer.");
  });
});

describe("InboxRow recovery items", () => {
  it("identifies the item kind and explains a known recovery reason", () => {
    const { container } = render(
      <InboxRow item={recoveryItem("native_state_missing")} onChanged={vi.fn()} />,
    );

    expect(
      container.querySelector('[data-testid="inbox-item-row"]')?.getAttribute("data-kind"),
    ).toBe("recovery");
    expect(screen.getByText("The saved agent state is missing.")).not.toBeNull();
    expect(screen.queryByText("native_state_missing")).toBeNull();
  });

  it("uses general recovery guidance for an unknown reason", () => {
    render(<InboxRow item={recoveryItem("future_reason")} onChanged={vi.fn()} />);

    expect(screen.getByText("The agent needs attention before it can continue.")).not.toBeNull();
    expect(screen.queryByText("future_reason")).toBeNull();
  });
});

describe("InboxRow permission items", () => {
  it("opens the shared permission answer card from the row", () => {
    render(<InboxRow item={permissionItem()} onChanged={vi.fn()} />);

    expect(screen.queryByTestId("permission-answer")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Review" }));

    expect(screen.getByTestId("permission-answer")).not.toBeNull();
    expect(screen.getByTestId("inbox-permission-answer-region").textContent).toContain(
      "Run the requested command?",
    );
    expect(screen.getByRole("button", { name: "Allow once" })).not.toBeNull();
  });
});

describe("InboxRow unanswered items", () => {
  it("opens the late-answer form and closes only the unanswered question", async () => {
    const changed = vi.fn();
    render(<InboxRow item={unansweredItem([message("message-1", 0)])} onChanged={changed} />);

    fireEvent.click(screen.getByRole("button", { name: "Answer" }));
    await vi.waitFor(() =>
      expect(screen.getByTestId("shared-clarification-panel").getAttribute("data-mode")).toBe(
        "late",
      ),
    );

    fireEvent.click(screen.getByRole("button", { name: "Close question" }));
    await vi.waitFor(() => expect(mocks.closeUnanswered).toHaveBeenCalledWith("pending-1"));
    expect(changed).toHaveBeenCalledTimes(1);
  });
});

function pullRequestItem({
  fixSessionId = "session-1",
  reasons = ["merge_conflict", "unresolved_threads"] as const,
}: {
  fixSessionId?: string;
  reasons?: readonly ("merge_conflict" | "unresolved_threads" | "review_requested")[];
} = {}): InboxPRTask {
  return {
    kind: "pull_request",
    key: "task-1",
    revision: "task-1:revision-1",
    group: "waiting",
    task_id: "task-1",
    task_title: "Deploy service",
    session_id: fixSessionId,
    since: "",
    hidden: null,
    fix_session_id: fixSessionId,
    prs_incomplete: false,
    prs: [
      {
        association_id: "pr-21",
        github_host: "github.com",
        owner: "acme",
        repo: "app",
        number: 21,
        url: "https://github.com/acme/app/pull/21",
        head_sha: "head-21",
        reasons: reasons.map((kind) => ({
          kind,
          stale: false,
          observed_at: CREATED_AT,
        })),
      },
    ],
  };
}

describe("InboxRow text", () => {
  it("puts what is needed first, then the task, type, and age", () => {
    render(<InboxRow item={permissionItem()} onChanged={vi.fn()} />);

    const text = screen.getByTestId("inbox-row-text").textContent ?? "";
    expect(text).toMatch(/^Run the requested command\?Deploy service · Permission · /);
    expect(screen.getByTestId("inbox-row-age").textContent).not.toBe("");
  });

  it("counts the questions of a bundle instead of naming its type", () => {
    render(
      <InboxRow
        item={questionItem([message("message-1", 0), message("message-2", 1)])}
        onChanged={vi.fn()}
      />,
    );

    expect(screen.getByTestId("inbox-row-text").textContent).toContain(
      "Choose for question 1Deploy service · 2 questions · ",
    );
    expect(screen.getByRole("button", { name: "Answer" })).not.toBeNull();
  });

  it("shows each pull request reason once and no age", () => {
    const item = pullRequestItem();
    item.prs[0].reasons[1].stale = true;
    item.prs[0].reasons[1].previous_head_sha = "abcdef123456";
    item.prs_incomplete = true;
    render(<InboxRow item={item} onChanged={vi.fn()} />);

    expect(screen.getAllByText("Merge conflict")).toHaveLength(1);
    expect(screen.getByTestId("inbox-row-text").textContent).toBe(
      "Deploy serviceacme/app #21 · Merge conflict · Unresolved threads (last known) " +
        "Commit abcdef1; current status unknownMore pull request status is unavailable.",
    );
    expect(screen.getByRole("link", { name: PR_NAME }).getAttribute("href")).toBe(item.prs[0].url);
    expect(screen.queryByTestId("inbox-row-age")).toBeNull();
  });

  it("names a pull request without a provider link when its URL is unavailable", () => {
    const item = pullRequestItem();
    item.prs[0].url = "";
    render(<InboxRow item={item} onChanged={vi.fn()} />);

    expect(screen.getByText(PR_NAME)).not.toBeNull();
    expect(screen.queryByRole("link", { name: PR_NAME })).toBeNull();
  });
});

describe("InboxRow main action", () => {
  it("is Open task for a row that has nothing to do in place", () => {
    render(
      <InboxRow item={pullRequestItem({ reasons: ["review_requested"] })} onChanged={vi.fn()} />,
    );

    const open = screen.getByRole("link", { name: OPEN_TASK });
    expect(open.hasAttribute("data-inbox-main-action")).toBe(true);
    expect(open.className).not.toContain("max-md:hidden");
  });

  it("moves Open task to the menu on a phone when the row has its own action", () => {
    render(<InboxRow item={pullRequestItem()} onChanged={vi.fn()} />);

    const open = screen.getByRole("link", { name: OPEN_TASK });
    expect(open.hasAttribute("data-inbox-main-action")).toBe(false);
    expect(open.className).toContain("max-md:hidden");
  });

  it("does not offer snooze for a pull request item without a stable revision", () => {
    const item = pullRequestItem();
    item.revision = "";
    render(<InboxRow item={item} onChanged={vi.fn()} />);

    fireEvent.click(screen.getByTestId("inbox-row-actions"));

    expect(screen.queryByRole("menuitem", { name: /Snooze/ })).toBeNull();
  });

  it("offers only Restore and Open task for a snoozed row", () => {
    const item = pullRequestItem();
    item.hidden = { state: "snoozed", snooze_until: "2099-01-01T00:00:00Z" };
    render(<InboxRow item={item} hidden onChanged={vi.fn()} />);

    expect(screen.getByTestId("inbox-restore")).not.toBeNull();
    expect(screen.getByRole("link", { name: OPEN_TASK })).not.toBeNull();
    expect(screen.queryByTestId(ASK_TEST_ID)).toBeNull();
    expect(screen.queryByTestId("inbox-row-actions")).toBeNull();
  });
});

describe("InboxRow pull request repair action", () => {
  it("sends one prompt naming each current fixable pull request reason", async () => {
    const changed = vi.fn();
    render(<InboxRow item={pullRequestItem()} onChanged={changed} />);

    fireEvent.click(screen.getByTestId(ASK_TEST_ID));
    await vi.waitFor(() => expect(mocks.admissionSend).toHaveBeenCalledTimes(1));
    expect(mocks.admissionSend).toHaveBeenCalledWith({
      message:
        "Please fix the following pull request issues:\n" +
        "- acme/app #21: Merge conflict, Unresolved threads",
    });
    await vi.waitFor(() => expect(changed).toHaveBeenCalledTimes(1));
  });

  it("refreshes the row when the task has a new primary session", async () => {
    mocks.admissionSend.mockRejectedValueOnce(
      new MessageSendError("primary-session-changed", "changed"),
    );
    const changed = vi.fn();
    render(<InboxRow item={pullRequestItem()} onChanged={changed} />);

    fireEvent.click(screen.getByTestId(ASK_TEST_ID));
    await vi.waitFor(() => expect(changed).toHaveBeenCalledTimes(1));
    expect(mocks.admissionSend).toHaveBeenCalledTimes(1);
  });

  it("does not offer repair without a usable session or a current fixable reason", () => {
    const noSession = pullRequestItem({ fixSessionId: "" });
    const onlyNonFixable = pullRequestItem({ reasons: ["review_requested"] });
    render(
      <>
        <InboxRow item={noSession} onChanged={vi.fn()} />
        <InboxRow item={onlyNonFixable} onChanged={vi.fn()} />
      </>,
    );

    expect(screen.queryByTestId(ASK_TEST_ID)).toBeNull();
  });

  it("shows a retry action and failure detail after message admission fails", () => {
    mocks.admissionState = { status: "error", context: null };
    render(<InboxRow item={pullRequestItem()} onChanged={vi.fn()} />);

    expect(screen.getByTestId(ASK_TEST_ID).textContent).toBe("Try again");
    expect(screen.getByTestId("inbox-ask-agent-error").textContent).toBe(
      "The agent could not be asked.",
    );
  });
});
