import type { VisibleRow } from "@/hooks/use-tree";
import type { ChangesIgnoredItem } from "./changes-ignored-model";
import type { ChangedFile } from "./changes-panel-helpers";

export type ChangesTreeFile = { path: string };

export type ChangesTreeNode<TFile extends ChangesTreeFile = ChangedFile> = {
  name: string;
  path: string;
  isDir: boolean;
  children?: ChangesTreeNode<TFile>[];
  file?: TFile;
  /** Set on entries Git ignores. */
  ignored?: ChangesIgnoredItem;
};

/**
 * Splits a Changes path for display while keeping a terminal slash on a leaf,
 * as Git reports an embedded checkout such as `tools/nested/`.
 */
export function splitChangesFilePath(path: string): { folder: string; name: string } {
  if (!path) return { folder: "", name: "" };
  const separatorSearchEnd = path.endsWith("/") ? path.length - 2 : path.length - 1;
  const lastSlash = path.lastIndexOf("/", separatorSearchEnd);
  if (lastSlash === -1) return { folder: "", name: path };
  return {
    folder: path.slice(0, lastSlash),
    name: path.slice(lastSlash + 1),
  };
}

/** Build a sorted directory tree without repeatedly scanning sibling rows. */
export function buildChangesTree<TFile extends ChangesTreeFile>(
  files: TFile[],
): ChangesTreeNode<TFile>[] {
  const root: ChangesTreeNode<TFile> = { name: "", path: "", isDir: true, children: [] };
  const directoryChildren = new WeakMap<
    ChangesTreeNode<TFile>,
    Map<string, ChangesTreeNode<TFile>>
  >();

  for (const file of files) {
    if (!file.path) continue;
    const { folder, name } = splitChangesFilePath(file.path);
    if (!name) continue;
    const parts = folder ? folder.split("/") : [];
    let current = root;
    let currentPath = "";

    for (let index = 0; index < parts.length; index++) {
      const part = parts[index];
      currentPath = currentPath ? `${currentPath}/${part}` : part;

      let childMap = directoryChildren.get(current);
      if (!childMap) {
        childMap = new Map();
        directoryChildren.set(current, childMap);
      }
      let child = childMap.get(part);
      if (!child) {
        child = { name: part, path: currentPath, isDir: true, children: [] };
        childMap.set(part, child);
        current.children!.push(child);
      }
      current = child;
    }

    current.children!.push({ name, path: file.path, isDir: false, file });
  }

  return sortChangesTreeNodes(root.children ?? []);
}

function sortChangesTreeNodes<TFile extends ChangesTreeFile>(
  nodes: ChangesTreeNode<TFile>[],
): ChangesTreeNode<TFile>[] {
  const stack = [nodes];
  while (stack.length > 0) {
    const siblings = stack.pop()!;
    siblings.sort((left, right) => {
      if (left.isDir !== right.isDir) return left.isDir ? -1 : 1;
      return left.name.localeCompare(right.name);
    });
    for (const child of siblings) {
      if (child.isDir && child.children) stack.push(child.children);
    }
  }
  return nodes;
}

/** Flatten only expanded directory children in the order shown by the tree. */
export function flattenChangesTree<TFile extends ChangesTreeFile>(
  nodes: ChangesTreeNode<TFile>[],
  isCollapsed: (path: string) => boolean,
  baseDepth = 0,
): VisibleRow<ChangesTreeNode<TFile>>[] {
  const rows: VisibleRow<ChangesTreeNode<TFile>>[] = [];
  const stack: Array<{ node: ChangesTreeNode<TFile>; depth: number }> = [];
  for (let index = nodes.length - 1; index >= 0; index--) {
    stack.push({ node: nodes[index], depth: baseDepth });
  }

  while (stack.length > 0) {
    const { node: chainRoot, depth } = stack.pop()!;
    let effective = chainRoot;
    let displayName = chainRoot.name;

    while (
      effective.isDir &&
      !isCollapsed(effective.path) &&
      !effective.ignored &&
      effective.children?.length === 1 &&
      effective.children[0].isDir &&
      !effective.children[0].ignored
    ) {
      effective = effective.children[0];
      displayName = `${displayName}/${effective.name}`;
    }

    const isExpanded = effective.isDir && !isCollapsed(effective.path);
    rows.push({
      node: effective,
      chainRoot,
      displayName,
      path: effective.path,
      depth,
      isExpanded,
      isDir: effective.isDir,
    });

    if (!isExpanded || !effective.children) continue;
    for (let index = effective.children.length - 1; index >= 0; index--) {
      stack.push({ node: effective.children[index], depth: depth + 1 });
    }
  }

  return rows;
}
