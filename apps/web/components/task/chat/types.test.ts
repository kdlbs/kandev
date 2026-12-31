import { describe, expect, it } from "vitest";
import { sessionId as toSessionId, taskId as toTaskId, type Message } from "@/lib/types/http";
import {
  isImageOnlyMessage,
  isLaunchErrorSurfaceMessage,
  isMatchingTaskLaunchError,
  isTaskLaunchErrorOwnedBySession,
  isRichOutputMessage,
  hasVisibleRichContent,
  kandevToolStemOf,
  type ToolCallMetadata,
} from "./types";

function toolCall(rawName: string, field: "tool_name" | "title" | "content" = "title"): Message {
  const metadata: Record<string, unknown> = {
    status: "complete",
    normalized: { kind: "generic", generic: { name: "other" } },
  };
  if (field !== "content") metadata[field] = rawName;
  return {
    id: "message-1",
    session_id: toSessionId("session-1"),
    task_id: toTaskId("task-1"),
    author_type: "agent",
    content: field === "content" ? rawName : "",
    type: "tool_call",
    metadata,
    created_at: "2026-08-14T12:00:00Z",
  };
}

describe("historical Kandev provider fallback", () => {
  it.each([
    "kandev",
    "kandev-configuration",
    "kandev-rich-output",
    "kandev-walkthroughs",
    "kandev-diagnostics",
    "kandev-rich-output-extra",
    "foreign",
    null,
  ])(
    "checks the explicit historical provider %s before package-title fallback",
    (providerIdentifier) => {
      const message = toolCall("kandev-rich-output: show_rich_output_kandev");
      const metadata = message.metadata as ToolCallMetadata;
      metadata.normalized!.generic!.input = { raw_input: { providerIdentifier, args: {} } };
      expect(kandevToolStemOf(message)).toBe(
        providerIdentifier === "kandev" ? "show_rich_output" : null,
      );
    },
  );

  it.each(["kandev", "kandev-rich-output", "foreign", null])(
    "checks the explicit historical Codex server %s before package-title fallback",
    (server) => {
      const message = toolCall("mcp.kandev-rich-output.show_rich_output_kandev");
      const metadata = message.metadata as ToolCallMetadata;
      metadata.normalized!.generic!.input = {
        raw_input: { server, tool: "show_rich_output_kandev", arguments: {} },
      };
      expect(kandevToolStemOf(message)).toBe(server === "kandev" ? "show_rich_output" : null);
    },
  );
});

describe("kandevToolStemOf", () => {
  // @covers AC-AGENTS-AGENT-RICH-OUTPUT-002.9
  it("uses the persisted built-in package identity", () => {
    const message = toolCall("mcp.kandev-rich-output.show_rich_output_kandev");
    const metadata = message.metadata as ToolCallMetadata;
    metadata.normalized!.generic!.name = "kandev-rich-output/show_rich_output_kandev";
    expect(kandevToolStemOf(message)).toBe("show_rich_output");
    expect(isRichOutputMessage(message)).toBe(true);
  });

  it("does not let a package title override a normalized foreign identity", () => {
    const message = toolCall("mcp.kandev-rich-output.show_rich_output_kandev");
    (message.metadata as ToolCallMetadata).normalized!.generic!.name =
      "foreign/show_rich_output_kandev";
    expect(kandevToolStemOf(message)).toBeNull();
  });

  it.each(["tool_name", "title", "content"] as const)("reads the %s field", (field) => {
    expect(kandevToolStemOf(toolCall("mcp__kandev__show_rich_output_kandev", field))).toBe(
      "show_rich_output",
    );
  });

  it("ignores a generic category and keeps scanning", () => {
    expect(kandevToolStemOf(toolCall("mcp__kandev__show_rich_output_kandev"))).toBe(
      "show_rich_output",
    );
  });

  it("uses the normalized generic tool identity as a fallback", () => {
    const message = toolCall("");
    const metadata = message.metadata as ToolCallMetadata;
    metadata.normalized!.generic!.name = "show_rich_output_kandev";

    expect(kandevToolStemOf(message)).toBe("show_rich_output");
  });

  it("reads the persisted Cursor title when the generic name is only a category", () => {
    expect(kandevToolStemOf(toolCall("kandev: show_rich_output_kandev"))).toBe("show_rich_output");
  });

  it("recognizes the Copilot title and content", () => {
    const copilotTitle = "kandev-show_rich_output_kandev";
    const message = toolCall(copilotTitle);
    message.content = copilotTitle;

    expect(kandevToolStemOf(message)).toBe("show_rich_output");
    expect(isRichOutputMessage(message)).toBe(true);
  });

  it("rejects a Kandev title for a foreign persisted provider", () => {
    const message = toolCall("kandev: show_rich_output_kandev");
    const metadata = message.metadata as ToolCallMetadata;
    metadata.normalized!.generic!.input = {
      raw_input: {
        providerIdentifier: "github",
        toolName: "show_rich_output_kandev",
        args: {},
      },
    };

    expect(kandevToolStemOf(message)).toBeNull();
  });

  it("rejects a Copilot title when normalized identity is foreign", () => {
    const message = toolCall("kandev-show_rich_output_kandev");
    const metadata = message.metadata as ToolCallMetadata;
    metadata.normalized!.generic!.name = "github/show_rich_output_kandev";

    expect(kandevToolStemOf(message)).toBeNull();
    expect(isRichOutputMessage(message)).toBe(false);
  });

  it("rejects a Copilot title when raw_input names a foreign provider", () => {
    const message = toolCall("kandev-show_rich_output_kandev");
    const metadata = message.metadata as ToolCallMetadata;
    metadata.normalized!.generic!.input = {
      kind: "other",
      raw_input: { providerIdentifier: "github" },
    };

    expect(kandevToolStemOf(message)).toBeNull();
    expect(isRichOutputMessage(message)).toBe(false);
  });
});

