import { act, cleanup, render, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import * as api from "@/lib/api/domains/session-api";
import { timelineState } from "@/lib/state/slices/session/timeline";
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

function publication(): Message {
  return message({
    id: "publish-1",
    turn_id: "turn-1",
    type: "tool_call",
    created_at: "2026-12-15T10:00:01Z",
    metadata: {
      status: "complete",
      tool_call_id: "publish-1",
      title: "mcp__kandev__show_rich_output_kandev",
      normalized: {
        kind: "generic",
        generic: {
          name: "kandev-rich-output/show_rich_output_kandev",
          input: {
            version: 2,
            catalog_version: 1,
            title: "Artifacts",
            spec: {
              root: "file",
              elements: {
                file: {
                  type: "FilePreview",
                  props: { path: "shots/repos.png", sandboxUri: SANDBOX_ALIAS },
                  children: [],
                },
              },
            },
          },
          output: { success: true },
        },
      },
    },
  });
}

function projectedWindow(rows: Message[], startComplete: boolean) {
  return {
    projection: "timeline_v1" as const,
    rows: rows.map((m) => ({ id: m.id, type: "message" as const, turn_id: "turn-1", message: m })),
    turns: [],
    pending_actions: [],
    context: {},
    before: rows[0].id,
    has_more: true,
    timeline_coverage: {
      "turn-1": {
        first: rows[0].id,
        last: rows.at(-1)!.id,
        start_complete: startComplete,
        end_complete: true,
        contiguous: true,
      },
    },
  };
}

describe("useAssistantSandboxReferences", () => {
  it("resolves a file published before the loaded timeline window with one scoped read", async () => {
    const comment = message({ turn_id: "turn-1", content: `![Repos](${SANDBOX_ALIAS})` });
    const read = vi
      .spyOn(api, "readTimelinePage")
      .mockResolvedValue(projectedWindow([publication()], true));
    let context: AssistantMarkdownContextValue | undefined;
    function Probe() {
      context = useAssistantSandboxReferences(comment, comment.content).contextValue;
      return null;
    }

    render(
      <StateProvider
        initialState={{
          messages: {
            bySession: {},
            metaBySession: {},
            timelineBySession: {
              [SESSION]: timelineState(projectedWindow([comment], false)),
            },
          },
        }}
      >
        <Probe />
      </StateProvider>,
    );

    await waitFor(() =>
      expect(context?.resolveSandboxTarget?.(SANDBOX_ALIAS)).toEqual({ path: "shots/repos.png" }),
    );
    expect(read).toHaveBeenCalledTimes(1);
    read.mockRestore();
  });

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
