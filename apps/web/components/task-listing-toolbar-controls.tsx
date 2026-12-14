"use client";

import { useState, type ReactNode } from "react";
import { Button } from "@kandev/ui/button";
import { Popover, PopoverContent, PopoverTrigger } from "@kandev/ui/popover";
import { ToggleGroup, ToggleGroupItem } from "@kandev/ui/toggle-group";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import { Tooltip, TooltipContent, TooltipTrigger } from "@kandev/ui/tooltip";
import {
  IconAdjustmentsHorizontal,
  IconFilter,
  IconLayoutKanban,
  IconList,
} from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import { cn } from "@/lib/utils";

export type TaskListingToolbarView = "board" | "list";
type ToolbarPanel = "filter" | "display";

type TaskListingToolbarControlsProps = {
  view: TaskListingToolbarView | undefined;
  onViewChange: (view: TaskListingToolbarView) => void;
  filterContent: ReactNode;
  displayContent: ReactNode;
  filterSummary?: string;
  displaySummary?: string;
  presentation?: "toolbar" | "menu";
  className?: string;
};

function ViewControls({
  view,
  onViewChange,
  menu = false,
}: Pick<TaskListingToolbarControlsProps, "view" | "onViewChange"> & { menu?: boolean }) {
  const { t } = useTranslation();
  const boardLabel = t("kanban:board");
  const listLabel = t("kanban:list");
  const renderViewButton = (value: TaskListingToolbarView, label: string, icon: ReactNode) => {
    const button = (
      <ToggleGroupItem
        value={value}
        aria-label={label}
        data-state={view === value ? "on" : "off"}
        data-testid={`task-listing-view-${value}`}
        className={cn(
          "cursor-pointer",
          menu ? "h-11 min-h-11 flex-1" : controlSizingClassName("icon", "gap-0 px-0"),
        )}
      >
        {icon}
        {menu && label}
      </ToggleGroupItem>
    );
    return menu ? (
      button
    ) : (
      <Tooltip>
        <TooltipTrigger asChild>{button}</TooltipTrigger>
        <TooltipContent>{label}</TooltipContent>
      </Tooltip>
    );
  };

  return (
    <div role="group" aria-label={t("kanban:view")}>
      <ToggleGroup
        type="single"
        value={view ?? ""}
        onValueChange={(value) => {
          if (value === "board" || value === "list") onViewChange(value);
        }}
        variant="outline"
        className={cn(menu && "w-full")}
      >
        {renderViewButton(
          "board",
          boardLabel,
          <IconLayoutKanban className="size-4" aria-hidden="true" />,
        )}
        {renderViewButton("list", listLabel, <IconList className="size-4" aria-hidden="true" />)}
      </ToggleGroup>
    </div>
  );
}

function ToolbarPanelButton({
  panel,
  openPanel,
  onOpenChange,
  summary,
  children,
}: {
  panel: ToolbarPanel;
  openPanel: ToolbarPanel | null;
  onOpenChange: (panel: ToolbarPanel | null) => void;
  summary?: string;
  children: ReactNode;
}) {
  const { t } = useTranslation();
  const labelKey = panel === "filter" ? "kanban:filter" : "kanban:display";
  const TriggerIcon = panel === "filter" ? IconFilter : IconAdjustmentsHorizontal;
  const label = t(labelKey);
  const open = openPanel === panel;
  const accessibleName = summary ? `${label}: ${summary}` : label;

  return (
    <Popover open={open} onOpenChange={(next) => onOpenChange(next ? panel : null)}>
      <Tooltip>
        <TooltipTrigger asChild>
          <PopoverTrigger asChild>
            <Button
              variant="outline"
              size="icon"
              aria-label={accessibleName}
              aria-expanded={open}
              data-testid={`task-listing-${panel}-button`}
              className="relative cursor-pointer"
            >
              <TriggerIcon className="size-4" aria-hidden="true" />
              {summary && (
                <span
                  className="absolute right-1 top-1 size-1.5 rounded-full bg-primary"
                  aria-hidden="true"
                />
              )}
            </Button>
          </PopoverTrigger>
        </TooltipTrigger>
        <TooltipContent>{accessibleName}</TooltipContent>
      </Tooltip>
      <PopoverContent
        align="end"
        data-testid={`task-listing-${panel}-content`}
        className="max-h-(--radix-popover-content-available-height) w-[min(360px,calc(100vw-2rem))] overflow-y-auto p-3"
        onPointerDownOutside={(event) => {
          const target = event.target as HTMLElement;
          if (target.closest('[data-slot="select-content"]')) event.preventDefault();
        }}
      >
        <h2 className="sr-only">{label}</h2>
        {children}
      </PopoverContent>
    </Popover>
  );
}

export function TaskListingToolbarControls({
  view,
  onViewChange,
  filterContent,
  displayContent,
  filterSummary,
  displaySummary,
  presentation = "toolbar",
  className,
}: TaskListingToolbarControlsProps) {
  const { t } = useTranslation();
  const [openPanel, setOpenPanel] = useState<ToolbarPanel | null>(null);

  if (presentation === "menu") {
    return (
      <div className={cn("space-y-4", className)} data-testid="task-listing-menu-controls">
        <ViewControls view={view} onViewChange={onViewChange} menu />
        <section className="space-y-2" aria-labelledby="task-listing-menu-filter-title">
          <h2 id="task-listing-menu-filter-title" className="text-sm font-medium">
            {t("kanban:filter")}
          </h2>
          {filterContent}
        </section>
        <section className="space-y-2" aria-labelledby="task-listing-menu-display-title">
          <h2 id="task-listing-menu-display-title" className="text-sm font-medium">
            {t("kanban:display")}
          </h2>
          {displayContent}
        </section>
      </div>
    );
  }

  return (
    <div
      className={cn("flex items-center gap-2", className)}
      data-testid="task-listing-toolbar-controls"
    >
      <ViewControls view={view} onViewChange={onViewChange} />
      <ToolbarPanelButton
        panel="filter"
        openPanel={openPanel}
        onOpenChange={setOpenPanel}
        summary={filterSummary}
      >
        {filterContent}
      </ToolbarPanelButton>
      <ToolbarPanelButton
        panel="display"
        openPanel={openPanel}
        onOpenChange={setOpenPanel}
        summary={displaySummary}
      >
        {displayContent}
      </ToolbarPanelButton>
    </div>
  );
}
