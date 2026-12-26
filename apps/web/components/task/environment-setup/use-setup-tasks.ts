"use client";

import { useEffect } from "react";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { useFeature } from "@/hooks/domains/features/use-feature";
import { useForegroundRefresh } from "@/hooks/use-foreground-refresh";
import {
  listEnvironmentSetupTasks,
  type EnvironmentSetupTask,
} from "@/lib/api/domains/environment-setup-api";

const NO_TASKS: EnvironmentSetupTask[] = [];

/**
 * Active setup tasks of a workspace. Every mounted consumer shares one read,
 * and an update that arrives during a read causes one more.
 */
export function useSetupTasks(workspaceId: string | null): EnvironmentSetupTask[] {
  const store = useAppStoreApi();
  const enabled = useFeature("environmentSetup") && Boolean(workspaceId);
  const tasks = useAppStore((state) =>
    workspaceId ? state.environmentSetup.tasksByWorkspaceId[workspaceId] : undefined,
  );
  const needsRead = enabled && !tasks?.loading && (!tasks || tasks.stale);

  useEffect(() => {
    if (!workspaceId || !needsRead) return;
    const actions = store.getState();
    if (actions.environmentSetup.tasksByWorkspaceId[workspaceId]?.loading) return;
    actions.beginEnvironmentSetupTasksLoad(workspaceId);
    listEnvironmentSetupTasks(workspaceId, { cache: "no-store" }).then(
      (response) => actions.finishEnvironmentSetupTasksLoad(workspaceId, response.tasks),
      () => actions.finishEnvironmentSetupTasksLoad(workspaceId),
    );
  }, [needsRead, store, workspaceId]);

  useForegroundRefresh(
    () => store.getState().invalidateEnvironmentSetupTasks(),
    enabled,
    workspaceId,
  );

  return enabled && tasks ? tasks.items : NO_TASKS;
}
