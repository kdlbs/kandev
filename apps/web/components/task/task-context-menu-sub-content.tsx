import type { ComponentProps } from "react";
import { ContextMenuPortal } from "@kandev/ui/context-menu";
import { useContext } from "react";
import { ActionSheetContext, ContextMenuSubContent } from "./task-action-sheet-items";
import { cn } from "@/lib/utils";

/** Portal each level so a positioned parent cannot become a submenu's containing block. */
export function TaskContextMenuSubContent({
  className,
  ...props
}: ComponentProps<typeof ContextMenuSubContent>) {
  if (useContext(ActionSheetContext)) return <ContextMenuSubContent {...props} />;
  return (
    <ContextMenuPortal>
      <ContextMenuSubContent
        {...props}
        className={cn(
          "max-h-(--radix-context-menu-content-available-height) max-w-[calc(100vw-16px)] overflow-x-hidden overflow-y-auto overscroll-contain",
          className,
        )}
      />
    </ContextMenuPortal>
  );
}
