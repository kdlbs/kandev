"use client";

import { useCallback, useRef, useState } from "react";
import type { RemoveSessionOptions } from "@/hooks/domains/session/use-session-actions";

type DeleteOrigin = "tab" | "menu" | null;
type SetConfirmDelete = (open: boolean) => void;
type HandleDelete = (options?: RemoveSessionOptions) => Promise<boolean>;

export function useSessionTabDelete(
  setConfirmDelete: SetConfirmDelete,
  handleDelete: HandleDelete,
) {
  const [deleteOrigin, setDeleteOrigin] = useState<DeleteOrigin>(null);
  const [isDeletingFromTab, setIsDeletingFromTab] = useState(false);

  const handleCloseTab = useCallback(() => {
    setDeleteOrigin("tab");
    setConfirmDelete(true);
  }, [setConfirmDelete]);

  const handleDeleteDialogOpenChange = useCallback(
    (open: boolean) => {
      setConfirmDelete(open);
      if (!open) setDeleteOrigin(null);
    },
    [setConfirmDelete],
  );

  const handleConfirmDelete = useCallback(async () => {
    const isTabDelete = deleteOrigin === "tab";
    if (isTabDelete) setIsDeletingFromTab(true);

    try {
      await handleDelete({ feedback: "toast" });
    } finally {
      if (isTabDelete) setIsDeletingFromTab(false);
      setDeleteOrigin(null);
    }
  }, [deleteOrigin, handleDelete]);

  const handleMenuDelete = useCallback(() => {
    setDeleteOrigin("menu");
    setConfirmDelete(true);
  }, [setConfirmDelete]);

  return {
    deleteOrigin,
    handleCloseTab,
    handleDeleteDialogOpenChange,
    handleConfirmDelete,
    handleMenuDelete,
    isDeletingFromTab,
  };
}

function useSessionMenuDelete(openMenuDelete: () => void) {
  const menuDeleteAnchorRef = useRef<HTMLElement>(null);
  const menuDeleteFocusBoundaryRef = useRef<HTMLElement>(null);
  const handleMenuDelete = useCallback(
    (event: Event) => {
      const anchor = event.currentTarget;
      if (!(anchor instanceof HTMLElement)) return;
      menuDeleteAnchorRef.current = anchor;
      menuDeleteFocusBoundaryRef.current = anchor.closest('[data-slot="context-menu-content"]');
      openMenuDelete();
    },
    [openMenuDelete],
  );
  return { menuDeleteAnchorRef, menuDeleteFocusBoundaryRef, handleMenuDelete };
}

export function useSessionTabDeleteControls(
  setConfirmDelete: SetConfirmDelete,
  handleDelete: HandleDelete,
) {
  const deleteState = useSessionTabDelete(setConfirmDelete, handleDelete);
  const menu = useSessionMenuDelete(deleteState.handleMenuDelete);
  return { deleteState, ...menu };
}
