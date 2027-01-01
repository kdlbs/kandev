"use client";

import {
  forwardRef,
  useLayoutEffect,
  useRef,
  useState,
  type ComponentPropsWithoutRef,
} from "react";
import {
  IconArrowUpRight,
  IconBan,
  IconCheck,
  IconCircle,
  IconCircleFilled,
  IconListCheck,
  IconX,
} from "@tabler/icons-react";
import {
  Drawer,
  DrawerContent,
  DrawerDescription,
  DrawerHeader,
  DrawerTitle,
  DrawerTrigger,
} from "@kandev/ui/drawer";
import { Popover, PopoverContent, PopoverTrigger } from "@kandev/ui/popover";
import { Tooltip, TooltipContent, TooltipTrigger } from "@kandev/ui/tooltip";
import { useTranslation } from "react-i18next";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { useDockviewStore } from "@/lib/state/dockview-store";
import { cn } from "@/lib/utils";
import { COMPOSER_STATUS_ACTION_CLASS } from "./composer-status-item";
import { getTodoProgress, resolveStatus, type TodoDisplayItem } from "./todo-progress";

const HEADER_ACTION_CLASS =
  "inline-flex shrink-0 cursor-pointer items-center justify-center gap-1 rounded px-1.5 text-muted-foreground transition-colors hover:bg-muted hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring";

function StatusIcon({ status, className }: { status: string; className?: string }) {
  switch (status) {
    case "completed":
      return <IconCheck className={cn("h-3.5 w-3.5 text-green-500", className)} />;
    case "in_progress":
      return <IconCircleFilled className={cn("h-3.5 w-3.5 text-blue-500", className)} />;
    case "failed":
      return <IconX className={cn("h-3.5 w-3.5 text-red-500", className)} />;
    case "cancelled":
      return <IconBan className={cn("h-3.5 w-3.5 text-muted-foreground", className)} />;
    default:
      return <IconCircle className={cn("h-3.5 w-3.5 text-muted-foreground/40", className)} />;
  }
}

function TodoRow({
  todo,
  current,
  touchTargets,
}: {
  todo: TodoDisplayItem;
  current: boolean;
  touchTargets: boolean;
}) {
  const { t } = useTranslation();
  const status = resolveStatus(todo);
  return (
    <li
      aria-current={current ? "step" : undefined}
      className={cn(
        "flex items-start gap-2 rounded-md px-2 text-[13px] leading-5 text-foreground",
        touchTargets ? "min-h-11 py-3" : "min-h-8 py-1.5",
        current && "bg-muted font-medium",
      )}
    >
      <StatusIcon status={status} className="mt-[3px] shrink-0" />
      <span
        className={cn(
          "min-w-0 flex-1 break-words",
          status === "completed" && "text-muted-foreground line-through",
          status === "cancelled" && "text-muted-foreground",
        )}
      >
        {todo.text}
      </span>
      {status === "cancelled" && (
        <span className="shrink-0 text-[11px] text-muted-foreground">{t("task:cancelled")}</span>
      )}
    </li>
  );
}

type TodoIndicatorContentProps = {
  todos: TodoDisplayItem[];
  /** Fills a hosting panel instead of capping the list for a small surface. */
  fillHeight?: boolean;
  touchTargets?: boolean;
  onOpenPanel?: () => void;
  onClose?: () => void;
};

function TodoIndicatorContent({
  todos,
  fillHeight = false,
  touchTargets = false,
  onOpenPanel,
  onClose,
}: TodoIndicatorContentProps) {
  const { t } = useTranslation();
  const listRef = useRef<HTMLUListElement>(null);
  const { completed, total, percent, currentIndex } = getTodoProgress(todos);

  // Only opening positions the list; live updates must not move the reader.
  useLayoutEffect(() => {
    const list = listRef.current;
    const current = list?.querySelector<HTMLElement>("[aria-current]");
    if (!list || !current) return;
    list.scrollTop = current.offsetTop - (list.clientHeight - current.offsetHeight) / 2;
  }, []);

  const actionClass = cn(HEADER_ACTION_CLASS, touchTargets ? "min-h-11 min-w-11" : "h-6");
  return (
    <div
      data-testid="todo-indicator-popover"
      className={cn("flex min-h-0 min-w-0 flex-col text-xs", fillHeight && "h-full")}
    >
      <div className={cn("shrink-0 border-b border-border/60 pb-2", touchTargets && "pb-2.5")}>
        <div
          className={cn("flex min-h-9 items-center gap-2 pl-3 pr-1.5", touchTargets && "min-h-11")}
        >
          <span className="font-medium text-foreground">{t("task:todos")}</span>
          <span className="min-w-0 flex-1 truncate text-muted-foreground">
            {t("task:todosCompleted", { completed, total })}
          </span>
          {onOpenPanel && (
            <button
              type="button"
              className={actionClass}
              onClick={onOpenPanel}
              aria-label={t("task:openTodosPanel")}
            >
              {t("common:open")} <IconArrowUpRight aria-hidden size={14} />
            </button>
          )}
          {onClose && (
            <button
              type="button"
              className={actionClass}
              onClick={onClose}
              aria-label={t("task:close")}
            >
              <IconX aria-hidden size={15} />
            </button>
          )}
        </div>
        <div className="mx-3 h-1.5 rounded-full bg-muted/70">
          <div
            className="h-full rounded-full bg-primary/80 transition-[width]"
            style={{ width: `${percent}%` }}
          />
        </div>
      </div>
      <ul
        ref={listRef}
        data-vaul-no-drag
        className={cn(
          "relative overflow-y-auto overscroll-contain p-1",
          fillHeight && "min-h-0 flex-1",
          !fillHeight && !touchTargets && "max-h-56",
          touchTargets &&
            "max-h-[min(22rem,50dvh)] p-1.5 pb-[calc(0.5rem+env(safe-area-inset-bottom,0px))]",
        )}
      >
        {todos.map((todo, index) => (
          <TodoRow
            key={index}
            todo={todo}
            current={index === currentIndex}
            touchTargets={touchTargets}
          />
        ))}
      </ul>
    </div>
  );
}

