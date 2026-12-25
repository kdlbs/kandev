"use client";

import { createPortal } from "react-dom";
import { type ComponentProps, type ReactElement, type ReactNode } from "react";
import { cn } from "@/lib/utils";
import {
  MobileConfirmationHost,
  MobileConfirmationHostBody,
} from "@/components/confirmation/mobile-confirmation-host";
import type { MobileConfirmationHostState } from "@/components/confirmation/mobile-confirmation-host";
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
  confirmationState?: MobileConfirmationHostState;
  onCloseAutoFocus?: (event: Event) => void;
  onPointerDownOutside?: ComponentProps<typeof DrawerContent>["onPointerDownOutside"];
  onFocusOutside?: ComponentProps<typeof DrawerContent>["onFocusOutside"];
  onEscapeKeyDown?: (event: KeyboardEvent) => void;
  /** Fixed content above the single scrolling picker region. */
  fixedContent?: ReactNode;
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

function chainEscape(hosted: EscapeHandler | undefined, own: EscapeHandler | undefined) {
  if (!hosted || !own) return hosted ?? own;
  return (event: KeyboardEvent) => {
    hosted(event);
    if (!event.defaultPrevented) own(event);
  };
}

/** Drawer whose confirmation step is owned by a host outside the sheet. */
function HostedConfirmationDrawer({
  open,
  onOpenChange,
  onCloseAutoFocus,
  state,
  children,
}: Pick<MobilePickerSheetProps, "open" | "onOpenChange" | "onCloseAutoFocus" | "children"> & {
  state: MobileConfirmationHostState;
}) {
  return (
    <Drawer open={open} onOpenChange={onOpenChange}>
      <DrawerContent onCloseAutoFocus={onCloseAutoFocus} {...state.contentProps}>
        <MobileConfirmationHostBody>{children}</MobileConfirmationHostBody>
      </DrawerContent>
    </Drawer>
  );
}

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
  confirmationState,
  onCloseAutoFocus,
  onPointerDownOutside,
  onFocusOutside,
  onEscapeKeyDown,
  fixedContent,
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
        className={cn("text-left pb-2", compactShortClass(compactShort, SHORT_SHEET_HEADER_CLASS))}
      >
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
          compactShortClass(compactShort, SHORT_SHEET_BODY_CLASS),
          bodyClassName,
        )}
        data-testid={contentTestId}
        data-vaul-no-drag
      >
        {children}
      </div>
    </>
  );

  if (confirmationState)
    return (
      <HostedConfirmationDrawer
        open={open}
        onOpenChange={onOpenChange}
        onCloseAutoFocus={onCloseAutoFocus}
        state={confirmationState}
      >
        {content}
      </HostedConfirmationDrawer>
    );

  if (confirmationHost)
    return (
      <MobileConfirmationHost open={open} surface="drawer">
        {({ contentProps }) => {
          const handleHostedEscape = chainEscape(contentProps.onEscapeKeyDown, onEscapeKeyDown);
          return (
            <Drawer open={open} onOpenChange={onOpenChange}>
              {triggerContent}
              <DrawerContent
                {...contentProps}
                className={compactShortClass(compactShort, SHORT_SHEET_DRAWER_CLASS)}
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
