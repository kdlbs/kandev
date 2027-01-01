import { Fragment, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { IconChevronDown, IconChevronRight, IconPlus } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Sheet, SheetContent } from "@kandev/ui/sheet";
import { useAppStore } from "@/components/state-provider";
import {
  WorkspaceRunningTaskCountBadge,
  WorkspaceRunningTaskCountTooltip,
} from "@/components/workspaces/workspace-running-task-count-badge";
import { TaskSwitcherDrawer } from "./task-switcher-drawer";
import { keepMoveOpenForPromptSuggestions } from "../workflow-move-surface";

export function InlineTaskHeader({
  expanded,
  onExpandedChange,
  onNewTask,
  onEscape,
  showNewTask = true,
}: {
  expanded: boolean;
  onExpandedChange: (expanded: boolean) => void;
  onNewTask: () => void;
  onEscape?: () => void;
  showNewTask?: boolean;
}) {
  const { t } = useTranslation();
  const workspace = useAppStore((state) =>
    state.workspaces.items.find((item) => item.id === state.workspaces.activeId),
  );
  const workspaceId = workspace?.id ?? null;
  const toggle = (
    <Button
      variant="ghost"
      className="cursor-pointer h-11 min-w-11 flex-1 justify-start gap-2 px-0 text-sm font-medium hover:bg-transparent aria-expanded:bg-transparent"
      aria-expanded={expanded}
      aria-controls="mobile-navigation-task-body"
      data-testid="mobile-navigation-tasks-toggle"
      onClick={() => onExpandedChange(!expanded)}
    >
      {t("task:tasks")}
      <WorkspaceRunningTaskCountBadge workspaceId={workspaceId} variant="heading" />
      {expanded ? (
        <IconChevronDown className="size-3.5 text-muted-foreground" />
      ) : (
        <IconChevronRight className="size-3.5 text-muted-foreground" />
      )}
    </Button>
  );
  return (
    <div className="flex items-center gap-2 border-t border-border pt-4">
      <WorkspaceRunningTaskCountTooltip
        workspaceId={workspaceId}
        workspaceName={workspace?.name ?? ""}
        onEscape={onEscape}
      >
        {toggle}
      </WorkspaceRunningTaskCountTooltip>
      {showNewTask && (
        <Button
          variant="ghost"
          className="cursor-pointer size-11 shrink-0 text-muted-foreground hover:text-foreground"
          onClick={onNewTask}
          aria-label={t("task:newTask")}
        >
          <IconPlus className="size-4" />
        </Button>
      )}
    </div>
  );
}

export function TaskPickerSurface({
  presentation,
  workspaceId,
  open,
  onOpenChange,
  onCloseAutoFocus,
  restoreFocusOnClose = true,
  children,
}: {
  presentation?: "sheet" | "drawer";
  workspaceId: string | null;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onCloseAutoFocus?: (event: Event) => void;
  restoreFocusOnClose?: boolean;
} & { children: ReactNode }) {
  const handleCloseAutoFocus = (event: Event) => {
    if (!restoreFocusOnClose) {
      event.preventDefault();
      return;
    }
    onCloseAutoFocus?.(event);
  };

  if (presentation === "drawer")
    return (
      <TaskSwitcherDrawer
        open={open}
        onOpenChange={onOpenChange}
        onCloseAutoFocus={handleCloseAutoFocus}
      >
        <Fragment key={workspaceId}>{children}</Fragment>
      </TaskSwitcherDrawer>
    );
  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent
        onCloseAutoFocus={handleCloseAutoFocus}
        onEscapeKeyDown={keepMoveOpenForPromptSuggestions}
        showCloseButton={false}
        side="left"
        className="w-[85vw] max-w-sm p-0 flex flex-col"
      >
        {children}
      </SheetContent>
    </Sheet>
  );
}

export function useTaskSheetOpener(open: boolean) {
  const [opener, setOpener] = useState({ open: false, current: null as HTMLElement | null });
  if (opener.open !== open) {
    setOpener({
      open,
      current:
        open && document.activeElement instanceof HTMLElement
          ? document.activeElement
          : opener.current,
    });
  }
  return opener;
}
