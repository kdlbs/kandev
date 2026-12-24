"use client";

import { TaskFolderPicker } from "./task-folder-picker";

import React, { useEffect, useMemo, useCallback, useRef, useState, type Ref } from "react";
import { ScrollArea } from "@kandev/ui/scroll-area";
import type { FileTreeNode, OpenFileTab } from "@/lib/types/backend";
import { useToast } from "@/components/toast-provider";
import { useTranslation } from "react-i18next";
import { useMultiSelect } from "@/hooks/use-multi-select";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { isEditableKeydownTarget } from "@/lib/keyboard/utils";
import { useContextFilesStore } from "@/lib/state/context-files-store";
import { FileBrowserHeader } from "./file-browser-header";
import { useFileBrowserOpen } from "./use-file-browser-open";
import {
  insertNodeInTree,
  removeNodeFromTree,
  shouldShowFileTreeTouchActions,
} from "./file-browser-parts";
import { FileBrowserContentArea } from "./file-browser-content-area";
import { FileTreeRefreshStatus } from "./file-browser-load-state";
import {
  useFileBrowserTree,
  useScrollPersistence,
  loadNodeChildren,
  toggleFolderExpand,
} from "./file-browser-hooks";
import { useFileBrowserData } from "./file-browser-data";
import { labelFileBrowserPath } from "./file-browser-repository-labels";
import { useFileUploadEntryPoints } from "./use-file-upload-entry-points";
import { FileUploadStatusList } from "./file-upload-status-list";
import { FileTreeEditorProvider } from "./file-tree-editor-menu";
import { getVisiblePaths } from "./file-tree-utils";
import { hasUnclassifiedNodes, ignoredPaths } from "./file-browser-ignored";
import { useShowIgnoredPreference } from "@/hooks/domains/settings/use-show-ignored-preference";
import { executeMoveFiles } from "./file-browser-move";
import { useFileTreeReveal } from "./file-tree-reveal";
import { useTaskRepositoryRootsForSession } from "@/hooks/domains/session/use-task-repository-roots";
import { useFileTreeRootReveal } from "./file-tree-root-reveal";
import { useFileBrowserRootFocus } from "./use-file-browser-root-focus";
import { FileBrowserStatus } from "./file-browser-status";

type FileBrowserProps = {
  sessionId: string;
  environmentId?: string | null;
  onOpenFile: (file: OpenFileTab) => void;
  onCreateFile?: (path: string) => Promise<boolean>;
  onDeleteFile?: (path: string) => Promise<boolean>;
  onRenameFile?: (oldPath: string, newPath: string) => Promise<boolean>;
  onDownloadFile?: (path: string) => Promise<boolean>;
  onUploadFilesHere?: (path: string) => void;
  activeFilePath?: string | null;
  onAddSources?: (opener: HTMLButtonElement) => void;
  addSourcesButtonRef?: Ref<HTMLButtonElement>;
  addSourcesDisabledReason?: string;
};

function canUseFileTree(
  workspaceReadOnly: boolean,
  sessionFailed: boolean,
  tree: FileTreeNode | null,
) {
  return !workspaceReadOnly && (!sessionFailed || Boolean(tree));
}

function getFileBrowserContextLabel(
  node: FileTreeNode,
  repositoryDisplayLabels: Record<string, string>,
) {
  const labeledPath = labelFileBrowserPath(node.path, repositoryDisplayLabels);
  return labeledPath === node.path ? node.name : labeledPath;
}

