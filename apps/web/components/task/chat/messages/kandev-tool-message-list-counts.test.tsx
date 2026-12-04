import { describe, expect, it } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { sessionId as toSessionId, taskId as toTaskId, type Message } from "@/lib/types/http";
import { KandevToolMessage } from "./kandev-tool-message";
import { kandevToolCall } from "./kandev-tool-message.test-helpers";

const COMPLETED = "Completed";
const ERROR_ICON = "tabler-icon-x";
const WORKSPACE_ID = "ws-list-counts-123456";

type RenderOptions = {
  toolName: string;
  input?: Record<string, unknown>;
  resultJson?: unknown;
  output?: unknown;
  status?: "pending" | "running" | "in_progress" | "complete" | "error";
  permissionMessage?: Message;
};

function renderToolCall({ permissionMessage, ...options }: RenderOptions) {
  return renderToStaticMarkup(
    <KandevToolMessage comment={kandevToolCall(options)} permissionMessage={permissionMessage} />,
  );
}

const TOOL_AGENTS = "list_agents_kandev";
const TOOL_WORKSPACES = "list_workspaces_kandev";
const TOOL_WORKFLOWS = "list_workflows_kandev";
const CURSOR_AGENTS = `kandev: ${TOOL_AGENTS}`;
const CURSOR_WORKSPACES = `kandev: ${TOOL_WORKSPACES}`;
const CURSOR_WORKFLOWS = `kandev: ${TOOL_WORKFLOWS}`;

const DISCOVERY_LISTS = [
  [TOOL_AGENTS, CURSOR_AGENTS],
  [TOOL_WORKSPACES, CURSOR_WORKSPACES],
  [TOOL_WORKFLOWS, CURSOR_WORKFLOWS],
] as const;

const ZERO_COUNTS = [
  [TOOL_AGENTS, { agents: [] }, "0 agents"],
  [TOOL_WORKSPACES, { workspaces: [] }, "0 workspaces"],
  [TOOL_WORKFLOWS, { workflows: [] }, "0 workflows"],
] as const;

const LIST_COUNTS = [
  [TOOL_AGENTS, { agents: [{ id: "a1", name: "Reviewer" }] }, "1 agent"],
  [
    TOOL_WORKSPACES,
    {
      workspaces: [
        { id: "w1", name: "Main" },
        { id: "w2", name: "Side" },
      ],
    },
    "2 workspaces",
  ],
  [TOOL_WORKFLOWS, { workflows: [{ id: "f1" }, { id: "f2" }, { id: "f3" }] }, "3 workflows"],
] as const;

function pendingPermissionMessage(toolCallId: string): Message {
  return {
    id: "perm-1",
    session_id: toSessionId("s1"),
    task_id: toTaskId("t1"),
    author_type: "agent",
    content: "permission",
    type: "permission_request",
    created_at: "2026-05-21T10:00:01Z",
    metadata: {
      request_id: "req-1",
      pending_id: "pend-1",
      tool_call_id: toolCallId,
      action_type: "mcp_tool",
      action_details: {},
      options: [
        { option_id: "allow", name: "Allow", kind: "allow_once" },
        { option_id: "reject", name: "Reject", kind: "reject_once" },
      ],
    },
  } as Message;
}

function resolvedPermissionMessage(toolCallId: string, status: "approved" | "rejected"): Message {
  const message = pendingPermissionMessage(toolCallId);
  return {
    ...message,
    metadata: { ...(message.metadata as object), status },
  } as Message;
}

