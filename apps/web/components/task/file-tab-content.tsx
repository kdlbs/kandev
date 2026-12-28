"use client";

import { FileViewerOptions } from "./file-viewer-options";
import { PluginFilePreview } from "./plugin-file-preview";
import { TabsContent } from "@kandev/ui/tabs";
import { FileEditorContent } from "./file-editor-content";
import { FileImageViewer } from "./file-image-viewer";
import { FileBinaryViewer } from "./file-binary-viewer";
import { FileTooLargeViewer } from "./file-too-large-viewer";
import { usesPluginPreview } from "@/lib/plugins/file-viewer-selection";
import type { OpenFileTab } from "@/lib/types/backend";
import { getFileCategory, getFilePreviewKind } from "@/lib/utils/file-types";
import { getSessionWorkspacePath } from "@/lib/session-workspace-path";
import { FileViewerExternalLink } from "./file-viewer-header";
import { getFileTabKey } from "./task-center-panel-file-tabs";
import { usePluginRegistry } from "@/lib/plugins/registry";

function resolveTabCategory(
  tab: OpenFileTab,
): "preview" | "too-large" | "image" | "binary" | "text" {
  if (usesPluginPreview(tab)) return "preview";
  if (tab.tooLarge) return "too-large";
  if (!tab.isBinary) return "text";
  return getFileCategory(tab.path) === "image" ? "image" : "binary";
}

export function FileTabContent({
  tab,
  activeSession,
  activeSessionId,
  taskId,
  isSaving,
  onFileChange,
  onFileSave,
  onFileDelete,
  onTogglePreview,
}: {
  tab: OpenFileTab;
  activeSession: {
    workspace_path?: string | null;
    worktree_path?: string | null;
    repository_id?: string | null;
  } | null;
  activeSessionId: string | null;
  taskId?: string | null;
  isSaving: boolean;
  onFileChange: (path: string, content: string, repo?: string) => void;
  onFileSave: (path: string, repo?: string) => void;
  onFileDelete: (path: string, repo?: string) => void;
  onTogglePreview?: () => void;
}) {
  // Subscribe so a viewer that registers after restoration replaces the too-large screen.
  usePluginRegistry();
  const category = resolveTabCategory(tab);
  const previewKind = getFilePreviewKind(tab.path, !!tab.isBinary);
  const workspacePath = getSessionWorkspacePath(activeSession);
  const externalLink = (
    <FileViewerExternalLink
      path={tab.path}
      sessionId={activeSessionId}
      taskId={taskId}
      repositoryId={activeSession?.repository_id}
      repositoryName={tab.repo}
    />
  );

  return (
    <TabsContent value={`file:${getFileTabKey(tab)}`} className="flex-1 min-h-0">
      {category === "preview" && activeSessionId && (
        <PluginFilePreview path={tab.path} repo={tab.repo} sessionId={activeSessionId} />
      )}
      {category === "too-large" && tab.tooLarge && (
        <FileTooLargeViewer
          path={tab.path}
          repo={tab.repo}
          size={tab.tooLarge.size}
          sessionId={activeSessionId}
          worktreePath={workspacePath}
          headerActions={externalLink}
        />
      )}
      {category === "image" && (
        <FileImageViewer
          isSymlink={!!tab.resolvedPath}
          path={tab.path}
          content={tab.content}
          worktreePath={workspacePath}
          headerActions={externalLink}
        />
      )}
      {category === "binary" && (
        <FileBinaryViewer
          isSymlink={!!tab.resolvedPath}
          path={tab.path}
          worktreePath={workspacePath}
          headerActions={externalLink}
        />
      )}
      {category === "text" && (
        <FileViewerOptions path={tab.path} repo={tab.repo} sessionId={activeSessionId}>
          <FileEditorContent
            isSymlink={!!tab.resolvedPath}
            path={tab.path}
            content={tab.content}
            originalContent={tab.originalContent}
            isDirty={tab.isDirty}
            isSaving={isSaving}
            sessionId={activeSessionId || undefined}
            taskId={taskId}
            repositoryId={activeSession?.repository_id ?? undefined}
            worktreePath={workspacePath}
            repo={tab.repo}
            enableComments={!!activeSessionId}
            previewKind={previewKind}
            renderedPreview={previewKind === "markdown" && !!tab.renderedPreview}
            onTogglePreview={previewKind === "markdown" ? onTogglePreview : undefined}
            onChange={(newContent) => onFileChange(tab.path, newContent, tab.repo)}
            onSave={() => onFileSave(tab.path, tab.repo)}
            onDelete={() => onFileDelete(tab.path, tab.repo)}
          />
        </FileViewerOptions>
      )}
    </TabsContent>
  );
}
