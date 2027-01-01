"use client";

import { useRef } from "react";
import { useTranslation } from "react-i18next";
import {
  IconArrowBackUp,
  IconDots,
  IconGitFork,
  IconLoader2,
  IconMinus,
  IconPencil,
  IconPlus,
  IconCopy,
} from "@tabler/icons-react";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@kandev/ui/dropdown-menu";
import { FileIcon } from "@/components/ui/file-icon";
import { FileStatusIcon } from "@/components/shared/file-status-icon";
import { SymlinkIndicator } from "@/components/shared/symlink-indicator";
import { LineStat } from "@/components/diff-stat";
import type { FileRowContentProps } from "./changes-panel-file-row";
import {
  ChangesPanelFileFolder,
  ChangesPanelFileName,
  EmbeddedRepositoryIndicator,
  embeddedRepositoryHelp,
  isEmbeddedRepositoryFile,
} from "./changes-panel-file-name";

export function TouchFileRowContent(props: FileRowContentProps) {
  const { file, treeMode, indentPx, isPending, folder, name, readOnly } = props;
  const { t } = useTranslation();
  const embeddedRepository = !readOnly && isEmbeddedRepositoryFile(file);

  return (
    <>
      <button
        type="button"
        title={file.path}
        aria-label={readOnly ? file.path : undefined}
        className="flex min-h-11 min-w-0 flex-1 items-center gap-2 text-left cursor-pointer"
        style={indentPx ? { paddingLeft: Math.min(indentPx, 24) } : undefined}
      >
        {isPending ? (
          <IconLoader2 className="size-3.5 shrink-0 animate-spin text-muted-foreground" />
        ) : (
          <FileIcon fileName={name} className="size-3.5 shrink-0" />
        )}
        <span className="flex min-w-0 flex-1 flex-wrap items-baseline gap-x-2">
          {embeddedRepository ? (
            <span className="inline-flex min-w-0 max-w-full items-center gap-1">
              <EmbeddedRepositoryIndicator
                label={t("task:embeddedRepository")}
                className="self-center"
              />
              <ChangesPanelFileName name={name} touchMode />
            </span>
          ) : (
            <ChangesPanelFileName name={name} touchMode />
          )}
          {!treeMode && folder ? (
            <span className="flex basis-full min-w-0 items-center gap-2 text-[11px] leading-4 text-muted-foreground">
              <ChangesPanelFileFolder folder={folder} touchMode />
              <FileRowMetadata file={file} />
            </span>
          ) : (
            <FileRowMetadata file={file} />
          )}
        </span>
      </button>
      {!readOnly && <TouchFileRowActions {...props} />}
    </>
  );
}

function FileRowMetadata({ file }: Pick<FileRowContentProps, "file">) {
  return (
    <span className="inline-flex shrink-0 items-center gap-2 text-[11px] leading-4 text-muted-foreground">
      <LineStat added={file.plus} removed={file.minus} className="shrink-0 text-[10px] gap-1" />
      <FileStatusIcon status={file.status} oldPath={file.oldPath} />
      <SymlinkIndicator isSymlink={file.isSymlink} />
    </span>
  );
}

function TouchFileRowActions({
  file,
  isPending,
  onCopyPath,
  onStage,
  onUnstage,
  onEditFile,
  onDiscard,
}: Pick<
  FileRowContentProps,
  "file" | "isPending" | "onCopyPath" | "onStage" | "onUnstage" | "onEditFile" | "onDiscard"
>) {
  const { t } = useTranslation();
  const triggerRef = useRef<HTMLButtonElement>(null);
  const StageIcon = file.staged ? IconMinus : IconPlus;
  const embeddedRepository = isEmbeddedRepositoryFile(file);
  const repositoryHelp = embeddedRepositoryHelp(t, file.repositoryName);
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <button
          ref={triggerRef}
          type="button"
          aria-label={t("common:showMoreActions")}
          className="flex size-11 shrink-0 items-center justify-center rounded-md text-muted-foreground hover:bg-muted hover:text-foreground cursor-pointer"
          onClick={(event) => event.stopPropagation()}
        >
          <IconDots className="size-4" />
        </button>
      </DropdownMenuTrigger>
      <DropdownMenuContent
        align="end"
        className="w-72 max-w-[calc(100vw-1rem)]"
        onClick={(event) => event.stopPropagation()}
      >
        <DropdownMenuLabel className="whitespace-normal [overflow-wrap:anywhere] text-xs font-normal text-muted-foreground">
          <span className="block">{file.path}</span>
          {embeddedRepository && (
            <span className="mt-1.5 block">
              <span className="flex items-center gap-1 font-medium text-foreground">
                <IconGitFork aria-hidden="true" className="size-3 shrink-0" />
                {t("task:embeddedRepository")}
              </span>
              <span className="mt-0.5 block">{repositoryHelp}</span>
            </span>
          )}
        </DropdownMenuLabel>
        <DropdownMenuSeparator />
        <DropdownMenuItem className="min-h-11 cursor-pointer" onSelect={onCopyPath}>
          <IconCopy />
          {t("task:copyPath")}
        </DropdownMenuItem>
        <DropdownMenuItem
          className="min-h-11 cursor-pointer"
          disabled={isPending}
          onSelect={() => (file.staged ? onUnstage : onStage)(file.path, file.repositoryName)}
        >
          {isPending ? <IconLoader2 className="animate-spin" /> : <StageIcon />}
          {t(file.staged ? "task:unstageFile" : "task:stageFile")}
        </DropdownMenuItem>
        <DropdownMenuItem
          className="min-h-11 cursor-pointer"
          onSelect={() => onEditFile(file.path, file.repositoryName)}
        >
          <IconPencil />
          {t("common:edit")}
        </DropdownMenuItem>
        <DropdownMenuSeparator />
        <DropdownMenuItem
          variant="destructive"
          className="min-h-11 cursor-pointer"
          onSelect={() =>
            onDiscard(file.path, file.repositoryName, triggerRef.current ?? undefined)
          }
        >
          <IconArrowBackUp />
          {t("task:discardChanges2")}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
