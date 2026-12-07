"use client";

import { useState, type ReactNode } from "react";
import { Button } from "@kandev/ui/button";
import { Popover, PopoverContent, PopoverTrigger } from "@kandev/ui/popover";
import { ToggleGroup, ToggleGroupItem } from "@kandev/ui/toggle-group";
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
        <ToggleGroupItem
          value="board"
          aria-label={t("kanban:board")}
          data-testid="task-listing-view-board"
          className={cn(
            "cursor-pointer gap-1.5",
            menu
              ? "h-11 min-h-11 flex-1"
              : "h-7 min-h-7 [@media(pointer:coarse)]:h-11 [@media(pointer:coarse)]:min-h-11",
          )}
        >
          <IconLayoutKanban className="size-4" aria-hidden="true" />
          {t("kanban:board")}
        </ToggleGroupItem>
        <ToggleGroupItem
          value="list"
          aria-label={t("kanban:list")}
          data-testid="task-listing-view-list"
          className={cn(
            "cursor-pointer gap-1.5",
            menu
              ? "h-11 min-h-11 flex-1"
              : "h-7 min-h-7 [@media(pointer:coarse)]:h-11 [@media(pointer:coarse)]:min-h-11",
          )}
        >
          <IconList className="size-4" aria-hidden="true" />
          {t("kanban:list")}
        </ToggleGroupItem>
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

  return (
    <Popover open={open} onOpenChange={(next) => onOpenChange(next ? panel : null)}>
      <PopoverTrigger asChild>
        <Button
          variant="outline"
          size="sm"
          aria-label={summary ? `${label}: ${summary}` : label}
          aria-expanded={open}
          data-testid={`task-listing-${panel}-button`}
          className="h-7 min-h-7 cursor-pointer gap-1.5 [@media(pointer:coarse)]:h-11 [@media(pointer:coarse)]:min-h-11"
        >
          <TriggerIcon className="size-4" aria-hidden="true" />
          {label}
          {summary && (
            <span className="max-w-28 truncate text-xs text-muted-foreground">{summary}</span>
          )}
        </Button>
      </PopoverTrigger>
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
