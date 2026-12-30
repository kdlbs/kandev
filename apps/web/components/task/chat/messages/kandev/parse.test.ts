import { describe, expect, it } from "vitest";
import {
  extractKandevArgs,
  extractKandevStem,
  extractMcpResult,
  hasExplicitMcpError,
  shortId,
} from "./parse";

describe("extractKandevArgs", () => {
  it("unwraps arguments from the real Codex ACP MCP envelope", () => {
    const argumentsValue = { version: 1, title: "Service failures", blocks: [] };
    expect(
      extractKandevArgs({
        raw_input: {
          server: "kandev",
          tool: "show_rich_output_kandev",
          arguments: argumentsValue,
        },
      }),
    ).toEqual(argumentsValue);
  });

  it("unwraps args from the persisted Cursor ACP MCP envelope", () => {
    const argsValue = { version: 1, title: "Build health", blocks: [] };
    expect(
      extractKandevArgs({
        raw_input: {
          providerIdentifier: "kandev",
          toolName: "show_rich_output_kandev",
          args: argsValue,
        },
      }),
    ).toEqual(argsValue);
  });

  it("preserves direct Copilot raw_input arguments", () => {
    const argsValue = {
      version: 2,
      catalog_version: 1,
      title: "Synthetic report",
      spec: { root: "report", elements: {} },
    };
    expect(extractKandevArgs({ kind: "other", raw_input: argsValue })).toBe(argsValue);
  });
});

describe("extractKandevStem", () => {
  // @covers AC-AGENTS-AGENT-RICH-OUTPUT-002.9
  it.each([
    "kandev",
    "kandev-configuration",
    "kandev-rich-output",
    "kandev-walkthroughs",
    "kandev-diagnostics",
    "kandev-subscriptions",
  ])("recognizes the exact %s server in supported serialized formats", (server) => {
    for (const name of [
      `${server}/show_rich_output_kandev`,
      `mcp.${server}.show_rich_output_kandev`,
      `mcp__${server}__show_rich_output_kandev`,
      `${server}: show_rich_output_kandev`,
      `${server}-show_rich_output_kandev`,
    ]) {
      expect(extractKandevStem(` ${name} `), name).toBe("show_rich_output");
    }
  });

  it.each([
    "kandev-rich-output-extra/show_rich_output_kandev",
    "mcp.kandev.example.show_rich_output_kandev",
    "mcp__kandev-rich-output-extra__show_rich_output_kandev",
    "kandev-rich-output/mcp__other__show_rich_output_kandev",
    "kandev-rich-output/_kandev",
    "kandev-rich-output/show_rich_output",
  ])("rejects lookalike or malformed package identity %s", (name) => {
    expect(extractKandevStem(name)).toBeNull();
  });

  it("strips the mcp__kandev__ namespace and the _kandev suffix", () => {
    expect(extractKandevStem("mcp__kandev__list_tasks_kandev")).toBe("list_tasks");
  });

  it("handles the codex-style kandev/ prefix", () => {
    expect(extractKandevStem("kandev/list_tasks_kandev")).toBe("list_tasks");
  });

  it("handles the dotted Codex ACP title fallback", () => {
    expect(extractKandevStem("mcp.kandev.show_rich_output_kandev")).toBe("show_rich_output");
  });

  it("handles the Cursor ACP title fallback only for suffixed Kandev tools", () => {
    expect(extractKandevStem("kandev: show_rich_output_kandev")).toBe("show_rich_output");
    expect(extractKandevStem("kandev: Edit")).toBeNull();
    expect(extractKandevStem("kandev: mcp__github__list_issues_kandev")).toBeNull();
  });

  it("recognizes the Copilot Kandev prefix", () => {
    expect(extractKandevStem("kandev-show_rich_output_kandev")).toBe("show_rich_output");
    expect(extractKandevStem("kandev-mcp__github__list_issues_kandev")).toBeNull();
    expect(extractKandevStem("kandev-show_rich_output")).toBeNull();
    expect(extractKandevStem("other-show_rich_output_kandev")).toBe("other-show_rich_output");
  });

  it("handles a bare suffix-only name", () => {
    expect(extractKandevStem("create_task_kandev")).toBe("create_task");
  });

  it("returns null for non-kandev tools", () => {
    expect(extractKandevStem("mcp__github__list_issues")).toBeNull();
    expect(extractKandevStem("Edit")).toBeNull();
    expect(extractKandevStem("")).toBeNull();
    expect(extractKandevStem(undefined)).toBeNull();
  });

  it("returns null when the suffix is bare (no stem)", () => {
    expect(extractKandevStem("_kandev")).toBeNull();
  });
});

