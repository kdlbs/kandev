"use client";

import { CompactHistory } from "./activity-disclosure";
import { FileIcon } from "@/components/ui/file-icon";
import { memo, useContext } from "react";
import { IconCheck, IconX, IconFileCode2 } from "@tabler/icons-react";
import { GridSpinner } from "@/components/grid-spinner";
import { FilePathButton } from "./file-path-button";
import type { Message } from "@/lib/types/http";
import { ExpandableRow } from "./expandable-row";
import { useExpandState } from "./use-expand-state";
import { useOpenFileAtLine } from "@/hooks/use-file-editors";
import { splitReadFiles, type ReadFileRef } from "@/lib/read-selector";
import { normalizeToolCallStatus } from "@/lib/utils/tool-call-status";
import { transformPathsInText } from "@/lib/utils";
import { useTranslation } from "react-i18next";
import type { TFunction } from "i18next";

type ReadFileOutput = {
  content?: string;
  line_count?: number;
  truncated?: boolean;
  language?: string;
};

type ReadFilePayload = {
  file_path?: string;
  offset?: number;
  limit?: number;
  output?: ReadFileOutput;
};

type ToolReadMetadata = {
  tool_call_id?: string;
  title?: string;
  status?: "pending" | "running" | "complete" | "error";
  normalized?: { read_file?: ReadFilePayload };
};

type ToolReadMessageProps = {
  comment: Message;
  worktreePath?: string;
  sessionId?: string;
  onOpenFile?: (path: string) => void;
};

// ReadStatusIcon renders the status glyph (complete/error/running) for a read card.
function ReadStatusIcon({ status }: { status: string | undefined }) {
  if (status === "complete") return <IconCheck className="h-3.5 w-3.5 text-green-500" />;
  if (status === "error") return <IconX className="h-3.5 w-3.5 text-red-500" />;
  if (status === "running") return <GridSpinner className="text-muted-foreground" />;
  return null;
}

// getReadSummary returns the short "Read N lines" header label for the card.
function getReadSummary(t: TFunction, lineCount: number | undefined): string {
  if (lineCount) return t("task:readLines", { count: lineCount });
  return t("task:read");
}

// formatLineRange renders the range the agent read (carried separately from
// the file path so the link stays openable). offset is the 1-based start line;
// limit is the line count (0 when open-ended / a single anchor).
function formatLineRange(offset: number | undefined, limit: number | undefined): string {
  if (!offset || offset <= 0) return "";
  if (limit && limit > 0) return `:${offset}-${offset + limit - 1}`;
  return `:${offset}`;
}

// parseReadMetadata pulls the read status, file path, line range, and output
// out of a tool_read message's normalized metadata for rendering.
function parseReadMetadata(comment: Message) {
  const metadata = comment.metadata as ToolReadMetadata | undefined;
  const status = normalizeToolCallStatus(metadata?.status);
  const readFile = metadata?.normalized?.read_file;
  const readOutput = readFile?.output;
  const filePath = readFile?.file_path;
  const offset = readFile?.offset;
  const limit = readFile?.limit;
  const hasOutput = !!readOutput?.content;
  const isSuccess = status === "complete";
  const fallbackTitle = metadata?.title || comment.content;
  return { status, readOutput, filePath, offset, limit, hasOutput, isSuccess, fallbackTitle };
}

// ReadFileLink renders one openable file link plus its line-range badge. Used
// for each file when a single read references several comma-joined files; the
// per-file startLine drives the scroll-to-line on open.
function ReadFileLink({
  file,
  worktreePath,
  sessionId,
  onOpenFile,
}: {
  file: ReadFileRef;
  worktreePath?: string;
  sessionId?: string;
  onOpenFile?: (path: string) => void;
}) {
  const handleOpenFile = useOpenFileAtLine(onOpenFile, file.startLine, worktreePath, sessionId);
  const lineRange = formatLineRange(file.startLine, file.lineCount);
  return (
    <span className="inline-flex items-baseline min-w-0 max-w-full">
      <FilePathButton
        filePath={file.path}
        worktreePath={worktreePath}
        onOpenFile={onOpenFile ? handleOpenFile : undefined}
      />
      {lineRange && (
        <span className="font-mono text-xs text-muted-foreground/70 shrink-0">{lineRange}</span>
      )}
    </span>
  );
}

// resolveReadFiles merges the selector range into the single-file fallback.
function resolveReadFiles(filePath: string | undefined, offset?: number, limit?: number) {
  const files = filePath ? splitReadFiles(filePath) : [];
  if (files.length !== 1) return files;
  const first = files[0];
  return [
    {
      path: first.path,
      startLine: first.startLine || offset || 0,
      lineCount: first.lineCount || limit || 0,
    },
  ];
}

