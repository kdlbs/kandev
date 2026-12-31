"use client";

import { Dialog, DialogClose, DialogContent, DialogTitle, DialogTrigger } from "@kandev/ui/dialog";
import { Button } from "@kandev/ui/button";
import { IconX } from "@tabler/icons-react";
import { cn } from "@/lib/utils";
import { useTranslation } from "react-i18next";
import {
  useEffect,
  useRef,
  useState,
  type ImgHTMLAttributes,
  type KeyboardEvent,
  type RefObject,
} from "react";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import type { AgentImageEntry } from "./agent-image-gallery";
import {
  ImageGalleryCounter,
  ImageGalleryHandles,
  imageGalleryStepForKey,
  isGalleryCanvasTarget,
  useImageGallerySwipe,
  type ImageGalleryDirection,
} from "./image-gallery-controls";

type ImageThumbnailProps = Omit<
  ImgHTMLAttributes<HTMLImageElement>,
  "src" | "alt" | "className" | "draggable"
>;

type ImagePreviewDialogProps = {
  src: string;
  alt: string;
  gallery?: readonly AgentImageEntry[];
  initialImageId?: string;
  thumbnailClassName?: string;
  thumbnailProps?: ImageThumbnailProps;
  interactive?: boolean;
  /** Keeps question-panel keyboard shortcuts from acting behind the viewer. */
  stopShortcutPropagation?: boolean;
  aboveAttachmentPicker?: boolean;
};

export const IMAGE_PREVIEW_DIALOG_CONTENT_CLASSNAME =
  "flex h-[min(90dvh,900px)] w-[min(96vw,1126px)] max-w-[calc(100vw-1rem)] flex-col gap-2 overflow-hidden p-2 sm:max-w-[calc(100vw-2rem)] sm:p-3 max-md:h-dvh max-md:w-screen max-md:max-w-none max-md:rounded-none max-md:pt-[max(0.5rem,env(safe-area-inset-top))] max-md:pb-[max(0.5rem,env(safe-area-inset-bottom))]";

type ImagePreviewNavigation = {
  index: number;
  total: number;
  onStep: (direction: ImageGalleryDirection) => void;
};

type ImagePreviewContentProps = {
  src: string;
  alt: string;
  navigation?: ImagePreviewNavigation;
  resetKey?: string;
};

function entryIndex(entries: readonly AgentImageEntry[] | null, id: string | undefined): number {
  if (!entries || id === undefined) return -1;
  return entries.findIndex((entry) => entry.id === id);
}

function usePreviewGallerySelection({
  src,
  alt,
  gallery,
  initialImageId,
}: Pick<ImagePreviewDialogProps, "src" | "alt" | "gallery" | "initialImageId">) {
  const [currentId, setCurrentId] = useState<string | undefined>(initialImageId);
  const entries = gallery && gallery.length > 0 ? gallery : null;
  const currentIndex = entryIndex(entries, currentId);
  const openerIndex = entryIndex(entries, initialImageId);
  const index = currentIndex >= 0 ? currentIndex : openerIndex;
  const opener: AgentImageEntry = { id: initialImageId ?? src, src, alt };
  const current = entries && index >= 0 ? entries[index] : opener;
  const total = entries?.length ?? 1;
  const canNavigate = Boolean(entries && index >= 0 && total > 1);
  const step = (direction: ImageGalleryDirection) => {
    if (!entries || index < 0) return;
    const next = entries[index + direction];
    if (next) setCurrentId(next.id);
  };
  const reset = () => setCurrentId(initialImageId);
  return {
    current,
    navigation: canNavigate ? { index, total, onStep: step } : undefined,
    reset,
  };
}

