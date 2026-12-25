import { describe, expect, it } from "vitest";
import type { ChangedFile } from "./changes-panel-helpers";
import {
  changedFileTargetsFromSelectionKeys,
  changesFileSelectionKey,
} from "./changes-timeline-selection";
import { projectChangesView } from "./changes-view-projection";

const PATH = "src/index.ts";

function file(repositoryName: string, changeLayer?: ChangedFile["changeLayer"]): ChangedFile {
  return {
    path: PATH,
    repositoryName,
    changeLayer,
    status: "modified",
    staged: changeLayer === "staged",
    plus: 1,
    minus: 0,
    oldPath: undefined,
  };
}

function group(id: string, ...fileIds: string[]) {
  return { id, label: id.toUpperCase(), fileIds };
}

function grouped(...groups: unknown[]) {
  return { kind: "groups", groups };
}

// @covers AC-PLUGINS-CHANGES-VIEWS-001.2
it("keeps native order and original arrays even with explicit repository ordering", () => {
  const input = {
    stagedFiles: [file("one", "staged")],
    unstagedFiles: [file("one"), file("two")],
    rootOrder: ["two", "one"],
  };
  for (const result of [
    projectChangesView(input),
    projectChangesView(input, () => ({ kind: "native" })),
  ]) {
    expect(result.failure).toBeUndefined();
    expect(result.staged.files).toBe(input.stagedFiles);
    expect(result.unstaged.files).toBe(input.unstagedFiles);
    expect(result.unstaged.groupsByRepository.size).toBe(0);
  }
});

// @covers AC-PLUGINS-CHANGES-VIEWS-001.3
it("partitions equal paths by repository, stage and layer in displayed order", () => {
  const staged = { ...file("one"), staged: true };
  const first = file("one");
  const layered = file("one", "unstaged");
  const second = file("two");
  const input = {
    stagedFiles: [staged],
    unstagedFiles: [first, second, layered],
    rootOrder: ["two", "one"],
  };
  const snapshots: unknown[] = [];
  const heading = group("first", changesFileSelectionKey("unstaged", layered));
  const result = projectChangesView(input, (snapshot) => {
    snapshots.push(snapshot);
    const { files } = snapshot;
    if (files.length === 2) return grouped(heading, group("last", files[0].id));
    return grouped(group("first", files[0].id));
  });
  const expected = [second, layered, first];
  expect(result.failure).toBeUndefined();
  expect(snapshots).toHaveLength(3);
  expect(snapshots).toContainEqual({
    repositoryName: "one",
    section: "staged",
    files: [{ id: changesFileSelectionKey("staged", staged), path: PATH, status: "modified" }],
  });
  expect(snapshots).toContainEqual({
    repositoryName: "one",
    section: "unstaged",
    files: [first, layered].map((original) => ({
      id: changesFileSelectionKey("unstaged", original),
      path: PATH,
      status: "modified",
    })),
  });
  expect(result.staged.files[0]).toBe(staged);
  expect(result.unstaged.files).toHaveLength(expected.length);
  expected.forEach((original, index) => expect(result.unstaged.files[index]).toBe(original));
  const keys = result.unstaged.files.map((original) =>
    changesFileSelectionKey("unstaged", original),
  );
  expect(changedFileTargetsFromSelectionKeys(keys)).toEqual([
    { repositoryName: "two", path: PATH },
    { repositoryName: "one", path: PATH, changeLayer: "unstaged" },
    { repositoryName: "one", path: PATH },
  ]);
  heading.label = "changed";
  heading.fileIds.length = 0;
  expect(result.unstaged.groupsByRepository.get("one")).toEqual([
    { id: "first", label: "FIRST", files: [layered] },
    { id: "last", label: "LAST", files: [first] },
  ]);
  expect(input.unstagedFiles).toEqual([first, second, layered]);
});

