"use client";

import type { ReactNode, Ref } from "react";
import { ModelConfigSheet } from "@/components/model-config-sheet";
import { cn } from "@/lib/utils";
import { Popover, PopoverContent } from "@kandev/ui/popover";

type SelectorPresentationProps = {
  hasFooter: boolean;
  isMobile: boolean;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  portalContainer: HTMLElement | null;
  trigger: ReactNode;
  content: ReactNode;
  triggerRef: Ref<HTMLButtonElement>;
  align: "start" | "center" | "end";
  side: "top" | "bottom";
  title: string;
};

export function SelectorPresentation({
  hasFooter,
  isMobile,
  open,
  onOpenChange,
  portalContainer,
  trigger,
  content,
  triggerRef,
  align,
  side,
  title,
}: SelectorPresentationProps) {
  if (isMobile) {
    return (
      <>
        {trigger}
        <ModelConfigSheet
          open={open}
          onOpenChange={onOpenChange}
          title={title}
          onCloseAutoFocus={(event) => {
            event.preventDefault();
            const element = triggerRef as { current?: HTMLButtonElement | null };
            element.current?.focus({ preventScroll: true });
          }}
        >
          {content}
        </ModelConfigSheet>
      </>
    );
  }
  return (
    <Popover open={open} onOpenChange={onOpenChange}>
      {trigger}
      <PopoverContent
        portalContainer={portalContainer}
        align={align}
        side={side}
        className={cn(
          "w-[min(24rem,calc(100vw-1rem))] max-h-[min(32rem,calc(100vh-1rem))] gap-2 overflow-hidden p-2",
          hasFooter &&
            "max-h-[min(32rem,var(--radix-popover-content-available-height))] overflow-y-auto [&>[data-slot=command]]:min-h-28",
        )}
      >
        {content}
      </PopoverContent>
    </Popover>
  );
}
