"use client";

import {
  useCallback,
  useLayoutEffect,
  useRef,
  useState,
  type ReactNode,
  type RefObject,
} from "react";
import { useTranslation } from "react-i18next";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { useRouter, useSearchParams } from "@/lib/routing/client-router";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { t as i18nT } from "@/lib/i18n";
import { toast } from "@/lib/toast/sonner";
import { EmptyState } from "../components/shared/empty-state";
import { OfficeTaskDetail } from "./[id]/page";
import { importLegacyTaskFilters } from "./task-filter-settings";
import { bindTaskViewPreferences } from "./task-view-preferences";
import { TasksListContent } from "./tasks-list-content";

function useReadyTaskWorkspace(workspaceId: string | null) {
  const store = useAppStoreApi();
  const [ready, setReady] = useState<string | null>(null);

  useLayoutEffect(() => {
    if (!workspaceId) {
      setReady(null);
      return;
    }
    const unsubscribe = bindTaskViewPreferences(store, workspaceId);
    let active = true;
    const imported = importLegacyTaskFilters(store, workspaceId);
    if (imported) {
      void imported
        .catch(() => toast.error(i18nT("office:failedToSaveSettings")))
        .finally(() => {
          if (active) setReady(workspaceId);
        });
    } else {
      setReady(workspaceId);
    }
    return () => {
      active = false;
      unsubscribe();
    };
  }, [store, workspaceId]);

  return ready === workspaceId;
}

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
  const { t } = useTranslation();
  const workspaceId = useAppStore((state) => state.workspaces.activeId);
  const ready = useReadyTaskWorkspace(workspaceId);
  const toolbarFocusRef = useRef<HTMLDivElement>(null);
  const { closePeek, isFullDesktop, openTask, peekTaskId } = useTaskPeekNavigation(toolbarFocusRef);

  if (!workspaceId) return <EmptyState message={t("task:reasonSelectWorkspace")} />;
  if (!ready) return <EmptyState message={t("office:loadingTasks")} />;

  return (
    <TasksListLayout
      peekTaskId={peekTaskId}
      isFullDesktop={isFullDesktop}
      toolbarFocusRef={toolbarFocusRef}
      onClosePeek={closePeek}
    >
      <TasksListContent
        key={workspaceId}
        workspaceId={workspaceId}
        peekTaskId={peekTaskId}
        openTask={openTask}
      />
    </TasksListLayout>
  );
}
