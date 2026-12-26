"use client";

import { useEffect, useState } from "react";
import { useAppStore } from "@/components/state-provider";
import { useFeature } from "@/hooks/domains/features/use-feature";
import { fetchTask } from "@/lib/api/domains/kanban-api";
import { useDockviewStore } from "@/lib/state/dockview-store";
import { useEnvironmentSetup } from "@/components/settings/environment-setup/use-environment-setup";

type TaskSetupIdentity = {
  profileId: string | null;
  executorType: string | null;
  resolved: boolean;
};

function identityFromOverview(
  row:
    | {
        primaryExecutorProfileId?: string | null;
        primaryExecutorType?: string | null;
      }
    | null
    | undefined,
): TaskSetupIdentity | null {
  if (!row) return null;
  if (!row.primaryExecutorProfileId) {
    return { profileId: null, executorType: row.primaryExecutorType ?? null, resolved: true };
  }
  return {
    profileId: row.primaryExecutorProfileId,
    executorType: row.primaryExecutorType ?? null,
    resolved: true,
  };
}

export function useTaskEnvironmentSetup(taskId: string | null) {
  const enabled = useFeature("environmentSetup");
  const overviewRow = useAppStore((state) =>
    taskId ? state.taskOverview.byId[taskId] : undefined,
  );
  const overviewIdentity = identityFromOverview(overviewRow);
  const [fetched, setFetched] = useState<(TaskSetupIdentity & { taskId: string }) | null>(null);
  const [requestVersion, setRequestVersion] = useState(0);

  useEffect(() => {
    if (!enabled || !taskId || overviewIdentity) return;
    const controller = new AbortController();
    fetchTask(taskId, { cache: "no-store", init: { signal: controller.signal } })
      .then((task) => {
        if (controller.signal.aborted) return;
        setFetched({
          taskId,
          resolved: true,
          profileId: task.primary_executor_profile_id ?? null,
          executorType: task.primary_executor_type ?? null,
        });
      })
      .catch(() => {
        if (controller.signal.aborted) return;
        setFetched({ taskId, resolved: true, profileId: null, executorType: null });
      });
    return () => controller.abort();
  }, [enabled, overviewIdentity, requestVersion, taskId]);

  const fetchedIdentity = fetched?.taskId === taskId ? fetched : null;
  const identity: TaskSetupIdentity = overviewIdentity ??
    fetchedIdentity ?? { profileId: null, executorType: null, resolved: false };
  const setup = useEnvironmentSetup(identity.profileId, enabled && Boolean(identity.profileId));
  const setupRun = setup.snapshot?.active_run ?? setup.snapshot?.latest_run;
  const available = Boolean(
    enabled && setup.loaded && setup.snapshot?.enabled && setupRun?.task_id === taskId,
  );
  return {
    enabled,
    profileId: identity.profileId,
    executorType: identity.executorType,
    identityResolved: identity.resolved,
    available,
    snapshot: setup.snapshot,
    setupLoaded: setup.loaded,
    retryIdentity: () => setRequestVersion((value) => value + 1),
  };
}

/**
 * Keeps the desktop Environment setup panel present for tasks that own a setup
 * run, including after the run finishes and the Saved stage remains visible.
 * The panel itself renders from the profile read model, so reloads and other
 * devices show the same stage.
 */
export function useEnvironmentSetupPanelAutoOpen(taskId: string | null) {
  const { enabled, identityResolved, available } = useTaskEnvironmentSetup(taskId);
  const api = useDockviewStore((state) => state.api);
  const isRestoringLayout = useDockviewStore((state) => state.isRestoringLayout);
  const addEnvironmentSetupPanel = useDockviewStore((state) => state.addEnvironmentSetupPanel);

  useEffect(() => {
    if (!enabled || !api || isRestoringLayout || !identityResolved) return;
    const existing = api.getPanel("environment-setup");
    if (available) {
      if (!existing) addEnvironmentSetupPanel({ quiet: true });
      return;
    }
    if (existing) api.removePanel(existing);
  }, [
    addEnvironmentSetupPanel,
    api,
    available,
    enabled,
    identityResolved,
    isRestoringLayout,
    taskId,
  ]);
}
