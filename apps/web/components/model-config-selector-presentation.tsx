"use client";

import type { ReactNode, RefObject } from "react";
import { Popover, PopoverContent } from "@kandev/ui/popover";
import {
  MobileConfirmationHost,
  type MobileConfirmationHostState,
} from "@/components/confirmation/mobile-confirmation-host";
import { ModelConfigSheet } from "@/components/model-config-sheet";
import { cn } from "@/lib/utils";

type SelectorPresentationProps = {
  hasFooter: boolean;
  isMobile: boolean;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  trigger: ReactNode;
  content: ReactNode;
  triggerRef: RefObject<HTMLButtonElement | null>;
  align: "start" | "center" | "end";
  side: "top" | "bottom";
  title: string;
  confirmation?: ReactNode;
  confirmationState?: MobileConfirmationHostState;
};

function SelectorSurface({
  hasFooter,
  isMobile,
  open,
  onOpenChange,
  trigger,
  content,
  triggerRef,
  align,
  side,
  title,
  confirmationState,
}: SelectorPresentationProps) {
  if (isMobile) {
    return (
      <>
        {trigger}
        <ModelConfigSheet
          open={open}
          onOpenChange={onOpenChange}
          title={title}
          confirmationState={confirmationState}
          onCloseAutoFocus={(event) => {
            event.preventDefault();
            triggerRef.current?.focus({ preventScroll: true });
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

export function SelectorPresentation(props: SelectorPresentationProps) {
  if (!props.confirmation) return <SelectorSurface {...props} />;
  return (
    <MobileConfirmationHost open={props.isMobile && props.open} surface="drawer">
      {(confirmationState) => (
        <>
          <SelectorSurface {...props} confirmationState={confirmationState} />
          {props.confirmation}
        </>
      )}
    </MobileConfirmationHost>
  );
}
