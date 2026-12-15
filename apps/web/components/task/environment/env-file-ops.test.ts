import { describe, expect, it } from "vitest";
import type { EnvFile } from "@/lib/types/task-environment";
import { envFileEntryOps, envFileKeyTaken } from "./env-file-ops";

const file: EnvFile = {
  path: ".env",
  kind: "worktree",
  tracked: false,
  entries: [
    { key: "A", value: "1", line: 1, editable: true },
    { key: "B", value: "2", line: 2, editable: true },
  ],
};

describe("envFileEntryOps", () => {
  it("sets the value when the key is unchanged or new", () => {
    expect(envFileEntryOps("A", "A", "x")).toEqual([{ op: "set", key: "A", value: "x" }]);
    expect(envFileEntryOps(undefined, "C", "x")).toEqual([{ op: "set", key: "C", value: "x" }]);
  });

  it("renames in place before setting the value", () => {
    expect(envFileEntryOps("A", "Z", "x")).toEqual([
      { op: "rename", key: "A", new_key: "Z" },
      { op: "set", key: "Z", value: "x" },
    ]);
  });
});

describe("envFileKeyTaken", () => {
  it("flags adding or renaming onto another entry's key", () => {
    expect(envFileKeyTaken(file, undefined, "B")).toBe(true);
    expect(envFileKeyTaken(file, "A", "B")).toBe(true);
  });

  it("allows keeping the same key or using a new one", () => {
    expect(envFileKeyTaken(file, "A", "A")).toBe(false);
    expect(envFileKeyTaken(file, undefined, "C")).toBe(false);
  });
});
