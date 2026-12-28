"use client";

import { IconLoader2 } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import { FileIcon } from "@/components/ui/file-icon";
import { cn } from "@/lib/utils";
import { splitChangesFilePath } from "./changes-file-tree-model";
import type { ChangesIgnoredItem } from "./changes-ignored-model";
import { TreeDirRow } from "./changes-panel-tree";

type IgnoredRowProps = {
  item: ChangesIgnoredItem;
  displayName: string;
  depth: number;
  baseIndentPx: number;
  touchMode: boolean;
};

export function IgnoredDirectoryRow({
  item,
  displayName,
  depth,
  baseIndentPx,
  touchMode,
  onToggle,
}: IgnoredRowProps & { onToggle: (item: ChangesIgnoredItem) => void }) {
  const { t } = useTranslation();
  return (
    <TreeDirRow
      row={{
        node: { name: displayName, path: item.path, isDir: true },
        chainRoot: { name: displayName, path: item.path, isDir: true },
        displayName,
        path: item.path,
        depth,
        isExpanded: item.expanded,
        isDir: true,
      }}
      baseIndentPx={baseIndentPx}
      touchMode={touchMode}
      testId={`ignored-dir-${item.path.replace(/[/\\]/g, "-")}`}
      muted
      onToggle={() => onToggle(item)}
      trailing={
        <>
          <span className="sr-only">, {t("task:gitIgnored")}</span>
          {item.status === "loading" && (
            <IconLoader2 className="size-3 shrink-0 animate-spin" aria-hidden />
          )}
          {item.status === "error" && (
            <span role="alert" className="ml-1 shrink-0 text-destructive">
              {t("task:ignoredFolderLoadFailed")}
            </span>
          )}
        </>
      }
    />
  );
}

export function IgnoredFileRow({
  item,
  displayName,
  depth,
  baseIndentPx,
  touchMode,
  onOpen,
}: IgnoredRowProps & { onOpen: (path: string, repo?: string) => void }) {
  const { t } = useTranslation();
  const indentPx = baseIndentPx + depth * 12;
  return (
    <button
      type="button"
      className={cn(
        "flex min-h-7 w-full items-center gap-2 rounded-md px-1 text-left text-sm text-muted-foreground/60 hover:bg-muted/60 cursor-pointer",
        touchMode && "min-h-11",
      )}
      style={{ paddingLeft: 4 + (touchMode ? Math.min(indentPx, 24) : indentPx) }}
      title={item.path}
      data-testid={`ignored-file-${item.path.replace(/[/\\]/g, "-")}`}
      data-changes-row-focus
      onClick={() => onOpen(item.path, item.repositoryName || undefined)}
    >
      <FileIcon
        fileName={splitChangesFilePath(item.path).name}
        className="size-3.5 shrink-0 opacity-60"
      />
      <span className={cn("min-w-0 truncate", touchMode && "text-xs")}>{displayName}</span>
      <span className="sr-only">, {t("task:gitIgnored")}</span>
    </button>
  );
}
