"use client";

import { type ComponentProps, type ReactNode } from "react";
import { cn } from "@/lib/utils";
import {
  MobileConfirmationHost,
  MobileConfirmationHostBody,
} from "@/components/confirmation/mobile-confirmation-host";
import {
  Drawer,
  DrawerContent,
  DrawerDescription,
  DrawerHeader,
  DrawerTitle,
} from "@kandev/ui/drawer";

type MobilePickerSheetProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  description?: string;
  /** Optional stable hook for a picker that owns the sheet scroll area. */
  contentTestId?: string;
  /** Optional trailing element rendered to the right of the title (e.g. a "+" CTA). */
  headerAction?: ReactNode;
  /** Replace the picker content with a confirmation step in this same drawer. */
  confirmationHost?: boolean;
  onCloseAutoFocus?: (event: Event) => void;
  onPointerDownOutside?: ComponentProps<typeof DrawerContent>["onPointerDownOutside"];
  onFocusOutside?: ComponentProps<typeof DrawerContent>["onFocusOutside"];
  onEscapeKeyDown?: (event: KeyboardEvent) => void;
  /** Fixed content above the single scrolling picker region. */
  fixedContent?: ReactNode;
  /** Optional layout override for the scroll body (for flex-contained pickers). */
  bodyClassName?: string;
  children: ReactNode;
};

/**
 * Bottom-sheet shell for picker patterns (sessions, terminals, repos). Wraps
 * shadcn Drawer with a consistent header layout — picker components only need
 * to render their list inside `children`.
 */
export function MobilePickerSheet({
  open,
  onOpenChange,
  title,
  description,
  contentTestId,
  headerAction,
  confirmationHost = false,
  onCloseAutoFocus,
  onPointerDownOutside,
  onFocusOutside,
  onEscapeKeyDown,
  fixedContent,
  bodyClassName,
  children,
}: MobilePickerSheetProps) {
  const content = (
    <>
      <DrawerHeader className="text-left pb-2">
        <div className="flex items-center justify-between gap-2">
          <DrawerTitle className="text-sm">{title}</DrawerTitle>
          {headerAction}
        </div>
        {description && <DrawerDescription>{description}</DrawerDescription>}
      </DrawerHeader>
      {fixedContent}
      <div
        className={cn(
          "flex-1 min-h-0 max-h-[70dvh] overflow-y-auto px-2 pb-[calc(1rem+env(safe-area-inset-bottom))]",
          bodyClassName,
        )}
        data-testid={contentTestId}
        data-vaul-no-drag
      >
        {children}
      </div>
    </>
  );
  if (confirmationHost)
    return (
      <MobileConfirmationHost open={open} surface="drawer">
        {({ contentProps }) => {
          const hostedEscape = contentProps.onEscapeKeyDown;
          const handleHostedEscape =
            hostedEscape && onEscapeKeyDown
              ? (event: KeyboardEvent) => {
                  hostedEscape(event);
                  if (!event.defaultPrevented) onEscapeKeyDown(event);
                }
              : (hostedEscape ?? onEscapeKeyDown);
          return (
            <Drawer open={open} onOpenChange={onOpenChange}>
              <DrawerContent
                {...contentProps}
                onCloseAutoFocus={onCloseAutoFocus}
                onPointerDownOutside={onPointerDownOutside}
                onFocusOutside={onFocusOutside}
                onEscapeKeyDown={handleHostedEscape}
              >
                <MobileConfirmationHostBody>{content}</MobileConfirmationHostBody>
              </DrawerContent>
            </Drawer>
          );
        }}
      </MobileConfirmationHost>
    );
  return (
    <Drawer open={open} onOpenChange={onOpenChange}>
      <DrawerContent
        onCloseAutoFocus={onCloseAutoFocus}
        onPointerDownOutside={onPointerDownOutside}
        onFocusOutside={onFocusOutside}
        onEscapeKeyDown={onEscapeKeyDown}
      >
        {content}
      </DrawerContent>
    </Drawer>
  );
}
