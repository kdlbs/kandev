"use client";

import { useId, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { IconDeviceDesktopCode } from "@tabler/icons-react";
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
import { Tooltip, TooltipContent, TooltipTrigger } from "@kandev/ui/tooltip";
import { MobilePickerSheet } from "@/components/task/mobile/mobile-picker-sheet";
import { useTouchDrawer } from "@/hooks/use-compact-task-chrome";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { usePopoverFocusReturn } from "@/lib/popover-focus-return";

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

function EnvironmentDescription({ id, label }: { id: string; label: string }) {
  return (
    <span id={id} className="sr-only" data-testid="quick-chat-environment-description">
      {label}
    </span>
  );
}

function EnvironmentOptions({
  options,
  value,
  title,
  onValueChange,
  onClose,
}: {
  options: QuickChatEnvironmentOption[];
  value: string;
  title: string;
  onValueChange: (value: string) => void;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  return (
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
              data-checked={option.value === value}
              className="min-h-11 py-2 sm:min-h-8 [@media(pointer:coarse)]:!min-h-11"
              onSelect={() => {
                if (option.disabled) return;
                onValueChange(option.value);
                onClose();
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
            </CommandItem>
          ))}
        </CommandGroup>
      </CommandList>
    </Command>
  );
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
  const usesSheet = touch || isMobile;
  const triggerRef = useRef<HTMLButtonElement>(null);
  const focusReturn = usePopoverFocusReturn(triggerRef);
  const descriptionId = useId();
  const selected = options.find((option) => option.value === value);
  const title = t("chat:quickChatEnvironment");
  const description = selected?.label ?? placeholder;
  const trigger = (
    <Button
      ref={triggerRef}
      type="button"
      variant="ghost"
      size="icon"
      disabled={disabled}
      aria-label={title}
      aria-describedby={descriptionId}
      aria-haspopup="dialog"
      aria-expanded={open}
      data-testid="quick-chat-environment"
      className="phone-action shrink-0 text-muted-foreground hover:text-foreground"
      onClick={() => {
        if (usesSheet) setOpen(true);
      }}
    >
      <IconDeviceDesktopCode className="size-4" aria-hidden />
    </Button>
  );
  const content = (
    <EnvironmentOptions
      options={options}
      value={value}
      title={title}
      onValueChange={onValueChange}
      onClose={() => setOpen(false)}
    />
  );

  if (usesSheet) {
    return (
      <>
        <EnvironmentDescription id={descriptionId} label={description} />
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
    <>
      <EnvironmentDescription id={descriptionId} label={description} />
      <Popover
        open={open}
        onOpenChange={(next) => {
          if (next) focusReturn.reset();
          setOpen(next);
        }}
      >
        <Tooltip open={open ? false : undefined}>
          <TooltipTrigger asChild>
            <PopoverTrigger asChild>{trigger}</PopoverTrigger>
          </TooltipTrigger>
          <TooltipContent side="top">
            <p className="font-medium">{title}</p>
            <p>{description}</p>
          </TooltipContent>
        </Tooltip>
        <PopoverContent
          align="start"
          side="top"
          className="w-80 max-w-[calc(100vw-2rem)] p-1"
          onCloseAutoFocus={focusReturn.onCloseAutoFocus}
          onInteractOutside={focusReturn.onInteractOutside}
        >
          {content}
        </PopoverContent>
      </Popover>
    </>
  );
}