// @covers AC-PLUGINS-CHANGES-VIEWS-001.3
it("uses the current filtered originals and staged repository order alongside native buckets", () => {
  const original = file("one");
  const other = file("two");
  const updated = { ...original, plus: 12 };
  const stagedFiles = [file("one", "staged")];
  const seen: string[] = [];
  function project(unstagedFiles: ChangedFile[]) {
    return projectChangesView(
      { stagedFiles, unstagedFiles },
      ({ files, section, repositoryName }) => {
        seen.push(repositoryName);
        if (section === "staged" || repositoryName === "two") return { kind: "native" };
        return grouped(group("visible", files[0].id));
      },
    );
  }
  expect(project([other, original]).unstaged.files).toEqual([original, other]);
  seen.length = 0;
  const filtered = project([updated]);
  expect(seen).toEqual(["one", "one"]);
  expect(filtered.unstaged.files).toHaveLength(1);
  expect(filtered.unstaged.files[0]).toBe(updated);
  expect(filtered.unstaged.groupsByRepository.get("one")?.[0].files[0]).toBe(updated);
});

// @covers AC-PLUGINS-CHANGES-VIEWS-001.6
describe("invalid results discard all headings and restore native files", () => {
  const one = file("one");
  const two = file("two");
  const three = file("two", "unstaged");
  const firstId = changesFileSelectionKey("unstaged", one);
  const a = changesFileSelectionKey("unstaged", two);
  const b = changesFileSelectionKey("unstaged", three);
  const valid = group("both", b, a);
  const malformedIds = new Proxy([], { get: () => -1 });

  it.each([
    ["missing", grouped(group("a", a))],
    ["repeated", grouped(group("a", a, a))],
    ["foreign", grouped(group("a", firstId, b))],
    ["duplicate group ID", grouped(group("a", a), group("a", b))],
    ["empty group ID", grouped({ ...valid, id: " " })],
    ["empty label", grouped({ ...valid, label: " " })],
    ["nontext label", grouped({ ...valid, label: {} })],
    ["empty group", grouped(group("a"), valid)],
    ["malformed array length", grouped({ ...group("a"), fileIds: malformedIds }, valid)],
    ["no groups", grouped()],
    ["unknown kind", { kind: "other" }],
    ["async", Promise.resolve(grouped(valid))],
  ])("rejects %s in the second bucket", (_, output) => {
    const input = { stagedFiles: [], unstagedFiles: [one, two, three] };
    const result = projectChangesView(input, ({ repositoryName }) =>
      repositoryName === "one" ? grouped(group("first", firstId)) : output,
    );
    expect(result.failure).toBe("invalid");
    expect(result.unstaged.files).toBe(input.unstagedFiles);
    expect(result.unstaged.groupsByRepository.size).toBe(0);
  });

  it.each(["throw", "mutate", "throw from a getter"])(
    "contains a provider that tries to %s",
    (action) => {
      const input = { stagedFiles: [file("one", "staged")], unstagedFiles: [one, two, three] };
      const before = structuredClone(input);
      const result = projectChangesView(input, ({ section, files }) => {
        if (section === "staged") return grouped(group("first", files[0].id));
        if (action === "throw") throw new Error("failed");
        if (action === "throw from a getter")
          return grouped({
            get label() {
              throw new Error("unreadable");
            },
            id: "first",
            fileIds: [files[0].id],
          });
        Object.assign(files[0], { path: "changed" });
        return grouped(group("changed", files[0].id));
      });
      expect(result.failure).toBe("exception");
      expect(result.staged.groupsByRepository.size).toBe(0);
      expect(result.staged.files).toBe(input.stagedFiles);
      expect(result.unstaged.files).toBe(input.unstagedFiles);
      expect(input).toEqual(before);
    },
  );

  it("rejects ambiguous original identities", () => {
    const input = { stagedFiles: [], unstagedFiles: [one, { ...one }] };
    const result = projectChangesView(input, () => grouped(group("first", firstId)));
    expect(result.failure).toBe("invalid");
    expect(result.unstaged.files).toBe(input.unstagedFiles);
  });
});
