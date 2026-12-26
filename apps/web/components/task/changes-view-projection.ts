import { groupByRepositoryName } from "@/lib/group-by-repo";
import type { ChangedFile } from "./changes-panel-helpers";
import { changesFileSelectionKey, type ChangesFileSection } from "./changes-timeline-selection";

type WorkingFiles = {
  stagedFiles: ChangedFile[];
  unstagedFiles: ChangedFile[];
  rootOrder?: readonly string[];
};

type Render = (input: {
  readonly repositoryName: string;
  readonly section: ChangesFileSection;
  readonly files: readonly Readonly<{ id: string; path: string; status: string }>[];
}) => unknown;

export type ChangesViewGroup = { id: string; label: string; files: ChangedFile[] };

type ProjectedSection = {
  files: ChangedFile[];
  groupsByRepository: ReadonlyMap<string, ChangesViewGroup[]>;
};

export type ChangesViewProjection = {
  staged: ProjectedSection;
  unstaged: ProjectedSection;
  failure?: "invalid" | "exception";
};

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function validCount(count: number, limit: number): boolean {
  return Number.isInteger(count) && count > 0 && count <= limit;
}

function readGroup(value: unknown, remaining: Map<string, ChangedFile>): ChangesViewGroup | null {
  if (!isRecord(value)) return null;
  const { id, label, fileIds } = value;
  if (typeof id !== "string" || !id.trim() || typeof label !== "string" || !label.trim())
    return null;
  if (!Array.isArray(fileIds)) return null;
  const count = fileIds.length;
  if (!validCount(count, remaining.size)) return null;
  const files: ChangedFile[] = [];
  for (let index = 0; index < count; index++) {
    const key = fileIds[index];
    const file = remaining.get(key);
    if (!file) return null;
    remaining.delete(key);
    files.push(file);
  }
  return { id, label, files };
}

function readGroups(
  value: unknown,
  remaining: Map<string, ChangedFile>,
): ChangesViewGroup[] | null {
  if (!Array.isArray(value)) return null;
  const count = value.length;
  if (!validCount(count, remaining.size)) return null;
  const seen = new Set<string>();
  const groups: ChangesViewGroup[] = [];
  for (let index = 0; index < count; index++) {
    const group = readGroup(value[index], remaining);
    if (!group || seen.has(group.id)) return null;
    seen.add(group.id);
    groups.push(group);
  }
  return remaining.size === 0 ? groups : null;
}

function renderBucket(
  render: Render,
  section: ChangesFileSection,
  repositoryName: string,
  originals: ChangedFile[],
): ChangesViewGroup[] | "native" | null {
  const remaining = new Map<string, ChangedFile>();
  const files = originals.map((file) => {
    const id = changesFileSelectionKey(section, file);
    remaining.set(id, file);
    return Object.freeze({ id, path: file.path, status: file.status });
  });
  if (remaining.size !== originals.length) return null;
  const output = render(Object.freeze({ section, repositoryName, files: Object.freeze(files) }));
  if (output instanceof Promise) {
    // An unsupported async renderer may also reject after the native view is restored.
    void output.catch(() => undefined);
    return null;
  }
  if (!isRecord(output) || typeof output.then === "function") return null;
  const { kind } = output;
  if (kind === "native") return "native";
  return kind === "groups" ? readGroups(output.groups, remaining) : null;
}

function indexRepositories(files: ChangedFile[]) {
  const groups = groupByRepositoryName(files, (file) => file.repositoryName);
  return new Map(groups.map(({ repositoryName, items }) => [repositoryName, items]));
}

function projectSection(
  render: Render,
  section: ChangesFileSection,
  originals: ChangedFile[],
  buckets: Map<string, ChangedFile[]>,
  names: Set<string>,
): ProjectedSection | null {
  const groupsByRepository = new Map<string, ChangesViewGroup[]>();
  const files: ChangedFile[] = [];
  for (const name of names) {
    const bucket = buckets.get(name);
    if (!bucket) continue;
    const groups = renderBucket(render, section, name, bucket);
    if (!groups) return null;
    if (groups === "native") {
      for (const file of bucket) files.push(file);
      continue;
    }
    groupsByRepository.set(name, groups);
    for (const group of groups) {
      for (const file of group.files) files.push(file);
    }
  }
  return { files: groupsByRepository.size ? files : originals, groupsByRepository };
}

export function projectChangesView(input: WorkingFiles, render?: Render): ChangesViewProjection {
  const native: ChangesViewProjection = {
    staged: { files: input.stagedFiles, groupsByRepository: new Map() },
    unstaged: { files: input.unstagedFiles, groupsByRepository: new Map() },
  };
  if (!render) return native;
  const stagedBuckets = indexRepositories(input.stagedFiles);
  const unstagedBuckets = indexRepositories(input.unstagedFiles);
  // Match the timeline's first-seen repository order across both sections.
  const names = new Set([
    ...(input.rootOrder ?? []),
    ...stagedBuckets.keys(),
    ...unstagedBuckets.keys(),
  ]);
  try {
    const staged = projectSection(render, "staged", input.stagedFiles, stagedBuckets, names);
    if (!staged) return { ...native, failure: "invalid" };
    const unstaged = projectSection(
      render,
      "unstaged",
      input.unstagedFiles,
      unstagedBuckets,
      names,
    );
    if (!unstaged) return { ...native, failure: "invalid" };
    return { staged, unstaged };
  } catch {
    return { ...native, failure: "exception" };
  }
}
