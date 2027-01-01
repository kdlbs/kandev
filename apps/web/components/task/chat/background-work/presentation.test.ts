import { describe, expect, it } from "vitest";
import {
  workloadDisplayLabel,
  workloadRowStatusLabelKey,
  workloadStateBadgeVariant,
} from "./presentation";

describe("workloadStateBadgeVariant", () => {
  it("uses neutral styling for failed work", () => {
    expect(workloadStateBadgeVariant("failed")).toBe("outline");
  });
});

describe("workloadRowStatusLabelKey", () => {
  it.each([
    [{ state: "failed", exit_code: 2 }, "task:backgroundExitStatus"],
    [{ state: "failed", exit_code: undefined }, "task:backgroundStateFailed"],
    [{ state: "failed", exit_code: 0 }, "task:backgroundStateFailed"],
  ] as const)("uses the appropriate history label for %o", (workload, expected) => {
    expect(workloadRowStatusLabelKey(workload)).toBe(expected);
  });
});

describe("workloadDisplayLabel", () => {
  // @covers AC-AGENTS-BACKGROUND-WORK-005.3, AC-AGENTS-BACKGROUND-WORK-005.5
  it.each([
    ["timeout 35 sprite exec -- bash -lc 'echo hello'", "sprite exec", "35s"],
    ["timeout 65s sprite exec -- bash -lc 'echo hello'", "sprite exec", "65s"],
    ["timeout 1.5m ./sprite exec -- bash -lc 'echo hello'", "./sprite exec", "1.5m"],
    ["timeout 60 npm run build", "npm run build", "60s"],
    ["timeout 60 npm run test", "npm run test", "60s"],
    ["timeout 30 git -C /repo status", "git /repo status", "30s"],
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
