"use client";

import { memo, useState, useCallback, useRef, type ReactNode } from "react";
import { IconFile, IconLoader2, IconPhoto, IconRefresh } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { cn } from "@/lib/utils";
import { Button } from "@kandev/ui/button";
import { Dialog, DialogContent } from "@kandev/ui/dialog";
import type { ImageContextItem } from "@/lib/types/context";
import {
  IMAGE_PREVIEW_DIALOG_CONTENT_CLASSNAME,
  ImagePreviewContent,
} from "@/components/task/chat/image-preview-dialog";
import { attachmentContentUrl } from "@/lib/api/domains/attachment-api";
import { ContextChip } from "./context-chip";

// The image chip intentionally owns the preview, delivery toggle, and retry
// affordance so they stay synchronized on narrow/mobile composers.
// eslint-disable-next-line max-lines-per-function
export const ImageItem = memo(function ImageItem({
  item,
  showDeliveryMode = true,
}: {
  item: ImageContextItem;
  showDeliveryMode?: boolean;
}) {
  const { t } = useTranslation("chat");
  const { isFinePointer, isMobile } = useResponsiveBreakpoint();
  const [dialogOpen, setDialogOpen] = useState(false);
  const chipRef = useRef<HTMLButtonElement>(null);
  // A restored or oversized ready image has no inline preview; the authorized
  // content URL keeps the thumbnail and larger viewer available.
  const previewSrc =
    item.attachment.preview ??
    (item.attachment.attachmentId ? attachmentContentUrl(item.attachment.attachmentId) : undefined);
  const deliveryDescription =
    item.attachment.deliveryMode === "path"
      ? t("chat:attachmentDeliveryPathDescription")
      : t("chat:attachmentDeliveryPromptDescription");
  const handleClick = useCallback(() => {
    setDialogOpen(true);
  }, []);
  const leadingIcon = resolveImageLeadingIcon(item, previewSrc, showDeliveryMode);
  const preview =
    previewSrc || hasVisibleUploadStatus(item.attachment.uploadStatus) ? (
      <ImageItemPreview
        item={item}
        previewSrc={previewSrc}
        isFinePointer={isFinePointer}
        deliveryDescription={deliveryDescription}
      />
    ) : undefined;

  return (
    <>
      <ContextChip
        kind="image"
        label={item.label}
        thumbnail={leadingIcon ? undefined : previewSrc}
        leadingIcon={leadingIcon}
        preview={preview}
        onClick={previewSrc ? handleClick : undefined}
        onRemove={item.onRemove}
        triggerRef={chipRef}
      />
      {previewSrc && (
        <Dialog open={dialogOpen} onOpenChange={setDialogOpen}>
          <DialogContent
            aria-describedby={undefined}
            showCloseButton={false}
            onCloseAutoFocus={(event) => {
              const opener = chipRef.current;
              if (opener) {
                event.preventDefault();
                opener.focus();
              }
            }}
            className={cn(
              IMAGE_PREVIEW_DIALOG_CONTENT_CLASSNAME,
              isMobile && "h-dvh w-screen max-w-none rounded-none",
            )}
          >
            <ImagePreviewContent src={previewSrc} alt={t("chat:attachmentPreviewFullAlt")} />
          </DialogContent>
        </Dialog>
      )}
    </>
  );
});

function hasVisibleUploadStatus(status: ImageContextItem["attachment"]["uploadStatus"]) {
  return status === "pending" || status === "uploading" || status === "failed";
}

function resolveImageLeadingIcon(
  item: ImageContextItem,
  previewSrc: string | undefined,
  showDeliveryMode: boolean,
): ReactNode {
  if (showDeliveryMode && item.attachment.deliveryMode === "path") {
    return (
      <span className="relative h-3 w-3 shrink-0" aria-hidden="true">
        <IconFile className="h-3 w-3 text-muted-foreground" />
        {previewSrc && (
          <img
            src={previewSrc}
            alt=""
            className="absolute -right-1 -bottom-1 h-2 w-2 rounded-[2px] border border-background object-cover"
          />
        )}
      </span>
    );
  }
  if (!previewSrc) return <IconPhoto className="h-3 w-3 shrink-0" />;
  return undefined;
}

function ImageItemPreview({
  item,
  previewSrc,
  isFinePointer,
  deliveryDescription,
}: {
  item: ImageContextItem;
  previewSrc: string | undefined;
  isFinePointer: boolean;
  deliveryDescription: string;
}): ReactNode {
  const { t } = useTranslation("chat");
  if (!previewSrc && !hasVisibleUploadStatus(item.attachment.uploadStatus)) return undefined;
  const deliveryMode = item.attachment.deliveryMode;
  return (
    <div className="space-y-1.5">
      {previewSrc && (
        <img
          src={previewSrc}
          alt={t("chat:attachmentPreviewAlt")}
          className="max-w-full max-h-48 rounded object-contain"
        />
      )}
      <ImageItemUploadStatus item={item} isFinePointer={isFinePointer} />
      {item.onDeliveryModeChange && (
        <div className="space-y-1.5">
          <div
            className="flex items-center gap-1"
            role="group"
            aria-label={t("chat:attachmentDeliveryMode")}
          >
            <Button
              type="button"
              size="sm"
              variant={deliveryMode === "prompt" ? "default" : "outline"}
              className="h-6 px-2 text-xs"
              data-testid="attachment-delivery-prompt"
              data-selected={deliveryMode === "prompt" ? "true" : "false"}
              aria-pressed={deliveryMode === "prompt"}
              onClick={(event) => {
                event.stopPropagation();
                item.onDeliveryModeChange?.("prompt");
              }}
            >
              {t("chat:attachmentDeliveryPrompt")}
            </Button>
            <Button
              type="button"
              size="sm"
              variant={deliveryMode === "path" ? "default" : "outline"}
              className="h-6 px-2 text-xs"
              data-testid="attachment-delivery-path"
              data-selected={deliveryMode === "path" ? "true" : "false"}
              aria-pressed={deliveryMode === "path"}
              onClick={(event) => {
                event.stopPropagation();
                item.onDeliveryModeChange?.("path");
              }}
            >
              {t("chat:attachmentDeliveryFile")}
            </Button>
          </div>
          <p className="text-[11px] leading-snug text-muted-foreground">{deliveryDescription}</p>
        </div>
      )}
    </div>
  );
}

function ImageItemUploadStatus({
  item,
  isFinePointer,
}: {
  item: ImageContextItem;
  isFinePointer: boolean;
}) {
  const { t } = useTranslation("chat");
  const status = item.attachment.uploadStatus;
  if (status === "pending" || status === "uploading") {
    return (
      <span className="inline-flex items-center gap-1 text-[11px] text-muted-foreground">
        <IconLoader2 className="h-3 w-3 animate-spin" aria-hidden="true" />
        {t("chat:attachmentUploadPending")}
      </span>
    );
  }
  if (status !== "failed") return null;
  return (
    <span className="inline-flex items-center gap-1 text-[11px] text-destructive">
      {t("chat:attachmentUploadFailed")}
      {item.onRetry && (
        <Button
          type="button"
          size="icon"
          variant="ghost"
          className={isFinePointer ? "h-5 w-5" : "min-h-11 min-w-11"}
          aria-label={t("chat:retryAttachmentUpload")}
          data-testid="attachment-upload-retry"
          onClick={(event) => {
            event.stopPropagation();
            item.onRetry?.();
          }}
        >
          <IconRefresh className="h-3 w-3" aria-hidden="true" />
        </Button>
      )}
    </span>
  );
}
