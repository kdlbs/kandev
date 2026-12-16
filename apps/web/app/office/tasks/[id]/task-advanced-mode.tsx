"use client";

import dynamic from "@/lib/routing/client-dynamic";
import TaskLink from "@/components/routing/task-link";
import { IconInfoCircle } from "@tabler/icons-react";
import { Label } from "@kandev/ui/label";
import { Switch } from "@kandev/ui/switch";
import { StatusIcon } from "./status-icon";
import { useAdvancedSession } from "./use-advanced-session";
import { ExecutionIndicator } from "../../components/execution-indicator";
import { useOfficeTopbar } from "../../components/office-topbar-context";
import type { Task, TaskComment } from "./types";
import { useAppStore } from "@/components/state-provider";
import { selectOfficeTaskIsRunning } from "@/lib/state/slices/office/selectors";
import { useTranslation } from "react-i18next";
import { TaskLaunchErrorProvider } from "@/components/task/task-launch-error-context";
import { TaskSharedError } from "@/components/task/task-shared-error";

const OfficeDockviewLayout = dynamic(
  () => import("./office-dockview-layout").then((m) => ({ default: m.OfficeDockviewLayout })),
  { ssr: false },
);

type TaskAdvancedModeProps = {
  task: Task;
  comments?: TaskComment[];
  onToggleSimple: () => void;
  preferredSessionId?: string;
};

export function TaskAdvancedMode({
  task,
  comments = [],
  onToggleSimple,
  preferredSessionId,
}: TaskAdvancedModeProps) {
  const { t } = useTranslation();
  const isRunning = useAppStore((s) => selectOfficeTaskIsRunning(s, task));
  const { sessionId, isSessionEnded } = useAdvancedSession(task.id, preferredSessionId);

  useOfficeTopbar({
    title: task.title,
    icon: <StatusIcon status={task.status} className="h-4 w-4" />,
    titleSlot: (
      <>
        <span className="hidden shrink-0 text-xs font-mono text-muted-foreground sm:inline">
          {task.identifier}
        </span>
        <span className="truncate text-sm font-medium">{task.title}</span>
      </>
    ),
    parents: [{ label: t("office:tasks"), href: "/office/tasks" }],
    actions: (
      <>
        <div className="hidden md:flex">
          <ExecutionIndicator status={task.status} isRunning={isRunning} />
        </div>
        <div className="flex shrink-0 items-center gap-2">
          <Label
            htmlFor="advanced-toggle"
            className="hidden text-xs text-muted-foreground cursor-pointer md:inline"
          >
            {t("office:advanced")}
          </Label>
          <Switch
            id="advanced-toggle"
            checked
            onCheckedChange={() => onToggleSimple()}
            aria-label={t("office:advanced")}
            className="cursor-pointer max-md:min-h-11 max-md:min-w-11"
          />
        </div>
        <TaskLink
          taskId={task.id}
          className="hidden text-xs text-muted-foreground underline-offset-2 hover:underline cursor-pointer whitespace-nowrap md:inline-flex"
          data-testid="task-cross-link"
        >
          {t("office:openInAdvancedView")}
        </TaskLink>
      </>
    ),
  });

  return (
    <TaskLaunchErrorProvider
      value={{
        taskId: task.id,
        workspaceId: task.workspaceId,
        statusSummary: task.statusSummary,
        repositories: task.repositories,
      }}
    >
      <div className="flex flex-col h-full">
        {isSessionEnded && (
          <div className="flex items-center gap-2 px-4 py-2 bg-muted border-b border-border shrink-0">
            <IconInfoCircle className="h-4 w-4 text-muted-foreground" />
            <span className="text-sm text-muted-foreground">{t("office:agentSessionEnded")}</span>
          </div>
        )}
        <TaskSharedError />
        <OfficeDockviewLayout
          taskId={task.id}
          sessionId={sessionId}
          task={task}
          comments={comments}
        />
      </div>
    </TaskLaunchErrorProvider>
  );
}