describe("isRichOutputMessage", () => {
  it("matches only the exact Kandev rich-output tool call", () => {
    expect(isRichOutputMessage(toolCall("mcp__kandev__show_rich_output_kandev"))).toBe(true);
    expect(isRichOutputMessage(toolCall("kandev/show_rich_output_kandev"))).toBe(true);
    expect(isRichOutputMessage(toolCall("kandev: show_rich_output_kandev"))).toBe(true);
    expect(isRichOutputMessage(toolCall("mcp__kandev__show_walkthrough_kandev"))).toBe(false);
    expect(isRichOutputMessage(toolCall("kandev: Edit"))).toBe(false);
    expect(isRichOutputMessage(toolCall("other/show_rich_output_kandev"))).toBe(false);
    expect(isRichOutputMessage(toolCall("mcp__other__show_rich_output"))).toBe(false);
  });

  it("treats a namespaced normalized identity as authoritative", () => {
    const message = toolCall("mcp.kandev.show_rich_output_kandev");
    const metadata = message.metadata as ToolCallMetadata;
    metadata.normalized!.generic!.name = "other/show_rich_output_kandev";

    expect(isRichOutputMessage(message)).toBe(false);
  });

  it("rejects non-tool messages", () => {
    expect(isRichOutputMessage({ ...toolCall("show_rich_output_kandev"), type: "message" })).toBe(
      false,
    );
  });
});

describe("hasVisibleRichContent", () => {
  it.each([
    { thinking: "reasoning" },
    { todos: ["Review the change"] },
    { diff: "--- a/file\n+++ b/file" },
    { content_blocks: [{ type: "image", data: "image-data" }] },
    { content_blocks: [{ type: "resource_link", uri: "https://example.test" }] },
  ])("recognizes rendered rich metadata %#", (metadata) => {
    expect(hasVisibleRichContent(metadata)).toBe(true);
  });

  it.each([undefined, null, "metadata", {}, { todos: [] }, { content_blocks: [{ type: "text" }] }])(
    "ignores metadata without rendered rich content %#",
    (metadata) => {
      expect(hasVisibleRichContent(metadata)).toBe(false);
    },
  );
});

