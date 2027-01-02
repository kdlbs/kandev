"use client";

import {
  useEffect,
  useRef,
  useState,
  type FormEventHandler,
  type KeyboardEvent,
  type ReactNode,
} from "react";
import { useTranslation } from "react-i18next";
import { IconLoader2, IconX } from "@tabler/icons-react";

import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@kandev/ui/alert-dialog";
import { Button } from "@kandev/ui/button";
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@kandev/ui/dialog";
import {
  Drawer,
  DrawerClose,
  DrawerContent,
  DrawerDescription,
  DrawerHeader,
  DrawerNested,
  DrawerTitle,
} from "@kandev/ui/drawer";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import { handleDialogDefaultActionKeyDown } from "@kandev/ui/lib/dialog-default-action";

import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";

import { SettingsOperationError } from "./settings-error";
import { settingsActionClassName } from "./settings-control";

export type SettingsDialogProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: ReactNode;
  description?: ReactNode;
  size?: "confirm" | "form" | "wide";
  error?: ReactNode;
  footer?: ReactNode;
  onSubmit?: FormEventHandler<HTMLFormElement>;
  contentTestId?: string;
  bodyTestId?: string;
  /** Extra classes for the scrolling body surface. */
  bodyClassName?: string;
  /** Keeps the dialog surface while letting the footer own the only Close action. */
  hideCloseButton?: boolean;
  /** Disables the header close control while a mutation is in flight. */
  disableClose?: boolean;
  /** Focus goes here on close instead of the control that opened the dialog. */
  getReturnFocus?: () => HTMLElement | null;
  /** Overrides the shell's focus return, for menus whose trigger owns it. */
  onCloseAutoFocus?: (event: Event) => void;
  /** Additional data attributes on the dialog or drawer surface. */
  contentProps?: Record<string, string | undefined>;
  /** Keyboard handler on the dialog or drawer surface (e.g. Enter-to-confirm). */
  onSurfaceKeyDown?: React.KeyboardEventHandler<HTMLDivElement>;
  /** Pressing Enter activates the dialog's single primary action. Default: true. */
  enterConfirms?: boolean;
  /** A control shown before the title, such as a back button. */
  headerStart?: ReactNode;
  /** On phones, focus the title on open so the content is read from the top. */
  focusTitleOnPhone?: boolean;
  /** Set when the dialog opens from inside another drawer. */
  nested?: boolean;
  children: ReactNode;
};

function titleFocusAttributes(focusTitle: boolean | undefined) {
  return focusTitle ? { tabIndex: -1, "data-settings-dialog-autofocus": "true" } : undefined;
}

function SettingsDialogLayout({
  title,
  description,
  error,
  footer,
  onSubmit,
  closeLabel,
  bodyTestId,
  bodyClassName,
  hideCloseButton,
  disableClose,
  headerStart,
  focusTitleOnPhone,
  children,
  mobile,
}: Omit<SettingsDialogProps, "open" | "onOpenChange" | "size"> & {
  closeLabel: string;
  mobile: boolean;
}) {
  const Header = mobile ? DrawerHeader : DialogHeader;
  const Title = mobile ? DrawerTitle : DialogTitle;
  const Description = mobile ? DrawerDescription : DialogDescription;
  const Close = mobile ? DrawerClose : DialogClose;
  const titleFocusProps = titleFocusAttributes(mobile && focusTitleOnPhone);
  const body = (
    <>
      <Header className="flex-row items-start justify-between gap-3 px-4 py-4 text-left">
        <div className="min-w-0 flex-1 space-y-1">
          <div className="flex items-center gap-2">
            {headerStart}
            <Title className="min-w-0 text-base font-semibold outline-none" {...titleFocusProps}>
              {title}
            </Title>
          </div>
          {description ? (
            <Description>{description}</Description>
          ) : (
            <Description className="sr-only"> </Description>
          )}
        </div>
        {!hideCloseButton && (
          <Close asChild>
            <Button
              type="button"
              variant="ghost"
              size="icon"
              disabled={disableClose}
              className={controlSizingClassName("icon", "-mr-2 -mt-2 shrink-0")}
              aria-label={closeLabel}
              data-settings-dialog-close="true"
            >
              <IconX className="size-4" aria-hidden="true" />
            </Button>
          </Close>
        )}
      </Header>
      <div
        className={bodyClassName ?? "min-h-0 overflow-y-auto px-4 py-4"}
        data-testid={bodyTestId ?? "settings-dialog-body"}
      >
        {children}
      </div>
      {error && <div className="min-w-0 px-4 pb-3">{error}</div>}
      {footer && (
        <div
          className="grid grid-cols-2 gap-2 border-t px-4 py-3 pb-[calc(0.75rem_+_env(safe-area-inset-bottom))] sm:flex sm:justify-end [&>button]:w-full sm:[&>button]:w-auto [&>:only-child]:col-span-2 empty:hidden has-[>:only-child:empty]:hidden"
          data-slot="dialog-footer"
          data-testid="settings-dialog-footer"
        >
          {footer}
        </div>
      )}
    </>
  );

  if (!onSubmit) return body;
  return (
    <form className="contents" onSubmit={onSubmit}>
      {body}
    </form>
  );
}

