import { describe, expect, it } from "vitest";
import { workloadDisplayLabel } from "./presentation";

describe("workloadDisplayLabel", () => {
  // @covers AC-AGENTS-BACKGROUND-WORK-005.3, AC-AGENTS-BACKGROUND-WORK-005.5
  it.each([
    ["timeout 35 sprite exec -- bash -lc 'echo hello'", "sprite exec", "35s"],
    ["timeout 65s sprite exec -- bash -lc 'echo hello'", "sprite exec", "65s"],
    ["timeout 1.5m ./sprite exec -- bash -lc 'echo hello'", "./sprite exec", "1.5m"],
  ])("derives a concise shell label from %s", (title, command, limit) => {
    expect(workloadDisplayLabel(title, "shell")).toEqual({
      kind: "localized",
      key: "task:backgroundTimedShellLabel",
      values: { command, limit },
    });
  });

  it.each([
    "npm run build --watch --filter=@kandev/a-very-long-package-name",
    "timeout --preserve-status 35s sprite exec -- bash -lc 'echo hello'",
    "timeout 35 sprite",
  ])("preserves an unrecognized reported title: %s", (title) => {
    expect(workloadDisplayLabel(title, "shell")).toEqual({ kind: "text", text: title });
  });

  it("uses a localized kind label when the reported title is blank", () => {
    expect(workloadDisplayLabel(" \n ", "monitor")).toEqual({
      kind: "localized",
      key: "task:backgroundKindMonitor",
    });
  });

  it("preserves timeout-like titles for non-shell workloads", () => {
    const title = "timeout 35 monitor status";
    expect(workloadDisplayLabel(title, "monitor")).toEqual({ kind: "text", text: title });
  });
});
