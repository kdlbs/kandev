"use client";

import { useCallback, useRef, type ReactNode, type RefObject } from "react";
import { useRouter, useSearchParams } from "@/lib/routing/client-router";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { OfficeTaskDetail } from "./[id]/page";
import { TasksListContent } from "./tasks-list-content";

function useTaskPeekNavigation(toolbarFocusRef: RefObject<HTMLDivElement | null>) {
  const router = useRouter();
  const searchParams = useSearchParams();
  const { isFullDesktop } = useResponsiveBreakpoint();
  const peekTaskId = searchParams.get("peek");

  const openTask = useCallback(
    (taskId: string) => {
      if (!isFullDesktop) {
        router.push(`/office/tasks/${encodeURIComponent(taskId)}`);
        return;
      }
      const next = new URLSearchParams(searchParams.toString());
      next.set("peek", taskId);
      router.push(`/office/tasks?${next.toString()}`, { scroll: false });
    },
    [isFullDesktop, router, searchParams],
  );

  const closePeek = useCallback(() => {
    const next = new URLSearchParams(searchParams.toString());
    next.delete("peek");
    const query = next.toString();
    router.replace(`/office/tasks${query ? `?${query}` : ""}`, {
      scroll: false,
      onNavigated: () => {
        window.requestAnimationFrame(() => {
          const row = Array.from(
            document.querySelectorAll<HTMLElement>("[data-office-task-id]"),
          ).find((element) => element.dataset.officeTaskId === peekTaskId);
          const titleButton = row?.querySelector<HTMLElement>("[data-office-task-open]");
          (titleButton ?? row ?? toolbarFocusRef.current)?.focus();
        });
      },
    });
  }, [peekTaskId, router, searchParams, toolbarFocusRef]);

  return { closePeek, isFullDesktop, openTask, peekTaskId };
}

function taskListSurfaceClass(peekTaskId: string | null, isFullDesktop: boolean): string {
  if (!peekTaskId) return "w-full";
  if (!isFullDesktop) return "hidden";
  return "min-h-0 basis-[42%] max-w-[48rem]";
}

function TasksListLayout({
  peekTaskId,
  isFullDesktop,
  toolbarFocusRef,
  onClosePeek,
  children,
}: {
  peekTaskId: string | null;
  isFullDesktop: boolean;
  toolbarFocusRef: RefObject<HTMLDivElement | null>;
  onClosePeek: () => void;
  children: ReactNode;
}) {
  return (
    <div
      className={peekTaskId ? "flex h-full min-h-0 min-w-0" : undefined}
      data-testid={peekTaskId ? "office-task-list-peek-layout" : undefined}
    >
      <section
        className={`min-w-0 ${taskListSurfaceClass(peekTaskId, isFullDesktop)}`}
        aria-hidden={Boolean(peekTaskId && !isFullDesktop)}
        hidden={Boolean(peekTaskId && !isFullDesktop)}
        data-testid="office-task-list-surface"
      >
        <div className="@container min-w-0 px-3 py-4 md:p-6">
          <div ref={toolbarFocusRef} tabIndex={-1} data-testid="office-tasks-toolbar-focus">
            {children}
          </div>
        </div>
      </section>
      {peekTaskId && (
        <aside
          className={`sticky top-0 h-full min-h-0 min-w-0 flex-1 overflow-hidden ${
            isFullDesktop ? "border-l border-border" : ""
          }`}
          data-testid="office-task-peek-panel"
        >
          <OfficeTaskDetail
            key={peekTaskId}
            id={peekTaskId}
            surface={isFullDesktop ? "peek" : "page"}
            onClose={onClosePeek}
          />
        </aside>
      )}
    </div>
  );
}

export function TasksList() {
  const toolbarFocusRef = useRef<HTMLDivElement>(null);
  const { closePeek, isFullDesktop, openTask, peekTaskId } = useTaskPeekNavigation(toolbarFocusRef);

  return (
    <TasksListLayout
      peekTaskId={peekTaskId}
      isFullDesktop={isFullDesktop}
      toolbarFocusRef={toolbarFocusRef}
      onClosePeek={closePeek}
    >
      <TasksListContent peekTaskId={peekTaskId} openTask={openTask} />
    </TasksListLayout>
  );
}
