import { lazy, Suspense, useEffect, useState } from "react";
import { useAppStore } from "@/components/state-provider";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { useKanbanOff } from "@/hooks/use-workspace-apps";

const TaskPicker = lazy(() =>
  import("./session-task-switcher-sheet").then((module) => ({
    default: module.SessionTaskSwitcherSheet,
  })),
);

function taskPickerOpener() {
  const active = document.activeElement;
  if (
    active instanceof HTMLElement &&
    active !== document.body &&
    !active.closest('[data-testid="mobile-task-context-drawer"]')
  ) {
    return active;
  }
  return document.querySelector<HTMLElement>('[data-task-context-trigger="true"]');
}

/** Owns task dialogs above layout changes so rotating a phone preserves drafts. */
export function ResponsiveTaskPicker({
  workspaceId,
  workflowId,
}: {
  workspaceId: string | null;
  workflowId: string | null;
}) {
  const { isMobile } = useResponsiveBreakpoint();
  const kanbanOff = useKanbanOff(workspaceId);
  const open = useAppStore((state) => state.mobileSession.isTaskSwitcherOpen);
  const setOpen = useAppStore((state) => state.setMobileSessionTaskSwitcherOpen);
  const [requested, setRequested] = useState(false);
  const [entry, setEntry] = useState({ open: false, opener: null as HTMLElement | null });
  if (open && !requested) setRequested(true);
  if (entry.open !== open) {
    setEntry({
      open,
      opener: open ? taskPickerOpener() : entry.opener,
    });
  }
  useEffect(() => {
    if (kanbanOff && open) setOpen(false);
  }, [kanbanOff, open, setOpen]);
  if (kanbanOff || (!requested && !open)) return null;
  return (
    <Suspense fallback={null}>
      <TaskPicker
        workspaceId={workspaceId}
        workflowId={workflowId}
        open={open}
        onOpenChange={setOpen}
        presentation={isMobile ? "drawer" : "sheet"}
        focusReturnRef={{ current: entry.opener }}
        onCloseAutoFocus={(event) => {
          event.preventDefault();
          if (entry.opener?.isConnected) entry.opener.focus({ preventScroll: true });
          else {
            document
              .querySelector<HTMLButtonElement>('[data-task-context-trigger="true"]')
              ?.focus({ preventScroll: true });
          }
        }}
      />
    </Suspense>
  );
}
