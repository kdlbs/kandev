"use client";

import { createPortal } from "react-dom";
import { type ComponentProps, type ReactElement, type ReactNode } from "react";
import {
  MobileConfirmationHost,
  MobileConfirmationHostBody,
} from "@/components/confirmation/mobile-confirmation-host";
import {
  Drawer,
  DrawerContent,
  DrawerDescription,
  DrawerHeader,
  DrawerTrigger,
  DrawerTitle,
} from "@kandev/ui/drawer";

type MobilePickerSheetProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  description?: string;
  /** Optional stable hook for a picker that owns the sheet scroll area. */
  contentTestId?: string;
  /** Optional opener owned by the drawer so close focus returns to it. */
  trigger?: ReactElement;
  /** Portal the opener into an existing toolbar while keeping drawer ownership. */
  triggerPortalTarget?: HTMLElement | null;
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
  trigger,
  triggerPortalTarget,
  headerAction,
  confirmationHost = false,
  onCloseAutoFocus,
  onPointerDownOutside,
  onFocusOutside,
  onEscapeKeyDown,
  fixedContent,
  children,
}: MobilePickerSheetProps) {
  const drawerTrigger = trigger ? <DrawerTrigger asChild>{trigger}</DrawerTrigger> : null;
  const triggerContent =
    drawerTrigger && triggerPortalTarget
      ? createPortal(drawerTrigger, triggerPortalTarget)
      : drawerTrigger;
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
        className="flex-1 min-h-0 max-h-[70dvh] overflow-y-auto px-2 pb-[calc(1rem+env(safe-area-inset-bottom))]"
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
              {triggerContent}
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
      {triggerContent}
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
