import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { sessionId as toSessionId, taskId as toTaskId, type Message } from "@/lib/types/http";
import type { ToolCallMetadata } from "@/components/task/chat/types";
import { MessageRenderer } from "../message-renderer";

afterEach(cleanup);

const SESSION_ID = toSessionId("session-1");
const TASK_ID = toTaskId("task-1");
const CREATED_AT = "2026-07-23T12:00:00Z";
const ROOT_CARD = "root-card";
const ROOT_CALL = "root-call";
const CHILD_CARD = "child-card";
const CHILD_CALL = "child-call";
const ROOT_DESCRIPTION = "Explore root";
const SUBAGENT_CARD = "subagent-card";

function nestedCard(
  id: string,
  toolCallId: string,
  parentToolCallId: string | undefined,
  description: string,
): Message {
  const metadata: Record<string, unknown> = {
    status: "running",
    tool_call_id: toolCallId,
    normalized: {
      kind: "subagent_task",
      subagent_task: {
        description,
        subagent_type: "explore",
        status: "running",
        child_session_id: `${id}-session`,
      },
    },
  };
  if (parentToolCallId) metadata.parent_tool_call_id = parentToolCallId;
  return {
    id,
    session_id: SESSION_ID,
    task_id: TASK_ID,
    author_type: "agent",
    type: "tool_call",
    content: description,
    created_at: CREATED_AT,
    metadata: metadata as ToolCallMetadata,
  };
}

function leafMessage(id: string, parentToolCallId: string, path: string): Message {
  return {
    id,
    session_id: SESSION_ID,
    task_id: TASK_ID,
    author_type: "agent",
    type: "tool_read",
    content: path,
    created_at: CREATED_AT,
    metadata: {
      status: "complete",
      tool_call_id: id,
      parent_tool_call_id: parentToolCallId,
      normalized: { read_file: { file_path: path } },
    } as ToolCallMetadata,
  };
}

function rootAndChild(): { root: Message; child: Message } {
  return {
    root: nestedCard(ROOT_CARD, ROOT_CALL, undefined, ROOT_DESCRIPTION),
    child: nestedCard(CHILD_CARD, CHILD_CALL, ROOT_CALL, "Nested child"),
  };
}

describe("MessageRenderer nested subagent index", () => {
  it("refreshes an expanded nested card when a grandchild arrives without remounting", () => {
    const { root, child } = rootAndChild();
    const firstLeaf = leafMessage("leaf-1", CHILD_CALL, "first-leaf.txt");
    const secondLeaf = leafMessage("leaf-2", CHILD_CALL, "second-leaf.txt");
    const firstMap = new Map<string, Message[]>([
      [ROOT_CALL, [child]],
      [CHILD_CALL, [firstLeaf]],
    ]);
    const { rerender } = render(
      <MessageRenderer
        comment={root}
        isTaskDescription={false}
        childrenByParentToolCallId={firstMap}
      />,
    );
    fireEvent.click(within(screen.getAllByTestId(SUBAGENT_CARD)[0]).getByRole("button"));
    const cards = screen.getAllByTestId(SUBAGENT_CARD);
    expect(cards).toHaveLength(2);
    fireEvent.click(within(cards[1]).getByRole("button"));
    expect(screen.getByText("first-leaf.txt")).toBeTruthy();

    const nextMap = new Map<string, Message[]>([
      [ROOT_CALL, [child]],
      [CHILD_CALL, [firstLeaf, secondLeaf]],
    ]);
    rerender(
      <MessageRenderer
        comment={root}
        isTaskDescription={false}
        childrenByParentToolCallId={nextMap}
      />,
    );
    expect(
      screen
        .getAllByTestId("subagent-card")[0]
        .querySelector("button")
        ?.getAttribute("aria-expanded"),
    ).toBe("true");
    expect(
      screen
        .getAllByTestId("subagent-card")[1]
        .querySelector("button")
        ?.getAttribute("aria-expanded"),
    ).toBe("true");
    expect(screen.getByText("first-leaf.txt")).toBeTruthy();
    expect(screen.getAllByText("second-leaf.txt")).toHaveLength(1);
  });

  it("stops malformed cyclic attribution at the repeated card", () => {
    const { root, child } = rootAndChild();
    const cyclicMap = new Map<string, Message[]>([
      [ROOT_CALL, [child]],
      [CHILD_CALL, [root]],
    ]);
    render(
      <MessageRenderer
        comment={root}
        isTaskDescription={false}
        childrenByParentToolCallId={cyclicMap}
      />,
    );
    fireEvent.click(within(screen.getAllByTestId(SUBAGENT_CARD)[0]).getByRole("button"));
    fireEvent.click(within(screen.getAllByTestId(SUBAGENT_CARD)[1]).getByRole("button"));
    expect(screen.getAllByTestId(SUBAGENT_CARD)).toHaveLength(2);
  });
});
