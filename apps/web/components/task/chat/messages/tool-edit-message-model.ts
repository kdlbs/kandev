import type { FileMutation } from "@/lib/diff";

type ModifyFilePayload = {
  file_path?: string;
  mutations?: FileMutation[];
};

export type FileGroupOperation = "edit" | "write" | "delete" | "rename";

export type FileTargetGroup = {
  path: string;
  destinationPath?: string;
  mutations: FileMutation[];
  operation: FileGroupOperation;
};

function operationOf(mutation: FileMutation): FileGroupOperation {
  switch ((mutation.type ?? "").toLowerCase()) {
    case "rename":
      return "rename";
    case "delete":
      return "delete";
    case "create":
    case "replace":
    case "write":
      return "write";
    default:
      return "edit";
  }
}

function mutationPath(mutation: FileMutation, parent: string): string {
  return (mutation.file_path?.trim() || parent).trim();
}

function appendMutation(group: FileTargetGroup, mutation: FileMutation): void {
  group.mutations.push(mutation);
  if (group.operation !== "rename" || group.destinationPath) return;
  const destination = mutation.new_path?.trim();
  if (destination) group.destinationPath = destination;
}

/** Group mutations by exact source path while preserving provider order. */
export function buildFileGroups(modify: ModifyFilePayload | undefined): FileTargetGroup[] {
  const parent = modify?.file_path?.trim() ?? "";
  const mutations = modify?.mutations ?? [];
  if (mutations.length === 0) {
    return parent ? [{ path: parent, mutations: [], operation: "edit" }] : [];
  }
  const groups = new Map<string, FileTargetGroup>();
  for (const mutation of mutations) {
    const key = mutationPath(mutation, parent);
    let group = groups.get(key);
    if (!group) {
      group = { path: key, mutations: [], operation: operationOf(mutation) };
      groups.set(key, group);
    }
    appendMutation(group, mutation);
  }
  return [...groups.values()];
}

export function mutationBodyAvailable(mutation: FileMutation): boolean {
  if (mutation.diff && mutation.diff.trim() !== "") return true;
  return typeof mutation.content === "string" && mutation.content.length > 0;
}

function knownEmptyWrite(group: FileTargetGroup): boolean {
  if (group.operation !== "write") return false;
  return group.mutations.some(
    (mutation) =>
      mutation.line_count === 0 ||
      ((mutation.type === "create" || mutation.type === "replace") && mutation.content === ""),
  );
}

export function groupHasBody(group: FileTargetGroup): boolean {
  return group.mutations.some(mutationBodyAvailable);
}

export function groupNeedsDetailsFallback(group: FileTargetGroup): boolean {
  if (group.operation === "rename" || group.operation === "delete") return false;
  return !groupHasBody(group) && !knownEmptyWrite(group);
}

export function countContentLines(content: string): number {
  if (content === "") return 0;
  const normalized = content.replaceAll("\r\n", "\n");
  let count = 0;
  for (const _character of normalized.matchAll(/\n/g)) count += 1;
  return normalized.endsWith("\n") ? count : count + 1;
}

export function writeLineCount(group: FileTargetGroup, status: string | undefined): number | null {
  if (group.operation !== "write" || status === "error" || status === "cancelled") return null;
  for (const mutation of group.mutations) {
    if (typeof mutation.line_count === "number") return mutation.line_count;
  }
  if (status !== "complete") return null;
  for (const mutation of group.mutations) {
    if (typeof mutation.content === "string") return countContentLines(mutation.content);
  }
  return null;
}

export function verifiedDiffCounts(
  group: FileTargetGroup,
  status: string | undefined,
): { additions: number; deletions: number } | null {
  if (status === "error" || status === "cancelled") return null;
  for (const mutation of group.mutations) {
    if (typeof mutation.additions === "number" && typeof mutation.deletions === "number") {
      return { additions: mutation.additions, deletions: mutation.deletions };
    }
  }
  return null;
}

export function actionPathForGroup(group: FileTargetGroup): string {
  if (group.operation === "rename" && group.destinationPath) return group.destinationPath;
  return group.path;
}