function useFileBrowserHandlers(
  sessionId: string,
  onOpenFile: (file: OpenFileTab) => void,
  onCreateFile: FileBrowserProps["onCreateFile"],
  treeState: ReturnType<typeof useFileBrowserTree>,
) {
  const { toast } = useToast();
  const { t } = useTranslation("chat");
  const addContextFile = useContextFilesStore((state) => state.addFile);
  const [creatingInPath, setCreatingInPath] = useState<string | null>(null);
  const [activeFolderPath, setActiveFolderPath] = useState<string>("");
  const treeStateRef = useRef(treeState);
  treeStateRef.current = treeState;

  const { expandedPaths, setExpandedPaths, setTree } = treeState;

  const handleStartCreate = useCallback(() => {
    if (activeFolderPath && !expandedPaths.has(activeFolderPath)) {
      setExpandedPaths((prev) => new Set(prev).add(activeFolderPath));
    }
    setCreatingInPath(activeFolderPath);
  }, [activeFolderPath, expandedPaths, setExpandedPaths]);

  const handleCreateFileSubmit = useCallback(
    (parentPath: string, name: string) => {
      setCreatingInPath(null);
      const newPath = parentPath ? `${parentPath}/${name}` : name;
      const newNode: FileTreeNode = { name, path: newPath, is_dir: false, size: 0 };
      setTree((prev) => (prev ? insertNodeInTree(prev, parentPath, newNode) : prev));
      onCreateFile?.(newPath)
        .then((ok) => {
          if (!ok) setTree((prev) => (prev ? removeNodeFromTree(prev, newPath) : prev));
        })
        .catch(() => {
          setTree((prev) => (prev ? removeNodeFromTree(prev, newPath) : prev));
        });
    },
    [onCreateFile, setTree],
  );

  const toggleExpand = useCallback(
    (node: FileTreeNode) =>
      toggleFolderExpand({
        node,
        sessionId,
        treeState: treeStateRef.current,
        setActiveFolderPath,
      }),
    [sessionId],
  );

  const openFileByPath = useFileBrowserOpen(sessionId, onOpenFile);
  const handleCancelCreate = useCallback(() => setCreatingInPath(null), []);
  const handleAddToChatContext = useCallback(
    (node: FileTreeNode, displayName = node.name) => {
      addContextFile(sessionId, {
        path: node.path,
        name: displayName,
        isDirectory: node.is_dir,
      });
      toast({
        description: t("chat:addedToChatContext", { name: displayName }),
        variant: "success",
      });
    },
    [addContextFile, sessionId, t, toast],
  );

  return {
    creatingInPath,
    activeFolderPath,
    handleStartCreate,
    handleCreateFileSubmit,
    toggleExpand,
    openFileByPath,
    handleCancelCreate,
    handleAddToChatContext,
  };
}

function isDropInvalid(sources: string[], targetPath: string): boolean {
  return sources.some((s) => s === targetPath || targetPath.startsWith(`${s}/`));
}

function useDragAndDrop(
  treeState: ReturnType<typeof useFileBrowserTree>,
  selectedPaths: Set<string>,
  setSelectedPaths: (paths: Set<string>) => void,
  onRenameFile?: (oldPath: string, newPath: string) => Promise<boolean>,
) {
  const { t } = useTranslation();
  const { toast } = useToast();
  const [isDragging, setIsDragging] = useState(false);
  const [dragOverPath, setDragOverPath] = useState<string | null>(null);
  const dragPathsRef = useRef<string[]>([]);
  const treeStateRef = useRef(treeState);
  treeStateRef.current = treeState;

  const handleDragStart = useCallback(
    (path: string, e: React.DragEvent) => {
      const paths = selectedPaths.has(path) ? [...selectedPaths] : [path];
      if (!selectedPaths.has(path)) setSelectedPaths(new Set([path]));
      dragPathsRef.current = paths;
      e.dataTransfer.effectAllowed = "move";
      e.dataTransfer.setData("text/plain", JSON.stringify(paths));
      setIsDragging(true);
    },
    [selectedPaths, setSelectedPaths],
  );

  const handleDragEnd = useCallback(() => {
    setIsDragging(false);
    setDragOverPath(null);
    dragPathsRef.current = [];
  }, []);

  // Safety net: clear drag state if dragend doesn't fire on the element
  // (e.g. Escape key, drag outside browser window)
  useEffect(() => {
    if (!isDragging) return;
    const cleanup = () => {
      setIsDragging(false);
      setDragOverPath(null);
      dragPathsRef.current = [];
    };
    document.addEventListener("dragend", cleanup);
    return () => document.removeEventListener("dragend", cleanup);
  }, [isDragging]);

  const handleDragOver = useCallback((targetPath: string, e: React.DragEvent) => {
    const sources = dragPathsRef.current;
    if (isDropInvalid(sources, targetPath)) return;
    const allSameParent = sources.every((s) => {
      const parent = s.includes("/") ? s.substring(0, s.lastIndexOf("/")) : "";
      return parent === targetPath;
    });
    if (allSameParent) return;
    e.preventDefault();
    e.dataTransfer.dropEffect = "move";
    setDragOverPath(targetPath);
  }, []);

  const handleDragLeave = useCallback((e: React.DragEvent) => {
    const related = e.relatedTarget as Node | null;
    if (related && (e.currentTarget as Node).contains(related)) return;
    setDragOverPath(null);
  }, []);

  const handleDrop = useCallback(
    (targetPath: string, e: React.DragEvent) => {
      e.preventDefault();
      setDragOverPath(null);
      setIsDragging(false);
      if (!onRenameFile) return;
      const sources = dragPathsRef.current;
      if (sources.length === 0 || isDropInvalid(sources, targetPath)) return;
      executeMoveFiles(
        {
          sources,
          targetPath,
          treeState: treeStateRef.current,
          setSelectedPaths,
          onRenameFile,
        },
        toast,
        t,
      );
    },
    [onRenameFile, setSelectedPaths, t, toast],
  );

  return {
    isDragging,
    dragOverPath,
    handleDragStart,
    handleDragEnd,
    handleDragOver,
    handleDragLeave,
    handleDrop,
  };
}

