"use client";

import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { IconSearch, IconX } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Dialog, DialogContent, DialogTitle } from "@kandev/ui/dialog";
import { Input } from "@kandev/ui/input";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { useSystemMetricsSubscription } from "@/hooks/use-system-metrics-subscription";
import { useResourceDemand, useDocumentVisible } from "@/hooks/use-resource-demand";
import { useRouter } from "@/lib/routing/client-router";
import { linkToTask } from "@/lib/links";
import { useDockviewStore } from "@/lib/state/dockview-store";
import {
  closeTaskManager,
  setTaskManagerSession,
  setTaskManagerTab,
  useTaskManagerDialog,
} from "@/lib/state/task-manager-dialog";
import type { ResourceSessionRow, TaskManagerTab } from "@/lib/types/session-resources";
import type { WorkloadRunObservation } from "@/lib/types/background-work";
import { cn } from "@/lib/utils";
import { TaskManagerBody } from "./task-manager-body";
import type { PerformanceWindow } from "./task-manager-inspect";

const TABS: Array<{ value: TaskManagerTab; labelKey: string }> = [
  { value: "tasks", labelKey: "system:taskManagerTabTasks" },
  { value: "processes", labelKey: "system:taskManagerTabProcesses" },
  { value: "performance", labelKey: "system:taskManagerTabPerformance" },
];

export function TaskManagerHost() {
  const state = useTaskManagerDialog();
  const openerRef = useRef<HTMLElement | null>(null);
  useEffect(() => {
    if (state.open) {
      openerRef.current = document.activeElement as HTMLElement | null;
      return;
    }
    const opener = openerRef.current;
    openerRef.current = null;
    if (opener?.isConnected) opener.focus();
  }, [state.open]);
  return (
    <TaskManagerDialog
      open={state.open}
      tab={state.tab}
      sessionId={state.sessionId}
      onTabChange={setTaskManagerTab}
      onSessionChange={setTaskManagerSession}
      onClose={closeTaskManager}
    />
  );
}

function TaskManagerToolbar({
  tab,
  searchOpen,
  query,
  hideIdle,
  onTabChange,
  onToggleSearch,
  onQueryChange,
  onToggleHideIdle,
}: {
  tab: TaskManagerTab;
  searchOpen: boolean;
  query: string;
  hideIdle: boolean;
  onTabChange: (tab: TaskManagerTab) => void;
  onToggleSearch: () => void;
  onQueryChange: (query: string) => void;
  onToggleHideIdle: () => void;
}) {
  const { t } = useTranslation();
  return (
    <>
      <div className="flex shrink-0 flex-wrap items-center gap-2 border-b px-3 py-2">
        <div role="tablist" aria-label={t("system:taskManager")} className="flex gap-1">
          {TABS.map((item) => (
            <button
              key={item.value}
              type="button"
              role="tab"
              aria-selected={tab === item.value}
              data-testid={`task-manager-tab-${item.value}`}
              onClick={() => onTabChange(item.value)}
              className={cn(
                "min-h-8 cursor-pointer rounded-md px-2.5 text-xs font-medium text-muted-foreground hover:bg-muted hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
                tab === item.value && "bg-muted text-foreground",
              )}
            >
              {t(item.labelKey)}
            </button>
          ))}
        </div>
        <div className="ml-auto flex items-center gap-1.5">
          {tab === "tasks" && (
            <Button
              type="button"
              variant={hideIdle ? "secondary" : "ghost"}
              size="sm"
              aria-pressed={hideIdle}
              onClick={onToggleHideIdle}
              className="min-h-8 cursor-pointer"
              data-testid="task-manager-hide-idle"
            >
              {t(hideIdle ? "system:taskManagerShowIdle" : "system:taskManagerHideIdle")}
            </Button>
          )}
          <Button
            type="button"
            variant={searchOpen ? "secondary" : "ghost"}
            size="icon-sm"
            aria-label={t("system:taskManagerSearchButton")}
            aria-expanded={searchOpen}
            onClick={onToggleSearch}
            className={cn("min-h-8 min-w-8 cursor-pointer", tab !== "tasks" && "hidden")}
            data-testid="task-manager-search-button"
          >
            <IconSearch className="size-4" aria-hidden="true" />
          </Button>
        </div>
      </div>
      {tab === "tasks" && searchOpen && (
        <div className="shrink-0 border-b px-3 py-2">
          <Input
            autoFocus
            value={query}
            onChange={(event) => onQueryChange(event.target.value)}
            placeholder={t("system:taskManagerSearch")}
            aria-label={t("system:taskManagerSearch")}
            className="h-8"
            data-testid="task-manager-search"
          />
        </div>
      )}
    </>
  );
}

function TaskManagerTitleRow({ onClose }: { onClose: () => void }) {
  const { t } = useTranslation();
  return (
    <div className="flex shrink-0 items-center justify-between gap-2 border-b px-3 py-2">
      <DialogTitle className="text-sm font-semibold">{t("system:taskManager")}</DialogTitle>
      <Button
        type="button"
        variant="ghost"
        size="icon-sm"
        aria-label={t("system:taskManagerClose")}
        className="min-h-8 min-w-8 cursor-pointer"
        onClick={onClose}
        data-testid="task-manager-close"
      >
        <IconX className="size-4" aria-hidden="true" />
      </Button>
    </div>
  );
}

