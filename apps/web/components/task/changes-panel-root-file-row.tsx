"use client";

import { useRef, useState, type RefObject } from "react";
import { IconCopy, IconDots, IconTrash } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@kandev/ui/dropdown-menu";
import { FileIcon } from "@/components/ui/file-icon";
import type { WorkspaceRootFilesResponse } from "@/lib/types/workspace-files";
import { cn } from "@/lib/utils";
import { formatBytes } from "@/lib/utils/format-bytes";
import { splitChangesFilePath } from "./changes-file-tree-model";
import type { RootFileDeleteRequest } from "./changes-panel-delete-root-file";
import { ChangesPanelFileFolder, ChangesPanelFileName } from "./changes-panel-file-name";
import {
  rootFileActions,
  RootMenuActionItems,
  useRootMenuSelection,
  useRootMenuTarget,
  type RootFileMenuAction,
  type RootPathCopy,
} from "./changes-panel-root-file-menu";

export type RootFile = WorkspaceRootFilesResponse["files"][number];

export type RootFileHandlers = {
  paths: RootPathCopy;
  onOpen: (path: string) => void;
  onDownload: (path: string) => void;
  onMove?: (path: string) => void;
  onDelete: (request: RootFileDeleteRequest) => void;
};

const MAX_TOUCH_INDENT_PX = 24;
const MAX_DESKTOP_INDENT_PX = 96;

export function WorkspaceRootFileRow({
  file,
  treeMode,
  touchMode,
  indentPx,
  handlers,
}: {
  file: RootFile;
  treeMode: boolean;
  touchMode: boolean;
  indentPx: number;
  handlers: RootFileHandlers;
}) {
  const { t } = useTranslation();
  const { path } = file;
  const { onMove } = handlers;
  const rowRef = useRef<HTMLLIElement>(null);
  const openRef = useRef<HTMLButtonElement>(null);
  const requestDelete = () =>
    handlers.onDelete({ path, anchorRef: rowRef, focusReturnRef: openRef });
  const getActions = () =>
    rootFileActions(
      path,
      {
        paths: handlers.paths,
        onOpen: () => handlers.onOpen(path),
        onDownload: () => handlers.onDownload(path),
        onMove: onMove && (() => onMove(path)),
        onDelete: requestDelete,
      },
      t,
    );

  const menuTarget = useRootMenuTarget(getActions);

  return (
    <li
      ref={rowRef}
      {...menuTarget}
      className={cn(
        "group relative flex min-w-0 items-center rounded-md px-1 text-sm hover:bg-muted/60 data-[state=open]:bg-muted/60",
        touchMode ? "gap-1" : "-mx-1 border border-transparent py-0.5",
      )}
      data-testid={`workspace-root-file-row-${path.replaceAll("/", "-")}`}
    >
      <RootFileOpenButton
        buttonRef={openRef}
        file={file}
        treeMode={treeMode}
        touchMode={touchMode}
        indentPx={Math.min(indentPx, touchMode ? MAX_TOUCH_INDENT_PX : MAX_DESKTOP_INDENT_PX)}
        onOpen={() => handlers.onOpen(path)}
      />
      {touchMode ? (
        <RootFileOverflow getActions={getActions} touchMode />
      ) : (
        <div className="absolute inset-y-0 right-1 flex items-center gap-1 opacity-0 transition-opacity group-hover:opacity-100 group-focus-within:opacity-100 has-[[data-state=open]]:opacity-100">
          <HoverAction label={t("task:copyPath")} onClick={() => handlers.paths.copy(path)}>
            <IconCopy className="size-3.5" />
          </HoverAction>
          <HoverAction label={t("task:delete")} onClick={requestDelete}>
            <IconTrash className="size-3.5" />
          </HoverAction>
          <RootFileOverflow getActions={getActions} touchMode={false} />
        </div>
      )}
    </li>
  );
}

function RootFileOpenButton({
  buttonRef,
  file,
  treeMode,
  touchMode,
  indentPx,
  onOpen,
}: {
  buttonRef: RefObject<HTMLButtonElement | null>;
  file: RootFile;
  treeMode: boolean;
  touchMode: boolean;
  indentPx: number;
  onOpen: () => void;
}) {
  const { folder, name } = splitChangesFilePath(file.path);
  const showFolder = !treeMode && Boolean(folder);
  return (
    <button
      ref={buttonRef}
      type="button"
      aria-label={file.path}
      title={file.path}
      className={cn(
        "flex min-w-0 flex-1 items-center gap-2 text-left cursor-pointer",
        touchMode && "min-h-11",
      )}
      style={indentPx ? { paddingLeft: indentPx } : undefined}
      onClick={onOpen}
    >
      <FileIcon fileName={name} className={cn("shrink-0", touchMode ? "size-3.5" : "size-4")} />
      {touchMode ? (
        <span className="flex min-w-0 flex-1 flex-col gap-0.5">
          <ChangesPanelFileName name={name} touchMode />
          {showFolder && (
            <span className="flex min-w-0 text-[11px] leading-4 text-muted-foreground">
              <ChangesPanelFileFolder folder={folder} touchMode />
            </span>
          )}
        </span>
      ) : (
        <span className="flex min-w-0 flex-1 text-xs text-foreground">
          {showFolder && <ChangesPanelFileFolder folder={folder} trailingSlash />}
          <ChangesPanelFileName name={name} />
        </span>
      )}
      <span
        className={cn(
          "shrink-0 text-right text-[11px] leading-4 tabular-nums text-muted-foreground",
          // The minimum width keeps names clear of the three overlaid actions.
          !touchMode &&
            "min-w-13 transition-opacity group-hover:opacity-0 group-focus-within:opacity-0 group-has-[[data-state=open]]:opacity-0",
        )}
        data-testid="workspace-root-file-size"
      >
        {formatBytes(file.size)}
      </span>
    </button>
  );
}

function HoverAction({
  label,
  onClick,
  children,
}: {
  label: string;
  onClick: () => void;
  children: React.ReactNode;
}) {
  return (
    <button
      type="button"
      aria-label={label}
      title={label}
      className="cursor-pointer text-muted-foreground hover:text-foreground"
      onClick={onClick}
    >
      {children}
    </button>
  );
}

function RootFileOverflow({
  getActions,
  touchMode,
}: {
  getActions: () => RootFileMenuAction[];
  touchMode: boolean;
}) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const selection = useRootMenuSelection();

  return (
    <DropdownMenu open={open} onOpenChange={setOpen}>
      <DropdownMenuTrigger asChild>
        <button
          type="button"
          aria-label={t("common:showMoreActions")}
          className={cn(
            "flex shrink-0 cursor-pointer items-center justify-center text-muted-foreground hover:text-foreground",
            touchMode && "size-11 rounded-md hover:bg-muted",
          )}
          onPointerDown={touchMode ? (event) => event.preventDefault() : undefined}
          onClick={() => {
            if (touchMode) setOpen((value) => !value);
          }}
        >
          <IconDots className={touchMode ? "size-4" : "size-3.5"} />
        </button>
      </DropdownMenuTrigger>
      <DropdownMenuContent
        align="end"
        className="w-56 max-w-[calc(100vw-1rem)]"
        onCloseAutoFocus={selection.onCloseAutoFocus}
        // Portaled events still bubble to the row, which would open its context menu.
        onContextMenu={(event) => event.stopPropagation()}
        onPointerDown={(event) => event.stopPropagation()}
      >
        <RootMenuActionItems
          getActions={getActions}
          Item={DropdownMenuItem}
          Separator={DropdownMenuSeparator}
          touchMode={touchMode}
          onSelect={selection.select}
        />
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