function useSelectionInteractions({
  sessionId,
  treeState,
  containerRef,
  activeFilePath,
  onRenameFile,
  rootPaths,
  showIgnored,
}: {
  showIgnored: boolean;
  sessionId: string;
  treeState: ReturnType<typeof useFileBrowserTree>;
  containerRef: React.RefObject<HTMLDivElement | null>;
  activeFilePath: string | null | undefined;
  onRenameFile: ((oldPath: string, newPath: string) => Promise<boolean>) | undefined;
  rootPaths: string[];
}) {
  const visiblePaths = useMemo(
    () =>
      treeState.tree ? getVisiblePaths(treeState.tree, treeState.expandedPaths, showIgnored) : [],
    [treeState.tree, treeState.expandedPaths, showIgnored],
  );
  const multiSelect = useMultiSelect({ items: visiblePaths });
  useDeselectHidden(treeState.tree, showIgnored, multiSelect);
  const dnd = useDragAndDrop(
    treeState,
    multiSelect.selectedPaths,
    multiSelect.setSelectedPaths,
    onRenameFile,
  );

  useKeyboardShortcuts(containerRef, multiSelect.clearSelection, multiSelect.selectAll);
  const treeStateRef = useRef(treeState);
  treeStateRef.current = treeState;
  const loadChildren = useCallback(
    (node: FileTreeNode, shouldApply?: () => boolean) =>
      loadNodeChildren(node, sessionId, treeStateRef.current, { force: true, shouldApply }),
    [sessionId],
  );
  useFileTreeReveal({
    activeFilePath,
    sessionId,
    tree: treeState.tree,
    setExpandedPaths: treeState.setExpandedPaths,
    isLoading: treeState.isLoading,
    loadChildren,
  });
  useFileTreeRootReveal({
    rootPaths,
    tree: treeState.tree,
    expandedPaths: treeState.expandedPaths,
    setExpandedPaths: treeState.setExpandedPaths,
    isLoadingTree: treeState.isLoadingTree,
    loadChildren,
  });

  const handleClickOutside = useCallback(
    (e: React.MouseEvent) => {
      if (multiSelect.selectedPaths.size === 0) return;
      const target = e.target as HTMLElement;
      // Don't clear if clicking on a tree node, context menu, or dialog
      if (
        target.closest("[data-testid='file-tree-node']") ||
        target.closest("[role='menu']") ||
        target.closest("[role='alertdialog']") ||
        target.closest("[role='dialog']")
      )
        return;
      multiSelect.clearSelection();
    },
    [multiSelect.selectedPaths, multiSelect.clearSelection],
  );

  return { multiSelect, dnd, handleClickOutside };
}

/** Hidden rows must not stay selected, or a move or delete would include them. */
function useDeselectHidden(
  tree: FileTreeNode | null,
  showIgnored: boolean,
  { selectedPaths, setSelectedPaths }: ReturnType<typeof useMultiSelect>,
) {
  useEffect(() => {
    if (showIgnored || selectedPaths.size === 0) return;
    const hidden = ignoredPaths(tree);
    const shown = [...selectedPaths].filter((path) => !hidden.has(path));
    if (shown.length !== selectedPaths.size) setSelectedPaths(new Set(shown));
  }, [tree, showIgnored, selectedPaths, setSelectedPaths]);
}

