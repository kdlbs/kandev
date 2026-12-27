"use client";

import React from "react";
import { IconCopy, IconDotsVertical, IconTrash } from "@tabler/icons-react";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@kandev/ui/dropdown-menu";
import { useTranslation } from "react-i18next";
import { useCopyRepositoryPath } from "@/hooks/use-copy-repository-path";
import type { FileTreeNode } from "@/lib/types/backend";
import { useFileDeleteAction } from "./file-context-menu";

function stopRowInteraction(event: React.SyntheticEvent) {
  event.stopPropagation();
}

function useFileTreeTouchMenuTrigger(setMenuOpen: React.Dispatch<React.SetStateAction<boolean>>) {
  const pointerActivationRef = React.useRef(false);
  const resetPointerActivation = React.useCallback(() => {
    pointerActivationRef.current = false;
  }, []);
  const handlePointerDown = React.useCallback((event: React.PointerEvent<HTMLButtonElement>) => {
    stopRowInteraction(event);
    if (event.pointerType !== "touch" || event.button !== 0 || event.ctrlKey) return;
    pointerActivationRef.current = true;
    event.preventDefault();
  }, []);
  const handlePointerCancel = resetPointerActivation;
  const handleClick = React.useCallback(
    (event: React.MouseEvent<HTMLButtonElement>) => {
      stopRowInteraction(event);
      if (!pointerActivationRef.current) return;
      pointerActivationRef.current = false;
      window.setTimeout(() => setMenuOpen((open) => !open), 0);
    },
    [setMenuOpen],
  );

  return { handlePointerCancel, handlePointerDown, handleClick, resetPointerActivation };
}

export function FileTreeNodeTouchActions({
  node,
  showTouchActions,
  onAddToChatContext,
  selectedCount = 0,
  isRepositoryRoot = false,
}: {
  node: FileTreeNode;
  showTouchActions?: boolean;
  onAddToChatContext?: (node: FileTreeNode) => void;
  selectedCount?: number;
  isRepositoryRoot?: boolean;
}) {
  const { t } = useTranslation();
  const copyPath = useCopyRepositoryPath();
  const deleteAction = useFileDeleteAction();
  const deletePendingRef = React.useRef(false);
  const [menuOpen, setMenuOpen] = React.useState(false);
  const triggerHandlers = useFileTreeTouchMenuTrigger(setMenuOpen);
  const isBulk = selectedCount > 1;
  const actionsUnavailable = !showTouchActions || (isBulk && !onAddToChatContext && !deleteAction);

  React.useLayoutEffect(() => {
    if (!actionsUnavailable) return;
    setMenuOpen(false);
    triggerHandlers.resetPointerActivation();
  }, [actionsUnavailable, triggerHandlers.resetPointerActivation]);

  if (actionsUnavailable) return null;

  return (
    <DropdownMenu open={menuOpen} onOpenChange={setMenuOpen}>
      <DropdownMenuTrigger asChild>
        <button
          ref={deleteAction?.triggerRef}
          type="button"
          data-testid="file-tree-node-actions"
          data-path={node.path}
          aria-label={t("chat:fileTreeActions")}
          className="absolute top-1/2 right-2 z-10 flex min-h-11 min-w-11 -translate-y-1/2 items-center justify-center rounded text-muted-foreground hover:bg-muted hover:text-foreground cursor-pointer"
          onPointerDown={triggerHandlers.handlePointerDown}
          onPointerCancel={triggerHandlers.handlePointerCancel}
          onMouseDown={stopRowInteraction}
          onClick={triggerHandlers.handleClick}
          onKeyDown={stopRowInteraction}
        >
          <IconDotsVertical className="h-4 w-4" />
        </button>
      </DropdownMenuTrigger>
      <DropdownMenuContent
        align="end"
        data-testid="file-tree-touch-menu"
        onClick={stopRowInteraction}
        onCloseAutoFocus={(event) => {
          if (!deletePendingRef.current) return;
          event.preventDefault();
          deletePendingRef.current = false;
          deleteAction?.onDelete();
        }}
      >
        {!isBulk && (
          <DropdownMenuItem
            className="min-h-11 cursor-pointer"
            onSelect={() => void copyPath(node.path)}
          >
            <IconCopy className="h-3.5 w-3.5" />
            {t("task:copyPath")}
          </DropdownMenuItem>
        )}
        {onAddToChatContext && (
          <DropdownMenuItem
            data-testid="file-tree-touch-add-to-chat"
            className="min-h-11 cursor-pointer"
            onSelect={() => onAddToChatContext(node)}
          >
            {t("chat:addToChatContext")}
          </DropdownMenuItem>
        )}
        {deleteAction && !isRepositoryRoot && (
          <DropdownMenuItem
            data-testid="file-tree-touch-delete"
            variant="destructive"
            className="min-h-11 cursor-pointer"
            onSelect={() => {
              if (!deleteAction.isBulk) deletePendingRef.current = true;
              else deleteAction.onDelete();
            }}
          >
            <IconTrash className="h-3.5 w-3.5" />
            {deleteAction.isBulk
              ? t("task:deleteItemsLabel", { count: deleteAction.selectedCount })
              : t("task:delete")}
          </DropdownMenuItem>
        )}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
