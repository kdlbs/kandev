import type { WorkspaceIgnoredEntry } from "@/lib/types/workspace-files";
import { splitChangesFilePath, type ChangesTreeNode } from "./changes-file-tree-model";
import { matchesChangesFileQuery } from "./changes-panel-file-filter";
import type { ChangedFile } from "./changes-panel-helpers";

/** An ignored row. It is deliberately not a ChangedFile, so Git actions cannot receive it. */
export type ChangesIgnoredItem = {
  repositoryName: string;
  /** Repository-relative path. */
  path: string;
  /** Task-root-relative path, used to read a folder's contents. */
  treePath: string;
  isDir: boolean;
  expanded: boolean;
  status?: "loading" | "error";
};

export function toIgnoredItem(entry: WorkspaceIgnoredEntry): ChangesIgnoredItem {
  return {
    repositoryName: entry.repository_name,
    path: entry.path,
    treePath: entry.tree_path,
    isDir: entry.is_dir,
    expanded: false,
  };
}

function isWithin(path: string, folder: string): boolean {
  return path.startsWith(`${folder}/`);
}

/** Orders folders before their contents and siblings the way the tree does. */
function compareIgnoredPaths(left: ChangesIgnoredItem, right: ChangesIgnoredItem): number {
  const a = left.path.split("/");
  const b = right.path.split("/");
  for (let index = 0; index < Math.min(a.length, b.length); index++) {
    const order = a[index].localeCompare(b[index]);
    if (order !== 0) return order;
  }
  return a.length - b.length;
}

/** Flat-layout order, with each item's depth below the ignored folders above it. */
export function orderFlatIgnored(items: ChangesIgnoredItem[]) {
  const ancestors: string[] = [];
  return [...items].sort(compareIgnoredPaths).map((item) => {
    while (ancestors.length && !isWithin(item.path, ancestors[ancestors.length - 1]))
      ancestors.pop();
    const depth = ancestors.length;
    if (item.isDir) ancestors.push(item.path);
    return { item, depth };
  });
}

/** Keeps matching entries and the loaded ignored folders that contain them. */
export function filterIgnoredItems(
  items: ChangesIgnoredItem[],
  query: string,
): ChangesIgnoredItem[] {
  if (!query.trim()) return items;
  const matches = items.filter((item) => matchesChangesFileQuery(item, query));
  return items.filter((item) =>
    matches.some(
      (match) =>
        match.repositoryName === item.repositoryName &&
        (match.path === item.path || (item.isDir && isWithin(match.path, item.path))),
    ),
  );
}

type Node = ChangesTreeNode<ChangedFile>;

function ensureFolder(siblings: Node[], name: string, path: string): Node {
  let folder = siblings.find((node) => node.isDir && node.name === name);
  if (!folder) {
    folder = { name, path, isDir: true, children: [] };
    siblings.push(folder);
  }
  return folder;
}

function sortSiblings(siblings: Node[]) {
  siblings.sort((left, right) => {
    if (left.isDir !== right.isDir) return left.isDir ? -1 : 1;
    return left.name.localeCompare(right.name);
  });
}

/** Merge ignored entries into a built Changes tree, keeping the existing sort. */
export function insertIgnoredNodes(roots: Node[], items: ChangesIgnoredItem[]): Node[] {
  const touched = new Set<Node[]>();
  for (const item of [...items].sort(compareIgnoredPaths)) {
    const { folder, name } = splitChangesFilePath(item.path);
    let siblings = roots;
    let currentPath = "";
    for (const part of folder ? folder.split("/") : []) {
      currentPath = currentPath ? `${currentPath}/${part}` : part;
      const parent = ensureFolder(siblings, part, currentPath);
      parent.children ??= [];
      touched.add(siblings);
      siblings = parent.children;
    }
    // A folder that already holds a listed change stays an ordinary folder.
    if (siblings.some((node) => node.name === name && node.isDir === item.isDir)) continue;
    siblings.push({
      name,
      path: item.path,
      isDir: item.isDir,
      ignored: item,
      ...(item.isDir ? { children: [] } : {}),
    });
    touched.add(siblings);
  }
  for (const siblings of touched) sortSiblings(siblings);
  return roots;
}