/** The inspection view; a new `resetKey` (default: the source) returns it to Fit. */
export function ImagePreviewContent({
  src,
  alt,
  navigation,
  resetKey = src,
}: ImagePreviewContentProps) {
  const { isMobile } = useResponsiveBreakpoint();
  const [renderedKey, setRenderedKey] = useState(resetKey);
  const [actualSize, setActualSize] = useState(false);
  const canvasRef = useRef<HTMLDivElement>(null);
  const activeNavigation = navigation && navigation.total > 1 ? navigation : null;
  const swipe = useImageGallerySwipe(
    activeNavigation && !actualSize ? activeNavigation.onStep : undefined,
  );
  if (renderedKey !== resetKey) {
    setRenderedKey(resetKey);
    setActualSize(false);
  }
  useEffect(() => {
    if (!canvasRef.current) return;
    canvasRef.current.scrollLeft = 0;
    canvasRef.current.scrollTop = 0;
  }, [resetKey]);
  const changeMode = (actual: boolean) => {
    if (canvasRef.current) {
      canvasRef.current.scrollLeft = 0;
      canvasRef.current.scrollTop = 0;
    }
    setActualSize(actual);
  };
  return (
    <>
      <InspectionToolbar isMobile={isMobile} actualSize={actualSize} onChange={changeMode} />
      <InspectionCanvas
        canvasRef={canvasRef}
        src={src}
        alt={alt}
        actualSize={actualSize}
        swipe={swipe}
        navigation={activeNavigation}
      />
      <InspectionFooter
        isMobile={isMobile}
        actualSize={actualSize}
        onChange={changeMode}
        navigation={activeNavigation}
      />
    </>
  );
}

function InspectionToolbar({
  isMobile,
  actualSize,
  onChange,
}: {
  isMobile: boolean;
  actualSize: boolean;
  onChange: (actual: boolean) => void;
}) {
  const { t } = useTranslation();
  return (
    <div
      className="flex shrink-0 items-center justify-end gap-2"
      data-testid={isMobile ? "mobile-image-toolbar" : undefined}
    >
      <DialogTitle className="sr-only">{t("task:imagePreview")}</DialogTitle>
      {isMobile && <ImageSizeButtons actualSize={actualSize} onChange={onChange} />}
      <DialogClose asChild>
        <Button
          variant="ghost"
          size="icon-sm"
          className="max-md:size-12 [@media(pointer:coarse)]:size-12"
          aria-label={t("common:close")}
        >
          <IconX aria-hidden />
        </Button>
      </DialogClose>
    </div>
  );
}

function InspectionCanvas({
  canvasRef,
  src,
  alt,
  actualSize,
  swipe,
  navigation,
}: {
  canvasRef: RefObject<HTMLDivElement | null>;
  src: string;
  alt: string;
  actualSize: boolean;
  swipe: ReturnType<typeof useImageGallerySwipe>;
  navigation: ImagePreviewNavigation | null;
}) {
  const { t } = useTranslation();
  const canvas = (
    <div
      ref={canvasRef}
      role="region"
      aria-label={t("task:questionImageCanvas")}
      tabIndex={0}
      data-canvas="true"
      data-actual-size={actualSize ? "true" : "false"}
      className={cn(
        "min-h-0 flex-1 overscroll-contain rounded-md bg-muted/40",
        actualSize ? "overflow-auto" : "overflow-hidden",
      )}
      onPointerDown={swipe.onPointerDown}
      onPointerUp={swipe.onPointerUp}
    >
      <div
        className={cn(
          "flex min-h-full min-w-full",
          !actualSize && "h-full items-center justify-center",
        )}
      >
        <img
          src={src}
          alt={alt}
          decoding="async"
          draggable={false}
          className={cn(
            "rounded",
            actualSize
              ? "h-auto max-w-none shrink-0 self-start"
              : "max-h-full max-w-full object-contain",
          )}
        />
      </div>
    </div>
  );
  // The wrapper stays when a second image arrives, so the shown image is not remounted.
  return (
    <div className="group/gallery relative flex min-h-0 flex-1 flex-col">
      {canvas}
      {navigation && (
        <ImageGalleryHandles
          index={navigation.index}
          total={navigation.total}
          onStep={navigation.onStep}
        />
      )}
    </div>
  );
}

