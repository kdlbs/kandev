import { useEffect, useId, useRef } from "react";
import { registerPhoneOverlayHistory } from "@/lib/routing/navigation-guard";

/** Back closes the phone task creation dialog; editing and desktop keep history as is. */
export function useCreateDialogBackDismiss(
  dialog: { open: boolean; onOpenChange: (open: boolean) => void },
  isMobile: boolean,
  isCreateMode: boolean,
): void {
  useBackDismiss(isMobile && dialog.open && isCreateMode, dialog.onOpenChange);
}

export function useBackDismiss(open: boolean, onOpenChange: (open: boolean) => void): void {
  const overlayId = useId();
  const onOpenChangeRef = useRef(onOpenChange);
  onOpenChangeRef.current = onOpenChange;

  useEffect(() => {
    if (!open) return;
    return registerPhoneOverlayHistory(overlayId, () => onOpenChangeRef.current(false));
  }, [open, overlayId]);
}