describe("extractMcpResult", () => {
  it("parses a single MCP content block", () => {
    const blocks = [{ type: "text", text: '{"steps": [{"name": "Backlog"}]}' }];
    expect(extractMcpResult(blocks)).toEqual({ steps: [{ name: "Backlog" }] });
  });

  it("joins multiple text blocks before JSON parsing", () => {
    const blocks = [
      { type: "text", text: '{"a":' },
      { type: "text", text: "1}" },
    ];
    expect(extractMcpResult(blocks)).toEqual({ a: 1 });
  });

  it("returns the raw string if blocks contain non-JSON text", () => {
    const blocks = [{ type: "text", text: "hello world" }];
    expect(extractMcpResult(blocks)).toBe("hello world");
  });

  it("unwraps a string containing JSON", () => {
    expect(extractMcpResult('{"foo":"bar"}')).toEqual({ foo: "bar" });
  });

  it("returns the raw string for non-JSON strings", () => {
    expect(extractMcpResult("not json")).toBe("not json");
  });

  it("returns null for empty/missing values", () => {
    expect(extractMcpResult(undefined)).toBeNull();
    expect(extractMcpResult(null)).toBeNull();
    expect(extractMcpResult("")).toBeNull();
    expect(extractMcpResult("   ")).toBeNull();
  });

  it("unwraps a CallToolResult-style object with content[]", () => {
    const wrapped = { content: [{ type: "text", text: '{"ok":true}' }] };
    expect(extractMcpResult(wrapped)).toEqual({ ok: true });
  });

  it("returns plain objects untouched", () => {
    expect(extractMcpResult({ foo: 1 })).toEqual({ foo: 1 });
  });

  it("prefers standard MCP structuredContent over its text fallback", () => {
    expect(
      extractMcpResult({
        content: [{ type: "text", text: "fallback" }],
        structuredContent: { version: 1, resolved_charts: [] },
      }),
    ).toEqual({ version: 1, resolved_charts: [] });
  });

  it("falls back to text content when structuredContent is null", () => {
    expect(
      extractMcpResult({
        _meta: null,
        content: [{ type: "text", text: '{"total":2,"workspaces":[{"id":"w1"}]}' }],
        structuredContent: null,
      }),
    ).toEqual({ total: 2, workspaces: [{ id: "w1" }] });
  });

  it("falls back to text content when structured_content is null", () => {
    expect(
      extractMcpResult({
        content: [{ type: "text", text: '{"total":1}' }],
        structured_content: null,
      }),
    ).toEqual({ total: 1 });
  });

  it("unwraps the raw result wrapper emitted by ACP clients", () => {
    expect(extractMcpResult({ result: '{"version":1,"resolved_charts":[]}' })).toEqual({
      version: 1,
      resolved_charts: [],
    });
  });

  it("unwraps the real Codex ACP rawOutput result object", () => {
    const snapshot = { version: 1, resolved_charts: [] };
    expect(
      extractMcpResult({
        error: null,
        result: {
          content: [{ type: "text", text: JSON.stringify(snapshot) }],
          structuredContent: snapshot,
        },
      }),
    ).toEqual(snapshot);
  });
});

describe("hasExplicitMcpError", () => {
  it("detects standard MCP isError envelopes and raw error markers", () => {
    expect(hasExplicitMcpError({ isError: true, content: [] })).toBe(true);
    expect(hasExplicitMcpError({ error: "MCP error: request denied" })).toBe(true);
    expect(hasExplicitMcpError('{"isError":true}')).toBe(true);
  });

  it("keeps successful wrappers and ordinary content successful", () => {
    expect(
      hasExplicitMcpError({
        error: null,
        result: { content: [{ type: "text", text: '{"ok":true}' }] },
      }),
    ).toBe(false);
    expect(hasExplicitMcpError({ success: true })).toBe(false);
    expect(hasExplicitMcpError({ content: [{ type: "text", text: "hello" }] })).toBe(false);
  });

  it("checks content after empty output and result envelopes", () => {
    const content = [{ type: "text", text: '{"error":"MCP error: denied"}' }];
    expect(hasExplicitMcpError({ output: "", content })).toBe(true);
    expect(hasExplicitMcpError({ result: null, content })).toBe(true);
  });
});

describe("shortId", () => {
  it("truncates long uuids with an ellipsis", () => {
    expect(shortId("4aad62c5-e549-495a-888b-14feecc28334")).toBe("4aad62c5…");
  });

  it("returns short ids unchanged", () => {
    expect(shortId("abc")).toBe("abc");
    expect(shortId("")).toBe("");
    expect(shortId(undefined)).toBe("");
  });
});
