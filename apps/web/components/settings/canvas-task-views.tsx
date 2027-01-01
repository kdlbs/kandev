"use client";

import { MobileTaskViewSwitcher } from "@/components/task/mobile/mobile-task-view-switcher";
import { useNormalizedTaskReviews } from "@/components/task/review-panel-provider";
import { TaskPanelLayoutProvider } from "@/components/task/task-panel-context";
import { useAppStore } from "@/components/state-provider";
import { useTaskSessions } from "@/hooks/use-task-sessions";
import { useSessionChangesCount } from "@/hooks/domains/session/use-session-changes-count";
import { useTaskPlan } from "@/hooks/domains/session/use-task-plan";
import type { Canvas } from "@/lib/api/domains/canvas-api";
import { linkToTask } from "@/lib/links";
import { getPlanLastSeen } from "@/lib/local-storage";
import { useRouter } from "@/lib/routing/client-router";
import type { TaskViewDestination } from "@/lib/routing/task-view-activation";
import { isPassthroughSession } from "@/lib/session/is-passthrough-session";

export function CanvasTaskViews({
  canvas,
  taskId,
  canvases,
  onSelectCanvas,
}: {
  canvas: Canvas;
  taskId: string;
  canvases: Canvas[];
  onSelectCanvas: (canvas: Canvas) => void;
}) {
  const router = useRouter();
  const lastSessionId = useAppStore((state) => state.tasks.lastSessionByTaskId[taskId]);
  const isArchived = useAppStore((state) => state.taskOverview.byId[taskId]?.isArchived);
  const { plan } = useTaskPlan(taskId, { visible: false, markSeenOnRead: false });
  const { sessions } = useTaskSessions(taskId);
  const session =
    sessions.find((item) => item.id === lastSessionId) ??
    sessions.find((item) => item.is_primary) ??
    sessions[0];
  const sessionId = session?.id ?? null;
  const canOpenPorts = useAppStore((state) =>
    Boolean(sessionId && state.sessionAgentctl.itemsBySessionId[sessionId]?.status === "ready"),
  );
  const sessionKind = isPassthroughSession(session) ? "passthrough" : "managed";
  const changes = useSessionChangesCount(sessionId);
  const reviews = useNormalizedTaskReviews(taskId);
  const taskCanvases = canvases.some((item) => item.id === canvas.id)
    ? canvases
    : [canvas, ...canvases];

  const openTaskView = (destination: TaskViewDestination) => {
    router.push(linkToTask(taskId, { sessionId: sessionId ?? undefined }), {
      taskViewActivation: { taskId, workspaceId: canvas.workspace_id, destination },
    });
  };
  return (
    <TaskPanelLayoutProvider taskId={taskId} workspaceId={canvas.workspace_id}>
      <MobileTaskViewSwitcher
        key={canvas.id}
        taskId={taskId}
        sessionId={sessionId}
        sessionKind={sessionId ? sessionKind : null}
        activeCanvasId={canvas.id}
        taskCanvases={taskCanvases}
        planBadge={plan?.created_by === "agent" && plan.updated_at !== getPlanLastSeen(taskId)}
        changesBadge={changes}
        hasReview={reviews.length > 0}
        onPanelChange={openTaskView}
        onOpenCanvas={(id) => {
          const next = taskCanvases.find((item) => item.id === id);
          if (next) onSelectCanvas(next);
        }}
        onOpenPorts={
          canOpenPorts && !isArchived ? () => openTaskView("port-forwarding") : undefined
        }
      />
    </TaskPanelLayoutProvider>
  );
}