function InspectionFooter({
  isMobile,
  actualSize,
  onChange,
  navigation,
}: {
  isMobile: boolean;
  actualSize: boolean;
  onChange: (actual: boolean) => void;
  navigation: ImagePreviewNavigation | null;
}) {
  if (!isMobile) {
    return (
      <div className="flex shrink-0 items-center gap-2" data-testid="desktop-image-size-controls">
        <ImageSizeButtons actualSize={actualSize} onChange={onChange} />
        {navigation && <ImageGalleryCounter index={navigation.index} total={navigation.total} />}
      </div>
    );
  }
  if (!navigation) return null;
  return (
    <div className="flex shrink-0 items-center gap-2">
      <ImageGalleryCounter index={navigation.index} total={navigation.total} />
    </div>
  );
}

function ImageSizeButtons({
  actualSize,
  onChange,
}: {
  actualSize: boolean;
  onChange: (actual: boolean) => void;
}) {
  const { t } = useTranslation();
  const className =
    "h-7 min-w-12 max-md:h-12 [@media(pointer:coarse)]:h-12 [@media(pointer:coarse)]:min-w-12";
  return (
    <>
      <Button
        type="button"
        variant={actualSize ? "outline" : "secondary"}
        className={className}
        aria-pressed={!actualSize}
        onClick={() => onChange(false)}
      >
        {t("task:questionImageFit")}
      </Button>
      <Button
        type="button"
        variant={actualSize ? "secondary" : "outline"}
        className={className}
        aria-pressed={actualSize}
        onClick={() => onChange(true)}
      >
        {t("task:questionImageActualSize")}
      </Button>
    </>
  );
}

export function ImagePreviewDialog({
  src,
  alt,
  gallery,
  initialImageId,
  thumbnailClassName,
  thumbnailProps,
  interactive = true,
  stopShortcutPropagation = false,
  aboveAttachmentPicker = false,
}: ImagePreviewDialogProps) {
  const { t } = useTranslation();
  const { isMobile } = useResponsiveBreakpoint();
  const [open, setOpen] = useState(false);
  const { current, navigation, reset } = usePreviewGallerySelection({
    src,
    alt,
    gallery,
    initialImageId,
  });
  if (!interactive) {
    return (
      <img
        {...thumbnailProps}
        src={src}
        alt={alt}
        draggable={false}
        className={thumbnailClassName}
      />
    );
  }
  const handleKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    if (stopShortcutPropagation) event.stopPropagation();
    if (!navigation) return;
    const target = event.target;
    const actualSizeCanvas = isGalleryCanvasTarget(target) && target.dataset.actualSize === "true";
    const direction = imageGalleryStepForKey(event, actualSizeCanvas);
    if (!direction) return;
    event.preventDefault();
    navigation.onStep(direction);
  };

  return (
    <Dialog
      open={open}
      onOpenChange={(value) => {
        setOpen(value);
        if (value) reset();
      }}
    >
      <DialogTrigger asChild>
        <button
          type="button"
          aria-label={t("task:openImage", { alt })}
          className="inline-flex max-w-full cursor-pointer items-center justify-center rounded-md focus:outline-none focus:ring-2 focus:ring-primary max-md:min-h-12 max-md:min-w-12 [@media(pointer:coarse)]:min-h-12 [@media(pointer:coarse)]:min-w-12"
        >
          <img
            {...thumbnailProps}
            src={src}
            alt=""
            draggable={false}
            className={cn("pointer-events-none", thumbnailClassName)}
          />
        </button>
      </DialogTrigger>
      <DialogContent
        aria-describedby={undefined}
        showCloseButton={false}
        overlayClassName={aboveAttachmentPicker ? "z-[80]" : undefined}
        onEscapeKeyDown={stopShortcutPropagation ? (event) => event.stopPropagation() : undefined}
        onKeyDown={stopShortcutPropagation || navigation ? handleKeyDown : undefined}
        className={cn(
          IMAGE_PREVIEW_DIALOG_CONTENT_CLASSNAME,
          isMobile && "h-dvh w-screen max-w-none rounded-none",
          aboveAttachmentPicker && "z-[80]",
          "motion-reduce:data-open:zoom-in-100 motion-reduce:data-closed:zoom-out-100",
        )}
      >
        <ImagePreviewContent
          resetKey={current.id}
          src={current.src}
          alt={t("task:fullSize", { alt: current.alt })}
          navigation={navigation}
        />
      </DialogContent>
    </Dialog>
  );
}