describe("KandevToolMessage discovery list counts", () => {
  it.each(DISCOVERY_LISTS)(
    "shows completion for %s when count data is absent",
    (_label, toolName) => {
      const html = renderToolCall({ toolName, resultJson: { success: true } });

      expect(html).toContain(COMPLETED);
      expect(html).not.toMatch(/0 (agents|workspaces|workflows)/);
    },
  );

  it.each(ZERO_COUNTS)("shows a known zero count for %s", (toolName, resultJson, count) => {
    const html = renderToolCall({ toolName, resultJson });

    expect(html).toContain(count);
    expect(html).not.toContain(COMPLETED);
  });

  it.each(LIST_COUNTS)("shows the item count for %s", (toolName, resultJson, count) => {
    const html = renderToolCall({ toolName, resultJson });

    expect(html).toContain(count);
    expect(html).not.toContain(COMPLETED);
  });

  it("prefers a valid total over the array length", () => {
    const html = renderToolCall({
      toolName: CURSOR_AGENTS,
      resultJson: { agents: [{ id: "a1", name: "Reviewer" }], total: 3 },
    });

    expect(html).toContain("3 agents");
    expect(html).not.toContain("1 agent");
  });

  it.each([
    ["a negative total", -1],
    ["a fractional total", 1.5],
    ["a non-number total", "2"],
  ])("falls back to the array length for %s", (_label, total) => {
    const html = renderToolCall({
      toolName: CURSOR_WORKSPACES,
      resultJson: { workspaces: [{ id: "w1", name: "Main" }], total },
    });

    expect(html).toContain("1 workspace");
    expect(html).not.toContain(COMPLETED);
  });

  it.each([
    ["a negative total", -1],
    ["a fractional total", 1.5],
    ["a non-number total", "2"],
  ])("shows completion when only %s is available", (_label, total) => {
    const html = renderToolCall({
      toolName: CURSOR_AGENTS,
      resultJson: { total },
    });

    expect(html).toContain(COMPLETED);
    expect(html).not.toMatch(/0 agents/);
  });

  it("renders items in the expandable body", () => {
    const html = renderToolCall({
      toolName: CURSOR_AGENTS,
      status: "running",
      resultJson: { agents: [{ id: "a1", name: "Reviewer" }] },
    });

    expect(html).toContain("1 agent");
    expect(html).toContain("Reviewer");
  });

  it("keeps workspace context and the separator beside a numeric count", () => {
    const html = renderToolCall({
      toolName: CURSOR_WORKFLOWS,
      input: { workspace_id: WORKSPACE_ID },
      resultJson: {
        workflows: [
          { id: "f1", name: "Release workflow" },
          { id: "f2", name: "Review workflow" },
        ],
        total: 2,
      },
    });

    const workspaceIndex = html.indexOf(`title="${WORKSPACE_ID}"`);
    const separatorIndex = html.indexOf("·", workspaceIndex);
    const countIndex = html.indexOf("2 workflows", separatorIndex);
    expect(workspaceIndex).toBeGreaterThanOrEqual(0);
    expect(separatorIndex).toBeGreaterThan(workspaceIndex);
    expect(countIndex).toBeGreaterThan(separatorIndex);
  });

  it("keeps workspace context without a separator when the count is unknown", () => {
    const html = renderToolCall({
      toolName: CURSOR_WORKFLOWS,
      input: { workspace_id: WORKSPACE_ID },
      resultJson: { success: true },
    });

    expect(html).toContain(`title="${WORKSPACE_ID}"`);
    expect(html).toContain(COMPLETED);
    expect(html).not.toContain("·");
    expect(html).not.toContain("0 workflows");
  });
});

describe("KandevToolMessage discovery list completion boundaries", () => {
  it.each(DISCOVERY_LISTS)(
    "shows an error for %s when a completed call carries an explicit error",
    (_label, toolName) => {
      const html = renderToolCall({
        toolName,
        status: "complete",
        output: { error: "MCP error: request failed" },
      });

      expect(html).not.toContain(COMPLETED);
      expect(html).toContain(ERROR_ICON);
    },
  );

  it.each(DISCOVERY_LISTS)(
    "keeps the MCP isError marker for %s before parsing text content",
    (_label, toolName) => {
      const html = renderToolCall({
        toolName,
        status: "complete",
        output: {
          isError: true,
          content: [{ type: "text", text: '{"success":true}' }],
        },
      });

      expect(html).not.toContain(COMPLETED);
      expect(html).toContain(ERROR_ICON);
    },
  );

  it("shows the error status instead of completion for a failed list", () => {
    const html = renderToolCall({
      toolName: CURSOR_AGENTS,
      status: "error",
      resultJson: { success: true },
    });

    expect(html).not.toContain(COMPLETED);
    expect(html).toContain(ERROR_ICON);
  });

  it("shows pending permission instead of completion", () => {
    const html = renderToolCall({
      toolName: CURSOR_WORKSPACES,
      status: "pending",
      resultJson: { success: true },
      permissionMessage: pendingPermissionMessage("tc-1"),
    });

    expect(html).not.toContain(COMPLETED);
    expect(html).toContain("tabler-icon-clock");
  });

  it("shows rejected permission instead of completion", () => {
    const html = renderToolCall({
      toolName: CURSOR_WORKFLOWS,
      resultJson: { success: true },
      permissionMessage: resolvedPermissionMessage("tc-1", "rejected"),
    });

    expect(html).not.toContain(COMPLETED);
    expect(html).toContain(ERROR_ICON);
  });

  it("shows completion once a permission is approved and the call succeeds", () => {
    const html = renderToolCall({
      toolName: CURSOR_WORKFLOWS,
      status: "complete",
      resultJson: { success: true },
      permissionMessage: resolvedPermissionMessage("tc-1", "approved"),
    });

    expect(html).toContain(COMPLETED);
  });
});
