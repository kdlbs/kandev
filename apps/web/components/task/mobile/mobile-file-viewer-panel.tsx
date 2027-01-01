"use client";

import { FileViewerOptions } from "../file-viewer-options";
import { PluginFilePreview } from "../plugin-file-preview";
import { SymlinkIndicator } from "@/components/shared/symlink-indicator";

import { useCallback, useEffect, useMemo, useState, type ReactNode } from "react";
import { IconEye, IconLoader2 } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { PanelBody, PanelHeaderBarSplit, PanelRoot } from "../panel-primitives";
import { FileViewerContent } from "../file-viewer-content";
import { FileEditorContent } from "../file-editor-content";
import { HtmlPreviewContent } from "../html-preview-content";
import { MarkdownPreviewContent } from "../markdown-preview-content";
import { FileImageViewer } from "../file-image-viewer";
import { FileBinaryViewer } from "../file-binary-viewer";
import { FileTooLargeViewer } from "../file-too-large-viewer";
import { useFileOperations } from "@/hooks/use-file-operations";
import { usesPluginPreview } from "@/lib/plugins/file-viewer-selection";
import { FileViewerDownloadButton } from "../file-viewer-header";
import { getFileCategory, getFilePreviewKind, type FilePreviewKind } from "@/lib/utils/file-types";
import { triggerFileDownload } from "@/lib/utils/file-download";
import { useAppStore } from "@/components/state-provider";
import type { OpenFileTab } from "@/lib/types/backend";
import { getSessionWorkspacePath } from "@/lib/session-workspace-path";
import { usePluginRegistry } from "@/lib/plugins/registry";
import {
  useHtmlPreviewPublisher,
  type HtmlPreviewPublishState,
} from "@/hooks/use-html-preview-publisher";
import {
  ExternalVcsFileLink,
  useExternalVcsFileStatus,
} from "@/components/editors/external-vcs-file-link";
import { useTranslation } from "react-i18next";

type MobileFileViewerPanelProps = {
  file: OpenFileTab;
  sessionId: string | null;
  onClose: () => void;
  initialRenderedPreview?: boolean;
};

const ignoreFileChange = () => {};

function resolveViewerKind(file: OpenFileTab): "image" | "binary" | "text" {
  if (!file.isBinary) return "text";
  return getFileCategory(file.path) === "image" ? "image" : "binary";
}

function MobileTextFileContent({
  file,
  worktreePath,
  sessionId,
  taskId,
  repositoryId,
}: {
  file: OpenFileTab;
  worktreePath?: string;
  sessionId: string | null;
  taskId: string | null;
  repositoryId?: string;
}) {
  if (!sessionId) {
    return (
      <FileViewerContent
        path={file.path}
        repo={file.repo}
        content={file.content}
        sessionId={undefined}
      />
    );
  }

  return (
    <FileEditorContent
      path={file.path}
      content={file.content}
      originalContent={file.originalContent}
      isDirty={false}
      isSaving={false}
      sessionId={sessionId}
      taskId={taskId}
      repositoryId={repositoryId}
      worktreePath={worktreePath}
      repo={file.repo}
      enableComments
      readOnly
      enableLsp={false}
      showToolbar={false}
      onChange={ignoreFileChange}
      onSave={ignoreFileChange}
    />
  );
}

