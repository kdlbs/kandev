"use client";

import React from "react";
import { useVirtualizer } from "@tanstack/react-virtual";
import {
  IconChevronRight,
  IconChevronDown,
  IconFolder,
  IconFolderOpen,
  IconRefresh,
} from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import { cn } from "@/lib/utils";
import { FileIcon } from "@/components/ui/file-icon";
import { SymlinkIndicator } from "@/components/shared/symlink-indicator";
import type { FileTreeNode } from "@/lib/types/backend";
import type { FileInfo } from "@/lib/state/store";
import type { WorkspaceRestorationAttempt } from "@/lib/state/slices/session-runtime/workspace-restoration";
import type { FileBrowserRow } from "./file-browser-hooks";
import { labelFileBrowserPath } from "./file-browser-repository-labels";
import { areTreeNodeRowPropsEqual, type TreeNodeRowProps } from "./file-tree-row-props";
import type { TaskRepositoryRoot } from "@/hooks/domains/session/use-task-repository-roots";
import { measureFileTreeElement, observeFileTreeRect } from "./file-tree-measurement";
import { InlineFileInput } from "./inline-file-input";
import {
  FileContextMenu,
  useFileRename,
  TreeNodeName,
  getGitStatusTextClass,
} from "./file-context-menu";
import { FileTreeNodeTouchActions } from "./file-tree-touch-actions";
import { FileTreeRootBadge } from "./file-tree-root-badge";
import { RootContextMenu } from "./root-context-menu";
export { FileTreeNodeTouchActions };

export {
  compareTreeNodes,
  mergeTreeNodes,
  insertNodeInTree,
  removeNodeFromTree,
  renameNodeInTree,
} from "./file-tree-utils";

type GitFileStatus = FileInfo["status"] | undefined;

export function shouldShowFileTreeTouchActions(isMobile: boolean, isFinePointer: boolean) {
  return isMobile || !isFinePointer;
}

function treeNodePaddingLeft(depth: number, isDir: boolean, touchMode: boolean): string {
  if (touchMode) {
    const baseIndent = isDir ? 8 : 24;
    const maxIndent = isDir ? 24 : 40;
    return `${Math.min(depth * 8 + baseIndent, maxIndent)}px`;
  }
  return `${depth * 12 + 8 + (isDir ? 0 : 20)}px`;
}

function handleTreeNodeClick(
  node: FileTreeNode,
  onToggleExpand: (node: FileTreeNode) => void,
  onOpenFile: (path: string) => void,
) {
  if (node.is_dir) {
    onToggleExpand(node);
    return;
  }
  onOpenFile(node.path);
}

function handleFileTreeRowClick(
  event: React.MouseEvent,
  node: FileTreeNode,
  handlers: Pick<TreeNodeRowProps, "onSelect" | "onToggleExpand" | "onOpenFile">,
) {
  if (event.button === 2) return;
  const consumed = handlers.onSelect?.(node.path, event);
  if (!consumed) handleTreeNodeClick(node, handlers.onToggleExpand, handlers.onOpenFile);
}

/** Expand/collapse chevron for directory nodes. */
function TreeNodeExpandChevron({
  isLoading,
  isExpanded,
}: {
  isLoading: boolean;
  isExpanded: boolean;
}) {
  if (isLoading)
    return <IconRefresh className="h-4 w-4 animate-spin text-muted-foreground shrink-0" />;
  if (isExpanded) return <IconChevronDown className="h-3 w-3 text-muted-foreground/60" />;
  return <IconChevronRight className="h-3 w-3 text-muted-foreground/60" />;
}

/** Directory or file icon for a tree node, muted when Git ignores it. */
function TreeNodeIcon(props: { node: FileTreeNode; isExpanded: boolean; isActive: boolean }) {
  return (
    <span className={cn("flex flex-shrink-0", props.node.is_ignored && "opacity-60")}>
      <TreeNodeFileIcon {...props} />
    </span>
  );
}

function TreeNodeFileIcon({
  node,
  isExpanded,
  isActive,
}: {
  node: FileTreeNode;
  isExpanded: boolean;
  isActive: boolean;
}) {
  if (node.is_symlink) return <SymlinkIndicator isSymlink />;
  if (node.is_dir) {
    return isExpanded ? (
      <IconFolderOpen className="h-3.5 w-3.5 flex-shrink-0 text-muted-foreground" />
    ) : (
      <IconFolder className="h-3.5 w-3.5 flex-shrink-0 text-muted-foreground" />
    );
  }
  return (
    <FileIcon
      fileName={node.name}
      filePath={node.path}
      className="flex-shrink-0"
      style={{ width: "14px", height: "14px", opacity: isActive ? 1 : 0.7 }}
    />
  );
}

