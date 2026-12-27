import { describe, it, expect } from "vitest";
import { renderHook } from "@testing-library/react";
import { sessionId as toSessionId, taskId as toTaskId, type Message } from "@/lib/types/http";
import { useProcessedMessages } from "./use-processed-messages";
import { projectTurnReplyOutcomes } from "./processed-turn-reply-outcomes";

const PROMPT_TEXT = "Summarize the changes";
const EMPTY_NOTICE_TEXT = "The agent finished without a reply.";
const FILTERED_NOTICE_TEXT = "A content filter blocked the response.";
const PROMPT_ID = "prompt-1";
const NOTICE_ID = "empty-turn-turn-1";

const emptyOutcome = {
  turnId: "turn-1",
  replyOutcome: "empty" as const,
  completedAt: "2026-12-14T10:00:00Z",
};

function promptMessage(id: string, turnId: string, content = PROMPT_TEXT): Message {
  return {
    id,
    session_id: toSessionId("s1"),
    task_id: toTaskId("t1"),
    turn_id: turnId,
    author_type: "user",
    content,
    type: "message",
    created_at: "",
  };
}

function agentMessage(id: string, turnId: string, content: string): Message {
  return {
    id,
    session_id: toSessionId("s1"),
    task_id: toTaskId("t1"),
    turn_id: turnId,
    author_type: "agent",
    content,
    type: "message",
    created_at: "",
  };
}

function statusNotice(id: string, turnId: string): Message {
  return {
    id,
    session_id: toSessionId("s1"),
    task_id: toTaskId("t1"),
    turn_id: turnId,
    author_type: "agent",
    content: EMPTY_NOTICE_TEXT,
    type: "status",
    metadata: { variant: "neutral", empty_turn: true },
    created_at: "",
  };
}

function legacyGenericNotice(id: string, turnId: string): Message {
  return {
    ...statusNotice(id, turnId),
    metadata: { variant: "warning", message: EMPTY_NOTICE_TEXT, empty_turn: true },
  };
}

function configurationNotice(id: string, turnId: string): Message {
  return {
    ...statusNotice(id, turnId),
    metadata: {
      variant: "configuration_command_feedback",
      message: "Configuration applied.",
      empty_turn: true,
      configuration_command_feedback: true,
      feedback_status: "applied",
    },
  };
}

describe("useProcessedMessages committed reply outcomes", () => {
  it("restores one row under its prompt in either hydration order", () => {
    const prompt = promptMessage(PROMPT_ID, "turn-1");
    const render = ({
      messages,
      outcomes,
    }: {
      messages: Message[];
      outcomes: Array<typeof emptyOutcome>;
    }) => useProcessedMessages(messages, "t1", "s1", "", { turnReplyOutcomes: outcomes });
    const { result, rerender } = renderHook(render, {
      initialProps: { messages: [] as Message[], outcomes: [emptyOutcome] },
    });

    // An outcome without its loaded prompt row stays unanchored.
    expect(result.current.visibleMessages).toHaveLength(0);

    rerender({ messages: [prompt], outcomes: [emptyOutcome] });
    expect(result.current.visibleMessages.map((message) => message.id)).toEqual([
      PROMPT_ID,
      NOTICE_ID,
    ]);
    expect(result.current.visibleMessages[1]?.content).toBe(EMPTY_NOTICE_TEXT);

    rerender({ messages: [prompt], outcomes: [] });
    expect(result.current.visibleMessages.map((message) => message.id)).toEqual([PROMPT_ID]);
  });

  it("recomputes when outcomes arrive after messages", () => {
    const prompt = promptMessage(PROMPT_ID, "turn-1");
    const render = ({
      messages,
      outcomes,
    }: {
      messages: Message[];
      outcomes: Array<typeof emptyOutcome>;
    }) => useProcessedMessages(messages, "t1", "s1", "", { turnReplyOutcomes: outcomes });
    const { result, rerender } = renderHook(render, {
      initialProps: { messages: [prompt], outcomes: [] as Array<typeof emptyOutcome> },
    });

    expect(result.current.visibleMessages.map((message) => message.id)).toEqual([PROMPT_ID]);

    rerender({ messages: [prompt], outcomes: [emptyOutcome] });
    expect(result.current.visibleMessages.map((message) => message.id)).toEqual([
      PROMPT_ID,
      NOTICE_ID,
    ]);
  });
});

