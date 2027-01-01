import { act, cleanup, render } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { StateProvider, useOptionalAppStoreApi } from "@/components/state-provider";
import type { AssistantMarkdownContextValue } from "@/components/shared/assistant-markdown-context";
import { useAssistantSandboxReferences } from "./use-assistant-sandbox-references";
import { sessionId as toSessionId, taskId as toTaskId, type Message } from "@/lib/types/http";

const SESSION = "session-1";
const TASK = "task-1";
const SANDBOX_ALIAS = "sandbox:/mnt/data/ux3656/repos-v2.png";

function message(overrides: Partial<Message>): Message {
  return {
    id: "reply-1",
    session_id: toSessionId(SESSION),
    task_id: toTaskId(TASK),
    author_type: "agent",
    content: "",
    type: "message",
    created_at: "2026-12-15T10:00:03Z",
    ...overrides,
  };
}

function initialState(messages: Message[]) {
  return {
    messages: {
      bySession: { [SESSION]: messages },
      metaBySession: {
        [SESSION]: {
          isLoading: false,
          isLoadingMore: false,
          oldestCursor: null,
          historyInitialized: true,
          hasMore: false,
        },
      },
    },
  };
}

afterEach(() => {
  cleanup();
});

describe("useAssistantSandboxReferences", () => {
  it("skips selectors and analysis for ordinary replies as unrelated messages stream", () => {
    const comment = message({ content: "[Local](./preview.png)" });
    const messages = [comment];
    const contexts: AssistantMarkdownContextValue[] = [];
    let renders = 0;
    let store: ReturnType<typeof useOptionalAppStoreApi> = null;
    function Probe() {
      store = useOptionalAppStoreApi();
      const { contextValue } = useAssistantSandboxReferences(comment, comment.content);
      contexts.push(contextValue);
      renders += 1;
      return null;
    }

    render(
      <StateProvider initialState={initialState(messages)}>
        <Probe />
      </StateProvider>,
    );
    expect(renders).toBe(1);
    expect(contexts[0]).toEqual({ resolveSandboxTarget: expect.any(Function), pending: false });
    expect(contexts[0].resolveSandboxTarget(SANDBOX_ALIAS)).toBeNull();
    const initialContext = contexts[0];
    const streamed = message({
      id: "streamed-1",
      content: "unrelated incoming message",
      created_at: "2026-12-15T10:00:04Z",
    });
    act(() => {
      store!.getState().setMessages(toSessionId(SESSION), [...messages, streamed]);
    });
    expect(renders).toBe(1);
    expect(contexts).toEqual([initialContext]);
  });

  it("returns one stable empty context for ordinary and raw content", () => {
    const comment = message({ content: `![Shot](${SANDBOX_ALIAS})` });
    const contexts: AssistantMarkdownContextValue[] = [];
    function PairProbe({ content }: { content: string }) {
      const ordinary = useAssistantSandboxReferences(comment, content);
      const raw = useAssistantSandboxReferences(comment, "");
      contexts.push(ordinary.contextValue, raw.contextValue);
      return null;
    }

    const view = render(
      <StateProvider initialState={initialState([comment])}>
        <PairProbe content="[Local](./preview.png)" />
      </StateProvider>,
    );
    expect(contexts).toHaveLength(2);
    expect(contexts[0]).toBe(contexts[1]);
    const initial = contexts[0];
    view.rerender(
      <StateProvider initialState={initialState([comment])}>
        <PairProbe content="[Other](./other.png)" />
      </StateProvider>,
    );
    expect(contexts.slice(2)).toEqual([initial, initial]);
  });
});
