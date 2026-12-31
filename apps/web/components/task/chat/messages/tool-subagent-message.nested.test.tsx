import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { StateProvider } from "@/components/state-provider";
import { useDockviewStore } from "@/lib/state/dockview-store";
import { CENTER_GROUP } from "@/lib/state/layout-manager";
import { makeApi } from "@/lib/state/dockview-panel-actions.test-utils";
import { sessionId as toSessionId, taskId as toTaskId, type Message } from "@/lib/types/http";
import type { ToolCallMetadata } from "@/components/task/chat/types";
import { MessageRenderer } from "../message-renderer";

afterEach(() => {
  cleanup();
  useDockviewStore.setState({ api: null });
});

const SESSION_ID = toSessionId("session-1");
const TASK_ID = toTaskId("task-1");
const CREATED_AT = "2026-07-23T12:00:00Z";
const ROOT_CARD = "root-card";
const ROOT_CALL = "root-call";
const CHILD_CARD = "child-card";
const CHILD_CALL = "child-call";
const ROOT_DESCRIPTION = "Inspect the codebase";
const FIRST_LEAF = "first-leaf.txt";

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

function renderMessage(message: Message, children: Map<string, Message[]>) {
  return render(
    <StateProvider>
      <MessageRenderer
        comment={message}
        isTaskDescription={false}
        childrenByParentToolCallId={children}
      />
    </StateProvider>,
  );
}

describe("MessageRenderer nested subagent index", () => {
  it("renders only the parent row in chat and does not expand children inline", () => {
    const { root, child } = rootAndChild();
    const issues = makeApi();
    useDockviewStore.setState({ api: issues, centerGroupId: CENTER_GROUP });
    renderMessage(
      root,
      new Map([
        [ROOT_CALL, [child]],
        [CHILD_CALL, [leafMessage("leaf-1", CHILD_CALL, FIRST_LEAF)]],
      ]),
    );

    expect(screen.getAllByTestId("subagent-row")).toHaveLength(1);
    expect(screen.queryByText("Nested child")).toBeNull();
    expect(screen.queryByText(FIRST_LEAF)).toBeNull();

    fireEvent.click(screen.getByRole("button", { name: /Open agent, Inspect the codebase/ }));
    expect(issues.getPanel(`subagent:session-1:${ROOT_CALL}`)).toMatchObject({
      api: { component: "subagent" },
      title: "Inspect the codebase",
    });
  });

  it("opens each child row by its own call ID when rendered in details", () => {
    const { child } = rootAndChild();
    const issues = makeApi();
    useDockviewStore.setState({ api: issues, centerGroupId: CENTER_GROUP });
    renderMessage(child, new Map([[CHILD_CALL, [leafMessage("leaf-1", CHILD_CALL, FIRST_LEAF)]]]));

    expect(screen.getAllByTestId("subagent-row")).toHaveLength(1);
    expect(screen.queryByText(FIRST_LEAF)).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: /Open agent, Nested child/ }));
    expect(issues.getPanel(`subagent:session-1:${CHILD_CALL}`)).toBeTruthy();
  });

  it("stops malformed cyclic attribution without rendering nested rows inline", () => {
    const { root, child } = rootAndChild();
    renderMessage(
      root,
      new Map([
        [ROOT_CALL, [child]],
        [CHILD_CALL, [root]],
      ]),
    );
    expect(screen.getAllByTestId("subagent-row")).toHaveLength(1);
    expect(screen.getByTestId("subagent-row-title").textContent).toBe(ROOT_DESCRIPTION);
  });
});
