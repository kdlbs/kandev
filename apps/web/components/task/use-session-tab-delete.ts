"use client";

import { useCallback, useRef } from "react";
import type { RemoveSessionOptions } from "@/hooks/domains/session/use-session-actions";

type SetConfirmDelete = (open: boolean) => void;
type HandleDelete = (options?: RemoveSessionOptions) => Promise<boolean>;

/** Opens one delete confirmation beside whichever control requested it. */
export function useSessionTabDelete(
  setConfirmDelete: SetConfirmDelete,
  handleDelete: HandleDelete,
  hasDeleteButton: boolean,
) {
  const deleteAnchorRef = useRef<HTMLElement>(null);
  const deleteFocusBoundaryRef = useRef<HTMLElement>(null);

  const handleCloseTab = useCallback(
    (anchor: HTMLElement) => {
      deleteAnchorRef.current = anchor;
      deleteFocusBoundaryRef.current = null;
      setConfirmDelete(true);
    },
    [setConfirmDelete],
  );

  const handleMenuDelete = useCallback(
    (event: Event) => {
      const anchor = event.currentTarget;
      if (!(anchor instanceof HTMLElement)) return;
      deleteAnchorRef.current = anchor;
      deleteFocusBoundaryRef.current = anchor.closest('[data-slot="context-menu-content"]');
      setConfirmDelete(true);
    },
    [setConfirmDelete],
  );

  const handleConfirmDelete = useCallback(async () => {
    await handleDelete({ feedback: hasDeleteButton ? "tab" : "toast" });
  }, [hasDeleteButton, handleDelete]);

  return {
    deleteAnchorRef,
    deleteFocusBoundaryRef,
    handleCloseTab,
    handleMenuDelete,
    handleConfirmDelete,
  };
}
