"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { getWebSocketClient } from "@/lib/ws/connection";
import type { FileTreeNode } from "@/lib/types/backend";
import type { WorkspaceIgnoredListing } from "@/lib/types/workspace-files";
import { requestFilesTree } from "./file-browser-ignored";
import { toIgnoredItem, type ChangesIgnoredItem } from "./changes-ignored-model";

export type ChangesIgnoredSource = {
  sessionId: string;
  listing: WorkspaceIgnoredListing | undefined;
};

type FolderContents = { status?: "loading" | "error"; children?: FileTreeNode[] };

function flattenItems(
  items: ChangesIgnoredItem[],
  expanded: ReadonlySet<string>,
  contents: ReadonlyMap<string, FolderContents>,
): ChangesIgnoredItem[] {
  const result: ChangesIgnoredItem[] = [];
  for (const item of items) {
    const open = item.isDir && expanded.has(item.treePath);
    const read = item.isDir ? contents.get(item.treePath) : undefined;
    const folder = open ? read : undefined;
    // A failed first read leaves the folder closed and still reports the failure.
    const status = open || read?.status === "error" ? read?.status : undefined;
    result.push({ ...item, expanded: open, status });
    if (!folder?.children) continue;
    const children = folder.children.map((child) => ({
      repositoryName: item.repositoryName,
      path: `${item.path}${child.path.slice(item.treePath.length)}`,
      treePath: child.path,
      isDir: child.is_dir,
      expanded: false,
    }));
    for (const nested of flattenItems(children, expanded, contents)) result.push(nested);
  }
  return result;
}

/** Drop expansion for subfolders that a fresh read of their parent no longer contains. */
function withoutRemoved(expanded: Set<string>, folder: string, children: FileTreeNode[]) {
  const folders = children.filter((child) => child.is_dir).map((child) => child.path);
  const removed = [...expanded].filter(
    (path) =>
      path.startsWith(`${folder}/`) &&
      !folders.some((child) => path === child || path.startsWith(`${child}/`)),
  );
  if (!removed.length) return expanded;
  return new Set([...expanded].filter((path) => !removed.includes(path)));
}

/** Lazily loaded, initially closed ignored folders on top of the ignored listing. */
export function useIgnoredFolders(source: ChangesIgnoredSource | undefined) {
  const [expanded, setExpanded] = useState<Set<string>>(() => new Set());
  const [contents, setContents] = useState<Map<string, FolderContents>>(() => new Map());
  const tickets = useRef(new Map<string, number>());
  const loaded = useRef(new Set<string>());
  const sessionId = source?.sessionId;
  const listing = source?.listing;

  const load = useCallback(
    (folder: string) => {
      const client = getWebSocketClient();
      if (!client || !sessionId) return;
      const ticket = (tickets.current.get(folder) ?? 0) + 1;
      tickets.current.set(folder, ticket);
      const publish = (next: (previous: FolderContents | undefined) => FolderContents) => {
        if (tickets.current.get(folder) !== ticket) return;
        setContents((current) => new Map(current).set(folder, next(current.get(folder))));
      };
      publish((previous) => ({ children: previous?.children, status: "loading" }));
      requestFilesTree(client, sessionId, folder).then(
        (response) => {
          const children = response.root?.children ?? [];
          if (tickets.current.get(folder) !== ticket) return;
          loaded.current.add(folder);
          publish(() => ({ children }));
          setExpanded((current) => withoutRemoved(current, folder, children));
        },
        () => {
          publish((previous) => ({ children: previous?.children, status: "error" }));
          if (tickets.current.get(folder) !== ticket || loaded.current.has(folder)) return;
          setExpanded((current) => new Set([...current].filter((path) => path !== folder)));
        },
      );
    },
    [sessionId],
  );

  const toggle = useCallback(
    (item: ChangesIgnoredItem) => {
      const folder = item.treePath;
      const close = expanded.has(folder);
      setExpanded((current) => {
        const next = new Set(current);
        if (close) next.delete(folder);
        else next.add(folder);
        return next;
      });
      if (!close) load(folder);
    },
    [expanded, load],
  );

  const version = listing?.version;
  const reloadedVersion = useRef(version);
  useEffect(() => {
    if (reloadedVersion.current === version) return;
    reloadedVersion.current = version;
    if (!listing) return;
    const roots = listing.entries.map((entry) => entry.tree_path);
    const present = [...expanded].filter((path) =>
      roots.some((root) => path === root || path.startsWith(`${root}/`)),
    );
    if (present.length !== expanded.size) setExpanded(new Set(present));
    present.forEach(load);
  }, [version, listing, expanded, load]);

  const items = useMemo(
    () => flattenItems((listing?.entries ?? []).map(toIgnoredItem), expanded, contents),
    [listing, expanded, contents],
  );

  return { items, toggle };
}
