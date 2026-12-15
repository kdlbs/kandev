import { describe, expect, it } from "vitest";
import type { EnvFile } from "@/lib/types/task-environment";
import {
  activeFilter,
  countEnvironmentStates,
  envFileGitWarning,
  filterGroupRows,
  nextFilter,
} from "./environment-filter";

type Row = { key: string; pending?: boolean; conflict?: boolean };
const rows: Row[] = [
  { key: "API_URL", pending: true },
  { key: "NPM_TOKEN", conflict: true },
  { key: "LOG_LEVEL" },
];
const flags = (row: Row) => ({ pending: row.pending, conflict: row.conflict });

describe("filterGroupRows", () => {
  it("shows every row without a filter", () => {
    expect(filterGroupRows(rows, flags, null)).toEqual({ rows, total: 3, hidden: false });
  });

  it("keeps matching rows and reports matched of total", () => {
    const result = filterGroupRows(rows, flags, "pending");
    expect(result.rows.map((row) => row.key)).toEqual(["API_URL"]);
    expect(result).toMatchObject({ total: 3, hidden: false });
  });

  it("hides a group without a matching row", () => {
    expect(filterGroupRows(rows, flags, "missing").hidden).toBe(true);
    expect(filterGroupRows([], flags, "conflict").hidden).toBe(true);
  });

  it("keeps a whole group whose header matches, even with no rows", () => {
    expect(filterGroupRows(rows, flags, "git", { git: true })).toEqual({
      rows,
      total: 3,
      hidden: false,
    });
    expect(filterGroupRows([], flags, "git", { git: true }).hidden).toBe(false);
  });
});

describe("envFileGitWarning", () => {
  const file = (overrides: Partial<EnvFile>): EnvFile => ({
    path: ".env",
    kind: "worktree",
    tracked: false,
    entries: [],
    ...overrides,
  });

  it("warns for tracked or not-ignored worktree files only", () => {
    expect(envFileGitWarning(file({ ignore_status: "not_ignored" }))).toBe("not_ignored");
    expect(envFileGitWarning(file({ tracked: true, ignore_status: "not_ignored" }))).toBe(
      "tracked",
    );
    expect(envFileGitWarning(file({ ignore_status: "ignored" }))).toBeNull();
    expect(envFileGitWarning(file({ ignore_status: "unknown" }))).toBeNull();
    expect(envFileGitWarning(file({ kind: "shared", ignore_status: "not_ignored" }))).toBeNull();
    expect(envFileGitWarning(file({ kind: "external", tracked: true }))).toBeNull();
  });
});

describe("countEnvironmentStates", () => {
  it("counts distinct keys, missing references, and warned files", () => {
    expect(
      countEnvironmentStates({
        pendingKeys: 2,
        conflictKeys: 1,
        missingReferences: 1,
        files: [
          { kind: "worktree", tracked: true },
          { kind: "worktree", tracked: false },
        ],
      }),
    ).toEqual({ pending: 2, conflict: 1, missing: 1, git: 1 });
  });
});

describe("nextFilter", () => {
  const counts = { pending: 2, conflict: 1, missing: 0, git: 1 };

  it("selects, replaces, and clears with the same chip", () => {
    expect(nextFilter(null, "pending")).toBe("pending");
    expect(nextFilter("pending", "git")).toBe("git");
    expect(nextFilter("git", "git")).toBeNull();
  });

  it("drops a filter whose count reached zero", () => {
    expect(activeFilter("missing", counts)).toBeNull();
    expect(activeFilter("pending", counts)).toBe("pending");
  });
});
