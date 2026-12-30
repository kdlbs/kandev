"use client";

import { useEffect, useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { useAppStore } from "@/components/state-provider";
import { useCopyRepositoryPath } from "@/hooks/use-copy-repository-path";
import { useFileOperations } from "@/hooks/use-file-operations";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import type { VisibleRow } from "@/hooks/use-tree";
import type { WorkspaceRootFilesResponse } from "@/lib/types/workspace-files";
import { buildChangesTree, flattenChangesTree } from "./changes-file-tree-model";
import type { ChangesTreeNode } from "./changes-file-tree-model";
import {
  ChangesPanelDeleteRootFile,
  type RootFileDeleteRequest,
} from "./changes-panel-delete-root-file";
import { ChangesPanelGroupHeader } from "./changes-panel-group-header";
import { ChangesPanelMoveRootFileDialog } from "./changes-panel-move-root-file-dialog";
import {
  rootFolderActions,
  RootFilesContextMenu,
  rootGroupActions,
  useRootMenuTarget,
} from "./changes-panel-root-file-menu";
import {
  WorkspaceRootFileRow,
  type RootFile,
  type RootFileHandlers,
} from "./changes-panel-root-file-row";
import { TreeDirRow } from "./changes-panel-tree";

type ChangesPanelRootFilesProps = {
  contextKey: string;
  listing: WorkspaceRootFilesResponse | undefined;
  sessionId: string | null;
  onEditFile: (path: string, repo?: string) => void;
};

type RootTreeRow = VisibleRow<ChangesTreeNode<RootFile>>;

const TREE_BASE_INDENT_PX = 12;
const TREE_LEVEL_INDENT_PX = 12;

export function ChangesPanelRootFiles(props: ChangesPanelRootFilesProps) {
  return <ChangesPanelRootFilesContent key={props.contextKey} {...props} />;
}

function ChangesPanelRootFilesContent({
  listing,
  sessionId,
  onEditFile,
}: ChangesPanelRootFilesProps) {
  const treeMode = useAppStore((state) => state.userSettings.changesPanelLayout) === "tree";
  const workspacePath = useAppStore((state) =>
    sessionId ? (state.taskSessions.items[sessionId]?.workspace_path ?? "") : "",
  );
  const copy = useCopyRepositoryPath();
  const { deleteFile, downloadFile } = useFileOperations(sessionId);
  const [fileToMove, setFileToMove] = useState<{ path: string; sessionId: string } | null>(null);
  const [fileToDelete, setFileToDelete] = useState<RootFileDeleteRequest | null>(null);

  useEffect(() => {
    setFileToMove(null);
    setFileToDelete(null);
  }, [sessionId]);
  if (!listing?.supported || listing.files.length === 0) return null;

  const canMove = sessionId && listing.destinations.length > 0;
  const handlers: RootFileHandlers = {
    paths: { workspacePath, copy: (path) => void copy(path) },
    onOpen: (path) => onEditFile(path, undefined),
    onDownload: (path) => void downloadFile(path),
    onMove: canMove ? (path) => setFileToMove({ path, sessionId }) : undefined,
    onDelete: setFileToDelete,
  };

  return (
    <>
      <ChangesPanelRootFilesSection listing={listing} treeMode={treeMode} handlers={handlers} />
      {fileToDelete && (
        <ChangesPanelDeleteRootFile
          key={fileToDelete.path}
          request={fileToDelete}
          onClose={() => setFileToDelete(null)}
          onConfirm={(path) => void deleteFile(path)}
        />
      )}
      {sessionId && fileToMove?.sessionId === sessionId && (
        <ChangesPanelMoveRootFileDialog
          key={`${fileToMove.sessionId}:${fileToMove.path}`}
          open
          onOpenChange={(open) => {
            if (!open) {
              setFileToMove((selection) =>
                selection?.sessionId === fileToMove.sessionId ? null : selection,
              );
            }
          }}
          sessionId={fileToMove.sessionId}
          path={fileToMove.path}
          destinations={listing.destinations}
        />
      )}
    </>
  );
}

function useRootFilesDisclosure(files: RootFile[], treeMode: boolean) {
  const [collapsed, setCollapsed] = useState(false);
  const [collapsedDirectories, setCollapsedDirectories] = useState<Set<string>>(() => new Set());
  const tree = useMemo(() => (treeMode ? buildChangesTree(files) : []), [files, treeMode]);
  const rows = useMemo(
    () => flattenChangesTree(tree, (path) => collapsedDirectories.has(path)),
    [collapsedDirectories, tree],
  );
  return {
    collapsed,
    rows,
    hasDirectories: tree.some((node) => node.isDir),
    toggleGroup: () => setCollapsed((current) => !current),
    toggleDirectory: (path: string) =>
      setCollapsedDirectories((current) => toggleSetValue(current, path)),
    expandAll: () => {
      setCollapsed(false);
      setCollapsedDirectories(new Set());
    },
    collapseAll: () =>
      setCollapsedDirectories(
        new Set(
          flattenChangesTree(tree, () => false)
            .filter((row) => row.isDir)
            .map((row) => row.path),
        ),
      ),
  };
}

function ChangesPanelRootFilesSection({
  listing,
  treeMode,
  handlers,
}: {
  listing: WorkspaceRootFilesResponse;
  treeMode: boolean;
  handlers: RootFileHandlers;
}) {
  const { t } = useTranslation();
  const { isMobile, isFinePointer } = useResponsiveBreakpoint();
  const touchMode = isMobile || !isFinePointer;
  const disclosure = useRootFilesDisclosure(listing.files, treeMode);
  const groupActions = rootGroupActions(
    {
      paths: handlers.paths,
      onExpandAll: disclosure.hasDirectories ? disclosure.expandAll : undefined,
      onCollapseAll: disclosure.hasDirectories ? disclosure.collapseAll : undefined,
    },
    t,
  );

  return (
    <RootFilesContextMenu groupActions={groupActions} touchMode={touchMode}>
      <section
        aria-labelledby="changes-workspace-root-files-heading"
        className="pb-3"
        data-testid="changes-workspace-root-files"
      >
        <div className="flex min-h-8 min-w-0 items-center">
          <ChangesPanelGroupHeader
            id="changes-workspace-root-files-heading"
            className="-ml-0.75 flex-1 gap-1.75"
            label={t("task:outsideRepositories")}
            count={listing.files.length}
            collapsed={disclosure.collapsed}
            onToggle={disclosure.toggleGroup}
            testId="changes-root-files-toggle"
            touchMode={touchMode}
          />
        </div>
        {!disclosure.collapsed && (
          <>
            <ul className="flex flex-col">
              {treeMode
                ? disclosure.rows.map((row) => (
                    <RootFilesTreeRow
                      key={`${row.isDir ? "directory" : "file"}:${row.path}`}
                      row={row}
                      touchMode={touchMode}
                      handlers={handlers}
                      onToggleDirectory={disclosure.toggleDirectory}
                    />
                  ))
                : listing.files.map((file) => (
                    <WorkspaceRootFileRow
                      key={file.path}
                      file={file}
                      treeMode={false}
                      touchMode={touchMode}
                      indentPx={0}
                      handlers={handlers}
                    />
                  ))}
            </ul>
            {listing.truncated && (
              <p className="mt-2 px-3 text-xs text-muted-foreground">
                {t("task:workspaceRootFilesTruncated")}
              </p>
            )}
          </>
        )}
      </section>
    </RootFilesContextMenu>
  );
}

function RootFilesTreeRow({
  row,
  touchMode,
  handlers,
  onToggleDirectory,
}: {
  row: RootTreeRow;
  touchMode: boolean;
  handlers: RootFileHandlers;
  onToggleDirectory: (path: string) => void;
}) {
  if (!row.isDir) {
    const { file } = row.node;
    if (!file) return null;
    return (
      <WorkspaceRootFileRow
        file={file}
        treeMode
        touchMode={touchMode}
        indentPx={TREE_BASE_INDENT_PX + row.depth * TREE_LEVEL_INDENT_PX}
        handlers={handlers}
      />
    );
  }
  return (
    <RootFolderRow
      row={row}
      touchMode={touchMode}
      paths={handlers.paths}
      onToggle={() => onToggleDirectory(row.path)}
    />
  );
}

function RootFolderRow({
  row,
  touchMode,
  paths,
  onToggle,
}: {
  row: RootTreeRow;
  touchMode: boolean;
  paths: RootFileHandlers["paths"];
  onToggle: () => void;
}) {
  const { t } = useTranslation();
  const menuTarget = useRootMenuTarget(() =>
    rootFolderActions(row.path, { paths, expanded: row.isExpanded, onToggle }, t),
  );
  return (
    <li {...menuTarget}>
      <TreeDirRow
        row={row}
        baseIndentPx={TREE_BASE_INDENT_PX}
        touchMode={touchMode}
        onToggle={onToggle}
      />
    </li>
  );
}

function toggleSetValue<T>(current: Set<T>, value: T): Set<T> {
  const next = new Set(current);
  if (next.has(value)) next.delete(value);
  else next.add(value);
  return next;
}
