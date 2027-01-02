import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { useRef, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  answerDraftGeneration,
  answerDraftIdentity,
  clearAnswerDrafts,
  dismissAnswerDraftPanel,
  registerVisibleAnswerDraftPanel,
  writeAnswerDraft,
} from "@/lib/clarification/answer-draft-cache";
import type { LateClarificationSnapshot } from "@/lib/clarification/late-clarification-message";
import {
  sessionId as toSessionId,
  taskId as toTaskId,
  type Message,
  type TaskSessionState,
  type Turn,
} from "@/lib/types/http";
import { clarificationTurnIdForSession } from "@/lib/utils/pending-clarification";
import {
  clarificationDraftBundleKey,
  ClarificationDraftProvider,
  useIsRetainedClarificationPanelVisible,
  useStartedClarificationGroup,
} from "./clarification-draft-context";
import { ClarificationPanelSection } from "./clarification-panel-section";
import type { FileAttachment } from "./file-attachment";
import { useClarificationAnswerAttachments } from "./use-clarification-answer-attachments";

const draftOwner = vi.hoisted(() => ({}));
const CURRENT_TURN_ID = "turn-current";

vi.mock("@/components/state-provider", () => ({
  useOptionalAppStoreApi: () => draftOwner,
  useOptionalAppStore: (_selector: unknown, fallback: unknown) => fallback,
  useAppStore: (selector: (state: unknown) => unknown) =>
    selector({
      auth: { mode: "none", authenticated: true, user: null },
      userSettings: { chatSubmitKey: "enter" },
    }),
  useAppStoreApi: () => ({ getState: () => ({ updateMessage: vi.fn() }) }),
}));

vi.mock("@/lib/config", () => ({
  getBackendConfig: () => ({ apiBaseUrl: "https://api.test" }),
}));

vi.mock("@kandev/ui/tooltip", () => ({
  Tooltip: ({ children }: { children: ReactNode }) => <>{children}</>,
  TooltipTrigger: ({ children }: { children: ReactNode }) => <>{children}</>,
  TooltipContent: ({ children }: { children: ReactNode }) => <>{children}</>,
  TooltipProvider: ({ children }: { children: ReactNode }) => <>{children}</>,
}));

vi.mock("@/lib/api/domains/kanban-api", () => ({
  fetchTask: vi.fn().mockResolvedValue({ workspace_id: "workspace-1" }),
}));

vi.mock("@/lib/api/domains/attachment-api", () => ({
  uploadAttachment: vi.fn().mockResolvedValue({
    attachment_id: "att-1",
    name: "plan.png",
    mime_type: "image/png",
    kind: "image",
    delivery_mode: "path",
    size_bytes: 1,
  }),
  deleteAttachment: vi.fn().mockResolvedValue(undefined),
}));

vi.mock("./file-attachment", async () => {
  const actual = await vi.importActual<typeof import("./file-attachment")>("./file-attachment");
  const processFile = async (file: File): Promise<FileAttachment> => ({
    id: file.name,
    file,
    mimeType: "image/png",
    fileName: file.name,
    size: 1,
    isImage: true,
    deliveryMode: "path",
    uploadStatus: "pending",
  });
  return { ...actual, processFile };
});

describe("retained answer attachment selection", () => {
  beforeEach(() => clearAnswerDrafts(draftOwner));

  it("promotes a late bundle as soon as an attachment is staged", async () => {
    const pendingId = "pending-attachment";
    const old = question(pendingId, "turn-old", 0, 1);
    const active = question(`${pendingId}-next`, CURRENT_TURN_ID, 0, 1);
    render(
      <Root>
        <AttachmentSelection messages={[old, active]} />
      </Root>,
    );

    expect(screen.getByTestId("attachment-retained-bundle").textContent).toBe("");
    fireEvent.click(screen.getByTestId("stage-answer-file"));
    await waitFor(() =>
      expect(screen.getByTestId("attachment-retained-bundle").textContent).toBe(old.id),
    );
  });
});

const taskId = "task-retained";
const sessionId = "session-retained";
const pendingId = "pending-old";
const draftKey = clarificationDraftBundleKey(sessionId, pendingId);
const TEST_TIMESTAMP = "2027-01-01T10:00:00Z";
const RETAINED_BUNDLE_TEST_ID = "retained-bundle";

function message(overrides: Partial<Message>): Message {
  return {
    id: "message-old",
    session_id: toSessionId(sessionId),
    task_id: toTaskId(taskId),
    author_type: "agent",
    content: "Question",
    type: "clarification_request",
    created_at: TEST_TIMESTAMP,
    turn_id: "turn-old",
    metadata: {
      pending_id: pendingId,
      question_id: "question-old",
      question_total: 1,
      question_index: 0,
      status: "pending",
      question: {
        id: "question-old",
        title: "",
        prompt: "Which option?",
        options: [{ option_id: "yes", label: "Yes", description: "" }],
      },
    },
    ...overrides,
  };
}

