"use client";

import { forwardRef, useState, type ComponentPropsWithoutRef, type ReactNode } from "react";
import { IconX } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import {
  Drawer,
  DrawerClose,
  DrawerContent,
  DrawerHeader,
  DrawerTitle,
  DrawerTrigger,
} from "@kandev/ui/drawer";
import { Popover, PopoverContent, PopoverTrigger } from "@kandev/ui/popover";
import { useTranslation } from "react-i18next";
import { useTouchDrawer } from "@/hooks/use-compact-task-chrome";

type RecoveryDetailsControlProps = {
  testId: string;
  panelTestId: string;
  title: string;
  label: string;
  children: ReactNode;
  triggerText?: ReactNode;
  triggerClassName?: string;
};

type RecoveryDetailsTriggerProps = ComponentPropsWithoutRef<"button"> & {
  testId: string;
  label: string;
  triggerClassName: string;
};

const RecoveryDetailsTrigger = forwardRef<HTMLButtonElement, RecoveryDetailsTriggerProps>(
  function RecoveryDetailsTrigger({ testId, label, triggerClassName, children, ...props }, ref) {
    return (
      <button
        ref={ref}
        type="button"
        data-testid={testId}
        aria-label={label}
        aria-haspopup="dialog"
        className={triggerClassName}
        {...props}
      >
        {children}
      </button>
    );
  },
);

function touchTriggerClassName(triggerClassName?: string) {
  return controlSizingClassName(
    "standard",
    `inline-flex shrink-0 cursor-pointer items-center rounded px-2 text-xs font-medium text-muted-foreground underline-offset-2 hover:bg-muted hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring ${triggerClassName ?? ""}`,
  );
}

/**
 * Accessible recovery details disclosure. Desktop keeps the panel anchored to
 * its control; touch surfaces open a bottom sheet with 44px controls and return
 * focus to the trigger on close.
 */
export function RecoveryDetailsControl({
  testId,
  panelTestId,
  title,
  label,
  children,
  triggerText,
  triggerClassName,
}: RecoveryDetailsControlProps) {
  const { t } = useTranslation();
  const usesTouchDrawer = useTouchDrawer();
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [popoverOpen, setPopoverOpen] = useState(false);
  const triggerClass = touchTriggerClassName(triggerClassName);
  const triggerLabel = t("task:recoveryDetails");

  if (usesTouchDrawer) {
    return (
      <Drawer open={drawerOpen} onOpenChange={setDrawerOpen}>
        <div className="flex min-w-0 flex-wrap items-center gap-1">
          <DrawerTrigger asChild>
            <RecoveryDetailsTrigger testId={testId} label={label} triggerClassName={triggerClass}>
              {triggerText ?? triggerLabel}
            </RecoveryDetailsTrigger>
          </DrawerTrigger>
        </div>
        <DrawerContent
          data-testid={panelTestId}
          className="flex max-h-[min(32rem,calc(100dvh-1rem))] min-h-0 flex-col overflow-hidden rounded-xl pb-[env(safe-area-inset-bottom,0px)] data-[vaul-drawer-direction=bottom]:inset-x-2 data-[vaul-drawer-direction=bottom]:bottom-2 data-[vaul-drawer-direction=bottom]:max-h-[min(32rem,calc(100dvh-1rem))]"
        >
          <DrawerHeader className="flex shrink-0 flex-row items-center justify-between gap-2 border-b px-4 py-2 text-left">
            <DrawerTitle className="min-w-0 break-words text-sm [overflow-wrap:anywhere]">
              {title}
            </DrawerTitle>
            <DrawerClose asChild>
              <Button
                type="button"
                variant="ghost"
                size="icon"
                aria-label={t("common:close")}
                className="h-11 min-h-11 w-11 min-w-11 shrink-0 cursor-pointer"
              >
                <IconX aria-hidden="true" className="size-4" />
              </Button>
            </DrawerClose>
          </DrawerHeader>
          <div className="min-h-0 flex-1 overflow-y-auto overscroll-contain p-4" data-vaul-no-drag>
            {children}
          </div>
        </DrawerContent>
      </Drawer>
    );
  }
  return (
    <Popover open={popoverOpen} onOpenChange={setPopoverOpen}>
      <span className="flex min-w-0 flex-wrap items-center gap-1">
        <PopoverTrigger asChild>
          <RecoveryDetailsTrigger testId={testId} label={label} triggerClassName={triggerClass}>
            {triggerText ?? triggerLabel}
          </RecoveryDetailsTrigger>
        </PopoverTrigger>
      </span>
      <PopoverContent
        data-testid={panelTestId}
        align="end"
        side="top"
        sideOffset={6}
        className="w-80 max-w-[calc(100vw-1rem)] p-3"
      >
        <div className="mb-2 text-xs font-medium">{title}</div>
        {children}
      </PopoverContent>
    </Popover>
  );
}