function useKeyboardShortcuts(
  containerRef: React.RefObject<HTMLDivElement | null>,
  clearSelection: () => void,
  selectAll: () => void,
) {
  useEffect(() => {
    const container = containerRef.current;
    if (!container) return;
    const handleKeyDown = (e: KeyboardEvent) => {
      if (!container.contains(document.activeElement) && document.activeElement !== container)
        return;
      if (e.key === "Escape") {
        clearSelection();
      } else if ((e.ctrlKey || e.metaKey) && e.key === "a" && !isEditableKeydownTarget(e)) {
        e.preventDefault();
        selectAll();
      }
    };
    container.addEventListener("keydown", handleKeyDown);
    return () => container.removeEventListener("keydown", handleKeyDown);
  }, [containerRef, clearSelection, selectAll]);
}

export { getFileBrowserResetKey } from "./file-browser-data";

function useFileBrowserViewModel({
  sessionId,
  environmentId,
  onOpenFile,
  onCreateFile,
  onRenameFile,
  activeFilePath,
  scrollAreaRef,
  containerRef,
}: Pick<
  FileBrowserProps,
  "sessionId" | "environmentId" | "onOpenFile" | "onCreateFile" | "onRenameFile" | "activeFilePath"
> & {
  scrollAreaRef: React.RefObject<HTMLDivElement | null>;
  containerRef: React.RefObject<HTMLDivElement | null>;
}) {
  const data = useFileBrowserData(sessionId, environmentId);
  const repositoryRoots = useTaskRepositoryRootsForSession(sessionId);
  const rootPaths = useMemo(
    () => repositoryRoots.roots.map((root) => root.relativePath).filter(Boolean),
    [repositoryRoots.roots],
  );
  useScrollPersistence(sessionId, data.isTreeLoaded, scrollAreaRef, data.treeState.tree);
  const handlers = useFileBrowserHandlers(sessionId, onOpenFile, onCreateFile, data.treeState);
  const selection = useSelectionInteractions({
    sessionId,
    treeState: data.treeState,
    containerRef,
    activeFilePath,
    onRenameFile,
    rootPaths,
    showIgnored: data.showIgnored,
  });
  return { data, handlers, ...selection, repositoryRoots };
}

function searchResultProps(search: ReturnType<typeof useFileBrowserData>["search"]) {
  return {
    searchResults: search.searchResults,
    ignoredSearchTruncated: search.ignoredTruncated,
  };
}

