import { act, cleanup, render, screen } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, expect, it, vi } from "vitest";
import {
  answerDraftGeneration,
  answerDraftIdentity,
  dismissAnswerDraftPanel,
  registerVisibleAnswerDraftPanel,
  writeAnswerDraft,
} from "@/lib/clarification/answer-draft-cache";
import { sessionId as toSessionId, taskId as toTaskId, type Message } from "@/lib/types/http";
import {
  clarificationDraftBundleKey,
  ClarificationDraftProvider,
  useIsRetainedClarificationPanelVisible,
  useStartedSupersededClarificationGroup,
} from "./clarification-draft-context";

const draftOwner = vi.hoisted(() => ({}));

vi.mock("@/components/state-provider", () => ({
  useOptionalAppStoreApi: () => draftOwner,
  useOptionalAppStore: (_selector: unknown, fallback: unknown) => fallback,
}));

const taskId = "task-retained";
const sessionId = "session-retained";
const pendingId = "pending-old";
const draftKey = clarificationDraftBundleKey(sessionId, pendingId);

function message(overrides: Partial<Message>): Message {
  return {
    id: "message-old",
    session_id: toSessionId(sessionId),
    task_id: toTaskId(taskId),
    author_type: "agent",
    content: "Question",
    type: "clarification_request",
    created_at: "2027-01-01T10:00:00Z",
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

function Selection({ messages }: { messages: readonly Message[] }) {
  const retained = useStartedSupersededClarificationGroup(
    messages,
    taskId,
    sessionId,
    "turn-current",
  );
  const visible = useIsRetainedClarificationPanelVisible(draftKey);
  return (
    <>
      <output data-testid="retained-bundle">{retained.map((item) => item.id).join(",")}</output>
      <output data-testid="retained-visible">{String(visible)}</output>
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
    turn_id: "turn-current",
    created_at: "2027-01-01T10:01:00Z",
    metadata: undefined,
  });
  render(
    <Root>
      <Selection messages={[oldQuestion, currentMessage]} />
    </Root>,
  );

  expect(screen.getByTestId("retained-bundle").textContent).toBe("");
  const identity = answerDraftIdentity(taskId, draftKey);
  act(() => {
    writeAnswerDraft(draftOwner, identity, answerDraftGeneration(draftOwner), {
      customDrafts: { "question-old": "Keep this answer" },
      activeIndex: 0,
      answers: [],
    });
  });
  expect(screen.getByTestId("retained-bundle").textContent).toBe("message-old");

  let releasePanel = () => {};
  act(() => {
    releasePanel = registerVisibleAnswerDraftPanel(draftOwner, identity);
  });
  expect(screen.getByTestId("retained-visible").textContent).toBe("true");

  act(() => {
    dismissAnswerDraftPanel(draftOwner, identity, answerDraftGeneration(draftOwner));
  });
  expect(screen.getByTestId("retained-bundle").textContent).toBe("");
  act(() => releasePanel());
  expect(screen.getByTestId("retained-visible").textContent).toBe("false");
});
