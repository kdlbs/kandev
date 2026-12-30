"use client";

import { useState } from "react";
import { IconSelector } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from "@kandev/ui/command";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import { Popover, PopoverContent, PopoverTrigger } from "@kandev/ui/popover";
import { cn } from "@/lib/utils";
import { selectorOptionClassName } from "@/lib/utils/selector-options";

/** Matches the bordered selects of the settings pages. */
export const SETUP_SELECT_TRIGGER_CLASS =
  "border-input bg-background hover:bg-secondary/50 rounded-md border px-2 text-xs font-normal";

export type SetupMultiSelectOption = {
  value: string;
  label: string;
  renderLabel?: () => React.ReactNode;
};

/** A selector that stays open while the user picks several options. */
export function SetupMultiSelect({
  id,
  ariaLabel,
  options,
  selected,
  onToggle,
  placeholder,
  searchPlaceholder,
  emptyMessage,
  disabled = false,
  testId,
  optionTestIdPrefix,
}: {
  id?: string;
  ariaLabel: string;
  options: SetupMultiSelectOption[];
  selected: string[];
  onToggle: (value: string, checked: boolean) => void;
  placeholder: string;
  searchPlaceholder: string;
  emptyMessage: string;
  disabled?: boolean;
  testId: string;
  optionTestIdPrefix: string;
}) {
  const [open, setOpen] = useState(false);
  const names = options
    .filter((option) => selected.includes(option.value))
    .map((option) => option.label);
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <Button
          id={id}
          type="button"
          variant="ghost"
          role="combobox"
          aria-label={names.length > 0 ? `${ariaLabel}: ${names.join(", ")}` : ariaLabel}
          aria-expanded={open}
          disabled={disabled}
          className={cn(
            controlSizingClassName("standard"),
            SETUP_SELECT_TRIGGER_CLASS,
            "w-full min-w-0 cursor-pointer justify-between",
          )}
          data-testid={testId}
        >
          <span className={cn("truncate", names.length === 0 && "text-muted-foreground")}>
            {names.length > 0 ? names.join(", ") : placeholder}
          </span>
          <IconSelector className="size-3.5 shrink-0 text-muted-foreground" aria-hidden="true" />
        </Button>
      </PopoverTrigger>
      <PopoverContent
        align="start"
        className="pointer-events-auto max-h-[var(--radix-popover-content-available-height)] w-[var(--radix-popover-trigger-width)] min-w-[min(300px,calc(100vw-2rem))] max-w-[calc(100vw-2rem)] p-0"
        onWheel={(event) => event.stopPropagation()}
      >
        <Command>
          <CommandInput
            placeholder={searchPlaceholder}
            className={controlSizingClassName("standard")}
          />
          <CommandList aria-multiselectable="true">
            <CommandEmpty>{emptyMessage}</CommandEmpty>
            <CommandGroup>
              {options.map((option) => {
                const checked = selected.includes(option.value);
                return (
                  <CommandItem
                    key={option.value}
                    value={option.value}
                    keywords={[option.label]}
                    data-checked={checked}
                    aria-checked={checked}
                    className={cn(selectorOptionClassName(false), "cursor-pointer pr-2")}
                    onSelect={() => onToggle(option.value, !checked)}
                    data-testid={`${optionTestIdPrefix}-${option.value}`}
                  >
                    <span className="min-w-0 flex-1">
                      {option.renderLabel ? option.renderLabel() : option.label}
                    </span>
                  </CommandItem>
                );
              })}
            </CommandGroup>
          </CommandList>
        </Command>
      </PopoverContent>
    </Popover>
  );
}
