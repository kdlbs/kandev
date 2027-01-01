"use client";

import { memo, useState, type KeyboardEvent, type ReactNode, type Ref } from "react";
import { IconChevronDown, IconLoader2, IconX } from "@tabler/icons-react";

import { cn } from "@/lib/utils";
import { prioritizeSelectedOption } from "@/lib/utils/selector-options";
import { Button } from "@kandev/ui/button";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandList,
  CommandSeparator,
} from "@kandev/ui/command";
import { Popover, PopoverContent, PopoverTrigger } from "@kandev/ui/popover";
import {
  Drawer,
  DrawerClose,
  DrawerContent,
  DrawerHeader,
  DrawerTitle,
  DrawerTrigger,
} from "@kandev/ui/drawer";
import { Tooltip, TooltipContent, TooltipTrigger } from "@kandev/ui/tooltip";
import { useTaskCreateDialogPopoverContainer } from "@/hooks/use-task-create-dialog-popover-container";
import { t } from "@/lib/i18n";
import { defaultFilter } from "cmdk";
import { ComboboxOptionItem } from "./combobox-option-item";

export type ComboboxOption = {
  value: string;
  label: string;
  group?: string;
  description?: string;
  recoveryEstimate?: import("@/lib/types/http").RecoveryEstimate | null;
  keywords?: string[];
  renderLabel?: () => React.ReactNode;
  /** Optional label renderer for the selected value inside the trigger. */
  renderTriggerLabel?: () => React.ReactNode;
  /** Optional help action rendered beside this option, outside its selectable item. */
  renderOptionAction?: () => React.ReactNode;
  /** When true the option renders dimmed and isn't selectable. */
  disabled?: boolean;
  /** Tooltip shown on hover when disabled is true. */
  disabledReason?: string;
};

// Custom filter compatible with cmdk's `<Command filter>` prop.
// Returns a number in [0, 1]; >0 means the option is included, sorted desc.
export type ComboboxFilter = (value: string, search: string, keywords?: string[]) => number;

interface ComboboxProps {
  options: ComboboxOption[];
  value: string;
  onValueChange: (value: string) => void;
  ariaLabel?: string;
  ariaDescribedBy?: string;
  dropdownLabel?: string;
  drawerTitle?: string;
  placeholder?: string;
  searchPlaceholder?: string;
  emptyMessage?: string;
  disabled?: boolean;
  className?: string;
  triggerClassName?: string;
  showSearch?: boolean;
  testId?: string;
  dropdownTestId?: string;
  popoverSide?: "top" | "right" | "bottom" | "left";
  popoverAlign?: "start" | "center" | "end";
  popoverPortal?: boolean;
  /** When true, the trigger always renders the plain label text instead of renderLabel. */
  plainTrigger?: boolean;
  /** Optional custom filter; defaults to cmdk's built-in command-score. */
  filter?: ComboboxFilter;
  /** Optional node rendered to the right of the dropdown label (e.g. refresh button). */
  headerAction?: React.ReactNode;
  /** When true, swap the trigger chevron for a spinner to indicate loading. */
  loading?: boolean;
  /** When true, keep option and trigger hit areas touch-sized. */
  touchTarget?: boolean;
  /** Optional tooltip text shown on the trigger. */
  triggerTooltip?: string;
  /** When false, the trigger renders only its label instead of a chevron. */
  showChevron?: boolean;
  /** Replaces the default chevron while preserving the trigger's layout. */
  triggerIcon?: ReactNode;
  /** Keeps options in caller order instead of pinning the selected value first. */
  selectedOptionFirst?: boolean;
  /** Optional id for associating a visible form label with the trigger. */
  triggerId?: string;
  /** Ref for consumers that anchor a local confirmation to this trigger. */
  triggerRef?: Ref<HTMLButtonElement>;
  /** Notifies consumers when the popover opens or closes. */
  onOpenChange?: (open: boolean) => void;
}

function TriggerLabel({
  selectedOption,
  plainTrigger,
  placeholder,
}: {
  selectedOption: ComboboxOption | undefined;
  plainTrigger: boolean;
  placeholder: string;
}) {
  if (!plainTrigger && selectedOption?.renderTriggerLabel) {
    return selectedOption.renderTriggerLabel();
  }
  if (!plainTrigger && selectedOption?.renderLabel) {
    return selectedOption.renderLabel();
  }
  return <span className="truncate">{selectedOption?.label || placeholder}</span>;
}

function openComboboxFromArrowKey(
  event: KeyboardEvent<HTMLButtonElement>,
  open: boolean,
  onOpenChange: (open: boolean) => void,
) {
  if (!open && (event.key === "ArrowDown" || event.key === "ArrowUp")) {
    event.preventDefault();
    onOpenChange(true);
  }
}

