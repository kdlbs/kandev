"use client";

import { useTranslation } from "react-i18next";
import { renderSessionOrLoadState } from "./file-browser-load-state";
import {
  FileTreeView,
  SearchResultsList,
  type FileBrowserContentAreaProps,
} from "./file-browser-parts";
import { WorkspaceUnavailable } from "./workspace-unavailable";

function SearchResults(props: FileBrowserContentAreaProps) {
  const { t } = useTranslation();
  return (
    <>
      {props.ignoredSearchTruncated && (
        <div role="status" className="px-2 py-1 text-xs text-muted-foreground">
          {t("task:ignoredSearchTruncated")}
        </div>
      )}
      <SearchResultsList
        searchResults={props.searchResults}
        repositoryDisplayLabels={props.repositoryDisplayLabels}
        fileStatuses={props.fileStatuses}
        onOpenFile={props.onOpenFile}
        showTouchActions={props.showTouchActions}
        onAddToChatContext={props.onAddToChatContext}
      />
    </>
  );
}

export function FileBrowserContentArea(props: FileBrowserContentAreaProps) {
  const { t } = useTranslation();
  const workspaceBlocked = Boolean(
    props.workspaceRestoration && props.workspaceRestoration.status !== "ready",
  );
  if (workspaceBlocked) {
    const notice = (
      <WorkspaceUnavailable
        restoration={props.workspaceRestoration}
        onRetry={props.onRestoreWorkspace}
        retryDisabled={props.restoreWorkspaceDisabled}
        compact
        contentKind="files"
      />
    );
    if (props.isSearchActive && props.searchResults !== null) {
      return (
        <div className="flex min-h-0 flex-col">
          {notice}
          <SearchResults {...props} />
        </div>
      );
    }
    if (props.tree) {
      return (
        <div className="flex min-h-0 flex-col">
          {notice}
          <FileTreeView {...props} />
        </div>
      );
    }
    return notice;
  }
  if (props.isSearchActive && props.searchResults !== null) {
    return <SearchResults {...props} />;
  }
  const loadStateResult = renderSessionOrLoadState({
    isSessionFailed: props.isSessionFailed,
    sharedAgentctlReady: props.sharedAgentctlReady,
    sessionId: props.sessionId,
    sessionError: props.sessionError,
    loadState: props.loadState,
    isLoadingTree: props.isLoadingTree,
    tree: props.tree,
    loadError: props.loadError,
    environmentEnded: props.environmentEnded,
    onRetry: props.onRetry,
    workspaceRestoration: props.workspaceRestoration,
    onRestoreWorkspace: props.onRestoreWorkspace,
    restoreWorkspaceDisabled: props.restoreWorkspaceDisabled,
  });
  if (loadStateResult) return loadStateResult;
  if (props.tree) return <FileTreeView {...props} />;
  return <div className="p-4 text-sm text-muted-foreground">{t("task:noFilesFound")}</div>;
}
