import type { WebSocketClient } from "@/lib/ws/client";
import { requestFileTree } from "@/lib/ws/workspace-files";
import type { FileTreeNode, FileTreeResponse } from "@/lib/types/backend";

function isInRepository(path: string, repository: string): boolean {
  return !repository || path === repository || path.startsWith(`${repository}/`);
}

/** Read one Files folder with ignore flags, marking entries Git could not classify. */
export async function requestFilesTree(
  client: WebSocketClient,
  sessionId: string,
  path: string,
): Promise<FileTreeResponse> {
  const response = await requestFileTree(client, sessionId, path, 1, true);
  const failed = response.ignore_status_failed;
  if (!failed?.length || !response.root?.children) return response;
  const children = response.root.children.map((child) =>
    failed.some((repository) => isInRepository(child.path, repository))
      ? { ...child, ignore_unknown: true }
      : child,
  );
  return { ...response, root: { ...response.root, children } };
}

/** An entry that could not be classified keeps the flag it had before. */
export function keepIgnoreFlag(
  previous: FileTreeNode | undefined,
  next: FileTreeNode,
): FileTreeNode {
  return next.ignore_unknown && previous?.is_ignored ? { ...next, is_ignored: true } : next;
}

export function isShownNode(node: FileTreeNode, showIgnored: boolean): boolean {
  return showIgnored || !node.is_ignored;
}

export function hasUnclassifiedNodes(tree: FileTreeNode | null): boolean {
  if (!tree) return false;
  return Boolean(tree.ignore_unknown) || (tree.children ?? []).some(hasUnclassifiedNodes);
}

/** Paths of every loaded ignored entry and everything below it. */
export function ignoredPaths(tree: FileTreeNode | null): Set<string> {
  const paths = new Set<string>();
  const walk = (node: FileTreeNode, inherited: boolean) => {
    const ignored = inherited || Boolean(node.is_ignored);
    if (ignored) paths.add(node.path);
    for (const child of node.children ?? []) walk(child, ignored);
  };
  if (tree) walk(tree, false);
  return paths;
}
