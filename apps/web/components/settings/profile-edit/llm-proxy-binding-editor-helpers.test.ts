import { describe, expect, it } from "vitest";
import {
  nextGroupIndex,
  rowsAfterWorkspaceChange,
  type EditorRow,
} from "./llm-proxy-binding-editor-helpers";

const OPENAI = "/openai";
const ANTHROPIC = "/anthropic";
const GLOBAL_SECRET = "global-secret";

function row(overrides: Partial<EditorRow> = {}): EditorRow {
  return {
    routeId: OPENAI,
    authKind: "authorization_bearer",
    source: "secret",
    secretId: GLOBAL_SECRET,
    handleId: "",
    workspaceId: "",
    groupIndex: 0,
    ...overrides,
  };
}

describe("rowsAfterWorkspaceChange", () => {
  it("keeps Global secret selections and clears scoped references", () => {
    const rows = [
      row({ secretId: GLOBAL_SECRET }),
      row({ secretId: "workspace-secret", workspaceId: "ws-1", groupIndex: 1 }),
      row({ source: "handle", secretId: "", handleId: "handle-1", workspaceId: "ws-1" }),
    ];

    expect(rowsAfterWorkspaceChange(rows, new Set([GLOBAL_SECRET]))).toEqual([
      row({ secretId: GLOBAL_SECRET }),
      row({ secretId: "", workspaceId: "ws-1", groupIndex: 1 }),
      row({
        source: "handle",
        secretId: "",
        handleId: "",
        workspaceId: "ws-1",
      }),
    ]);
  });
});

describe("nextGroupIndex", () => {
  it("derives used groups from the current row routes", () => {
    const groups = [[OPENAI], [ANTHROPIC], ["/gateway"]];
    const rows = [
      row({ routeId: OPENAI, groupIndex: 2 }),
      row({ routeId: ANTHROPIC, groupIndex: 0 }),
    ];

    expect(nextGroupIndex(groups, rows)).toBe(2);
  });

  it("returns -1 when every group is already used", () => {
    const groups = [[OPENAI], [ANTHROPIC]];
    const rows = [row({ routeId: OPENAI }), row({ routeId: ANTHROPIC })];

    expect(nextGroupIndex(groups, rows)).toBe(-1);
  });
});