type TodoIndicatorButtonProps = {
  completed: number;
  total: number;
  open: boolean;
} & ComponentPropsWithoutRef<"button">;

const TodoIndicatorTrigger = forwardRef<HTMLButtonElement, TodoIndicatorButtonProps>(
  function TodoIndicatorTrigger({ completed, total, open, ...buttonProps }, ref) {
    const { t } = useTranslation();
    const allComplete = completed === total;
    return (
      <button
        {...buttonProps}
        ref={ref}
        type="button"
        data-testid="todo-indicator"
        aria-label={t("task:todosChipLabel", { completed, total, count: total })}
        aria-expanded={open}
        className={cn(
          COMPOSER_STATUS_ACTION_CLASS,
          open && "bg-muted text-foreground ring-1 ring-foreground/10",
          allComplete && "text-green-500 hover:text-green-400",
        )}
      >
        {allComplete ? <IconCheck aria-hidden /> : <IconListCheck aria-hidden />}
        <span>{t("task:todosChip", { completed, total, count: total })}</span>
      </button>
    );
  },
);

type DisclosureProps = {
  todos: TodoDisplayItem[];
  open: boolean;
  onOpenChange: (open: boolean) => void;
};

function TodoDrawer({ todos, open, onOpenChange }: DisclosureProps) {
  const { t } = useTranslation();
  const { completed, total } = getTodoProgress(todos);
  return (
    <Drawer autoFocus open={open} onOpenChange={onOpenChange}>
      <DrawerTrigger asChild>
        <TodoIndicatorTrigger completed={completed} total={total} open={open} />
      </DrawerTrigger>
      <DrawerContent
        data-testid="todo-indicator-drawer"
        className="max-h-[min(75dvh,calc(100dvh-env(safe-area-inset-bottom)))]"
      >
        <DrawerHeader className="sr-only">
          <DrawerTitle>{t("task:todos")}</DrawerTitle>
          <DrawerDescription>{t("task:todosCompleted", { completed, total })}</DrawerDescription>
        </DrawerHeader>
        <TodoIndicatorContent todos={todos} touchTargets onClose={() => onOpenChange(false)} />
      </DrawerContent>
    </Drawer>
  );
}

function TodoPopover({
  todos,
  open,
  onOpenChange,
  canOpenPanel,
}: DisclosureProps & { canOpenPanel: boolean }) {
  const [previewing, setPreviewing] = useState(false);
  const hasWorkbench = useDockviewStore((state) => state.api !== null);
  const { completed, total, currentIndex } = getTodoProgress(todos);
  const current = todos[currentIndex];

  const openPanel = () => {
    onOpenChange(false);
    useDockviewStore.getState().addTodosPanel();
  };

  return (
    <Popover open={open} onOpenChange={onOpenChange}>
      <Tooltip open={previewing && !open} onOpenChange={setPreviewing}>
        <TooltipTrigger asChild>
          <PopoverTrigger asChild>
            <TodoIndicatorTrigger completed={completed} total={total} open={open} />
          </PopoverTrigger>
        </TooltipTrigger>
        {current && (
          <TooltipContent side="top" align="start" className="max-w-[280px]">
            <span className="line-clamp-2">{current.text}</span>
          </TooltipContent>
        )}
      </Tooltip>
      <PopoverContent
        side="top"
        align="start"
        sideOffset={6}
        collisionPadding={8}
        className="w-80 max-w-[calc(100vw-1rem)] gap-0 p-0 shadow-lg"
      >
        <TodoIndicatorContent
          todos={todos}
          onOpenPanel={hasWorkbench && canOpenPanel ? openPanel : undefined}
        />
      </PopoverContent>
    </Popover>
  );
}

type TodoIndicatorProps = {
  todos: TodoDisplayItem[];
  /** True when a Todos panel added now would show this list and stay open. */
  canOpenPanel?: boolean;
};

function TodoDisclosure({ todos, canOpenPanel = false }: TodoIndicatorProps) {
  const { isMobile, isFinePointer } = useResponsiveBreakpoint();
  const [open, setOpen] = useState(false);
  const props = { todos, open, onOpenChange: setOpen };
  if (isMobile || !isFinePointer) return <TodoDrawer {...props} />;
  return <TodoPopover {...props} canOpenPanel={canOpenPanel} />;
}

export function TodoIndicator(props: TodoIndicatorProps) {
  if (getTodoProgress(props.todos).total === 0) return null;
  return <TodoDisclosure {...props} />;
}

export { StatusIcon, TodoIndicatorContent };
export type { TodoDisplayItem };
