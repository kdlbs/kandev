import { useLayoutEffect, useRef, useState, type ReactNode } from "react";
import { IconArrowLeft, IconX } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import {
  Drawer,
  DrawerContent,
  DrawerDescription,
  DrawerHeader,
  DrawerTitle,
} from "@kandev/ui/drawer";
import { Button } from "@kandev/ui/button";
import { ActionSheetContext, type ActionSheetPage } from "./task-action-sheet-items";

function useOverflowCue(body: HTMLDivElement | null, content: HTMLDivElement | null) {
  const [moreBelow, setMoreBelow] = useState(false);
  useLayoutEffect(() => {
    if (!body || !content) return;
    const update = () => setMoreBelow(body.scrollHeight - body.scrollTop - body.clientHeight > 1);
    const observer = new ResizeObserver(update);
    observer.observe(body);
    observer.observe(content);
    body.addEventListener("scroll", update, { passive: true });
    update();
    return () => {
      observer.disconnect();
      body.removeEventListener("scroll", update);
    };
  }, [body, content]);
  return moreBelow;
}

function useActionSheetPages(
  body: HTMLDivElement | null,
  outlet: HTMLDivElement | null,
  heading: React.RefObject<HTMLHeadingElement | null>,
) {
  const [pages, setPages] = useState<ActionSheetPage[]>([]);
  const restore = useRef<ActionSheetPage | undefined>(undefined);
  const page = pages.at(-1);

  const enter = (next: Omit<ActionSheetPage, "scrollTop">) => {
    setPages([...pages, { ...next, scrollTop: body?.scrollTop ?? 0 }]);
  };
  const back = () => {
    restore.current = page;
    setPages(pages.slice(0, -1));
  };
  useLayoutEffect(() => {
    if (!body) return;
    const previous = restore.current;
    restore.current = undefined;
    body.scrollTop = previous?.scrollTop ?? 0;
    const invoker = previous?.invoker;
    if (invoker?.isConnected && !invoker.disabled) invoker.focus({ preventScroll: true });
    if (!invoker || document.activeElement !== invoker)
      heading.current?.focus({ preventScroll: true });
  }, [body, page]);
  useLayoutEffect(() => {
    if (!page || !outlet) return;
    const reconcile = () => {
      if (!outlet.querySelector(`[data-action-sheet-page="${page.id}"]`)) {
        setPages((current) => current.filter((entry) => entry.id !== page.id));
      }
    };
    reconcile();
    const observer = new MutationObserver(reconcile);
    observer.observe(outlet, { childList: true });
    return () => observer.disconnect();
  }, [outlet, page]);

  return { page, pages, enter, back };
}

export function TaskActionSheet({
  taskTitle,
  onClose,
  onCloseAutoFocus,
  children,
}: {
  taskTitle: string;
  onClose: () => void;
  onCloseAutoFocus: (event: Event) => void;
  children: ReactNode;
}) {
  const heading = useRef<HTMLHeadingElement>(null);
  const [body, setBody] = useState<HTMLDivElement | null>(null);
  const [content, setContent] = useState<HTMLDivElement | null>(null);
  const [outlet, setOutlet] = useState<HTMLDivElement | null>(null);
  const { page, pages, enter, back } = useActionSheetPages(body, outlet, heading);
  const moreBelow = useOverflowCue(body, content);

  return (
    <Drawer
      open
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
    >
      <DrawerContent
        data-testid="sidebar-task-action-sheet"
        className="min-w-0 !max-h-[min(80dvh,calc(100dvh-16px-env(safe-area-inset-bottom,0px)))] !z-[60] outline-none"
        onClick={(event) => event.stopPropagation()}
        onCloseAutoFocus={onCloseAutoFocus}
        onOpenAutoFocus={(event) => {
          event.preventDefault();
          heading.current?.focus({ preventScroll: true });
        }}
        onEscapeKeyDown={(event) => {
          if (!page) return;
          event.preventDefault();
          back();
        }}
      >
        <div
          data-testid="sidebar-task-action-panel"
          className="flex min-h-0 flex-col overflow-hidden rounded-xl bg-background"
        >
          <ActionSheetHeader
            heading={heading}
            taskTitle={taskTitle}
            page={page}
            onBack={back}
            onClose={onClose}
          />
          <div className="relative flex min-h-0 flex-1 flex-col">
            <div
              ref={setBody}
              data-testid="sidebar-task-action-scroll"
              className="min-h-0 flex-1 overflow-x-hidden overflow-y-auto overscroll-contain px-2 pb-[max(0.5rem,env(safe-area-inset-bottom))] pt-1"
            >
              <div ref={setContent}>
                <ActionSheetContext.Provider
                  value={{ pageIds: pages.map(({ id }) => id), outlet, enter, close: onClose }}
                >
                  <div hidden={!!page}>{children}</div>
                  <div ref={setOutlet} />
                </ActionSheetContext.Provider>
              </div>
            </div>
            {moreBelow && (
              <div
                aria-hidden
                data-testid="sidebar-task-action-scroll-cue"
                className="pointer-events-none absolute inset-x-0 bottom-0 h-4 bg-linear-to-t from-background to-transparent"
              />
            )}
          </div>
        </div>
      </DrawerContent>
    </Drawer>
  );
}

function ActionSheetHeader({
  heading,
  taskTitle,
  page,
  onBack,
  onClose,
}: {
  heading: React.Ref<HTMLHeadingElement>;
  taskTitle: string;
  page: ActionSheetPage | undefined;
  onBack: () => void;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  return (
    <DrawerHeader className="shrink-0 gap-0 border-b px-3 py-1 text-left">
      <div className="flex min-w-0 items-center gap-2">
        {page && <SheetControl label={t("common:back")} onClick={onBack} back />}
        <DrawerTitle
          ref={heading}
          tabIndex={-1}
          className="min-w-0 flex-1 truncate text-start text-base outline-none"
        >
          {page?.title || t("task:taskActions")}
        </DrawerTitle>
        <SheetControl label={t("common:close")} onClick={onClose} />
      </div>
      <DrawerDescription className="truncate pb-2 text-start">{taskTitle}</DrawerDescription>
    </DrawerHeader>
  );
}

function SheetControl({
  label,
  onClick,
  back,
}: {
  label: string;
  onClick: () => void;
  back?: boolean;
}) {
  const Icon = back ? IconArrowLeft : IconX;
  return (
    <Button
      type="button"
      variant="ghost"
      size="icon"
      className="size-11 shrink-0 cursor-pointer"
      aria-label={label}
      onClick={onClick}
    >
      <Icon className={back ? "size-5 rtl:rotate-180" : "size-5"} aria-hidden />
    </Button>
  );
}