function getTreeNodeRowClass(
  isActive: boolean,
  isActiveFolder: boolean,
  isSelected: boolean,
  isDragging: boolean | undefined,
  isDropTarget: boolean,
) {
  return cn(
    "group flex w-full items-center gap-1 border border-transparent px-2 py-0.5 text-left text-sm cursor-pointer focus-visible:outline focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-primary",
    isSelected ? "border-primary/50 bg-card text-foreground hover:bg-muted/70" : "hover:bg-muted",
    isActive && !isSelected && "bg-muted",
    isActiveFolder && !isSelected && "bg-muted/50",
    isDragging && isSelected && "opacity-50",
    isDropTarget && "bg-accent/40 ring-1 ring-accent",
  );
}

type TreeNodeMenuProps = {
  children: React.ReactNode;
  node: FileTreeNode;
  tree: FileTreeNode | null;
  treeRef?: React.RefObject<FileTreeNode | null>;
  setTree: React.Dispatch<React.SetStateAction<FileTreeNode | null>>;
  onDeleteFile?: (path: string) => Promise<boolean>;
  onRenameFile?: (oldPath: string, newPath: string) => Promise<boolean>;
  onDownloadFile?: (path: string) => Promise<boolean>;
  onUploadFilesHere?: (path: string) => void;
  onStartRename: () => void;
  onAddToChatContext?: (node: FileTreeNode) => void;
  selectedCount?: number;
  selectedPaths?: Set<string>;
  anchorRef: React.RefObject<HTMLElement | null>;
  repositoryRoot?: TaskRepositoryRoot;
};

function TreeNodeMenu({
  children,
  node,
  tree,
  treeRef,
  setTree,
  onDeleteFile,
  onRenameFile,
  onDownloadFile,
  onUploadFilesHere,
  onStartRename,
  onAddToChatContext,
  selectedCount,
  selectedPaths,
  anchorRef,
  repositoryRoot,
}: TreeNodeMenuProps) {
  if (repositoryRoot) {
    return (
      <RootContextMenu root={repositoryRoot} surface="files">
        {children}
      </RootContextMenu>
    );
  }
  return (
    <FileContextMenu
      node={node}
      tree={tree}
      treeRef={treeRef}
      setTree={setTree}
      onDeleteFile={onDeleteFile}
      onRenameFile={onRenameFile}
      onDownloadFile={onDownloadFile}
      onUploadFilesHere={onUploadFilesHere}
      onStartRename={onStartRename}
      onAddToChatContext={onAddToChatContext}
      selectedCount={selectedCount}
      selectedPaths={selectedPaths}
      anchorRef={anchorRef}
    >
      {children}
    </FileContextMenu>
  );
}

