"use client";

import { useRef, type KeyboardEvent, type PointerEvent } from "react";
import { IconChevronLeft, IconChevronRight } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import { swipeDirection } from "@/lib/question-review/viewport";
import { cn } from "@/lib/utils";

export type ImageGalleryDirection = 1 | -1;

// Devices without hover keep the handles visible; the others reveal them over the image.
const handleClass =
  "absolute top-1/2 z-10 flex size-10 -translate-y-1/2 cursor-pointer items-center justify-center rounded-full border border-border bg-background/85 text-foreground shadow-md backdrop-blur-sm transition-[opacity,background-color] hover:bg-background focus-visible:outline-2 focus-visible:outline-ring [@media(hover:hover)]:opacity-0 [@media(hover:hover)]:group-hover/gallery:opacity-100 [@media(hover:hover)]:focus-visible:opacity-100 aria-disabled:pointer-events-none aria-disabled:opacity-0! aria-disabled:focus-visible:opacity-40! max-md:size-12 [@media(pointer:coarse)]:size-12";

/** Previous and Next handles over the image edges, inside a `group/gallery` wrapper. */
export function ImageGalleryHandles({
  index,
  total,
  onStep,
}: {
  index: number;
  total: number;
  onStep: (direction: ImageGalleryDirection) => void;
}) {
  const { t } = useTranslation();
  const atStart = index === 0;
  const atEnd = index >= total - 1;
  // `aria-disabled` rather than `disabled`: a disabled button drops focus to the page,
  // which ends arrow-key stepping.
  return (
    <>
      <button
        type="button"
        className={cn(handleClass, "left-2")}
        aria-disabled={atStart}
        aria-label={t("task:questionImagePrevious")}
        data-testid="question-image-previous"
        onClick={() => !atStart && onStep(-1)}
      >
        <IconChevronLeft className="size-5" aria-hidden="true" />
      </button>
      <button
        type="button"
        className={cn(handleClass, "right-2")}
        aria-disabled={atEnd}
        aria-label={t("task:questionImageNext")}
        data-testid="question-image-next"
        onClick={() => !atEnd && onStep(1)}
      >
        <IconChevronRight className="size-5" aria-hidden="true" />
      </button>
    </>
  );
}

/** Translated position within a gallery, optionally naming the current question image. */
export function ImageGalleryCounter({
  index,
  total,
  name,
  hasLabel = false,
}: {
  index: number;
  total: number;
  name?: string;
  hasLabel?: boolean;
}) {
  const { t } = useTranslation();
  const counter =
    hasLabel && name
      ? t("task:questionImageCounterNamed", { name, index: index + 1, total })
      : t("task:questionImageCounter", { index: index + 1, total });
  return (
    <span
      className="ml-auto text-xs tabular-nums"
      aria-live="polite"
      data-testid="question-image-counter"
    >
      {counter}
    </span>
  );
}

/** Pointer swipe handlers that step a Fit image; disabled when no step target is supplied. */
export function useImageGallerySwipe(onStep?: (direction: ImageGalleryDirection) => void) {
  const start = useRef<{ id: number; x: number; y: number } | null>(null);
  return {
    onPointerDown: (event: PointerEvent<HTMLElement>) => {
      start.current = onStep ? { id: event.pointerId, x: event.clientX, y: event.clientY } : null;
    },
    onPointerUp: (event: PointerEvent<HTMLElement>) => {
      const origin = start.current;
      start.current = null;
      if (!origin || origin.id !== event.pointerId || !onStep) return;
      const direction = swipeDirection(event.clientX - origin.x, event.clientY - origin.y);
      if (direction !== 0) onStep(direction);
    },
  };
}

/** True when the event originates on an image canvas region. */
export function isGalleryCanvasTarget(target: EventTarget | null): target is HTMLElement {
  return target instanceof HTMLElement && target.dataset.canvas === "true";
}

/** Left/Right step unless the event comes from the canvas region in Actual size. */
export function imageGalleryStepForKey(
  event: Pick<KeyboardEvent, "key" | "altKey" | "ctrlKey" | "metaKey" | "shiftKey">,
  actualSizeCanvas: boolean,
): ImageGalleryDirection | undefined {
  const { key } = event;
  if (event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return undefined;
  if (key !== "ArrowLeft" && key !== "ArrowRight") return undefined;
  if (actualSizeCanvas) return undefined;
  return key === "ArrowLeft" ? -1 : 1;
}
