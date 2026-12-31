"use client";

import {
  useCallback,
  useEffect,
  useRef,
  useState,
  type KeyboardEvent as ReactKeyboardEvent,
  type RefObject,
} from "react";
import { Dialog, DialogClose, DialogContent, DialogTitle, DialogTrigger } from "@kandev/ui/dialog";
import { Button } from "@kandev/ui/button";
import { useTranslation } from "react-i18next";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { useClarificationEscapeGuard } from "@/hooks/use-clarification-escape-guard";
import { cn } from "@/lib/utils";
import {
  ImageGalleryCounter,
  ImageGalleryHandles,
  imageGalleryStepForKey,
  isGalleryCanvasTarget,
  useImageGallerySwipe,
} from "./image-gallery-controls";
import {
  useGalleryRegistration,
  useQuestionImageGallery,
  type GalleryItem,
} from "./question-image-gallery";

const imageOutline = "rounded-md outline -outline-offset-1 outline-black/10 dark:outline-white/10";
const controlSize =
  "h-7 [@media(pointer:coarse)]:h-12 [@media(pointer:coarse)]:min-w-12 max-md:h-12 max-md:min-w-12";

type Props = {
  src: string;
  alt: string;
  /** Joins the question's gallery, so the inspector can step to sibling images. */
  imageId?: string;
  onInspectionChange?: (open: boolean) => void;
};

/** The inspector's current image within the gallery, falling back to this thumbnail. */
function useGalleryPosition(imageId: string | undefined, src: string, alt: string) {
  const gallery = useQuestionImageGallery();
  const items = gallery?.items ?? [];
  const [currentId, setCurrentId] = useState(imageId);
  const index = items.findIndex((item) => item.id === currentId);
  const current: Pick<GalleryItem, "url" | "alt"> = index >= 0 ? items[index] : { url: src, alt };
  return { items, index, current, currentId, setCurrentId };
}

export function QuestionImageViewer({ src, alt, imageId, onInspectionChange }: Props) {
  const { t } = useTranslation();
  const { isMobile } = useResponsiveBreakpoint();
  const triggerRef = useRef<HTMLButtonElement>(null);
  useGalleryRegistration(imageId, src, alt, triggerRef);
  const position = useGalleryPosition(imageId, src, alt);
  const [open, setOpen] = useState(false);
  const [actualSize, setActualSize] = useState(false);
  const guard = useCallback(() => open, [open]);
  useClarificationEscapeGuard(open ? guard : null);
  useEffect(() => {
    if (!open) return;
    onInspectionChange?.(true);
    return () => onInspectionChange?.(false);
  }, [open, onInspectionChange]);
  const go = (direction: 1 | -1) => {
    const next = position.items[position.index + direction];
    if (!next) return;
    position.setCurrentId(next.id);
    setActualSize(false);
  };
  return (
    <Dialog
      open={open}
      onOpenChange={(value) => {
        setOpen(value);
        if (value) {
          setActualSize(false);
          position.setCurrentId(imageId);
        }
      }}
    >
      <DialogTrigger asChild>
        <button
          ref={triggerRef}
          type="button"
          aria-label={t("task:openImage", { alt })}
          className="flex max-w-full cursor-pointer flex-col items-start gap-1 rounded-md focus-visible:outline-2 focus-visible:outline-ring max-md:min-h-12 max-md:min-w-12 [@media(pointer:coarse)]:min-h-12 [@media(pointer:coarse)]:min-w-12"
        >
          <img
            src={src}
            alt={alt}
            className={cn("max-h-32 max-w-full object-contain max-md:max-h-24", imageOutline)}
          />
          <span className="text-xs text-muted-foreground">{t("task:questionImageInspect")}</span>
        </button>
      </DialogTrigger>
      <QuestionImageViewerDialog
        triggerRef={triggerRef}
        position={position}
        isMobile={isMobile}
        actualSize={actualSize}
        setActualSize={setActualSize}
        onStep={go}
      />
    </Dialog>
  );
}

function handleViewerKeyDown(
  event: ReactKeyboardEvent<HTMLDivElement>,
  actualSize: boolean,
  onStep: (direction: 1 | -1) => void,
) {
  event.stopPropagation();
  const actualSizeCanvas = actualSize && isGalleryCanvasTarget(event.target);
  const step = imageGalleryStepForKey(event, actualSizeCanvas);
  if (!step) return;
  event.preventDefault();
  onStep(step);
}

