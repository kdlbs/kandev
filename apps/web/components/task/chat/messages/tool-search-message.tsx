"use client";

import { memo } from "react";
import { IconCheck, IconFileSearch, IconSearch, IconX } from "@tabler/icons-react";
import { GridSpinner } from "@/components/grid-spinner";
import { FilePathButton } from "./file-path-button";
import type { Message } from "@/lib/types/http";
import { ExpandableRow } from "./expandable-row";
import { useExpandState } from "./use-expand-state";
import { normalizeToolCallStatus } from "@/lib/utils/tool-call-status";
import { displayToolPath } from "./tool-file-path-display";
import { useTranslation } from "react-i18next";
import type { TFunction } from "i18next";

type CodeSearchOutput = {
  files?: string[];
  file_count?: number;
  truncated?: boolean;
};

type CodeSearchPayload = {
  query?: string;
  pattern?: string;
  path?: string;
  glob?: string;
  output?: CodeSearchOutput;
};

type ToolSearchMetadata = {
  tool_call_id?: string;
  title?: string;
  status?: string;
  normalized?: { code_search?: CodeSearchPayload };
};

type ToolSearchMessageProps = {
  comment: Message;
  worktreePath?: string;
  onOpenFile?: (path: string) => void;
};

function SearchStatusIcon({ status }: { status: string | undefined }) {
  if (status === "complete") return <IconCheck className="h-3.5 w-3.5 text-green-500" />;
  if (status === "error") return <IconX className="h-3.5 w-3.5 text-red-500" />;
  if (status === "running") return <GridSpinner className="text-muted-foreground" />;
  return null;
}

function getSearchSummary(t: TFunction, searchOutput: CodeSearchOutput | undefined): string {
  if (searchOutput?.files && searchOutput.files.length > 0) {
    const count = searchOutput.file_count || searchOutput.files.length;
    return t("task:foundFiles", { count });
  }
  return t("task:toolSearching");
}

type SearchResultsProps = {
  files: string[];
  worktreePath: string | undefined;
  onOpenFile: ((path: string) => void) | undefined;
  truncated: boolean | undefined;
};

function SearchResultFiles({ files, worktreePath, onOpenFile, truncated }: SearchResultsProps) {
  const { t } = useTranslation();
  return (
    <div className="rounded-md border border-border/50 overflow-hidden bg-muted/20">
      <div className="text-xs space-y-0.5 max-h-[200px] overflow-y-auto p-1">
        {files.map((file) => (
          <FilePathButton
            key={file}
            filePath={file}
            worktreePath={worktreePath}
            onOpenFile={onOpenFile}
            variant="list-item"
          />
        ))}
        {truncated && (
          <div className="text-amber-500/80 mt-1 px-2">{t("task:andMoreFilesTruncated")}</div>
        )}
      </div>
    </div>
  );
}

function trimmed(value: string | undefined): string {
  return value?.trim() ?? "";
}

function searchQueryOf(query: string, glob: string, legacyPattern: string): string {
  if (query) return query;
  return glob ? "" : legacyPattern;
}

function parseSearchMetadata(comment: Message) {
  const metadata = comment.metadata as ToolSearchMetadata | undefined;
  const status = normalizeToolCallStatus(metadata?.status);
  const codeSearch = metadata?.normalized?.code_search;
  const searchOutput = codeSearch?.output;
  const searchPath = trimmed(codeSearch?.path);
  const authQuery = trimmed(codeSearch?.query);
  const glob = trimmed(codeSearch?.glob);
  const legacyPattern = trimmed(codeSearch?.pattern);
  const searchQuery = searchQueryOf(authQuery, glob, legacyPattern);
  const hasOutput = Boolean(searchOutput?.files && searchOutput.files.length > 0);
  const fallbackTitle = metadata?.title || comment.content;
  return { status, searchOutput, searchPath, searchQuery, glob, hasOutput, fallbackTitle };
}

function searchActionText(t: TFunction, query: string, glob: string): string {
  if (query) return t("task:toolSearchQuery", { query });
  if (glob) return t("task:toolFindGlob", { glob });
  return t("task:toolActionSearch");
}