function useTaskManagerActions({
  selectedRow,
  onSessionChange,
  onTabChange,
  setExpandedSessionId,
  onClose,
}: {
  selectedRow: ResourceSessionRow | null;
  onSessionChange: (sessionId: string | null) => void;
  onTabChange: (tab: TaskManagerTab) => void;
  setExpandedSessionId: (sessionId: string | null) => void;
  onClose: () => void;
}) {
  const storeApi = useAppStoreApi();
  const router = useRouter();
  return {
    openTask: (row: ResourceSessionRow) => {
      const app = storeApi.getState();
      if (row.session_id) app.setActiveSession(row.task_id, row.session_id);
      else app.setActiveTask(row.task_id);
      router.push(linkToTask(row.task_id, { sessionId: row.session_id }));
      onClose();
    },
    openProcesses: (row: ResourceSessionRow) => {
      onSessionChange(row.session_id);
      onTabChange("processes");
      setExpandedSessionId(null);
    },
    openOutput: (workload: WorkloadRunObservation) => {
      const targetSession = workload.session_id ?? selectedRow?.session_id;
      if (!targetSession) return;
      useDockviewStore.getState().addBackgroundWorkPanel?.({
        sessionId: targetSession,
        workId: workload.work_id,
        title: workload.title,
        inCenter: true,
      });
      onClose();
    },
  };
}

export function TaskManagerDialog({
  open,
  tab,
  sessionId,
  onTabChange,
  onSessionChange,
  onClose,
}: {
  open: boolean;
  tab: TaskManagerTab;
  sessionId: string | null;
  onTabChange: (tab: TaskManagerTab) => void;
  onSessionChange: (sessionId: string | null) => void;
  onClose: () => void;
}) {
  const visible = useDocumentVisible();
  const frames = useAppStore((state) => state.system.resources);
  const workloads = useAppStore((state) => state.backgroundWork.workloadsBySessionId);
  const [expandedSessionId, setExpandedSessionId] = useState<string | null>(null);
  const [searchOpen, setSearchOpen] = useState(false);
  const [query, setQuery] = useState("");
  const [hideIdle, setHideIdle] = useState(false);
  const [windowMinutes, setWindowMinutes] = useState<PerformanceWindow>(5);
  const { sessions, loading, error, retry } = useResourceDemand({
    open,
    visible,
    tab,
    selectedSessionId: sessionId,
    onSelectionInvalid: () => onSessionChange(null),
  });
  useSystemMetricsSubscription(open && tab === "performance", open && tab === "performance");
  useEffect(() => {
    if (open) return;
    setSearchOpen(false);
    setQuery("");
    setHideIdle(false);
    setExpandedSessionId(null);
  }, [open]);
  const selectedRow = sessions.find((row) => row.session_id === sessionId) ?? null;
  const selectedEntry = sessionId ? frames[sessionId] : undefined;
  const selectedWorkloads = selectedRow ? (workloads[selectedRow.session_id] ?? []) : [];
  const { openTask, openProcesses, openOutput } = useTaskManagerActions({
    selectedRow,
    onSessionChange,
    onTabChange,
    setExpandedSessionId,
    onClose,
  });
  return (
    <Dialog open={open} onOpenChange={(next) => !next && onClose()}>
      {open && (
        <DialogContent
          showCloseButton={false}
          className="flex h-[min(44rem,90vh)] w-[min(72rem,95vw)] max-w-none flex-col gap-0 overflow-hidden p-0 max-sm:w-[calc(100vw-1rem)] max-sm:rounded-xl sm:max-w-none"
          data-testid="task-manager-dialog"
        >
          <TaskManagerTitleRow onClose={onClose} />
          <TaskManagerToolbar
            tab={tab}
            searchOpen={searchOpen}
            query={query}
            hideIdle={hideIdle}
            onTabChange={onTabChange}
            onToggleSearch={() => setSearchOpen((current) => !current)}
            onQueryChange={setQuery}
            onToggleHideIdle={() => setHideIdle((current) => !current)}
          />
          <div className="min-h-0 min-w-0 flex-1 overflow-y-auto p-3">
            <TaskManagerBody
              tab={tab}
              sessions={sessions}
              selectedRow={selectedRow}
              selectedEntry={selectedEntry}
              selectedSessionId={sessionId}
              onSessionChange={onSessionChange}
              loading={loading}
              error={error}
              retry={retry}
              frames={frames}
              query={query}
              hideIdle={hideIdle}
              expandedSessionId={expandedSessionId}
              onExpand={setExpandedSessionId}
              onOpenProcesses={openProcesses}
              onOpenTask={openTask}
              workloads={selectedWorkloads}
              onOpenOutput={openOutput}
              windowMinutes={windowMinutes}
              onWindowChange={setWindowMinutes}
            />
          </div>
        </DialogContent>
      )}
    </Dialog>
  );
}
