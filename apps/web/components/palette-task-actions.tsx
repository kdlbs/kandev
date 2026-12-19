import { useLayoutEffect, useRef, useState, type KeyboardEvent } from "react";
import { useTranslation } from "react-i18next";
import { IconArrowLeft, IconChevronRight, IconCornerDownLeft } from "@tabler/icons-react";
import { Command, CommandItem, CommandInput, CommandList } from "@kandev/ui/command";
import { PopoverContent } from "@kandev/ui/popover";
import { Kbd } from "@kandev/ui/kbd";
import {
  getCommandSearchTerms,
  scoreCommandSearch,
  sortCommandsForSearch,
} from "@/lib/commands/search";
import type { CommandItem as Action } from "@/lib/commands/types";
import { isCompositionEvent } from "@/lib/keyboard/utils";
import { workflowMoveShortcutLabel } from "./task/use-workflow-move-submit";

type Frame = { parent?: string; query: string; value: string; scroll: number };
const initial: Frame = { query: "", value: "", scroll: 0 };

function resolveActionLevel(items: Action[], frames: Frame[]) {
  let depth = 0;
  let label;
  for (const frame of frames.slice(1)) {
    const parent = items.find((item) => item.id === frame.parent && !item.disabled);
    if (!parent?.children?.length) break;
    items = parent.children;
    label = parent.label;
    depth++;
  }
  const { query, value } = frames[depth];
  if (query.trim()) {
    items = sortCommandsForSearch(
      items.filter(
        (item) =>
          item.id === "retry" ||
          scoreCommandSearch(item.id, query, getCommandSearchTerms(item)) > 0,
      ),
      query,
    );
  }
  const selected =
    items.find((item) => item.id === value && !item.disabled) ??
    items.find((item) => !item.disabled);
  return { items, selected, depth, label };
}

type Props = {
  title: string;
  workflow?: string;
  items: Action[];
  onNestingChange?: (open: boolean) => void;
  status?: string;
  shortcut: (event: React.KeyboardEvent) => void;
  restore: (event: Event) => void;
  dispatch: (action: () => void) => void;
};

function useActionLevel({ items, dispatch, onNestingChange }: Props) {
  const [frames, setFrames] = useState([initial]);
  const input = useRef<HTMLInputElement>(null);
  const list = useRef<HTMLDivElement>(null);
  const consumed = useRef(false);
  const level = resolveActionLevel(items, frames);
  const { depth, selected } = level;
  const frame = frames[depth];
  function update(patch: Partial<Frame>) {
    setFrames((prev) => [...prev.slice(0, depth), { ...prev[depth], ...patch }]);
  }
  useLayoutEffect(() => {
    if (frames.length > depth + 1) setFrames(frames.slice(0, depth + 1));
  }, [frames, depth]);
  useLayoutEffect(() => {
    input.current?.focus({ preventScroll: true });
    const element = list.current;
    if (!element) return;
    element.scrollTop = frame.scroll;
    // CommandList resets scroll when cmdk synchronizes the restored search.
    if (!frame.scroll) return;
    const restore = requestAnimationFrame(() => {
      element.scrollTop = frame.scroll;
    });
    return () => cancelAnimationFrame(restore);
  }, [depth, frame.scroll, frame.query]);
  function activate(id: string, immediate = false) {
    const item = level.items.find((option) => option.id === id);
    if (!item || item.disabled || consumed.current) return;
    if (item.children?.length) {
      onNestingChange?.(id === "task-nest");
      setFrames([
        ...frames.slice(0, depth),
        { ...frame, value: id, scroll: list.current?.scrollTop ?? 0 },
        { ...initial, parent: id },
      ]);
      return;
    }
    const action = immediate ? item.immediateAction : item.action;
    if (!action) return;
    if (item.id === "retry") {
      action();
      return;
    }
    consumed.current = true;
    dispatch(action);
  }
  function keyDown(event: KeyboardEvent) {
    if (event.defaultPrevented || event.key !== "Enter") return;
    if (isCompositionEvent(event.nativeEvent)) {
      event.stopPropagation();
      return;
    }
    event.preventDefault();
    event.stopPropagation();
    if (!event.repeat && selected) activate(selected.id, event.metaKey || event.ctrlKey);
  }
  return {
    ...level,
    frame,
    input,
    list,
    activate,
    update,
    keyDown,
    back: () => {
      onNestingChange?.(false);
      setFrames(frames.slice(0, depth));
    },
  };
}

