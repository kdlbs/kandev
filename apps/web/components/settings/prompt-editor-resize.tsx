"use client";

import {
  useRef,
  useState,
  useSyncExternalStore,
  type KeyboardEvent,
  type PointerEvent,
} from "react";
import { useTranslation } from "react-i18next";

const MIN_HEIGHT = 100;
const AUTO_MAX_HEIGHT = 400;
const MANUAL_MAX_VIEWPORT_RATIO = 0.8;
const KEYBOARD_STEP = 16;

// Never below the auto-fit limit, so a manual resize cannot shrink a fitted editor.
function manualMaxHeight() {
  return Math.max(AUTO_MAX_HEIGHT, Math.round(window.innerHeight * MANUAL_MAX_VIEWPORT_RATIO));
}

function subscribeToViewport(onChange: () => void) {
  window.addEventListener("resize", onChange);
  return () => window.removeEventListener("resize", onChange);
}

function clamp(height: number, maximum: number) {
  return Math.min(Math.max(height, MIN_HEIGHT), maximum);
}

/** Fits the editor to its content until the user picks a height. */
export function usePromptEditorHeight() {
  const [contentHeight, setContentHeight] = useState(MIN_HEIGHT);
  const [manualHeight, setManualHeight] = useState<number | null>(null);
  const maxHeight = useSyncExternalStore(
    subscribeToViewport,
    manualMaxHeight,
    () => AUTO_MAX_HEIGHT,
  );
  const height =
    manualHeight === null ? clamp(contentHeight, AUTO_MAX_HEIGHT) : clamp(manualHeight, maxHeight);

  return {
    height,
    maxHeight,
    setContentHeight,
    resize: (next: number) => setManualHeight(clamp(next, maxHeight)),
    reset: () => setManualHeight(null),
  };
}

type PromptEditorResizeHandleProps = {
  height: number;
  maxHeight: number;
  onResize: (height: number) => void;
  onReset: () => void;
};

export function PromptEditorResizeHandle({
  height,
  maxHeight,
  onResize,
  onReset,
}: PromptEditorResizeHandleProps) {
  const { t } = useTranslation();
  const drag = useRef<{ pointerId: number; y: number; height: number; moved: boolean } | null>(
    null,
  );

  const onPointerDown = (event: PointerEvent<HTMLDivElement>) => {
    if (event.button !== 0 || !event.isPrimary) return;
    event.preventDefault();
    event.currentTarget.setPointerCapture?.(event.pointerId);
    drag.current = { pointerId: event.pointerId, y: event.clientY, height, moved: false };
  };
  const onPointerMove = (event: PointerEvent<HTMLDivElement>) => {
    const start = drag.current;
    if (start?.pointerId !== event.pointerId) return;
    // A press without movement must not end auto fit.
    if (!start.moved && event.clientY === start.y) return;
    start.moved = true;
    onResize(start.height + event.clientY - start.y);
  };
  const endDrag = (event: PointerEvent<HTMLDivElement>) => {
    if (drag.current?.pointerId === event.pointerId) drag.current = null;
  };
  const onKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    if (event.key === "Enter") onReset();
    else if (event.key === "ArrowUp") onResize(height - KEYBOARD_STEP);
    else if (event.key === "ArrowDown") onResize(height + KEYBOARD_STEP);
    else return;
    event.preventDefault();
  };

  return (
    <div
      role="separator"
      aria-orientation="horizontal"
      aria-label={t("settings:promptEditorResize")}
      aria-valuemin={MIN_HEIGHT}
      aria-valuemax={maxHeight}
      aria-valuenow={height}
      tabIndex={0}
      data-testid="prompt-editor-resize-handle"
      onPointerDown={onPointerDown}
      onPointerMove={onPointerMove}
      onPointerUp={endDrag}
      onPointerCancel={endDrag}
      onLostPointerCapture={endDrag}
      onDoubleClick={onReset}
      onKeyDown={onKeyDown}
      className="group flex h-3 cursor-ns-resize touch-none items-center justify-center border-t border-border/50 outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring [@media(pointer:coarse)]:h-11"
    >
      <span
        aria-hidden="true"
        className="h-1 w-10 rounded-full bg-border transition-colors group-hover:bg-muted-foreground/60"
      />
    </div>
  );
}
