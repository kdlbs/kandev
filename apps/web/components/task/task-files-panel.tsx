"use client";

import { memo, useRef, useState, type Ref } from "react";
import { SessionPanel, SessionPanelContent } from "@kandev/ui/pannel-session";
import { FileBrowser } from "@/components/task/file-browser";
import type { RenameAdapter } from "@/hooks/file-rename-continuity";
import type { RefObject } from "react";
import type { OpenFileTab } from "@/lib/types/backend";
import { useFilesPanelData } from "./task-files-panel-hooks";
import { useAppStore } from "@/components/state-provider";
import { AddWorkspaceSourcesDialog } from "./add-workspace-sources/add-workspace-sources-dialog";
import { ArchivedPanelPlaceholder, useIsTaskArchived } from "./task-archived-context";
import {
  getAddSourcesDisabledReason,
  hasActiveTaskSourceWork as getHasActiveTaskSourceWork,
} from "./add-workspace-sources/add-workspace-sources-availability";
import { useTranslation } from "react-i18next";
import { AgentProjectFileRoots } from "./agent-project-file-roots";

function FilesTabContent({
  sessionId,
  onOpenFile,
  handleCreateFile,
  hookDeleteFile,
  hookRenameFile,
  hookDownloadFile,
  activeFilePath,
  onAddSources,
  addSourcesButtonRef,
  addSourcesDisabledReason,
}: {
  sessionId: string | null;
  onOpenFile: (file: OpenFileTab) => void;
  handleCreateFile: (path: string) => Promise<boolean>;
  hookDeleteFile: (path: string) => Promise<boolean>;
  hookRenameFile: (oldPath: string, newPath: string) => Promise<boolean>;
  hookDownloadFile: (path: string) => Promise<boolean>;
  activeFilePath?: string | null;
  onAddSources?: (opener: HTMLButtonElement) => void;
  addSourcesButtonRef?: Ref<HTMLButtonElement>;
  addSourcesDisabledReason?: string;
}) {
  const { t } = useTranslation();
  if (!sessionId) {
    return (
      <div className="flex items-center justify-center h-full text-muted-foreground text-xs">
        {t("task:noTaskSelected")}
      </div>
    );
  }
  return (
    <FileBrowser
      sessionId={sessionId}
      onOpenFile={onOpenFile}
      onCreateFile={handleCreateFile}
      onDeleteFile={hookDeleteFile}
      onRenameFile={hookRenameFile}
      onDownloadFile={hookDownloadFile}
      activeFilePath={activeFilePath}
      onAddSources={onAddSources}
      addSourcesButtonRef={addSourcesButtonRef}
      addSourcesDisabledReason={addSourcesDisabledReason}
    />
  );
}

type TaskFilesPanelProps = {
  onOpenFile: (file: OpenFileTab) => void;
  activeFilePath?: string | null;
  renameAdapter?: RefObject<RenameAdapter | null>;
};

const TaskFilesPanel = memo(function TaskFilesPanel({
  onOpenFile,
  activeFilePath,
  renameAdapter,
}: TaskFilesPanelProps) {
  const [addSourcesOpen, setAddSourcesOpen] = useState(false);
  const [addSourcesOpener, setAddSourcesOpener] = useState<HTMLElement | null>(null);
  const addSourcesButtonRef = useRef<HTMLButtonElement>(null);
  const isArchived = useIsTaskArchived();
  const activeTask = useAppStore((state) =>
    state.kanban.tasks.find((task) => task.id === state.tasks.activeTaskId),
  );
  const { activeSessionId, hookDeleteFile, hookRenameFile, hookDownloadFile, handleCreateFile } =
    useFilesPanelData(onOpenFile, renameAdapter);
  const workspaceId = useAppStore((state) => state.workspaces.activeId);
  const hasActiveTaskSourceWork = useAppStore((state) => {
    if (!activeTask) return false;
    const sessionIds =
      state.taskSessionsByTask.itemsByTaskId[activeTask.id]?.map((session) => session.id) ??
      [activeSessionId].filter((sessionId): sessionId is string => Boolean(sessionId));
    return getHasActiveTaskSourceWork(sessionIds, state.turns.activeBySession);
  });
  const sourceStateLoading = useAppStore((state) =>
    Boolean(
      state.kanban.isLoading ||
      (workspaceId && state.repositories.loadingByWorkspaceId[workspaceId]) ||
      (activeTask && state.taskSessionsByTask.loadingByTaskId[activeTask.id]),
    ),
  );
  const addSourcesDisabledReason = getAddSourcesDisabledReason({
    isLoading: sourceStateLoading,
    hasActiveTurn: hasActiveTaskSourceWork,
  });
  if (isArchived) return <ArchivedPanelPlaceholder />;
  return (
    <SessionPanel borderSide="left" className="max-md:rounded-none max-md:border-0 max-md:p-0">
      <SessionPanelContent
        className="max-md:p-0"
        wrapperClassName="max-md:rounded-none max-md:shadow-none"
      >
        <AgentProjectFileRoots>
          <FilesTabContent
            sessionId={activeSessionId}
            onOpenFile={onOpenFile}
            handleCreateFile={handleCreateFile}
            hookDeleteFile={hookDeleteFile}
            hookRenameFile={hookRenameFile}
            hookDownloadFile={hookDownloadFile}
            activeFilePath={activeFilePath}
            onAddSources={(opener) => {
              setAddSourcesOpener(opener);
              setAddSourcesOpen(true);
            }}
            addSourcesButtonRef={addSourcesButtonRef}
            addSourcesDisabledReason={addSourcesDisabledReason}
          />
        </AgentProjectFileRoots>
      </SessionPanelContent>
      {activeTask ? (
        <AddWorkspaceSourcesDialog
          open={addSourcesOpen}
          onOpenChange={setAddSourcesOpen}
          taskId={activeTask.id}
          executorType={activeTask.primaryExecutorType}
          workspaceId={workspaceId}
          opener={addSourcesOpener}
          openerRef={addSourcesButtonRef}
        />
      ) : null}
    </SessionPanel>
  );
});

export { TaskFilesPanel };
