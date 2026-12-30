"use client";

import { useRef, useState, type ComponentProps } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from "@kandev/ui/command";
import { IconCheck, IconChevronDown } from "@tabler/icons-react";
import { AgentSelector } from "@/components/task-create-dialog-selectors";
import { MobilePickerSheet } from "@/components/task/mobile/mobile-picker-sheet";
import { useTouchDrawer } from "@/hooks/use-compact-task-chrome";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";

type AgentOption = ComponentProps<typeof AgentSelector>["options"][number];

type QuickChatAgentPickerProps = {
  options: AgentOption[];
  value: string;
  onValueChange: (value: string) => void;
  disabled: boolean;
  placeholder: string;
  labelId: string;
  ariaDescribedBy: string;
  triggerId?: string;
  compact?: boolean;
};

export function QuickChatAgentPicker({ compact = false, ...props }: QuickChatAgentPickerProps) {
  const { isMobile } = useResponsiveBreakpoint();
  const touch = useTouchDrawer();

  if (!isMobile && !touch) {
    return (
      <AgentSelector
        triggerId={props.triggerId}
        options={props.options}
        value={props.value}
        onValueChange={props.onValueChange}
        disabled={props.disabled}
        placeholder={props.placeholder}
        triggerClassName={
          props.triggerId
            ? "h-7 min-h-7 w-fit max-w-full gap-1 px-2 hover:bg-accent/50 [&>svg]:ml-0"
            : `h-7 min-h-7 justify-between px-1 hover:bg-accent/50 ${compact ? "w-[156px] max-w-[38vw]" : "w-full"}`
        }
        popoverPortal
        testId="agent-profile-selector"
        ariaDescribedBy={props.ariaDescribedBy}
      />
    );
  }

  return <QuickChatMobileAgentPicker {...props} compact={compact} />;
}

function QuickChatMobileAgentPicker({
  triggerId,
  options,
  value,
  onValueChange,
  disabled,
  placeholder,
  labelId,
  ariaDescribedBy,
  compact,
}: QuickChatAgentPickerProps & { compact: boolean }) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const selected = options.find((option) => option.value === value);

  return (
    <>
      <Button
        id={triggerId}
        ref={triggerRef}
        type="button"
        variant="outline"
        role="combobox"
        aria-labelledby={`${labelId} quick-chat-agent-selected-value`}
        aria-describedby={ariaDescribedBy}
        aria-haspopup="dialog"
        aria-expanded={open}
        disabled={disabled}
        data-testid="agent-profile-selector"
        title={selected?.label ?? placeholder}
        className={
          triggerId
            ? "h-11 min-h-11 w-fit min-w-0 max-w-full cursor-pointer gap-1 px-2 text-xs [&>svg]:ml-0 [&_span.border]:inline-flex [&_span.border]:items-center"
            : `h-11 min-h-11 justify-between cursor-pointer ${compact ? "w-[min(23vw,88px)] min-w-0 max-w-full shrink px-1 text-xs" : "w-full"}`
        }
        onClick={() => setOpen(true)}
      >
        <span
          id="quick-chat-agent-selected-value"
          className="min-w-0 flex-1 truncate text-left [&_*]:truncate"
        >
          {selected?.renderTriggerLabel?.() ??
            selected?.renderLabel?.() ??
            selected?.label ??
            placeholder}
        </span>
        <IconChevronDown className="ml-2 h-4 w-4 shrink-0 opacity-50" aria-hidden />
      </Button>
      <MobilePickerSheet
        open={open}
        onOpenChange={setOpen}
        title={t("chat:agentProfile")}
        contentTestId="quick-chat-agent-picker-content"
        onCloseAutoFocus={(event) => {
          event.preventDefault();
          triggerRef.current?.focus();
        }}
      >
        <Command>
          <CommandInput placeholder={t("task:searchAgents")} className="h-11 min-h-12" />
          <CommandList>
            <CommandEmpty>{t("task:noAgentFound")}</CommandEmpty>
            <CommandGroup>
              {options.map((option) => (
                <CommandItem
                  key={option.value}
                  value={option.value}
                  keywords={[option.label]}
                  className="min-h-12 py-2"
                  onSelect={() => {
                    onValueChange(option.value);
                    setOpen(false);
                  }}
                >
                  <span className="min-w-0 flex-1 truncate">
                    {option.renderLabel ? option.renderLabel() : option.label}
                  </span>
                  <IconCheck
                    className={`ml-2 h-4 w-4 shrink-0 ${option.value === value ? "opacity-100" : "opacity-0"}`}
                    aria-hidden
                  />
                </CommandItem>
              ))}
            </CommandGroup>
          </CommandList>
        </Command>
      </MobilePickerSheet>
    </>
  );
}