function MobileViewerBody({
  file,
  viewerKind,
  previewKind,
  renderedPreview,
  worktreePath,
  sessionId,
  taskId,
  repositoryId,
  onTogglePreview,
  onRetryHtmlPreview,
  htmlPreview,
}: {
  file: OpenFileTab;
  viewerKind: "image" | "binary" | "text";
  previewKind: FilePreviewKind;
  renderedPreview: boolean;
  worktreePath?: string;
  sessionId: string | null;
  taskId: string | null;
  repositoryId?: string;
  onTogglePreview: () => void;
  onRetryHtmlPreview: () => void;
  htmlPreview: Pick<HtmlPreviewPublishState, "status" | "url" | "error"> & {
    isPublishing: boolean;
  };
}) {
  let viewerContent: ReactNode;
  if (usesPluginPreview(file) && sessionId) {
    viewerContent = <PluginFilePreview path={file.path} repo={file.repo} sessionId={sessionId} />;
  } else if (file.tooLarge) {
    viewerContent = (
      <FileTooLargeViewer
        path={file.path}
        repo={file.repo}
        size={file.tooLarge.size}
        sessionId={sessionId}
        showHeader={false}
      />
    );
  } else if (viewerKind === "image") {
    viewerContent = (
      <FileImageViewer path={file.path} content={file.content} worktreePath={worktreePath} />
    );
  } else if (viewerKind === "binary") {
    viewerContent = <FileBinaryViewer path={file.path} worktreePath={worktreePath} />;
  } else if (renderedPreview && previewKind === "html") {
    viewerContent = (
      <HtmlPreviewContent
        path={file.path}
        worktreePath={worktreePath}
        sessionId={sessionId ?? undefined}
        taskId={taskId}
        repositoryId={repositoryId}
        repositoryName={file.repo}
        showExternalVcsLink={false}
        previewUrl={htmlPreview.url}
        isLoading={htmlPreview.isPublishing}
        error={htmlPreview.error}
        onRetry={onRetryHtmlPreview}
        onTogglePreview={onTogglePreview}
      />
    );
  } else if (renderedPreview && previewKind === "markdown") {
    viewerContent = (
      <MarkdownPreviewContent
        path={file.path}
        content={file.content}
        worktreePath={worktreePath}
        sessionId={sessionId ?? undefined}
        taskId={taskId}
        repositoryId={repositoryId}
        repositoryName={file.repo}
        enableComments={!!sessionId}
        showExternalVcsLink={false}
        onTogglePreview={onTogglePreview}
      />
    );
  } else {
    viewerContent = (
      <FileViewerOptions path={file.path} repo={file.repo} sessionId={sessionId}>
        <MobileTextFileContent
          file={file}
          worktreePath={worktreePath}
          sessionId={sessionId}
          taskId={taskId}
          repositoryId={repositoryId}
        />
      </FileViewerOptions>
    );
  }

  return (
    <div
      className="flex h-full min-h-0 flex-col [&_.cm-scroller]:touch-pan-y [&_.cm-scroller]:overscroll-contain"
      data-testid="mobile-file-viewer-content"
    >
      {viewerContent}
    </div>
  );
}

type MobileFileViewerHeaderProps = {
  file: OpenFileTab;
  sessionId: string | null;
  activeTaskId: string | null;
  repositoryId?: string;
  fileStatus: ReturnType<typeof useExternalVcsFileStatus>;
  viewerKind: "image" | "binary" | "text";
  previewKind: FilePreviewKind;
  renderedPreview: boolean;
  htmlPreview: { isPublishing: boolean };
  onDownload?: () => void;
  onPreviewHtml: () => void;
  onPreviewMarkdown: () => void;
  onClose: () => void;
};

function MobileFileViewerHeader({
  file,
  sessionId,
  activeTaskId,
  repositoryId,
  fileStatus,
  viewerKind,
  previewKind,
  renderedPreview,
  htmlPreview,
  onDownload,
  onPreviewHtml,
  onPreviewMarkdown,
  onClose,
}: MobileFileViewerHeaderProps) {
  const { t } = useTranslation();
  const canPreview = viewerKind === "text" && previewKind !== "none" && !renderedPreview;
  const isHtml = previewKind === "html";
  const handlePreview = isHtml ? onPreviewHtml : onPreviewMarkdown;

  return (
    <PanelHeaderBarSplit
      className="px-2"
      left={
        <div className="flex min-w-0 items-center gap-2">
          <span className="truncate font-mono text-xs">{file.path}</span>
          <SymlinkIndicator isSymlink={!!file.resolvedPath} showLabel />
        </div>
      }
      right={
        <div className="flex items-center gap-1">
          <ExternalVcsFileLink
            filePath={file.path}
            previousPath={fileStatus?.old_path}
            status={fileStatus?.status}
            taskId={activeTaskId}
            sessionId={sessionId}
            repositoryId={file.repo ? undefined : repositoryId}
            repositoryName={file.repo}
            size="touch"
          />
          <FileViewerDownloadButton onDownload={onDownload} />
          {canPreview && (
            <Button
              variant="ghost"
              size="sm"
              className="h-11 w-11 cursor-pointer p-0"
              onClick={handlePreview}
              disabled={isHtml && htmlPreview.isPublishing}
              data-testid={isHtml ? "html-preview-toggle" : "markdown-preview-toggle"}
              aria-label={isHtml ? t("task:openHtmlPreview") : t("task:openMarkdownPreview")}
              title={isHtml ? t("task:htmlPreviewTrustedCode") : undefined}
            >
              {isHtml && htmlPreview.isPublishing ? (
                <IconLoader2 className="h-4 w-4 animate-spin" />
              ) : (
                <IconEye className="h-4 w-4" />
              )}
            </Button>
          )}
          <Button
            variant="ghost"
            size="sm"
            className="min-h-11 min-w-11 cursor-pointer px-2"
            onClick={onClose}
          >
            {t("task:close")}
          </Button>
        </div>
      }
    />
  );
}