function useSettingsDialogFocusHandlers(
  open: boolean,
  onOpenChange: (open: boolean) => void,
  getReturnFocus?: () => HTMLElement | null,
  onCloseAutoFocus?: (event: Event) => void,
) {
  const returnFocusRef = useRef<HTMLElement | null>(null);
  const restoreOnCloseRef = useRef(false);
  const restoreFocus = () => {
    const target = getReturnFocus?.() ?? returnFocusRef.current;
    returnFocusRef.current = null;
    if (target?.isConnected) target.focus();
  };
  const handleOpenAutoFocus = (event: Event) => {
    const activeElement = document.activeElement;
    const content = event.currentTarget;
    if (
      activeElement instanceof HTMLElement &&
      activeElement !== document.body &&
      !(content instanceof HTMLElement && content.contains(activeElement))
    ) {
      returnFocusRef.current = activeElement;
    }
    focusFirstDialogField(event);
  };
  const handleCloseAutoFocus = (event: Event) => {
    if (onCloseAutoFocus) {
      onCloseAutoFocus(event);
      return;
    }
    const target = getReturnFocus?.() ?? returnFocusRef.current;
    if (!target?.isConnected) return;
    event.preventDefault();
    restoreFocus();
  };
  const handleOpenChange = (nextOpen: boolean) => {
    restoreOnCloseRef.current = !nextOpen;
    onOpenChange(nextOpen);
  };
  useEffect(() => {
    if (open) {
      restoreOnCloseRef.current = true;
      return;
    }
    if (!restoreOnCloseRef.current) return;
    restoreOnCloseRef.current = false;
    restoreFocus();
  }, [open]);
  return { handleOpenAutoFocus, handleCloseAutoFocus, handleOpenChange };
}

export function SettingsDialog({
  open,
  onOpenChange,
  title,
  description,
  size = "form",
  error,
  footer,
  onSubmit,
  contentTestId,
  bodyTestId,
  bodyClassName,
  hideCloseButton,
  disableClose,
  getReturnFocus,
  onCloseAutoFocus,
  contentProps,
  onSurfaceKeyDown,
  enterConfirms = true,
  headerStart,
  focusTitleOnPhone,
  nested,
  children,
}: SettingsDialogProps) {
  const { t } = useTranslation();
  const { isMobile } = useResponsiveBreakpoint();
  const { handleOpenAutoFocus, handleCloseAutoFocus, handleOpenChange } =
    useSettingsDialogFocusHandlers(open, onOpenChange, getReturnFocus, onCloseAutoFocus);
  const widthClass = dialogWidthClass(size);
  const layout = (
    <SettingsDialogLayout
      title={title}
      description={description}
      error={error}
      footer={footer}
      onSubmit={onSubmit}
      closeLabel={t("common:close")}
      bodyTestId={bodyTestId}
      bodyClassName={bodyClassName}
      hideCloseButton={hideCloseButton}
      disableClose={disableClose}
      headerStart={headerStart}
      focusTitleOnPhone={focusTitleOnPhone}
      mobile={isMobile}
    >
      {children}
    </SettingsDialogLayout>
  );

  if (isMobile) {
    const Root = nested ? DrawerNested : Drawer;
    const handleDrawerKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
      onSurfaceKeyDown?.(event);
      if (enterConfirms) handleDialogDefaultActionKeyDown(event);
    };
    return (
      <Root open={open} onOpenChange={handleOpenChange}>
        <DrawerContent
          onKeyDown={handleDrawerKeyDown}
          onOpenAutoFocus={handleOpenAutoFocus}
          onCloseAutoFocus={handleCloseAutoFocus}
          className="grid max-h-[100dvh] grid-cols-[minmax(0,1fr)] grid-rows-[auto_auto_minmax(0,1fr)_auto_auto] gap-0 overflow-clip rounded-none p-0 before:inset-x-0 before:top-2 before:bottom-0 before:rounded-t-xl before:rounded-b-none data-[vaul-drawer-direction=bottom]:mt-0 data-[vaul-drawer-direction=bottom]:max-h-[100dvh]"
          {...contentProps}
          data-testid={contentTestId ?? "settings-dialog-content"}
          toastOutlet={false}
        >
          {layout}
        </DrawerContent>
      </Root>
    );
  }

  return (
    <Dialog open={open} onOpenChange={handleOpenChange}>
      <DialogContent
        showCloseButton={false}
        onOpenAutoFocus={handleOpenAutoFocus}
        onCloseAutoFocus={handleCloseAutoFocus}
        className={`grid max-h-[calc(100dvh-2rem)] grid-cols-[minmax(0,1fr)] grid-rows-[auto_minmax(0,1fr)_auto_auto] gap-0 overflow-clip p-0 ${widthClass}`}
        onKeyDown={onSurfaceKeyDown}
        enterConfirms={enterConfirms}
        {...contentProps}
        data-testid={contentTestId ?? "settings-dialog-content"}
        toastOutlet={false}
      >
        {layout}
      </DialogContent>
    </Dialog>
  );
}

export type SettingsConfirmDialogBaseProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: ReactNode;
  description?: ReactNode;
  itemName?: ReactNode;
  consequence?: ReactNode;
  /** Block content under the description, for details that are not running text. */
  details?: ReactNode;
  destructive?: boolean;
  pending?: boolean;
  error?: ReactNode;
  contentTestId?: string;
  confirmTestId?: string;
  getReturnFocus?: () => HTMLElement | null;
};

export type SettingsConfirmDialogProps = SettingsConfirmDialogBaseProps &
  (
    | { footer: ReactNode; confirmLabel?: never; onConfirm?: never }
    | {
        footer?: never;
        confirmLabel: ReactNode;
        onConfirm: () => Promise<boolean | void> | boolean | void;
      }
  );

function ConfirmDetails({
  description,
  itemName,
  consequence,
}: Pick<SettingsConfirmDialogBaseProps, "description" | "itemName" | "consequence">) {
  return (
    <span className="block space-y-1">
      {itemName && <span className="block text-sm font-medium text-foreground">{itemName}</span>}
      {description && <span className="block">{description}</span>}
      {consequence && <span className="block">{consequence}</span>}
    </span>
  );
}

export function SettingsConfirmDialog(props: SettingsConfirmDialogProps) {
  const { t } = useTranslation();
  const { isMobile } = useResponsiveBreakpoint();
  const { open, onOpenChange, title, description, itemName, consequence, error } = props;
  const [running, setRunning] = useState(false);
  const confirming = useRef(false);
  const pending = running || Boolean(props.pending);
  const { handleOpenAutoFocus, handleCloseAutoFocus, handleOpenChange } =
    useSettingsDialogFocusHandlers(
      open,
      (nextOpen) => {
        if (nextOpen || !confirming.current) onOpenChange(nextOpen);
      },
      props.getReturnFocus,
    );
  const [caughtError, setCaughtError] = useState<ReactNode>(null);
  const handleConfirm = async () => {
    if (confirming.current || pending || !props.onConfirm) return;
    confirming.current = true;
    setCaughtError(null);
    setRunning(true);
    try {
      const completed = await props.onConfirm();
      if (completed !== false) onOpenChange(false);
    } catch (reason) {
      setCaughtError(reason instanceof Error ? reason.message : t("common:requestFailed"));
    } finally {
      confirming.current = false;
      setRunning(false);
    }
  };
  const combinedError =
    error ??
    (caughtError ? (
      <SettingsOperationError title={t("common:requestFailed")} cause={caughtError} />
    ) : null);
  const descriptionContent = (
    <ConfirmDetails description={description} itemName={itemName} consequence={consequence} />
  );
  const footerProps = { ...props, pending, onOpenChange: handleOpenChange };

  if (isMobile) {
    return (
      <Drawer open={open} onOpenChange={handleOpenChange} dismissible={false}>
        <DrawerContent
          role="alertdialog"
          onOpenAutoFocus={handleOpenAutoFocus}
          onCloseAutoFocus={handleCloseAutoFocus}
          className="grid max-h-[100dvh] grid-cols-[minmax(0,1fr)] grid-rows-[auto_auto_minmax(0,1fr)_auto_auto] gap-0 overflow-hidden rounded-none p-0 before:inset-x-0 before:top-2 before:bottom-0 before:rounded-t-xl before:rounded-b-none data-[vaul-drawer-direction=bottom]:mt-0 data-[vaul-drawer-direction=bottom]:max-h-[100dvh]"
          data-dismissible="false"
          data-testid={props.contentTestId ?? "settings-confirm-dialog-content"}
          toastOutlet={false}
        >
          <DrawerHeader className="items-start px-4 py-4 text-left">
            <DrawerTitle className="text-base font-semibold">{title}</DrawerTitle>
          </DrawerHeader>
          <div className="min-h-0 overflow-y-auto px-4 py-4">
            {(description || itemName || consequence) && (
              <DrawerDescription>{descriptionContent}</DrawerDescription>
            )}
            {props.details}
          </div>
          {combinedError && <div className="min-w-0 px-4 pb-3">{combinedError}</div>}
          {renderConfirmFooter(footerProps, t, handleConfirm, true)}
        </DrawerContent>
      </Drawer>
    );
  }

  return (
    <AlertDialog open={open} onOpenChange={handleOpenChange}>
      <AlertDialogContent
        size="default"
        onOpenAutoFocus={handleOpenAutoFocus}
        onCloseAutoFocus={handleCloseAutoFocus}
        className="w-[calc(100vw-2rem)] gap-4 p-4 sm:!max-w-md"
        data-testid={props.contentTestId ?? "settings-confirm-dialog-content"}
        toastOutlet={false}
      >
        <AlertDialogHeader className="place-items-start text-left">
          <AlertDialogTitle className="text-base font-semibold">{title}</AlertDialogTitle>
          {(description || itemName || consequence) && (
            <AlertDialogDescription className="text-left">
              {descriptionContent}
            </AlertDialogDescription>
          )}
        </AlertDialogHeader>
        {props.details}
        {combinedError}
        {renderConfirmFooter(footerProps, t, handleConfirm, false)}
      </AlertDialogContent>
    </AlertDialog>
  );
}

