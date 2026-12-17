"use client";

import { forwardRef, type ReactNode } from "react";
import { Tooltip, TooltipContent, TooltipTrigger } from "@kandev/ui/tooltip";

type PanelToolbarIconButtonProps = {
  onClick: () => void;
  label: string;
  icon: ReactNode;
};

/** Toolbar icon button shared by the Files and Changes panel headers. */
export const PanelToolbarIconButton = forwardRef<HTMLButtonElement, PanelToolbarIconButtonProps>(
  function PanelToolbarIconButton({ onClick, label, icon }, ref) {
    return (
      <Tooltip>
        <TooltipTrigger asChild>
          <button
            ref={ref}
            type="button"
            className="inline-flex h-6 w-6 shrink-0 items-center justify-center rounded text-muted-foreground hover:bg-muted hover:text-foreground cursor-pointer max-md:h-11 [@media(pointer:coarse)]:h-11 max-md:w-11 [@media(pointer:coarse)]:w-11"
            aria-label={label}
            onClick={onClick}
          >
            {icon}
          </button>
        </TooltipTrigger>
        <TooltipContent>{label}</TooltipContent>
      </Tooltip>
    );
  },
);