export function MobileFileViewerPanel({
  file,
  sessionId,
  onClose,
  initialRenderedPreview = false,
}: MobileFileViewerPanelProps) {
  // Subscribe so a viewer that registers after restoration replaces the too-large screen.
  usePluginRegistry();
  const activeSession = useAppStore((state) =>
    sessionId ? (state.taskSessions.items[sessionId] ?? null) : null,
  );
  const activeTaskId = useAppStore((state) => state.tasks.activeTaskId);
  const worktreePath = getSessionWorkspacePath(activeSession);
  const repositoryId = activeSession?.repository_id ?? undefined;
  const fileStatus = useExternalVcsFileStatus(file.path, sessionId, file.repo);
  const viewerKind = useMemo(() => resolveViewerKind(file), [file]);
  const previewKind = getFilePreviewKind(file.path, !!file.isBinary);
  const htmlPreview = useHtmlPreviewPublisher(sessionId);
  const { downloadFile } = useFileOperations(sessionId);
  const onDownload = () => {
    if (file.tooLarge) void downloadFile(file.path, file.repo);
    else
      triggerFileDownload({
        fileName: file.path,
        content: file.content,
        isBinary: !!file.isBinary,
      });
  };

  const defaultPreview = useAppStore((s) => s.userSettings?.markdownPreviewByDefault ?? true);
  const initialMarkdownPreview =
    (initialRenderedPreview || defaultPreview) && previewKind === "markdown";
  const [renderedPreview, setRenderedPreview] = useState(initialMarkdownPreview);
  const fileIdentity = `${file.repo ?? ""}\u0000${file.path}`;
  const [lastFileIdentity, setLastFileIdentity] = useState(fileIdentity);

  // Restore the initial mode for each file identity, using the saved default
  // or the caller-supplied Preview request.
  // Adjust state during render per React docs recommendation.
  if (lastFileIdentity !== fileIdentity) {
    setLastFileIdentity(fileIdentity);
    setRenderedPreview(initialMarkdownPreview);
  }

  useEffect(() => {
    htmlPreview.reset();
  }, [fileIdentity, htmlPreview.reset]);

  const publishCurrentHtmlPreview = useCallback(() => {
    setRenderedPreview(true);
    void htmlPreview.publish({ path: file.path, repo: file.repo, content: file.content });
  }, [file.content, file.path, file.repo, htmlPreview.publish]);

  return (
    <PanelRoot data-testid="mobile-file-viewer-panel">
      <MobileFileViewerHeader
        file={file}
        sessionId={sessionId}
        activeTaskId={activeTaskId}
        repositoryId={repositoryId}
        fileStatus={fileStatus}
        viewerKind={viewerKind}
        previewKind={previewKind}
        renderedPreview={renderedPreview}
        htmlPreview={htmlPreview}
        onDownload={usesPluginPreview(file) ? undefined : onDownload}
        onPreviewHtml={publishCurrentHtmlPreview}
        onPreviewMarkdown={() => setRenderedPreview(true)}
        onClose={onClose}
      />
      <PanelBody padding={false} scroll={false} className="overflow-hidden">
        <MobileViewerBody
          file={file}
          viewerKind={viewerKind}
          previewKind={previewKind}
          renderedPreview={renderedPreview}
          worktreePath={worktreePath}
          sessionId={sessionId}
          taskId={activeTaskId}
          repositoryId={repositoryId}
          onTogglePreview={() => setRenderedPreview((current) => !current)}
          onRetryHtmlPreview={publishCurrentHtmlPreview}
          htmlPreview={htmlPreview}
        />
      </PanelBody>
    </PanelRoot>
  );
}
