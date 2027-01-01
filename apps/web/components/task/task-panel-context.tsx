import { createContext, useContext, useMemo, type ReactNode } from "react";
import { useAppStore } from "@/components/state-provider";
import type {
  PluginPresentation,
  PluginSessionKind,
  PluginTaskPanelContext,
} from "@/lib/plugins/types";

type TaskPanelLayout = { taskId: string | null; workspaceId: string | null };

const LayoutContext = createContext<TaskPanelLayout | null>(null);

/** Publishes the displayed task and its workspace to nested plugin panel surfaces. */
export function TaskPanelLayoutProvider({
  taskId,
  workspaceId,
  children,
}: TaskPanelLayout & { children: ReactNode }) {
  const layout = useMemo(() => ({ taskId, workspaceId }), [taskId, workspaceId]);
  return <LayoutContext.Provider value={layout}>{children}</LayoutContext.Provider>;
}

/**
 * Workspace for the task on a plugin panel surface. A layout that names a
 * different task owns the surface, so the hook defers instead of borrowing the
 * incoming task's workspace. Otherwise the live task projection wins because
 * an accepted transfer can change placement while the open route still holds
 * its original task detail.
 */
export function useTaskPanelWorkspaceId(taskId: string | null): string | null {
  const layout = useContext(LayoutContext);
  const liveWorkspaceId = useAppStore((state) =>
    taskId ? (state.taskOverview.byId[taskId]?.workspaceId ?? null) : null,
  );
  if (!taskId) return null;
  if (layout?.taskId && layout.taskId !== taskId) return null;
  if (liveWorkspaceId) return liveWorkspaceId;
  return layout?.taskId === taskId ? layout.workspaceId : null;
}

/**
 * A complete panel context, or null while the displayed task's workspace is
 * unknown. Callers must not evaluate plugin visibility or render a component
 * until this resolves.
 */
export function useTaskPanelContext(
  taskId: string | null,
  sessionId: string | null,
  sessionKind: PluginSessionKind,
  presentation: PluginPresentation,
): PluginTaskPanelContext | null {
  const workspaceId = useTaskPanelWorkspaceId(taskId);
  return useMemo(
    () =>
      taskId && workspaceId ? { taskId, workspaceId, sessionId, sessionKind, presentation } : null,
    [taskId, workspaceId, sessionId, sessionKind, presentation],
  );
}