function FileBrowserTreeContent({
  scrollAreaRef,
  data,
  handlers,
  multiSelect,
  dnd,
  activeFilePath,
  workspaceReadOnly,
  onDeleteFile,
  onRenameFile,
  onDownloadFile,
  onUploadFilesHere,
  showTouchActions,
  repositoryRoots,
}: Omit<FileBrowserProps, "sessionId" | "environmentId" | "onOpenFile" | "onCreateFile"> & {
  repositoryRoots: ReturnType<typeof useTaskRepositoryRootsForSession>;
  scrollAreaRef: React.RefObject<HTMLDivElement | null>;
  data: ReturnType<typeof useFileBrowserData>;
  handlers: ReturnType<typeof useFileBrowserHandlers>;
  multiSelect: ReturnType<typeof useSelectionInteractions>["multiSelect"];
  dnd: ReturnType<typeof useSelectionInteractions>["dnd"];
  workspaceReadOnly: boolean;
  showTouchActions: boolean;
}) {
  const {
    search,
    isSessionFailed,
    sharedAgentctlReady,
    sessionError,
    treeState,
    fileStatuses,
    workspaceRestoration,
  } = data;
  const scrollViewportRef = useRef<HTMLDivElement>(null);
  return (
    <ScrollArea
      className="flex-1 min-h-0 min-w-0"
      ref={scrollAreaRef}
      viewportProps={{
        ref: scrollViewportRef,
        "data-testid": "file-tree-scroll",
        // Keep the file-tree content constrained to the viewport so row labels
        // can shrink and apply their own truncation rules.
        className: "[&>div]:!block [&>div]:!min-w-0 [&>div]:!w-full",
      }}
    >
      <FileBrowserContentArea
        sessionId={data.sessionId}
        isSearchActive={search.isSearchActive}
        {...searchResultProps(search)}
        repositoryDisplayLabels={data.repositoryDisplayLabels}
        isSessionFailed={isSessionFailed}
        sharedAgentctlReady={sharedAgentctlReady}
        sessionError={sessionError}
        loadState={treeState.loadState}
        isLoadingTree={treeState.isLoadingTree}
        tree={treeState.tree}
        loadError={treeState.loadError}
        environmentEnded={data.environmentEnded}
        creatingInPath={handlers.creatingInPath}
        fileStatuses={fileStatuses}
        visibleRows={treeState.visibleRows}
        scrollViewportRef={scrollViewportRef}
        activeFolderPath={handlers.activeFolderPath}
        activeFilePath={activeFilePath}
        visibleLoadingPaths={treeState.visibleLoadingPaths}
        onOpenFile={handlers.openFileByPath}
        onToggleExpand={handlers.toggleExpand}
        onDeleteFile={workspaceReadOnly ? undefined : onDeleteFile}
        onRenameFile={workspaceReadOnly ? undefined : onRenameFile}
        onDownloadFile={onDownloadFile}
        onUploadFilesHere={workspaceReadOnly ? undefined : onUploadFilesHere}
        onAddToChatContext={(node) =>
          handlers.handleAddToChatContext(
            node,
            getFileBrowserContextLabel(node, data.repositoryDisplayLabels),
          )
        }
        showTouchActions={showTouchActions}
        onCreateFileSubmit={workspaceReadOnly ? () => undefined : handlers.handleCreateFileSubmit}
        onCancelCreate={handlers.handleCancelCreate}
        onRetry={() => void treeState.loadTree({ resetRetry: true })}
        workspaceRestoration={workspaceRestoration.attempt}
        onRestoreWorkspace={() => void workspaceRestoration.restore()}
        restoreWorkspaceDisabled={workspaceRestoration.status === "pending"}
        setTree={treeState.setTree}
        isSelectedFn={multiSelect.isSelected}
        onSelect={multiSelect.handleClick}
        isDragging={dnd.isDragging}
        dragOverPath={dnd.dragOverPath}
        onDragStart={workspaceReadOnly ? undefined : dnd.handleDragStart}
        onDragEnd={workspaceReadOnly ? undefined : dnd.handleDragEnd}
        onDragOver={workspaceReadOnly ? undefined : dnd.handleDragOver}
        onDragLeave={workspaceReadOnly ? undefined : dnd.handleDragLeave}
        onDrop={workspaceReadOnly ? undefined : dnd.handleDrop}
        selectedCount={multiSelect.selectedPaths.size}
        selectedPaths={multiSelect.selectedPaths}
        rootsByPath={repositoryRoots.byPath}
      />
    </ScrollArea>
  );
}

function canShowCreateMenu(
  workspaceReadOnly: boolean,
  { onCreateFile, onAddSources }: Pick<FileBrowserProps, "onCreateFile" | "onAddSources">,
) {
  return !workspaceReadOnly && Boolean(onCreateFile || onAddSources);
}

function isWorkspaceBlocked(status: string | null): boolean {
  return status !== null && status !== "ready";
}

function useFilesViewSettings(
  treeState: ReturnType<typeof useFileBrowserTree>,
  containerRef: React.RefObject<HTMLDivElement | null>,
) {
  useFileBrowserRootFocus(containerRef, treeState.setExpandedPaths);
  const { showIgnored, saving, setShowIgnored } = useShowIgnoredPreference("filesPanelShowIgnored");
  const failed = useMemo(() => hasUnclassifiedNodes(treeState.tree), [treeState.tree]);
  return {
    showIgnored,
    saving,
    onShowIgnoredChange: (checked: boolean) => void setShowIgnored(checked),
    onRetry: failed
      ? () => treeState.refreshChanges([{ path: "", operation: "refresh" }])
      : undefined,
  };
}