function ActionRow({
  item,
  title,
  activate,
}: {
  item: Action;
  title: string;
  activate: (id: string) => void;
}) {
  return (
    <CommandItem
      value={item.id}
      disabled={item.disabled}
      onSelect={() => activate(item.id)}
      className="cursor-pointer [@media(pointer:coarse)]:min-h-11 [&>svg:last-child]:hidden"
    >
      {item.icon}
      <span className={item.destructive ? "truncate text-destructive" : "truncate"}>
        {item.label}
      </span>
      <span className="ml-auto flex min-w-0 items-center gap-1 text-muted-foreground">
        {item.context && item.context !== title && <span className="truncate">{item.context}</span>}
        {item.children?.length ? <IconChevronRight /> : null}
        {item.id === "open" && (
          <Kbd>
            <IconCornerDownLeft />
          </Kbd>
        )}
        {item.immediateAction && <Kbd>{workflowMoveShortcutLabel()}</Kbd>}
      </span>
    </CommandItem>
  );
}

export function PaletteTaskActions(props: Props) {
  const { t } = useTranslation();
  const level = useActionLevel(props);
  const { depth, frame, selected, items, back } = level;
  const name = t("task:taskActions") + " · " + props.title;
  return (
    <PopoverContent
      data-palette-actions-scope
      onKeyDownCapture={props.shortcut}
      data-testid="palette-task-actions"
      aria-label={name}
      side="top"
      align="end"
      collisionPadding={12}
      sideOffset={6}
      className="w-80 max-w-[calc(100vw-1.5rem)] h-[min(22rem,var(--radix-popover-content-available-height))] gap-0 rounded-xl p-0 shadow-xl motion-reduce:animate-none"
      onOpenAutoFocus={(event) => {
        event.preventDefault();
        level.input.current?.focus();
      }}
      onCloseAutoFocus={props.restore}
      onEscapeKeyDown={(event) => {
        if (depth) {
          event.preventDefault();
          back();
        }
      }}
    >
      <div className="flex min-h-8 shrink-0 items-center gap-1 px-3 pt-1 text-xs">
        {depth > 0 && (
          <button
            type="button"
            aria-label={t("common:back")}
            onClick={back}
            className="-ml-1 grid size-7 shrink-0 cursor-pointer place-items-center rounded hover:bg-muted focus-visible:ring-2 [@media(pointer:coarse)]:size-11"
          >
            <IconArrowLeft className="size-4" />
          </button>
        )}
        <span className="min-w-0 flex-1 truncate font-medium" title={props.title}>
          {props.title}
        </span>
        <span className="ml-auto max-w-[42%] truncate text-muted-foreground">
          {level.label ?? props.workflow}
        </span>
      </div>
      <Command
        loop
        label={name}
        shouldFilter={false}
        vimBindings={false}
        value={selected?.id ?? ""}
        className="min-h-0 flex-1 pt-0"
        onValueChange={(value) => level.update({ value })}
        onKeyDownCapture={level.keyDown}
      >
        <CommandInput
          ref={level.input}
          aria-label={t("task:searchActions")}
          placeholder={t("task:searchActions")}
          value={frame.query}
          onValueChange={(query) => level.update({ query, value: "", scroll: 0 })}
        />
        <CommandList ref={level.list} className="mt-1 min-h-0 max-h-none flex-1 overscroll-contain">
          {items.map((item, index) => (
            <div
              key={item.id}
              className={
                !frame.query && index > 0 && item.group !== items[index - 1].group
                  ? "mt-1 border-t pt-1"
                  : undefined
              }
            >
              <ActionRow item={item} title={props.title} activate={level.activate} />
            </div>
          ))}
          {(props.status || !items.length) && (
            <div role="status" className="px-3 py-4 text-center text-xs text-muted-foreground">
              {props.status ?? t("task:noMatchingActions")}
            </div>
          )}
        </CommandList>
      </Command>
    </PopoverContent>
  );
}