function Selection({
  messages,
  currentTurnId = CURRENT_TURN_ID,
  hasActiveQuestion = false,
}: {
  messages: readonly Message[];
  currentTurnId?: string | null;
  hasActiveQuestion?: boolean;
}) {
  const { group: retained } = useStartedClarificationGroup(
    messages,
    taskId,
    sessionId,
    currentTurnId,
    hasActiveQuestion,
  );
  const visible = useIsRetainedClarificationPanelVisible(draftKey);
  return (
    <>
      <output data-testid={RETAINED_BUNDLE_TEST_ID}>
        {retained.map((item) => item.id).join(",")}
      </output>
      <output data-testid="retained-visible">{String(visible)}</output>
    </>
  );
}

function AttachmentSelection({ messages }: { messages: readonly Message[] }) {
  const { group } = useStartedClarificationGroup(
    messages,
    taskId,
    sessionId,
    CURRENT_TURN_ID,
    true,
  );
  const metadata = messages[0]?.metadata as
    | { pending_id?: string; question_id?: string }
    | undefined;
  const questionId = metadata?.question_id ?? "question-old";
  const attachments = useClarificationAnswerAttachments({
    messages,
    questionIds: [questionId],
    pendingId: metadata?.pending_id ?? null,
  });
  return (
    <>
      <output data-testid="attachment-retained-bundle">
        {group.map((item) => item.id).join(",")}
      </output>
      <button
        data-testid="stage-answer-file"
        onClick={() =>
          attachments.addFiles(questionId, [
            new File([new Uint8Array([1])], "proof.png", { type: "image/png" }),
          ])
        }
      />
    </>
  );
}

function Root({ children }: { children: ReactNode }) {
  return <ClarificationDraftProvider taskId={taskId}>{children}</ClarificationDraftProvider>;
}

afterEach(cleanup);

it("selects a started superseded bundle and keeps it out of the transcript while displayed", () => {
  const oldQuestion = message({});
  const currentMessage = message({
    id: "message-current",
    type: "message",
    turn_id: CURRENT_TURN_ID,
    created_at: "2027-01-01T10:01:00Z",
    metadata: undefined,
  });
  render(
    <Root>
      <Selection messages={[oldQuestion, currentMessage]} />
    </Root>,
  );

  expect(screen.getByTestId(RETAINED_BUNDLE_TEST_ID).textContent).toBe("");
  const identity = answerDraftIdentity(taskId, draftKey);
  act(() => {
    writeAnswerDraft(draftOwner, identity, answerDraftGeneration(draftOwner), {
      customDrafts: { "question-old": "Keep this answer" },
      activeIndex: 0,
      answers: [],
    });
  });
  expect(screen.getByTestId(RETAINED_BUNDLE_TEST_ID).textContent).toBe("message-old");

  let releasePanel = () => {};
  act(() => {
    releasePanel = registerVisibleAnswerDraftPanel(draftOwner, identity);
  });
  expect(screen.getByTestId("retained-visible").textContent).toBe("true");

  act(() => {
    dismissAnswerDraftPanel(draftOwner, identity, answerDraftGeneration(draftOwner));
  });
  expect(screen.getByTestId(RETAINED_BUNDLE_TEST_ID).textContent).toBe("");
  act(() => releasePanel());
  expect(screen.getByTestId("retained-visible").textContent).toBe("false");
});

const FIRST_TEXT = "Keep the old header";
const LATER_TEXT = "Keep the old header until March";
const STARTING_TEXT = "Half written while the session restarts";

const oldTurn: Turn = {
  id: "turn-old",
  session_id: toSessionId(sessionId),
  task_id: toTaskId(taskId),
  started_at: TEST_TIMESTAMP,
  created_at: TEST_TIMESTAMP,
  updated_at: TEST_TIMESTAMP,
};

function question(pending: string, turn: string, index: number, total: number): Message {
  const questionId = `${pending}-${index}`;
  return message({
    id: `message-${questionId}`,
    turn_id: turn,
    metadata: {
      pending_id: pending,
      question_id: questionId,
      question_total: total,
      question_index: index,
      status: "pending",
      question: {
        id: questionId,
        title: "",
        prompt: `${pending} question ${index + 1}?`,
        options: [{ option_id: "yes", label: "Yes", description: "" }],
      },
    },
  });
}

