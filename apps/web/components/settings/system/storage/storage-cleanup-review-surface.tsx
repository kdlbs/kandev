import type { RefObject } from "react";
import { Button } from "@kandev/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@kandev/ui/dialog";
import {
  Drawer,
  DrawerContent,
  DrawerDescription,
  DrawerHeader,
  DrawerTitle,
} from "@kandev/ui/drawer";
import { IconX } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";

function ReviewCloseButton({ onCancel }: { onCancel: () => void }) {
  const { t } = useTranslation();
  return (
    <Button
      type="button"
      variant="ghost"
      size="icon-sm"
      className="h-7 w-7 shrink-0 max-md:h-11 max-md:w-11 [@media(pointer:coarse)]:h-11 [@media(pointer:coarse)]:w-11"
      onClick={onCancel}
      aria-label={t("common:close")}
      data-testid="storage-review-close-icon"
    >
      <IconX className="size-4" aria-hidden="true" />
    </Button>
  );
}

type ReviewSurfaceProps = {
  open: boolean;
  hasOutcome: boolean;
  titleRef: RefObject<HTMLHeadingElement | null>;
  onOpenChange: (open: boolean) => void;
  onCancel: () => void;
  children: React.ReactNode;
};

export function ReviewDrawer({
  open,
  hasOutcome,
  titleRef,
  onOpenChange,
  onCancel,
  children,
}: ReviewSurfaceProps) {
  const { t } = useTranslation();
  return (
    <Drawer open={open} onOpenChange={(next) => (!next ? onOpenChange(false) : undefined)}>
      <DrawerContent
        data-testid="storage-review-drawer"
        className="flex max-h-[88dvh] flex-col gap-0 overflow-hidden p-0"
      >
        <DrawerHeader className="flex shrink-0 flex-row items-center justify-between border-b p-4 text-left">
          <DrawerTitle
            ref={titleRef}
            tabIndex={-1}
            className="outline-none"
            data-testid="storage-review-title"
          >
            {t(hasOutcome ? "system:storageReviewResultTitle" : "system:storageReviewTitle")}
          </DrawerTitle>
          {!hasOutcome && (
            <DrawerDescription className="sr-only">
              {t("system:storageReviewDescription")}
            </DrawerDescription>
          )}
          <ReviewCloseButton onCancel={onCancel} />
        </DrawerHeader>
        {children}
      </DrawerContent>
    </Drawer>
  );
}

export function ReviewDialog({
  open,
  hasOutcome,
  titleRef,
  onOpenChange,
  onCancel,
  children,
}: ReviewSurfaceProps) {
  const { t } = useTranslation();
  return (
    <Dialog open={open} onOpenChange={(next) => (!next ? onOpenChange(false) : undefined)}>
      <DialogContent
        showCloseButton={false}
        data-testid="storage-review-dialog"
        className="flex max-h-[min(82vh,40rem)] w-full max-w-[calc(100vw-2rem)] flex-col gap-0 overflow-hidden p-0 sm:max-w-xl"
      >
        <DialogHeader className="flex shrink-0 flex-row items-center justify-between border-b p-4 text-left">
          <div className="min-w-0">
            <DialogTitle
              ref={titleRef}
              tabIndex={-1}
              className="outline-none"
              data-testid="storage-review-title"
            >
              {t(hasOutcome ? "system:storageReviewResultTitle" : "system:storageReviewTitle")}
            </DialogTitle>
            {!hasOutcome && (
              <DialogDescription>{t("system:storageReviewDescription")}</DialogDescription>
            )}
          </div>
          <ReviewCloseButton onCancel={onCancel} />
        </DialogHeader>
        {children}
      </DialogContent>
    </Dialog>
  );
}