export const TreeNodeItem = React.memo(function TreeNodeItem(props: TreeNodeRowProps) {
  const { row, activeFolderPath, activeFilePath, visibleLoadingPaths } = props;
  const {
    fileStatuses,
    tree,
    onDeleteFile,
    onRenameFile,
    onDownloadFile,
    onUploadFilesHere,
    setTree,
    showTouchActions,
    onAddToChatContext,
  } = props;
  const node = row.node;

  const isExpanded = row.isExpanded;
  const isActive = !node.is_dir && activeFilePath === node.path;
  const isActiveFolder = node.is_dir && activeFolderPath === node.path;
  const gitStatus = node.is_dir ? undefined : fileStatuses.get(node.path);
  const rename = useFileRename(node, tree, setTree, onRenameFile, props.treeRef);
  const isSelected = props.isSelectedFn?.(node.path) ?? false;
  const isDropTarget = node.is_dir && props.dragOverPath === node.path;
  const rowAnchorRef = React.useRef<HTMLDivElement>(null);

  const handleClick = (event: React.MouseEvent) => handleFileTreeRowClick(event, node, props);

  // Inline the row JSX so ContextMenuTrigger asChild can attach directly to the DOM div
  const rowContent = (
    <div
      ref={rowAnchorRef}
      data-testid="file-tree-node"
      data-path={node.path}
      data-is-dir={node.is_dir ? "true" : "false"}
      data-active={isActive ? "true" : "false"}
      data-selected={isSelected ? "true" : "false"}
      aria-selected={isSelected}
      role="treeitem"
      tabIndex={0}
      className={cn(
        getTreeNodeRowClass(isActive, isActiveFolder, isSelected, props.isDragging, isDropTarget),
        showTouchActions &&
          "relative min-h-11 py-0 pr-[3.25rem] has-[[data-testid=file-delete-inline-confirmation]]:flex-wrap has-[[data-testid=file-delete-inline-confirmation]]:pr-2",
      )}
      style={{ paddingLeft: treeNodePaddingLeft(row.depth, node.is_dir, !!showTouchActions) }}
      onClick={handleClick}
      draggable={!!props.onDragStart}
      onDragStart={(e) => props.onDragStart?.(node.path, e)}
      onDragEnd={() => props.onDragEnd?.()}
      onDragOver={(e) => {
        if (node.is_dir) props.onDragOver?.(node.path, e);
      }}
      onDragLeave={(e) => props.onDragLeave?.(e)}
      onDrop={(e) => {
        if (node.is_dir) props.onDrop?.(node.path, e);
      }}
    >
      {node.is_dir && (
        <span className="flex-shrink-0">
          <TreeNodeExpandChevron
            isLoading={visibleLoadingPaths.has(node.path)}
            isExpanded={isExpanded}
          />
        </span>
      )}
      <TreeNodeIcon node={node} isExpanded={isExpanded} isActive={isActive} />
      <TreeNodeName
        node={node}
        displayName={row.displayName}
        isActive={isActive}
        gitStatus={gitStatus}
        rename={rename}
      />
      {props.repositoryRoot && <FileTreeRootBadge root={props.repositoryRoot} />}
      <FileTreeNodeTouchActions
        node={node}
        showTouchActions={showTouchActions}
        onAddToChatContext={onAddToChatContext}
        selectedCount={props.selectedCount}
        isRepositoryRoot={Boolean(props.repositoryRoot)}
      />
    </div>
  );

  return (
    <TreeNodeMenu
      node={node}
      tree={tree}
      treeRef={props.treeRef}
      setTree={setTree}
      onDeleteFile={onDeleteFile}
      onRenameFile={onRenameFile}
      onDownloadFile={onDownloadFile}
      onUploadFilesHere={onUploadFilesHere}
      onStartRename={rename.handleStartRename}
      onAddToChatContext={onAddToChatContext}
      selectedCount={props.selectedCount}
      selectedPaths={props.selectedPaths}
      anchorRef={rowAnchorRef}
      repositoryRoot={props.repositoryRoot}
    >
      {rowContent}
    </TreeNodeMenu>
  );
}, areTreeNodeRowPropsEqual);

type SearchResultsListProps = {
  searchResults: string[] | null;
  repositoryDisplayLabels?: Record<string, string>;
  fileStatuses: Map<string, GitFileStatus>;
  onOpenFile: (path: string) => void;
  showTouchActions?: boolean;
  onAddToChatContext?: (node: FileTreeNode) => void;
};

function searchResultNode(path: string): FileTreeNode {
  return {
    name: path.split("/").pop() || path,
    path,
    is_dir: false,
    size: 0,
  };
}

export function SearchResultsList({
  searchResults,
  repositoryDisplayLabels = {},
  fileStatuses,
  onOpenFile,
  showTouchActions,
  onAddToChatContext,
}: SearchResultsListProps) {
  const { t } = useTranslation();
  if (!searchResults) return null;

  if (searchResults.length === 0) {
    return (
      <div className="p-4 text-sm text-muted-foreground text-center">{t("task:noFilesFound")}</div>
    );
  }

  return (
    <div className="pb-2">
      {searchResults.map((path) => {
        const node = searchResultNode(path);
        const name = node.name;
        const folder = path.includes("/") ? path.substring(0, path.lastIndexOf("/")) : "";
        const displayFolder = labelFileBrowserPath(folder, repositoryDisplayLabels);
        const gitStatus = fileStatuses.get(path);
        const row = (
          <div
            data-testid="file-search-result"
            data-path={path}
            tabIndex={0}
            className={cn(
              "group flex w-full items-center gap-1 px-2 py-0.5 text-left text-sm cursor-pointer focus-visible:outline focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-primary",
              "hover:bg-muted",
              showTouchActions && "relative min-h-11 py-0 pr-[3.25rem]",
            )}
            onClick={() => onOpenFile(path)}
          >
            <FileIcon
              fileName={name}
              filePath={path}
              className="flex-shrink-0"
              style={{ width: "14px", height: "14px" }}
            />
            <span
              className={cn(
                "min-w-0 flex-1 truncate group-hover:text-foreground",
                getGitStatusTextClass(gitStatus) || "text-muted-foreground",
              )}
            >
              {displayFolder && <span>{displayFolder}/</span>}
              <span>{name}</span>
            </span>
            <FileTreeNodeTouchActions
              node={node}
              showTouchActions={showTouchActions}
              onAddToChatContext={onAddToChatContext}
            />
          </div>
        );

        return (
          <FileContextMenu
            key={path}
            node={node}
            tree={null}
            setTree={() => {}}
            onStartRename={() => {}}
            onAddToChatContext={onAddToChatContext}
          >
            {row}
          </FileContextMenu>
        );
      })}
    </div>
  );
}

