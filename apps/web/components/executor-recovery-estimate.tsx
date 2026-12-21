"use client";

import { useState } from "react";
import { IconInfoCircle } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import {
  Drawer,
  DrawerContent,
  DrawerHeader,
  DrawerNested,
  DrawerTitle,
  DrawerTrigger,
} from "@kandev/ui/drawer";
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

export function ExecutorRecoveryEstimateInfo({
  estimate,
  profileName,
  nested = false,
}: {
  estimate?: RecoveryEstimate | null;
  profileName?: string;
  nested?: boolean;
}) {
  const { t } = useTranslation();
  const usesTouchDrawer = useTouchDrawer();
  const [open, setOpen] = useState(false);
  if (!estimate) return null;

  const label = profileName
    ? t("task:recoveryEstimateInfoLabelForProfile", { profileName })
    : t("task:recoveryEstimateInfoLabel");
  const title = t("task:recoveryEstimateInfoTitle");
  const handleEscape = (event: React.KeyboardEvent) => {
    if (event.key === "Enter") {
      event.stopPropagation();
      return;
    }
    if (event.key !== "Escape" || !open) return;
    event.preventDefault();
    event.stopPropagation();
    setOpen(false);
  };
  const trigger = (
    <button
      type="button"
      className={`${controlSizingClassName("icon")} shrink-0 cursor-pointer rounded-md border-0 bg-transparent p-0 text-muted-foreground/70 hover:bg-transparent hover:text-muted-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring`}
      aria-label={label}
      aria-expanded={usesTouchDrawer ? open : undefined}
      aria-haspopup={usesTouchDrawer ? "dialog" : undefined}
      data-testid="executor-recovery-estimate-info"
      onPointerDown={(event) => event.stopPropagation()}
      onClick={(event) => event.stopPropagation()}
      onKeyDown={handleEscape}
    >
      <IconInfoCircle className="h-3.5 w-3.5" aria-hidden="true" />
    </button>
  );

  if (usesTouchDrawer) {
    const DrawerRoot = nested ? DrawerNested : Drawer;
    return (
      <DrawerRoot open={open} onOpenChange={setOpen}>
        <DrawerTrigger asChild>{trigger}</DrawerTrigger>
        <DrawerContent
          className={nested ? "z-[80]" : undefined}
          onKeyDownCapture={(event) => {
            if (event.key !== "Escape" || !open) return;
            event.preventDefault();
            event.stopPropagation();
            setOpen(false);
          }}
        >
          <DrawerHeader>
            <DrawerTitle>{title}</DrawerTitle>
          </DrawerHeader>
          <div className="px-4 pb-[calc(1rem+env(safe-area-inset-bottom))]">
            <ExecutorRecoveryEstimate estimate={estimate} />
          </div>
        </DrawerContent>
      </DrawerRoot>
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
