"use client";

import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { IconSearch, IconX } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Dialog, DialogContent, DialogTitle } from "@kandev/ui/dialog";
import { Input } from "@kandev/ui/input";
import { Switch } from "@kandev/ui/switch";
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
import type {
  ResourceSessionRow,
  SessionResourceEntry,
  TaskManagerTab,
} from "@/lib/types/session-resources";
import type { WorkloadRunObservation } from "@/lib/types/background-work";
import { cn } from "@/lib/utils";
import { TaskManagerBody } from "./task-manager-body";
import { SelectedSessionFooter, TaskManagerFooter } from "./task-manager-footer";
import {
  PerformanceWindowControl,
  SessionPicker,
  type PerformanceWindow,
} from "./task-manager-picker";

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

function TaskManagerSearch({
  searchOpen,
  query,
  onOpenSearch,
  onCollapseSearch,
  onQueryChange,
}: {
  searchOpen: boolean;
  query: string;
  onOpenSearch: () => void;
  onCollapseSearch: () => void;
  onQueryChange: (query: string) => void;
}) {
  const { t } = useTranslation();
  if (!searchOpen) {
    return (
      <Button
        type="button"
        variant="ghost"
        size="icon-sm"
        aria-label={t("system:taskManagerSearchButton")}
        onClick={onOpenSearch}
        className="min-h-8 min-w-8 cursor-pointer max-sm:min-h-11 max-sm:min-w-11"
        data-testid="task-manager-search-button"
      >
        <IconSearch className="size-4" aria-hidden="true" />
      </Button>
    );
  }
  return (
    <div className="relative order-last w-full sm:order-none sm:w-52">
      <IconSearch
        className="pointer-events-none absolute left-2 top-1/2 size-3.5 -translate-y-1/2 text-muted-foreground"
        aria-hidden="true"
      />
      <Input
        autoFocus
        value={query}
        onChange={(event) => onQueryChange(event.target.value)}
        placeholder={t("system:taskManagerSearchPlaceholder")}
        aria-label={t("system:taskManagerSearchButton")}
        className="h-8 pl-7 max-sm:h-11"
        data-testid="task-manager-search"
        onBlur={() => {
          if (query.trim() === "") onCollapseSearch();
        }}
        onKeyDown={(event) => {
          if (event.key !== "Escape") return;
          event.preventDefault();
          event.stopPropagation();
          onQueryChange("");
          onCollapseSearch();
        }}
      />
    </div>
  );
}

function TaskManagerTabs({
  tab,
  onSelect,
}: {
  tab: TaskManagerTab;
  onSelect: (tab: TaskManagerTab) => void;
}) {
  const { t } = useTranslation();
  return (
    <div
      role="tablist"
      aria-label={t("system:taskManager")}
      className="flex gap-1 rounded-lg bg-muted/50 p-0.5"
    >
      {TABS.map((item) => (
        <button
          key={item.value}
          type="button"
          role="tab"
          aria-selected={tab === item.value}
          data-testid={`task-manager-tab-${item.value}`}
          onClick={() => onSelect(item.value)}
          className={cn(
            "min-h-8 cursor-pointer rounded-md px-2.5 text-xs font-medium text-muted-foreground hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
            tab === item.value && "bg-background text-foreground shadow-sm",
          )}
        >
          {t(item.labelKey)}
        </button>
      ))}
    </div>
  );
}