function OptionsList({
  options,
  value,
  onSelect,
  touchTarget,
  searchValue,
  filter,
  selectedOptionFirst,
}: {
  options: ComboboxOption[];
  value: string;
  onSelect: (value: string) => void;
  touchTarget: boolean;
  searchValue: string;
  filter?: ComboboxFilter;
  selectedOptionFirst: boolean;
}) {
  const orderedOptions = selectedOptionFirst
    ? prioritizeSelectedOption(options, value, (option) => option.value)
    : options;
  const selected = orderedOptions.find((option) => option.value === value);
  const remaining = selected
    ? orderedOptions.filter((option) => option.value !== value)
    : orderedOptions;
  const enabled = remaining.filter((o) => !o.disabled);
  const disabled = remaining.filter((o) => o.disabled);
  const scoreOption = filter ?? defaultFilter;
  const visibleActions = new Set(
    options
      .filter((option) => {
        if (!searchValue) return true;
        return (
          scoreOption(
            option.value,
            searchValue,
            option.keywords ?? [option.label, option.description ?? ""],
          ) > 0
        );
      })
      .map((option) => option.value),
  );

  const renderItem = (option: ComboboxOption) => (
    <ComboboxOptionItem
      key={option.value}
      option={option}
      selected={value === option.value}
      touchTarget={touchTarget}
      onSelect={onSelect}
      showAction={visibleActions.has(option.value)}
    />
  );

  if (orderedOptions.some((option) => option.group)) {
    const groups = new Map<string, ComboboxOption[]>();
    for (const option of options) {
      const label = option.group ?? "";
      groups.set(label, [...(groups.get(label) ?? []), option]);
    }
    return (
      <>
        {[...groups].map(([heading, items]) => (
          <CommandGroup key={heading || "ungrouped"} heading={heading || undefined}>
            {items.map(renderItem)}
          </CommandGroup>
        ))}
      </>
    );
  }

  if (!selectedOptionFirst) {
    return <CommandGroup>{orderedOptions.map(renderItem)}</CommandGroup>;
  }

  return (
    <>
      {selected && <CommandGroup>{renderItem(selected)}</CommandGroup>}
      {enabled.length > 0 && <CommandGroup>{enabled.map(renderItem)}</CommandGroup>}
      {disabled.length > 0 && (
        <>
          <CommandSeparator />
          <CommandGroup>{disabled.map(renderItem)}</CommandGroup>
        </>
      )}
    </>
  );
}

function ComboboxTrigger({
  options,
  value,
  ariaLabel,
  ariaDescribedBy,
  open,
  disabled,
  touchTarget,
  triggerClassName,
  triggerTooltip,
  showChevron,
  triggerIcon,
  plainTrigger,
  placeholder,
  loading,
  testId,
  triggerId,
  onOpenChange,
  triggerRef,
  inDrawer,
}: {
  options: ComboboxOption[];
  value: string;
  ariaLabel?: string;
  ariaDescribedBy?: string;
  open: boolean;
  disabled: boolean;
  touchTarget: boolean;
  triggerClassName?: string;
  triggerTooltip?: string;
  showChevron: boolean;
  triggerIcon?: ReactNode;
  plainTrigger: boolean;
  placeholder: string;
  loading: boolean;
  testId?: string;
  triggerId?: string;
  onOpenChange: (open: boolean) => void;
  triggerRef?: Ref<HTMLButtonElement>;
  inDrawer: boolean;
}) {
  const Trigger = inDrawer ? DrawerTrigger : PopoverTrigger;
  const [tooltipOpen, setTooltipOpen] = useState(false);
  const button = (
    <Button
      ref={triggerRef}
      id={triggerId}
      variant="ghost"
      role="combobox"
      aria-label={ariaLabel}
      aria-describedby={ariaDescribedBy}
      aria-expanded={open}
      className={cn(
        controlSizingClassName("standard"),
        "w-full justify-between",
        !disabled && "cursor-pointer",
        touchTarget && "max-md:min-h-12 [@media(pointer:coarse)]:min-h-12",
        triggerClassName,
      )}
      disabled={disabled}
      data-testid={testId}
      onKeyDown={(event) => openComboboxFromArrowKey(event, open, onOpenChange)}
    >
      {loading && !showChevron ? (
        <div className="flex min-w-0 flex-1 items-center justify-center">
          <IconLoader2 aria-hidden="true" className="h-4 w-4 shrink-0 animate-spin opacity-50" />
        </div>
      ) : (
        <>
          <div className={cn("flex min-w-0 flex-1 items-center", !showChevron && "justify-center")}>
            <TriggerLabel
              selectedOption={options.find((option) => option.value === value)}
              plainTrigger={plainTrigger}
              placeholder={placeholder}
            />
          </div>
          {loading ? (
            <IconLoader2 className="ml-2 h-4 w-4 shrink-0 animate-spin opacity-50" />
          ) : (
            showChevron &&
            (triggerIcon ?? <IconChevronDown className="ml-2 h-4 w-4 shrink-0 opacity-50" />)
          )}
        </>
      )}
    </Button>
  );
  const trigger = <Trigger asChild>{button}</Trigger>;
  if (!triggerTooltip) return trigger;
  return (
    <Tooltip open={tooltipOpen && !open} onOpenChange={setTooltipOpen}>
      <TooltipTrigger asChild>{trigger}</TooltipTrigger>
      <TooltipContent>{triggerTooltip}</TooltipContent>
    </Tooltip>
  );
}
function handleComboboxOpenChange({
  next,
  value,
  setOpen,
  setHighlighted,
  setSearchValue,
  onOpenChange,
}: {
  next: boolean;
  value: string;
  setOpen: (open: boolean) => void;
  setHighlighted: (value: string) => void;
  setSearchValue: (value: string) => void;
  onOpenChange?: (open: boolean) => void;
}) {
  setOpen(next);
  setSearchValue("");
  if (next) setHighlighted(value);
  onOpenChange?.(next);
}

