"use client";

import { useState, type KeyboardEvent, type ReactNode, type Ref } from "react";
import { IconChevronDown, IconLoader2 } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import { CommandGroup, CommandItem } from "@kandev/ui/command";
import { DrawerTrigger } from "@kandev/ui/drawer";
import { PopoverTrigger } from "@kandev/ui/popover";
import { Tooltip, TooltipContent, TooltipTrigger } from "@kandev/ui/tooltip";
import { cn } from "@/lib/utils";
import { selectorOptionClassName } from "@/lib/utils/selector-options";
import type { ComboboxOption } from "./combobox";

export function TriggerLabel({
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

export function openComboboxFromArrowKey(
  event: KeyboardEvent<HTMLButtonElement>,
  open: boolean,
  onOpenChange: (open: boolean) => void,
) {
  if (!open && (event.key === "ArrowDown" || event.key === "ArrowUp")) {
    event.preventDefault();
    onOpenChange(true);
  }
}

export function CustomValueOption({
  enabled,
  searchValue,
  options,
  label,
  onSelect,
}: {
  enabled: boolean;
  searchValue: string;
  options: ComboboxOption[];
  label?: (value: string) => string;
  onSelect: (value: string) => void;
}) {
  const value = searchValue.trim();
  if (!enabled || !value || options.some((option) => option.value === value)) return null;
  return (
    <CommandGroup>
      <CommandItem
        value={value}
        onSelect={() => onSelect(value)}
        className={selectorOptionClassName(false, false, false)}
      >
        <span className="min-w-0 flex-1 break-all">{label ? label(value) : value}</span>
      </CommandItem>
    </CommandGroup>
  );
}

export function ComboboxTrigger({
  options,
  value,
  ariaLabel,
  ariaDescribedBy,
  ariaInvalid,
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
  ariaInvalid?: boolean;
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
      aria-invalid={ariaInvalid || undefined}
      aria-expanded={open}
      className={cn(
        controlSizingClassName("standard"),
        "w-full justify-between aria-invalid:border-destructive aria-invalid:ring-destructive/25",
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
