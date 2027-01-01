"use client";
import { useSidebarViewTransition } from "@/hooks/domains/sidebar/use-sidebar-view-transition";

import { selectSidebarViews } from "@/lib/state/slices/ui/sidebar-workspace-state";

import { useCallback, useRef, type PointerEvent } from "react";
import {
  DndContext,
  MouseSensor,
  TouchSensor,
  closestCenter,
  type DragEndEvent,
  useSensor,
  useSensors,
} from "@dnd-kit/core";
import { SortableContext, horizontalListSortingStrategy, useSortable } from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";
import { useAppStore } from "@/components/state-provider";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import type { SidebarView } from "@/lib/state/slices/ui/sidebar-view-types";
import { cn } from "@/lib/utils";
import { sidebarViewName } from "@/lib/state/slices/ui/sidebar-view-builtins";
import { useTranslation } from "react-i18next";

const DRAG_ACTIVATION_DISTANCE = 8;
const TOUCH_DRAG_DELAY_MS = 250;
const TOUCH_DRAG_TOLERANCE = 5;

export function SidebarViewChips({
  workspaceId,
  onViewSelect,
}: {
  workspaceId?: string | null;
  onViewSelect?: (viewId: string) => void;
} = {}) {
  const views = useAppStore((s) => selectSidebarViews(s, workspaceId).views);
  const activeViewId = useAppStore((s) => selectSidebarViews(s, workspaceId).activeViewId);
  const { isMobile } = useResponsiveBreakpoint();
  const setActive = useAppStore((s) => s.setSidebarActiveView);
  const reorderViews = useAppStore((s) => s.reorderSidebarViews);
  // Use MouseSensor (not PointerSensor) deliberately: this chip row lives in an
  // overflow-x-auto container, and PointerSensor also captures touch via
  // pointer events, where its 8px distance activates before TouchSensor's delay
  // and hijacks swipe-scroll. MouseSensor + TouchSensor keep the input streams
  // separate so a quick touch swipe scrolls natively while a press-and-hold
  // starts a drag. Trade-off: pen/stylus drag falls back to tap-to-select.
  const sensors = useSensors(
    useSensor(MouseSensor, { activationConstraint: { distance: DRAG_ACTIVATION_DISTANCE } }),
    useSensor(TouchSensor, {
      activationConstraint: { delay: TOUCH_DRAG_DELAY_MS, tolerance: TOUCH_DRAG_TOLERANCE },
    }),
  );

  const handleDragEnd = useCallback(
    (event: DragEndEvent) => {
      const { active, over } = event;
      if (!over || active.id === over.id) return;
      reorderViews(String(active.id), String(over.id));
    },
    [reorderViews],
  );

  return (
    <DndContext sensors={sensors} collisionDetection={closestCenter} onDragEnd={handleDragEnd}>
      <SortableContext
        items={views.map((view) => view.id)}
        strategy={horizontalListSortingStrategy}
      >
        <div
          className="mr-1 flex min-w-0 flex-1 items-center gap-1 overflow-x-auto md:mr-0"
          data-testid="sidebar-view-chip-row"
        >
          {views.map((view) => (
            <SidebarViewChip
              key={view.id}
              view={view}
              active={view.id === activeViewId}
              isMobile={isMobile}
              onSelect={() => {
                onViewSelect?.(view.id);
                setActive(view.id);
              }}
            />
          ))}
        </div>
      </SortableContext>
    </DndContext>
  );
}

function SidebarViewChip({
  view,
  active,
  isMobile,
  onSelect,
}: {
  view: SidebarView;
  active: boolean;
  isMobile: boolean;
  onSelect: () => void;
}) {
  const { t } = useTranslation();
  const { pending } = useSidebarViewTransition();
  const { attributes, listeners, setNodeRef, transform, transition, isDragging } = useSortable({
    id: view.id,
    disabled: pending,
  });
  const sortableAttributes = {
    ...attributes,
    role: undefined,
    "aria-roledescription": undefined,
  };
  const pointerStartRef = useRef<{ x: number; y: number } | null>(null);
  const pointerMovedRef = useRef(false);
  const skipNextClickRef = useRef(false);
  const style = {
    transform: CSS.Transform.toString(transform),
    transition,
    opacity: isDragging ? 0.5 : undefined,
  };
  const resetPointerState = useCallback(() => {
    pointerStartRef.current = null;
    pointerMovedRef.current = false;
  }, []);
  const handlePointerDownCapture = useCallback((event: PointerEvent<HTMLButtonElement>) => {
    pointerStartRef.current = { x: event.clientX, y: event.clientY };
    pointerMovedRef.current = false;
  }, []);
  const handlePointerMoveCapture = useCallback((event: PointerEvent<HTMLButtonElement>) => {
    const start = pointerStartRef.current;
    if (!start) return;
    const distance = Math.hypot(event.clientX - start.x, event.clientY - start.y);
    if (distance >= DRAG_ACTIVATION_DISTANCE) pointerMovedRef.current = true;
  }, []);
  const handlePointerUpCapture = useCallback(() => {
    const shouldSelect = pointerStartRef.current && !pointerMovedRef.current;
    resetPointerState();
    if (!shouldSelect) return;
    skipNextClickRef.current = true;
    window.setTimeout(() => {
      skipNextClickRef.current = false;
    }, 0);
    onSelect();
  }, [onSelect, resetPointerState]);
  const handleClick = useCallback(() => {
    if (skipNextClickRef.current) {
      skipNextClickRef.current = false;
      return;
    }
    onSelect();
  }, [onSelect]);

  return (
    <button
      ref={setNodeRef}
      style={style}
      type="button"
      disabled={pending}
      aria-busy={pending || undefined}
      {...sortableAttributes}
      {...listeners}
      onPointerDownCapture={handlePointerDownCapture}
      onPointerMoveCapture={handlePointerMoveCapture}
      onPointerUpCapture={handlePointerUpCapture}
      onPointerCancelCapture={resetPointerState}
      data-testid="sidebar-view-chip"
      data-view-id={view.id}
      data-active={active}
      aria-pressed={active}
      className={cn(
        "relative flex shrink-0 cursor-pointer items-center rounded-sm text-left font-medium transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring active:cursor-grabbing",
        isMobile ? "h-11 min-w-11 px-2.5 text-xs" : "h-6 px-2 text-[11px]",
        active
          ? "text-foreground after:absolute after:inset-x-2 after:bottom-1 after:h-0.5 after:rounded-full after:bg-primary"
          : "text-muted-foreground hover:text-foreground",
        isDragging && "z-50 cursor-grabbing",
      )}
      title={sidebarViewName(view, t)}
      onClick={handleClick}
    >
      <span className="block max-w-[120px] truncate">{sidebarViewName(view, t)}</span>
    </button>
  );
}
