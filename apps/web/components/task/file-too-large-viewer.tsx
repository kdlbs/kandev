"use client";

import type { ReactNode } from "react";
import { IconDownload, IconFileOff } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { useFileOperations } from "@/hooks/use-file-operations";
import { formatBytes } from "@/lib/utils/format-bytes";
import {
  FileViewerDownloadButton,
  FileViewerExternalLink,
  FileViewerHeader,
} from "./file-viewer-header";
import { PanelBody, PanelRoot } from "./panel-primitives";

type FileTooLargeViewerProps = {
  path: string;
  repo?: string;
  size: number;
  sessionId: string | null;
  worktreePath?: string;
  headerActions?: ReactNode;
  /** The phone viewer supplies its own header. */
  showHeader?: boolean;
};

export function FileTooLargeViewer({
  path,
  repo,
  size,
  sessionId,
  worktreePath,
  headerActions,
  showHeader = true,
}: FileTooLargeViewerProps) {
  const { t } = useTranslation();
  const { downloadFile } = useFileOperations(sessionId);
  const onDownload = () => void downloadFile(path, repo);
  return (
    <div className="flex h-full flex-col" data-testid="file-too-large">
      {showHeader && (
        <FileViewerHeader
          path={path}
          worktreePath={worktreePath}
          actions={
            <>
              {headerActions}
              <FileViewerDownloadButton onDownload={onDownload} />
            </>
          }
        />
      )}
      <div className="flex flex-1 flex-col items-center justify-center gap-3 p-4 text-center text-muted-foreground">
        <IconFileOff size={48} strokeWidth={1.2} />
        <div className="text-sm font-medium">{t("task:fileTooLargeToOpen")}</div>
        <div className="text-xs">{formatBytes(size)}</div>
        <Button
          variant="outline"
          className="cursor-pointer max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
          onClick={onDownload}
        >
          <IconDownload className="h-4 w-4" />
          {t("task:download")}
        </Button>
      </div>
    </div>
  );
}

/** The too-large screen as a dockview panel. */
export function TooLargeFilePanel({
  path,
  size,
  worktreePath,
  sessionId,
  taskId,
  repositoryId,
  repositoryName,
}: {
  path: string;
  size: number;
  worktreePath?: string;
  sessionId: string | null;
  taskId: string | null;
  repositoryId?: string;
  repositoryName?: string;
}) {
  return (
    <PanelRoot>
      <PanelBody padding={false} scroll={false}>
        <FileTooLargeViewer
          path={path}
          repo={repositoryName}
          size={size}
          sessionId={sessionId}
          worktreePath={worktreePath}
          headerActions={
            <FileViewerExternalLink
              path={path}
              sessionId={sessionId}
              taskId={taskId}
              repositoryId={repositoryId}
              repositoryName={repositoryName}
            />
          }
        />
      </PanelBody>
    </PanelRoot>
  );
}
