"use client";

import { memo, useState } from "react";
import { IconCheck, IconCopy, IconExternalLink } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import { useOpenFileAtLine } from "@/hooks/use-file-editors";
import { copyToClipboard } from "@/lib/utils/copy-to-clipboard";
import { workspaceRelativeFilePath } from "@/lib/workspace-file-path";
import { displayToolPath } from "./tool-file-path-display";

type ToolFileActionButtonProps = {
  filePath: string;
  worktreePath?: string;
  onOpenFile?: (path: string) => void;
  startLine?: number;
  sessionId?: string;
};

const ACTION_CLASS =
  "inline-flex shrink-0 cursor-pointer items-center gap-1 rounded px-1.5 text-xs text-muted-foreground transition-colors hover:bg-muted hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring min-h-7 max-md:min-h-11 [@media(pointer:coarse)]:min-h-11";

export const ToolFileActionButton = memo(function ToolFileActionButton({
  filePath,
  worktreePath,
  onOpenFile,
  startLine,
  sessionId,
}: ToolFileActionButtonProps) {
  const { t } = useTranslation();
  const [copied, setCopied] = useState(false);
  const handleOpenFile = useOpenFileAtLine(onOpenFile, startLine, worktreePath, sessionId);
  const displayPath = displayToolPath(filePath, worktreePath);
  const contained = workspaceRelativeFilePath(filePath, worktreePath) !== null;

  const handleCopyPath = (event: React.MouseEvent) => {
    event.stopPropagation();
    void copyToClipboard(filePath).then((success) => {
      if (!success) return;
      setCopied(true);
      setTimeout(() => setCopied(false), 1500);
    });
  };

  if (contained && onOpenFile) {
    return (
      <button
        type="button"
        title={t("task:openFile")}
        aria-label={`${t("task:openFile")}: ${displayPath}`}
        onClick={(event) => {
          event.stopPropagation();
          handleOpenFile(filePath);
        }}
        className={ACTION_CLASS}
      >
        <IconExternalLink aria-hidden className="h-3.5 w-3.5" />
        <span>{t("task:toolFileOpen")}</span>
      </button>
    );
  }
  if (!contained) {
    return (
      <button
        type="button"
        title={copied ? t("task:copied") : t("task:copyPath")}
        aria-label={`${t("task:copyPath")}: ${displayPath}`}
        onClick={handleCopyPath}
        className={ACTION_CLASS}
      >
        {copied ? (
          <IconCheck aria-hidden className="h-3.5 w-3.5 text-green-500" />
        ) : (
          <IconCopy aria-hidden className="h-3.5 w-3.5" />
        )}
        <span>{copied ? t("task:copied2") : t("task:copyPath")}</span>
      </button>
    );
  }
  return null;
});