export { FileBrowserToolbar } from "./file-browser-toolbar";

export type FileBrowserContentAreaProps = {
  sessionId?: string;
  isSearchActive: boolean;
  searchResults: string[] | null;
  ignoredSearchTruncated?: boolean;
  repositoryDisplayLabels?: Record<string, string>;
  isSessionFailed: boolean;
  sharedAgentctlReady?: boolean;
  sessionError?: string | null;
  loadState: string;
  isLoadingTree: boolean;
  tree: FileTreeNode | null;
  loadError: string | null;
  environmentEnded?: boolean;
  creatingInPath: string | null;
  fileStatuses: Map<string, GitFileStatus>;
  visibleRows: FileBrowserRow[];
  scrollViewportRef?: React.RefObject<HTMLDivElement | null>;
  treeRef?: React.RefObject<FileTreeNode | null>;
  activeFolderPath: string;
  activeFilePath?: string | null;
  visibleLoadingPaths: Set<string>;
  onOpenFile: (path: string) => void;
  onToggleExpand: (node: FileTreeNode) => void;
  onDeleteFile?: (path: string) => Promise<boolean>;
  onRenameFile?: (oldPath: string, newPath: string) => Promise<boolean>;
  onDownloadFile?: (path: string) => Promise<boolean>;
  onUploadFilesHere?: (path: string) => void;
  onCreateFileSubmit: (parentPath: string, name: string) => void;
  onCancelCreate: () => void;
  onRetry: () => void;
  workspaceRestoration?: WorkspaceRestorationAttempt | null;
  onRestoreWorkspace?: () => void;
  restoreWorkspaceDisabled?: boolean;
  setTree: React.Dispatch<React.SetStateAction<FileTreeNode | null>>;
  isSelectedFn?: (path: string) => boolean;
  onSelect?: (path: string, e: React.MouseEvent) => boolean;
  isDragging?: boolean;
  dragOverPath?: string | null;
  onDragStart?: (path: string, e: React.DragEvent) => void;
  onDragEnd?: () => void;
  onDragOver?: (path: string, e: React.DragEvent) => void;
  onDragLeave?: (e: React.DragEvent) => void;
  onDrop?: (targetPath: string, e: React.DragEvent) => void;
  selectedCount?: number;
  selectedPaths?: Set<string>;
  showTouchActions?: boolean;
  onAddToChatContext?: (node: FileTreeNode) => void;
  rootsByPath?: Map<string, TaskRepositoryRoot>;
};

function rowToItemProps(
  props: FileBrowserContentAreaProps,
  row: FileBrowserRow,
  treeRef: React.RefObject<FileTreeNode | null> | undefined = props.treeRef,
): TreeNodeRowProps {
  const repositoryLabel = props.repositoryDisplayLabels?.[row.path];
  return {
    row: repositoryLabel ? { ...row, displayName: repositoryLabel } : row,
    activeFolderPath: props.activeFolderPath,
    activeFilePath: props.activeFilePath,
    visibleLoadingPaths: props.visibleLoadingPaths,
    fileStatuses: props.fileStatuses,
    tree: props.tree,
    treeRef,
    onToggleExpand: props.onToggleExpand,
    onOpenFile: props.onOpenFile,
    onDeleteFile: props.onDeleteFile,
    onRenameFile: props.onRenameFile,
    onDownloadFile: props.onDownloadFile,
    onUploadFilesHere: props.onUploadFilesHere,
    setTree: props.setTree,
    isSelectedFn: props.isSelectedFn,
    onSelect: props.onSelect,
    isDragging: props.isDragging,
    dragOverPath: props.dragOverPath,
    onDragStart: props.onDragStart,
    onDragEnd: props.onDragEnd,
    onDragOver: props.onDragOver,
    onDragLeave: props.onDragLeave,
    onDrop: props.onDrop,
    selectedCount: props.selectedCount,
    selectedPaths: props.selectedPaths,
    showTouchActions: props.showTouchActions,
    onAddToChatContext: props.onAddToChatContext,
    repositoryRoot: props.rootsByPath?.get(row.path),
  };
}

