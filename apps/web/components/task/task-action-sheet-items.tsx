import { createContext, useContext, useId, type ComponentProps, type MouseEvent } from "react";
import { createPortal } from "react-dom";
import { IconCheck, IconChevronRight } from "@tabler/icons-react";
import * as Menu from "@kandev/ui/context-menu";
import { cn } from "@/lib/utils";

export type ActionSheetPage = {
  id: string;
  title: string;
  invoker: HTMLButtonElement;
  scrollTop: number;
};

export const ActionSheetContext = createContext<{
  pageIds: readonly string[];
  outlet: HTMLElement | null;
  enter: (page: Omit<ActionSheetPage, "scrollTop">) => void;
  close: () => void;
} | null>(null);

const BranchContext = createContext("");
const RadioValue = createContext<string | undefined>(undefined);

const rowClass =
  "flex min-h-11 w-full min-w-0 items-center gap-2 rounded-md px-2 py-2 text-start text-sm " +
  "focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring enabled:active:bg-muted " +
  "disabled:opacity-50 [@media(hover:hover)]:enabled:hover:bg-muted [&_svg]:shrink-0";

type ItemProps = Omit<ComponentProps<typeof Menu.ContextMenuItem>, "onClick"> & {
  "data-testid"?: string;
  onClick?: (event: MouseEvent<HTMLElement>) => void;
};

export function ContextMenuItem(props: ItemProps) {
  const sheet = useContext(ActionSheetContext);
  if (!sheet) return <Menu.ContextMenuItem {...props} />;

  const { children, className, disabled, onClick, onSelect, variant } = props;
  return (
    <button
      type="button"
      disabled={disabled}
      aria-label={props["aria-label"]}
      aria-current={props["aria-current"]}
      data-testid={props["data-testid"]}
      className={cn(rowClass, variant === "destructive" && "text-destructive", className)}
      onClick={(event) => {
        onClick?.(event);
        if (event.defaultPrevented) return;
        const selection = new Event("select", { cancelable: true });
        onSelect?.(selection);
        if (!selection.defaultPrevented) sheet.close();
      }}
    >
      {children}
    </button>
  );
}

export function ContextMenuSeparator(props: ComponentProps<typeof Menu.ContextMenuSeparator>) {
  const sheet = useContext(ActionSheetContext);
  return sheet ? <hr className="my-1 border-border" /> : <Menu.ContextMenuSeparator {...props} />;
}

export function ContextMenuSub(props: ComponentProps<typeof Menu.ContextMenuSub>) {
  const sheet = useContext(ActionSheetContext);
  const id = useId();
  if (!sheet) return <Menu.ContextMenuSub {...props} />;
  return <BranchContext.Provider value={id}>{props.children}</BranchContext.Provider>;
}

type TriggerProps = ComponentProps<typeof Menu.ContextMenuSubTrigger> & {
  "data-testid"?: string;
  phonePrimaryAction?: () => void;
  phoneOptionsLabel?: string;
};

export function ContextMenuSubTrigger({
  phonePrimaryAction,
  phoneOptionsLabel,
  ...props
}: TriggerProps) {
  const sheet = useContext(ActionSheetContext);
  const id = useContext(BranchContext);
  if (!sheet) return <Menu.ContextMenuSubTrigger {...props} />;

  const enter = (invoker: HTMLButtonElement) => {
    const title = invoker.getAttribute("aria-label") ?? invoker.textContent?.trim() ?? "";
    sheet.enter({ id, title, invoker });
  };
  if (phonePrimaryAction) {
    return (
      <div className="flex items-center">
        <button
          type="button"
          className={cn(rowClass, "flex-1")}
          disabled={props.disabled}
          data-testid={props["data-testid"]}
          onClick={phonePrimaryAction}
        >
          {props.children}
        </button>
        <button
          type="button"
          className={cn(rowClass, "size-11 w-11 shrink-0 justify-center")}
          disabled={props.disabled}
          aria-label={phoneOptionsLabel}
          onClick={(event) => enter(event.currentTarget)}
        >
          <IconChevronRight className="rtl:rotate-180" size={16} aria-hidden />
        </button>
      </div>
    );
  }
  return (
    <button
      type="button"
      className={cn(rowClass, props.className)}
      disabled={props.disabled}
      aria-label={props["aria-label"]}
      data-testid={props["data-testid"]}
      onClick={(event) => enter(event.currentTarget)}
    >
      {props.children}
      <IconChevronRight className="ms-auto rtl:rotate-180" size={16} aria-hidden />
    </button>
  );
}

export function ContextMenuSubContent(props: ComponentProps<typeof Menu.ContextMenuSubContent>) {
  const sheet = useContext(ActionSheetContext);
  const id = useContext(BranchContext);
  if (!sheet) return <Menu.ContextMenuSubContent {...props} />;
  if (!sheet.outlet || !sheet.pageIds.includes(id)) return null;
  // Keep the active branch mounted while a child page is open.
  return createPortal(
    <div hidden={sheet.pageIds.at(-1) !== id} data-action-sheet-page={id}>
      {props.children}
    </div>,
    sheet.outlet,
  );
}

export function ContextMenuRadioGroup(props: ComponentProps<typeof Menu.ContextMenuRadioGroup>) {
  const sheet = useContext(ActionSheetContext);
  if (!sheet) return <Menu.ContextMenuRadioGroup {...props} />;
  return <RadioValue.Provider value={props.value}>{props.children}</RadioValue.Provider>;
}

export function ContextMenuRadioItem(props: ComponentProps<typeof Menu.ContextMenuRadioItem>) {
  const sheet = useContext(ActionSheetContext);
  const checked = useContext(RadioValue) === props.value;
  if (!sheet) return <Menu.ContextMenuRadioItem {...props} />;
  const { children, onSelect, disabled, className } = props;
  return (
    <button
      type="button"
      disabled={disabled}
      className={cn(rowClass, className)}
      aria-pressed={checked}
      onClick={() => {
        onSelect?.(new Event("select"));
        sheet.close();
      }}
    >
      {children}
      {checked && <IconCheck className="ms-auto" size={16} aria-hidden />}
    </button>
  );
}