function ReadStatusSummary({
  t,
  status,
  lineCount,
  isSuccess,
  truncated,
}: {
  t: TFunction;
  status: string | undefined;
  lineCount: number | undefined;
  isSuccess: boolean;
  truncated: boolean | undefined;
}) {
  const showFailure = status === "error";
  const showCancelled = status === "cancelled";
  return (
    <span className="inline-flex items-center gap-1.5 shrink-0 whitespace-nowrap">
      <span className="font-mono text-xs text-muted-foreground">
        {getReadSummary(t, lineCount)}
      </span>
      {!isSuccess && <ReadStatusIcon status={status} />}
      {showFailure && (
        <span className="text-xs text-red-500">{t("task:turnChangesStatus_failed")}</span>
      )}
      {showCancelled && (
        <span className="text-xs text-muted-foreground">{t("task:cancelled")}</span>
      )}
      {truncated && (
        <span className="text-xs text-amber-500/80 shrink-0">{t("task:truncatedParen")}</span>
      )}
    </span>
  );
}

function ReadTargetLinks({
  filePath,
  fallbackTitle,
  resolvedFiles,
  worktreePath,
  sessionId,
  onOpenFile,
}: {
  filePath: string | undefined;
  fallbackTitle: string;
  resolvedFiles: ReadFileRef[];
  worktreePath?: string;
  sessionId?: string;
  onOpenFile?: (path: string) => void;
}) {
  if (!filePath) {
    if (!fallbackTitle) return null;
    return (
      <span className="font-mono text-xs text-muted-foreground wrap-anywhere">
        {transformPathsInText(fallbackTitle, worktreePath)}
      </span>
    );
  }
  return (
    <span className="inline-flex flex-wrap items-baseline gap-x-1 min-w-0 max-w-full">
      {resolvedFiles.map((file, idx) => (
        <span key={`${file.path}-${idx}`} className="inline-flex items-baseline min-w-0 max-w-full">
          <ReadFileLink
            file={file}
            worktreePath={worktreePath}
            sessionId={sessionId}
            onOpenFile={onOpenFile}
          />
          {idx < resolvedFiles.length - 1 && <span className="text-muted-foreground/50">,</span>}
        </span>
      ))}
    </span>
  );
}

// ToolReadMessage renders a read tool call: the file link, line-range badge, and
// the (expandable) read output.
export const ToolReadMessage = memo(function ToolReadMessage({
  comment,
  worktreePath,
  sessionId,
  onOpenFile,
}: ToolReadMessageProps) {
  const { t } = useTranslation();
  const { status, readOutput, filePath, offset, limit, hasOutput, isSuccess, fallbackTitle } =
    parseReadMetadata(comment);
  const compact = useContext(CompactHistory);
  const autoExpanded = status === "running";
  const { isExpanded, handleToggle } = useExpandState(status, autoExpanded);
  // splitReadFiles also handles legacy/raw reads whose selector is glued to the path.
  const resolvedFiles = resolveReadFiles(filePath, offset, limit);

  return (
    <ExpandableRow
      icon={
        compact && resolvedFiles.length === 1 ? (
          <FileIcon filePath={resolvedFiles[0].path} className="size-4" />
        ) : (
          <IconFileCode2 className="h-4 w-4 text-muted-foreground" />
        )
      }
      header={
        <div className="flex flex-wrap items-center gap-2 text-xs min-w-0">
          {(!compact || !isSuccess || !resolvedFiles.length || readOutput?.truncated) && (
            <ReadStatusSummary
              t={t}
              status={status}
              lineCount={readOutput?.line_count}
              isSuccess={isSuccess}
              truncated={readOutput?.truncated}
            />
          )}
          <ReadTargetLinks
            filePath={filePath}
            fallbackTitle={fallbackTitle}
            resolvedFiles={resolvedFiles}
            worktreePath={worktreePath}
            sessionId={sessionId}
            onOpenFile={onOpenFile}
          />
        </div>
      }
      hasExpandableContent={hasOutput}
      isExpanded={isExpanded}
      onToggle={handleToggle}
    >
      {readOutput?.content && (
        <div className="relative rounded-md border border-border/50 overflow-hidden bg-muted/20">
          <pre className="text-xs p-3 overflow-x-auto max-h-[200px] overflow-y-auto">
            <code>{readOutput.content}</code>
          </pre>
        </div>
      )}
    </ExpandableRow>
  );
});