describe("isImageOnlyMessage", () => {
  function agentImageMessage(overrides: Partial<Message> = {}): Message {
    return {
      id: "image-message-1",
      session_id: toSessionId("session-1"),
      task_id: toTaskId("task-1"),
      author_type: "agent",
      content: "",
      type: "message",
      metadata: {
        content_blocks: [{ type: "image", data: "aW1hZ2U=", mime_type: "image/png" }],
      },
      created_at: "2026-12-30T00:00:00Z",
      ...overrides,
    };
  }

  // @covers AC-TASKS-IMAGE-THUMBNAILS-001.6
  it("matches blank agent message and content rows with image blocks", () => {
    expect(isImageOnlyMessage(agentImageMessage())).toBe(true);
    expect(isImageOnlyMessage(agentImageMessage({ type: "content", content: " \n\t " }))).toBe(
      true,
    );
  });

  // @covers AC-TASKS-IMAGE-THUMBNAILS-001.5
  it("keeps an unavailable image block image-only", () => {
    expect(
      isImageOnlyMessage(
        agentImageMessage({
          metadata: { content_blocks: [{ type: "image" }] },
        }),
      ),
    ).toBe(true);
  });

  it.each([
    { label: "user author", overrides: { author_type: "user" as const } },
    { label: "tool call row", overrides: { type: "tool_call" as const } },
    { label: "thinking row", overrides: { type: "thinking" as const } },
    { label: "visible text", overrides: { content: "Caption" } },
    { label: "missing metadata", overrides: { metadata: undefined } },
    { label: "no blocks", overrides: { metadata: { content_blocks: [] } } },
    { label: "text block only", overrides: { metadata: { content_blocks: [{ type: "text" }] } } },
  ])("rejects $label", ({ overrides }) => {
    expect(isImageOnlyMessage(agentImageMessage(overrides))).toBe(false);
  });

  it.each([
    { label: "thinking", metadata: { thinking: "reasoning" } },
    { label: "todos", metadata: { todos: ["Review"] } },
    { label: "diff", metadata: { diff: "--- a/file" } },
    {
      label: "resource link",
      metadata: { content_blocks: [{ type: "image" }, { type: "resource_link", uri: "u" }] },
    },
    {
      label: "other rich block",
      metadata: { content_blocks: [{ type: "image" }, { type: "audio" }] },
    },
  ])("rejects metadata with $label", ({ metadata }) => {
    const base = agentImageMessage();
    expect(isImageOnlyMessage({ ...base, metadata: { ...base.metadata, ...metadata } })).toBe(
      false,
    );
  });
});

describe("task launch error presentation predicates", () => {
  it("matches a summary error only by session and stamp", () => {
    const activeError = { session_id: "session-1", stamp: "stamp-1" };

    expect(
      isMatchingTaskLaunchError(activeError, {
        sessionId: "session-1",
        errorStamp: "stamp-1",
      }),
    ).toBe(true);
    expect(
      isMatchingTaskLaunchError(activeError, {
        sessionId: "session-2",
        errorStamp: "stamp-1",
      }),
    ).toBe(false);
    expect(
      isMatchingTaskLaunchError(activeError, {
        sessionId: "session-1",
        errorStamp: "old-stamp",
      }),
    ).toBe(false);
  });

  it("matches task-level errors only when the candidate has no session", () => {
    const activeError = { stamp: "stamp-1" };

    expect(isMatchingTaskLaunchError(activeError, { errorStamp: "stamp-1" })).toBe(true);
    expect(
      isMatchingTaskLaunchError(activeError, {
        sessionId: "session-1",
        errorStamp: "stamp-1",
      }),
    ).toBe(false);
  });

  it("keeps a task-wide card visible without giving it ownership of a prior session", () => {
    const activeError = { stamp: "stamp-1" };

    expect(isTaskLaunchErrorOwnedBySession(activeError, null)).toBe(true);
    expect(isTaskLaunchErrorOwnedBySession(activeError, undefined)).toBe(true);
    expect(isTaskLaunchErrorOwnedBySession(activeError, "prior-session")).toBe(false);
  });

  it("gives a session-owned error ownership only of its exact session", () => {
    const activeError = { session_id: "session-1", stamp: "stamp-1" };

    expect(isTaskLaunchErrorOwnedBySession(activeError, "session-1")).toBe(true);
    expect(isTaskLaunchErrorOwnedBySession(activeError, null)).toBe(false);
    expect(isTaskLaunchErrorOwnedBySession(activeError, "session-2")).toBe(false);
  });

  it.each([
    { metadata: { empty_turn: true }, expected: true },
    { metadata: { failure_kind: "missing_pr_branch" }, expected: true },
    { metadata: { failure_kind: "provider_quota_limited" }, expected: false },
    { metadata: undefined, expected: false },
  ])("classifies launch-only message noise", ({ metadata, expected }) => {
    expect(isLaunchErrorSurfaceMessage({ id: "message-1", metadata } as never)).toBe(expected);
  });
});