function selectComboboxOption({
  selectedValue,
  currentValue,
  onValueChange,
  setOpen,
  onOpenChange,
}: {
  selectedValue: string;
  currentValue: string;
  onValueChange: (value: string) => void;
  setOpen: (open: boolean) => void;
  onOpenChange?: (open: boolean) => void;
}) {
  const nextValue = selectedValue === currentValue ? "" : selectedValue;
  onValueChange(nextValue);
  setOpen(false);
  onOpenChange?.(false);
}

function ComboboxHeader({
  dropdownLabel,
  headerAction,
}: Pick<ComboboxProps, "dropdownLabel" | "headerAction">) {
  if (!dropdownLabel && !headerAction) return null;
  return (
    <div className="text-muted-foreground flex items-center justify-between gap-2 border-b px-2 py-1 text-xs">
      <span>{dropdownLabel}</span>
      {headerAction}
    </div>
  );
}

function ComboboxPopup({
  drawerTitle,
  open,
  onOpenChange,
  trigger,
  children,
  className,
  popoverSide,
  popoverAlign,
  popoverPortal,
}: Pick<
  ComboboxProps,
  "className" | "drawerTitle" | "popoverSide" | "popoverAlign" | "popoverPortal"
> & {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  trigger: ReactNode;
  children: ReactNode;
}) {
  const portalContainer = useTaskCreateDialogPopoverContainer();
  if (drawerTitle) {
    return (
      <Drawer open={open} onOpenChange={onOpenChange}>
        {trigger}
        <DrawerContent
          aria-describedby={undefined}
          className="data-[vaul-drawer-direction=bottom]:max-h-[80dvh] overflow-hidden pb-[calc(0.5rem+env(safe-area-inset-bottom))]"
        >
          <DrawerHeader className="flex shrink-0 flex-row items-center justify-between gap-2 text-left">
            <DrawerTitle>{drawerTitle}</DrawerTitle>
            <DrawerClose asChild>
              <Button
                type="button"
                variant="ghost"
                size="icon"
                className={controlSizingClassName("icon")}
                aria-label={t("common:close")}
              >
                <IconX aria-hidden="true" />
              </Button>
            </DrawerClose>
          </DrawerHeader>
          {children}
        </DrawerContent>
      </Drawer>
    );
  }
  return (
    <Popover open={open} onOpenChange={onOpenChange}>
      {trigger}
      <PopoverContent
        className={cn(
          "w-[var(--radix-popover-trigger-width)] min-w-[min(300px,calc(100vw-2rem))] max-w-[calc(100vw-2rem)] p-0 max-h-[var(--radix-popover-content-available-height)] pointer-events-auto",
          className,
        )}
        side={popoverSide}
        align={popoverAlign}
        portal={popoverPortal}
        portalContainer={portalContainer}
        onWheel={(event) => event.stopPropagation()}
      >
        {children}
      </PopoverContent>
    </Popover>
  );
}