function TaskManagerToolbar({
  tab,
  searchOpen,
  query,
  hideIdle,
  onTabChange,
  onOpenSearch,
  onCollapseSearch,
  onQueryChange,
  onToggleHideIdle,
  sessions,
  frames,
  selectedSessionId,
  onSessionChange,
  windowMinutes,
  onWindowChange,
  pickerOpen,
  onPickerOpenChange,
}: {
  tab: TaskManagerTab;
  searchOpen: boolean;
  query: string;
  hideIdle: boolean;
  onTabChange: (tab: TaskManagerTab) => void;
  onOpenSearch: () => void;
  onCollapseSearch: () => void;
  onQueryChange: (query: string) => void;
  onToggleHideIdle: () => void;
  sessions: ResourceSessionRow[];
  frames: Record<string, SessionResourceEntry>;
  selectedSessionId: string | null;
  onSessionChange: (sessionId: string | null) => void;
  windowMinutes: PerformanceWindow;
  onWindowChange: (value: PerformanceWindow) => void;
  pickerOpen: boolean;
  onPickerOpenChange: (open: boolean) => void;
}) {
  const { t } = useTranslation();
  const selectTab = (next: TaskManagerTab) => {
    onPickerOpenChange(false);
    onTabChange(next);
  };
  return (
    <div
      data-testid="task-manager-toolbar"
      className="flex shrink-0 flex-wrap items-center gap-2 px-4 pb-2"
    >
      <TaskManagerTabs tab={tab} onSelect={selectTab} />
      <div className="flex-1 max-sm:hidden" />
      {tab === "tasks" && (
        <TaskManagerSearch
          searchOpen={searchOpen}
          query={query}
          onOpenSearch={onOpenSearch}
          onCollapseSearch={onCollapseSearch}
          onQueryChange={onQueryChange}
        />
      )}
      {tab === "tasks" && (
        <label
          htmlFor="task-manager-hide-idle"
          className="flex shrink-0 cursor-pointer items-center gap-2 text-xs text-muted-foreground"
        >
          <Switch
            id="task-manager-hide-idle"
            checked={hideIdle}
            onCheckedChange={onToggleHideIdle}
            data-testid="task-manager-hide-idle"
          />
          <span>{t("system:taskManagerHideIdle")}</span>
        </label>
      )}
      {tab !== "tasks" && sessions.length > 0 && (
        <div className="flex min-w-0 items-center gap-2 max-sm:w-full max-sm:flex-col max-sm:items-stretch">
          {tab === "performance" && (
            <PerformanceWindowControl value={windowMinutes} onChange={onWindowChange} />
          )}
          <SessionPicker
            sessions={sessions}
            frames={frames}
            selectedSessionId={selectedSessionId}
            open={pickerOpen}
            onOpenChange={onPickerOpenChange}
            onChange={onSessionChange}
          />
        </div>
      )}
    </div>
  );
}
function TaskManagerTitleRow({ onClose }: { onClose: () => void }) {
  const { t } = useTranslation();
  return (
    <div className="flex shrink-0 items-center justify-between gap-2 px-4 pb-1 pt-4">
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

function useTaskManagerControls(open: boolean) {
  const [expandedSessionId, setExpandedSessionId] = useState<string | null>(null);
  const [searchOpen, setSearchOpen] = useState(false);
  const [query, setQuery] = useState("");
  const [hideIdle, setHideIdle] = useState(true);
  const [windowMinutes, setWindowMinutes] = useState<PerformanceWindow>(5);
  const [pickerOpen, setPickerOpen] = useState(false);
  useEffect(() => {
    if (open) return;
    setExpandedSessionId(null);
    setSearchOpen(false);
    setQuery("");
    setHideIdle(true);
    setPickerOpen(false);
  }, [open]);
  const collapseSearch = () => {
    setSearchOpen(false);
    setQuery("");
  };
  return {
    expandedSessionId,
    setExpandedSessionId,
    searchOpen,
    setSearchOpen,
    query,
    setQuery,
    hideIdle,
    setHideIdle,
    windowMinutes,
    setWindowMinutes,
    pickerOpen,
    setPickerOpen,
    collapseSearch,
  };
}

type TaskManagerContentProps = {
  tab: TaskManagerTab;
  sessionId: string | null;
  onTabChange: (tab: TaskManagerTab) => void;
  onSessionChange: (sessionId: string | null) => void;
  onClose: () => void;
  searchOpen: boolean;
  query: string;
  hideIdle: boolean;
  expandedSessionId: string | null;
  windowMinutes: PerformanceWindow;
  pickerOpen: boolean;
  sessions: ResourceSessionRow[];
  selectedRow: ResourceSessionRow | null;
  selectedEntry: SessionResourceEntry | undefined;
  loading: boolean;
  error: boolean;
  retry: () => void;
  frames: Record<string, SessionResourceEntry>;
  workloads: Record<string, WorkloadRunObservation[]>;
  openProcesses: (row: ResourceSessionRow) => void;
  openTask: (row: ResourceSessionRow) => void;
  openOutput: (workload: WorkloadRunObservation) => void;
  setExpandedSessionId: (id: string | null) => void;
  setSearchOpen: (open: boolean) => void;
  setQuery: (query: string) => void;
  setHideIdle: (toggle: (current: boolean) => boolean) => void;
  collapseSearch: () => void;
  setWindowMinutes: (minutes: PerformanceWindow) => void;
  setPickerOpen: (open: boolean) => void;
};

function TaskManagerContent(props: TaskManagerContentProps) {
  const { tab, sessionId, frames, sessions, selectedRow, selectedEntry, workloads } = props;
  const selectedWorkloads = selectedRow ? (workloads[selectedRow.session_id] ?? []) : [];
  const { openTask, openProcesses, openOutput } = useTaskManagerActions({
    selectedRow,
    onSessionChange: props.onSessionChange,
    onTabChange: props.onTabChange,
    setExpandedSessionId: props.setExpandedSessionId,
    onClose: props.onClose,
  });
  return (
    <DialogContent
      showCloseButton={false}
      className="flex h-[min(44rem,90vh)] w-[min(72rem,95vw)] max-w-none flex-col gap-0 overflow-hidden p-0 max-sm:w-[calc(100vw-1rem)] max-sm:rounded-xl sm:max-w-none"
      data-testid="task-manager-dialog"
      onEscapeKeyDown={(event) => {
        if (props.pickerOpen) {
          event.preventDefault();
          props.setPickerOpen(false);
          return;
        }
        if (!props.searchOpen) return;
        event.preventDefault();
        props.setQuery("");
        props.setSearchOpen(false);
      }}
    >
      <TaskManagerTitleRow onClose={props.onClose} />
      <TaskManagerToolbar
        tab={tab}
        searchOpen={props.searchOpen}
        query={props.query}
        hideIdle={props.hideIdle}
        onTabChange={props.onTabChange}
        onOpenSearch={() => props.setSearchOpen(true)}
        onCollapseSearch={props.collapseSearch}
        onQueryChange={props.setQuery}
        onToggleHideIdle={() => props.setHideIdle((current) => !current)}
        sessions={sessions}
        frames={frames}
        selectedSessionId={sessionId}
        onSessionChange={props.onSessionChange}
        windowMinutes={props.windowMinutes}
        onWindowChange={props.setWindowMinutes}
        pickerOpen={props.pickerOpen}
        onPickerOpenChange={props.setPickerOpen}
      />
      <div className="min-h-0 min-w-0 flex-1 overflow-y-auto px-4 pb-3">
        <TaskManagerBody
          tab={tab}
          sessions={sessions}
          selectedRow={selectedRow}
          selectedEntry={selectedEntry}
          loading={props.loading}
          error={props.error}
          retry={props.retry}
          frames={frames}
          query={props.query}
          hideIdle={props.hideIdle}
          expandedSessionId={props.expandedSessionId}
          onExpand={props.setExpandedSessionId}
          onOpenProcesses={openProcesses}
          onOpenTask={openTask}
          workloads={selectedWorkloads}
          onOpenOutput={openOutput}
          windowMinutes={props.windowMinutes}
        />
      </div>
      {tab === "tasks" ? (
        <TaskManagerFooter sessions={sessions} frames={frames} />
      ) : (
        <SelectedSessionFooter row={selectedRow} entry={selectedEntry} onOpenTask={openTask} />
      )}
    </DialogContent>
  );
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
  const {
    expandedSessionId,
    setExpandedSessionId,
    searchOpen,
    setSearchOpen,
    query,
    setQuery,
    hideIdle,
    setHideIdle,
    windowMinutes,
    setWindowMinutes,
    pickerOpen,
    setPickerOpen,
    collapseSearch,
  } = useTaskManagerControls(open);
  const { sessions, loading, error, retry } = useResourceDemand({
    open,
    visible,
    tab,
    selectedSessionId: sessionId,
    expandedSessionId,
    query,
    onSelectionInvalid: () => onSessionChange(null),
  });
  useEffect(() => {
    if (!open || tab === "tasks" || sessionId || sessions.length === 0) return;
    onSessionChange(sessions[0].session_id);
  }, [open, tab, sessionId, sessions, onSessionChange]);
  useSystemMetricsSubscription(open && tab === "performance", open && tab === "performance");
  const selectedRow = sessions.find((row) => row.session_id === sessionId) ?? null;
  const selectedEntry = sessionId ? frames[sessionId] : undefined;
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
        <TaskManagerContent
          tab={tab}
          sessionId={sessionId}
          onTabChange={onTabChange}
          onSessionChange={onSessionChange}
          onClose={onClose}
          searchOpen={searchOpen}
          query={query}
          hideIdle={hideIdle}
          expandedSessionId={expandedSessionId}
          windowMinutes={windowMinutes}
          pickerOpen={pickerOpen}
          sessions={sessions}
          selectedRow={selectedRow}
          selectedEntry={selectedEntry}
          loading={loading}
          error={error}
          retry={retry}
          frames={frames}
          workloads={workloads}
          openProcesses={openProcesses}
          openTask={openTask}
          openOutput={openOutput}
          setExpandedSessionId={setExpandedSessionId}
          setSearchOpen={setSearchOpen}
          setQuery={setQuery}
          setHideIdle={setHideIdle}
          collapseSearch={collapseSearch}
          setWindowMinutes={setWindowMinutes}
          setPickerOpen={setPickerOpen}
        />
      )}
    </Dialog>
  );
}