function SearchScopeText({
  t,
  searchQuery,
  glob,
  searchPath,
  worktreePath,
  fallbackTitle,
}: {
  t: TFunction;
  searchQuery: string;
  glob: string;
  searchPath: string;
  worktreePath?: string;
  fallbackTitle: string;
}) {
  const pathDisplay = displayToolPath(searchPath, worktreePath);
  return (
    <>
      {glob && !searchQuery && (
        <IconFileSearch aria-hidden className="h-4 w-4 shrink-0 text-muted-foreground" />
      )}
      <span className="inline-flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1 font-mono text-xs text-muted-foreground">
        <span className="wrap-anywhere">{searchActionText(t, searchQuery, glob)}</span>
        {searchPath !== "" && (
          <span className="inline-flex min-w-0 flex-wrap items-baseline gap-1 wrap-anywhere">
            <span>{t("task:toolSearchIn")}</span>
            <span title={searchPath} className="wrap-anywhere">
              {pathDisplay}
            </span>
          </span>
        )}
        {searchQuery !== "" && glob !== "" && (
          <span className="wrap-anywhere">{t("task:toolGlobFilter", { glob })}</span>
        )}
        {!searchQuery && !glob && fallbackTitle && (
          <span className="wrap-anywhere">{fallbackTitle}</span>
        )}
      </span>
    </>
  );
}

function SearchStatusText({ t, status }: { t: TFunction; status: string | undefined }) {
  return (
    <>
      {status !== "complete" && <SearchStatusIcon status={status} />}
      {status === "error" && (
        <span className="text-xs text-red-500">{t("task:turnChangesStatus_failed")}</span>
      )}
      {status === "cancelled" && (
        <span className="text-xs text-muted-foreground">{t("task:cancelled")}</span>
      )}
    </>
  );
}

function SearchHeaderSummary({
  t,
  status,
  searchQuery,
  glob,
  searchPath,
  worktreePath,
  searchOutput,
  fallbackTitle,
}: {
  t: TFunction;
  status: string | undefined;
  searchQuery: string;
  glob: string;
  searchPath: string;
  worktreePath?: string;
  searchOutput: CodeSearchOutput | undefined;
  fallbackTitle: string;
}) {
  const showUnavailable = !searchQuery && status === "complete" && !searchOutput?.files?.length;
  return (
    <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1 text-xs">
      <SearchScopeText
        t={t}
        searchQuery={searchQuery}
        glob={glob}
        searchPath={searchPath}
        worktreePath={worktreePath}
        fallbackTitle={fallbackTitle}
      />
      <span className="inline-flex items-center gap-1.5 shrink-0">
        <span className="font-mono text-xs text-muted-foreground">
          {getSearchSummary(t, searchOutput)}
        </span>
        {showUnavailable && (
          <span className="text-xs text-muted-foreground">
            {t("task:toolFileDetailsUnavailable")}
          </span>
        )}
      </span>
      <SearchStatusText t={t} status={status} />
    </div>
  );
}

export const ToolSearchMessage = memo(function ToolSearchMessage({
  comment,
  worktreePath,
  onOpenFile,
}: ToolSearchMessageProps) {
  const { t } = useTranslation();
  const { status, searchOutput, searchPath, searchQuery, glob, hasOutput, fallbackTitle } =
    parseSearchMetadata(comment);
  const autoExpanded = status === "running";
  const { isExpanded, handleToggle } = useExpandState(status, autoExpanded);

  return (
    <ExpandableRow
      icon={<IconSearch className="h-4 w-4 text-muted-foreground" />}
      header={
        <SearchHeaderSummary
          t={t}
          status={status}
          searchQuery={searchQuery}
          glob={glob}
          searchPath={searchPath}
          worktreePath={worktreePath}
          searchOutput={searchOutput}
          fallbackTitle={fallbackTitle}
        />
      }
      hasExpandableContent={hasOutput}
      isExpanded={isExpanded}
      onToggle={handleToggle}
    >
      {searchOutput?.files && (
        <SearchResultFiles
          files={searchOutput.files}
          worktreePath={worktreePath}
          onOpenFile={onOpenFile}
          truncated={searchOutput.truncated}
        />
      )}
    </ExpandableRow>
  );
});