describe("useProcessedMessages committed reply outcome exclusions", () => {
  it("renders a content-filter warning from the committed outcome", () => {
    const prompt = promptMessage(PROMPT_ID, "turn-1", "/pr-fixup");
    const { result } = renderHook(() =>
      useProcessedMessages([prompt], "t1", "s1", "", {
        turnReplyOutcomes: [{ ...emptyOutcome, replyOutcome: "content_filtered" }],
      }),
    );
    const notice = result.current.visibleMessages.find((message) => message.id === NOTICE_ID);
    expect(notice?.content).toBe(FILTERED_NOTICE_TEXT);
    expect(notice?.metadata?.variant).toBe("warning");
  });

  it("hides the row when late same-turn output arrives", () => {
    const prompt = promptMessage(PROMPT_ID, "turn-1");
    const reply = agentMessage("reply-1", "turn-1", "Here it is");
    const { result } = renderHook(() =>
      useProcessedMessages([prompt, reply], "t1", "s1", "", {
        turnReplyOutcomes: [emptyOutcome],
      }),
    );
    expect(result.current.visibleMessages.map((message) => message.id)).toEqual([
      PROMPT_ID,
      "reply-1",
    ]);
  });

  it("does not project none outcomes", () => {
    const prompt = promptMessage(PROMPT_ID, "turn-1");
    const { result } = renderHook(() =>
      useProcessedMessages([prompt], "t1", "s1", "", {
        turnReplyOutcomes: [{ ...emptyOutcome, replyOutcome: "none" }],
      }),
    );
    expect(result.current.visibleMessages.map((message) => message.id)).toEqual([PROMPT_ID]);
  });

  it("omits an outcome until the turn's prompt row is loaded", () => {
    const lifecycleOnly = agentMessage("boot-1", "turn-1", "Started agent Mock");
    const { result } = renderHook(() =>
      useProcessedMessages([lifecycleOnly], "t1", "s1", "", {
        turnReplyOutcomes: [emptyOutcome],
      }),
    );
    expect(result.current.visibleMessages.map((message) => message.id)).toEqual(["boot-1"]);
  });

  it("does not restore rows for passthrough sessions", () => {
    const prompt = promptMessage(PROMPT_ID, "turn-1");
    const { result } = renderHook(() =>
      useProcessedMessages([prompt], "t1", "s1", "", {
        isPassthrough: true,
        turnReplyOutcomes: [emptyOutcome],
      }),
    );
    expect(result.current.visibleMessages.map((message) => message.id)).toEqual([PROMPT_ID]);
  });

  it("does not restore rows on ephemeral surfaces", () => {
    const prompt = promptMessage(PROMPT_ID, "turn-1");
    const { result } = renderHook(() =>
      useProcessedMessages([prompt], "t1", "s1", "", {
        isEphemeralSurface: true,
        turnReplyOutcomes: [emptyOutcome],
      }),
    );
    expect(result.current.visibleMessages.map((message) => message.id)).toEqual([PROMPT_ID]);
  });

  it("reuses an already matching restored array without churn", () => {
    const prompt = promptMessage(PROMPT_ID, "turn-1");
    const options = {
      sessionId: "s1",
      taskId: "t1",
      outcomes: [emptyOutcome],
    };
    const first = projectTurnReplyOutcomes([prompt], options);
    expect(first.map((message) => message.id)).toEqual([PROMPT_ID, NOTICE_ID]);
    expect(projectTurnReplyOutcomes(first, options)).toBe(first);
  });
});

describe("useProcessedMessages existing synthetic row reconciliation", () => {
  it("keeps a live row instead of duplicating it", () => {
    const prompt = promptMessage(PROMPT_ID, "turn-1");
    const live = statusNotice(NOTICE_ID, "turn-1");
    const { result } = renderHook(() =>
      useProcessedMessages([prompt, live], "t1", "s1", "", {
        turnReplyOutcomes: [emptyOutcome],
      }),
    );
    expect(
      result.current.visibleMessages.filter((message) => message.id === NOTICE_ID),
    ).toHaveLength(1);
  });

  it("removes an older live generic hint when the committed outcome is none", () => {
    const prompt = promptMessage(PROMPT_ID, "turn-1");
    const live = legacyGenericNotice(NOTICE_ID, "turn-1");
    const { result } = renderHook(() =>
      useProcessedMessages([prompt, live], "t1", "s1", "", {
        turnReplyOutcomes: [{ ...emptyOutcome, replyOutcome: "none" }],
      }),
    );
    expect(result.current.visibleMessages.map((message) => message.id)).toEqual([PROMPT_ID]);
  });

  it("replaces an older live generic hint with the committed filter warning", () => {
    const prompt = promptMessage(PROMPT_ID, "turn-1", "/pr-fixup");
    const live = legacyGenericNotice(NOTICE_ID, "turn-1");
    const { result } = renderHook(() =>
      useProcessedMessages([prompt, live], "t1", "s1", "", {
        turnReplyOutcomes: [{ ...emptyOutcome, replyOutcome: "content_filtered" }],
      }),
    );
    expect(result.current.visibleMessages.map((message) => message.id)).toEqual([
      PROMPT_ID,
      NOTICE_ID,
    ]);
    const notice = result.current.visibleMessages[1];
    expect(notice?.content).toBe(FILTERED_NOTICE_TEXT);
    expect(notice?.metadata?.variant).toBe("warning");
  });

  it("preserves a live configuration receipt over a committed none", () => {
    const prompt = promptMessage(PROMPT_ID, "turn-1", "/model Mock Smart");
    const config = configurationNotice(NOTICE_ID, "turn-1");
    const { result } = renderHook(() =>
      useProcessedMessages([prompt, config], "t1", "s1", "", {
        turnReplyOutcomes: [{ ...emptyOutcome, replyOutcome: "none" }],
      }),
    );
    expect(result.current.visibleMessages.map((message) => message.id)).toEqual([
      PROMPT_ID,
      NOTICE_ID,
    ]);
    expect(result.current.visibleMessages[1]?.metadata?.configuration_command_feedback).toBe(true);
  });

  it("leaves a legacy live hint untouched when no outcome metadata exists", () => {
    const prompt = promptMessage(PROMPT_ID, "turn-1");
    const live = legacyGenericNotice(NOTICE_ID, "turn-1");
    const messages = [prompt, live];
    expect(
      projectTurnReplyOutcomes(messages, { sessionId: "s1", taskId: "t1", outcomes: [] }),
    ).toBe(messages);
  });
});