/** Wires the panel to the selector the same way the task chat does. */
function PanelHost({
  messages,
  active,
  turn,
  onLateAnswer,
}: {
  messages: readonly Message[];
  active: readonly Message[];
  turn: string | null | undefined;
  onLateAnswer: (snapshot: LateClarificationSnapshot) => Promise<"sent" | "queued">;
}) {
  const { group, superseded: showing } = useStartedClarificationGroup(
    messages,
    taskId,
    sessionId,
    turn,
    active.length > 0,
  );
  const scopeRef = useRef<HTMLDivElement>(null);
  return (
    <ClarificationPanelSection
      pending={group.length > 0 || active.length > 0}
      messages={group.length > 0 ? group : active}
      onResolved={vi.fn()}
      onLateAnswer={onLateAnswer}
      mode={showing ? "late" : "active"}
      retainLateDraft={showing}
      retainedInPanel={showing}
      waitingQuestion={showing && active.length > 0}
      shortcutScopeRef={scopeRef}
      initialMaxHeightVh={50}
    />
  );
}

describe("retained answer panel", () => {
  let pending = "";
  let run = 0;
  const onLateAnswer = vi.fn<() => Promise<"sent" | "queued">>();
  const input = () => screen.getByTestId<HTMLInputElement>("clarification-input");
  const host = (total: number, moved: boolean) => {
    const old = Array.from({ length: total }, (_, index) =>
      question(pending, "turn-old", index, total),
    );
    const next = [question(`${pending}-next`, "turn-new", 0, 1)];
    return (
      <Root>
        <PanelHost
          messages={moved ? [...old, ...next] : old}
          active={moved ? next : old}
          turn={moved ? "turn-new" : "turn-old"}
          onLateAnswer={onLateAnswer}
        />
      </Root>
    );
  };

  beforeEach(() => {
    clearAnswerDrafts(draftOwner);
    run += 1;
    pending = `pending-panel-${run}`;
    onLateAnswer.mockReset().mockResolvedValue("queued");
  });

  it("keeps text typed after the draft was restored when the agent moves on", () => {
    const first = render(host(1, false));
    fireEvent.change(input(), { target: { value: FIRST_TEXT } });
    first.unmount();

    const second = render(host(1, false));
    expect(input().value).toBe(FIRST_TEXT);
    fireEvent.change(input(), { target: { value: LATER_TEXT } });
    second.rerender(host(1, true));

    expect(input().value).toBe(LATER_TEXT);
  });

  it("stays open while the user clears and rewrites the answer", () => {
    const view = render(host(1, false));
    fireEvent.change(input(), { target: { value: FIRST_TEXT } });
    view.rerender(host(1, true));

    fireEvent.change(input(), { target: { value: "" } });
    expect(screen.getByTestId("clarification-overlay").textContent).toContain(
      `${pending} question 1?`,
    );
    fireEvent.change(input(), { target: { value: LATER_TEXT } });
    expect(input().value).toBe(LATER_TEXT);

    fireEvent.click(screen.getByTestId("clarification-late-close"));
    expect(screen.getByTestId("clarification-overlay").textContent).toContain(
      `${pending}-next question 1?`,
    );
  });

  it("keeps the cursor when the question closes before the new turn arrives", () => {
    const old = [question(pending, "turn-old", 0, 1)];
    const panel = (active: readonly Message[], turn: string) => (
      <Root>
        <PanelHost messages={old} active={active} turn={turn} onLateAnswer={onLateAnswer} />
      </Root>
    );
    const view = render(panel(old, "turn-old"));
    const field = input();
    field.focus();
    fireEvent.change(field, { target: { value: FIRST_TEXT } });

    view.rerender(panel([], "turn-old"));
    expect(input()).toBe(field);
    expect(screen.queryByTestId("clarification-late-close")).toBeNull();

    view.rerender(panel([], "turn-new"));
    expect(input()).toBe(field);
    expect(document.activeElement).toBe(field);
    expect(screen.getByTestId("clarification-late-close")).toBeTruthy();
  });

  it("says that the agent has moved on whichever question is open", () => {
    const view = render(host(2, false));
    fireEvent.click(screen.getByTestId("clarification-option"));
    fireEvent.change(input(), { target: { value: FIRST_TEXT } });
    view.rerender(host(2, true));

    expect(screen.getByText(`${pending} question 2?`)).toBeTruthy();
    expect(screen.getByTestId("clarification-deferred-notice")).toBeTruthy();
  });

  it("opens the waiting question after an answer with a file is sent", async () => {
    const view = render(host(1, false));
    fireEvent.click(screen.getByTestId("clarification-option"));
    fireEvent.change(screen.getByTestId("clarification-attachment-input"), {
      target: { files: [new File([new Uint8Array([1])], "plan.png", { type: "image/png" })] },
    });
    view.rerender(host(1, true));
    const submit = screen.getByTestId<HTMLButtonElement>("clarification-late-submit");
    await waitFor(() => expect(submit.disabled).toBe(false));

    fireEvent.click(submit);

    await waitFor(() =>
      expect(screen.getByTestId("clarification-overlay").textContent).toContain(
        `${pending}-next question 1?`,
      ),
    );
    expect(onLateAnswer).toHaveBeenCalledTimes(1);
  });
});