function renderConfirmFooter(
  props: SettingsConfirmDialogProps,
  t: (key: string) => string,
  onConfirm: () => void,
  mobile: boolean,
) {
  let className: string | undefined;
  if (mobile) {
    className = props.footer
      ? "flex flex-col-reverse gap-2 border-t px-4 py-3 pb-[calc(0.75rem_+_env(safe-area-inset-bottom))] [&>button]:w-full"
      : "grid grid-cols-2 gap-2 border-t px-4 py-3 pb-[calc(0.75rem_+_env(safe-area-inset-bottom))] [&>button]:w-full";
  }
  if (props.footer) {
    return (
      <div className={className} data-testid="settings-confirm-dialog-footer">
        {props.footer}
      </div>
    );
  }
  const disabled = props.pending;
  const actionClass = props.destructive
    ? "bg-destructive text-destructive-foreground hover:bg-destructive/90"
    : undefined;
  if (mobile) {
    return (
      <div className={className} data-testid="settings-confirm-dialog-footer">
        <Button
          type="button"
          variant="outline"
          disabled={disabled}
          data-settings-dialog-autofocus="true"
          onClick={() => props.onOpenChange(false)}
        >
          {t("common:cancel")}
        </Button>
        <Button
          type="button"
          className={actionClass}
          disabled={disabled}
          onClick={onConfirm}
          data-testid={props.confirmTestId}
        >
          {props.pending && <IconLoader2 className="size-4 animate-spin" aria-hidden="true" />}
          {props.confirmLabel}
        </Button>
      </div>
    );
  }
  return (
    <AlertDialogFooter data-testid="settings-confirm-dialog-footer">
      <AlertDialogCancel
        disabled={disabled}
        data-settings-dialog-autofocus="true"
        className={settingsActionClassName("w-full sm:w-auto")}
      >
        {t("common:cancel")}
      </AlertDialogCancel>
      <AlertDialogAction
        disabled={disabled}
        data-testid={props.confirmTestId}
        className={settingsActionClassName(`${actionClass ?? ""} w-full sm:w-auto`)}
        onClick={(event) => {
          event.preventDefault();
          onConfirm();
        }}
      >
        {props.pending && <IconLoader2 className="size-4 animate-spin" aria-hidden="true" />}
        {props.confirmLabel}
      </AlertDialogAction>
    </AlertDialogFooter>
  );
}

function dialogWidthClass(size: "confirm" | "form" | "wide"): string {
  if (size === "wide") return "sm:max-w-4xl";
  if (size === "confirm") return "sm:max-w-md";
  return "sm:max-w-lg";
}

function focusFirstDialogField(event: Event) {
  const content = event.currentTarget;
  if (!(content instanceof HTMLElement)) return;
  const explicit = content.querySelector<HTMLElement>("[data-settings-dialog-autofocus]");
  const field =
    explicit ??
    Array.from(
      content.querySelectorAll<HTMLElement>(
        'input:not([type="hidden"]):not([disabled]), textarea:not([disabled]), select:not([disabled]), [role="combobox"]:not([aria-disabled="true"]), [role="tab"]:not([disabled]), button:not([data-settings-dialog-close]):not([disabled])',
      ),
    ).find(
      (candidate) =>
        candidate.getAttribute("role") !== "tab" ||
        candidate.getAttribute("aria-selected") === "true",
    );
  if (!field) return;
  event.preventDefault();
  field.focus({ preventScroll: true });
}
