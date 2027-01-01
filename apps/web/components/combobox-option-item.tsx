import { IconCheck } from "@tabler/icons-react";
import { CommandItem } from "@kandev/ui/command";
import { Tooltip, TooltipContent, TooltipTrigger } from "@kandev/ui/tooltip";
import { cn } from "@/lib/utils";
import { selectorOptionClassName } from "@/lib/utils/selector-options";
import type { ComboboxOption } from "./combobox";

export function ComboboxOptionItem({
  option,
  selected,
  touchTarget,
  onSelect,
  showAction,
}: {
  option: ComboboxOption;
  selected: boolean;
  touchTarget: boolean;
  onSelect: (value: string) => void;
  showAction: boolean;
}) {
  const item = (
    <CommandItem
      value={option.value}
      keywords={option.keywords ?? [option.label, option.description ?? ""]}
      onSelect={() => !option.disabled && onSelect(option.value)}
      disabled={option.disabled}
      className={cn(
        "min-w-0 flex-1",
        selectorOptionClassName(selected, option.disabled, touchTarget),
      )}
    >
      <div className="flex min-w-0 flex-1 items-center">
        {option.renderLabel ? option.renderLabel() : option.label}
      </div>
      <IconCheck
        className={cn("absolute right-2 h-4 w-4", selected ? "opacity-100" : "opacity-0")}
      />
    </CommandItem>
  );
  const optionContent =
    option.disabled && option.disabledReason ? (
      <Tooltip>
        <TooltipTrigger asChild>
          <div className="min-w-0 flex-1">{item}</div>
        </TooltipTrigger>
        <TooltipContent side="right">{option.disabledReason}</TooltipContent>
      </Tooltip>
    ) : (
      item
    );
  if (!option.renderOptionAction) return optionContent;
  return (
    <div
      className="flex w-full min-w-0 items-center gap-1"
      data-testid={`combobox-option-row-${option.value}`}
    >
      {optionContent}
      {showAction ? option.renderOptionAction() : null}
    </div>
  );
}
