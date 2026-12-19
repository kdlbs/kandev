"use client";

import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { IconCheck, IconChevronDown } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from "@kandev/ui/command";
import { Popover, PopoverContent, PopoverTrigger } from "@kandev/ui/popover";
import { MobilePickerSheet } from "@/components/task/mobile/mobile-picker-sheet";
import { useTouchDrawer } from "@/hooks/use-compact-task-chrome";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";

export type QuickChatEnvironmentOption = {
  value: string;
  label: string;
  executorLabel?: string;
  description?: string;
  disabled?: boolean;
  disabledReason?: string;
  disabledReasonInLabel?: boolean;
  renderLabel?: () => React.ReactNode;
};

type QuickChatEnvironmentActionProps = {
  options: QuickChatEnvironmentOption[];
  value: string;
  disabled: boolean;
  placeholder: string;
  onValueChange: (value: string) => void;
};

function renderEnvironmentOptionLabel(option: QuickChatEnvironmentOption) {
  if (option.executorLabel === option.label) return option.label;
  return option.renderLabel ? option.renderLabel() : option.label;
}

export function QuickChatEnvironmentAction({
  options,
  value,
  disabled,
  placeholder,
  onValueChange,
}: QuickChatEnvironmentActionProps) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const touch = useTouchDrawer();
  const { isMobile } = useResponsiveBreakpoint();
  const triggerRef = useRef<HTMLButtonElement>(null);
  const selected = options.find((option) => option.value === value);
  const title = t("chat:quickChatEnvironment");
  const trigger = (
    <Button
      ref={triggerRef}
      type="button"
      variant="ghost"
      disabled={disabled}
      aria-label={title}
      aria-haspopup="dialog"
      aria-expanded={open}
      data-testid="quick-chat-environment"
      className="h-7 min-h-7 max-w-[132px] min-w-0 justify-between gap-1 px-1 text-[11px] [@media(pointer:coarse)]:h-11 [@media(pointer:coarse)]:min-h-11 [@media(pointer:coarse)]:max-w-[108px]"
      onClick={() => {
        if (touch || isMobile) setOpen(true);
      }}
    >
      <span className="truncate">{selected?.label ?? placeholder}</span>
      <IconChevronDown className="size-3.5 shrink-0 opacity-60" aria-hidden />
    </Button>
  );
  const content = (
    <Command label={title}>
      <CommandInput placeholder={t("task:searchProfiles")} className="h-11 min-h-11" />
      <CommandList>
        <CommandEmpty>{t("task:noProfileFound")}</CommandEmpty>
        <CommandGroup>
          {options.map((option) => (
            <CommandItem
              key={option.value}
              value={option.value}
              keywords={[option.label, option.description ?? "", option.disabledReason ?? ""]}
              disabled={option.disabled}
              className="min-h-11 py-2 sm:min-h-8 [@media(pointer:coarse)]:!min-h-11"
              onSelect={() => {
                if (option.disabled) return;
                onValueChange(option.value);
                setOpen(false);
              }}
            >
              <span className="flex min-w-0 flex-1 flex-col gap-0.5">
                {renderEnvironmentOptionLabel(option)}
                {option.disabledReason && !option.disabledReasonInLabel ? (
                  <span className="break-words whitespace-normal text-xs text-muted-foreground">
                    {option.disabledReason}
                  </span>
                ) : null}
              </span>
              <IconCheck
                className={`ml-2 size-4 shrink-0 ${option.value === value ? "opacity-100" : "opacity-0"}`}
                aria-hidden
              />
            </CommandItem>
          ))}
        </CommandGroup>
      </CommandList>
    </Command>
  );

  if (touch || isMobile) {
    return (
      <>
        {trigger}
        <MobilePickerSheet
          open={open}
          onOpenChange={setOpen}
          title={title}
          contentTestId="quick-chat-environment-sheet"
          onCloseAutoFocus={(event) => {
            event.preventDefault();
            triggerRef.current?.focus();
          }}
        >
          {content}
        </MobilePickerSheet>
      </>
    );
  }

  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>{trigger}</PopoverTrigger>
      <PopoverContent align="start" side="top" className="w-80 max-w-[calc(100vw-2rem)] p-1">
        {content}
      </PopoverContent>
    </Popover>
  );
}
