import { describe, expect, it } from "vitest";
import {
  effectiveWorkflowSelection,
  focusedWorkflowId,
  mergeSubsetOrder,
  normalizeIds,
  resolveBoardSelection,
  resolveSelection,
  scopedSelection,
  toggleId,
} from "./workflow-selection";

describe("workflow selection helpers", () => {
  it("normalizes: trims, drops empties, dedupes, sorts", () => {
    expect(normalizeIds([" b", "", "a", "b"])).toEqual(["a", "b"]);
  });

  it("resolves against an authoritative list and keeps IDs as given otherwise", () => {
    expect(resolveSelection(["a", "x"], ["a", "b"])).toEqual(["a"]);
    expect(resolveSelection(["a", "x"], undefined)).toEqual(["a", "x"]);
    expect(resolveSelection(["x"], ["a"])).toEqual([]);
  });

  it("reads a selection as empty under a different workspace", () => {
    expect(scopedSelection(["a"], "w1", "w2")).toEqual([]);
    expect(scopedSelection(["a"], "w1", "w1")).toEqual(["a"]);
    expect(scopedSelection(["a"], null, "w2")).toEqual(["a"]);
  });

  it("route workflow overrides persisted when valid or metadata unloaded", () => {
    expect(effectiveWorkflowSelection("r", ["a", "b"], undefined)).toEqual(["r"]);
    expect(effectiveWorkflowSelection("r", ["a", "b"], ["r", "a"])).toEqual(["r"]);
    expect(effectiveWorkflowSelection("zz", ["a", "b"], ["r", "a"])).toEqual(["a", "b"]);
    expect(effectiveWorkflowSelection(null, ["a"], ["a"])).toEqual(["a"]);
  });

  it("toggles from the given set", () => {
    expect(toggleId(["a"], "b")).toEqual(["a", "b"]);
    expect(toggleId(["a", "b"], "a")).toEqual(["b"]);
    expect(toggleId(toggleId([], "a"), "a")).toEqual([]);
  });

  it("merges a reordered subset into the full order", () => {
    expect(mergeSubsetOrder(["a", "b", "c", "d"], ["d", "a"])).toEqual(["d", "b", "c", "a"]);
    expect(mergeSubsetOrder(["a", "b", "c"], ["c", "gone", "a"])).toEqual(["c", "b", "a"]);
  });

  it("focuses only a sole resolved workflow", () => {
    expect(focusedWorkflowId(["a"])).toBe("a");
    expect(focusedWorkflowId(["a", "b"])).toBeNull();
    expect(focusedWorkflowId([])).toBeNull();
  });
});

describe("resolveBoardSelection authority", () => {
  const base = {
    routeWorkflowId: null,
    persistedIds: ["a", "hidden"],
    selectionWorkspaceId: "ws",
    activeWorkspaceId: "ws",
  };

  it("keeps every selected id while the workspace list is not authoritative", () => {
    expect(resolveBoardSelection({ ...base, workspaceWorkflowIds: undefined })).toEqual([
      "a",
      "hidden",
    ]);
  });

  it("honours a route workflow id as given while the list is not authoritative", () => {
    expect(
      resolveBoardSelection({ ...base, routeWorkflowId: "r", workspaceWorkflowIds: undefined }),
    ).toEqual(["r"]);
  });

  it("drops ids absent from an authoritative list", () => {
    expect(resolveBoardSelection({ ...base, workspaceWorkflowIds: ["a"] })).toEqual(["a"]);
  });
});