describe("started answer session state changes", () => {
  let pending = "";
  let run = 0;
  const onLateAnswer = vi.fn<() => Promise<"sent" | "queued">>();
  const input = () => screen.getByTestId<HTMLInputElement>("clarification-input");

  beforeEach(() => {
    clearAnswerDrafts(draftOwner);
    run += 1;
    pending = `pending-session-state-${run}`;
    onLateAnswer.mockReset().mockResolvedValue("queued");
  });

  it.each([
    "RUNNING",
    "WAITING_FOR_INPUT",
    "STARTING",
    "IDLE",
    "FAILED",
    "COMPLETED",
    "CANCELLED",
  ] satisfies TaskSessionState[])(
    "keeps a started answer and its focused input when the session is %s",
    (state) => {
      const old = [question(pending, "turn-old", 0, 1)];
      const panel = (sessionState: TaskSessionState, active: readonly Message[]) => (
        <Root>
          <PanelHost
            messages={old}
            active={active}
            turn={clarificationTurnIdForSession(sessionState, [oldTurn])}
            onLateAnswer={onLateAnswer}
          />
        </Root>
      );
      const view = render(panel("WAITING_FOR_INPUT", old));
      const field = input();
      field.focus();
      fireEvent.change(field, { target: { value: STARTING_TEXT } });

      view.rerender(panel(state, []));

      expect(input()).toBe(field);
      expect(field.value).toBe(STARTING_TEXT);
      expect(document.activeElement).toBe(field);
      if (clarificationTurnIdForSession(state, [oldTurn]) === null) {
        expect(screen.getByTestId("clarification-late-submit")).toBeTruthy();
      }
    },
  );

  it("keeps an unstarted question out of the panel when no turn is eligible", () => {
    const old = [question(pending, "turn-old", 0, 1)];
    render(
      <Root>
        <Selection messages={old} currentTurnId={null} />
      </Root>,
    );

    expect(screen.getByTestId(RETAINED_BUNDLE_TEST_ID).textContent).toBe("");
  });
});

describe("restored clarification answers on mode change", () => {
  beforeEach(() => clearAnswerDrafts(draftOwner));

  it("submits live edits after a restored answer moves to late mode", async () => {
    const pending = "pending-mode-switch";
    const questionId = `${pending}-0`;
    const identity = answerDraftIdentity(taskId, clarificationDraftBundleKey(sessionId, pending));
    const oldQuestion = question(pending, "turn-old", 0, 1);
    const nextQuestion = question(`${pending}-next`, "turn-new", 0, 1);
    const sendLate = vi
      .fn<(snapshot: LateClarificationSnapshot) => Promise<"sent" | "queued">>()
      .mockResolvedValue("queued");
    const panel = (moved: boolean) => (
      <Root>
        <PanelHost
          messages={moved ? [oldQuestion, nextQuestion] : [oldQuestion]}
          active={moved ? [nextQuestion] : [oldQuestion]}
          turn={moved ? "turn-new" : "turn-old"}
          onLateAnswer={sendLate}
        />
      </Root>
    );

    act(() => {
      writeAnswerDraft(draftOwner, identity, answerDraftGeneration(draftOwner), {
        customDrafts: { [questionId]: "old paragraph" },
        activeIndex: 0,
        answers: [{ question_id: questionId, selected_options: [], custom_text: "old paragraph" }],
      });
    });

    const view = render(panel(false));
    const field = () => screen.getByTestId<HTMLInputElement>("clarification-input");
    await waitFor(() => expect(field().value).toBe("old paragraph"));
    fireEvent.change(field(), { target: { value: "new paragraph\n" } });
    view.rerender(panel(true));

    expect(field().value).toBe("new paragraph\n");
    fireEvent.click(screen.getByTestId("clarification-late-submit"));
    await waitFor(() => expect(sendLate).toHaveBeenCalledTimes(1));
    expect(sendLate.mock.calls[0][0].answers).toEqual([
      { question_id: questionId, selected_options: [], custom_text: "new paragraph" },
    ]);
  });
});
