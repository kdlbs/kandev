"use client";

import type { RefObject } from "react";
import { useTranslation } from "react-i18next";
import { ActionConfirmPopover } from "@/components/confirmation/action-confirm-popover";
import { MobileActionConfirmation } from "@/components/confirmation/mobile-action-confirmation";
import { splitChangesFilePath } from "./changes-file-tree-model";
import { DeleteFileDescription } from "./file-delete-confirmation";

export type RootFileDeleteRequest = {
  path: string;
  anchorRef: RefObject<HTMLElement | null>;
  focusReturnRef: RefObject<HTMLElement | null>;
};

export function ChangesPanelDeleteRootFile({
  request,
  onClose,
  onConfirm,
}: {
  request: RootFileDeleteRequest;
  onClose: () => void;
  onConfirm: (path: string) => void;
}) {
  const { t } = useTranslation();
  const { path, anchorRef, focusReturnRef } = request;
  const title = t("task:delete2", { name: splitChangesFilePath(path).name });
  const confirmation = {
    open: true,
    title,
    description: (
      <span className="[overflow-wrap:anywhere]">
        <DeleteFileDescription name={path} />
      </span>
    ),
    cancelLabel: t("common:cancel"),
    confirmLabel: t("task:delete"),
    confirmAriaLabel: title,
    confirmTestId: "root-file-delete-confirm",
    focusReturnRef,
    onOpenChange: (open: boolean) => {
      if (!open) onClose();
    },
    onConfirm: () => onConfirm(path),
  };
  return (
    <MobileActionConfirmation
      {...confirmation}
      targetKey={path}
      useMobileSurfaceForCoarsePointer
      fallback={
        <ActionConfirmPopover
          {...confirmation}
          anchorRef={anchorRef}
          testId="root-file-delete-confirm-popover"
        />
      }
    />
  );
}
