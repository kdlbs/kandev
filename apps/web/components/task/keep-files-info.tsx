import { useEffect, useRef } from "react";
import { IconInfoCircle } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from "@kandev/ui/tooltip";
import { useTranslation } from "react-i18next";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import type { KeepFilesExplanationKey } from "./task-delete-keep-files";

type KeepFilesInfoProps = {
  explanationKey: KeepFilesExplanationKey;
  executor?: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
};

export function KeepFilesInfo({
  explanationKey,
  executor,
  open,
  onOpenChange,
}: KeepFilesInfoProps) {
  const { t } = useTranslation();
  const { isFinePointer } = useResponsiveBreakpoint();
  const containerRef = useRef<HTMLDivElement>(null);
  const description = t(explanationKey, executor ? { executor } : undefined);
  useEffect(() => {
    if (isFinePointer || !open) return;
    const handleOutsidePointerDown = (event: PointerEvent) => {
      if (event.target instanceof Node && !containerRef.current?.contains(event.target)) {
        onOpenChange(false);
      }
    };
    document.addEventListener("pointerdown", handleOutsidePointerDown, true);
    return () => document.removeEventListener("pointerdown", handleOutsidePointerDown, true);
  }, [isFinePointer, onOpenChange, open]);
  const button = (
    <Button
      type="button"
      variant="ghost"
      size="icon"
      aria-label={t("task:deleteKeepFilesInfoLabel")}
      aria-expanded={!isFinePointer ? open : undefined}
      aria-controls={!isFinePointer && open ? "delete-keep-files-info" : undefined}
      data-testid="delete-keep-files-info"
      className={
        isFinePointer
          ? "h-6 min-h-6 w-6 min-w-6 shrink-0 cursor-pointer p-0 text-muted-foreground"
          : "h-11 min-h-11 w-11 min-w-11 shrink-0 cursor-pointer p-0 text-muted-foreground"
      }
      onClick={isFinePointer ? undefined : () => onOpenChange(!open)}
    >
      <IconInfoCircle className="h-4 w-4" aria-hidden="true" />
    </Button>
  );

  if (isFinePointer) {
    return (
      <TooltipProvider>
        <Tooltip open={open} onOpenChange={onOpenChange}>
          <TooltipTrigger asChild>{button}</TooltipTrigger>
          <TooltipContent side="top" className="z-[60] max-w-xs text-left">
            {description}
          </TooltipContent>
        </Tooltip>
      </TooltipProvider>
    );
  }

  return (
    <div ref={containerRef} className="flex shrink-0">
      {button}
    </div>
  );
}

export function KeepFilesInfoDisclosure({
  explanationKey,
  executor,
}: Pick<KeepFilesInfoProps, "explanationKey" | "executor">) {
  const { t } = useTranslation();
  return (
    <div
      id="delete-keep-files-info"
      role="note"
      data-testid="delete-keep-files-info-disclosure"
      className="min-w-0 rounded-md border bg-popover p-2 text-xs leading-relaxed text-popover-foreground"
    >
      {t(explanationKey, executor ? { executor } : undefined)}
    </div>
  );
}
