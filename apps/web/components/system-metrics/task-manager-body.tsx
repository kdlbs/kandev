"use client";

import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import type {
  SessionResourceEntry,
  ResourceSessionRow,
  TaskManagerTab,
} from "@/lib/types/session-resources";
import type { WorkloadRunObservation } from "@/lib/types/background-work";
import { TaskManagerTasks } from "./task-manager-tasks";
import {
  PerformancePanel,
  ProcessesPanel,
  SessionPicker,
  type PerformanceWindow,
} from "./task-manager-inspect";

function TaskManagerPageStatus({
  state,
  retry,
}: {
  state: "error" | "loading" | "empty";
  retry: () => void;
}) {
  const { t } = useTranslation();
  if (state === "error") {
    return (
      <div
        role="alert"
        className="flex flex-col items-center justify-center gap-2 py-10 text-xs text-muted-foreground"
      >
        <span>{t("system:taskManagerCouldNotRefresh")}</span>
        <Button
          type="button"
          variant="outline"
          size="sm"
          onClick={retry}
          className="min-h-8 cursor-pointer"
        >
          {t("system:taskManagerRetry")}
        </Button>
      </div>
    );
  }
  return (
    <p role="status" className="py-10 text-center text-xs text-muted-foreground">
      {t(state === "loading" ? "system:taskManagerLoading" : "system:taskManagerNoActiveTasks")}
    </p>
  );
}

export function TaskManagerBody({
  tab,
  sessions,
  selectedRow,
  selectedEntry,
  selectedSessionId,
  onSessionChange,
  loading,
  error,
  retry,
  frames,
  query,
  hideIdle,
  expandedSessionId,
  onExpand,
  onOpenProcesses,
  onOpenTask,
  workloads,
  onOpenOutput,
  windowMinutes,
  onWindowChange,
}: {
  tab: TaskManagerTab;
  sessions: ResourceSessionRow[];
  selectedRow: ResourceSessionRow | null;
  selectedEntry: SessionResourceEntry | undefined;
  selectedSessionId: string | null;
  onSessionChange: (id: string | null) => void;
  loading: boolean;
  error: boolean;
  retry: () => void;
  frames: Record<string, SessionResourceEntry>;
  query: string;
  hideIdle: boolean;
  expandedSessionId: string | null;
  onExpand: (id: string | null) => void;
  onOpenProcesses: (row: ResourceSessionRow) => void;
  onOpenTask: (row: ResourceSessionRow) => void;
  workloads: WorkloadRunObservation[];
  onOpenOutput: (workload: WorkloadRunObservation) => void;
  windowMinutes: PerformanceWindow;
  onWindowChange: (value: PerformanceWindow) => void;
}) {
  if (tab === "tasks") {
    return (
      <TaskManagerTasks
        sessions={sessions}
        loading={loading}
        error={error}
        onRetry={retry}
        frames={frames}
        query={query}
        hideIdle={hideIdle}
        expandedSessionId={expandedSessionId}
        onExpand={onExpand}
        onOpenProcesses={onOpenProcesses}
        onOpenTask={onOpenTask}
      />
    );
  }
  if (error) return <TaskManagerPageStatus state="error" retry={retry} />;
  if (loading && sessions.length === 0)
    return <TaskManagerPageStatus state="loading" retry={retry} />;
  if (sessions.length === 0) return <TaskManagerPageStatus state="empty" retry={retry} />;
  return (
    <div className="min-w-0 space-y-3">
      <SessionPicker
        sessions={sessions}
        selectedSessionId={selectedSessionId}
        onChange={onSessionChange}
      />
      {tab === "processes" ? (
        <ProcessesPanel
          row={selectedRow}
          entry={selectedEntry}
          workloads={workloads}
          onOpenOutput={onOpenOutput}
        />
      ) : (
        <PerformancePanel
          row={selectedRow}
          entry={selectedEntry}
          windowMinutes={windowMinutes}
          onWindowChange={onWindowChange}
        />
      )}
    </div>
  );
}
