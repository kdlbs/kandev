"use client";

import { useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import {
  Drawer,
  DrawerClose,
  DrawerContent,
  DrawerDescription,
  DrawerFooter,
  DrawerHeader,
  DrawerTitle,
} from "@kandev/ui/drawer";
import { Tooltip, TooltipContent, TooltipTrigger } from "@kandev/ui/tooltip";
import { cn } from "@/lib/utils";
import { useTouchDrawer } from "@/hooks/use-compact-task-chrome";

type EnvironmentHintProps = {
  /** Accessible name and tooltip heading. */
  label: string;
  description?: ReactNode;
  /** Icon, optionally followed by a count. */
  children: ReactNode;
  className?: string;
  testId?: string;
};

const TRIGGER_CLASS =
  "inline-flex h-5 min-w-5 shrink-0 cursor-default items-center justify-center gap-0.5 rounded px-0.5 text-[11px] tabular-nums outline-none focus-visible:ring-2 focus-visible:ring-ring pointer-coarse:-my-3 pointer-coarse:h-11 pointer-coarse:min-w-11 [&_svg]:size-3.5";

function HintDrawer({ label, description, children, className, testId }: EnvironmentHintProps) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  return (
    <>
      <button
        type="button"
        aria-label={label}
        className={cn(TRIGGER_CLASS, className)}
        onClick={() => setOpen(true)}
        data-testid={testId}
      >
        {children}
      </button>
      <Drawer open={open} onOpenChange={setOpen}>
        <DrawerContent data-testid="env-hint-drawer">
          <DrawerHeader className="text-left">
            <DrawerTitle className={cn("flex items-center gap-2 text-base", className)}>
              {children}
              <span className="text-foreground">{label}</span>
            </DrawerTitle>
            {description && (
              <DrawerDescription className="text-sm">{description}</DrawerDescription>
            )}
          </DrawerHeader>
          <DrawerFooter>
            <DrawerClose asChild>
              <Button type="button" variant="outline" className="min-h-11">
                {t("common:close")}
              </Button>
            </DrawerClose>
          </DrawerFooter>
        </DrawerContent>
      </Drawer>
    </>
  );
}

/**
 * A state icon or info control with a localized name and explanation: a
 * tooltip on fine pointers, a bottom drawer on touch layouts.
 */
export function EnvironmentHint(props: EnvironmentHintProps) {
  const touch = useTouchDrawer();
  if (touch) return <HintDrawer {...props} />;
  const { label, description, children, className, testId } = props;
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <button
          type="button"
          aria-label={label}
          className={cn(TRIGGER_CLASS, className)}
          data-testid={testId}
        >
          {children}
        </button>
      </TooltipTrigger>
      <TooltipContent className="max-w-64" data-testid="env-hint-tooltip">
        <p className="font-medium">{label}</p>
        {description && <p className="text-muted-foreground">{description}</p>}
      </TooltipContent>
    </Tooltip>
  );
}
