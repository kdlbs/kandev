"use client";

import { IconArrowLeft } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Dialog, DialogContent, DialogHeader, DialogTitle } from "@kandev/ui/dialog";
import { useTranslation } from "react-i18next";

export function WorkflowStepMobileEditor({
  stepName,
  open,
  onOpenChange,
  onReturnFocus,
  children,
}: {
  stepName: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onReturnFocus: () => void;
  children: React.ReactNode;
}) {
  const { t } = useTranslation();
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        aria-describedby={undefined}
        showCloseButton={false}
        className="max-w-none overflow-hidden p-0 sm:max-w-none max-lg:fixed max-lg:inset-0 max-lg:left-0 max-lg:top-0 max-lg:grid-rows-[auto_minmax(0,1fr)] max-lg:h-[100dvh] max-lg:max-h-[100dvh] max-lg:w-full max-lg:translate-x-0 max-lg:translate-y-0 max-lg:gap-0 max-lg:rounded-none max-lg:border-0 max-lg:shadow-none"
        data-testid="workflow-step-editor-dialog"
        onCloseAutoFocus={(event) => {
          event.preventDefault();
          onReturnFocus();
        }}
      >
        <DialogHeader className="flex-row items-center gap-3 border-b border-border px-3 pb-3 pt-[max(0.75rem,env(safe-area-inset-top))]">
          <Button
            type="button"
            variant="ghost"
            size="sm"
            className="min-h-7 shrink-0 gap-2 max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
            onClick={() => onOpenChange(false)}
            data-testid="workflow-step-editor-back"
          >
            <IconArrowLeft className="h-4 w-4" aria-hidden="true" />
            {t("common:back")}
          </Button>
          <DialogTitle className="truncate text-base">{stepName}</DialogTitle>
        </DialogHeader>
        <div
          className="min-h-0 overflow-y-auto overscroll-contain px-3 pb-[max(1rem,env(safe-area-inset-bottom))]"
          data-testid="workflow-step-editor-mobile-scroll"
        >
          {children}
        </div>
      </DialogContent>
    </Dialog>
  );
}