function QuestionImageViewerDialog({
  triggerRef,
  position,
  isMobile,
  actualSize,
  setActualSize,
  onStep,
}: {
  triggerRef: RefObject<HTMLButtonElement | null>;
  position: ReturnType<typeof useGalleryPosition>;
  isMobile: boolean;
  actualSize: boolean;
  setActualSize: (value: boolean) => void;
  onStep: (direction: 1 | -1) => void;
}) {
  const { t } = useTranslation();
  const gallery = position.items.length > 1 && position.index >= 0;
  return (
    <DialogContent
      showCloseButton={false}
      enterConfirms={false}
      aria-describedby={undefined}
      onEscapeKeyDown={(event) => event.stopPropagation()}
      onKeyDown={(event) => handleViewerKeyDown(event, actualSize, onStep)}
      onCloseAutoFocus={(event) => {
        event.preventDefault();
        (position.items[position.index]?.trigger.current ?? triggerRef.current)?.focus();
      }}
      overlayClassName="data-open:animate-none data-closed:animate-none"
      className={cn(
        "flex flex-col gap-3 overflow-hidden data-open:animate-none data-closed:animate-none",
        isMobile
          ? "h-dvh w-screen max-w-none rounded-none border-0 sm:max-w-none pt-[max(1rem,env(safe-area-inset-top))] pb-[max(1rem,env(safe-area-inset-bottom))]"
          : "h-[min(85dvh,900px)] w-[min(92vw,1200px)] max-w-none sm:max-w-none",
      )}
    >
      <div
        className="flex shrink-0 items-center justify-between gap-2"
        data-testid={isMobile ? "mobile-image-toolbar" : undefined}
      >
        <DialogTitle className={cn("min-w-0 break-words text-sm", isMobile && "sr-only")}>
          {position.current.alt}
        </DialogTitle>
        {isMobile && <SizeButtons actualSize={actualSize} onChange={setActualSize} />}
        <DialogClose asChild>
          <Button
            type="button"
            variant="outline"
            className={cn(controlSize, "shrink-0")}
            aria-label={t("common:close")}
          >
            {t("common:close")}
          </Button>
        </DialogClose>
      </div>
      <div className="group/gallery relative flex min-h-0 flex-1 flex-col">
        <ImageCanvas
          src={position.current.url}
          alt={position.current.alt}
          actualSize={actualSize}
          onSwipe={actualSize ? undefined : onStep}
        />
        {gallery && (
          <ImageGalleryHandles
            index={position.index}
            total={position.items.length}
            onStep={onStep}
          />
        )}
      </div>
      <div
        className="flex shrink-0 items-center gap-2"
        data-testid={isMobile ? "mobile-image-caption" : "desktop-image-size-controls"}
      >
        {isMobile ? (
          <span className="min-w-0 truncate text-xs text-muted-foreground" aria-hidden>
            {position.current.alt}
          </span>
        ) : (
          <SizeButtons actualSize={actualSize} onChange={setActualSize} />
        )}
        {gallery && (
          <ImageGalleryCounter
            index={position.index}
            total={position.items.length}
            name={position.items[position.index]?.name}
            hasLabel={position.items[position.index]?.hasLabel}
          />
        )}
      </div>
    </DialogContent>
  );
}

function SizeButtons({
  actualSize,
  onChange,
}: {
  actualSize: boolean;
  onChange: (actual: boolean) => void;
}) {
  const { t } = useTranslation();
  return (
    <>
      <Button
        type="button"
        variant={actualSize ? "outline" : "secondary"}
        className={controlSize}
        aria-pressed={!actualSize}
        onClick={() => onChange(false)}
      >
        {t("task:questionImageFit")}
      </Button>
      <Button
        type="button"
        variant={actualSize ? "secondary" : "outline"}
        className={controlSize}
        aria-pressed={actualSize}
        onClick={() => onChange(true)}
      >
        {t("task:questionImageActualSize")}
      </Button>
    </>
  );
}

function ImageCanvas({
  src,
  alt,
  actualSize,
  onSwipe,
}: {
  src: string;
  alt: string;
  actualSize: boolean;
  onSwipe?: (direction: 1 | -1) => void;
}) {
  const { t } = useTranslation();
  const { onPointerDown, onPointerUp } = useImageGallerySwipe(onSwipe);
  return (
    <div
      className="min-h-0 flex-1 overflow-auto overscroll-contain rounded-md bg-muted/40"
      tabIndex={0}
      role="region"
      data-canvas="true"
      aria-label={t("task:questionImageCanvas")}
      data-testid="question-image-canvas"
      onPointerDown={onPointerDown}
      onPointerUp={onPointerUp}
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
          draggable={false}
          className={cn(
            imageOutline,
            actualSize
              ? "h-auto max-w-none self-start shrink-0"
              : "max-h-full max-w-full object-contain",
          )}
        />
      </div>
    </div>
  );
}