function ComboboxPanel({
  drawerTitle,
  value,
  onValueChange,
  filter,
  dropdownTestId,
  dropdownLabel,
  headerAction,
  showSearch,
  searchPlaceholder,
  emptyMessage,
  highlighted,
  setHighlighted,
  setOpen,
  onOpenChange,
  options,
  touchTarget,
  searchValue,
  setSearchValue,
  selectedOptionFirst,
}: Pick<
  ComboboxProps,
  | "drawerTitle"
  | "value"
  | "onValueChange"
  | "filter"
  | "dropdownTestId"
  | "dropdownLabel"
  | "headerAction"
  | "showSearch"
  | "searchPlaceholder"
  | "emptyMessage"
  | "options"
  | "touchTarget"
  | "selectedOptionFirst"
  | "onOpenChange"
> & {
  highlighted: string;
  setHighlighted: (value: string) => void;
  setOpen: (open: boolean) => void;
  searchValue: string;
  setSearchValue: (value: string) => void;
}) {
  return (
    <Command
      className={drawerTitle ? "min-h-0" : undefined}
      value={highlighted}
      onValueChange={setHighlighted}
      filter={filter}
      data-testid={dropdownTestId}
    >
      <ComboboxHeader dropdownLabel={dropdownLabel} headerAction={headerAction} />
      {showSearch && (
        <CommandInput
          value={searchValue}
          onValueChange={setSearchValue}
          placeholder={searchPlaceholder}
          className={controlSizingClassName("standard")}
        />
      )}
      <CommandList
        className={drawerTitle ? "min-h-0 overscroll-contain" : undefined}
        data-vaul-no-drag={drawerTitle ? true : undefined}
      >
        <CommandEmpty>{emptyMessage}</CommandEmpty>
        <OptionsList
          options={options}
          value={value}
          touchTarget={touchTarget ?? false}
          searchValue={searchValue}
          filter={filter}
          selectedOptionFirst={selectedOptionFirst ?? true}
          onSelect={(v) =>
            selectComboboxOption({
              selectedValue: v,
              currentValue: value,
              onValueChange,
              setOpen,
              onOpenChange,
            })
          }
        />
      </CommandList>
    </Command>
  );
}

function useComboboxUiState(value: string, onOpenChange?: (open: boolean) => void) {
  const [open, setOpen] = useState(false);
  const [searchValue, setSearchValue] = useState("");
  const [highlighted, setHighlighted] = useState("");
  const handleOpenChange = (next: boolean) =>
    handleComboboxOpenChange({
      next,
      value,
      setOpen,
      setHighlighted,
      setSearchValue,
      onOpenChange,
    });
  return {
    open,
    setOpen,
    searchValue,
    setSearchValue,
    highlighted,
    setHighlighted,
    handleOpenChange,
  };
}

export const Combobox = memo(function Combobox(props: ComboboxProps) {
  const {
    options,
    value,
    onValueChange,
    ariaLabel,
    ariaDescribedBy,
    dropdownLabel,
    drawerTitle,
    placeholder = t("common:selectOption"),
    searchPlaceholder = t("common:searchPlaceholder"),
    emptyMessage = t("common:noOptionFound"),
    disabled = false,
    className,
    triggerClassName,
    showSearch = true,
    testId,
    dropdownTestId,
    popoverSide,
    popoverAlign = "start",
    popoverPortal = false,
    plainTrigger = false,
    filter,
    headerAction,
    loading = false,
    touchTarget = false,
    triggerTooltip,
    showChevron = true,
    triggerIcon,
    selectedOptionFirst = true,
    triggerId,
    triggerRef,
    onOpenChange,
  } = props;
  const ui = useComboboxUiState(value, onOpenChange);

  return (
    <ComboboxPopup
      open={ui.open}
      drawerTitle={drawerTitle}
      className={className}
      popoverSide={popoverSide}
      popoverAlign={popoverAlign}
      popoverPortal={popoverPortal}
      onOpenChange={ui.handleOpenChange}
      trigger={
        <ComboboxTrigger
          options={options}
          value={value}
          ariaLabel={ariaLabel}
          ariaDescribedBy={ariaDescribedBy}
          open={ui.open}
          disabled={disabled}
          touchTarget={touchTarget}
          triggerClassName={triggerClassName}
          triggerTooltip={triggerTooltip}
          showChevron={showChevron}
          triggerIcon={triggerIcon}
          plainTrigger={plainTrigger}
          placeholder={placeholder}
          loading={loading}
          testId={testId}
          triggerId={triggerId}
          onOpenChange={ui.handleOpenChange}
          triggerRef={triggerRef}
          inDrawer={Boolean(drawerTitle)}
        />
      }
    >
      <ComboboxPanel
        drawerTitle={drawerTitle}
        value={value}
        onValueChange={onValueChange}
        filter={filter}
        dropdownTestId={dropdownTestId}
        dropdownLabel={dropdownLabel}
        headerAction={headerAction}
        showSearch={showSearch}
        searchPlaceholder={searchPlaceholder}
        emptyMessage={emptyMessage}
        highlighted={ui.highlighted}
        setHighlighted={ui.setHighlighted}
        setOpen={ui.setOpen}
        onOpenChange={onOpenChange}
        options={options}
        touchTarget={touchTarget}
        selectedOptionFirst={selectedOptionFirst}
        searchValue={ui.searchValue}
        setSearchValue={ui.setSearchValue}
      />
    </ComboboxPopup>
  );
});