type FileTreeVirtualRow =
  | { type: "node"; row: FileBrowserRow }
  | { type: "create"; parentPath: string; depth: number };

function scheduleVirtualRowReveal(reveal: () => void): () => void {
  let settleFrame: number | null = null;
  const frame = requestAnimationFrame(() => {
    reveal();
    settleFrame = requestAnimationFrame(reveal);
  });
  return () => {
    cancelAnimationFrame(frame);
    if (settleFrame !== null) cancelAnimationFrame(settleFrame);
  };
}

export function FileTreeView(props: FileBrowserContentAreaProps) {
  if (!props.tree) return null;
  return <VirtualizedFileTreeView {...props} />;
}

function VirtualizedFileTreeView(props: FileBrowserContentAreaProps) {
  const { tree, visibleRows, creatingInPath, onCreateFileSubmit, onCancelCreate } = props;
  const internalScrollViewportRef = React.useRef<HTMLDivElement>(null);
  const scrollViewportRef = props.scrollViewportRef ?? internalScrollViewportRef;
  const treeRef = React.useRef(tree);
  treeRef.current = tree;
  const virtualRows = React.useMemo<FileTreeVirtualRow[]>(() => {
    const rows: FileTreeVirtualRow[] = [];
    if (creatingInPath === "") rows.push({ type: "create", parentPath: "", depth: 0 });
    for (const row of visibleRows) {
      rows.push({ type: "node", row });
      if (creatingInPath === row.path && row.isDir && row.isExpanded) {
        rows.push({ type: "create", parentPath: row.path, depth: row.depth + 1 });
      }
    }
    return rows;
  }, [creatingInPath, visibleRows]);
  const virtualizer = useVirtualizer<HTMLDivElement, HTMLDivElement>({
    count: virtualRows.length,
    getScrollElement: () => scrollViewportRef.current,
    estimateSize: (index) => {
      const row = virtualRows[index];
      if (row?.type === "create") return 44;
      return props.showTouchActions ? 44 : 28;
    },
    getItemKey: (index) => {
      const row = virtualRows[index];
      return row?.type === "create" ? `create:${row.parentPath}` : (row?.row.path ?? index);
    },
    measureElement: measureFileTreeElement,
    observeElementRect: observeFileTreeRect,
    overscan: 5,
  });

  const revealedActiveFileRef = React.useRef<string | null>(null);
  React.useEffect(() => {
    if (revealedActiveFileRef.current !== props.activeFilePath) {
      revealedActiveFileRef.current = null;
    }
    if (!props.activeFilePath || revealedActiveFileRef.current === props.activeFilePath) return;
    const index = virtualRows.findIndex(
      (row) => row.type === "node" && row.row.path === props.activeFilePath,
    );
    if (index < 0) return;
    revealedActiveFileRef.current = props.activeFilePath;
    return scheduleVirtualRowReveal(() => virtualizer.scrollToIndex(index, { align: "auto" }));
  }, [props.activeFilePath, virtualRows, virtualizer]);

  const revealedCreatePathRef = React.useRef<string | null>(null);
  React.useEffect(() => {
    if (revealedCreatePathRef.current !== creatingInPath) {
      revealedCreatePathRef.current = null;
    }
    if (creatingInPath === null || revealedCreatePathRef.current === creatingInPath) return;
    const index = virtualRows.findIndex(
      (row) => row.type === "create" && row.parentPath === creatingInPath,
    );
    if (index < 0) return;
    revealedCreatePathRef.current = creatingInPath;
    return scheduleVirtualRowReveal(() => virtualizer.scrollToIndex(index, { align: "auto" }));
  }, [creatingInPath, virtualRows, virtualizer]);

  return (
    <div
      className="relative w-full min-w-0 max-w-full pb-2"
      style={{ height: `${virtualizer.getTotalSize()}px` }}
    >
      {virtualizer.getVirtualItems().map((virtualItem) => {
        const row = virtualRows[virtualItem.index];
        if (!row) return null;
        return (
          <div
            key={virtualItem.key}
            ref={virtualizer.measureElement}
            data-index={virtualItem.index}
            className="absolute left-0 top-0 w-full"
            style={{ transform: `translateY(${virtualItem.start}px)` }}
          >
            {row.type === "node" ? (
              <TreeNodeItem {...rowToItemProps(props, row.row, treeRef)} />
            ) : (
              <InlineFileInput
                depth={row.depth}
                onSubmit={(name) => onCreateFileSubmit(row.parentPath, name)}
                onCancel={onCancelCreate}
              />
            )}
          </div>
        );
      })}
    </div>
  );
}
