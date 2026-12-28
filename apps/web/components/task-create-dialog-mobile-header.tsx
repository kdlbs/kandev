"use client";

import { IconAdjustmentsHorizontal, IconX } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { DialogClose } from "@kandev/ui/dialog";
import { useTranslation } from "react-i18next";

export function shouldShowMobileTaskOptionsHeader(
  isMobile: boolean,
  mode: { isCreateMode: boolean; isEditMode: boolean; isTaskStarted: boolean },
) {
  return isMobile && (mode.isCreateMode || (mode.isEditMode && !mode.isTaskStarted));
}

export function TaskCreateDialogMobileHeader({
  isEditMode = false,
  onOptionsClick,
}: {
  isEditMode?: boolean;
  onOptionsClick: () => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="flex min-h-12 items-center gap-2 border-b px-1 pt-[env(safe-area-inset-top)]">
      <DialogClose asChild>
        <Button
          type="button"
          variant="ghost"
          size="icon"
          aria-label={t("common:close")}
          className="size-11 shrink-0"
        >
          <IconX className="size-5" aria-hidden />
        </Button>
      </DialogClose>
      <span className="min-w-0 flex-1 truncate text-base font-semibold">
        {isEditMode ? t("common:editTask") : t("task:newTask")}
      </span>
      <Button
        type="button"
        variant="outline"
        className="min-h-11 shrink-0 gap-2 px-3"
        onClick={onOptionsClick}
        aria-label={t("task:options")}
      >
        <IconAdjustmentsHorizontal className="size-4" aria-hidden />
        {t("task:options")}
      </Button>
    </div>
  );
}
