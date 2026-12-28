"use client";

import {
  shouldOpenFilePreview,
  previewFileState,
  fileStateAfterReadFailure,
} from "@/lib/plugins/file-viewer-selection";

import { useEffect, useRef } from "react";
import { getWebSocketClient } from "@/lib/ws/connection";
import { requestFileContent } from "@/lib/ws/workspace-files";
import { keepIgnoreFlag, requestFilesTree } from "./file-browser-ignored";
import type { FileTreeNode, FileContentResponse, OpenFileTab } from "@/lib/types/backend";
import { getFilesPanelScrollPosition, setFilesPanelScrollPosition } from "@/lib/local-storage";
import type { useToast } from "@/components/toast-provider";
import type { useFileBrowserTree } from "./file-browser-hooks";
import { t } from "@/lib/i18n";

export type FetchAndOpenFileOptions = {
  repo?: string;
  signal?: AbortSignal;
};

export type LoadNodeChildrenOptions = {
  force?: boolean;
  shouldApply?: () => boolean;
};

/** Hook for scroll position persistence in the file browser. */
export function useScrollPersistence(
  sessionId: string,
  isTreeLoaded: boolean,
  scrollAreaRef: React.RefObject<HTMLDivElement | null>,
  tree: FileTreeNode | null,
) {
  const scrollSaveTimeoutRef = useRef<NodeJS.Timeout | null>(null);
  const hasRestoredScrollRef = useRef<string | null>(null);

  // Restore scroll position after tree loads
  useEffect(() => {
    if (!isTreeLoaded || hasRestoredScrollRef.current === sessionId) return;
    const savedScroll = getFilesPanelScrollPosition(sessionId);
    if (savedScroll > 0 && scrollAreaRef.current) {
      const viewport = scrollAreaRef.current.querySelector("[data-radix-scroll-area-viewport]");
      if (viewport) {
        viewport.scrollTop = savedScroll;
        hasRestoredScrollRef.current = sessionId;
      }
    } else {
      hasRestoredScrollRef.current = sessionId;
    }
  }, [isTreeLoaded, sessionId, scrollAreaRef]);

  // Attach scroll listener to ScrollArea viewport
  useEffect(() => {
    const el = scrollAreaRef.current;
    if (!el) return;
    const viewport = el.querySelector("[data-radix-scroll-area-viewport]");
    if (!viewport) return;
    const onScroll = (event: Event) => {
      const target = event.target as HTMLElement;
      if (scrollSaveTimeoutRef.current) clearTimeout(scrollSaveTimeoutRef.current);
      scrollSaveTimeoutRef.current = setTimeout(() => {
        setFilesPanelScrollPosition(sessionId, target.scrollTop);
      }, 150);
    };
    viewport.addEventListener("scroll", onScroll);
    return () => {
      viewport.removeEventListener("scroll", onScroll);
      if (scrollSaveTimeoutRef.current) clearTimeout(scrollSaveTimeoutRef.current);
    };
  }, [sessionId, tree, scrollAreaRef]);
}

/** Fetch children for a folder node if not already loaded. */
export async function loadNodeChildren(
  node: FileTreeNode,
  sessionId: string,
  treeState: ReturnType<typeof useFileBrowserTree>,
  options: LoadNodeChildrenOptions = {},
): Promise<boolean> {
  if (!options.force && node.children && node.children.length > 0) return true;
  // Dedupe in-flight fetches so rapid double-clicks don't issue two WS round-trips.
  if (treeState.isLoading(node.path)) return false;
  const folderRead = treeState.beginFolderRead(node.path);
  treeState.showLoading(node.path);
  try {
    const client = getWebSocketClient();
    if (!client) {
      folderRead.fail();
      return false;
    }
    const response = await (treeState.readTree?.(node.path) ??
      requestFilesTree(client, sessionId, node.path));
    if (!response.root || !folderRead.isCurrent()) {
      folderRead.fail();
      return false;
    }
    const updateNode = (n: FileTreeNode): FileTreeNode => {
      if (n.path === node.path) {
        const previous = new Map(n.children?.map((child) => [child.path, child]));
        const children = response.root.children?.map((child) =>
          keepIgnoreFlag(previous.get(child.path), child),
        );
        return { ...n, children };
      }
      return n.children ? { ...n, children: n.children.map(updateNode) } : n;
    };
    treeState.setTree((currentTree) => {
      if (!folderRead.isCurrent() || (options.shouldApply && !options.shouldApply())) {
        folderRead.fail();
        return currentTree;
      }
      folderRead.applied();
      return currentTree ? updateNode(currentTree) : currentTree;
    });
    return true;
  } catch (error) {
    folderRead.fail();
    console.error("Failed to load children:", error);
    return false;
  } finally {
    treeState.hideLoading(node.path);
  }
}

export type ToggleFolderExpandDeps = {
  node: FileTreeNode;
  sessionId: string;
  treeState: ReturnType<typeof useFileBrowserTree>;
  setActiveFolderPath: (path: string) => void;
  loadChildren?: typeof loadNodeChildren;
};

// Flip expanded synchronously *then* fetch children so the chevron rotates on the first click.
export async function toggleFolderExpand({
  node,
  sessionId,
  treeState,
  setActiveFolderPath,
  loadChildren = loadNodeChildren,
}: ToggleFolderExpandDeps): Promise<void> {
  if (!node.is_dir) return;
  setActiveFolderPath(node.path);
  const wasExpanded = treeState.expandedPaths.has(node.path);
  treeState.setExpandedPaths((prev) => {
    const next = new Set(prev);
    if (next.has(node.path)) next.delete(node.path);
    else next.add(node.path);
    return next;
  });
  if (!wasExpanded) {
    await loadChildren(node, sessionId, treeState);
  }
}

/** Fetch and open a file by path. */
export async function fetchAndOpenFile(
  sessionId: string,
  path: string,
  onOpenFile: (file: OpenFileTab) => void,
  toast: ReturnType<typeof useToast>["toast"],
  options: FetchAndOpenFileOptions = {},
) {
  const { repo, signal } = options;
  const cancelled = () => signal?.aborted;
  try {
    if (cancelled()) return;
    const client = getWebSocketClient();
    if (!client) return;
    if (shouldOpenFilePreview(path)) {
      onOpenFile(previewFileState(path, repo));
      return;
    }
    const response: FileContentResponse = await requestFileContent(client, sessionId, path, repo);
    if (cancelled()) return;
    const { calculateHash } = await import("@/lib/utils/file-diff");
    const hash = await calculateHash(response.content);
    if (cancelled()) return;
    const name = path.split("/").pop() || path;
    onOpenFile({
      path,
      name,
      repo,
      content: response.content,
      originalContent: response.content,
      originalHash: hash,
      isDirty: false,
      isBinary: response.is_binary,
      resolvedPath: response.resolved_path,
    });
  } catch (error) {
    if (cancelled()) return;
    const fallback = fileStateAfterReadFailure(error, path, repo);
    if (fallback) {
      onOpenFile(fallback);
      return;
    }
    const reason = error instanceof Error ? error.message : t("common:unknownError");
    toast({ title: t("task:failedToOpenFile"), description: reason, variant: "error" });
  }
}
