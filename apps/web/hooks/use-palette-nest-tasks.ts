import { useEffect, useState } from "react";
import { listTasksByWorkspace } from "@/lib/api/domains/kanban-api";
import type { NestCandidate } from "@/lib/sidebar/nest-candidates";

async function loadHierarchy(workspaceId: string, workflowId: string, signal: AbortSignal) {
  const rows = new Map<string, NestCandidate>();
  const pageSize = 100;
  for (let page = 1; ; page++) {
    const { tasks, total } = await listTasksByWorkspace(
      workspaceId,
      { workflowId, page, pageSize },
      { cache: "no-store", init: { signal } },
    );
    for (const task of tasks) {
      if (task.workflow_id !== workflowId || task.archived_at) continue;
      rows.set(task.id, {
        id: task.id,
        title: task.title,
        parentTaskId: task.parent_id,
        isFromOffice: task.is_from_office,
      });
    }
    if (tasks.length < pageSize || page * pageSize >= total) return [...rows.values()];
  }
}

// A search hit can belong to a workflow whose board has never been opened.
// Read its hierarchy only while choosing a parent, without loading that board.
export function usePaletteNestTasks(workspaceId?: string, workflowId?: string) {
  const [attempt, setAttempt] = useState(0);
  const [result, setResult] = useState<{ key: string; tasks: NestCandidate[] | null }>();
  const key = workspaceId && workflowId ? JSON.stringify([workspaceId, workflowId, attempt]) : null;
  if (result && result.key !== key) setResult(undefined);
  useEffect(() => {
    if (!key || !workspaceId || !workflowId) return;
    const controller = new AbortController();
    const { signal } = controller;
    loadHierarchy(workspaceId, workflowId, signal).then(
      (tasks) => {
        if (!signal.aborted) setResult({ key, tasks });
      },
      () => {
        if (!signal.aborted) setResult({ key, tasks: null });
      },
    );
    return () => controller.abort();
  }, [key, workspaceId, workflowId]);
  return {
    tasks: result?.key === key ? result.tasks : undefined,
    retry: () => setAttempt((previous) => previous + 1),
  };
}
