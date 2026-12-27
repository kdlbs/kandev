import { describe, expect, it } from "vitest";
import type { FileInfo, GitStatusEntry } from "@/lib/state/slices/session-runtime/types";
import { resetGitSummary } from "./reset-env-git-summary";

function status(overrides: Partial<GitStatusEntry> = {}): GitStatusEntry {
  return {
    status_state: "ready",
    detail_state: "ready",
    branch: "feature/x",
    remote_branch: null,
    modified: [],
    added: [],
    deleted: [],
    untracked: [],
    renamed: [],
    ahead: 0,
    behind: 0,
    files: {},
    timestamp: null,
    ...overrides,
  };
}

function file(path: string): FileInfo {
  return { path, status: "modified", staged: false };
}

describe("resetGitSummary", () => {
  it("counts the changed files the Changes panel lists, across repositories", () => {
    const summary = resetGitSummary([
      status({ repository_name: "api", files: { "a.go": file("a.go"), "b.go": file("b.go") } }),
      status({ repository_name: "web", files: { "a.go": file("a.go") } }),
    ]);
    expect(summary.uncommittedFiles).toBe(3);
  });

  it("tolerates live entries without the per-category path lists", () => {
    const live = { ...status({ files: { "a.go": file("a.go") } }) } as Partial<GitStatusEntry>;
    delete live.modified;
    delete live.untracked;
    delete live.ahead;
    expect(resetGitSummary([live as GitStatusEntry])).toEqual({
      uncommittedFiles: 1,
      hasCommitsToPush: false,
    });
  });

  it("offers a push only for commits the upstream or a never-pushed branch lacks", () => {
    expect(resetGitSummary([status({ ahead: 2 })]).hasCommitsToPush).toBe(true);
    expect(
      resetGitSummary([status({ remote_branch: "origin/x", ahead: 2, remote_ahead: 0 })])
        .hasCommitsToPush,
    ).toBe(false);
    expect(
      resetGitSummary([status({ remote_branch: "origin/x", remote_ahead: 1 })]).hasCommitsToPush,
    ).toBe(true);
    expect(resetGitSummary([status()]).hasCommitsToPush).toBe(false);
  });

  it("reports unknown while status is missing, loading, or incomplete", () => {
    expect(resetGitSummary([])).toEqual({ uncommittedFiles: null, hasCommitsToPush: null });
    expect(resetGitSummary([status({ status_state: "loading", ahead: 1 })])).toEqual({
      uncommittedFiles: null,
      hasCommitsToPush: null,
    });
    const partial = resetGitSummary([
      status({ files_complete: false, detail_state: "pending", files: { a: file("a") } }),
    ]);
    expect(partial).toEqual({ uncommittedFiles: null, hasCommitsToPush: null });
  });
});
