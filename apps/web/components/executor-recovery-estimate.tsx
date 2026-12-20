"use client";

import { useState } from "react";
import { IconInfoCircle } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import { Drawer, DrawerContent, DrawerHeader, DrawerTitle, DrawerTrigger } from "@kandev/ui/drawer";
import { Tooltip, TooltipContent, TooltipTrigger } from "@kandev/ui/tooltip";
import { useTouchDrawer } from "@/hooks/use-compact-task-chrome";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import type { RecoveryEstimate } from "@/lib/types/http";
import { recoveryEstimateOutputText, recoveryWorkspaceLifetimeText } from "@/lib/recovery-display";

export function ExecutorRecoveryEstimate({ estimate }: { estimate?: RecoveryEstimate | null }) {
  const { t } = useTranslation();
  const workspace = recoveryWorkspaceLifetimeText(estimate?.workspace_lifetime, t);
  const output = recoveryEstimateOutputText(estimate?.output_recovery, t);
  return (
    <div
      className="mt-1.5 min-w-0 space-y-1 text-[11px] text-muted-foreground"
      data-testid="executor-recovery-estimate"
    >
      <p className="min-w-0 break-words [overflow-wrap:anywhere]">{workspace}</p>
      <p className="min-w-0 break-words [overflow-wrap:anywhere]">{output}</p>
    </div>
  );
}

export function ExecutorRecoveryEstimateInfo({ estimate }: { estimate?: RecoveryEstimate | null }) {
  const { t } = useTranslation();
  const usesTouchDrawer = useTouchDrawer();
  const [open, setOpen] = useState(false);
  if (!estimate) return null;

  const label = t("task:recoveryEstimateInfoLabel");
  const title = t("task:recoveryEstimateInfoTitle");
  const trigger = (
    <button
      type="button"
      className={`${controlSizingClassName("icon")} shrink-0 cursor-pointer rounded-md border-0 bg-transparent p-0 text-muted-foreground/70 hover:bg-transparent hover:text-muted-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring`}
      aria-label={label}
      aria-expanded={usesTouchDrawer ? open : undefined}
      aria-haspopup={usesTouchDrawer ? "dialog" : undefined}
      data-testid="executor-recovery-estimate-info"
    >
      <IconInfoCircle className="h-3.5 w-3.5" aria-hidden="true" />
    </button>
  );

  if (usesTouchDrawer) {
    return (
      <Drawer open={open} onOpenChange={setOpen}>
        <DrawerTrigger asChild>{trigger}</DrawerTrigger>
        <DrawerContent>
          <DrawerHeader>
            <DrawerTitle>{title}</DrawerTitle>
          </DrawerHeader>
          <div className="px-4 pb-[calc(1rem+env(safe-area-inset-bottom))]">
            <ExecutorRecoveryEstimate estimate={estimate} />
          </div>
        </DrawerContent>
      </Drawer>
    );
  }

  return (
    <Tooltip open={open} onOpenChange={setOpen}>
      <TooltipTrigger
        asChild
        onClick={(event) => {
          event.preventDefault();
          setOpen(true);
        }}
      >
        {trigger}
      </TooltipTrigger>
      <TooltipContent side="top" className="z-[60] max-w-xs">
        <ExecutorRecoveryEstimate estimate={estimate} />
      </TooltipContent>
    </Tooltip>
  );
}
