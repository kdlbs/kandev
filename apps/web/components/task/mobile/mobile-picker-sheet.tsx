"use client";

import { createPortal } from "react-dom";
import { type ComponentProps, type ReactElement, type ReactNode } from "react";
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
  DrawerTrigger,
  DrawerTitle,
} from "@kandev/ui/drawer";

type MobilePickerSheetProps = {
  open: boolean;
  autoFocus?: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  /** Keep the title for assistive technology when the content has its own header row. */
  titleHidden?: boolean;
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
  /** Fixed content below the scrolling picker region. */
  fixedFooter?: ReactNode;
  /** Optional layout override for the scroll body (for flex-contained pickers). */
  bodyClassName?: string;
  /** Use full short-landscape height and compact spacing for contained pickers. */
  compactShort?: boolean;
  children: ReactNode;
};

const SHORT_SHEET_DRAWER_CLASS =
  "[@media(max-height:420px)]:h-dvh [@media(max-height:420px)]:max-h-dvh [@media(max-height:420px)]:data-[vaul-drawer-direction=bottom]:max-h-dvh [@media(max-height:420px)]:data-[vaul-drawer-direction=bottom]:mt-0 [@media(max-height:420px)]:[&>div:first-child]:hidden";
const SHORT_SHEET_HEADER_CLASS =
  "[@media(max-height:420px)]:px-3 [@media(max-height:420px)]:py-1.5";
const SHORT_SHEET_BODY_CLASS =
  "[@media(max-height:420px)]:max-h-none [@media(max-height:420px)]:pb-[calc(0.5rem+env(safe-area-inset-bottom))]";

function compactShortClass(compactShort: boolean, className: string) {
  return compactShort ? className : undefined;
}

type EscapeHandler = (event: KeyboardEvent) => void;

/** The confirmation host handles Escape first; the picker only sees events it leaves alone. */
function hostedEscapeHandler(hosted?: EscapeHandler, own?: EscapeHandler) {
  if (!hosted || !own) return hosted ?? own;
  return (event: KeyboardEvent) => {
    hosted(event);
    if (!event.defaultPrevented) own(event);
  };
}

/**
 * Bottom-sheet shell for picker patterns (sessions, terminals, repos). Wraps
 * shadcn Drawer with a consistent header layout — picker components only need
 * to render their list inside `children`.
 */
export function MobilePickerSheet({
  open,
  autoFocus,
  onOpenChange,
  title,
  titleHidden = false,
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
  fixedFooter,
  bodyClassName,
  compactShort = false,
  children,
}: MobilePickerSheetProps) {
  const drawerTrigger = trigger ? <DrawerTrigger asChild>{trigger}</DrawerTrigger> : null;
  const triggerContent =
    drawerTrigger && triggerPortalTarget
      ? createPortal(drawerTrigger, triggerPortalTarget)
      : drawerTrigger;
  const content = (
    <>
      <DrawerHeader
        className={cn(
          "text-left pb-2",
          compactShortClass(compactShort, SHORT_SHEET_HEADER_CLASS),
          titleHidden && "sr-only",
        )}
      >
        <div className="flex items-center justify-between gap-2">
          <DrawerTitle className="text-sm">{title}</DrawerTitle>
          {headerAction}
        </div>
        {description && <DrawerDescription className="text-left">{description}</DrawerDescription>}
      </DrawerHeader>
      {fixedContent}
      <div
        className={cn(
          "flex-1 min-h-0 max-h-[70dvh] overflow-y-auto px-2 pb-[calc(1rem+env(safe-area-inset-bottom))]",
          compactShortClass(compactShort, SHORT_SHEET_BODY_CLASS),
          bodyClassName,
        )}
        data-testid={contentTestId}
        data-vaul-no-drag
      >
        {children}
      </div>
      {fixedFooter && (
        <div className="shrink-0 pb-[env(safe-area-inset-bottom)]">{fixedFooter}</div>
      )}
    </>
  );
  if (confirmationHost)
    return (
      <MobileConfirmationHost open={open} surface="drawer">
        {({ contentProps }) => {
          return (
            <Drawer open={open} onOpenChange={onOpenChange} autoFocus={autoFocus}>
              {triggerContent}
              <DrawerContent
                {...contentProps}
                className={compactShortClass(compactShort, SHORT_SHEET_DRAWER_CLASS)}
                onCloseAutoFocus={onCloseAutoFocus}
                onPointerDownOutside={onPointerDownOutside}
                onFocusOutside={onFocusOutside}
                onEscapeKeyDown={hostedEscapeHandler(contentProps.onEscapeKeyDown, onEscapeKeyDown)}
              >
                <MobileConfirmationHostBody>{content}</MobileConfirmationHostBody>
              </DrawerContent>
            </Drawer>
          );
        }}
      </MobileConfirmationHost>
    );
  return (
    <Drawer open={open} onOpenChange={onOpenChange} autoFocus={autoFocus}>
      {triggerContent}
      <DrawerContent
        className={compactShortClass(compactShort, SHORT_SHEET_DRAWER_CLASS)}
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