export function FileBrowser({
  sessionId,
  environmentId,
  onOpenFile,
  onCreateFile,
  onDeleteFile,
  onRenameFile,
  onDownloadFile,
  activeFilePath,
  onAddSources,
  addSourcesButtonRef,
  addSourcesDisabledReason,
}: FileBrowserProps) {
  const { isMobile, isFinePointer } = useResponsiveBreakpoint();
  const showTouchActions = shouldShowFileTreeTouchActions(isMobile, isFinePointer);
  const scrollAreaRef = useRef<HTMLDivElement>(null);
  const containerRef = useRef<HTMLDivElement>(null);
  const { data, handlers, multiSelect, dnd, handleClickOutside, repositoryRoots } =
    useFileBrowserViewModel({
      sessionId,
      environmentId,
      onOpenFile,
      onCreateFile,
      onRenameFile,
      activeFilePath,
      scrollAreaRef,
      containerRef,
    });
  const { folderAction, copied, copyPath, search, treeState, fullPath, displayPath } = data;
  const workspaceReadOnly =
    data.environmentReleased || isWorkspaceBlocked(data.workspaceRestoration.status);
  const readOnly = workspaceReadOnly || data.isSessionFailed;
  const canUseTree = canUseFileTree(workspaceReadOnly, data.isSessionFailed, treeState.tree);
  const { openPicker, uploads, elements } = useFileUploadEntryPoints(sessionId);
  const handleToolbarUpload = useCallback(
    (mode: "files" | "folder") => openPicker(mode, handlers.activeFolderPath ?? ""),
    [openPicker, handlers.activeFolderPath],
  );
  const handleUploadHere = useCallback((path: string) => openPicker("files", path), [openPicker]);
  const viewSettings = useFilesViewSettings(treeState, containerRef);
  return (
    <FileTreeEditorProvider sessionId={sessionId} treeRootName={treeState.tree?.name}>
      <div
        className="flex flex-col h-full"
        ref={containerRef}
        tabIndex={-1}
        onMouseDown={handleClickOutside}
      >
        <FileBrowserHeader
          treeLoaded={Boolean(treeState.tree && canUseTree)}
          search={search}
          displayPath={displayPath}
          fullPath={fullPath}
          copied={copied}
          expandedPathsSize={treeState.expandedPaths.size}
          onCopyPath={copyPath}
          onStartCreate={!readOnly && onCreateFile ? handlers.handleStartCreate : undefined}
          onOpenFolder={folderAction.open}
          isOpeningFolder={folderAction.isLoading}
          isFolderDisabled={folderAction.disabled}
          onCollapseAll={treeState.collapseAll}
          showCreateButton={canShowCreateMenu(readOnly, { onCreateFile, onAddSources })}
          onUploadFiles={!readOnly && sessionId ? handleToolbarUpload : undefined}
          onAddSources={readOnly ? undefined : onAddSources}
          addSourcesButtonRef={addSourcesButtonRef}
          addSourcesDisabledReason={addSourcesDisabledReason}
          viewSettings={viewSettings}
        />
        <FileBrowserTreeContent
          key={`${sessionId}:${environmentId ?? ""}`}
          scrollAreaRef={scrollAreaRef}
          data={data}
          handlers={handlers}
          multiSelect={multiSelect}
          dnd={dnd}
          activeFilePath={activeFilePath}
          workspaceReadOnly={readOnly}
          onDeleteFile={onDeleteFile}
          onRenameFile={onRenameFile}
          onDownloadFile={onDownloadFile}
          onUploadFilesHere={sessionId ? handleUploadHere : undefined}
          showTouchActions={showTouchActions}
          repositoryRoots={repositoryRoots}
        />
        {canUseTree && (
          <FileTreeRefreshStatus
            tree={treeState.tree}
            loadState={treeState.loadState}
            isLoadingTree={treeState.isLoadingTree}
            loadError={treeState.loadError}
            onRetry={() => treeState.loadTree({ resetRetry: true })}
          />
        )}
        <FileBrowserStatus loading={folderAction.isLoading} />
        <TaskFolderPicker action={folderAction} />
        <FileUploadStatusList uploads={uploads} />
        {elements}
      </div>
    </FileTreeEditorProvider>
  );
}
